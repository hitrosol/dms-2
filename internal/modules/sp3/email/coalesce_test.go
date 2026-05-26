package email

import (
	"encoding/json"
	"testing"
)

func TestMergePayload_FirstAndAppend(t *testing.T) {
	prev := json.RawMessage(`{"mentions":[{"comment_id":1}]}`)
	add := json.RawMessage(`{"mentions":[{"comment_id":2}]}`)
	merged, count, err := mergeMentionPayload(prev, add)
	if err != nil {
		t.Fatalf("merge err: %v", err)
	}
	if count != 2 {
		t.Fatalf("count=%d want 2", count)
	}
	var got struct {
		Mentions []struct{ CommentID int64 `json:"comment_id"` } `json:"mentions"`
	}
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got.Mentions) != 2 || got.Mentions[0].CommentID != 1 || got.Mentions[1].CommentID != 2 {
		t.Fatalf("merged content unexpected: %s", merged)
	}
}

func TestMergePayload_FirstInsertOnly(t *testing.T) {
	add := json.RawMessage(`{"mentions":[{"comment_id":7}]}`)
	merged, count, err := mergeMentionPayload(nil, add)
	if err != nil {
		t.Fatalf("merge err: %v", err)
	}
	if count != 1 {
		t.Fatalf("count=%d want 1", count)
	}
	if string(merged) != string(add) {
		t.Fatalf("got %s want %s", merged, add)
	}
}

func TestMergeSubject(t *testing.T) {
	if s := mentionSubject(1, "Kebijakan ABC"); s != "Anda di-mention di [Kebijakan ABC]" {
		t.Fatalf("single subject: %q", s)
	}
	if s := mentionSubject(3, "Kebijakan ABC"); s != "3 mention baru di [Kebijakan ABC]" {
		t.Fatalf("multi subject: %q", s)
	}
}
