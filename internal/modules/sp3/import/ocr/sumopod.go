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

// SumopodProvider talks to Sumopod, an Indonesian AI gateway with an
// OpenAI-compatible Chat Completions API. Vision input takes images as
// data: URIs in image_url content blocks. We render PDF pages to PNG
// first via ghostscript, then bundle them into one chat call.
type SumopodProvider struct {
	APIKey  string
	BaseURL string // e.g. "https://ai.sumopod.com/v1"
	Model   string // vision model name, e.g. "gpt-4o"
	client  *http.Client
}

func NewSumopodProvider(apiKey, baseURL, model string) *SumopodProvider {
	if baseURL == "" {
		baseURL = "https://ai.sumopod.com/v1"
	}
	if model == "" {
		model = "gpt-4o"
	}
	return &SumopodProvider{
		APIKey: apiKey, BaseURL: baseURL, Model: model,
		client: &http.Client{Timeout: 600 * time.Second},
	}
}

func (p *SumopodProvider) Name() string { return "sumopod" }

type openaiChatReq struct {
	Model     string      `json:"model"`
	Messages  []openaiMsg `json:"messages"`
	MaxTokens int         `json:"max_tokens"`
}

type openaiMsg struct {
	Role    string        `json:"role"`
	Content []openaiBlock `json:"content"`
}

type openaiBlock struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	ImageURL *openaiImageURL `json:"image_url,omitempty"`
}

type openaiImageURL struct {
	URL string `json:"url"`
}

type openaiChatResp struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

func (p *SumopodProvider) OCR(ctx context.Context, pdf []byte, skipPages map[int]bool) ([]TextPage, error) {
	if p.APIKey == "" {
		return nil, fmt.Errorf("sumopod: API key not configured")
	}
	pngs, err := RenderPDFPagesToPNG(ctx, pdf)
	if err != nil {
		return nil, fmt.Errorf("sumopod render: %w", err)
	}

	blocks := []openaiBlock{
		{Type: "text", Text: "You are an OCR engine. For each page image below, " +
			"emit the page text in markdown (preserve headings, lists, tables). " +
			"Separate pages with the literal token: " + pageDelimiter + ". " +
			"Do not add commentary. Start with page 1 content directly."},
	}
	pageIndices := []int{}
	for i, png := range pngs {
		if skipPages != nil && skipPages[i] {
			continue
		}
		uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
		blocks = append(blocks, openaiBlock{
			Type:     "image_url",
			ImageURL: &openaiImageURL{URL: uri},
		})
		pageIndices = append(pageIndices, i)
	}

	body := openaiChatReq{
		Model:     p.Model,
		MaxTokens: 8192,
		Messages: []openaiMsg{
			{Role: "user", Content: blocks},
		},
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("sumopod marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sumopod request: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("sumopod status %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed openaiChatResp
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("sumopod parse: %w", err)
	}
	if parsed.Error != nil {
		return nil, fmt.Errorf("sumopod api error: %s — %s", parsed.Error.Type, parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return nil, fmt.Errorf("sumopod empty response")
	}
	allText := parsed.Choices[0].Message.Content
	parts := strings.Split(allText, pageDelimiter)
	out := make([]TextPage, 0, len(parts))
	for i, raw := range parts {
		md := strings.TrimSpace(raw)
		idx := i
		if i < len(pageIndices) {
			idx = pageIndices[i]
		}
		out = append(out, TextPage{
			PageIndex: idx,
			Text:      markdownToPlain(md),
			Markdown:  md,
		})
	}
	return out, nil
}
