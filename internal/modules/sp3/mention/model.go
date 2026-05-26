// Package mention manages SP3 @mention rows. Mentions are extracted from
// comment bodies (JSON) and from document body changes (sidecar-emitted),
// then persisted to sp3_mention with a UNIQUE (source_type, source_id,
// mentioned_user) constraint so re-application is idempotent.
package mention

import (
	"encoding/json"
	"time"
)

type SourceType string

const (
	SourceComment  SourceType = "comment"
	SourceDocument SourceType = "document"
)

type Mention struct {
	ID            int64
	DocumentID    int64
	SourceType    SourceType
	SourceID      int64
	MentionedUser int64
	MentionedBy   *int64
	CreatedAt     time.Time
	RevokedAt     *time.Time
	SeenAt        *time.Time
	EmailQueuedAt *time.Time
}

// ForMeItem is the GET /document/{id}/mentions/me item shape.
type ForMeItem struct {
	ID                    int64      `json:"id"`
	CommentID             *int64     `json:"comment_id,omitempty"`
	SourceType            SourceType `json:"source_type"`
	MentionedByUsername   *string    `json:"mentioned_by_username,omitempty"`
	Snippet               string     `json:"snippet"`
	CreatedAt             time.Time  `json:"created_at"`
	SeenAt                *time.Time `json:"seen_at,omitempty"`
}

// ProseDoc is the minimal ProseMirror shape we walk to find mention nodes.
// Tolerant: unknown attrs ignored, missing content treated as empty array.
type ProseDoc struct {
	Type    string      `json:"type"`
	Content []ProseNode `json:"content,omitempty"`
}

type ProseNode struct {
	Type    string          `json:"type"`
	Attrs   json.RawMessage `json:"attrs,omitempty"`
	Content []ProseNode     `json:"content,omitempty"`
}

type MentionAttrs struct {
	UserID json.Number `json:"user_id"`
	Label  string      `json:"label,omitempty"` // username at time of mention; advisory only
}
