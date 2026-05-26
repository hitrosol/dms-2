package workspace

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Mount installs the workspace routes. Optional `extensions` are nested
// inside the /{id} route group — used by sibling handlers (e.g. document)
// that need /workspace/{id}/... routes without colliding with the chi
// router's existing /workspace subtree.
func (h *Handler) Mount(r chi.Router, extensions ...func(chi.Router)) {
	r.Route("/workspace", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", h.get)
			r.Patch("/", h.update)
			r.Delete("/", h.del)

			r.Post("/favorite", h.favorite)
			r.Delete("/favorite", h.unfavorite)

			r.Get("/member", h.listMembers)
			r.Post("/member", h.addMember)
			r.Delete("/member/{userId}", h.removeMember)

			r.Get("/role", h.listRoles)
			r.Post("/role", h.grantRole)
			r.Delete("/role/{assignmentId}", h.revokeRole)

			r.Get("/role/resolve/{userId}", h.resolveRoles)

			r.Get("/mentionable", h.listMentionable)

			for _, ext := range extensions {
				ext(r)
			}
		})
	})
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func idParam(r *http.Request, key string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, key), 10, 64)
}

// --- Workspace CRUD ---

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	out, err := h.svc.ListForUser(r.Context(), uid)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	ws, err := h.svc.Create(r.Context(), in)
	if errors.Is(err, ErrSlugTaken) {
		apierror.Write(w, r, apierror.Conflict("slug already used"))
		return
	}
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	if uid, ok := auth.UserIDFromContext(r.Context()); ok {
		_ = h.svc.AddMember(r.Context(), ws.ID, uid)
		_, _ = h.svc.GrantRole(r.Context(), ws.ID, "admin_sp3", "user", uid)
	}
	writeOK(w, http.StatusCreated, ws)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, _ := auth.UserIDFromContext(r.Context())
	ws, err := h.svc.Get(r.Context(), id, uid)
	if errors.Is(err, ErrNotFound) {
		apierror.Write(w, r, apierror.NotFound("workspace"))
		return
	}
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, ws)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	uid, _ := auth.UserIDFromContext(r.Context())
	ws, err := h.svc.Update(r.Context(), id, uid, in)
	if errors.Is(err, ErrNotFound) {
		apierror.Write(w, r, apierror.NotFound("workspace"))
		return
	}
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	writeOK(w, http.StatusOK, ws)
}

func (h *Handler) del(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("workspace"))
			return
		}
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Favorites ---

func (h *Handler) favorite(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	if err := h.svc.AddFavorite(r.Context(), id, uid); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("workspace"))
			return
		}
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) unfavorite(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	if err := h.svc.RemoveFavorite(r.Context(), id, uid); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("workspace"))
			return
		}
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Members ---

type addMemberReq struct {
	UserID int64 `json:"user_id"`
}

func (h *Handler) listMembers(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	out, err := h.svc.ListMembers(r.Context(), wid)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) addMember(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	var req addMemberReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	if err := h.svc.AddMember(r.Context(), wid, req.UserID); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request) {
	wid, err1 := idParam(r, "id")
	uid, err2 := idParam(r, "userId")
	if err1 != nil || err2 != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	if err := h.svc.RemoveMember(r.Context(), wid, uid); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Roles ---

type grantRoleReq struct {
	Role          string `json:"role"`
	PrincipalType string `json:"principal_type"`
	PrincipalID   int64  `json:"principal_id"`
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	out, err := h.svc.ListRoleAssignments(r.Context(), wid)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) grantRole(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	var req grantRoleReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	out, err := h.svc.GrantRole(r.Context(), wid, req.Role, req.PrincipalType, req.PrincipalID)
	if errors.Is(err, ErrInvalidRole) || errors.Is(err, ErrInvalidPrincipalType) || errors.Is(err, ErrUserNotMember) {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusCreated, out)
}

func (h *Handler) revokeRole(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "assignmentId")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	if err := h.svc.RevokeRole(r.Context(), id); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("assignment"))
			return
		}
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) resolveRoles(w http.ResponseWriter, r *http.Request) {
	wid, err1 := idParam(r, "id")
	uid, err2 := idParam(r, "userId")
	if err1 != nil || err2 != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	out, err := h.svc.ResolveUserRoles(r.Context(), wid, uid)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) listMentionable(w http.ResponseWriter, r *http.Request) {
	wsID, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	q := r.URL.Query().Get("q")
	out, err := h.svc.ListMentionable(r.Context(), wsID, uid, q)
	if errors.Is(err, ErrForbidden) {
		apierror.Write(w, r, apierror.Forbidden("not a workspace member"))
		return
	}
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}
