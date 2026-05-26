# SP3 F16 Analytics Dashboard — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Surface operational insights from existing SP3 data (documents, snapshots, acks, audit log) through a dashboard with count tiles, time-series charts, breakdowns, and top-N lists. Two surfaces: per-workspace + global admin.

**Architecture:** New `internal/modules/sp3/analytics/` package — read-only repository over existing tables, single REST endpoint returning a composite summary payload, tiered permission gate (drafter+ per workspace OR admin_sp3 narrowed). Frontend uses recharts for time-series + bars. No new tables, no caching layer.

**Tech Stack:** Go (pgx, chi), Postgres aggregations, React + TypeScript + Vite, TanStack Query, recharts (~80KB gzip — new dep).

**Spec:** [`docs/superpowers/specs/2026-05-26-sp3-f16-analytics-design.md`](../specs/2026-05-26-sp3-f16-analytics-design.md)

---

## Task 1: Model + Repository (counts) + integration test

**Files:**
- Create: `internal/modules/sp3/analytics/model.go`
- Create: `internal/modules/sp3/analytics/repository.go`
- Create: `internal/modules/sp3/analytics/repository_int_test.go`

- [ ] **Step 1: Write model.go**

```go
// Package analytics implements the SP3 dashboard (F16). Read-only aggregations
// over existing tables — no new persistence, no instrumentation.
package analytics

import "time"

type Summary struct {
	Scope    Scope    `json:"scope"`
	Counts   Counts   `json:"counts"`
	Workflow Workflow `json:"workflow"`
	Ack      Ack      `json:"ack"`
	Activity Activity `json:"activity"`
}

type Scope struct {
	WorkspaceID *int64    `json:"workspace_id,omitempty"`
	From        time.Time `json:"from"`
	To          time.Time `json:"to"`
}

type Counts struct {
	TotalActive     int            `json:"total_active"`
	ByType          map[string]int `json:"by_type"`
	ByStatus        map[string]int `json:"by_status"`
	AckPendingTotal int            `json:"ack_pending_total"`
}

type Workflow struct {
	AvgDaysToApproval *float64       `json:"avg_days_to_approval"` // null when no docs in window
	ApprovedPerDay    []DayCount     `json:"approved_per_day"`
	TopApprovers      []NamedCount   `json:"top_approvers"`
}

type Ack struct {
	WorkspaceAvgRate float64           `json:"workspace_avg_rate"`
	TopPendingDocs   []TopPendingDoc   `json:"top_pending_docs"`
	PerWorkspace     []WorkspaceAckRow `json:"per_workspace"`
}

type Activity struct {
	PerDay          []DayCount     `json:"per_day"`
	ByCategory      map[string]int `json:"by_category"`
	TopContributors []NamedCount   `json:"top_contributors"`
}

// DayCount is one entry of a time-series. Date is "YYYY-MM-DD" (caller-side
// resampling/padding may insert zero-count days).
type DayCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type NamedCount struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Count    int    `json:"count"`
}

type TopPendingDoc struct {
	DocID    int64  `json:"doc_id"`
	Title    string `json:"title"`
	Pending  int    `json:"pending"`
	Eligible int    `json:"eligible"`
}

type WorkspaceAckRow struct {
	WorkspaceID int64   `json:"workspace_id"`
	Name        string  `json:"name"`
	DocCount    int     `json:"doc_count"`
	Rate        float64 `json:"rate"`
}

// QueryParams is the cross-method filter contract. WorkspaceIDs is the set
// the repository will use in WHERE workspace_id = ANY($1). Empty slice means
// "no scope" — currently never produced by service (gate always narrows).
type QueryParams struct {
	WorkspaceIDs        []int64
	From                time.Time
	To                  time.Time
	IncludePerWorkspace bool // ack.per_workspace populated only for global
}
```

- [ ] **Step 2: Write repository.go with LoadCounts**

```go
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

	// total_active (status != 'archived')
	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM sp3_document
		WHERE workspace_id = ANY($1) AND status != 'archived'
	`, p.WorkspaceIDs).Scan(&out.TotalActive); err != nil {
		return out, fmt.Errorf("counts total_active: %w", err)
	}

	// by_type
	rows, err := r.db.Query(ctx, `
		SELECT type, COUNT(*) FROM sp3_document
		WHERE workspace_id = ANY($1) AND status != 'archived'
		GROUP BY type
	`, p.WorkspaceIDs)
	if err != nil {
		return out, fmt.Errorf("counts by_type: %w", err)
	}
	for rows.Next() {
		var t string; var n int
		if err := rows.Scan(&t, &n); err != nil { rows.Close(); return out, err }
		out.ByType[t] = n
	}
	rows.Close()

	// by_status (includes archived for full picture)
	rows, err = r.db.Query(ctx, `
		SELECT status, COUNT(*) FROM sp3_document
		WHERE workspace_id = ANY($1)
		GROUP BY status
	`, p.WorkspaceIDs)
	if err != nil {
		return out, fmt.Errorf("counts by_status: %w", err)
	}
	for rows.Next() {
		var s string; var n int
		if err := rows.Scan(&s, &n); err != nil { rows.Close(); return out, err }
		out.ByStatus[s] = n
	}
	rows.Close()

	// ack_pending_total: sum over approved docs of (eligible - acked_count)
	// where eligible = workspace members count for the doc's workspace,
	// acked_count = acks on the latest approved snapshot for the doc.
	//
	// CTE: for each approved doc, find latest_approved_snapshot.id, compare
	// eligible workspace membership vs ack count.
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
```

- [ ] **Step 3: Write integration test**

`internal/modules/sp3/analytics/repository_int_test.go`:

```go
//go:build integration

package analytics_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/analytics"
	"dms-2/internal/platform/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

func seedUserWs(t *testing.T, pool *pgxpool.Pool) (uid, wsID int64) {
	t.Helper()
	ctx := context.Background()
	var pid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u','x',false) RETURNING id`, pid).Scan(&uid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))
	_, err := pool.Exec(ctx,
		`INSERT INTO sp3_workspace_member (workspace_id, user_id) VALUES ($1,$2)`, wsID, uid)
	require.NoError(t, err)
	return uid, wsID
}

func insertDoc(t *testing.T, pool *pgxpool.Pool, wsID int64, title, docType, status string) int64 {
	t.Helper()
	var id int64
	require.NoError(t, pool.QueryRow(context.Background(),
		`INSERT INTO sp3_document (workspace_id, title, type, status, created_at)
		 VALUES ($1,$2,$3,$4, now()) RETURNING id`, wsID, title, docType, status).Scan(&id))
	return id
}

func TestRepo_LoadCounts(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	_, wsID := seedUserWs(t, pool)
	insertDoc(t, pool, wsID, "A", "sop", "draft")
	insertDoc(t, pool, wsID, "B", "sop", "approved")
	insertDoc(t, pool, wsID, "C", "kebijakan", "approved")
	insertDoc(t, pool, wsID, "D", "juknis", "archived")

	repo := analytics.NewRepository(pool)
	c, err := repo.LoadCounts(ctx, analytics.QueryParams{WorkspaceIDs: []int64{wsID}})
	require.NoError(t, err)
	require.Equal(t, 3, c.TotalActive) // archived excluded
	require.Equal(t, 2, c.ByType["sop"])
	require.Equal(t, 1, c.ByType["kebijakan"])
	require.Equal(t, 1, c.ByStatus["draft"])
	require.Equal(t, 2, c.ByStatus["approved"])
	require.Equal(t, 1, c.ByStatus["archived"])
}

// Helper for tests in T2/T3/T4 — expose marshaling helper so subagents can
// build snapshot rows easily without re-deriving the schema.
func mkJSON(s string) json.RawMessage { return json.RawMessage(s) }
```

- [ ] **Step 4: Run test**

```powershell
go test -tags=integration ./internal/modules/sp3/analytics -v -run TestRepo_LoadCounts
```

Expected: 1 PASS.

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/sp3/analytics/model.go internal/modules/sp3/analytics/repository.go internal/modules/sp3/analytics/repository_int_test.go
git commit -m "feat(sp3/analytics): model + LoadCounts query + integration test"
```

---

## Task 2: Workflow throughput queries + test

**Files:**
- Modify: `internal/modules/sp3/analytics/repository.go` (append `LoadWorkflow`)
- Modify: `internal/modules/sp3/analytics/repository_int_test.go` (append test)

- [ ] **Step 1: Append LoadWorkflow to repository.go**

```go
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
	// snapshot falls in window. Sub-query picks min(taken_at) per doc as the
	// "approval moment".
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

	// approved_per_day — grouped by date_trunc('day', taken_at) for transitions
	// to approved.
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
	if err != nil { return out, fmt.Errorf("workflow per_day: %w", err) }
	for rows.Next() {
		var d DayCount
		if err := rows.Scan(&d.Date, &d.Count); err != nil { rows.Close(); return out, err }
		out.ApprovedPerDay = append(out.ApprovedPerDay, d)
	}
	rows.Close()

	// top_approvers — count approved-transitions per taken_by, JOIN username.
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
	if err != nil { return out, fmt.Errorf("workflow top_approvers: %w", err) }
	for rows.Next() {
		var nc NamedCount
		if err := rows.Scan(&nc.UserID, &nc.Username, &nc.Count); err != nil { rows.Close(); return out, err }
		out.TopApprovers = append(out.TopApprovers, nc)
	}
	rows.Close()
	return out, nil
}
```

- [ ] **Step 2: Append test**

```go
func TestRepo_LoadWorkflow(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedUserWs(t, pool)

	docID := insertDoc(t, pool, wsID, "A", "sop", "approved")
	// transition snapshot 5 days ago for "doc A approved"
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_document_snapshot
			(document_id, taken_by, taken_at, kind, workflow_status, yjs_state, content_json)
		VALUES ($1,$2, now() - interval '5 days', 'transition', 'approved', E'\\x00', '{}')
	`, docID, uid)
	require.NoError(t, err)

	repo := analytics.NewRepository(pool)
	w, err := repo.LoadWorkflow(ctx, analytics.QueryParams{
		WorkspaceIDs: []int64{wsID},
		From:         time.Now().Add(-30 * 24 * time.Hour),
		To:           time.Now(),
	})
	require.NoError(t, err)
	require.NotNil(t, w.AvgDaysToApproval)
	require.Len(t, w.ApprovedPerDay, 1)
	require.Equal(t, 1, w.ApprovedPerDay[0].Count)
	require.Len(t, w.TopApprovers, 1)
	require.Equal(t, uid, w.TopApprovers[0].UserID)
	require.Equal(t, 1, w.TopApprovers[0].Count)
}
```

Add `"time"` import to test file if not already present.

- [ ] **Step 3: Run test**

```powershell
go test -tags=integration ./internal/modules/sp3/analytics -v -run TestRepo_LoadWorkflow
```

Expected: PASS.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/sp3/analytics/repository.go internal/modules/sp3/analytics/repository_int_test.go
git commit -m "feat(sp3/analytics): LoadWorkflow (avg time-to-approval + per-day + top approvers)"
```

---

## Task 3: Ack rate queries + test

**Files:**
- Modify: `internal/modules/sp3/analytics/repository.go` (append `LoadAck`)
- Modify: `internal/modules/sp3/analytics/repository_int_test.go` (append test)

- [ ] **Step 1: Append LoadAck**

```go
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

	// Build a CTE that resolves, per approved doc in scope, the latest approved
	// snapshot id + eligible + acked counts.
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

	// workspace_avg_rate
	var avgRate float64
	if err := r.db.QueryRow(ctx,
		cte+`SELECT COALESCE(AVG(rate), 0)::float8 FROM rolled`,
		p.WorkspaceIDs,
	).Scan(&avgRate); err != nil {
		return out, fmt.Errorf("ack avg_rate: %w", err)
	}
	out.WorkspaceAvgRate = avgRate

	// top_pending_docs
	rows, err := r.db.Query(ctx,
		cte+`SELECT doc_id, title, pending, eligible FROM rolled
		     ORDER BY pending DESC, doc_id LIMIT 5`,
		p.WorkspaceIDs,
	)
	if err != nil { return out, fmt.Errorf("ack top_pending: %w", err) }
	for rows.Next() {
		var d TopPendingDoc
		if err := rows.Scan(&d.DocID, &d.Title, &d.Pending, &d.Eligible); err != nil { rows.Close(); return out, err }
		out.TopPendingDocs = append(out.TopPendingDocs, d)
	}
	rows.Close()

	// per_workspace (only when caller requested it)
	if p.IncludePerWorkspace {
		rows, err = r.db.Query(ctx,
			cte+`SELECT r.workspace_id, w.name, COUNT(*), COALESCE(AVG(r.rate), 0)::float8
			     FROM rolled r JOIN sp3_workspace w ON w.id = r.workspace_id
			     GROUP BY r.workspace_id, w.name
			     ORDER BY AVG(r.rate) ASC, w.name`,
			p.WorkspaceIDs,
		)
		if err != nil { return out, fmt.Errorf("ack per_workspace: %w", err) }
		for rows.Next() {
			var row WorkspaceAckRow
			if err := rows.Scan(&row.WorkspaceID, &row.Name, &row.DocCount, &row.Rate); err != nil { rows.Close(); return out, err }
			out.PerWorkspace = append(out.PerWorkspace, row)
		}
		rows.Close()
	}

	return out, nil
}
```

- [ ] **Step 2: Append test**

```go
func TestRepo_LoadAck(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedUserWs(t, pool)
	// 2 members: uid + another
	var u2 int64
	var pid2 int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u2') RETURNING id`).Scan(&pid2))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u2','x',false) RETURNING id`, pid2).Scan(&u2))
	_, err := pool.Exec(ctx,
		`INSERT INTO sp3_workspace_member (workspace_id, user_id) VALUES ($1, $2)`, wsID, u2)
	require.NoError(t, err)

	docID := insertDoc(t, pool, wsID, "A", "sop", "approved")
	var snapID int64
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO sp3_document_snapshot
			(document_id, taken_by, taken_at, kind, workflow_status, yjs_state, content_json)
		VALUES ($1,$2, now(), 'transition', 'approved', E'\\x00', '{}')
		RETURNING id
	`, docID, uid).Scan(&snapID))
	// Only uid acks (1/2 → 50% rate).
	_, err = pool.Exec(ctx,
		`INSERT INTO sp3_acknowledgement (user_id, snapshot_id) VALUES ($1,$2)`, uid, snapID)
	require.NoError(t, err)

	repo := analytics.NewRepository(pool)
	a, err := repo.LoadAck(ctx, analytics.QueryParams{
		WorkspaceIDs:        []int64{wsID},
		From:                time.Now().Add(-30 * 24 * time.Hour),
		To:                  time.Now(),
		IncludePerWorkspace: true,
	})
	require.NoError(t, err)
	require.InDelta(t, 0.5, a.WorkspaceAvgRate, 0.001)
	require.Len(t, a.TopPendingDocs, 1)
	require.Equal(t, 1, a.TopPendingDocs[0].Pending)
	require.Equal(t, 2, a.TopPendingDocs[0].Eligible)
	require.Len(t, a.PerWorkspace, 1)
	require.Equal(t, wsID, a.PerWorkspace[0].WorkspaceID)
	require.Equal(t, 1, a.PerWorkspace[0].DocCount)
}
```

- [ ] **Step 3: Run test**

```powershell
go test -tags=integration ./internal/modules/sp3/analytics -v -run TestRepo_LoadAck
```

Expected: PASS.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/sp3/analytics/repository.go internal/modules/sp3/analytics/repository_int_test.go
git commit -m "feat(sp3/analytics): LoadAck (avg rate + top pending + per workspace)"
```

---

## Task 4: Activity volume queries + test

**Files:**
- Modify: `internal/modules/sp3/analytics/repository.go` (append `LoadActivity`)
- Modify: `internal/modules/sp3/analytics/repository_int_test.go` (append test)

- [ ] **Step 1: Append LoadActivity**

```go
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

	// per_day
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

	// by_category — group by action prefix (everything before first ".")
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

	// top_contributors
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
```

- [ ] **Step 2: Append test**

```go
func TestRepo_LoadActivity(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedUserWs(t, pool)

	// Seed 3 audit rows: 2 doc.create, 1 comment.create
	for _, action := range []string{"doc.create", "doc.create", "comment.create"} {
		_, err := pool.Exec(ctx, `
			INSERT INTO sp3_audit_log (actor_user_id, actor_username, workspace_id, action, success)
			VALUES ($1, 'u', $2, $3, true)
		`, uid, wsID, action)
		require.NoError(t, err)
	}

	repo := analytics.NewRepository(pool)
	a, err := repo.LoadActivity(ctx, analytics.QueryParams{
		WorkspaceIDs: []int64{wsID},
		From:         time.Now().Add(-1 * time.Hour),
		To:           time.Now().Add(1 * time.Hour),
	})
	require.NoError(t, err)
	require.Equal(t, 2, a.ByCategory["doc"])
	require.Equal(t, 1, a.ByCategory["comment"])
	require.Len(t, a.PerDay, 1)
	require.Equal(t, 3, a.PerDay[0].Count)
	require.Len(t, a.TopContributors, 1)
	require.Equal(t, 3, a.TopContributors[0].Count)
}
```

- [ ] **Step 3: Run test**

```powershell
go test -tags=integration ./internal/modules/sp3/analytics -v -run TestRepo_LoadActivity
```

Expected: PASS.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/sp3/analytics/repository.go internal/modules/sp3/analytics/repository_int_test.go
git commit -m "feat(sp3/analytics): LoadActivity (per-day + by-category + top contributors)"
```

---

## Task 5: Service + permission gate + handler

**Files:**
- Create: `internal/modules/sp3/analytics/service.go`
- Create: `internal/modules/sp3/analytics/permission.go`
- Create: `internal/modules/sp3/analytics/handler.go`
- Create: `internal/modules/sp3/analytics/handler_test.go`

- [ ] **Step 1: Write permission.go**

```go
package analytics

import (
	"context"
	"errors"
)

var ErrForbidden = errors.New("analytics: forbidden")

// Authorizer is the cross-package role check. Implemented in module.go.
type Authorizer interface {
	HasAnyRole(ctx context.Context, workspaceID, userID int64, roles []string) (bool, error)
	AdminWorkspaces(ctx context.Context, userID int64) ([]int64, error)
}

// QueryRequest is the inbound filter from the handler.
type QueryRequest struct {
	CallerID    int64
	WorkspaceID *int64 // optional
}

// AuthorizedScope returns the set of workspace_ids to filter by + whether
// per-workspace breakdown should be populated.
type AuthorizedScope struct {
	WorkspaceIDs        []int64
	IncludePerWorkspace bool
}

// Authorize applies the 3-rule gate from the spec:
//   1. workspace_id set → caller must have drafter+ in workspace → narrow to [workspace_id]
//   2. no workspace_id, caller admin_sp3 somewhere → narrow to AdminWorkspaces(caller)
//   3. anything else → ErrForbidden
func Authorize(ctx context.Context, az Authorizer, req QueryRequest) (AuthorizedScope, error) {
	if req.WorkspaceID != nil {
		ok, err := az.HasAnyRole(ctx, *req.WorkspaceID, req.CallerID,
			[]string{"drafter", "reviewer", "approver", "admin_sp3"})
		if err != nil { return AuthorizedScope{}, err }
		if !ok { return AuthorizedScope{}, ErrForbidden }
		return AuthorizedScope{WorkspaceIDs: []int64{*req.WorkspaceID}}, nil
	}
	adminWs, err := az.AdminWorkspaces(ctx, req.CallerID)
	if err != nil { return AuthorizedScope{}, err }
	if len(adminWs) == 0 {
		return AuthorizedScope{}, ErrForbidden
	}
	return AuthorizedScope{WorkspaceIDs: adminWs, IncludePerWorkspace: true}, nil
}
```

- [ ] **Step 2: Write service.go**

```go
package analytics

import (
	"context"
	"time"
)

type Service struct {
	repo *Repository
	az   Authorizer
}

func NewService(repo *Repository, az Authorizer) *Service {
	return &Service{repo: repo, az: az}
}

// Summary orchestrates the 4 repository methods + applies default date range.
func (s *Service) Summary(ctx context.Context, callerID int64, workspaceID *int64, from, to *time.Time) (Summary, error) {
	scope, err := Authorize(ctx, s.az, QueryRequest{CallerID: callerID, WorkspaceID: workspaceID})
	if err != nil { return Summary{}, err }

	toT := time.Now()
	if to != nil { toT = *to }
	fromT := toT.Add(-30 * 24 * time.Hour)
	if from != nil { fromT = *from }

	params := QueryParams{
		WorkspaceIDs:        scope.WorkspaceIDs,
		From:                fromT,
		To:                  toT,
		IncludePerWorkspace: scope.IncludePerWorkspace,
	}

	counts, err := s.repo.LoadCounts(ctx, params)
	if err != nil { return Summary{}, err }
	workflow, err := s.repo.LoadWorkflow(ctx, params)
	if err != nil { return Summary{}, err }
	ack, err := s.repo.LoadAck(ctx, params)
	if err != nil { return Summary{}, err }
	activity, err := s.repo.LoadActivity(ctx, params)
	if err != nil { return Summary{}, err }

	return Summary{
		Scope:    Scope{WorkspaceID: workspaceID, From: fromT, To: toT},
		Counts:   counts,
		Workflow: workflow,
		Ack:      ack,
		Activity: activity,
	}, nil
}
```

- [ ] **Step 3: Write handler.go**

```go
package analytics

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Mount(r chi.Router) {
	r.Get("/analytics/summary", h.summary)
}

func parseInt64Q(q string) (*int64, error) {
	if q == "" { return nil, nil }
	n, err := strconv.ParseInt(q, 10, 64)
	if err != nil { return nil, err }
	return &n, nil
}

func parseTimeQ(q string) *time.Time {
	if q == "" { return nil }
	t, err := time.Parse(time.RFC3339, q)
	if err != nil { return nil }
	return &t
}

func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	q := r.URL.Query()
	wsID, err := parseInt64Q(q.Get("workspace_id"))
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid workspace_id")); return }
	from := parseTimeQ(q.Get("from"))
	to := parseTimeQ(q.Get("to"))

	summary, err := h.svc.Summary(r.Context(), uid, wsID, from, to)
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			apierror.Write(w, r, apierror.Forbidden("analytics not accessible"))
			return
		}
		apierror.Write(w, r, apierror.Internal(err))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(summary)
}
```

- [ ] **Step 4: Write handler_test.go (permission gate unit tests)**

```go
package analytics

import (
	"context"
	"errors"
	"testing"
)

type stubAz struct {
	roles   map[[2]int64][]string
	adminWs map[int64][]int64
}

func (s stubAz) HasAnyRole(ctx context.Context, ws, uid int64, roles []string) (bool, error) {
	user := s.roles[[2]int64{ws, uid}]
	for _, r := range roles {
		for _, ur := range user {
			if r == ur { return true, nil }
		}
	}
	return false, nil
}
func (s stubAz) AdminWorkspaces(ctx context.Context, uid int64) ([]int64, error) {
	return s.adminWs[uid], nil
}

func TestAuthorize_WsFilter_DrafterPasses(t *testing.T) {
	az := stubAz{roles: map[[2]int64][]string{{7, 100}: {"drafter"}}}
	wsID := int64(7)
	out, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100, WorkspaceID: &wsID})
	if err != nil { t.Fatalf("want pass, got %v", err) }
	if len(out.WorkspaceIDs) != 1 || out.WorkspaceIDs[0] != 7 {
		t.Fatalf("want [7], got %v", out.WorkspaceIDs)
	}
	if out.IncludePerWorkspace { t.Fatal("per-workspace should be false on workspace surface") }
}

func TestAuthorize_WsFilter_UserBiasaForbidden(t *testing.T) {
	az := stubAz{roles: map[[2]int64][]string{{7, 100}: {"user"}}}
	wsID := int64(7)
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100, WorkspaceID: &wsID})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("want ErrForbidden, got %v", err)
	}
}

func TestAuthorize_Global_AdminSp3_NarrowsToAdminWs(t *testing.T) {
	az := stubAz{adminWs: map[int64][]int64{100: {1, 2, 3}}}
	out, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100})
	if err != nil { t.Fatalf("want pass, got %v", err) }
	if len(out.WorkspaceIDs) != 3 { t.Fatalf("want 3 ws, got %v", out.WorkspaceIDs) }
	if !out.IncludePerWorkspace { t.Fatal("per-workspace should be true on global surface") }
}

func TestAuthorize_Global_NoRole_Forbidden(t *testing.T) {
	az := stubAz{}
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100})
	if !errors.Is(err, ErrForbidden) { t.Fatalf("want ErrForbidden, got %v", err) }
}
```

- [ ] **Step 5: Run tests**

```powershell
go test ./internal/modules/sp3/analytics -v
go vet ./...
```

Expected: 4 PASS, vet clean.

- [ ] **Step 6: Commit**

```powershell
git add internal/modules/sp3/analytics/service.go internal/modules/sp3/analytics/permission.go internal/modules/sp3/analytics/handler.go internal/modules/sp3/analytics/handler_test.go
git commit -m "feat(sp3/analytics): service + 3-rule permission gate + handler"
```

---

## Task 6: Module wiring + route mount

**Files:**
- Modify: `internal/modules/sp3/module.go`

- [ ] **Step 1: Add import**

In `internal/modules/sp3/module.go`, add to the sp3 imports group:

```go
"dms-2/internal/modules/sp3/analytics"
```

- [ ] **Step 2: Add authorizer adapter**

Add near the existing `auditAuthzAdapter`:

```go
// analyticsAuthzAdapter satisfies analytics.Authorizer using workspace.Service.
type analyticsAuthzAdapter struct{ ws *workspace.Service }

func (a analyticsAuthzAdapter) HasAnyRole(ctx context.Context, ws, uid int64, roles []string) (bool, error) {
	res, err := a.ws.ResolveUserRoles(ctx, ws, uid)
	if err != nil { return false, err }
	for _, want := range roles {
		for _, have := range res.Roles {
			if want == have { return true, nil }
		}
	}
	return false, nil
}

func (a analyticsAuthzAdapter) AdminWorkspaces(ctx context.Context, uid int64) ([]int64, error) {
	all, err := a.ws.ListForUser(ctx, uid)
	if err != nil { return nil, err }
	var out []int64
	for _, w := range all {
		res, err := a.ws.ResolveUserRoles(ctx, w.ID, uid)
		if err != nil { continue }
		for _, r := range res.Roles {
			if r == "admin_sp3" {
				out = append(out, w.ID)
				break
			}
		}
	}
	return out, nil
}
```

- [ ] **Step 3: Mount routes in MountRoutes**

Inside the existing `r.Group(func(r chi.Router) { r.Use(auth.RequireAuth); ... })` block, alongside other handlers (e.g., near where `auditHandler.Mount(r)` is):

```go
analyticsRepo := analytics.NewRepository(m.deps.DB)
analyticsSvc := analytics.NewService(analyticsRepo, analyticsAuthzAdapter{ws: m.wsSvc})
analyticsHandler := analytics.NewHandler(analyticsSvc)
analyticsHandler.Mount(r)
```

- [ ] **Step 4: Build + smoke**

```powershell
go build ./...
go vet ./...
```

Expected: clean.

Restart server briefly + probe route (expects 401 — proves registration):

```powershell
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
# Server already running? Otherwise start in another shell.
$resp = try { Invoke-WebRequest -Uri "http://localhost:8080/api/v1/sp3/analytics/summary" -UseBasicParsing -ErrorAction Stop } catch { $_.Exception.Response.StatusCode.Value__ }
$resp
```

Expect status code 401.

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/sp3/module.go
git commit -m "feat(sp3/analytics): wire repository + service + handler into module"
```

---

## Task 7: Frontend API client + types + query hook

**Files:**
- Create: `web/src/api/sp3-analytics.ts`
- Create: `web/src/modules/sp3/analytics/useAnalyticsQuery.ts`

- [ ] **Step 1: Write API client**

`web/src/api/sp3-analytics.ts`:

```typescript
import { ApiError, ApiErrorBody } from './types';

export interface AnalyticsScope {
  workspace_id?: number;
  from: string;
  to: string;
}

export interface Counts {
  total_active: number;
  by_type: Record<string, number>;
  by_status: Record<string, number>;
  ack_pending_total: number;
}

export interface DayCount { date: string; count: number }
export interface NamedCount { user_id: number; username: string; count: number }
export interface TopPendingDoc { doc_id: number; title: string; pending: number; eligible: number }
export interface WorkspaceAckRow { workspace_id: number; name: string; doc_count: number; rate: number }

export interface Workflow {
  avg_days_to_approval: number | null;
  approved_per_day: DayCount[];
  top_approvers: NamedCount[];
}

export interface Ack {
  workspace_avg_rate: number;
  top_pending_docs: TopPendingDoc[];
  per_workspace: WorkspaceAckRow[];
}

export interface Activity {
  per_day: DayCount[];
  by_category: Record<string, number>;
  top_contributors: NamedCount[];
}

export interface AnalyticsSummary {
  scope: AnalyticsScope;
  counts: Counts;
  workflow: Workflow;
  ack: Ack;
  activity: Activity;
}

export interface AnalyticsFilter {
  workspace_id?: number;
  from?: string;  // ISO8601
  to?: string;
}

function buildQuery(f: AnalyticsFilter): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) {
    if (v == null || v === '') continue;
    p.set(k, String(v));
  }
  return p.toString() ? '?' + p.toString() : '';
}

export async function getSummary(filter: AnalyticsFilter): Promise<AnalyticsSummary> {
  const res = await fetch('/api/v1/sp3/analytics/summary' + buildQuery(filter), {
    credentials: 'same-origin',
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error
      ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return json as AnalyticsSummary;
}
```

- [ ] **Step 2: Write useAnalyticsQuery hook**

`web/src/modules/sp3/analytics/useAnalyticsQuery.ts`:

```typescript
import { useQuery } from '@tanstack/react-query';
import { getSummary, type AnalyticsFilter, type AnalyticsSummary } from '@/api/sp3-analytics';

/**
 * TanStack Query wrapper for the analytics summary. Single fetch — no
 * pagination. Key derives from the full filter so date-range changes
 * trigger a refetch.
 */
export function useAnalyticsQuery(filter: AnalyticsFilter) {
  return useQuery<AnalyticsSummary>({
    queryKey: ['sp3-analytics-summary', filter],
    queryFn: () => getSummary(filter),
    // Keep dashboard fresh-ish but don't hammer — 60s is fine for an
    // operational view.
    staleTime: 60 * 1000,
  });
}
```

- [ ] **Step 3: Typecheck**

```powershell
cd web && npx tsc --noEmit -p .
```

- [ ] **Step 4: Commit**

```powershell
git add web/src/api/sp3-analytics.ts web/src/modules/sp3/analytics/useAnalyticsQuery.ts
git commit -m "feat(sp3/analytics): frontend API client + types + query hook"
```

---

## Task 8: Install recharts + shared chart/list components

**Files:**
- Modify: `web/package.json` (via `npm install`)
- Create: `web/src/modules/sp3/analytics/MetricCard.tsx`
- Create: `web/src/modules/sp3/analytics/BreakdownBar.tsx`
- Create: `web/src/modules/sp3/analytics/TrendLine.tsx`
- Create: `web/src/modules/sp3/analytics/TopList.tsx`
- Create: `web/src/modules/sp3/analytics/DateRangePicker.tsx`

- [ ] **Step 1: Install recharts**

```powershell
cd web
npm install recharts
```

Verify it landed in `package.json` under `dependencies`.

- [ ] **Step 2: MetricCard**

`web/src/modules/sp3/analytics/MetricCard.tsx`:

```tsx
import { Card } from '@/ui/card';

interface Props {
  label: string;
  value: number | string;
  sublabel?: string;
}

export function MetricCard({ label, value, sublabel }: Props) {
  return (
    <Card className="p-4">
      <div className="text-xs uppercase tracking-wide text-muted-foreground">{label}</div>
      <div className="text-3xl font-semibold tabular-nums mt-1">{value}</div>
      {sublabel && (
        <div className="text-xs text-muted-foreground mt-1">{sublabel}</div>
      )}
    </Card>
  );
}
```

- [ ] **Step 3: BreakdownBar**

`web/src/modules/sp3/analytics/BreakdownBar.tsx`:

```tsx
import { BarChart, Bar, XAxis, YAxis, Tooltip, ResponsiveContainer, Cell } from 'recharts';
import { Card } from '@/ui/card';

interface Props {
  title: string;
  /** Map of label → count. Renders sorted desc. */
  data: Record<string, number>;
  /** Optional preferred order of keys; missing keys fall back to count-desc. */
  order?: string[];
  height?: number;
}

const PALETTE = ['#6366f1', '#8b5cf6', '#ec4899', '#f59e0b', '#10b981', '#06b6d4', '#94a3b8'];

export function BreakdownBar({ title, data, order, height = 220 }: Props) {
  const entries = Object.entries(data ?? {});
  const sorted = order
    ? [...entries].sort(([a], [b]) => {
        const ai = order.indexOf(a); const bi = order.indexOf(b);
        if (ai === -1 && bi === -1) return 0;
        if (ai === -1) return 1;
        if (bi === -1) return -1;
        return ai - bi;
      })
    : entries.sort((a, b) => b[1] - a[1]);
  const chart = sorted.map(([name, value]) => ({ name, value }));

  return (
    <Card className="p-4">
      <div className="text-sm font-medium mb-2">{title}</div>
      {chart.length === 0 ? (
        <div className="text-sm text-muted-foreground py-8 text-center">Belum ada data</div>
      ) : (
        <ResponsiveContainer width="100%" height={height}>
          <BarChart data={chart} layout="vertical" margin={{ left: 30 }}>
            <XAxis type="number" hide />
            <YAxis type="category" dataKey="name" tick={{ fontSize: 12 }} width={100} />
            <Tooltip />
            <Bar dataKey="value">
              {chart.map((_, i) => (
                <Cell key={i} fill={PALETTE[i % PALETTE.length]} />
              ))}
            </Bar>
          </BarChart>
        </ResponsiveContainer>
      )}
    </Card>
  );
}
```

- [ ] **Step 4: TrendLine**

`web/src/modules/sp3/analytics/TrendLine.tsx`:

```tsx
import { LineChart, Line, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid } from 'recharts';
import { Card } from '@/ui/card';
import type { DayCount } from '@/api/sp3-analytics';

interface Props {
  title: string;
  data: DayCount[];
  /** Day window — used to pad missing days with zero so the chart is continuous. */
  from: string;
  to: string;
  height?: number;
}

/** Pad sparse `data` (only days with activity) to one entry per day in [from, to). */
function densify(data: DayCount[], from: string, to: string): DayCount[] {
  const byDate = new Map(data.map((d) => [d.date, d.count]));
  const result: DayCount[] = [];
  const start = new Date(from);
  const end = new Date(to);
  const cur = new Date(start.getFullYear(), start.getMonth(), start.getDate());
  while (cur < end) {
    const iso = `${cur.getFullYear()}-${String(cur.getMonth() + 1).padStart(2, '0')}-${String(cur.getDate()).padStart(2, '0')}`;
    result.push({ date: iso, count: byDate.get(iso) ?? 0 });
    cur.setDate(cur.getDate() + 1);
  }
  return result;
}

export function TrendLine({ title, data, from, to, height = 220 }: Props) {
  const series = densify(data, from, to);
  const hasAny = series.some((d) => d.count > 0);
  return (
    <Card className="p-4">
      <div className="text-sm font-medium mb-2">{title}</div>
      {!hasAny ? (
        <div className="text-sm text-muted-foreground py-8 text-center">Belum ada data</div>
      ) : (
        <ResponsiveContainer width="100%" height={height}>
          <LineChart data={series}>
            <CartesianGrid strokeDasharray="3 3" opacity={0.3} />
            <XAxis dataKey="date" tick={{ fontSize: 11 }} />
            <YAxis allowDecimals={false} tick={{ fontSize: 11 }} />
            <Tooltip />
            <Line type="monotone" dataKey="count" stroke="#6366f1" strokeWidth={2} dot={false} />
          </LineChart>
        </ResponsiveContainer>
      )}
    </Card>
  );
}
```

- [ ] **Step 5: TopList**

`web/src/modules/sp3/analytics/TopList.tsx`:

```tsx
import { Card } from '@/ui/card';

interface Row {
  key: string | number;
  label: string;
  count: number;
}

interface Props {
  title: string;
  rows: Row[];
  emptyMessage?: string;
}

export function TopList({ title, rows, emptyMessage = 'Belum ada data' }: Props) {
  return (
    <Card className="p-4">
      <div className="text-sm font-medium mb-2">{title}</div>
      {rows.length === 0 ? (
        <div className="text-sm text-muted-foreground py-6 text-center">{emptyMessage}</div>
      ) : (
        <table className="w-full text-sm">
          <tbody>
            {rows.map((r, i) => (
              <tr key={r.key} className="border-b last:border-0">
                <td className="py-1.5 w-6 text-muted-foreground">{i + 1}.</td>
                <td className="py-1.5 truncate">{r.label}</td>
                <td className="py-1.5 w-12 text-right tabular-nums font-medium">{r.count}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}
```

- [ ] **Step 6: DateRangePicker**

`web/src/modules/sp3/analytics/DateRangePicker.tsx`:

```tsx
import { Input } from '@/ui/input';
import { Button } from '@/ui/button';

interface Props {
  from: string;        // ISO8601
  to: string;
  onChange: (next: { from: string; to: string }) => void;
}

function isoDay(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function preset(days: number): { from: string; to: string } {
  const now = new Date();
  const from = new Date(now);
  from.setDate(now.getDate() - days);
  return {
    from: `${isoDay(from)}T00:00:00Z`,
    to:   `${isoDay(now)}T23:59:59Z`,
  };
}

export function DateRangePicker({ from, to, onChange }: Props) {
  return (
    <div className="flex flex-wrap items-end gap-3">
      <div className="space-y-1">
        <label className="text-xs text-muted-foreground">Dari</label>
        <Input
          type="date"
          value={from.slice(0, 10)}
          onChange={(e) => onChange({ from: `${e.target.value}T00:00:00Z`, to })}
        />
      </div>
      <div className="space-y-1">
        <label className="text-xs text-muted-foreground">Sampai</label>
        <Input
          type="date"
          value={to.slice(0, 10)}
          onChange={(e) => onChange({ from, to: `${e.target.value}T23:59:59Z` })}
        />
      </div>
      <div className="flex gap-1">
        <Button variant="outline" size="sm" onClick={() => onChange(preset(7))}>7d</Button>
        <Button variant="outline" size="sm" onClick={() => onChange(preset(30))}>30d</Button>
        <Button variant="outline" size="sm" onClick={() => onChange(preset(90))}>90d</Button>
      </div>
    </div>
  );
}
```

- [ ] **Step 7: Typecheck**

```powershell
cd web && npx tsc --noEmit -p .
```

- [ ] **Step 8: Commit**

```powershell
git add web/package.json web/package-lock.json web/src/modules/sp3/analytics/MetricCard.tsx web/src/modules/sp3/analytics/BreakdownBar.tsx web/src/modules/sp3/analytics/TrendLine.tsx web/src/modules/sp3/analytics/TopList.tsx web/src/modules/sp3/analytics/DateRangePicker.tsx
git commit -m "feat(sp3/analytics): install recharts + shared chart/list components"
```

---

## Task 9: AnalyticsDashboard + Per-workspace + Global pages + routes

**Files:**
- Create: `web/src/modules/sp3/analytics/AnalyticsDashboard.tsx`
- Create: `web/src/modules/sp3/analytics/WorkspaceAcksTable.tsx`
- Create: `web/src/modules/sp3/analytics/WorkspaceAnalyticsPage.tsx`
- Create: `web/src/modules/sp3/analytics/GlobalAnalyticsPage.tsx`
- Modify: `web/src/modules/sp3/index.tsx`

- [ ] **Step 1: WorkspaceAcksTable (used by global page)**

`web/src/modules/sp3/analytics/WorkspaceAcksTable.tsx`:

```tsx
import { Card } from '@/ui/card';
import type { WorkspaceAckRow } from '@/api/sp3-analytics';

interface Props { rows: WorkspaceAckRow[] }

export function WorkspaceAcksTable({ rows }: Props) {
  return (
    <Card className="p-4">
      <div className="text-sm font-medium mb-2">Ack rate per workspace</div>
      {rows.length === 0 ? (
        <div className="text-sm text-muted-foreground py-6 text-center">Belum ada workspace</div>
      ) : (
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b text-left">
              <th className="py-2 font-medium">Workspace</th>
              <th className="py-2 font-medium text-right">Dokumen</th>
              <th className="py-2 font-medium text-right">Rate</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr key={r.workspace_id} className="border-b last:border-0">
                <td className="py-2 truncate">{r.name}</td>
                <td className="py-2 text-right tabular-nums">{r.doc_count}</td>
                <td className="py-2 text-right tabular-nums">{(r.rate * 100).toFixed(0)}%</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}
```

- [ ] **Step 2: AnalyticsDashboard composite**

`web/src/modules/sp3/analytics/AnalyticsDashboard.tsx`:

```tsx
import { useState } from 'react';
import { Skeleton } from '@/ui/skeleton';
import { useAnalyticsQuery } from './useAnalyticsQuery';
import type { AnalyticsFilter } from '@/api/sp3-analytics';
import { DateRangePicker } from './DateRangePicker';
import { MetricCard } from './MetricCard';
import { BreakdownBar } from './BreakdownBar';
import { TrendLine } from './TrendLine';
import { TopList } from './TopList';
import { WorkspaceAcksTable } from './WorkspaceAcksTable';

interface Props {
  /** Locks workspace_id filter to a single workspace (per-workspace surface). */
  workspaceId?: number;
}

const TYPE_ORDER = ['kebijakan', 'sop', 'juknis'];
const STATUS_ORDER = ['draft', 'in_review', 'pending_approval', 'approved', 'archived'];
const CATEGORY_ORDER = ['doc', 'workflow', 'comment', 'ack', 'template', 'workspace'];

function defaultRange(): { from: string; to: string } {
  const now = new Date();
  const from = new Date(now);
  from.setDate(now.getDate() - 30);
  const iso = (d: Date) =>
    `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  return { from: `${iso(from)}T00:00:00Z`, to: `${iso(now)}T23:59:59Z` };
}

export function AnalyticsDashboard({ workspaceId }: Props) {
  const [range, setRange] = useState(defaultRange);
  const filter: AnalyticsFilter = {
    workspace_id: workspaceId,
    from: range.from,
    to: range.to,
  };
  const q = useAnalyticsQuery(filter);

  if (q.isLoading) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-10 w-1/2" />
        <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
          {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-24" />)}
        </div>
        <Skeleton className="h-56" />
      </div>
    );
  }

  if (q.isError || !q.data) {
    return (
      <div className="rounded-md border bg-destructive/5 border-destructive p-4 text-sm text-destructive">
        Gagal memuat analytics. Pastikan Anda punya akses (drafter+ untuk workspace, atau admin_sp3 untuk global).
      </div>
    );
  }

  const { counts, workflow, ack, activity } = q.data;
  const isGlobal = workspaceId == null;

  return (
    <div className="space-y-6">
      <DateRangePicker from={range.from} to={range.to} onChange={setRange} />

      {/* Count cards */}
      <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
        <MetricCard label="Total Aktif" value={counts.total_active} />
        <MetricCard label="Approved" value={counts.by_status['approved'] ?? 0} />
        <MetricCard
          label="Avg Ack Rate"
          value={`${(ack.workspace_avg_rate * 100).toFixed(0)}%`}
        />
        <MetricCard label="Ack Pending" value={counts.ack_pending_total} />
      </div>

      {/* Trends */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        <TrendLine
          title="Approved per hari"
          data={workflow.approved_per_day}
          from={range.from}
          to={range.to}
        />
        <TrendLine
          title="Aktivitas per hari"
          data={activity.per_day}
          from={range.from}
          to={range.to}
        />
      </div>

      {/* Breakdowns */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
        <BreakdownBar title="Per Tipe" data={counts.by_type} order={TYPE_ORDER} />
        <BreakdownBar title="Per Status" data={counts.by_status} order={STATUS_ORDER} />
        <BreakdownBar title="Aktivitas per Kategori" data={activity.by_category} order={CATEGORY_ORDER} />
      </div>

      {/* Top lists */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
        <TopList
          title="Top Approver"
          rows={workflow.top_approvers.map((x) => ({ key: x.user_id, label: x.username, count: x.count }))}
        />
        <TopList
          title="Top Kontributor"
          rows={activity.top_contributors.map((x) => ({ key: x.user_id, label: x.username, count: x.count }))}
        />
        <TopList
          title="Top Pending Ack"
          rows={ack.top_pending_docs.map((d) => ({
            key: d.doc_id,
            label: `${d.title} (${d.eligible} eligible)`,
            count: d.pending,
          }))}
        />
      </div>

      {/* Per-workspace table (global only) */}
      {isGlobal && (
        <WorkspaceAcksTable rows={ack.per_workspace} />
      )}

      {workflow.avg_days_to_approval != null && (
        <div className="text-sm text-muted-foreground text-center">
          Rata-rata waktu approval: <strong>{workflow.avg_days_to_approval.toFixed(1)}</strong> hari
        </div>
      )}
    </div>
  );
}
```

- [ ] **Step 3: Per-workspace page**

`web/src/modules/sp3/analytics/WorkspaceAnalyticsPage.tsx`:

```tsx
import { useParams, Link } from 'react-router-dom';
import { ChevronLeft } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { AnalyticsDashboard } from './AnalyticsDashboard';

export function WorkspaceAnalyticsPage() {
  const { id } = useParams<{ id: string }>();
  const workspaceId = Number(id);

  return (
    <PageContainer>
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b mb-4">
        <Link
          to={`/sp3/workspaces/${workspaceId}`}
          className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground"
        >
          <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
        </Link>
      </header>
      <h1 className="text-2xl font-semibold mb-4">Analytics Workspace</h1>
      <AnalyticsDashboard workspaceId={workspaceId} />
    </PageContainer>
  );
}
```

- [ ] **Step 4: Global page**

`web/src/modules/sp3/analytics/GlobalAnalyticsPage.tsx`:

```tsx
import { Link } from 'react-router-dom';
import { ChevronLeft } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { AnalyticsDashboard } from './AnalyticsDashboard';

export function GlobalAnalyticsPage() {
  return (
    <PageContainer>
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b mb-4">
        <Link to="/sp3" className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
          <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
        </Link>
      </header>
      <h1 className="text-2xl font-semibold mb-4">Analytics Global</h1>
      <AnalyticsDashboard />
    </PageContainer>
  );
}
```

- [ ] **Step 5: Add routes in `web/src/modules/sp3/index.tsx`**

Add imports:
```tsx
import { WorkspaceAnalyticsPage } from './analytics/WorkspaceAnalyticsPage';
import { GlobalAnalyticsPage } from './analytics/GlobalAnalyticsPage';
```

Add routes (place near other top-level `/sp3` routes, e.g., near `audit` and `me/audit`):

```tsx
<Route path="analytics" element={<GlobalAnalyticsPage />} />
<Route path="workspaces/:id/analytics" element={<WorkspaceAnalyticsPage />} />
```

- [ ] **Step 6: Typecheck**

```powershell
cd web && npx tsc --noEmit -p .
```

- [ ] **Step 7: Commit**

```powershell
git add web/src/modules/sp3/analytics/AnalyticsDashboard.tsx web/src/modules/sp3/analytics/WorkspaceAcksTable.tsx web/src/modules/sp3/analytics/WorkspaceAnalyticsPage.tsx web/src/modules/sp3/analytics/GlobalAnalyticsPage.tsx web/src/modules/sp3/index.tsx
git commit -m "feat(sp3/analytics): dashboard composite + workspace + global pages + routes"
```

---

## Task 10: Sidebar entries + README

**Files:**
- Modify: `web/src/app/shell/Sp3Sidebar.tsx`
- Modify: `README.md`

- [ ] **Step 1: Add lucide icon import**

In `web/src/app/shell/Sp3Sidebar.tsx`, append `BarChart3` to the existing `lucide-react` import.

- [ ] **Step 2: Add "Analytics" item to workspace dropdown**

In the workspace dropdown menu (inside `WorkspaceRow`), add the Analytics item between the existing "Audit" item and the `DropdownMenuSeparator`:

```tsx
<DropdownMenuItem onClick={() => nav(`/sp3/workspaces/${ws.id}/analytics`)}>
  <BarChart3 className="w-4 h-4 mr-2" /> Analytics
</DropdownMenuItem>
```

- [ ] **Step 3: Add "Analytics Global" link near bottom of sidebar**

Find the existing "Audit Global" block:

```tsx
<div className="px-4 mt-2">
  <Button asChild variant="ghost" size="sm" className="w-full justify-start">
    <Link to="/sp3/audit">
      <ScrollText className="w-4 h-4 mr-2" /> Audit Global
    </Link>
  </Button>
</div>
```

Add ABOVE it (so Analytics appears first):

```tsx
<div className="px-4 mt-2">
  <Button asChild variant="ghost" size="sm" className="w-full justify-start">
    <Link to="/sp3/analytics">
      <BarChart3 className="w-4 h-4 mr-2" /> Analytics Global
    </Link>
  </Button>
</div>
```

- [ ] **Step 4: README section**

Insert after the "Audit log (F14)" section in `README.md`:

```markdown
## Analytics dashboard (F16)

Dashboard ringkas dari data yang sudah ada — tidak ada instrumentasi baru, hanya agregasi SQL atas `sp3_document`, `sp3_document_snapshot`, `sp3_acknowledgement`, dan `sp3_audit_log`.

REST: `GET /api/v1/sp3/analytics/summary?workspace_id=&from=&to=`. Default time window: trailing 30 hari. Permission gated:

| Filter | Allowed if |
|---|---|
| `workspace_id` set | caller has drafter/reviewer/approver/admin_sp3 in workspace |
| No workspace_id (global) | caller is admin_sp3 in at least one workspace (auto-narrows to admin workspaces) |

2 UI surface:
- **Per-workspace**: sidebar workspace menu → "Analytics" → `/sp3/workspaces/:id/analytics`
- **Global admin**: sidebar bawah "Analytics Global" → `/sp3/analytics`

Metric yang ditampilkan: count by type/status, ack pending total, avg waktu draft → approved, approved per day, top approver, top kontributor, top pending ack, breakdown aktivitas per kategori, dan (global only) ack rate per workspace. Charts via recharts.
```

- [ ] **Step 5: Typecheck + commit**

```powershell
cd web && npx tsc --noEmit -p .
```

```powershell
git add web/src/app/shell/Sp3Sidebar.tsx README.md
git commit -m "feat(sp3/analytics): sidebar entries + README"
```

---

## Spec coverage check

| Spec requirement | Task |
|---|---|
| Model structs (Summary, Counts, Workflow, Ack, Activity) | T1 |
| LoadCounts (total_active, by_type, by_status, ack_pending_total) | T1 |
| LoadWorkflow (avg_days_to_approval, approved_per_day, top_approvers) | T2 |
| LoadAck (workspace_avg_rate, top_pending_docs, per_workspace) | T3 |
| LoadActivity (per_day, by_category, top_contributors) | T4 |
| Service + 3-rule permission gate | T5 |
| GET /analytics/summary handler | T5 |
| Module wiring + adapter | T6 |
| Frontend types + getSummary + useAnalyticsQuery | T7 |
| recharts dep + MetricCard/BreakdownBar/TrendLine/TopList/DateRangePicker | T8 |
| AnalyticsDashboard composite + Per-workspace page + Global page + routes + WorkspaceAcksTable | T9 |
| Sidebar entries (workspace dropdown + global link) + README | T10 |

All spec sections accounted for. Plan ready for execution.
