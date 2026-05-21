package permission

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

type Handler struct {
	repo    *Repository
	checker *Checker
}

func NewHandler(repo *Repository, checker *Checker) *Handler {
	return &Handler{repo: repo, checker: checker}
}

func (h *Handler) Mount(r chi.Router) {
	r.Route("/permissions", func(r chi.Router) {
		r.Get("/", h.list)
	})
	r.Route("/groups/{groupId}/permissions", func(r chi.Router) {
		r.Get("/", h.listForGroup)
		r.Post("/{code}", h.grant)
		r.Delete("/{code}", h.revoke)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	ps, err := h.repo.List(r.Context())
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": ps})
}

func (h *Handler) listForGroup(w http.ResponseWriter, r *http.Request) {
	gid, _ := strconv.ParseInt(chi.URLParam(r, "groupId"), 10, 64)
	codes, err := h.repo.ListForGroup(r.Context(), gid)
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": codes})
}

func (h *Handler) grant(w http.ResponseWriter, r *http.Request) {
	gid, _ := strconv.ParseInt(chi.URLParam(r, "groupId"), 10, 64)
	code := chi.URLParam(r, "code")
	if err := h.repo.GrantToGroup(r.Context(), gid, code); err != nil {
		apierror.Write(w, r, apierror.Internal(err)); return
	}
	h.checker.InvalidateAll() // any user in that group needs reload
	w.WriteHeader(204)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	gid, _ := strconv.ParseInt(chi.URLParam(r, "groupId"), 10, 64)
	code := chi.URLParam(r, "code")
	if err := h.repo.RevokeFromGroup(r.Context(), gid, code); err != nil {
		apierror.Write(w, r, apierror.Internal(err)); return
	}
	h.checker.InvalidateAll()
	w.WriteHeader(204)
}
