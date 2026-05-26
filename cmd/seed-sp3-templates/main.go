// Package main seeds the three built-in SP3 system document templates:
// "SOP Skeleton", "Kebijakan Skeleton", and "Juknis Skeleton". System
// templates have workspace_id IS NULL and are immutable via the app.
// Idempotent — re-running updates body_json for existing rows (matched by
// name+type).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/platform/config"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/log"
)

type seed struct {
	Name string
	Type string
	Body any
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	logger := log.New(cfg.Env)
	slog.SetDefault(logger)

	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("db connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := run(ctx, pool, logger); err != nil {
		logger.Error("seed", "err", err)
		os.Exit(1)
	}
	logger.Info("seeded sp3 system templates")
}

func run(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	for _, s := range seedTemplates() {
		body, err := json.Marshal(s.Body)
		if err != nil {
			return fmt.Errorf("marshal %s: %w", s.Name, err)
		}
		if err := upsertSystemTemplate(ctx, pool, logger, s.Name, s.Type, body); err != nil {
			return err
		}
	}
	return nil
}

func upsertSystemTemplate(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, name, typ string, body []byte) error {
	var id int64
	err := pool.QueryRow(ctx,
		`SELECT id FROM sp3_document_template WHERE workspace_id IS NULL AND name = $1 AND type = $2`,
		name, typ,
	).Scan(&id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("query %s: %w", name, err)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = pool.Exec(ctx,
			`INSERT INTO sp3_document_template (workspace_id, name, type, body_json)
			 VALUES (NULL, $1, $2, $3)`, name, typ, body)
		if err != nil {
			return fmt.Errorf("insert %s: %w", name, err)
		}
		logger.Info("inserted system template", "name", name)
	} else {
		_, err = pool.Exec(ctx,
			`UPDATE sp3_document_template SET body_json = $2, updated_at = now()
			 WHERE id = $1`, id, body)
		if err != nil {
			return fmt.Errorf("update %s: %w", name, err)
		}
		logger.Info("updated system template", "id", id, "name", name)
	}
	return nil
}

func seedTemplates() []seed {
	return []seed{
		{
			Name: "SOP Skeleton",
			Type: "sop",
			Body: tipTapDoc(
				heading(1, "Judul SOP"),
				paragraph("Tuliskan ringkasan SOP di sini."),
				heading(2, "Tujuan"),
				paragraph("Jelaskan tujuan SOP."),
				heading(2, "Ruang Lingkup"),
				paragraph("Tentukan unit, proses, atau aktivitas yang dicakup."),
				heading(2, "Definisi"),
				paragraph("Istilah-istilah penting beserta artinya."),
				heading(2, "Tanggung Jawab"),
				paragraph("Pihak yang bertanggung jawab pada setiap langkah."),
				heading(2, "Prosedur"),
				orderedList(
					"Langkah pertama",
					"Langkah kedua",
					"Langkah ketiga",
				),
				heading(2, "Referensi"),
				paragraph("Dokumen rujukan, regulasi, atau kebijakan terkait."),
			),
		},
		{
			Name: "Kebijakan Skeleton",
			Type: "kebijakan",
			Body: tipTapDoc(
				heading(1, "Judul Kebijakan"),
				paragraph("Ringkasan isi kebijakan."),
				heading(2, "Latar Belakang"),
				paragraph("Konteks dan motivasi kebijakan."),
				heading(2, "Maksud dan Tujuan"),
				paragraph("Apa yang ingin dicapai."),
				heading(2, "Ruang Lingkup"),
				paragraph("Siapa dan apa yang terikat oleh kebijakan ini."),
				heading(2, "Ketentuan Umum"),
				bulletList(
					"Ketentuan 1",
					"Ketentuan 2",
					"Ketentuan 3",
				),
				heading(2, "Sanksi"),
				paragraph("Konsekuensi atas pelanggaran."),
				heading(2, "Penutup"),
				paragraph("Pernyataan penutup dan tanggal berlaku."),
			),
		},
		{
			Name: "Juknis Skeleton",
			Type: "juknis",
			Body: tipTapDoc(
				heading(1, "Judul Petunjuk Teknis"),
				paragraph("Ringkasan teknis singkat."),
				heading(2, "Persiapan"),
				bulletList(
					"Persyaratan / prasyarat",
					"Alat dan bahan",
					"Personel yang dibutuhkan",
				),
				heading(2, "Langkah Teknis"),
				orderedList(
					"Langkah 1 — deskripsi detil",
					"Langkah 2 — deskripsi detil",
					"Langkah 3 — deskripsi detil",
				),
				heading(2, "Hasil yang Diharapkan"),
				paragraph("Kondisi akhir setelah pelaksanaan."),
				heading(2, "Catatan & Troubleshooting"),
				paragraph("Hal yang perlu diperhatikan, kendala umum, dan solusinya."),
			),
		},
	}
}

// ----- TipTap JSON builders ---------------------------------------------------

func tipTapDoc(content ...any) map[string]any {
	return map[string]any{"type": "doc", "content": content}
}

func heading(level int, text string) map[string]any {
	return map[string]any{
		"type":    "heading",
		"attrs":   map[string]any{"level": level},
		"content": []any{textNode(text)},
	}
}

func paragraph(text string) map[string]any {
	return map[string]any{
		"type":    "paragraph",
		"content": []any{textNode(text)},
	}
}

func bulletList(items ...string) map[string]any {
	return map[string]any{
		"type":    "bulletList",
		"content": listItems(items),
	}
}

func orderedList(items ...string) map[string]any {
	return map[string]any{
		"type":    "orderedList",
		"attrs":   map[string]any{"start": 1},
		"content": listItems(items),
	}
}

func listItems(items []string) []any {
	out := make([]any, 0, len(items))
	for _, it := range items {
		out = append(out, map[string]any{
			"type":    "listItem",
			"content": []any{paragraph(it)},
		})
	}
	return out
}

func textNode(s string) map[string]any {
	return map[string]any{"type": "text", "text": s}
}
