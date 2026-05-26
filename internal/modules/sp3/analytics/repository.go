package analytics

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// LoadCounts returns point-in-time tallies. Date range is ignored.
func (r *Repository) LoadCounts(ctx context.Context, p QueryParams) (Counts, error) {
	out := Counts{
		ByType:   map[string]int{},
		ByStatus: map[string]int{},
	}
	if len(p.WorkspaceIDs) == 0 {
		return out, nil
	}

	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM sp3_document
		WHERE workspace_id = ANY($1) AND status != 'archived'
	`, p.WorkspaceIDs).Scan(&out.TotalActive); err != nil {
		return out, fmt.Errorf("counts total_active: %w", err)
	}

	rows, err := r.db.Query(ctx, `
		SELECT type, COUNT(*) FROM sp3_document
		WHERE workspace_id = ANY($1) AND status != 'archived'
		GROUP BY type
	`, p.WorkspaceIDs)
	if err != nil {
		return out, fmt.Errorf("counts by_type: %w", err)
	}
	for rows.Next() {
		var t string
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			rows.Close()
			return out, err
		}
		out.ByType[t] = n
	}
	rows.Close()

	rows, err = r.db.Query(ctx, `
		SELECT status, COUNT(*) FROM sp3_document
		WHERE workspace_id = ANY($1)
		GROUP BY status
	`, p.WorkspaceIDs)
	if err != nil {
		return out, fmt.Errorf("counts by_status: %w", err)
	}
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			rows.Close()
			return out, err
		}
		out.ByStatus[s] = n
	}
	rows.Close()

	// ack_pending_total: sum across approved (non-archived) docs of
	// (eligible workspace members − acks on latest approved snapshot).
	if err := r.db.QueryRow(ctx, `
		WITH latest_approved AS (
			SELECT DISTINCT ON (d.id)
				d.id AS doc_id, d.workspace_id, s.id AS snapshot_id
			FROM sp3_document d
			JOIN sp3_document_snapshot s ON s.document_id = d.id AND s.workflow_status = 'approved'
			WHERE d.workspace_id = ANY($1) AND d.status != 'archived'
			ORDER BY d.id, s.taken_at DESC
		),
		eligible AS (
			SELECT la.doc_id, COUNT(m.user_id) AS n
			FROM latest_approved la
			JOIN sp3_workspace_member m ON m.workspace_id = la.workspace_id
			GROUP BY la.doc_id
		),
		acked AS (
			SELECT la.doc_id, COUNT(a.user_id) AS n
			FROM latest_approved la
			LEFT JOIN sp3_acknowledgement a ON a.snapshot_id = la.snapshot_id
			GROUP BY la.doc_id
		)
		SELECT COALESCE(SUM(GREATEST(e.n - COALESCE(a.n, 0), 0)), 0)
		FROM eligible e
		LEFT JOIN acked a ON a.doc_id = e.doc_id
	`, p.WorkspaceIDs).Scan(&out.AckPendingTotal); err != nil {
		return out, fmt.Errorf("counts ack_pending_total: %w", err)
	}

	return out, nil
}
