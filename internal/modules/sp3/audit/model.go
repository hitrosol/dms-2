// Package audit implements the SP3 audit log (F14). Captures every user
// action across the SP3 module — document CRUD, workflow transitions,
// workspace + membership + role changes, comments, acks, templates.
//
// Logging is sync best-effort: failures log via slog.Error and never
// propagate to the action caller. Action commits are not gated on audit
// success.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"time"
)

var (
	ErrNotFound  = errors.New("audit: not found")
	ErrForbidden = errors.New("audit: forbidden")
)

// Entry is the in-process action descriptor. Service.Log() augments it with
// actor, IP, UA from context before insert.
type Entry struct {
	WorkspaceID  *int64
	DocumentID   *int64
	Action       string
	TargetKind   string
	TargetID     *int64
	Metadata     map[string]any
	Success      bool
	ErrorMessage string
}

// Row is the persisted form returned by Repository.List for the handler.
type Row struct {
	ID            int64           `json:"id"`
	OccurredAt    time.Time       `json:"occurred_at"`
	ActorUserID   *int64          `json:"-"`
	ActorUsername *string         `json:"-"`
	WorkspaceID   *int64          `json:"workspace_id,omitempty"`
	DocumentID    *int64          `json:"document_id,omitempty"`
	Action        string          `json:"action"`
	TargetKind    *string         `json:"target_kind,omitempty"`
	TargetID      *int64          `json:"target_id,omitempty"`
	Metadata      json.RawMessage `json:"metadata,omitempty"`
	IPAddress     *net.IP         `json:"-"`
	UserAgent     *string         `json:"-"`
	Success       bool            `json:"success"`
	ErrorMessage  *string         `json:"error_message,omitempty"`
}

// ListParams is the filter / pagination contract for Repository.List.
type ListParams struct {
	WorkspaceID  *int64
	WorkspaceIDs []int64 // for global queries scoped to caller's admin_sp3 workspaces
	DocumentID   *int64
	ActorUserID  *int64
	ActionPrefix string // matches action LIKE prefix% when non-empty
	Action       string // exact-match when non-empty
	From         *time.Time
	To           *time.Time
	Cursor       int64 // last id from prior page; 0 = first page
	Limit        int
}

// Logger is the narrow interface domain packages depend on. The concrete
// audit.Service satisfies it. Domain packages declare their own copy of
// this interface to avoid import cycles.
type Logger interface {
	Log(ctx context.Context, entry Entry)
}
