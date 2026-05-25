package ack

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// MountDocumentScoped mounts under /sp3/document/{id}.
//   GET    /ack    — return Status
//   POST   /ack    — ack the latest approved version
//   DELETE /ack    — un-ack the latest approved version
func (h *Handler) MountDocumentScoped(r chi.Router) {
	r.Route("/ack", func(rr chi.Router) {
		rr.Get("/", h.get)
		rr.Post("/", h.ack)
		rr.Delete("/", h.unack)
	})
}

func docIDParam(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func mapErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, document.ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("document"))
	case errors.Is(err, ErrForbidden):
		apierror.Write(w, r, apierror.Forbidden("not allowed"))
	case errors.Is(err, ErrNoApprovedVersion):
		apierror.Write(w, r, apierror.Conflict("document has no approved version yet"))
	default:
		apierror.Write(w, r, err)
	}
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	docID, err := docIDParam(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid doc id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	st, err := h.svc.GetStatus(r.Context(), docID, uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, st)
}

func (h *Handler) ack(w http.ResponseWriter, r *http.Request) {
	docID, err := docIDParam(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid doc id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	st, err := h.svc.Ack(r.Context(), docID, uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, st)
}

func (h *Handler) unack(w http.ResponseWriter, r *http.Request) {
	docID, err := docIDParam(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid doc id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	st, err := h.svc.Unack(r.Context(), docID, uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, st)
}
