# SP3 F16 — Analytics dashboard

**Date:** 2026-05-26
**Status:** Approved (brainstorm), pending implementation plan
**Branch:** `SP3-analytics`
**Module:** SP3

## Goal

Surface operational insights from existing SP3 data (documents, snapshots, acks, audit log) through a dashboard with count tiles, time-series charts, breakdowns, and top-N lists. Two surfaces: per-workspace (drafter+ access) and global (admin_sp3 narrowed to caller's admin workspaces).

## Non-goals

- New tables, materialized views, or pre-aggregation jobs — all metrics computed on-demand via SQL aggregation.
- View / read tracking — F16 uses "top-pending acks" and "top-acked docs" as engagement proxies, not raw read counts.
- Export to CSV / Excel — pure web view. Add later if requested.
- Period-over-period delta on count tiles (e.g. "+12% vs last 30d") — Phase 2; current tiles are point-in-time only.
- Cross-tenant or cross-deployment rollups — irrelevant in DMS-2's single-tenant model.
- Per-user dashboards or saved filter presets — not in scope.

## Surfaces

| Route | Audience | Default scope |
|---|---|---|
| `/sp3/workspaces/:id/analytics` | drafter / reviewer / approver / admin_sp3 in that workspace | the workspace |
| `/sp3/analytics` | admin_sp3 in at least one workspace | all caller's admin workspaces |

Server-side handler enforces; UI hides entries the caller can't use (mirrors F14 sidebar pattern).

## Metric catalog

All time-windowed metrics respect the `from` / `to` query params. Counts are point-in-time and ignore the date range.

### A. Counts (point-in-time)

- `total_active` — `COUNT(*) FROM sp3_document WHERE status != 'archived'`, scoped by `workspace_id` (or `IN (admin_ws_ids)` for global).
- `by_type` — `{ "kebijakan": N, "sop": N, "juknis": N }` from a `GROUP BY type`.
- `by_status` — `{ "draft": N, "in_review": N, "pending_approval": N, "approved": N, "archived": N }` from a `GROUP BY status`.
- `ack_pending_total` — sum across all currently-approved documents of `(eligible_member_count − ack_count_on_latest_approved_snapshot)`. "Eligible member" follows the F13 rule: any workspace member, excluding the approving user of that snapshot.

### B. Workflow throughput (date-windowed)

- `avg_days_to_approval` — for documents whose first `transition→approved` snapshot falls in the window: average `(approved_at − created_at)` in days. NULL when no qualifying documents in window.
- `approved_per_day` — array of `{ "date": "YYYY-MM-DD", "count": N }` from `GROUP BY date_trunc('day', taken_at) WHERE kind='transition' AND workflow_status='approved'` in window.
- `top_approvers` (limit 5) — `{ user_id, username, count }` ranked by number of `transition→approved` snapshots in window. JOIN `core_user` for username. Username denormalized into response (no FK chase from frontend).

### C. Ack rate (date-windowed for "in window" qualifier, else current state)

- `workspace_avg_rate` — average of `ack_count / eligible_count` across approved docs whose latest approved snapshot is in scope. Returns 0 when no approved docs.
- `top_pending_docs` (limit 5) — `{ doc_id, title, pending, eligible }`, approved docs sorted by `pending` desc. Useful "who needs nagging" list.
- `per_workspace` (global only) — `{ workspace_id, name, doc_count, rate }` for the caller's admin workspaces, sorted by rate asc (low-engagement first).

### D. Activity volume (date-windowed)

- `per_day` — `{ "date": "YYYY-MM-DD", "count": N }` from `sp3_audit_log` grouped by day in window.
- `by_category` — `{ "doc": N, "workflow": N, "comment": N, "ack": N, "template": N, "workspace": N }` from a `GROUP BY split_part(action, '.', 1)`.
- `top_contributors` (limit 5) — `{ user_id, username, count }` of distinct actors ranked by audit row count in window.

## Response shape

Single endpoint returns the full payload in one round-trip. The dashboard fetches once and composes locally.

```
GET /api/v1/sp3/analytics/summary
  ?workspace_id=BIGINT       (optional)
  ?from=ISO8601              (optional; default = now() − 30d)
  ?to=ISO8601                (optional; default = now())
```

```json
{
  "scope": { "workspace_id": 1, "from": "...", "to": "..." },
  "counts": {
    "total_active": 142,
    "by_type":   { "sop": 80, "kebijakan": 30, "juknis": 32 },
    "by_status": { "draft": 20, "in_review": 12, "pending_approval": 8, "approved": 90, "archived": 12 },
    "ack_pending_total": 215
  },
  "workflow": {
    "avg_days_to_approval": 5.2,
    "approved_per_day": [{ "date": "2026-05-01", "count": 3 }],
    "top_approvers":    [{ "user_id": 42, "username": "andi", "count": 12 }]
  },
  "ack": {
    "workspace_avg_rate": 0.74,
    "top_pending_docs":   [{ "doc_id": 17, "title": "SOP X", "pending": 8, "eligible": 12 }],
    "per_workspace":      [{ "workspace_id": 1, "name": "Ops", "doc_count": 5, "rate": 0.75 }]
  },
  "activity": {
    "per_day":          [{ "date": "2026-05-01", "count": 50 }],
    "by_category":      { "doc": 200, "workflow": 50, "comment": 300, "ack": 80, "template": 10, "workspace": 5 },
    "top_contributors": [{ "user_id": 42, "username": "andi", "count": 230 }]
  }
}
```

`ack.per_workspace` is empty `[]` on the per-workspace surface; populated only when the caller is in global mode.

## Backend architecture

### Package layout

```
internal/modules/sp3/analytics/
  model.go        -- Summary, Counts, Workflow, Ack, Activity structs + filter params
  repository.go   -- 4 query method groups; each returns its typed sub-struct
  service.go      -- Summary(ctx, params) — wires queries + applies date defaults
  permission.go   -- Authorizer interface + Authorize (same 5-rule shape as F14)
  handler.go      -- GET /summary, parses query params, calls Authorize → Summary
```

Repository methods:
- `LoadCounts(ctx, workspaceIDs []int64) (Counts, error)`
- `LoadWorkflow(ctx, workspaceIDs []int64, from, to time.Time) (Workflow, error)`
- `LoadAck(ctx, workspaceIDs []int64, from, to time.Time, includePerWorkspace bool) (Ack, error)`
- `LoadActivity(ctx, workspaceIDs []int64, from, to time.Time) (Activity, error)`

Service orchestrates these into a single `Summary` struct. No transaction — read-only.

### Permission (mirror F14 Authorizer)

```go
type Authorizer interface {
    IsWorkspaceMember(ctx, ws, uid) (bool, error)
    HasAnyRole(ctx, ws, uid, roles) (bool, error)
    AdminWorkspaces(ctx, uid) ([]int64, error)
}

// 3-rule gate (analytics has no document_id / actor_user_id filters):
// 1. workspace_id set → caller must have drafter+ in workspace → narrow to [workspace_id]
// 2. no workspace_id, caller admin_sp3 somewhere → narrow to AdminWorkspaces(caller)
// 3. anything else → ErrForbidden
```

### Defaults

- `from` not provided → `time.Now().Add(-30 * 24 * time.Hour)`
- `to` not provided → `time.Now()`
- Window inclusive at `from`, exclusive at `to` — matches F14 audit handler convention.

## Frontend

### Routes

- `web/src/modules/sp3/analytics/WorkspaceAnalyticsPage.tsx` → `/sp3/workspaces/:id/analytics`
- `web/src/modules/sp3/analytics/GlobalAnalyticsPage.tsx` → `/sp3/analytics`

Both render a shared `<AnalyticsDashboard>` with default scope passed in.

### Sidebar entries

- Workspace dropdown menu (`Sp3Sidebar.tsx` → `WorkspaceRow`): add "Analytics" item between "Audit" and the destructive separator. Icon: `BarChart3` (lucide).
- Sidebar bottom: add "Analytics Global" ghost button above "Audit Global". Icon: `BarChart3`.

### Component decomposition

```
web/src/modules/sp3/analytics/
  AnalyticsDashboard.tsx    -- composite that fetches once + renders sections
  DateRangePicker.tsx       -- 2 date inputs + 3 preset buttons (7d/30d/90d)
  MetricCard.tsx            -- big number + label + optional sub-label
  BreakdownBar.tsx          -- horizontal bar chart wrapper (recharts)
  TrendLine.tsx             -- line chart wrapper (recharts)
  TopList.tsx               -- ranked rows (rank | name | count)
  WorkspaceAcksTable.tsx    -- per-workspace ack rate table (global only)
```

### API client

`web/src/api/sp3-analytics.ts` — single `getSummary(filter)` call. Filter shape mirrors backend params. Returns `AnalyticsSummary` type.

`useAnalyticsQuery(filter)` — TanStack Query wrapper, key includes filter object. No infinite — single fetch.

### Charts

Add `recharts` (~80KB gzip) via `npm install recharts`. Use `<ResponsiveContainer>` for sizing. Colors from Tailwind tokens: `var(--primary)`, `var(--muted-foreground)`, etc.

### Loading / empty / error

- Loading: skeleton placeholders per section.
- Empty (aggregate = 0 / array empty): inline "Belum ada data" message in that section.
- Error: top-level error banner above the dashboard ("Gagal memuat analytics" + retry button).

## Testing strategy

- **Integration tests per repo method group** — seed fixtures (docs, snapshots, acks, audit rows) and assert aggregates. One test file per method group OR one consolidated file with multiple `Test*` functions.
- **Permission unit tests** — same shape as F14 audit (stubbed `Authorizer`).
- **Frontend smoke (manual)** — load dashboard, verify charts render and date range filter narrows results. No E2E spec in this plan.
- **No frontend unit tests** — recharts wrapping is glue code; assertions live at the integration boundary.

## Risks & open questions

- **Per-day aggregates with sparse data:** if a day has zero entries, the SQL aggregate returns no row for that day. Frontend must pad missing days with `count: 0` to keep the line chart continuous. Helper in `useAnalyticsQuery` or in the chart wrapper.
- **`avg_days_to_approval` window semantics:** counted when the **first** transition to approved falls in window, even if doc was created before window. Documented in the field doc comment.
- **Eligible member count is workspace-wide:** large workspaces with many `user` role members will appear to have low ack rate when only operational roles need to ack. Out of scope to refine — current F13 rule applies.
- **Top-list usernames are denormalized at query time:** if a user is later renamed, the username in older audit rows / snapshot transitions reflects current name (via JOIN). Acceptable for an operational dashboard.
- **Activity `by_category` uses action prefix:** if new audit actions get added later (e.g. `mention.*`), they fall outside the labeled buckets. Add a backend test that catches new prefixes; UI groups unknown prefixes under "Lainnya".

## Migration touchpoints

1. No new migration — purely read queries.
2. New package `internal/modules/sp3/analytics/` (4 files).
3. `internal/modules/sp3/module.go` — instantiate `analyticsRepo` + `analyticsHandler` and mount routes under the existing auth group. New `analyticsAuthzAdapter` similar to `auditAuthzAdapter`.
4. `web/package.json` — add `recharts` dependency.
5. Frontend: new `web/src/api/sp3-analytics.ts`, `web/src/modules/sp3/analytics/` directory (7 components), 2 new routes in `web/src/modules/sp3/index.tsx`, sidebar+UserMenu entries in `Sp3Sidebar.tsx`.
6. README: new "Analytics dashboard (F16)" section.
