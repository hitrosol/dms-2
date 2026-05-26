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

// LoadAck computes workspace-average ack rate, top pending docs, and
// optionally per-workspace breakdown (only for global surface).
func (r *Repository) LoadAck(ctx context.Context, p QueryParams) (Ack, error) {
	out := Ack{
		TopPendingDocs: []TopPendingDoc{},
		PerWorkspace:   []WorkspaceAckRow{},
	}
	if len(p.WorkspaceIDs) == 0 {
		return out, nil
	}

	// Shared CTE: per approved (non-archived) doc, resolve latest approved
	// snapshot + eligible + acked counts.
	const cte = `
		WITH latest_approved AS (
			SELECT DISTINCT ON (d.id)
				d.id AS doc_id, d.workspace_id, d.title, s.id AS snapshot_id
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
		),
		rolled AS (
			SELECT la.doc_id, la.workspace_id, la.title,
			       e.n AS eligible, COALESCE(a.n, 0) AS acked,
			       GREATEST(e.n - COALESCE(a.n, 0), 0) AS pending,
			       CASE WHEN e.n = 0 THEN 0 ELSE COALESCE(a.n, 0)::float / e.n END AS rate
			FROM latest_approved la
			JOIN eligible e ON e.doc_id = la.doc_id
			LEFT JOIN acked a ON a.doc_id = la.doc_id
		)
	`

	var avgRate float64
	if err := r.db.QueryRow(ctx,
		cte+`SELECT COALESCE(AVG(rate), 0)::float8 FROM rolled`,
		p.WorkspaceIDs,
	).Scan(&avgRate); err != nil {
		return out, fmt.Errorf("ack avg_rate: %w", err)
	}
	out.WorkspaceAvgRate = avgRate

	rows, err := r.db.Query(ctx,
		cte+`SELECT doc_id, title, pending, eligible FROM rolled
		     ORDER BY pending DESC, doc_id LIMIT 5`,
		p.WorkspaceIDs,
	)
	if err != nil {
		return out, fmt.Errorf("ack top_pending: %w", err)
	}
	for rows.Next() {
		var d TopPendingDoc
		if err := rows.Scan(&d.DocID, &d.Title, &d.Pending, &d.Eligible); err != nil {
			rows.Close()
			return out, err
		}
		out.TopPendingDocs = append(out.TopPendingDocs, d)
	}
	rows.Close()

	if p.IncludePerWorkspace {
		rows, err = r.db.Query(ctx,
			cte+`SELECT r.workspace_id, w.name, COUNT(*), COALESCE(AVG(r.rate), 0)::float8
			     FROM rolled r JOIN sp3_workspace w ON w.id = r.workspace_id
			     GROUP BY r.workspace_id, w.name
			     ORDER BY AVG(r.rate) ASC, w.name`,
			p.WorkspaceIDs,
		)
		if err != nil {
			return out, fmt.Errorf("ack per_workspace: %w", err)
		}
		for rows.Next() {
			var row WorkspaceAckRow
			if err := rows.Scan(&row.WorkspaceID, &row.Name, &row.DocCount, &row.Rate); err != nil {
				rows.Close()
				return out, err
			}
			out.PerWorkspace = append(out.PerWorkspace, row)
		}
		rows.Close()
	}

	return out, nil
}

// LoadActivity aggregates sp3_audit_log rows in the date window.
func (r *Repository) LoadActivity(ctx context.Context, p QueryParams) (Activity, error) {
	out := Activity{
		PerDay:          []DayCount{},
		ByCategory:      map[string]int{},
		TopContributors: []NamedCount{},
	}
	if len(p.WorkspaceIDs) == 0 {
		return out, nil
	}

	rows, err := r.db.Query(ctx, `
		SELECT to_char(date_trunc('day', occurred_at), 'YYYY-MM-DD'),
		       COUNT(*)
		FROM sp3_audit_log
		WHERE workspace_id = ANY($1)
		  AND occurred_at >= $2 AND occurred_at < $3
		GROUP BY date_trunc('day', occurred_at)
		ORDER BY date_trunc('day', occurred_at)
	`, p.WorkspaceIDs, p.From, p.To)
	if err != nil { return out, fmt.Errorf("activity per_day: %w", err) }
	for rows.Next() {
		var d DayCount
		if err := rows.Scan(&d.Date, &d.Count); err != nil { rows.Close(); return out, err }
		out.PerDay = append(out.PerDay, d)
	}
	rows.Close()

	rows, err = r.db.Query(ctx, `
		SELECT split_part(action, '.', 1) AS cat, COUNT(*)
		FROM sp3_audit_log
		WHERE workspace_id = ANY($1)
		  AND occurred_at >= $2 AND occurred_at < $3
		GROUP BY split_part(action, '.', 1)
	`, p.WorkspaceIDs, p.From, p.To)
	if err != nil { return out, fmt.Errorf("activity by_category: %w", err) }
	for rows.Next() {
		var cat string; var n int
		if err := rows.Scan(&cat, &n); err != nil { rows.Close(); return out, err }
		out.ByCategory[cat] = n
	}
	rows.Close()

	rows, err = r.db.Query(ctx, `
		SELECT a.actor_user_id, COALESCE(a.actor_username, u.username, '?'), COUNT(*) AS n
		FROM sp3_audit_log a
		LEFT JOIN core_user u ON u.id = a.actor_user_id
		WHERE a.workspace_id = ANY($1)
		  AND a.occurred_at >= $2 AND a.occurred_at < $3
		  AND a.actor_user_id IS NOT NULL
		GROUP BY a.actor_user_id, a.actor_username, u.username
		ORDER BY n DESC, a.actor_user_id
		LIMIT 5
	`, p.WorkspaceIDs, p.From, p.To)
	if err != nil { return out, fmt.Errorf("activity top_contributors: %w", err) }
	for rows.Next() {
		var nc NamedCount
		if err := rows.Scan(&nc.UserID, &nc.Username, &nc.Count); err != nil { rows.Close(); return out, err }
		out.TopContributors = append(out.TopContributors, nc)
	}
	rows.Close()

	return out, nil
}
