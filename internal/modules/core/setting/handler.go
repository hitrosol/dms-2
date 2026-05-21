package setting

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct {
	repo  *Repository
	store *Store
}

func NewHandler(repo *Repository, store *Store) *Handler {
	return &Handler{repo: repo, store: store}
}

func (h *Handler) Mount(r chi.Router) {
	r.Route("/settings", func(r chi.Router) {
		r.Get("/", h.list)
		r.Get("/me", h.public)
		r.Patch("/{key}", h.update)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	mod := r.URL.Query().Get("module")
	list, err := h.repo.List(r.Context(), mod)
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
}

func (h *Handler) public(w http.ResponseWriter, r *http.Request) {
	list, err := h.repo.ListPublic(r.Context())
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
}

type updateRequest struct {
	Value string `json:"value"`
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	uid, _ := auth.UserIDFromContext(r.Context())
	var req updateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid JSON")); return
	}
	if err := h.repo.Set(r.Context(), key, req.Value, uid); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("setting")); return
		}
		apierror.Write(w, r, apierror.Internal(err)); return
	}
	_ = h.store.Refresh(r.Context())
	w.WriteHeader(http.StatusNoContent)
}
