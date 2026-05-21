package group

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Mount(r chi.Router) {
	r.Route("/groups", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Get("/{id}", h.get)
		r.Patch("/{id}", h.update)
		r.Delete("/{id}", h.delete)
	})
	r.Post("/users/{userId}/groups/{groupId}", h.assign)
	r.Delete("/users/{userId}/groups/{groupId}", h.revoke)
	r.Get("/users/{userId}/groups", h.listForUser)
}

type wrap struct {
	Data any `json:"data"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil { apierror.Write(w, r, apierror.BadRequest("invalid JSON")); return }
	g, err := h.svc.Create(r.Context(), in)
	if err != nil { mapErr(w, r, err); return }
	writeJSON(w, http.StatusCreated, wrap{Data: g})
}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	g, err := h.svc.Get(r.Context(), id)
	if err != nil { mapErr(w, r, err); return }
	writeJSON(w, 200, wrap{Data: g})
}
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	gs, err := h.svc.List(r.Context())
	if err != nil { mapErr(w, r, err); return }
	writeJSON(w, 200, wrap{Data: gs})
}
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil { apierror.Write(w, r, apierror.BadRequest("invalid JSON")); return }
	g, err := h.svc.Update(r.Context(), id, in)
	if err != nil { mapErr(w, r, err); return }
	writeJSON(w, 200, wrap{Data: g})
}
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := h.svc.Delete(r.Context(), id); err != nil { mapErr(w, r, err); return }
	w.WriteHeader(204)
}
func (h *Handler) assign(w http.ResponseWriter, r *http.Request) {
	uid, _ := strconv.ParseInt(chi.URLParam(r, "userId"), 10, 64)
	gid, _ := strconv.ParseInt(chi.URLParam(r, "groupId"), 10, 64)
	if err := h.svc.AssignUser(r.Context(), uid, gid, 0); err != nil { mapErr(w, r, err); return }
	w.WriteHeader(204)
}
func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	uid, _ := strconv.ParseInt(chi.URLParam(r, "userId"), 10, 64)
	gid, _ := strconv.ParseInt(chi.URLParam(r, "groupId"), 10, 64)
	if err := h.svc.RevokeUser(r.Context(), uid, gid); err != nil { mapErr(w, r, err); return }
	w.WriteHeader(204)
}
func (h *Handler) listForUser(w http.ResponseWriter, r *http.Request) {
	uid, _ := strconv.ParseInt(chi.URLParam(r, "userId"), 10, 64)
	gs, err := h.svc.ListUserGroups(r.Context(), uid)
	if err != nil { mapErr(w, r, err); return }
	writeJSON(w, 200, wrap{Data: gs})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func mapErr(w http.ResponseWriter, r *http.Request, err error) {
	var vErr *ValidationError
	switch {
	case errors.Is(err, ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("group"))
	case errors.Is(err, ErrCodeTaken):
		apierror.Write(w, r, apierror.Conflict("group code already used"))
	case errors.Is(err, ErrIsSystem):
		apierror.Write(w, r, apierror.Conflict("cannot delete system group"))
	case errors.As(err, &vErr):
		apierror.Write(w, r, apierror.Validation("invalid input", vErr.Fields))
	default:
		apierror.Write(w, r, apierror.Internal(err))
	}
}
