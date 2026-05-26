package document

import (
	"encoding/json"
	"testing"
)

func TestExtractText_Flat(t *testing.T) {
	body := json.RawMessage(`{"type":"doc","content":[
		{"type":"paragraph","content":[{"type":"text","text":"hello"},{"type":"text","text":"world"}]}
	]}`)
	if got := ExtractText(body); got != "hello world" {
		t.Fatalf("got %q", got)
	}
}

func TestExtractText_Nested(t *testing.T) {
	body := json.RawMessage(`{"type":"doc","content":[
		{"type":"bulletList","content":[
			{"type":"listItem","content":[
				{"type":"paragraph","content":[{"type":"text","text":"item1"}]}
			]}
		]}
	]}`)
	if got := ExtractText(body); got != "item1" {
		t.Fatalf("got %q", got)
	}
}

func TestExtractText_EmptyOrInvalid(t *testing.T) {
	if got := ExtractText(json.RawMessage(``)); got != "" {
		t.Fatal("empty")
	}
	if got := ExtractText(json.RawMessage(`null`)); got != "" {
		t.Fatal("null")
	}
}
