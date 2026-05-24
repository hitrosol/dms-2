package comment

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

// MountDocumentScoped is added inside the existing /sp3/document/{id} group.
func (h *Handler) MountDocumentScoped(r chi.Router) {
	r.Get("/comment", h.listForDoc)
	r.Post("/comment", h.create)
}

// MountCommentScoped lives at /sp3/comment/{cid} (parallel to doc routes).
func (h *Handler) MountCommentScoped(r chi.Router) {
	r.Route("/comment/{cid}", func(rr chi.Router) {
		rr.Patch("/", h.update)
		rr.Delete("/", h.del)
		rr.Post("/reaction", h.toggleReaction)
	})
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func mapErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, document.ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("comment"))
	case errors.Is(err, ErrForbidden), errors.Is(err, document.ErrForbidden):
		apierror.Write(w, r, apierror.Forbidden("not allowed"))
	case errors.Is(err, ErrInvalidInput):
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
	default:
		apierror.Write(w, r, err)
	}
}

func docIDParam(r *http.Request) (int64, error) { return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64) }
func cidParam(r *http.Request) (int64, error)   { return strconv.ParseInt(chi.URLParam(r, "cid"), 10, 64) }

func (h *Handler) listForDoc(w http.ResponseWriter, r *http.Request) {
	docID, err := docIDParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid doc id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.List(r.Context(), docID, uid)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	docID, err := docIDParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid doc id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json")); return
	}
	out, err := h.svc.Create(r.Context(), docID, uid, in)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusCreated, out)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	cid, err := cidParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid comment id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json")); return
	}
	out, err := h.svc.Update(r.Context(), cid, uid, in)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) toggleReaction(w http.ResponseWriter, r *http.Request) {
	cid, err := cidParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid comment id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	var in struct {
		Emoji string `json:"emoji"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json")); return
	}
	added, err := h.svc.ToggleReaction(r.Context(), cid, uid, in.Emoji)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, map[string]bool{"added": added})
}

func (h *Handler) del(w http.ResponseWriter, r *http.Request) {
	cid, err := cidParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid comment id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	hard := r.URL.Query().Get("hard") == "true"
	if err := h.svc.Delete(r.Context(), cid, uid, hard); err != nil { mapErr(w, r, err); return }
	w.WriteHeader(http.StatusNoContent)
}
