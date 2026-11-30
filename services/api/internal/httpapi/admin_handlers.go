package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/Maxjalo/SED/services/api/internal/store"
)

func (s *Server) listRoleGrants(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	items, err := s.store.ListRoleGrants(r.Context(), actor)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) grantRole(w http.ResponseWriter, r *http.Request, actor store.Actor, token string) {
	var body struct {
		UserID      string   `json:"user_id"`
		Role        string   `json:"role"`
		Permissions []string `json:"permissions"`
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
	if body.Permissions != nil {
		if err := s.store.SetUserPermissions(r.Context(), actor, colleagues, body.UserID, body.Permissions); err != nil {
			fail(w, err)
			return
		}
	} else {
		if err := s.store.GrantRole(r.Context(), actor, colleagues, body.UserID, body.Role); err != nil {
			fail(w, err)
			return
		}
	}
	s.forgetReader(body.UserID)
	items, err := s.store.ListRoleGrants(r.Context(), actor)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) revokeRole(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	userID, err := s.store.RevokeRole(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	s.forgetReader(userID)
	items, err := s.store.ListRoleGrants(r.Context(), actor)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) listRouteTemplates(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	items, err := s.store.ListRouteTemplates(r.Context(), actor)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) saveRouteTemplate(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	var body struct {
		Steps []store.RouteTemplateStep `json:"steps"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	item, err := s.store.SaveRouteTemplate(r.Context(), actor, r.PathValue("id"), body.Steps)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) getOrganizationProfile(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	item, err := s.store.GetOrganizationProfile(r.Context(), actor.OrganizationCode)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) saveOrganizationProfile(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	var body store.OrganizationProfile
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	item, err := s.store.SaveOrganizationProfile(r.Context(), actor, body)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) listHRPeople(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	items, err := s.store.ListHRPeople(r.Context(), actor)
	if err != nil {
		fail(w, err)
		return
	}
	if items == nil {
		items = []store.HRPerson{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) createHRPerson(w http.ResponseWriter, r *http.Request, actor store.Actor, token string) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		writeErr(w, http.StatusBadRequest, "заголовок Idempotency-Key обязателен")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		fail(w, err)
		return
	}
	var in store.HRPersonInput
	if err := json.Unmarshal(raw, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	colleagues, err := s.colleagues(r, token)
	if err != nil {
		fail(w, err)
		return
	}
	person, err := s.store.CreateHRPerson(r.Context(), actor, key, hashBody(raw), in, colleagues)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, person)
}

func (s *Server) createHROrderFromRequest(w http.ResponseWriter, r *http.Request, actor store.Actor, token string) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		writeErr(w, http.StatusBadRequest, "требуется заголовок Idempotency-Key")
		return
	}
	var body struct {
		OrderTypeCode string `json:"order_type_code"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	colleagues, err := s.colleagues(r, token)
	if err != nil {
		fail(w, err)
		return
	}
	doc, err := s.store.CreateOrderFromRequest(r.Context(), actor, r.PathValue("id"), body.OrderTypeCode, key, colleagues)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}
