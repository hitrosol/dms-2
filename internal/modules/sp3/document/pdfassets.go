package document

import (
	"encoding/base64"
	"encoding/json"
	"mime"
	"os"
	"path/filepath"
	"strings"
)

const imageURLPrefix = "/api/v1/sp3/image/"

// InlineImageAssets walks materialized TipTap JSON and replaces image node
// `src` values that point at the local image-serve route with base64 data
// URIs read from imageDir. This keeps the PDF sidecar fully self-contained
// (no network access to the Go server needed to fetch assets). Missing or
// unreadable files are left untouched. On any parse error the input is
// returned unchanged.
func InlineImageAssets(content json.RawMessage, imageDir string) json.RawMessage {
	var root any
	if err := json.Unmarshal(content, &root); err != nil {
		return content
	}
	walkInline(root, imageDir)
	out, err := json.Marshal(root)
	if err != nil {
		return content
	}
	return out
}

func walkInline(n any, imageDir string) {
	switch v := n.(type) {
	case map[string]any:
		if v["type"] == "image" {
			if attrs, ok := v["attrs"].(map[string]any); ok {
				if src, ok := attrs["src"].(string); ok {
					if data := inlineOne(src, imageDir); data != "" {
						attrs["src"] = data
					}
				}
			}
		}
		for _, child := range v {
			walkInline(child, imageDir)
		}
	case []any:
		for _, child := range v {
			walkInline(child, imageDir)
		}
	}
}

func inlineOne(src, imageDir string) string {
	if !strings.HasPrefix(src, imageURLPrefix) {
		return ""
	}
	name := strings.TrimPrefix(src, imageURLPrefix)
	// Defense against traversal: filename must be a pure base name.
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(imageDir, name))
	if err != nil {
		return ""
	}
	ct := mime.TypeByExtension(filepath.Ext(name))
	if ct == "" {
		ct = "application/octet-stream"
	}
	return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(b)
}
