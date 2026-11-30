package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/Maxjalo/SED/services/api/internal/store"
)

func (s *Server) listDirections(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	items, err := s.store.ListDirections(r.Context(), actor)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) updateDirection(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	var in store.UpdateDirectionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	item, err := s.store.UpdateDirection(r.Context(), actor, r.PathValue("code"), in)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) listTopics(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	items, err := s.store.ListTopics(r.Context(), actor)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) createTopic(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	var body struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	item, err := s.store.CreateTopic(r.Context(), actor, body.Title)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) requestDueExtension(w http.ResponseWriter, r *http.Request, actor store.Actor, token string) {
	var in store.RequestDueExtensionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	colleagues, err := s.colleagues(r, token)
	if err != nil {
		fail(w, err)
		return
	}
	item, effects, err := s.store.RequestDueExtension(r.Context(), actor, colleagues, r.PathValue("task_id"), in)
	if err != nil {
		fail(w, err)
		return
	}
	s.pages.forget(actor.UserID)
	s.dispatch(r, effects)
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) requestDocumentDueExtension(w http.ResponseWriter, r *http.Request, actor store.Actor, token string) {
	var in store.RequestDueExtensionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	colleagues, err := s.colleagues(r, token)
	if err != nil {
		fail(w, err)
		return
	}
	taskID, err := s.store.DueShiftTaskID(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	item, effects, err := s.store.RequestDueExtension(r.Context(), actor, colleagues, taskID, in)
	if err != nil {
		fail(w, err)
		return
	}
	s.pages.forget(actor.UserID)
	s.dispatch(r, effects)
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) setOfficialDue(w http.ResponseWriter, r *http.Request, actor store.Actor, token string) {
	var body struct {
		DueDate string `json:"due_date"`
		Reason  string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	colleagues, err := s.colleagues(r, token)
	if err != nil {
		fail(w, err)
		return
	}
	doc, err := s.store.SetOfficialDue(r.Context(), actor, colleagues, r.PathValue("id"), body.DueDate, body.Reason)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) listDueExtensions(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	q := r.URL.Query()
	res, err := s.store.ListDueExtensions(r.Context(), actor, q.Get("scope"), q.Get("document_id"), q.Get("status"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) decideDueExtension(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	var in store.DecideDueExtensionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	item, effects, err := s.store.DecideDueExtension(r.Context(), actor, r.PathValue("id"), in)
	if err != nil {
		fail(w, err)
		return
	}
	s.pages.forget(actor.UserID)
	s.dispatch(r, effects)
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) hideControlTasks(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	var in store.HideControlTasksInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	hidden, err := s.store.HideControlTasks(r.Context(), actor, in)
	if err != nil {
		fail(w, err)
		return
	}
	s.pages.forget(actor.UserID)
	writeJSON(w, http.StatusOK, map[string]int{"hidden": hidden})
}

func (s *Server) cardPrintHTML(w http.ResponseWriter, r *http.Request, actor store.Actor, token string) {
	people, err := s.auth.Directory(r.Context(), token)
	if err != nil {
		fail(w, err)
		return
	}
	names := make(map[string]string, len(people))
	for _, p := range people {
		names[p.UserID] = p.FullName + "\t" + p.Position + "\t" + p.DepartmentName + "\t" + p.ManagerID
	}
	data, err := s.store.BuildCardPrintHTML(r.Context(), actor, r.PathValue("id"), names)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) cardPrintDocx(w http.ResponseWriter, r *http.Request, actor store.Actor, token string) {
	people, err := s.auth.Directory(r.Context(), token)
	if err != nil {
		fail(w, err)
		return
	}
	names := make(map[string]string, len(people))
	for _, p := range people {
		names[p.UserID] = p.FullName + "\t" + p.Position + "\t" + p.DepartmentName + "\t" + p.ManagerID
	}
	data, filename, err := s.store.BuildCardPrintDocx(r.Context(), actor, r.PathValue("id"), names)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) protocolActions(w http.ResponseWriter, r *http.Request, actor store.Actor, token string) {
	var in store.ProtocolActionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	colleagues, err := s.colleagues(r, token)
	if err != nil {
		fail(w, err)
		return
	}
	doc, effects, err := s.store.ProtocolActions(r.Context(), actor, colleagues, r.PathValue("id"), in)
	if err != nil {
		fail(w, err)
		return
	}
	s.dispatch(r, effects)
	writeJSON(w, http.StatusOK, doc)
}
