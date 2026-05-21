package audit

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

type Handler struct{ repo *Repository }

func NewHandler(repo *Repository) *Handler { return &Handler{repo: repo} }

func (h *Handler) Mount(r chi.Router) {
	r.Get("/audit", h.list)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var uid *int64
	if s := q.Get("user_id"); s != "" {
		if v, err := strconv.ParseInt(s, 10, 64); err == nil {
			uid = &v
		}
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	params := ListParams{
		UserID: uid,
		Module: q.Get("module"),
		Action: q.Get("action"),
		Cursor: q.Get("cursor"),
		Limit:  limit,
	}
	list, next, err := h.repo.List(r.Context(), params)
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data": list,
		"meta": map[string]any{"next_cursor": next},
	})
}
