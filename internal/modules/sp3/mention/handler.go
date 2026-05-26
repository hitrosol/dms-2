package mention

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

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// MountDocumentScoped registers GET /mentions/me inside the existing
// /sp3/document/{id} route group (caller already scoped to that prefix).
func (h *Handler) MountDocumentScoped(r chi.Router) {
	r.Get("/mentions/me", h.listForMe)
}

// MountRootScoped registers POST /mentions/{id}/seen at the root SP3 level.
func (h *Handler) MountRootScoped(r chi.Router) {
	r.Post("/mentions/{id}/seen", h.markSeen)
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func mapErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, document.ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("mention"))
	case errors.Is(err, ErrForbidden), errors.Is(err, document.ErrForbidden):
		apierror.Write(w, r, apierror.Forbidden("not allowed"))
	case errors.Is(err, ErrInvalidInput):
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
	default:
		apierror.Write(w, r, err)
	}
}

func docIDParam(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
}

func mentionIDParam(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
}

func (h *Handler) listForMe(w http.ResponseWriter, r *http.Request) {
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
	unseen := r.URL.Query().Get("unseen") == "true"
	out, err := h.svc.ListForMe(r.Context(), docID, uid, unseen)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) markSeen(w http.ResponseWriter, r *http.Request) {
	mentionID, err := mentionIDParam(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid mention id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	if err := h.svc.MarkSeen(r.Context(), mentionID, uid); err != nil {
		mapErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
