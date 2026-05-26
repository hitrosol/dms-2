package sp3import

import (
	"encoding/json"
	"strings"
	"testing"

	"dms-2/internal/modules/sp3/import/ocr"
)

func TestBuildBodyJSON_SplitsParagraphs(t *testing.T) {
	pages := []ocr.TextPage{
		{PageIndex: 0, Text: "Hello\n\nWorld"},
		{PageIndex: 1, Text: ""},
	}
	body := buildBodyJSON(pages)
	b, _ := json.Marshal(body)
	s := string(b)
	if !strings.Contains(s, `"text":"Hello"`) || !strings.Contains(s, `"text":"World"`) {
		t.Fatalf("body json missing text: %s", s)
	}
}

func TestBuildBodyJSON_EmptyPageBecomesEmptyParagraph(t *testing.T) {
	pages := []ocr.TextPage{
		{PageIndex: 0, Text: ""},
	}
	body := buildBodyJSON(pages)
	b, _ := json.Marshal(body)
	s := string(b)
	if !strings.Contains(s, `"type":"paragraph"`) {
		t.Fatalf("expected empty paragraph node: %s", s)
	}
	if strings.Contains(s, `"text":`) {
		t.Fatalf("empty page should not have text node: %s", s)
	}
}

func TestBuildBodyJSON_DocRoot(t *testing.T) {
	pages := []ocr.TextPage{{PageIndex: 0, Text: "x"}}
	body := buildBodyJSON(pages)
	if body["type"] != "doc" {
		t.Fatalf("root type = %v", body["type"])
	}
}
