package document

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SearchSync upserts plain-text representation of a document into
// sp3_document_search for FTS. Called by the import worker (post-OCR)
// and by snapshot creation hooks.
type SearchSync struct{ db *pgxpool.Pool }

func NewSearchSync(db *pgxpool.Pool) *SearchSync { return &SearchSync{db: db} }

// UpsertSearchText writes the given plain text for a document.
func (s *SearchSync) UpsertSearchText(ctx context.Context, docID int64, text string) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO sp3_document_search (document_id, body_text)
		VALUES ($1, $2)
		ON CONFLICT (document_id) DO UPDATE
		SET body_text = EXCLUDED.body_text, updated_at = now()
	`, docID, text)
	return err
}

// SyncFromBodyJSON walks a TipTap doc JSON and joins all text nodes,
// then upserts. Useful from snapshot creation paths.
func (s *SearchSync) SyncFromBodyJSON(ctx context.Context, docID int64, body json.RawMessage) error {
	return s.UpsertSearchText(ctx, docID, ExtractText(body))
}

// ExtractText walks any TipTap-like JSON tree and concatenates every
// `text` field found at any depth, separated by single spaces.
func ExtractText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var node any
	if err := json.Unmarshal(raw, &node); err != nil {
		return ""
	}
	var b strings.Builder
	walk(node, &b)
	return strings.TrimSpace(b.String())
}

func walk(node any, b *strings.Builder) {
	switch v := node.(type) {
	case map[string]any:
		if t, ok := v["type"].(string); ok && t == "text" {
			if s, ok := v["text"].(string); ok {
				if b.Len() > 0 {
					b.WriteString(" ")
				}
				b.WriteString(s)
			}
		}
		if content, ok := v["content"].([]any); ok {
			for _, child := range content {
				walk(child, b)
			}
		}
	case []any:
		for _, child := range v {
			walk(child, b)
		}
	}
}
