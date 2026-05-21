package menu

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/core/permission"
	"dms-2/internal/shared/apierror"
)

type Handler struct {
	repo    *Repository
	checker *permission.Checker
}

func NewHandler(repo *Repository, checker *permission.Checker) *Handler {
	return &Handler{repo: repo, checker: checker}
}

func (h *Handler) Mount(r chi.Router) {
	r.Get("/menus/me", h.me)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	isSuper := h.checker.IsSuperadmin(r.Context(), uid)

	flat, err := h.repo.ListVisibleForUser(r.Context(), uid, isSuper)
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }

	tree := buildTree(flat)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": tree})
}

func buildTree(flat []*Menu) []*Menu {
	byID := map[int64]*Menu{}
	for _, m := range flat { byID[m.ID] = m }
	var roots []*Menu
	for _, m := range flat {
		if m.ParentID == nil {
			roots = append(roots, m)
		} else if parent, ok := byID[*m.ParentID]; ok {
			parent.Children = append(parent.Children, m)
		}
	}
	return roots
}
