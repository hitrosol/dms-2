// Package image handles document inline-image uploads. Files are written
// to the local filesystem (no S3 dependency) and served via the same API
// host — matches the vertical-stack project preference.
package image

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

const (
	maxBytes    = 5 << 20 // 5 MiB per file
	defaultRoot = "./data/sp3-uploads"
)

// Whitelist of MIME types we accept and the file extension we'll persist
// them under. We trust the multipart Content-Type header here; for stronger
// validation we could sniff the first 512 bytes, but for an internal tool
// this is sufficient.
var allowed = map[string]string{
	"image/png":     ".png",
	"image/jpeg":    ".jpg",
	"image/gif":     ".gif",
	"image/webp":    ".webp",
	"image/svg+xml": ".svg",
}

type Handler struct {
	root string
}

func NewHandler() *Handler {
	root := os.Getenv("SP3_UPLOAD_DIR")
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
	r.Route("/image", func(r chi.Router) {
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
	ext, ok := allowed[ct]
	if !ok {
		apierror.Write(w, r, apierror.BadRequest("tipe gambar tidak didukung (png/jpeg/gif/webp/svg)"))
		return
	}

	id, err := randomHex(16)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	filename := id + ext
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

	writeJSON(w, http.StatusCreated, map[string]any{
		"data": map[string]any{
			"filename": filename,
			"url":      "/api/v1/sp3/image/" + filename,
			"size":     fh.Size,
		},
	})
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "filename")
	// Defense against traversal: filename must be pure base, no slashes/dots-dots.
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
		apierror.Write(w, r, apierror.NotFound("image"))
		return
	}
	if err != nil || info.IsDir() {
		apierror.Write(w, r, apierror.NotFound("image"))
		return
	}
	// Long cache: filenames are content-addressed UUIDs.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	if mt := mime.TypeByExtension(filepath.Ext(name)); mt != "" {
		w.Header().Set("Content-Type", mt)
	}
	http.ServeFile(w, r, full)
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
