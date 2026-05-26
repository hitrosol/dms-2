package ocr

import (
	"errors"
	"os"
)

var ErrProviderNotFound = errors.New("ocr: provider not found")
var ErrProviderNotConfigured = errors.New("ocr: provider not configured")

// AvailableProviders returns names of providers whose required env keys
// are set.
func AvailableProviders() []string {
	out := []string{}
	if os.Getenv("MISTRAL_API_KEY") != "" {
		out = append(out, "mistral")
	}
	if os.Getenv("ANTHROPIC_API_KEY") != "" {
		out = append(out, "claude")
	}
	if os.Getenv("SUMOPOD_API_KEY") != "" {
		out = append(out, "sumopod")
	}
	return out
}

// NewProvider returns the named provider configured from env. Returns
// ErrProviderNotConfigured if the required env key is missing.
func NewProvider(name string) (Provider, error) {
	switch name {
	case "mistral":
		key := os.Getenv("MISTRAL_API_KEY")
		if key == "" {
			return nil, ErrProviderNotConfigured
		}
		return NewMistralProvider(key, os.Getenv("MISTRAL_BASE_URL"), os.Getenv("MISTRAL_MODEL")), nil
	case "claude":
		key := os.Getenv("ANTHROPIC_API_KEY")
		if key == "" {
			return nil, ErrProviderNotConfigured
		}
		return NewClaudeProvider(key, os.Getenv("ANTHROPIC_BASE_URL"), os.Getenv("ANTHROPIC_MODEL")), nil
	case "sumopod":
		key := os.Getenv("SUMOPOD_API_KEY")
		if key == "" {
			return nil, ErrProviderNotConfigured
		}
		return NewSumopodProvider(key, os.Getenv("SUMOPOD_BASE_URL"), os.Getenv("SUMOPOD_VISION_MODEL")), nil
	default:
		return nil, ErrProviderNotFound
	}
}

// DefaultProviderName returns SP3_OCR_PROVIDER env or "mistral" fallback.
func DefaultProviderName() string {
	if v := os.Getenv("SP3_OCR_PROVIDER"); v != "" {
		return v
	}
	return "mistral"
}
