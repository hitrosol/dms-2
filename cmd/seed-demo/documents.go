package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/document"
)

// edge describes one step in the workflow transition chain.
type edge struct {
	to    string
	actor string // username; "CREATOR" is replaced with the doc's drafter
}

func chainTo(target string) []edge {
	all := []edge{
		{"in_review", "CREATOR"},
		{"pending_approval", "dewi.lestari"},
		{"approved", "siti.rahmawati"},
	}
	switch target {
	case "draft":
		return nil
	case "in_review":
		return all[:1]
	case "pending_approval":
		return all[:2]
	case "approved":
		return all
	default:
		return nil
	}
}

func seedDocuments(ctx context.Context, pool *pgxpool.Pool, svc *document.Service,
	search *document.SearchSync, codec *document.HTTPYjsCodec, s *seeded, logger *slog.Logger) error {
	for _, d := range demoDocs() {
		creatorID, ok := s.UserIDs[d.Creator]
		if !ok {
			return fmt.Errorf("unknown creator %q", d.Creator)
		}

		// Idempotency: skip if a document with this title already exists in the workspace.
		var existingID int64
		err := pool.QueryRow(ctx,
			`SELECT id FROM sp3_document WHERE workspace_id=$1 AND title=$2 LIMIT 1`,
			s.WorkspaceID, d.Title).Scan(&existingID)
		if err == nil {
			logger.Info("seed-demo: document exists, skipping", "title", d.Title, "id", existingID)
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check existing %q: %w", d.Title, err)
		}

		// 1. Create via service (emits doc.create audit; actor = creator).
		createCtx := auth.WithUser(ctx, creatorID)
		created, err := svc.Create(createCtx, s.WorkspaceID, creatorID,
			document.CreateInput{Title: d.Title, Type: d.Type})
		if err != nil {
			return fmt.Errorf("create %q: %w", d.Title, err)
		}

		// 2. Stamp authorship (repo.Create leaves created_by/updated_by NULL).
		if _, err := pool.Exec(ctx,
			`UPDATE sp3_document SET created_by=$1, updated_by=$1 WHERE id=$2`,
			creatorID, created.ID); err != nil {
			return fmt.Errorf("stamp author %q: %w", d.Title, err)
		}

		// 3. Seed body into Yjs (skips if doc already has updates).
		if err := seedBody(ctx, pool, codec, created.ID, creatorID, d.Body); err != nil {
			return fmt.Errorf("seed body %q: %w", d.Title, err)
		}

		// 4. Sync FTS so global search finds it.
		if err := search.SyncFromBodyJSON(ctx, created.ID, d.Body); err != nil {
			return fmt.Errorf("fts %q: %w", d.Title, err)
		}

		// 5. Drive workflow transitions for non-draft targets.
		for _, e := range chainTo(d.TargetStatus) {
			actor := e.actor
			if actor == "CREATOR" {
				actor = d.Creator
			}
			actorID, ok := s.UserIDs[actor]
			if !ok {
				return fmt.Errorf("unknown actor %q", actor)
			}
			tctx := auth.WithUser(ctx, actorID)
			note := transitionNote(e.to)
			if _, err := svc.TransitionDoc(tctx, s.WorkspaceID, created.ID, actorID, e.to, note); err != nil {
				return fmt.Errorf("transition %q -> %s: %w", d.Title, e.to, err)
			}
		}

		logger.Info("seed-demo: document", "title", d.Title, "id", created.ID, "status", d.TargetStatus)
	}
	return nil
}

func transitionNote(to string) string {
	switch to {
	case "in_review":
		return "Diajukan untuk direview."
	case "pending_approval":
		return "Review selesai, diteruskan untuk persetujuan."
	case "approved":
		return "Disetujui dan diterbitkan."
	default:
		return ""
	}
}

// seedBody mirrors module.go's importDocAdapter.UpdateBodyJSON: build a Yjs
// update from TipTap JSON via the sidecar, then insert it as the doc's first
// oplog entry. No-op if the doc already has updates (idempotent re-runs).
func seedBody(ctx context.Context, pool *pgxpool.Pool, codec *document.HTTPYjsCodec,
	docID, userID int64, body json.RawMessage) error {
	if len(body) == 0 {
		return nil
	}
	var existing int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM sp3_document_yjs_update WHERE document_id=$1`,
		docID).Scan(&existing); err != nil {
		return fmt.Errorf("check updates: %w", err)
	}
	if existing > 0 {
		return nil
	}
	update, err := codec.Seed(ctx, body)
	if err != nil {
		return fmt.Errorf("sidecar seed: %w", err)
	}
	if len(update) == 0 {
		return nil
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO sp3_document_yjs_update (document_id, user_id, update_data, byte_len)
		 VALUES ($1, $2, $3, $4)`, docID, userID, update, len(update)); err != nil {
		return fmt.Errorf("insert yjs: %w", err)
	}
	return nil
}
