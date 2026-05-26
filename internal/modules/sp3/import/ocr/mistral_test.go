package ocr

import (
	"context"
	"strings"
	"testing"
)

func TestMistralProvider_Name(t *testing.T) {
	p := NewMistralProvider("", "", "")
	if p.Name() != "mistral" {
		t.Fatalf("name = %q, want mistral", p.Name())
	}
}

func TestMistralProvider_DefaultsApplied(t *testing.T) {
	p := NewMistralProvider("k", "", "")
	if p.BaseURL != "https://api.mistral.ai" {
		t.Fatalf("default base url not set: %q", p.BaseURL)
	}
	if p.Model != "mistral-ocr-latest" {
		t.Fatalf("default model not set: %q", p.Model)
	}
}

func TestMarkdownToPlain(t *testing.T) {
	cases := map[string]string{
		"# Title":         "Title",
		"* item":          "item",
		"## Bold heading": "Bold heading",
		"> quote line":    "quote line",
		"line1\nline2":    "line1\nline2",
		"   trimmed   ":   "trimmed",
	}
	for in, want := range cases {
		got := markdownToPlain(in)
		if got != want {
			t.Fatalf("markdownToPlain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMistralProvider_NoAPIKey_ReturnsError(t *testing.T) {
	p := NewMistralProvider("", "", "")
	_, err := p.OCR(context.Background(), []byte("dummy"), nil)
	if err == nil || !strings.Contains(err.Error(), "API key not configured") {
		t.Fatalf("expected API key error, got %v", err)
	}
}
