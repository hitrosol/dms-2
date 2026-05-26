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

// LoadWorkflow computes avg time-to-approval, approved-per-day series, and
// top approvers. Time-windowed by p.From / p.To over snapshot.taken_at.
func (r *Repository) LoadWorkflow(ctx context.Context, p QueryParams) (Workflow, error) {
	out := Workflow{
		ApprovedPerDay: []DayCount{},
		TopApprovers:   []NamedCount{},
	}
	if len(p.WorkspaceIDs) == 0 {
		return out, nil
	}

	// avg_days_to_approval — only counts docs whose FIRST approved-transition
	// snapshot falls in window.
	var avg *float64
	if err := r.db.QueryRow(ctx, `
		WITH first_approved AS (
			SELECT s.document_id,
			       MIN(s.taken_at) AS approved_at
			FROM sp3_document_snapshot s
			JOIN sp3_document d ON d.id = s.document_id
			WHERE s.workflow_status = 'approved'
			  AND s.kind = 'transition'
			  AND d.workspace_id = ANY($1)
			GROUP BY s.document_id
		)
		SELECT AVG(EXTRACT(EPOCH FROM (fa.approved_at - d.created_at)) / 86400.0)::float8
		FROM first_approved fa
		JOIN sp3_document d ON d.id = fa.document_id
		WHERE fa.approved_at >= $2 AND fa.approved_at < $3
	`, p.WorkspaceIDs, p.From, p.To).Scan(&avg); err != nil {
		return out, fmt.Errorf("workflow avg: %w", err)
	}
	out.AvgDaysToApproval = avg

	rows, err := r.db.Query(ctx, `
		SELECT to_char(date_trunc('day', s.taken_at), 'YYYY-MM-DD'),
		       COUNT(*)
		FROM sp3_document_snapshot s
		JOIN sp3_document d ON d.id = s.document_id
		WHERE s.workflow_status = 'approved' AND s.kind = 'transition'
		  AND d.workspace_id = ANY($1)
		  AND s.taken_at >= $2 AND s.taken_at < $3
		GROUP BY date_trunc('day', s.taken_at)
		ORDER BY date_trunc('day', s.taken_at)
	`, p.WorkspaceIDs, p.From, p.To)
	if err != nil {
		return out, fmt.Errorf("workflow per_day: %w", err)
	}
	for rows.Next() {
		var d DayCount
		if err := rows.Scan(&d.Date, &d.Count); err != nil {
			rows.Close()
			return out, err
		}
		out.ApprovedPerDay = append(out.ApprovedPerDay, d)
	}
	rows.Close()

	rows, err = r.db.Query(ctx, `
		SELECT s.taken_by, u.username, COUNT(*) AS n
		FROM sp3_document_snapshot s
		JOIN sp3_document d ON d.id = s.document_id
		JOIN core_user u ON u.id = s.taken_by
		WHERE s.workflow_status = 'approved' AND s.kind = 'transition'
		  AND d.workspace_id = ANY($1)
		  AND s.taken_at >= $2 AND s.taken_at < $3
		GROUP BY s.taken_by, u.username
		ORDER BY n DESC, s.taken_by
		LIMIT 5
	`, p.WorkspaceIDs, p.From, p.To)
	if err != nil {
		return out, fmt.Errorf("workflow top_approvers: %w", err)
	}
	for rows.Next() {
		var nc NamedCount
		if err := rows.Scan(&nc.UserID, &nc.Username, &nc.Count); err != nil {
			rows.Close()
			return out, err
		}
		out.TopApprovers = append(out.TopApprovers, nc)
	}
	rows.Close()
	return out, nil
}
