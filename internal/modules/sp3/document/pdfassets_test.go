package document

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInlineImageAssets(t *testing.T) {
	dir := t.TempDir()
	// 1x1 transparent PNG.
	png := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89, 0x00, 0x00, 0x00,
		0x0A, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82,
	}
	if err := os.WriteFile(filepath.Join(dir, "pic.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	in := json.RawMessage(`{"type":"doc","content":[
		{"type":"image","attrs":{"src":"/api/v1/sp3/image/pic.png","alt":"x"}},
		{"type":"image","attrs":{"src":"/api/v1/sp3/image/missing.png"}},
		{"type":"paragraph","content":[{"type":"text","text":"hi"}]}
	]}`)

	out := InlineImageAssets(in, dir)

	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("output not valid json: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, "data:image/png;base64,") {
		t.Errorf("expected existing image to be inlined as data URI, got: %s", s)
	}
	if !strings.Contains(s, "/api/v1/sp3/image/missing.png") {
		t.Errorf("missing image src should be preserved")
	}
}
