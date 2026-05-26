package template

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

// MountWorkspaceScoped mounts under `/sp3/workspace/{id}`.
func (h *Handler) MountWorkspaceScoped(r chi.Router) {
	r.Route("/template", func(rr chi.Router) {
		rr.Get("/", h.list)
		rr.Post("/", h.create)
		rr.Route("/{tplID}", func(rrr chi.Router) {
			rrr.Get("/", h.get)
			rrr.Patch("/", h.update)
			rrr.Delete("/", h.delete)
		})
	})
}

func wsIDParam(r *http.Request) (int64, error) {
	// Workspace handler nests under /{id}; chi exposes it as URL param "id".
	return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
}
func tplIDParam(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "tplID"), 10, 64)
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func mapErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("template"))
	case errors.Is(err, ErrForbidden):
		apierror.Write(w, r, apierror.Forbidden("not allowed"))
	case errors.Is(err, ErrSystemImmutable):
		apierror.Write(w, r, apierror.Conflict("system template is read-only"))
	case errors.Is(err, ErrInvalidInput):
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
	default:
		apierror.Write(w, r, err)
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	wsID, err := wsIDParam(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}

	var typeFilter *string
	if t := r.URL.Query().Get("type"); t != "" {
		typeFilter = &t
	}
	out, err := h.svc.List(r.Context(), uid, wsID, typeFilter)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	if out == nil {
		out = []Template{}
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	wsID, err := wsIDParam(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}
	tplID, err := tplIDParam(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid template id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	tpl, err := h.svc.Get(r.Context(), uid, wsID, tplID)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, tpl)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	wsID, err := wsIDParam(r)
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
	tpl, err := h.svc.Create(r.Context(), uid, wsID, in)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusCreated, tpl)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	wsID, err := wsIDParam(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}
	tplID, err := tplIDParam(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid template id"))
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
	tpl, err := h.svc.Update(r.Context(), uid, wsID, tplID, in)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, tpl)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	wsID, err := wsIDParam(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}
	tplID, err := tplIDParam(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid template id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	if err := h.svc.Delete(r.Context(), uid, wsID, tplID); err != nil {
		mapErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
