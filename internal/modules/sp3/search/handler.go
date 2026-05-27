package search

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// MountWorkspaceScoped attaches GET /search under /sp3/workspace/{id}.
func (h *Handler) MountWorkspaceScoped(r chi.Router) {
	r.Get("/search", h.search)
}

// MountGlobal attaches GET /search at the module root, searching across
// every workspace the caller is a member of.
func (h *Handler) MountGlobal(r chi.Router) {
	r.Get("/search", h.searchAll)
}

func (h *Handler) searchAll(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	q := r.URL.Query().Get("q")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	wsID, _ := strconv.ParseInt(r.URL.Query().Get("workspace"), 10, 64)

	filters := SearchAllFilters{
		Type:        r.URL.Query().Get("type"),
		Status:      r.URL.Query().Get("status"),
		WorkspaceID: wsID,
	}

	hits, err := h.svc.SearchAll(r.Context(), uid, q, filters, limit)
	if err != nil {
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	if hits == nil {
		hits = []Hit{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": hits})
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	wsID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid ws id"))
		return
	}

	q := r.URL.Query().Get("q")
	typeFilter := r.URL.Query().Get("type")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))

	hits, err := h.svc.Search(r.Context(), uid, wsID, q, typeFilter, limit)
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			apierror.Write(w, r, apierror.Forbidden("not allowed"))
			return
		}
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	if hits == nil {
		hits = []Hit{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": hits})
}
