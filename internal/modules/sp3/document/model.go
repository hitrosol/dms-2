// Package document implements the SP3 document submodule: document
// metadata, Yjs-backed working content, op log, and named snapshots.
package document

import (
	"encoding/json"
	"time"
)

type Document struct {
	ID                int64     `json:"id"`
	WorkspaceID       int64     `json:"workspace_id"`
	Title             string    `json:"title"`
	Type              string    `json:"type"`
	DocumentNumber    *string   `json:"document_number,omitempty"`
	Status            string    `json:"status"`
	YjsStateCache     []byte    `json:"-"`                          // never sent in REST list response
	YjsCacheUpdateID  *int64    `json:"-"`
	ActiveEditorCount int       `json:"active_editor_count"`
	IsFavorite        bool      `json:"is_favorite"` // per-current-user; only populated by workspace doc list
	CreatedAt         time.Time `json:"created_at"`
	CreatedBy         *int64    `json:"created_by,omitempty"`
	UpdatedAt         time.Time `json:"updated_at"`
	UpdatedBy         *int64    `json:"updated_by,omitempty"`
}

type CreateInput struct {
	Title string `json:"title" validate:"required,min=1,max=500"`
	Type  string `json:"type"  validate:"required,oneof=kebijakan sop juknis"`
}

// UpdateInput now only carries metadata owned by the REST layer.
// Content is owned by Hocuspocus (Yjs CRDT updates streamed via WS).
type UpdateInput struct {
	Title *string `json:"title,omitempty" validate:"omitempty,min=1,max=500"`
}

// DocumentLoad is the response payload for /document/{id}/load — metadata
// plus the Yjs state needed to bootstrap the editor without waiting for WS.
type DocumentLoad struct {
	Document *Document `json:"document"`
	YjsState []byte    `json:"yjs_state"`   // marshals to base64 by Go default
}

// Snapshot is a stored milestone version of a document, with both binary
// Yjs state (for resume/restore) and materialized TipTap JSON (for audit
// and rendering without a Yjs runtime).
type Snapshot struct {
	ID             int64           `json:"id"`
	DocumentID     int64           `json:"document_id"`
	TakenBy        int64           `json:"taken_by"`
	TakenAt        time.Time       `json:"taken_at"`
	Kind           string          `json:"kind"`              // manual | transition | auto
	Label          *string         `json:"label,omitempty"`
	WorkflowStatus string          `json:"workflow_status"`
	YjsState       []byte          `json:"yjs_state,omitempty"`
	ContentJSON    json.RawMessage `json:"content_json"`
	LastUpdateID   *int64          `json:"last_update_id,omitempty"`
	TransitionNote *string         `json:"transition_note,omitempty"`
}

// SnapshotContributor is a user who authored at least one op-log update in
// the window covered by this snapshot (between the previous snapshot's
// last_update_id and this one's). Surfaced so the history list can show who
// participated in the changes captured by each version.
type SnapshotContributor struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
}

// SnapshotSummary is the lighter row returned by list endpoints — no payload.
type SnapshotSummary struct {
	ID              int64                 `json:"id"`
	TakenBy         int64                 `json:"taken_by"`
	TakenByUsername string                `json:"taken_by_username"`
	TakenAt         time.Time             `json:"taken_at"`
	Kind            string                `json:"kind"`
	Label           *string               `json:"label,omitempty"`
	TransitionNote  *string               `json:"transition_note,omitempty"`
	WorkflowStatus  string                `json:"workflow_status"`
	Contributors    []SnapshotContributor `json:"contributors"`
}

// CreateSnapshotInput is the body accepted by the snapshot endpoint.
// Kind defaults to "manual" if empty.
type CreateSnapshotInput struct {
	Label *string `json:"label" validate:"omitempty,max=255"`
	Kind  string  `json:"kind"  validate:"omitempty,oneof=manual transition auto"`
}
