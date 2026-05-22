package team

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Mount mounts team routes UNDER /workspace/{workspaceId}/team. Callers are
// responsible for wrapping with auth middleware. The route lives in a
// separate segment from the workspace handler's /workspace/{id}/... so the
// chi trees don't conflict even though both are mounted under /sp3.
func (h *Handler) Mount(r chi.Router) {
	r.Route("/workspace/{workspaceId}/team", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Route("/{teamId}", func(r chi.Router) {
			r.Get("/", h.get)
			r.Patch("/", h.update)
			r.Delete("/", h.del)

			r.Get("/member", h.listMembers)
			r.Post("/member", h.addMember)
			r.Delete("/member/{userId}", h.removeMember)
		})
	})
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func idParam(r *http.Request, key string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, key), 10, 64)
}

// --- Team CRUD ---

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "workspaceId")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	out, err := h.svc.ListByWorkspace(r.Context(), wid)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "workspaceId")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	t, err := h.svc.Create(r.Context(), wid, in)
	if errors.Is(err, ErrNameTaken) {
		apierror.Write(w, r, apierror.Conflict("team name already used"))
		return
	}
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	writeOK(w, http.StatusCreated, t)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "teamId")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	t, err := h.svc.Get(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		apierror.Write(w, r, apierror.NotFound("team"))
		return
	}
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, t)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "teamId")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	t, err := h.svc.Update(r.Context(), id, in)
	if errors.Is(err, ErrNotFound) {
		apierror.Write(w, r, apierror.NotFound("team"))
		return
	}
	if errors.Is(err, ErrNameTaken) {
		apierror.Write(w, r, apierror.Conflict("team name already used"))
		return
	}
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	writeOK(w, http.StatusOK, t)
}

func (h *Handler) del(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "teamId")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("team"))
			return
		}
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Members ---

type addMemberReq struct {
	UserID int64 `json:"user_id"`
}

func (h *Handler) listMembers(w http.ResponseWriter, r *http.Request) {
	tid, err := idParam(r, "teamId")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	out, err := h.svc.ListMembers(r.Context(), tid)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) addMember(w http.ResponseWriter, r *http.Request) {
	tid, err := idParam(r, "teamId")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	var req addMemberReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	if err := h.svc.AddMember(r.Context(), tid, req.UserID); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request) {
	tid, err1 := idParam(r, "teamId")
	uid, err2 := idParam(r, "userId")
	if err1 != nil || err2 != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	if err := h.svc.RemoveMember(r.Context(), tid, uid); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
