package document

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound = errors.New("document: not found")
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// Create inserts a new draft document. Caller must already validate the
// workspace exists + caller is a member with drafter role.
func (r *Repository) Create(ctx context.Context, workspaceID int64, in CreateInput) (*Document, error) {
	var doc Document
	err := r.db.QueryRow(ctx, `
		INSERT INTO sp3_document (workspace_id, title, type)
		VALUES ($1, $2, $3)
		RETURNING id, workspace_id, title, type::text, document_number, status::text,
		          yjs_state_cache, yjs_cache_update_id, active_editor_count,
		          created_at, created_by, updated_at, updated_by`,
		workspaceID, in.Title, in.Type,
	).Scan(&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Type,
		&doc.DocumentNumber, &doc.Status, &doc.YjsStateCache, &doc.YjsCacheUpdateID,
		&doc.ActiveEditorCount,
		&doc.CreatedAt, &doc.CreatedBy, &doc.UpdatedAt, &doc.UpdatedBy)
	if err != nil {
		return nil, fmt.Errorf("create document: %w", err)
	}
	return &doc, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*Document, error) {
	var doc Document
	err := r.db.QueryRow(ctx, `
		SELECT id, workspace_id, title, type::text, document_number, status::text,
		       yjs_state_cache, yjs_cache_update_id, active_editor_count,
		       created_at, created_by, updated_at, updated_by
		  FROM sp3_document WHERE id = $1`, id,
	).Scan(&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Type,
		&doc.DocumentNumber, &doc.Status, &doc.YjsStateCache, &doc.YjsCacheUpdateID,
		&doc.ActiveEditorCount,
		&doc.CreatedAt, &doc.CreatedBy, &doc.UpdatedAt, &doc.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get document: %w", err)
	}
	return &doc, nil
}

// TryIncrementEditorCount atomically increments active_editor_count if it's
// below MaxConcurrentEditors. Returns (newCount, true) on success, (count, false)
// if the quota is already met. SELECT FOR UPDATE serializes concurrent attempts.
func (r *Repository) TryIncrementEditorCount(ctx context.Context, docID int64) (int, bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return 0, false, fmt.Errorf("begin: %w", err) }
	defer tx.Rollback(ctx)

	var current int
	err = tx.QueryRow(ctx,
		`SELECT active_editor_count FROM sp3_document WHERE id = $1 FOR UPDATE`,
		docID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return 0, false, ErrNotFound
	}
	if err != nil { return 0, false, fmt.Errorf("select for update: %w", err) }

	if current >= MaxConcurrentEditors {
		return current, false, tx.Commit(ctx)
	}

	var newCount int
	err = tx.QueryRow(ctx,
		`UPDATE sp3_document SET active_editor_count = active_editor_count + 1
		 WHERE id = $1 RETURNING active_editor_count`,
		docID).Scan(&newCount)
	if err != nil { return 0, false, fmt.Errorf("increment: %w", err) }

	return newCount, true, tx.Commit(ctx)
}

// DecrementEditorCount lowers the count by 1, never going below zero.
// Idempotent at zero — safe to call from disconnect handlers that may double-fire.
func (r *Repository) DecrementEditorCount(ctx context.Context, docID int64) error {
	_, err := r.db.Exec(ctx,
		`UPDATE sp3_document SET active_editor_count = GREATEST(active_editor_count - 1, 0)
		 WHERE id = $1`, docID)
	if err != nil { return fmt.Errorf("decrement: %w", err) }
	return nil
}

// ResetEditorCount is called by the heartbeat reconciler to recover from
// orphaned counts after a Hocuspocus crash. Sets count to the supplied value.
func (r *Repository) ResetEditorCount(ctx context.Context, docID int64, count int) error {
	if count < 0 { count = 0 }
	if count > MaxConcurrentEditors { count = MaxConcurrentEditors }
	_, err := r.db.Exec(ctx,
		`UPDATE sp3_document SET active_editor_count = $2 WHERE id = $1`,
		docID, count)
	return err
}

// ReconcileEditorCounts applies an authoritative snapshot from Hocuspocus:
// docs in `counts` get their value set; every other doc with a non-zero
// counter is zeroed. This recovers from sidecar restarts (where in-memory
// tracking was lost) and from missed onDisconnect calls.
//
// Single-sidecar assumption: caller is the only source of truth. If we ever
// scale to multiple Hocuspocus instances, this must change.
func (r *Repository) ReconcileEditorCounts(ctx context.Context, counts map[int64]int) error {
	tx, err := r.db.Begin(ctx)
	if err != nil { return fmt.Errorf("reconcile begin: %w", err) }
	defer tx.Rollback(ctx)

	keepIDs := make([]int64, 0, len(counts))
	for id := range counts { keepIDs = append(keepIDs, id) }
	if _, err := tx.Exec(ctx,
		`UPDATE sp3_document SET active_editor_count = 0
		 WHERE active_editor_count > 0 AND id != ALL($1::bigint[])`,
		keepIDs); err != nil {
		return fmt.Errorf("reconcile zero: %w", err)
	}

	for docID, count := range counts {
		if count < 0 { count = 0 }
		if count > MaxConcurrentEditors { count = MaxConcurrentEditors }
		if _, err := tx.Exec(ctx,
			`UPDATE sp3_document SET active_editor_count = $2 WHERE id = $1`,
			docID, count); err != nil {
			return fmt.Errorf("reconcile set: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// GetEditorCount returns the current active editor count for a document.
// Used as a fast read before attempting the atomic increment.
func (r *Repository) GetEditorCount(ctx context.Context, docID int64) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT active_editor_count FROM sp3_document WHERE id = $1`, docID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return n, err
}

// ListForWorkspace returns non-archived documents for the workspace,
// ordered by updated_at DESC.
func (r *Repository) ListForWorkspace(ctx context.Context, workspaceID int64) ([]*Document, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, workspace_id, title, type::text, document_number, status::text,
		       yjs_state_cache, yjs_cache_update_id, active_editor_count,
		       created_at, created_by, updated_at, updated_by
		  FROM sp3_document
		 WHERE workspace_id = $1 AND status != 'archived'
		 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list documents: %w", err)
	}
	defer rows.Close()
	out := []*Document{}
	for rows.Next() {
		var doc Document
		if err := rows.Scan(&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Type,
			&doc.DocumentNumber, &doc.Status, &doc.YjsStateCache, &doc.YjsCacheUpdateID,
			&doc.ActiveEditorCount,
			&doc.CreatedAt, &doc.CreatedBy, &doc.UpdatedAt, &doc.UpdatedBy); err != nil {
			return nil, err
		}
		out = append(out, &doc)
	}
	return out, rows.Err()
}

// UpdateTitle patches only the title. Does NOT create a snapshot row.
func (r *Repository) UpdateTitle(ctx context.Context, id int64, title string) error {
	tag, err := r.db.Exec(ctx,
		"UPDATE sp3_document SET title = $2 WHERE id = $1", id, title)
	if err != nil {
		return fmt.Errorf("update title: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Archive sets status='archived'. Returns ErrNotFound if document doesn't exist.
func (r *Repository) Archive(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx,
		"UPDATE sp3_document SET status = 'archived' WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// LoadStateWithReplay returns the Yjs state pieces for a document: the
// cached state binary (if any) followed by every op-log update written
// after the cache pointer, each as a separate chunk. Returns
// (chunks, lastUpdateID, error). lastUpdateID is the highest ID seen;
// nil when no updates were applied.
//
// IMPORTANT: chunks MUST be passed to Y.applyUpdate one at a time — Yjs
// updates are varint-prefixed messages and cannot be byte-concatenated.
// Callers send the slice to the Hocuspocus /internal/materialize endpoint
// which applies them sequentially and returns the merged single update.
func (r *Repository) LoadStateWithReplay(ctx context.Context, docID int64) ([][]byte, *int64, error) {
	var cache []byte
	var cachePtr sql.NullInt64
	err := r.db.QueryRow(ctx,
		`SELECT yjs_state_cache, yjs_cache_update_id FROM sp3_document WHERE id = $1`,
		docID).Scan(&cache, &cachePtr)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil { return nil, nil, fmt.Errorf("read state cache: %w", err) }

	var ptr any
	if cachePtr.Valid { ptr = cachePtr.Int64 } else { ptr = nil }
	rows, err := r.db.Query(ctx,
		`SELECT id, update_data FROM sp3_document_yjs_update
		 WHERE document_id = $1 AND ($2::bigint IS NULL OR id > $2::bigint)
		 ORDER BY id ASC`,
		docID, ptr)
	if err != nil { return nil, nil, fmt.Errorf("query updates: %w", err) }
	defer rows.Close()

	chunks := [][]byte{}
	if len(cache) > 0 { chunks = append(chunks, cache) }
	var lastID int64
	for rows.Next() {
		var id int64
		var data []byte
		if err := rows.Scan(&id, &data); err != nil {
			return nil, nil, fmt.Errorf("scan update: %w", err)
		}
		chunks = append(chunks, data)
		lastID = id
	}
	if err := rows.Err(); err != nil { return nil, nil, err }

	var lastPtr *int64
	if lastID != 0 { lastPtr = &lastID }
	return chunks, lastPtr, nil
}

// SnapshotInput is the data needed to persist a new snapshot.
type SnapshotInput struct {
	DocumentID     int64
	TakenBy        int64
	Kind           string
	Label          *string
	WorkflowStatus string
	YjsState       []byte
	ContentJSON    json.RawMessage
	LastUpdateID   *int64
}

func (r *Repository) CreateSnapshot(ctx context.Context, in SnapshotInput) (*Snapshot, error) {
	var s Snapshot
	err := r.db.QueryRow(ctx, `
		INSERT INTO sp3_document_snapshot
		    (document_id, taken_by, kind, label, workflow_status,
		     yjs_state, content_json, last_update_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id, document_id, taken_by, taken_at, kind::text, label,
		          workflow_status::text, yjs_state, content_json, last_update_id`,
		in.DocumentID, in.TakenBy, in.Kind, in.Label, in.WorkflowStatus,
		in.YjsState, in.ContentJSON, in.LastUpdateID,
	).Scan(&s.ID, &s.DocumentID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label,
		&s.WorkflowStatus, &s.YjsState, &s.ContentJSON, &s.LastUpdateID)
	if err != nil { return nil, fmt.Errorf("insert snapshot: %w", err) }
	return &s, nil
}

func (r *Repository) ListSnapshots(ctx context.Context, docID int64, limit int) ([]SnapshotSummary, error) {
	if limit <= 0 || limit > 200 { limit = 50 }
	rows, err := r.db.Query(ctx, `
		SELECT id, taken_by, taken_at, kind::text, label, workflow_status::text
		FROM sp3_document_snapshot WHERE document_id = $1
		ORDER BY taken_at DESC LIMIT $2`, docID, limit)
	if err != nil { return nil, err }
	defer rows.Close()
	out := []SnapshotSummary{}
	for rows.Next() {
		var s SnapshotSummary
		if err := rows.Scan(&s.ID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label, &s.WorkflowStatus); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) GetSnapshot(ctx context.Context, snapshotID int64) (*Snapshot, error) {
	var s Snapshot
	err := r.db.QueryRow(ctx, `
		SELECT id, document_id, taken_by, taken_at, kind::text, label,
		       workflow_status::text, yjs_state, content_json, last_update_id
		FROM sp3_document_snapshot WHERE id = $1`, snapshotID).
		Scan(&s.ID, &s.DocumentID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label,
			&s.WorkflowStatus, &s.YjsState, &s.ContentJSON, &s.LastUpdateID)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil { return nil, err }
	return &s, nil
}

func (r *Repository) ListPublishedSnapshots(ctx context.Context, docID int64) ([]SnapshotSummary, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, taken_by, taken_at, kind::text, label, workflow_status::text
		FROM sp3_document_snapshot
		WHERE document_id = $1 AND workflow_status = 'approved'
		ORDER BY taken_at DESC`, docID)
	if err != nil { return nil, err }
	defer rows.Close()
	out := []SnapshotSummary{}
	for rows.Next() {
		var s SnapshotSummary
		if err := rows.Scan(&s.ID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label, &s.WorkflowStatus); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) GetLatestPublishedSnapshot(ctx context.Context, docID int64) (*Snapshot, error) {
	var s Snapshot
	err := r.db.QueryRow(ctx, `
		SELECT id, document_id, taken_by, taken_at, kind::text, label,
		       workflow_status::text, yjs_state, content_json, last_update_id
		FROM sp3_document_snapshot
		WHERE document_id = $1 AND workflow_status = 'approved'
		ORDER BY taken_at DESC LIMIT 1`, docID).
		Scan(&s.ID, &s.DocumentID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label,
			&s.WorkflowStatus, &s.YjsState, &s.ContentJSON, &s.LastUpdateID)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil { return nil, err }
	return &s, nil
}
