package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	port := os.Getenv("MOCK_EXTERNAL_PORT")
	if port == "" {
		port = "8092"
	}

	var onecFail atomic.Bool
	if os.Getenv("MOCK_ONEC_FAIL_MODE") == "true" {
		onecFail.Store(true)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "mock-external", "onec_fail": onecFail.Load()})
	})
	mux.HandleFunc("POST /dev/onec/fail-mode/{mode}", func(w http.ResponseWriter, r *http.Request) {
		mode := r.PathValue("mode") == "on"
		onecFail.Store(mode)
		writeJSON(w, http.StatusOK, map[string]any{"onec_fail": mode})
	})
	mux.HandleFunc("POST /api/v1/platform-tasks", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusCreated, map[string]string{"id": "pt-mock-1", "status": "created"})
	})
	mux.HandleFunc("POST /api/v1/notifications", func(w http.ResponseWriter, r *http.Request) {
		saveNote(w, r)
	})
	mux.HandleFunc("POST /orch/api/v1/notifications", func(w http.ResponseWriter, r *http.Request) {
		saveNote(w, r)
	})
	mux.HandleFunc("GET /api/v1/notifications", func(w http.ResponseWriter, r *http.Request) {
		listNotes(w, r)
	})
	mux.HandleFunc("GET /orch/api/v1/notifications", func(w http.ResponseWriter, r *http.Request) {
		listNotes(w, r)
	})
	mux.HandleFunc("POST /api/v1/notifications/{id}/read", func(w http.ResponseWriter, r *http.Request) {
		markNoteRead(w, r.PathValue("id"))
	})
	mux.HandleFunc("POST /orch/api/v1/notifications/{id}/read", func(w http.ResponseWriter, r *http.Request) {
		markNoteRead(w, r.PathValue("id"))
	})
	mux.HandleFunc("POST /api/v1/external-orders", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusCreated, map[string]string{"id": "eo-mock-1", "status": "created"})
	})
	mux.HandleFunc("POST /onec/documents", func(w http.ResponseWriter, _ *http.Request) {
		if onecFail.Load() {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "simulated 1C outage"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"onec_ref": "1c-mock-ref-001", "status": "synced"})
	})

	log.Printf("mock-external listening on :%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatalf("mock-external failed: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

type storedNote struct {
	ID               string `json:"id"`
	RecipientUserID  string `json:"recipient_user_id"`
	Title            string `json:"title"`
	Body             string `json:"body"`
	SourceDocumentID string `json:"source_document_id"`
	Kind             string `json:"kind,omitempty"`
	TaskID           string `json:"task_id,omitempty"`
	ProposedDueAt    string `json:"proposed_due_at,omitempty"`
	Reason           string `json:"reason,omitempty"`
	Read             bool   `json:"read"`
	CreatedAt        string `json:"created_at"`
}

var (
	noteMu    sync.Mutex
	noteBox   []storedNote
	noteSeq   int
)

func saveNote(w http.ResponseWriter, r *http.Request) {
	var in storedNote
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.RecipientUserID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "нужен получатель"})
		return
	}
	noteMu.Lock()
	noteSeq++
	in.ID = time.Now().UTC().Format("20060102150405") + "-" + itoa(noteSeq)
	in.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	noteBox = append([]storedNote{in}, noteBox...)
	if len(noteBox) > 300 {
		noteBox = noteBox[:300]
	}
	noteMu.Unlock()
	writeJSON(w, http.StatusAccepted, map[string]string{"id": in.ID, "status": "queued"})
}

func markNoteRead(w http.ResponseWriter, id string) {
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "нужен идентификатор"})
		return
	}
	noteMu.Lock()
	defer noteMu.Unlock()
	for i := range noteBox {
		if noteBox[i].ID == id {
			noteBox[i].Read = true
			writeJSON(w, http.StatusOK, noteBox[i])
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "уведомление не найдено"})
}

func listNotes(w http.ResponseWriter, r *http.Request) {
	who := r.URL.Query().Get("recipient_user_id")
	noteMu.Lock()
	defer noteMu.Unlock()
	items := []storedNote{}
	for _, note := range noteBox {
		if who == "" || note.RecipientUserID == who {
			items = append(items, note)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
