package ocr

import (
	"errors"
	"os"
	"testing"
)

func TestNewProvider_Unknown(t *testing.T) {
	_, err := NewProvider("does-not-exist")
	if !errors.Is(err, ErrProviderNotFound) {
		t.Fatalf("want ErrProviderNotFound, got %v", err)
	}
}

func TestNewProvider_NoKey(t *testing.T) {
	t.Setenv("MISTRAL_API_KEY", "")
	_, err := NewProvider("mistral")
	if !errors.Is(err, ErrProviderNotConfigured) {
		t.Fatalf("want ErrProviderNotConfigured, got %v", err)
	}
}

func TestNewProvider_WithKey(t *testing.T) {
	t.Setenv("MISTRAL_API_KEY", "test-key")
	p, err := NewProvider("mistral")
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if p.Name() != "mistral" {
		t.Fatalf("got %q", p.Name())
	}
}

func TestAvailableProviders(t *testing.T) {
	os.Unsetenv("MISTRAL_API_KEY")
	os.Unsetenv("ANTHROPIC_API_KEY")
	os.Unsetenv("SUMOPOD_API_KEY")
	if len(AvailableProviders()) != 0 {
		t.Fatalf("expected empty, got %v", AvailableProviders())
	}
	t.Setenv("MISTRAL_API_KEY", "x")
	got := AvailableProviders()
	if len(got) != 1 || got[0] != "mistral" {
		t.Fatalf("expected [mistral], got %v", got)
	}
}

func TestDefaultProviderName(t *testing.T) {
	os.Unsetenv("SP3_OCR_PROVIDER")
	if DefaultProviderName() != "mistral" {
		t.Fatal("default wrong")
	}
	t.Setenv("SP3_OCR_PROVIDER", "claude")
	if DefaultProviderName() != "claude" {
		t.Fatal("override not applied")
	}
}
