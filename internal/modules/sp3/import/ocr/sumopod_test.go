package ocr

import (
	"context"
	"strings"
	"testing"
)

func TestSumopodProvider_Name(t *testing.T) {
	p := NewSumopodProvider("", "", "")
	if p.Name() != "sumopod" {
		t.Fatalf("name = %q", p.Name())
	}
}

func TestSumopodProvider_DefaultsApplied(t *testing.T) {
	p := NewSumopodProvider("k", "", "")
	if p.BaseURL != "https://ai.sumopod.com/v1" || p.Model != "gpt-4o" {
		t.Fatalf("defaults wrong: %q %q", p.BaseURL, p.Model)
	}
}

func TestSumopodProvider_NoAPIKey_Errors(t *testing.T) {
	p := NewSumopodProvider("", "", "")
	_, err := p.OCR(context.Background(), []byte("dummy"), nil)
	if err == nil || !strings.Contains(err.Error(), "API key not configured") {
		t.Fatalf("want API key error, got %v", err)
	}
}
