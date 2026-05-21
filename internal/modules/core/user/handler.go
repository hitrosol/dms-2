package user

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
	r.Route("/users", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Get("/{id}", h.get)
		r.Patch("/{id}/activate", h.activate)
		r.Patch("/{id}/deactivate", h.deactivate)
		r.Delete("/{id}", h.delete)
	})
}

type listResponse struct {
	Data []PublicView   `json:"data"`
	Meta map[string]int `json:"meta"`
}

type detailResponse struct {
	Data PublicView `json:"data"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid JSON"))
		return
	}
	u, err := h.svc.Create(r.Context(), in)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, detailResponse{Data: u.Public()})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id := parseID(w, r)
	if id == 0 {
		return
	}
	u, err := h.svc.Get(r.Context(), id)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeJSON(w, 200, detailResponse{Data: u.Public()})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	list, total, err := h.svc.List(r.Context(), page, pageSize)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	publics := make([]PublicView, len(list))
	for i, u := range list {
		publics[i] = u.Public()
	}
	writeJSON(w, 200, listResponse{
		Data: publics,
		Meta: map[string]int{
			"page":        page,
			"page_size":   pageSize,
			"total":       int(total),
			"total_pages": (int(total) + pageSize - 1) / pageSize,
		},
	})
}

func (h *Handler) activate(w http.ResponseWriter, r *http.Request) {
	id := parseID(w, r)
	if id == 0 {
		return
	}
	if err := h.svc.Activate(r.Context(), id); err != nil {
		mapErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) {
	id := parseID(w, r)
	if id == 0 {
		return
	}
	if err := h.svc.Deactivate(r.Context(), id); err != nil {
		mapErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id := parseID(w, r)
	if id == 0 {
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		mapErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseID(w http.ResponseWriter, r *http.Request) int64 {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return 0
	}
	return id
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
		apierror.Write(w, r, apierror.NotFound("user"))
	case errors.Is(err, ErrUsernameTaken):
		apierror.Write(w, r, apierror.Conflict("username already in use"))
	case errors.Is(err, ErrPersonHasUser):
		apierror.Write(w, r, apierror.Conflict("person already has a user"))
	case errors.As(err, &vErr):
		apierror.Write(w, r, apierror.Validation("input tidak valid", vErr.Fields))
	default:
		apierror.Write(w, r, apierror.Internal(err))
	}
}
