package sp3import

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"

	"github.com/ledongthuc/pdf"
)

// ExtractedPage is one page's native (no-OCR) extracted text.
type ExtractedPage struct {
	PageIndex int // 0-based
	Text      string
	HasText   bool // true when extracted plain text length >= MinChars after trimming
}

// MinCharsForText is the threshold below which a page is considered
// "image-only" and queued for OCR. Tuned to skip pages with only a
// page-number footer or stray glyph.
const MinCharsForText = 20

// ExtractPages opens a PDF from raw bytes and returns one ExtractedPage
// per page. Pages where text-extract failed get HasText=false; caller
// decides to OCR those.
func ExtractPages(pdfBytes []byte) ([]ExtractedPage, error) {
	r, err := pdf.NewReader(bytes.NewReader(pdfBytes), int64(len(pdfBytes)))
	if err != nil {
		return nil, fmt.Errorf("pdf open: %w", err)
	}
	n := r.NumPage()
	out := make([]ExtractedPage, 0, n)
	for i := 1; i <= n; i++ {
		page := r.Page(i)
		text, err := page.GetPlainText(nil)
		if err != nil || text == "" {
			out = append(out, ExtractedPage{PageIndex: i - 1, Text: "", HasText: false})
			continue
		}
		trimmed := strings.TrimSpace(text)
		// Filter pages whose "text" is essentially whitespace or punctuation —
		// ledongthuc/pdf sometimes returns garbled output for scanned pages.
		if countLetters(trimmed) < MinCharsForText {
			out = append(out, ExtractedPage{PageIndex: i - 1, Text: trimmed, HasText: false})
			continue
		}
		out = append(out, ExtractedPage{PageIndex: i - 1, Text: trimmed, HasText: true})
	}
	return out, nil
}

func countLetters(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}
