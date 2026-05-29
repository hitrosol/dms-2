package document

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) MountWorkspaceScoped(r chi.Router) {
	// Mounted INSIDE /workspace/{wid} route group — see module.go.
	r.Get("/document", h.listForWorkspace)
	r.Post("/document", h.create)
}

func (h *Handler) MountDocumentRoutes(r chi.Router) {
	r.Get("/", h.get)
	r.Get("/load", h.load)
	r.Patch("/", h.update)
	r.Delete("/", h.del)

	r.Post("/snapshot", h.createSnapshot)
	r.Get("/snapshot", h.listSnapshots)
	r.Get("/snapshot/{sid}", h.getSnapshot)
	r.Get("/snapshot/{sid}/diff", h.getSnapshotDiff)
	r.Get("/snapshot/{sid}/prev-approved", h.getPrevApprovedSnapshot)
	r.Patch("/snapshot/{sid}", h.updateSnapshotLabel)
	r.Post("/restore/{sid}", h.restoreSnapshot)

	r.Post("/transition", h.transition)
	r.Get("/transitions", h.listTransitions)

	r.Get("/published", h.getPublished)
	r.Get("/published/history", h.listPublished)
	r.Get("/published/{sid}", h.getPublishedByID)

	r.Get("/export.pdf", h.exportPDF)
	r.Get("/snapshot/{sid}/export.pdf", h.exportSnapshotPDF)

	r.Post("/favorite", h.favorite)
	r.Delete("/favorite", h.unfavorite)
}

// MountFavorites registers root-scoped favorite routes (not under /document/{id}
// to avoid the {id} param swallowing "favorites").
func (h *Handler) MountFavorites(r chi.Router) {
	r.Get("/favorites/documents", h.listFavorites)
}

func (h *Handler) listFavorites(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	out, err := h.svc.ListFavoriteDocs(r.Context(), uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) favorite(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	if err := h.svc.FavoriteDoc(r.Context(), id, uid); err != nil {
		mapErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) unfavorite(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	if err := h.svc.UnfavoriteDoc(r.Context(), id, uid); err != nil {
		mapErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func idParam(r *http.Request, key string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, key), 10, 64)
}

func mapErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("document"))
	case errors.Is(err, ErrForbidden):
		apierror.Write(w, r, apierror.Forbidden("not allowed"))
	case errors.Is(err, ErrInvalidInput):
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
	default:
		slog.ErrorContext(r.Context(), "sp3.document internal error", "path", r.URL.Path, "err", err)
		apierror.Write(w, r, err)
	}
}

func (h *Handler) listForWorkspace(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id") // id from /workspace/{id}
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	out, err := h.svc.ListForWorkspaceByViewer(r.Context(), wid, uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	doc, err := h.svc.Create(r.Context(), wid, uid, in)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusCreated, doc)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	doc, err := h.svc.Get(r.Context(), id, uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, doc)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	doc, err := h.svc.Update(r.Context(), id, uid, in)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, doc)
}

func (h *Handler) del(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	if err := h.svc.Delete(r.Context(), id, uid); err != nil {
		mapErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) load(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := idParam(r, "id")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
	uid, ok := auth.UserIDFromContext(ctx)
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }

	// Biasa user has no live editor access — route them to /published instead.
	doc, err := h.svc.Get(ctx, id, uid)
	if err != nil { mapErr(w, r, err); return }
	kind, err := h.svc.EffectiveViewerKind(ctx, doc.WorkspaceID, uid)
	if err != nil { mapErr(w, r, err); return }
	if kind == "biasa" {
		apierror.Write(w, r, apierror.Forbidden("biasa user must use /published endpoint"))
		return
	}

	out, err := h.svc.GetForLoad(ctx, id, uid)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) createSnapshot(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	var in CreateSnapshotInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json")); return
	}
	out, err := h.svc.CreateSnapshot(r.Context(), id, uid, in)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusCreated, out)
}

func (h *Handler) listSnapshots(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	out, err := h.svc.ListSnapshots(r.Context(), id, uid, limit)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) getSnapshot(w http.ResponseWriter, r *http.Request) {
	sid, err := idParam(r, "sid")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid snapshot id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.GetSnapshot(r.Context(), sid, uid)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) getSnapshotDiff(w http.ResponseWriter, r *http.Request) {
	sid, err := idParam(r, "sid")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid snapshot id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.GetSnapshotDiff(r.Context(), sid, uid)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) getPrevApprovedSnapshot(w http.ResponseWriter, r *http.Request) {
	sid, err := idParam(r, "sid")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid snapshot id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.GetPreviousApprovedSnapshot(r.Context(), sid, uid)
	if err != nil { mapErr(w, r, err); return }
	// Always 200 with nullable data — empty-state, not 404, since the absence
	// of a prior approval is meaningful information to the audit UI.
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) updateSnapshotLabel(w http.ResponseWriter, r *http.Request) {
	sid, err := idParam(r, "sid")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid snapshot id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	var in struct {
		Label *string `json:"label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json")); return
	}
	if err := h.svc.UpdateSnapshotLabel(r.Context(), sid, uid, in.Label); err != nil {
		mapErr(w, r, err); return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) restoreSnapshot(w http.ResponseWriter, r *http.Request) {
	sid, err := idParam(r, "sid")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid snapshot id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.RestoreFromSnapshot(r.Context(), sid, uid)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusCreated, out)
}

func (h *Handler) getPublished(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.GetPublished(r.Context(), id, uid)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) listPublished(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.ListPublished(r.Context(), id, uid)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) getPublishedByID(w http.ResponseWriter, r *http.Request) {
	sid, err := idParam(r, "sid")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid snapshot id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.GetPublishedByID(r.Context(), sid, uid)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func writePDF(w http.ResponseWriter, filename string, data []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *Handler) exportPDF(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.ExportPDF(r.Context(), id, uid)
	if err != nil { mapErr(w, r, err); return }
	writePDF(w, out.Filename, out.Data)
}

func (h *Handler) exportSnapshotPDF(w http.ResponseWriter, r *http.Request) {
	sid, err := idParam(r, "sid")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid snapshot id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.ExportSnapshotPDF(r.Context(), sid, uid)
	if err != nil { mapErr(w, r, err); return }
	writePDF(w, out.Filename, out.Data)
}

type transitionInput struct {
	To   string `json:"to"`
	Note string `json:"note"`
}

func (h *Handler) transition(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	did, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid document id"))
		return
	}
	uid, ok := auth.UserIDFromContext(ctx)
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}

	var in transitionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid body"))
		return
	}

	// Derive workspace ID from the document — read-access enforced.
	doc, err := h.svc.Get(ctx, did, uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}

	res, err := h.svc.TransitionDoc(ctx, doc.WorkspaceID, did, uid, in.To, in.Note)
	switch {
	case errors.Is(err, ErrTransitionConflict):
		apierror.Write(w, r, apierror.Conflict("status berubah, mohon refresh"))
		return
	case err != nil:
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, res)
}

func (h *Handler) listTransitions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	did, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid document id"))
		return
	}
	uid, ok := auth.UserIDFromContext(ctx)
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}

	doc, err := h.svc.Get(ctx, did, uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}

	av, err := h.svc.AvailableTransitions(ctx, doc.WorkspaceID, did, uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, av)
}
