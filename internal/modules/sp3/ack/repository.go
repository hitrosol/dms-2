package ack

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNoApprovedVersion = errors.New("ack: document has no approved version yet")

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// LatestApprovedSnapshotID returns the most recent approved snapshot for a
// document (kind='transition' AND workflow_status='approved'). Returns
// ErrNoApprovedVersion when the doc has never been approved.
func (r *Repository) LatestApprovedSnapshotID(ctx context.Context, docID int64) (int64, time.Time, error) {
	var id int64
	var at time.Time
	err := r.db.QueryRow(ctx, `
		SELECT id, taken_at FROM sp3_document_snapshot
		 WHERE document_id = $1
		   AND kind = 'transition'
		   AND workflow_status = 'approved'
		 ORDER BY taken_at DESC, id DESC
		 LIMIT 1`, docID).Scan(&id, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, time.Time{}, ErrNoApprovedVersion
	}
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("latest approved snapshot: %w", err)
	}
	return id, at, nil
}

// Upsert inserts an ack row for (userID, snapshotID); ON CONFLICT keeps the
// existing ack_at so a duplicate POST doesn't reset the timestamp.
func (r *Repository) Upsert(ctx context.Context, userID, snapshotID int64) (time.Time, error) {
	var at time.Time
	err := r.db.QueryRow(ctx, `
		INSERT INTO sp3_acknowledgement (user_id, snapshot_id)
		VALUES ($1, $2)
		ON CONFLICT (user_id, snapshot_id) DO UPDATE
		SET ack_at = sp3_acknowledgement.ack_at
		RETURNING ack_at`, userID, snapshotID).Scan(&at)
	if err != nil {
		return time.Time{}, fmt.Errorf("upsert ack: %w", err)
	}
	return at, nil
}

// Delete removes an ack row. Returns no error if the row didn't exist —
// the endpoint is idempotent from the user's perspective.
func (r *Repository) Delete(ctx context.Context, userID, snapshotID int64) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM sp3_acknowledgement WHERE user_id = $1 AND snapshot_id = $2`,
		userID, snapshotID)
	if err != nil {
		return fmt.Errorf("delete ack: %w", err)
	}
	return nil
}

// MyLatestAck returns the user's most recent ack for any approved snapshot
// of a document. nil/nil if the user has never acked any version.
func (r *Repository) MyLatestAck(ctx context.Context, userID, docID int64) (*int64, *time.Time, error) {
	var sid int64
	var at time.Time
	err := r.db.QueryRow(ctx, `
		SELECT a.snapshot_id, a.ack_at
		  FROM sp3_acknowledgement a
		  JOIN sp3_document_snapshot s ON s.id = a.snapshot_id
		 WHERE a.user_id = $1
		   AND s.document_id = $2
		   AND s.workflow_status = 'approved'
		 ORDER BY s.taken_at DESC, s.id DESC
		 LIMIT 1`, userID, docID).Scan(&sid, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("my latest ack: %w", err)
	}
	return &sid, &at, nil
}

// AcksForSnapshot lists all (user, ack_at) for a snapshot, joined with the
// username, sorted by ack_at ascending.
func (r *Repository) AcksForSnapshot(ctx context.Context, snapshotID int64) ([]AckEntry, error) {
	rows, err := r.db.Query(ctx, `
		SELECT a.user_id, u.username, a.ack_at
		  FROM sp3_acknowledgement a
		  JOIN core_user u ON u.id = a.user_id
		 WHERE a.snapshot_id = $1
		 ORDER BY a.ack_at ASC`, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("acks for snapshot: %w", err)
	}
	defer rows.Close()
	out := []AckEntry{}
	for rows.Next() {
		var e AckEntry
		if err := rows.Scan(&e.UserID, &e.Username, &e.AckAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// WorkspaceMembersMissingAck lists workspace members who have NOT acked the
// given snapshot — used to drive the "Pending" list. AckAt in returned
// entries is zero (sentinel).
func (r *Repository) WorkspaceMembersMissingAck(ctx context.Context, workspaceID, snapshotID int64) ([]AckEntry, error) {
	rows, err := r.db.Query(ctx, `
		SELECT m.user_id, u.username
		  FROM sp3_workspace_member m
		  JOIN core_user u ON u.id = m.user_id
		 WHERE m.workspace_id = $1
		   AND NOT EXISTS (
		       SELECT 1 FROM sp3_acknowledgement a
		        WHERE a.user_id = m.user_id AND a.snapshot_id = $2
		   )
		 ORDER BY u.username ASC`, workspaceID, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("members missing ack: %w", err)
	}
	defer rows.Close()
	out := []AckEntry{}
	for rows.Next() {
		var e AckEntry
		if err := rows.Scan(&e.UserID, &e.Username); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// WorkspaceMemberCount returns the total eligible-to-ack member count.
func (r *Repository) WorkspaceMemberCount(ctx context.Context, workspaceID int64) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM sp3_workspace_member WHERE workspace_id = $1`,
		workspaceID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("ws member count: %w", err)
	}
	return n, nil
}

// VersionsWithAckCount lists every approved snapshot for a document with a
// rolled-up ack count, chronological (oldest first). Caller marks the
// latest before serializing.
func (r *Repository) VersionsWithAckCount(ctx context.Context, docID int64) ([]VersionBreakdown, error) {
	rows, err := r.db.Query(ctx, `
		SELECT s.id, s.taken_at, u.username,
		       (SELECT COUNT(*) FROM sp3_acknowledgement a WHERE a.snapshot_id = s.id) AS ack_count
		  FROM sp3_document_snapshot s
		  LEFT JOIN core_user u ON u.id = s.taken_by
		 WHERE s.document_id = $1
		   AND s.kind = 'transition'
		   AND s.workflow_status = 'approved'
		 ORDER BY s.taken_at ASC, s.id ASC`, docID)
	if err != nil {
		return nil, fmt.Errorf("versions with ack count: %w", err)
	}
	defer rows.Close()
	out := []VersionBreakdown{}
	for rows.Next() {
		var v VersionBreakdown
		var by *string
		if err := rows.Scan(&v.SnapshotID, &v.ApprovedAt, &by, &v.AckCount); err != nil {
			return nil, err
		}
		v.ApprovedBy = by
		out = append(out, v)
	}
	return out, rows.Err()
}
