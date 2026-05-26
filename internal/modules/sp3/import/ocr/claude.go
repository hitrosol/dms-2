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

// ClaudeProvider implements OCR via Anthropic's Messages API with a PDF
// document content block. The model reads the PDF and emits page-delimited
// markdown which we then split.
type ClaudeProvider struct {
	APIKey  string
	BaseURL string // defaults to https://api.anthropic.com
	Model   string // defaults to "claude-3-5-sonnet-latest"
	client  *http.Client
}

func NewClaudeProvider(apiKey, baseURL, model string) *ClaudeProvider {
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	if model == "" {
		model = "claude-3-5-sonnet-latest"
	}
	return &ClaudeProvider{
		APIKey: apiKey, BaseURL: baseURL, Model: model,
		client: &http.Client{Timeout: 300 * time.Second},
	}
}

func (p *ClaudeProvider) Name() string { return "claude" }

type claudeReq struct {
	Model     string      `json:"model"`
	MaxTokens int         `json:"max_tokens"`
	Messages  []claudeMsg `json:"messages"`
	System    string      `json:"system,omitempty"`
}

type claudeMsg struct {
	Role    string        `json:"role"`
	Content []claudeBlock `json:"content"`
}

type claudeBlock struct {
	Type   string        `json:"type"`
	Text   string        `json:"text,omitempty"`
	Source *claudeSource `json:"source,omitempty"`
}

type claudeSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type claudeResp struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

const pageDelimiter = "<<<PAGE_BREAK>>>"

func (p *ClaudeProvider) OCR(ctx context.Context, pdf []byte, skipPages map[int]bool) ([]TextPage, error) {
	if p.APIKey == "" {
		return nil, fmt.Errorf("claude: API key not configured")
	}
	body := claudeReq{
		Model:     p.Model,
		MaxTokens: 8192,
		System: "You are an OCR engine. Read the PDF and emit the text content of each page " +
			"in markdown format, preserving headings, lists, and tables. " +
			"Separate pages with the literal token: " + pageDelimiter + ". " +
			"Do not add commentary. Start with page 1 content directly.",
		Messages: []claudeMsg{
			{
				Role: "user",
				Content: []claudeBlock{
					{
						Type: "document",
						Source: &claudeSource{
							Type:      "base64",
							MediaType: "application/pdf",
							Data:      base64.StdEncoding.EncodeToString(pdf),
						},
					},
					{
						Type: "text",
						Text: "Extract page text. Separate pages with " + pageDelimiter + ".",
					},
				},
			},
		},
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("claude marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/v1/messages", bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", p.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("claude request: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("claude status %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed claudeResp
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("claude parse: %w", err)
	}
	if parsed.Error != nil {
		return nil, fmt.Errorf("claude api error: %s — %s", parsed.Error.Type, parsed.Error.Message)
	}
	if len(parsed.Content) == 0 {
		return nil, fmt.Errorf("claude empty response")
	}

	allText := parsed.Content[0].Text
	pages := strings.Split(allText, pageDelimiter)
	out := make([]TextPage, 0, len(pages))
	for i, raw := range pages {
		if skipPages != nil && skipPages[i] {
			continue
		}
		md := strings.TrimSpace(raw)
		out = append(out, TextPage{
			PageIndex: i,
			Text:      markdownToPlain(md),
			Markdown:  md,
		})
	}
	return out, nil
}
