package ocr

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// MistralProvider implements OCR via Mistral's hosted OCR API.
type MistralProvider struct {
	APIKey  string
	BaseURL string // defaults to https://api.mistral.ai
	Model   string // defaults to "mistral-ocr-latest"
	client  *http.Client
}

func NewMistralProvider(apiKey, baseURL, model string) *MistralProvider {
	if baseURL == "" {
		baseURL = "https://api.mistral.ai"
	}
	if model == "" {
		model = "mistral-ocr-latest"
	}
	return &MistralProvider{
		APIKey:  apiKey,
		BaseURL: baseURL,
		Model:   model,
		client:  &http.Client{Timeout: 300 * time.Second},
	}
}

func (p *MistralProvider) Name() string { return "mistral" }

type mistralOCRRequest struct {
	Model    string          `json:"model"`
	Document mistralDocument `json:"document"`
}

type mistralDocument struct {
	Type        string `json:"type"`
	DocumentURL string `json:"document_url"`
}

type mistralOCRResponse struct {
	Pages []struct {
		Index    int    `json:"index"`
		Markdown string `json:"markdown"`
	} `json:"pages"`
}

func (p *MistralProvider) OCR(ctx context.Context, pdf []byte, skipPages map[int]bool) ([]TextPage, error) {
	if p.APIKey == "" {
		return nil, fmt.Errorf("mistral: API key not configured")
	}

	dataURI := "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(pdf)

	body := mistralOCRRequest{
		Model: p.Model,
		Document: mistralDocument{
			Type:        "document_url",
			DocumentURL: dataURI,
		},
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("mistral marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/v1/ocr", bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mistral request: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("mistral status %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed mistralOCRResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("mistral parse: %w", err)
	}

	out := make([]TextPage, 0, len(parsed.Pages))
	for _, pg := range parsed.Pages {
		if skipPages != nil && skipPages[pg.Index] {
			continue
		}
		out = append(out, TextPage{
			PageIndex: pg.Index,
			Text:      markdownToPlain(pg.Markdown),
			Markdown:  pg.Markdown,
		})
	}
	return out, nil
}

// markdownToPlain strips common markdown markers leaving readable text.
// Best-effort — used for the body_json plain-paragraph layout and the
// FTS body_text column.
func markdownToPlain(md string) string {
	lines := strings.Split(md, "\n")
	for i, line := range lines {
		l := strings.TrimLeft(line, " #*->")
		l = strings.TrimSpace(l)
		lines[i] = l
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
