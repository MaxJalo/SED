package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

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
	s.forgetStaff()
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
	s.forgetStaff()
	items, err := s.store.ListRoleGrants(r.Context(), actor)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) listRouteTemplates(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	s.cachedJSON(w, r, routeCacheKey, func(ctx context.Context) (any, error) {
		items, err := s.store.ListRouteTemplates(ctx, actor)
		if err != nil {
			return nil, err
		}
		return map[string]any{"items": items}, nil
	})
}

func (s *Server) createRouteProcess(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	item, err := s.store.CreateRouteProcess(r.Context(), actor, body.Name)
	if err != nil {
		fail(w, err)
		return
	}
	s.pages.drop(routeCacheKey)
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) renameRouteProcess(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	var body struct {
		Name    string              `json:"name"`
		Actions *[]store.TypeAction `json:"actions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	if body.Actions != nil {
		if err := s.store.SaveTypeActions(r.Context(), actor, r.PathValue("id"), *body.Actions); err != nil {
			fail(w, err)
			return
		}
	}
	name := strings.TrimSpace(body.Name)
	if name != "" {
		item, err := s.store.RenameRouteProcess(r.Context(), actor, r.PathValue("id"), name)
		if err != nil {
			fail(w, err)
			return
		}
		s.pages.drop(routeCacheKey)
		writeJSON(w, http.StatusOK, item)
		return
	}
	if body.Actions == nil {
		writeErr(w, http.StatusBadRequest, "нечего сохранять")
		return
	}
	s.pages.drop(routeCacheKey)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) deleteRouteProcess(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	if err := s.store.DeleteRouteProcess(r.Context(), actor, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	s.pages.drop(routeCacheKey)
	w.WriteHeader(http.StatusNoContent)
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
	s.pages.drop(routeCacheKey)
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

func (s *Server) listDepartmentLinks(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	items, err := s.store.ListDepartmentLinks(r.Context(), actor)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) saveDepartmentLink(w http.ResponseWriter, r *http.Request, actor store.Actor, _ string) {
	var body store.DepartmentLink
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	if err := s.store.SaveDepartmentLink(r.Context(), actor, body.DepartmentCode, body.ParentCode); err != nil {
		fail(w, err)
		return
	}
	items, err := s.store.ListDepartmentLinks(r.Context(), actor)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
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
