package audit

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

type Handler struct {
	repo *Repository
	az   Authorizer
}

func NewHandler(repo *Repository, az Authorizer) *Handler {
	return &Handler{repo: repo, az: az}
}

func (h *Handler) Mount(r chi.Router) {
	r.Get("/audit", h.list)
}

type listEnvelope struct {
	Data []responseRow  `json:"data"`
	Meta map[string]any `json:"meta"`
}

type responseRow struct {
	ID          int64           `json:"id"`
	OccurredAt  string          `json:"occurred_at"`
	Actor       *actorRef       `json:"actor,omitempty"`
	WorkspaceID *int64          `json:"workspace_id,omitempty"`
	DocumentID  *int64          `json:"document_id,omitempty"`
	Action      string          `json:"action"`
	TargetKind  *string         `json:"target_kind,omitempty"`
	TargetID    *int64          `json:"target_id,omitempty"`
	Metadata    json.RawMessage `json:"metadata,omitempty"`
	Success     bool            `json:"success"`
}

type actorRef struct {
	ID       *int64  `json:"id,omitempty"`
	Username *string `json:"username,omitempty"`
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

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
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
	docID, err := parseInt64Q(q.Get("document_id"))
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid document_id"))
		return
	}
	actorID, err := parseInt64Q(q.Get("actor_user_id"))
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid actor_user_id"))
		return
	}

	params, err := Authorize(r.Context(), h.az, QueryRequest{
		CallerID:    uid,
		WorkspaceID: wsID,
		DocumentID:  docID,
		ActorUserID: actorID,
	})
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			apierror.Write(w, r, apierror.Forbidden("audit not accessible with these filters"))
			return
		}
		apierror.Write(w, r, apierror.Internal(err))
		return
	}

	if a := q.Get("action"); a != "" {
		params.Action = a
	}
	if p := q.Get("action_prefix"); p != "" {
		params.ActionPrefix = p
	}
	if s := q.Get("from"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			params.From = &t
		}
	}
	if s := q.Get("to"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			params.To = &t
		}
	}
	if s := q.Get("cursor"); s != "" {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			params.Cursor = n
		}
	}
	if s := q.Get("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			params.Limit = n
		}
	}

	rows, err := h.repo.List(r.Context(), params)
	if err != nil {
		apierror.Write(w, r, apierror.Internal(err))
		return
	}

	data := make([]responseRow, 0, len(rows))
	for _, row := range rows {
		rr := responseRow{
			ID:          row.ID,
			OccurredAt:  row.OccurredAt.Format(time.RFC3339Nano),
			WorkspaceID: row.WorkspaceID,
			DocumentID:  row.DocumentID,
			Action:      row.Action,
			TargetKind:  row.TargetKind,
			TargetID:    row.TargetID,
			Metadata:    row.Metadata,
			Success:     row.Success,
		}
		if row.ActorUserID != nil || row.ActorUsername != nil {
			rr.Actor = &actorRef{ID: row.ActorUserID, Username: row.ActorUsername}
		}
		data = append(data, rr)
	}

	effectiveLimit := params.Limit
	if effectiveLimit <= 0 {
		effectiveLimit = 50
	}
	next := ""
	if len(rows) == effectiveLimit {
		next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(listEnvelope{
		Data: data,
		Meta: map[string]any{"next_cursor": next},
	})
}
