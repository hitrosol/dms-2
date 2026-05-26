package comment

import (
	"encoding/json"
	"time"
)

// ReactionUser is one of the users who applied a particular emoji on a
// comment — surfaced so the UI can show "Reacted by: …" on hover.
type ReactionUser struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
}

// Reaction is the aggregated view over `sp3_comment_reaction` for one (comment,
// emoji): how many users picked it, whether the requesting user is among them
// (so the UI can highlight self-reactions), and the list of usernames.
type Reaction struct {
	Emoji       string         `json:"emoji"`
	Count       int            `json:"count"`
	ReactedByMe bool           `json:"reacted_by_me"`
	Users       []ReactionUser `json:"users"`
}

// Comment is the persistence + API shape. ListItem nests Replies for top-level
// rows; Replies stays nil/empty when this row is itself a reply.
type Comment struct {
	ID             int64           `json:"id"`
	DocumentID     int64           `json:"document_id"`
	ParentID       *int64          `json:"parent_id,omitempty"`
	AnchorID       *string         `json:"anchor_id,omitempty"`
	AnchorQuote    *string         `json:"anchor_quote,omitempty"`
	AuthorID       int64           `json:"author_id"`
	AuthorUsername string          `json:"author_username"`
	BodyJSON       json.RawMessage `json:"body_json"`
	BodyText       string          `json:"body_text"` // server-rendered plaintext fallback
	ResolvedAt     *time.Time      `json:"resolved_at,omitempty"`
	ResolvedBy     *int64          `json:"resolved_by,omitempty"`
	EditedAt       *time.Time      `json:"edited_at,omitempty"`
	DeletedAt      *time.Time      `json:"deleted_at,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	Reactions      []Reaction      `json:"reactions"`
	Replies        []Comment       `json:"replies,omitempty"`
}

// AllowedEmojis is the closed set the API accepts. Kept small to avoid emoji
// creep; expand only if real user feedback warrants.
var AllowedEmojis = map[string]bool{
	"👍": true, "❤️": true, "😄": true, "🎉": true, "😕": true, "👀": true,
}

type CreateInput struct {
	AnchorID    *string         `json:"anchor_id" validate:"omitempty,uuid"`
	AnchorQuote *string         `json:"anchor_quote" validate:"omitempty,max=1000"`
	ParentID    *int64          `json:"parent_id"`
	BodyJSON    json.RawMessage `json:"body_json" validate:"required"`
}

type UpdateInput struct {
	BodyJSON *json.RawMessage `json:"body_json"`
	Resolved *bool            `json:"resolved"`
}
