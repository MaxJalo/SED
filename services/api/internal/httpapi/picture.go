package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/Maxjalo/SED/services/api/internal/store"
)

func (s *Server) projectChecklist(w http.ResponseWriter, r *http.Request, _ store.Actor, _ string) {
	items, err := s.store.ProjectChecklist(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) getProjectCard(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	card, err := s.store.GetProjectCard(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

func (s *Server) setProjectChecklist(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Code string `json:"code"`
		Done bool   `json:"done"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	card, err := s.store.SetProjectChecklist(r.Context(), actor, r.PathValue("id"), in.Code, in.Done)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

func (s *Server) listProjectCards(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	cards, err := s.store.ListProjectCards(r.Context(), actor)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": cards})
}

func (s *Server) createProjectCard(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		fail(w, err)
		return
	}
	var in store.ProjectCardInput
	if err := json.Unmarshal(raw, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	card, err := s.store.CreateProjectCard(r.Context(), actor, in)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, card)
}
