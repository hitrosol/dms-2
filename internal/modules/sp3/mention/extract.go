package mention

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ExtractMentionedUserIDs returns the unique mentioned user IDs in document
// (ProseMirror) JSON. Stable order is not guaranteed but each ID appears at
// most once. Returns ([], nil) when no mentions are present.
func ExtractMentionedUserIDs(body []byte) ([]int64, error) {
	var doc ProseDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("decode body: %w", err)
	}
	seen := make(map[int64]struct{})
	var walk func(n ProseNode)
	walk = func(n ProseNode) {
		if n.Type == "mention" {
			var attrs MentionAttrs
			if err := json.Unmarshal(n.Attrs, &attrs); err == nil {
				if id, err := attrs.UserID.Int64(); err == nil && id > 0 {
					seen[id] = struct{}{}
				}
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	for _, c := range doc.Content {
		walk(c)
	}
	out := make([]int64, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	return out, nil
}

// ExtractSnippet returns a flattened plain-text representation (text +
// "@label" for mention nodes), truncated to `max` runes with a trailing
// ellipsis when truncated. Used to render email/notification preview.
func ExtractSnippet(body []byte, max int) (string, error) {
	var rawDoc struct {
		Type    string            `json:"type"`
		Content []json.RawMessage `json:"content,omitempty"`
	}
	if err := json.Unmarshal(body, &rawDoc); err != nil {
		return "", fmt.Errorf("decode body: %w", err)
	}
	var b strings.Builder
	var walk func(raw json.RawMessage)
	walk = func(raw json.RawMessage) {
		var n struct {
			Type    string            `json:"type"`
			Attrs   json.RawMessage   `json:"attrs,omitempty"`
			Text    string            `json:"text,omitempty"`
			Content []json.RawMessage `json:"content,omitempty"`
		}
		if err := json.Unmarshal(raw, &n); err != nil {
			return
		}
		switch n.Type {
		case "text":
			b.WriteString(n.Text)
		case "mention":
			var attrs MentionAttrs
			if err := json.Unmarshal(n.Attrs, &attrs); err == nil && attrs.Label != "" {
				b.WriteString("@" + attrs.Label)
			}
		case "hardBreak":
			b.WriteString("\n")
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	// Only walk the first top-level block to produce a single-paragraph snippet.
	if len(rawDoc.Content) > 0 {
		walk(rawDoc.Content[0])
	}

	s := b.String()
	if utf8.RuneCountInString(s) <= max {
		return s, nil
	}
	count := 0
	for i := range s {
		if count == max {
			return s[:i] + "…", nil
		}
		count++
	}
	return s, nil
}
