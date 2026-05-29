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

// ClaimEditorSlot registers a connection for (docID, userID) atomically.
// First connection from this user on the doc consumes one of the quota
// slots; subsequent connections (extra tabs) only bump conn_count so the
// same user never burns more than one slot.
//
// Returns ok=false when the user has no existing slot AND the doc is at
// capacity — caller falls back to viewer mode.
func (r *Repository) ClaimEditorSlot(ctx context.Context, docID, userID int64) (bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return false, fmt.Errorf("claim begin: %w", err) }
	defer tx.Rollback(ctx)

	var existing int
	err = tx.QueryRow(ctx,
		`SELECT conn_count FROM sp3_document_editor_session
		 WHERE doc_id = $1 AND user_id = $2 FOR UPDATE`, docID, userID).Scan(&existing)
	hasRow := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("claim select session: %w", err)
	}

	if hasRow {
		if _, err := tx.Exec(ctx,
			`UPDATE sp3_document_editor_session
			   SET conn_count = conn_count + 1, last_seen_at = NOW()
			 WHERE doc_id = $1 AND user_id = $2`, docID, userID); err != nil {
			return false, fmt.Errorf("claim bump: %w", err)
		}
		return true, tx.Commit(ctx)
	}

	// New user on this doc — must consume a quota slot.
	var count int
	err = tx.QueryRow(ctx,
		`SELECT active_editor_count FROM sp3_document WHERE id = $1 FOR UPDATE`,
		docID).Scan(&count)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil { return false, fmt.Errorf("claim select doc: %w", err) }

	if count >= MaxConcurrentEditors {
		return false, tx.Commit(ctx)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO sp3_document_editor_session (doc_id, user_id) VALUES ($1, $2)`,
		docID, userID); err != nil {
		return false, fmt.Errorf("claim insert session: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE sp3_document SET active_editor_count = active_editor_count + 1
		 WHERE id = $1`, docID); err != nil {
		return false, fmt.Errorf("claim incr counter: %w", err)
	}
	return true, tx.Commit(ctx)
}

// ReleaseEditorSlot drops one of the user's connections to the doc. Only
// when the user's last connection closes is the quota slot freed.
// Idempotent — no row, no error.
func (r *Repository) ReleaseEditorSlot(ctx context.Context, docID, userID int64) error {
	tx, err := r.db.Begin(ctx)
	if err != nil { return fmt.Errorf("release begin: %w", err) }
	defer tx.Rollback(ctx)

	var conn int
	err = tx.QueryRow(ctx,
		`SELECT conn_count FROM sp3_document_editor_session
		 WHERE doc_id = $1 AND user_id = $2 FOR UPDATE`, docID, userID).Scan(&conn)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return tx.Commit(ctx)
	}
	if err != nil { return fmt.Errorf("release select: %w", err) }

	if conn > 1 {
		if _, err := tx.Exec(ctx,
			`UPDATE sp3_document_editor_session
			   SET conn_count = conn_count - 1, last_seen_at = NOW()
			 WHERE doc_id = $1 AND user_id = $2`, docID, userID); err != nil {
			return fmt.Errorf("release decr: %w", err)
		}
		return tx.Commit(ctx)
	}

	if _, err := tx.Exec(ctx,
		`DELETE FROM sp3_document_editor_session WHERE doc_id = $1 AND user_id = $2`,
		docID, userID); err != nil {
		return fmt.Errorf("release delete: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE sp3_document SET active_editor_count = GREATEST(active_editor_count - 1, 0)
		 WHERE id = $1`, docID); err != nil {
		return fmt.Errorf("release decr counter: %w", err)
	}
	return tx.Commit(ctx)
}

// ReconcileEditorSessions applies the sidecar's authoritative snapshot:
// sessions[docID][userID] = connCount. Anything not present (whole doc or
// individual user) is purged and its counter zeroed.
//
// Single-sidecar assumption: caller is the only source of truth.
func (r *Repository) ReconcileEditorSessions(ctx context.Context, sessions map[int64]map[int64]int) error {
	tx, err := r.db.Begin(ctx)
	if err != nil { return fmt.Errorf("reconcile begin: %w", err) }
	defer tx.Rollback(ctx)

	docIDs := make([]int64, 0, len(sessions))
	for id := range sessions { docIDs = append(docIDs, id) }

	if _, err := tx.Exec(ctx,
		`DELETE FROM sp3_document_editor_session
		 WHERE doc_id != ALL($1::bigint[])`, docIDs); err != nil {
		return fmt.Errorf("reconcile delete docs: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE sp3_document SET active_editor_count = 0
		 WHERE active_editor_count > 0 AND id != ALL($1::bigint[])`, docIDs); err != nil {
		return fmt.Errorf("reconcile zero counters: %w", err)
	}

	for docID, userMap := range sessions {
		userIDs := make([]int64, 0, len(userMap))
		for uid := range userMap { userIDs = append(userIDs, uid) }
		if _, err := tx.Exec(ctx,
			`DELETE FROM sp3_document_editor_session
			 WHERE doc_id = $1 AND user_id != ALL($2::bigint[])`, docID, userIDs); err != nil {
			return fmt.Errorf("reconcile delete users: %w", err)
		}
		for uid, count := range userMap {
			if count < 1 { count = 1 }
			if _, err := tx.Exec(ctx, `
				INSERT INTO sp3_document_editor_session (doc_id, user_id, conn_count, last_seen_at)
				VALUES ($1, $2, $3, NOW())
				ON CONFLICT (doc_id, user_id)
				DO UPDATE SET conn_count = EXCLUDED.conn_count, last_seen_at = NOW()
			`, docID, uid, count); err != nil {
				return fmt.Errorf("reconcile upsert session: %w", err)
			}
		}
		unique := len(userIDs)
		if unique > MaxConcurrentEditors { unique = MaxConcurrentEditors }
		if _, err := tx.Exec(ctx,
			`UPDATE sp3_document SET active_editor_count = $2 WHERE id = $1`,
			docID, unique); err != nil {
			return fmt.Errorf("reconcile set counter: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// GetEditorCount returns the current active editor count for a document.
// Useful for tests and admin tooling — the verify path goes through
// ClaimEditorSlot, not this read-then-write pattern.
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
// ListForWorkspace returns non-archived documents in a workspace, with the
// is_favorite flag resolved for userID (pass 0 to always get false).
func (r *Repository) ListForWorkspace(ctx context.Context, workspaceID, userID int64) ([]*Document, error) {
	rows, err := r.db.Query(ctx, `
		SELECT d.id, d.workspace_id, d.title, d.type::text, d.document_number, d.status::text,
		       d.yjs_state_cache, d.yjs_cache_update_id, d.active_editor_count,
		       (fav.user_id IS NOT NULL) AS is_favorite,
		       d.created_at, d.created_by, d.updated_at, d.updated_by
		  FROM sp3_document d
		  LEFT JOIN sp3_document_favorite fav
		    ON fav.document_id = d.id AND fav.user_id = $2
		 WHERE d.workspace_id = $1 AND d.status != 'archived'
		 ORDER BY d.updated_at DESC`, workspaceID, userID)
	if err != nil {
		return nil, fmt.Errorf("list documents: %w", err)
	}
	defer rows.Close()
	out := []*Document{}
	for rows.Next() {
		var doc Document
		if err := rows.Scan(&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Type,
			&doc.DocumentNumber, &doc.Status, &doc.YjsStateCache, &doc.YjsCacheUpdateID,
			&doc.ActiveEditorCount, &doc.IsFavorite,
			&doc.CreatedAt, &doc.CreatedBy, &doc.UpdatedAt, &doc.UpdatedBy); err != nil {
			return nil, err
		}
		out = append(out, &doc)
	}
	return out, rows.Err()
}

// AddFavorite idempotently marks a document as favorite for the user.
func (r *Repository) AddFavorite(ctx context.Context, documentID, userID int64) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sp3_document_favorite (document_id, user_id)
		VALUES ($1, $2) ON CONFLICT DO NOTHING`, documentID, userID)
	return err
}

// RemoveFavorite idempotently removes a document favorite (no-op if absent).
func (r *Repository) RemoveFavorite(ctx context.Context, documentID, userID int64) error {
	_, err := r.db.Exec(ctx,
		"DELETE FROM sp3_document_favorite WHERE document_id=$1 AND user_id=$2",
		documentID, userID)
	return err
}

// ListFavorites returns the user's favorited non-archived documents across all
// workspaces they are still a member of. is_favorite is always true here.
func (r *Repository) ListFavorites(ctx context.Context, userID int64) ([]*Document, error) {
	rows, err := r.db.Query(ctx, `
		SELECT d.id, d.workspace_id, d.title, d.type::text, d.document_number, d.status::text,
		       d.yjs_state_cache, d.yjs_cache_update_id, d.active_editor_count,
		       TRUE AS is_favorite,
		       d.created_at, d.created_by, d.updated_at, d.updated_by
		  FROM sp3_document d
		  JOIN sp3_document_favorite fav ON fav.document_id = d.id AND fav.user_id = $1
		  JOIN sp3_workspace_member m ON m.workspace_id = d.workspace_id AND m.user_id = $1
		 WHERE d.status != 'archived'
		 ORDER BY d.updated_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list favorite documents: %w", err)
	}
	defer rows.Close()
	out := []*Document{}
	for rows.Next() {
		var doc Document
		if err := rows.Scan(&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Type,
			&doc.DocumentNumber, &doc.Status, &doc.YjsStateCache, &doc.YjsCacheUpdateID,
			&doc.ActiveEditorCount, &doc.IsFavorite,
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
	TransitionNote *string
}

func (r *Repository) CreateSnapshot(ctx context.Context, in SnapshotInput) (*Snapshot, error) {
	var s Snapshot
	err := r.db.QueryRow(ctx, `
		INSERT INTO sp3_document_snapshot
		    (document_id, taken_by, kind, label, workflow_status,
		     yjs_state, content_json, last_update_id, transition_note)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id, document_id, taken_by, taken_at, kind::text, label,
		          workflow_status::text, yjs_state, content_json, last_update_id, transition_note`,
		in.DocumentID, in.TakenBy, in.Kind, in.Label, in.WorkflowStatus,
		in.YjsState, in.ContentJSON, in.LastUpdateID, in.TransitionNote,
	).Scan(&s.ID, &s.DocumentID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label,
		&s.WorkflowStatus, &s.YjsState, &s.ContentJSON, &s.LastUpdateID, &s.TransitionNote)
	if err != nil { return nil, fmt.Errorf("insert snapshot: %w", err) }
	return &s, nil
}

// GetPreviousSnapshot returns the snapshot taken immediately before the
// given one for the same doc. Returns (nil, nil) when this is the oldest
// snapshot in the doc.
func (r *Repository) GetPreviousSnapshot(ctx context.Context, snapshotID int64) (*Snapshot, error) {
	var s Snapshot
	err := r.db.QueryRow(ctx, `
		SELECT id, document_id, taken_by, taken_at, kind::text, label,
		       workflow_status::text, yjs_state, content_json, last_update_id, transition_note
		FROM sp3_document_snapshot
		WHERE document_id = (SELECT document_id FROM sp3_document_snapshot WHERE id = $1)
		  AND taken_at < (SELECT taken_at FROM sp3_document_snapshot WHERE id = $1)
		ORDER BY taken_at DESC LIMIT 1`, snapshotID).
		Scan(&s.ID, &s.DocumentID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label,
			&s.WorkflowStatus, &s.YjsState, &s.ContentJSON, &s.LastUpdateID, &s.TransitionNote)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil { return nil, err }
	return &s, nil
}

// ClientAuthor pairs the per-user identity columns we need for diff
// attribution. Built by a single query over the op log so the sidecar can
// map item.id.client → who actually edited.
type ClientAuthor struct {
	UserID   int64
	Username string
}

// ListClientUserMap returns the mapping of Yjs clientID → user for every
// distinct client that has ever written to the doc. Used by the diff
// endpoint to attribute insertions to a human author + color.
func (r *Repository) ListClientUserMap(ctx context.Context, docID int64) (map[int64]ClientAuthor, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT ON (u.client_id) u.client_id, u.user_id, c.username
		FROM sp3_document_yjs_update u
		JOIN core_user c ON c.id = u.user_id
		WHERE u.document_id = $1 AND u.client_id IS NOT NULL`, docID)
	if err != nil { return nil, fmt.Errorf("client user map: %w", err) }
	defer rows.Close()
	out := map[int64]ClientAuthor{}
	for rows.Next() {
		var clientID, userID int64
		var username string
		if err := rows.Scan(&clientID, &userID, &username); err != nil { return nil, err }
		out[clientID] = ClientAuthor{UserID: userID, Username: username}
	}
	return out, rows.Err()
}

// UpdateSnapshotLabel sets (or clears, when label is nil) the human-readable
// name attached to a snapshot. Auto snapshots start unlabeled; users can
// promote one by giving it a name later.
func (r *Repository) UpdateSnapshotLabel(ctx context.Context, snapshotID int64, label *string) error {
	tag, err := r.db.Exec(ctx,
		`UPDATE sp3_document_snapshot SET label = $2 WHERE id = $1`,
		snapshotID, label)
	if err != nil { return fmt.Errorf("update snapshot label: %w", err) }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

// LatestSnapshotUpdateID returns the last_update_id of the doc's most recent
// snapshot (any kind). Returns (0, nil) when the doc has no snapshots yet or
// when the latest snapshot has a NULL last_update_id (legacy or restore marker).
//
// Used by auto-snapshot to skip work when nothing new has happened since the
// previous snapshot.
func (r *Repository) LatestSnapshotUpdateID(ctx context.Context, docID int64) (int64, error) {
	var last sql.NullInt64
	err := r.db.QueryRow(ctx, `
		SELECT last_update_id FROM sp3_document_snapshot
		WHERE document_id = $1
		ORDER BY taken_at DESC LIMIT 1`, docID).Scan(&last)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil { return 0, fmt.Errorf("latest snapshot update id: %w", err) }
	if !last.Valid { return 0, nil }
	return last.Int64, nil
}

// ListSnapshots returns snapshots for a doc, newest first, each enriched
// with the distinct users who authored op-log updates in the window covered
// by that snapshot. Window = (prev_snapshot.last_update_id, this.last_update_id].
// Restore markers (last_update_id IS NULL) have no contributors.
func (r *Repository) ListSnapshots(ctx context.Context, docID int64, limit int) ([]SnapshotSummary, error) {
	if limit <= 0 || limit > 200 { limit = 50 }
	rows, err := r.db.Query(ctx, `
		SELECT s.id, s.taken_by, COALESCE(taker.username, ''),
		       s.taken_at, s.kind::text, s.label, s.workflow_status::text, s.transition_note,
		  COALESCE((
		    SELECT json_agg(json_build_object('user_id', x.user_id, 'username', x.username)
		                    ORDER BY x.username)
		    FROM (
		      SELECT DISTINCT u.user_id, cu.username
		      FROM sp3_document_yjs_update u
		      JOIN core_user cu ON cu.id = u.user_id
		      WHERE u.document_id = s.document_id
		        AND s.last_update_id IS NOT NULL
		        AND u.id <= s.last_update_id
		        AND u.id > COALESCE((
		          SELECT last_update_id FROM sp3_document_snapshot
		          WHERE document_id = s.document_id
		            AND taken_at < s.taken_at
		            AND last_update_id IS NOT NULL
		          ORDER BY taken_at DESC LIMIT 1
		        ), 0)
		    ) x
		  ), '[]'::json) AS contributors
		FROM sp3_document_snapshot s
		LEFT JOIN core_user taker ON taker.id = s.taken_by
		WHERE s.document_id = $1
		ORDER BY s.taken_at DESC LIMIT $2`, docID, limit)
	if err != nil { return nil, err }
	defer rows.Close()
	out := []SnapshotSummary{}
	for rows.Next() {
		var s SnapshotSummary
		var contribJSON []byte
		if err := rows.Scan(&s.ID, &s.TakenBy, &s.TakenByUsername, &s.TakenAt, &s.Kind, &s.Label, &s.WorkflowStatus, &s.TransitionNote, &contribJSON); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(contribJSON, &s.Contributors); err != nil {
			return nil, fmt.Errorf("unmarshal contributors: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) GetSnapshot(ctx context.Context, snapshotID int64) (*Snapshot, error) {
	var s Snapshot
	err := r.db.QueryRow(ctx, `
		SELECT id, document_id, taken_by, taken_at, kind::text, label,
		       workflow_status::text, yjs_state, content_json, last_update_id, transition_note
		FROM sp3_document_snapshot WHERE id = $1`, snapshotID).
		Scan(&s.ID, &s.DocumentID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label,
			&s.WorkflowStatus, &s.YjsState, &s.ContentJSON, &s.LastUpdateID, &s.TransitionNote)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil { return nil, err }
	return &s, nil
}

// GetPreviousApprovedSnapshot returns the most recent approved snapshot for
// the same document that was taken strictly before the given snapshot. Returns
// nil (not ErrNotFound) when there is no earlier approved version — the caller
// typically renders an empty-state instead of a 404.
func (r *Repository) GetPreviousApprovedSnapshot(ctx context.Context, snapshotID int64) (*Snapshot, error) {
	var s Snapshot
	err := r.db.QueryRow(ctx, `
		SELECT id, document_id, taken_by, taken_at, kind::text, label,
		       workflow_status::text, yjs_state, content_json, last_update_id, transition_note
		FROM sp3_document_snapshot
		WHERE document_id = (SELECT document_id FROM sp3_document_snapshot WHERE id = $1)
		  AND workflow_status = 'approved'
		  AND taken_at < (SELECT taken_at FROM sp3_document_snapshot WHERE id = $1)
		ORDER BY taken_at DESC
		LIMIT 1`, snapshotID).
		Scan(&s.ID, &s.DocumentID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label,
			&s.WorkflowStatus, &s.YjsState, &s.ContentJSON, &s.LastUpdateID, &s.TransitionNote)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil { return nil, err }
	return &s, nil
}

func (r *Repository) ListPublishedSnapshots(ctx context.Context, docID int64) ([]SnapshotSummary, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, taken_by, taken_at, kind::text, label, workflow_status::text, transition_note
		FROM sp3_document_snapshot
		WHERE document_id = $1 AND workflow_status = 'approved'
		ORDER BY taken_at DESC`, docID)
	if err != nil { return nil, err }
	defer rows.Close()
	out := []SnapshotSummary{}
	for rows.Next() {
		var s SnapshotSummary
		if err := rows.Scan(&s.ID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label, &s.WorkflowStatus, &s.TransitionNote); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// UpdateStatus changes the doc's status, but ONLY if its current status matches
// expectedFrom. Used for optimistic concurrency on workflow transitions — if
// two callers race to transition the same doc, the second one fails (0 rows).
//
// Returns true if the update applied, false if no rows matched.
func (r *Repository) UpdateStatus(ctx context.Context, tx pgx.Tx, docID int64, expectedFrom, newStatus string) (bool, error) {
	tag, err := tx.Exec(ctx,
		`UPDATE sp3_document SET status = $1, updated_at = NOW() WHERE id = $2 AND status = $3`,
		newStatus, docID, expectedFrom)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// GetWorkspaceNumberingConfigTx fetches the numbering pattern and dept_code
// of the workspace inside the given transaction. Used by the Approve path of
// TransitionDoc to render the document_number.
func (r *Repository) GetWorkspaceNumberingConfigTx(ctx context.Context, tx pgx.Tx, workspaceID int64) (string, *string, error) {
	var pattern string
	var deptCode *string
	err := tx.QueryRow(ctx,
		`SELECT numbering_pattern, dept_code FROM sp3_workspace WHERE id = $1`,
		workspaceID,
	).Scan(&pattern, &deptCode)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return "", nil, fmt.Errorf("workspace not found: %d", workspaceID)
	}
	if err != nil {
		return "", nil, fmt.Errorf("get workspace numbering config: %w", err)
	}
	return pattern, deptCode, nil
}

// AllocateNumberingCounterTx atomically returns the next counter value for
// (workspace, docType, year). UPSERT semantics: row is created with counter=1
// on first call, otherwise incremented and returned. Row lock is implicit
// from ON CONFLICT DO UPDATE — serializing concurrent Approve calls per
// (workspace, type, year).
func (r *Repository) AllocateNumberingCounterTx(ctx context.Context, tx pgx.Tx, workspaceID int64, docType string, year int) (int, error) {
	var counter int
	err := tx.QueryRow(ctx, `
		INSERT INTO sp3_numbering_counter (workspace_id, doc_type, year, counter)
		VALUES ($1, $2, $3, 1)
		ON CONFLICT (workspace_id, doc_type, year)
		DO UPDATE SET counter = sp3_numbering_counter.counter + 1
		RETURNING counter`,
		workspaceID, docType, year,
	).Scan(&counter)
	if err != nil {
		return 0, fmt.Errorf("allocate numbering counter: %w", err)
	}
	return counter, nil
}

// SetDocumentNumberTx writes the assigned document_number for a doc inside
// the given transaction. Idempotent — overwrites whatever's there, so callers
// should check document_number IS NULL before invoking.
func (r *Repository) SetDocumentNumberTx(ctx context.Context, tx pgx.Tx, docID int64, number string) error {
	_, err := tx.Exec(ctx,
		`UPDATE sp3_document SET document_number = $1, updated_at = NOW() WHERE id = $2`,
		number, docID)
	if err != nil {
		return fmt.Errorf("set document number: %w", err)
	}
	return nil
}

// HasApprovedSnapshot returns true if the document has at least one snapshot
// with workflow_status='approved'. Used by the biasa-user visibility filter.
func (r *Repository) HasApprovedSnapshot(ctx context.Context, docID int64) (bool, error) {
	var has bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(
		   SELECT 1 FROM sp3_document_snapshot
		   WHERE document_id = $1 AND workflow_status = 'approved'
		 )`, docID).Scan(&has)
	return has, err
}

// ListForWorkspaceForBiasa is like ListForWorkspace but filters out documents
// that have never had an approved snapshot. Used when caller's only role is
// 'user' (no working privileges).
func (r *Repository) ListForWorkspaceForBiasa(ctx context.Context, workspaceID int64) ([]*Document, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, workspace_id, title, type::text, document_number, status::text,
		       yjs_state_cache, yjs_cache_update_id, active_editor_count,
		       created_at, created_by, updated_at, updated_by
		  FROM sp3_document d
		 WHERE d.workspace_id = $1 AND d.status != 'archived'
		   AND EXISTS (
		     SELECT 1 FROM sp3_document_snapshot s
		     WHERE s.document_id = d.id AND s.workflow_status = 'approved'
		   )
		 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list documents (biasa): %w", err)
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

// CreateSnapshotInTx is CreateSnapshot but uses the provided transaction.
// Used by TransitionDoc so the snapshot + status update commit atomically.
func (r *Repository) CreateSnapshotInTx(ctx context.Context, tx pgx.Tx, in SnapshotInput) (*Snapshot, error) {
	var s Snapshot
	err := tx.QueryRow(ctx, `
		INSERT INTO sp3_document_snapshot
		    (document_id, taken_by, kind, label, workflow_status,
		     yjs_state, content_json, last_update_id, transition_note)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id, document_id, taken_by, taken_at, kind::text, label,
		          workflow_status::text, yjs_state, content_json, last_update_id, transition_note`,
		in.DocumentID, in.TakenBy, in.Kind, in.Label, in.WorkflowStatus,
		in.YjsState, in.ContentJSON, in.LastUpdateID, in.TransitionNote,
	).Scan(&s.ID, &s.DocumentID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label,
		&s.WorkflowStatus, &s.YjsState, &s.ContentJSON, &s.LastUpdateID, &s.TransitionNote)
	if err != nil {
		return nil, fmt.Errorf("insert snapshot (tx): %w", err)
	}
	return &s, nil
}

// GetUsername returns the core_user.username for a user id, or "" if not found.
// Used to stamp the exporter name into PDF footers.
func (r *Repository) GetUsername(ctx context.Context, userID int64) string {
	var username string
	err := r.db.QueryRow(ctx, `SELECT username FROM core_user WHERE id = $1`, userID).Scan(&username)
	if err != nil {
		return ""
	}
	return username
}

func (r *Repository) GetLatestPublishedSnapshot(ctx context.Context, docID int64) (*Snapshot, error) {
	var s Snapshot
	err := r.db.QueryRow(ctx, `
		SELECT id, document_id, taken_by, taken_at, kind::text, label,
		       workflow_status::text, yjs_state, content_json, last_update_id, transition_note
		FROM sp3_document_snapshot
		WHERE document_id = $1 AND workflow_status = 'approved'
		ORDER BY taken_at DESC LIMIT 1`, docID).
		Scan(&s.ID, &s.DocumentID, &s.TakenBy, &s.TakenAt, &s.Kind, &s.Label,
			&s.WorkflowStatus, &s.YjsState, &s.ContentJSON, &s.LastUpdateID, &s.TransitionNote)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil { return nil, err }
	return &s, nil
}
