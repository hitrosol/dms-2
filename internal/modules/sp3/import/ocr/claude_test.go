package ocr

import (
	"context"
	"strings"
	"testing"
)

func TestClaudeProvider_Name(t *testing.T) {
	p := NewClaudeProvider("", "", "")
	if p.Name() != "claude" {
		t.Fatalf("name = %q", p.Name())
	}
}

func TestClaudeProvider_DefaultsApplied(t *testing.T) {
	p := NewClaudeProvider("k", "", "")
	if p.BaseURL != "https://api.anthropic.com" || p.Model != "claude-3-5-sonnet-latest" {
		t.Fatalf("defaults wrong: %q %q", p.BaseURL, p.Model)
	}
}

func TestClaudeProvider_NoAPIKey_Errors(t *testing.T) {
	p := NewClaudeProvider("", "", "")
	_, err := p.OCR(context.Background(), []byte("dummy"), nil)
	if err == nil || !strings.Contains(err.Error(), "API key not configured") {
		t.Fatalf("want API key error, got %v", err)
	}
}
