package email

import (
	"encoding/json"
	"fmt"
)

// mentionPayload is the structured Payload shape for Kind = mention.
// Worker uses it to render the final email body. Coalesce window can append
// to the Mentions slice.
type mentionPayload struct {
	DocumentID    int64          `json:"document_id"`
	DocumentTitle string         `json:"document_title"`
	Mentions      []mentionEntry `json:"mentions"`
}

type mentionEntry struct {
	CommentID   *int64 `json:"comment_id,omitempty"`
	SourceType  string `json:"source_type"`
	Snippet     string `json:"snippet"`
	MentionedBy string `json:"mentioned_by"`
}

// mergeMentionPayload combines an existing pending payload with a new one for
// the same coalesce_key. Returns merged bytes + total mention count.
// prev may be nil (first insert).
func mergeMentionPayload(prev, add json.RawMessage) (json.RawMessage, int, error) {
	var a mentionPayload
	if err := json.Unmarshal(add, &a); err != nil {
		return nil, 0, fmt.Errorf("decode new payload: %w", err)
	}
	if prev == nil {
		return add, len(a.Mentions), nil
	}
	var p mentionPayload
	if err := json.Unmarshal(prev, &p); err != nil {
		return nil, 0, fmt.Errorf("decode prev payload: %w", err)
	}
	p.Mentions = append(p.Mentions, a.Mentions...)
	out, err := json.Marshal(p)
	if err != nil {
		return nil, 0, fmt.Errorf("encode merged: %w", err)
	}
	return out, len(p.Mentions), nil
}

func mentionSubject(count int, docTitle string) string {
	if count <= 1 {
		return fmt.Sprintf("Anda di-mention di [%s]", docTitle)
	}
	return fmt.Sprintf("%d mention baru di [%s]", count, docTitle)
}
