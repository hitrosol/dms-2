package partner

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

type Handler struct {
	svc     *Service
	roleSvc *RoleService
}

func NewHandler(svc *Service, roleSvc *RoleService) *Handler {
	return &Handler{svc: svc, roleSvc: roleSvc}
}

func (h *Handler) Mount(r chi.Router) {
	r.Route("/api/v1/partner", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", h.get)
			r.Patch("/", h.update)
			r.Delete("/", h.del)
			r.Get("/role", h.roles)
			r.Route("/bank-account", func(r chi.Router) {
				r.Get("/", h.listBank)
				r.Post("/", h.createBank)
				r.Route("/{bank_id}", func(r chi.Router) {
					r.Patch("/", h.updateBank)
					r.Delete("/", h.deleteBank)
					r.Post("/set-default", h.setDefaultBank)
				})
			})
		})
	})
}

func idParam(r *http.Request, key string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, key), 10, 64)
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	var f ListFilter
	if v := r.URL.Query().Get("kind"); v != "" {
		k := Kind(v)
		f.Kind = &k
	}
	if v := r.URL.Query().Get("search"); v != "" {
		f.Search = &v
	}
	if v := r.URL.Query().Get("active"); v != "" {
		b := v == "true"
		f.Active = &b
	}
	out, err := h.svc.List(r.Context(), f)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, 200, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	p, err := h.svc.Get(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		apierror.Write(w, r, apierror.NotFound("partner"))
		return
	}
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, 200, p)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid body"))
		return
	}
	p, err := h.svc.Create(r.Context(), in)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	writeOK(w, 201, p)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid body"))
		return
	}
	p, err := h.svc.Update(r.Context(), id, in)
	if errors.Is(err, ErrNotFound) {
		apierror.Write(w, r, apierror.NotFound("partner"))
		return
	}
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	writeOK(w, 200, p)
}

func (h *Handler) del(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	hard := r.URL.Query().Get("hard") == "true"
	if err := h.svc.Delete(r.Context(), id, hard); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(204)
}

func (h *Handler) roles(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	roles, err := h.roleSvc.AttachedRoles(r.Context(), id)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, 200, map[string]any{"partner_id": id, "roles": roles})
}

func (h *Handler) listBank(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	out, err := h.svc.ListBankAccounts(r.Context(), id)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, 200, out)
}

func (h *Handler) createBank(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	var in BankAccountInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid body"))
		return
	}
	b, err := h.svc.CreateBankAccount(r.Context(), id, in)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	writeOK(w, 201, b)
}

func (h *Handler) updateBank(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	bid, _ := idParam(r, "bank_id")
	var in BankAccountInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid body"))
		return
	}
	b, err := h.svc.UpdateBankAccount(r.Context(), id, bid, in)
	if errors.Is(err, ErrNotFound) {
		apierror.Write(w, r, apierror.NotFound("bank account"))
		return
	}
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	writeOK(w, 200, b)
}

func (h *Handler) deleteBank(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	bid, _ := idParam(r, "bank_id")
	hard := r.URL.Query().Get("hard") == "true"
	if err := h.svc.DeleteBankAccount(r.Context(), id, bid, hard); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(204)
}

func (h *Handler) setDefaultBank(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	bid, _ := idParam(r, "bank_id")
	if err := h.svc.SetDefaultBankAccount(r.Context(), id, bid); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("bank account"))
			return
		}
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, 200, map[string]bool{"set_default": true})
}
