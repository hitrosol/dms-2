package ocr

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// RenderPDFPagesToPNG renders all pages of a PDF (raw bytes) to PNG files
// via ghostscript. Returns a slice of PNG bytes — same order as pages.
// Requires `gs` (ghostscript) binary in PATH.
//
// Quality: 150 DPI is enough for OCR while keeping payload manageable.
// A single 8.5×11 inch page at 150 DPI is ~1.4MP → ~200-400KB PNG.
func RenderPDFPagesToPNG(ctx context.Context, pdf []byte) ([][]byte, error) {
	if _, err := exec.LookPath("gs"); err != nil {
		return nil, fmt.Errorf("ghostscript (gs) not found in PATH: %w", err)
	}
	tmpDir, err := os.MkdirTemp("", "sp3-pdfrender-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	pdfPath := filepath.Join(tmpDir, "in.pdf")
	if err := os.WriteFile(pdfPath, pdf, 0600); err != nil {
		return nil, err
	}

	outPattern := filepath.Join(tmpDir, "page-%03d.png")
	cmd := exec.CommandContext(ctx, "gs",
		"-dQUIET",
		"-dNOPAUSE",
		"-dBATCH",
		"-sDEVICE=png16m",
		"-r150",
		"-sOutputFile="+outPattern,
		pdfPath,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("gs render: %w (stderr: %s)", err, stderr.String())
	}

	matches, err := filepath.Glob(filepath.Join(tmpDir, "page-*.png"))
	if err != nil {
		return nil, err
	}
	out := make([][]byte, 0, len(matches))
	for _, m := range matches {
		b, err := os.ReadFile(m)
		if err != nil {
			return nil, fmt.Errorf("read png %s: %w", m, err)
		}
		out = append(out, b)
	}
	return out, nil
}
