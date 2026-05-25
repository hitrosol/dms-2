// Package pdf handles document inline-PDF embeds. Files are written to the
// local filesystem (no S3 dependency) and served via the same API host —
// matches the vertical-stack project preference and mirrors the image
// submodule. The frontend renders these PDFs via a browser-native <iframe>
// viewer, so this package only needs upload + serve.
package pdf

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

const (
	// PDFs are typically larger than inline images — SOPs scanned from paper
	// can easily run a few MiB. 20 MiB strikes a balance between supporting
	// real-world SOP scans and discouraging giant files that would slow the
	// editor.
	maxBytes    = 20 << 20 // 20 MiB per file
	defaultRoot = "./data/sp3-uploads/pdf"
)

type Handler struct {
	root string
}

func NewHandler() *Handler {
	root := os.Getenv("SP3_PDF_DIR")
	if root == "" {
		root = defaultRoot
	}
	abs, err := filepath.Abs(root)
	if err == nil {
		root = abs
	}
	_ = os.MkdirAll(root, 0o755)
	return &Handler{root: root}
}

func (h *Handler) Mount(r chi.Router) {
	r.Route("/pdf", func(r chi.Router) {
		r.Post("/", h.upload)
		r.Get("/{filename}", h.serve)
	})
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+1024)
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		apierror.Write(w, r, apierror.BadRequest("upload terlalu besar atau bukan multipart"))
		return
	}
	file, fh, err := r.FormFile("file")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("field 'file' wajib diisi"))
		return
	}
	defer file.Close()

	if fh.Size > maxBytes {
		apierror.Write(w, r, apierror.BadRequest(fmt.Sprintf("file melebihi batas %d MiB", maxBytes>>20)))
		return
	}

	ct := fh.Header.Get("Content-Type")
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	ct = strings.TrimSpace(strings.ToLower(ct))
	if ct != "application/pdf" {
		apierror.Write(w, r, apierror.BadRequest("hanya file PDF yang diizinkan"))
		return
	}

	id, err := randomHex(16)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	filename := id + ".pdf"
	dest := filepath.Join(h.root, filename)

	out, err := os.Create(dest)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	defer out.Close()
	if _, err := io.Copy(out, file); err != nil {
		_ = os.Remove(dest)
		apierror.Write(w, r, err)
		return
	}

	// Preserve the original filename for download UX; the embedded src uses
	// only the content-addressed name so links stay stable across renames.
	writeJSON(w, http.StatusCreated, map[string]any{
		"data": map[string]any{
			"filename":      filename,
			"original_name": fh.Filename,
			"url":           "/api/v1/sp3/pdf/" + filename,
			"size":          fh.Size,
		},
	})
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "filename")
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		apierror.Write(w, r, apierror.BadRequest("nama file tidak valid"))
		return
	}
	full := filepath.Join(h.root, name)
	rel, err := filepath.Rel(h.root, full)
	if err != nil || strings.HasPrefix(rel, "..") {
		apierror.Write(w, r, apierror.BadRequest("nama file tidak valid"))
		return
	}
	info, err := os.Stat(full)
	if errors.Is(err, os.ErrNotExist) {
		apierror.Write(w, r, apierror.NotFound("pdf"))
		return
	}
	if err != nil || info.IsDir() {
		apierror.Write(w, r, apierror.NotFound("pdf"))
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Type", "application/pdf")
	// Hint: when ?download=1 is present, prompt save dialog with the
	// original filename if the caller supplied it. Otherwise inline so the
	// browser-native PDF viewer renders it.
	if r.URL.Query().Get("download") == "1" {
		downloadName := r.URL.Query().Get("name")
		if downloadName == "" {
			downloadName = name
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, sanitizeFilename(downloadName)))
	} else {
		w.Header().Set("Content-Disposition", "inline")
	}
	http.ServeFile(w, r, full)
}

// sanitizeFilename strips characters that would break a Content-Disposition
// filename header. Pragmatic, not a full implementation of RFC 5987.
func sanitizeFilename(s string) string {
	s = strings.ReplaceAll(s, `"`, "")
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
