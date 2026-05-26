// Package ocr defines the pluggable OCR provider abstraction used by the
// import pipeline. Each implementation translates a PDF + skip-page mask
// into per-page text. Concrete implementations live in sibling files.
package ocr

import "context"

// TextPage is a single page's extracted content. Markdown is the
// provider's structured representation if it returns one (e.g. Mistral);
// otherwise it mirrors Text.
type TextPage struct {
	PageIndex int    // 0-based
	Text      string
	Markdown  string
}

// Provider extracts text from a PDF. PDFs are passed as raw bytes (already
// in memory — Phase 1 max file size is 50MB which fits).
//
// skipPages indicates pages where native text-extract already succeeded;
// implementations MUST NOT include those pages in the result and SHOULD
// avoid paying API costs for them (e.g. by slicing the PDF or signalling
// the provider to skip).
type Provider interface {
	Name() string
	OCR(ctx context.Context, pdf []byte, skipPages map[int]bool) ([]TextPage, error)
}
