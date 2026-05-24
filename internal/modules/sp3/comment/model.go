package comment

import "time"

// Comment is the persistence + API shape. ListItem nests Replies for top-level
// rows; Replies stays nil/empty when this row is itself a reply.
type Comment struct {
	ID             int64      `json:"id"`
	DocumentID     int64      `json:"document_id"`
	ParentID       *int64     `json:"parent_id,omitempty"`
	AnchorID       *string    `json:"anchor_id,omitempty"`
	AnchorQuote    *string    `json:"anchor_quote,omitempty"`
	AuthorID       int64      `json:"author_id"`
	AuthorUsername string     `json:"author_username"`
	Body           string     `json:"body"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`
	ResolvedBy     *int64     `json:"resolved_by,omitempty"`
	EditedAt       *time.Time `json:"edited_at,omitempty"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	Replies        []Comment  `json:"replies,omitempty"`
}

type CreateInput struct {
	AnchorID    *string `json:"anchor_id" validate:"omitempty,uuid"`
	AnchorQuote *string `json:"anchor_quote" validate:"omitempty,max=1000"`
	ParentID    *int64  `json:"parent_id"`
	Body        string  `json:"body" validate:"required,min=1,max=10000"`
}

type UpdateInput struct {
	Body     *string `json:"body" validate:"omitempty,min=1,max=10000"`
	Resolved *bool   `json:"resolved"`
}
