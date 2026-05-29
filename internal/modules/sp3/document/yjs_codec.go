package document

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// HTTPYjsCodec materializes Yjs state by calling the Hocuspocus sidecar's
// internal /materialize endpoint. Hocuspocus already has Yjs in-process,
// so the simplest path is a synchronous HTTP call rather than running a
// Yjs WASM runtime inside Go.
//
// Endpoint contract:
//   POST <baseURL>/internal/materialize
//   Headers: X-Internal-Token: <COLLAB_INTERNAL_TOKEN>
//   Body:    { "doc_id": <int64>, "chunks": ["<base64>", ...] }
//   Returns: 200 OK with { "content_json": <tiptap JSON>, "merged_state": "<base64>" }
//
// Chunks are the cache + per-update binaries in order — the endpoint
// applies them sequentially via Y.applyUpdate (raw byte concatenation
// would corrupt the stream since Yjs updates are varint-prefixed).
type HTTPYjsCodec struct {
	BaseURL string
	Token   string
	Client  *http.Client
}

// NewHTTPYjsCodec wires defaults from env. COLLAB_MATERIALIZE_URL overrides
// the base URL (use this when Hocuspocus runs on a non-default port or host).
// COLLAB_INTERNAL_TOKEN is the shared secret.
func NewHTTPYjsCodec() *HTTPYjsCodec {
	base := os.Getenv("COLLAB_MATERIALIZE_URL")
	if base == "" {
		base = "http://localhost:1235"
	}
	return &HTTPYjsCodec{
		BaseURL: base,
		Token:   os.Getenv("COLLAB_INTERNAL_TOKEN"),
		Client:  &http.Client{Timeout: 5 * time.Second},
	}
}

type materializeRequest struct {
	DocID  int64    `json:"doc_id"`
	Chunks [][]byte `json:"chunks"` // []byte marshals as base64; slice of []byte → JSON array of base64 strings
}

type materializeResponse struct {
	ContentJSON json.RawMessage `json:"content_json"`
	MergedState []byte          `json:"merged_state"` // single combined Yjs update, base64
}

// MaterializeDoc is the structured result of a Hocuspocus materialize call:
// a single merged Yjs state (safe to pass to Y.applyUpdate one-shot) plus
// the TipTap-shaped JSON for read-only rendering / storage.
type MaterializeDoc struct {
	MergedState []byte
	ContentJSON json.RawMessage
}

// AuthorInfo describes a Yjs client's authoring user, sent to the sidecar
// so the diff serializer can stamp insertions with username + color.
type AuthorInfo struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Color    string `json:"color"`
}

type diffRequest struct {
	Chunks     [][]byte               `json:"chunks"`
	PrevChunks [][]byte               `json:"prev_chunks"`
	Authors    map[string]AuthorInfo  `json:"authors"`
}

type diffResponse struct {
	ContentJSON json.RawMessage `json:"content_json"`
}

// MaterializeDiff sends current + previous snapshot states alongside the
// clientID → author map, and gets back TipTap JSON enriched with diffNew
// marks on text inserted after prev's state vector.
func (c *HTTPYjsCodec) MaterializeDiff(ctx context.Context, chunks, prevChunks [][]byte, authors map[int64]AuthorInfo) (json.RawMessage, error) {
	// JSON keys must be strings → stringify the clientID.
	strKeyed := make(map[string]AuthorInfo, len(authors))
	for k, v := range authors {
		strKeyed[fmt.Sprintf("%d", k)] = v
	}
	payload, err := json.Marshal(diffRequest{Chunks: chunks, PrevChunks: prevChunks, Authors: strKeyed})
	if err != nil { return nil, err }

	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/internal/diff", bytes.NewReader(payload))
	if err != nil { return nil, err }
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.Token)

	resp, err := c.Client.Do(req)
	if err != nil { return nil, fmt.Errorf("collab diff: %w", err) }
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("collab diff status %d: %s", resp.StatusCode, body)
	}
	var out diffResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode diff: %w", err)
	}
	return out.ContentJSON, nil
}

type seedRequest struct {
	ContentJSON json.RawMessage `json:"content_json"`
}

type seedResponse struct {
	Update []byte `json:"update"` // base64-decoded by encoding/json
}

// Seed asks the sidecar to construct a fresh Y.Doc from a TipTap JSON body
// and return its encoded Yjs update binary. The caller appends this binary
// to sp3_document_yjs_update so the editor sees it on next load. Used by
// the import worker after OCR completes.
func (c *HTTPYjsCodec) Seed(ctx context.Context, contentJSON json.RawMessage) ([]byte, error) {
	payload, err := json.Marshal(seedRequest{ContentJSON: contentJSON})
	if err != nil { return nil, err }
	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/internal/seed", bytes.NewReader(payload))
	if err != nil { return nil, err }
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.Token)
	resp, err := c.Client.Do(req)
	if err != nil { return nil, fmt.Errorf("collab seed: %w", err) }
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("collab seed status %d: %s", resp.StatusCode, body)
	}
	var out seedResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode seed: %w", err)
	}
	return out.Update, nil
}

// PDFMeta is the page-furniture metadata passed to the sidecar's
// /internal/render-pdf endpoint. JSON tags use snake_case to match the
// sidecar handler.
type PDFMeta struct {
	Title          string `json:"title"`
	DocumentNumber string `json:"document_number"`
	Status         string `json:"status"`
	ExporterName   string `json:"exporter_name"`
	ExportDate     string `json:"export_date"`
}

type renderPDFRequest struct {
	ContentJSON json.RawMessage `json:"content_json"`
	Meta        PDFMeta         `json:"meta"`
}

// RenderPDF sends already-materialized TipTap JSON plus page metadata to the
// sidecar and returns the raw PDF bytes. PDF rendering (puppeteer) can take
// several seconds, so this uses a longer timeout than the shared codec client.
func (c *HTTPYjsCodec) RenderPDF(ctx context.Context, contentJSON json.RawMessage, meta PDFMeta) ([]byte, error) {
	payload, err := json.Marshal(renderPDFRequest{ContentJSON: contentJSON, Meta: meta})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/internal/render-pdf", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.Token)

	client := c.Client
	if client == nil || client.Timeout < 45*time.Second {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("collab render-pdf: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("collab render-pdf status %d: %s", resp.StatusCode, body)
	}
	return io.ReadAll(resp.Body)
}

// Materialize sends the per-chunk Yjs state to Hocuspocus, which applies
// each chunk sequentially into a fresh Y.Doc and returns both the merged
// single update binary and the TipTap JSON representation.
func (c *HTTPYjsCodec) Materialize(ctx context.Context, docID int64, chunks [][]byte) (*MaterializeDoc, error) {
	payload, err := json.Marshal(materializeRequest{DocID: docID, Chunks: chunks})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/internal/materialize", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.Token)

	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("collab materialize: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("collab materialize status %d: %s", resp.StatusCode, body)
	}
	var out materializeResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode materialize: %w", err)
	}
	return &MaterializeDoc{MergedState: out.MergedState, ContentJSON: out.ContentJSON}, nil
}
