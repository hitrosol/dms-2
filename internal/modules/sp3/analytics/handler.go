package analytics

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Mount(r chi.Router) {
	r.Get("/analytics/summary", h.summary)
}

func parseInt64Q(q string) (*int64, error) {
	if q == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(q, 10, 64)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func parseTimeQ(q string) *time.Time {
	if q == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, q)
	if err != nil {
		return nil
	}
	return &t
}

func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	q := r.URL.Query()
	wsID, err := parseInt64Q(q.Get("workspace_id"))
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace_id"))
		return
	}
	from := parseTimeQ(q.Get("from"))
	to := parseTimeQ(q.Get("to"))

	summary, err := h.svc.Summary(r.Context(), uid, wsID, from, to)
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			apierror.Write(w, r, apierror.Forbidden("analytics not accessible"))
			return
		}
		apierror.Write(w, r, apierror.Internal(err))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(summary)
}
