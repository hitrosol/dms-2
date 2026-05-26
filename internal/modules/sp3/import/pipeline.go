package sp3import

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"dms-2/internal/modules/sp3/import/ocr"
)

// PipelineResult is what the worker persists after a successful run.
type PipelineResult struct {
	Provider          string
	ExtractedText     string
	ExtractedMarkdown string
	PagesTextOnly     int
	PagesOCR          int
	BodyJSON          json.RawMessage // TipTap doc shape
}

// RunPipeline: try native text-extract per page; OCR fallback pages
// without sufficient text. Returns merged result. provider may be nil
// (text-extract only — used when all pages have text).
func RunPipeline(ctx context.Context, pdf []byte, provider ocr.Provider) (*PipelineResult, error) {
	pages, err := ExtractPages(pdf)
	if err != nil {
		return nil, fmt.Errorf("extract pages: %w", err)
	}

	skipMask := map[int]bool{}
	textPages := make([]ocr.TextPage, 0, len(pages))
	for _, ep := range pages {
		if ep.HasText {
			skipMask[ep.PageIndex] = true
			textPages = append(textPages, ocr.TextPage{
				PageIndex: ep.PageIndex,
				Text:      ep.Text,
				Markdown:  ep.Text,
			})
		}
	}

	var ocrPages []ocr.TextPage
	if len(skipMask) < len(pages) {
		if provider == nil {
			return nil, fmt.Errorf("OCR provider required for image pages but none configured")
		}
		ocrPages, err = provider.OCR(ctx, pdf, skipMask)
		if err != nil {
			return nil, fmt.Errorf("provider %s OCR: %w", provider.Name(), err)
		}
	}

	all := append([]ocr.TextPage{}, textPages...)
	all = append(all, ocrPages...)
	sort.Slice(all, func(i, j int) bool { return all[i].PageIndex < all[j].PageIndex })

	textParts := make([]string, 0, len(all))
	mdParts := make([]string, 0, len(all))
	for _, p := range all {
		textParts = append(textParts, p.Text)
		md := p.Markdown
		if md == "" {
			md = p.Text
		}
		mdParts = append(mdParts, md)
	}

	body := buildBodyJSON(all)
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal body: %w", err)
	}

	providerName := ""
	if provider != nil {
		providerName = provider.Name()
	}

	return &PipelineResult{
		Provider:          providerName,
		ExtractedText:     strings.TrimSpace(strings.Join(textParts, "\n\n")),
		ExtractedMarkdown: strings.TrimSpace(strings.Join(mdParts, "\n\n---\n\n")),
		PagesTextOnly:     len(textPages),
		PagesOCR:          len(ocrPages),
		BodyJSON:          bodyBytes,
	}, nil
}

// buildBodyJSON returns a TipTap doc with one paragraph per page (split
// by blank lines within page → multiple paragraphs). Empty pages are
// emitted as a single empty paragraph to preserve page-count anchoring.
func buildBodyJSON(pages []ocr.TextPage) map[string]any {
	content := []map[string]any{}
	for _, p := range pages {
		text := strings.TrimSpace(p.Text)
		if text == "" {
			content = append(content, map[string]any{"type": "paragraph"})
			continue
		}
		for _, para := range strings.Split(text, "\n\n") {
			para = strings.TrimSpace(para)
			if para == "" {
				continue
			}
			content = append(content, map[string]any{
				"type":    "paragraph",
				"content": []map[string]any{{"type": "text", "text": para}},
			})
		}
	}
	return map[string]any{"type": "doc", "content": content}
}
