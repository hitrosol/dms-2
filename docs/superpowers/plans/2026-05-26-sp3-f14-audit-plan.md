# SP3 F14 Audit Log — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Instrument every meaningful SP3 user action into a dedicated `sp3_audit_log` table and expose four UI surfaces (per-document timeline, per-workspace audit, global admin audit, user-profile activity).

**Architecture:** New `internal/modules/sp3/audit/` package owns the table, service, and HTTP handler. Domain packages depend on a narrow `AuditLogger` interface (defined locally to avoid import cycles); concrete `audit.Service` is wired via `module.go`. Logging is **sync best-effort** — failures log via `slog.Error` and do not propagate. Single REST endpoint `GET /api/v1/sp3/audit` with tiered permission gate based on filter shape.

**Tech Stack:** Go (pgx, chi), Postgres (BIGSERIAL+JSONB+INET), React+TypeScript+Vite+TanStack Query, TipTap (no impact — audit is a side channel).

**Spec:** [`docs/superpowers/specs/2026-05-26-sp3-f14-audit-design.md`](../specs/2026-05-26-sp3-f14-audit-design.md)

---

## Task 1: Migration 0014 — `sp3_audit_log` table

**Files:**
- Create: `internal/modules/sp3/migrations/0014_audit_log.up.sql`
- Create: `internal/modules/sp3/migrations/0014_audit_log.down.sql`

- [ ] **Step 1: Write up migration**

`internal/modules/sp3/migrations/0014_audit_log.up.sql`:

```sql
BEGIN;

CREATE TABLE sp3_audit_log (
  id              BIGSERIAL PRIMARY KEY,
  occurred_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  actor_user_id   BIGINT NULL REFERENCES core_user(id) ON DELETE SET NULL,
  actor_username  TEXT NULL,
  workspace_id    BIGINT NULL REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  document_id     BIGINT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  action          TEXT NOT NULL,
  target_kind     TEXT NULL,
  target_id       BIGINT NULL,
  metadata        JSONB NULL,
  ip_address      INET NULL,
  user_agent      TEXT NULL,
  success         BOOLEAN NOT NULL DEFAULT true,
  error_message   TEXT NULL
);

CREATE INDEX idx_sp3_audit_ws_time    ON sp3_audit_log (workspace_id, occurred_at DESC);
CREATE INDEX idx_sp3_audit_doc_time   ON sp3_audit_log (document_id, occurred_at DESC);
CREATE INDEX idx_sp3_audit_actor_time ON sp3_audit_log (actor_user_id, occurred_at DESC);
CREATE INDEX idx_sp3_audit_time       ON sp3_audit_log (occurred_at DESC);

COMMIT;
```

- [ ] **Step 2: Write down migration**

`internal/modules/sp3/migrations/0014_audit_log.down.sql`:

```sql
BEGIN;
DROP TABLE IF EXISTS sp3_audit_log;
COMMIT;
```

- [ ] **Step 3: Apply migration + verify schema**

Run:
```powershell
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
go run ./cmd/migrate up
docker exec dms-2-postgres-1 psql -U dms -d dms -c "\d sp3_audit_log"
```

Expected: table exists with all 14 columns + 4 indexes.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/migrations/0014_audit_log.up.sql internal/modules/sp3/migrations/0014_audit_log.down.sql
git commit -m "feat(sp3/audit): migration 0014 — sp3_audit_log table"
```

---

## Task 2: Model + Repository + integration test

**Files:**
- Create: `internal/modules/sp3/audit/model.go`
- Create: `internal/modules/sp3/audit/repository.go`
- Create: `internal/modules/sp3/audit/repository_int_test.go`

- [ ] **Step 1: Write model**

`internal/modules/sp3/audit/model.go`:

```go
// Package audit implements the SP3 audit log (F14). Captures every user
// action across the SP3 module — document CRUD, workflow transitions,
// workspace + membership + role changes, comments, acks, templates.
//
// Logging is sync best-effort: failures log via slog.Error and never
// propagate to the action caller. Action commits are not gated on audit
// success.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"time"
)

var (
	ErrNotFound  = errors.New("audit: not found")
	ErrForbidden = errors.New("audit: forbidden")
)

// Entry is the in-process action descriptor. Service.Log() augments it with
// actor, IP, UA from context before insert.
type Entry struct {
	WorkspaceID  *int64
	DocumentID   *int64
	Action       string
	TargetKind   string
	TargetID     *int64
	Metadata     map[string]any
	Success      bool
	ErrorMessage string
}

// Row is the persisted form returned by Repository.List for the handler.
type Row struct {
	ID            int64           `json:"id"`
	OccurredAt    time.Time       `json:"occurred_at"`
	ActorUserID   *int64          `json:"-"`
	ActorUsername *string         `json:"-"`
	WorkspaceID   *int64          `json:"workspace_id,omitempty"`
	DocumentID    *int64          `json:"document_id,omitempty"`
	Action        string          `json:"action"`
	TargetKind    *string         `json:"target_kind,omitempty"`
	TargetID      *int64          `json:"target_id,omitempty"`
	Metadata      json.RawMessage `json:"metadata,omitempty"`
	IPAddress     *net.IP         `json:"-"`
	UserAgent     *string         `json:"-"`
	Success       bool            `json:"success"`
	ErrorMessage  *string         `json:"error_message,omitempty"`
}

// ListParams is the filter / pagination contract for Repository.List.
type ListParams struct {
	WorkspaceID  *int64
	WorkspaceIDs []int64 // for global queries scoped to caller's admin_sp3 workspaces
	DocumentID   *int64
	ActorUserID  *int64
	ActionPrefix string // matches action like "doc.%" if non-empty, exact otherwise via Action
	Action       string
	From         *time.Time
	To           *time.Time
	Cursor       int64 // last id from prior page; 0 = first page
	Limit        int
}

// Logger is the narrow interface domain packages depend on. The concrete
// audit.Service satisfies it. Domain packages declare their own copy of
// this interface to avoid import cycles.
type Logger interface {
	Log(ctx context.Context, entry Entry)
}
```

- [ ] **Step 2: Write repository**

`internal/modules/sp3/audit/repository.go`:

```go
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// Insert writes a single audit row. Errors return; caller decides whether
// to swallow (audit.Service does).
func (r *Repository) Insert(ctx context.Context, e Entry, actorUserID *int64, actorUsername *string, ip *net.IP, ua *string) error {
	var meta []byte
	if e.Metadata != nil {
		b, err := json.Marshal(e.Metadata)
		if err != nil {
			return fmt.Errorf("audit marshal metadata: %w", err)
		}
		meta = b
	}
	var ipStr any
	if ip != nil {
		ipStr = ip.String()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO sp3_audit_log
			(actor_user_id, actor_username, workspace_id, document_id, action,
			 target_kind, target_id, metadata, ip_address, user_agent, success, error_message)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
	`, actorUserID, actorUsername, e.WorkspaceID, e.DocumentID, e.Action,
		nullIfEmpty(e.TargetKind), e.TargetID, meta, ipStr, ua, e.Success, nullIfEmpty(e.ErrorMessage))
	if err != nil {
		return fmt.Errorf("audit insert: %w", err)
	}
	return nil
}

// List returns rows matching params, ordered by id DESC, with cursor pagination.
func (r *Repository) List(ctx context.Context, p ListParams) ([]Row, error) {
	limit := p.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	var conds []string
	var args []any
	add := func(cond string, val any) {
		args = append(args, val)
		conds = append(conds, fmt.Sprintf(cond, len(args)))
	}
	if p.WorkspaceID != nil {
		add("workspace_id = $%d", *p.WorkspaceID)
	}
	if len(p.WorkspaceIDs) > 0 {
		add("workspace_id = ANY($%d)", p.WorkspaceIDs)
	}
	if p.DocumentID != nil {
		add("document_id = $%d", *p.DocumentID)
	}
	if p.ActorUserID != nil {
		add("actor_user_id = $%d", *p.ActorUserID)
	}
	if p.Action != "" {
		add("action = $%d", p.Action)
	}
	if p.ActionPrefix != "" {
		add("action LIKE $%d", p.ActionPrefix+"%")
	}
	if p.From != nil {
		add("occurred_at >= $%d", *p.From)
	}
	if p.To != nil {
		add("occurred_at < $%d", *p.To)
	}
	if p.Cursor > 0 {
		add("id < $%d", p.Cursor)
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, limit)
	q := fmt.Sprintf(`
		SELECT id, occurred_at, actor_user_id, actor_username, workspace_id, document_id,
		       action, target_kind, target_id, metadata, host(ip_address)::text, user_agent,
		       success, error_message
		FROM sp3_audit_log
		%s
		ORDER BY id DESC
		LIMIT $%d
	`, where, len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("audit list: %w", err)
	}
	defer rows.Close()

	var out []Row
	for rows.Next() {
		var r Row
		var ipStr *string
		var meta []byte
		if err := rows.Scan(&r.ID, &r.OccurredAt, &r.ActorUserID, &r.ActorUsername,
			&r.WorkspaceID, &r.DocumentID, &r.Action, &r.TargetKind, &r.TargetID,
			&meta, &ipStr, &r.UserAgent, &r.Success, &r.ErrorMessage); err != nil {
			return nil, err
		}
		if ipStr != nil {
			ip := net.ParseIP(*ipStr)
			r.IPAddress = &ip
		}
		if len(meta) > 0 {
			r.Metadata = json.RawMessage(meta)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
```

- [ ] **Step 3: Write integration test**

`internal/modules/sp3/audit/repository_int_test.go`:

```go
//go:build integration

package audit_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/platform/testdb"
)

func seedActorAndWs(t *testing.T, ctx context.Context, pool any) (int64, int64) {
	t.Helper()
	type execer interface {
		QueryRow(ctx context.Context, sql string, args ...any) interface{ Scan(...any) error }
	}
	p := pool.(execer)
	var pid, uid, wsID int64
	require.NoError(t, p.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u') RETURNING id`).Scan(&pid))
	require.NoError(t, p.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u','x',false) RETURNING id`, pid).Scan(&uid))
	require.NoError(t, p.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))
	return uid, wsID
}

func TestRepo_InsertAndList(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedActorAndWs(t, ctx, pool)
	repo := audit.NewRepository(pool)

	username := "u"
	ip := net.ParseIP("10.0.0.1")
	ua := "go-test"
	err := repo.Insert(ctx, audit.Entry{
		WorkspaceID: &wsID,
		Action:      "doc.create",
		TargetKind:  "document",
		Metadata:    map[string]any{"title": "x"},
		Success:     true,
	}, &uid, &username, &ip, &ua)
	require.NoError(t, err)

	rows, err := repo.List(ctx, audit.ListParams{WorkspaceID: &wsID})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "doc.create", rows[0].Action)
	require.Equal(t, uid, *rows[0].ActorUserID)
}

func TestRepo_FilterByActionPrefix(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedActorAndWs(t, ctx, pool)
	repo := audit.NewRepository(pool)

	for _, action := range []string{"doc.create", "doc.rename", "workflow.transition", "comment.create"} {
		require.NoError(t, repo.Insert(ctx, audit.Entry{
			WorkspaceID: &wsID, Action: action, Success: true,
		}, &uid, nil, nil, nil))
	}

	rows, err := repo.List(ctx, audit.ListParams{WorkspaceID: &wsID, ActionPrefix: "doc."})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	for _, r := range rows {
		require.Contains(t, []string{"doc.create", "doc.rename"}, r.Action)
	}
}

func TestRepo_CursorPagination(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedActorAndWs(t, ctx, pool)
	repo := audit.NewRepository(pool)

	for i := 0; i < 5; i++ {
		require.NoError(t, repo.Insert(ctx, audit.Entry{
			WorkspaceID: &wsID, Action: "doc.create", Success: true,
		}, &uid, nil, nil, nil))
	}

	page1, err := repo.List(ctx, audit.ListParams{WorkspaceID: &wsID, Limit: 2})
	require.NoError(t, err)
	require.Len(t, page1, 2)

	page2, err := repo.List(ctx, audit.ListParams{WorkspaceID: &wsID, Limit: 2, Cursor: page1[1].ID})
	require.NoError(t, err)
	require.Len(t, page2, 2)
	require.Less(t, page2[0].ID, page1[1].ID)
	_ = time.Second
}
```

- [ ] **Step 4: Run + verify tests**

Run:
```powershell
go test -tags=integration ./internal/modules/sp3/audit -v
```
Expected: 3 PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/sp3/audit/model.go internal/modules/sp3/audit/repository.go internal/modules/sp3/audit/repository_int_test.go
git commit -m "feat(sp3/audit): model + repository (insert + list w/ filters + cursor)"
```

---

## Task 3: Service — context-capturing Log + actor resolve

**Files:**
- Create: `internal/modules/sp3/audit/service.go`
- Create: `internal/modules/sp3/audit/service_test.go`

- [ ] **Step 1: Write service**

`internal/modules/sp3/audit/service.go`:

```go
package audit

import (
	"context"
	"log/slog"
	"net"

	"dms-2/internal/modules/core/auth"
)

// UsernameResolver looks up a username for a user_id. Implemented by
// email.DBResolver (already used by F7/F15 for the same purpose).
type UsernameResolver interface {
	ResolveUsername(ctx context.Context, userID int64) (string, error)
}

type Service struct {
	repo     *Repository
	resolver UsernameResolver
}

func NewService(repo *Repository, resolver UsernameResolver) *Service {
	return &Service{repo: repo, resolver: resolver}
}

// Context keys for IP / UA. Set by middleware at the HTTP boundary; for
// non-HTTP callers (background jobs) these are nil.
type ipKey struct{}
type uaKey struct{}

func WithIP(ctx context.Context, ip net.IP) context.Context { return context.WithValue(ctx, ipKey{}, ip) }
func WithUA(ctx context.Context, ua string) context.Context { return context.WithValue(ctx, uaKey{}, ua) }

// Log is sync best-effort: insert errors are logged via slog and not
// propagated. The caller's transaction has already committed.
func (s *Service) Log(ctx context.Context, e Entry) {
	var actorID *int64
	var actorUsername *string
	if uid, ok := auth.UserIDFromContext(ctx); ok && uid != 0 {
		actorID = &uid
		if name, err := s.resolver.ResolveUsername(ctx, uid); err == nil && name != "" {
			actorUsername = &name
		}
	}
	var ip *net.IP
	if v, ok := ctx.Value(ipKey{}).(net.IP); ok {
		ip = &v
	}
	var ua *string
	if v, ok := ctx.Value(uaKey{}).(string); ok && v != "" {
		ua = &v
	}
	// success defaults to true; callers can override via Entry.Success=false
	// when they want to record a failed attempt.
	if !e.Success && e.ErrorMessage == "" {
		// keep success=false as set; no override
	} else if e.ErrorMessage == "" {
		e.Success = true
	}
	if err := s.repo.Insert(ctx, e, actorID, actorUsername, ip, ua); err != nil {
		slog.Error("sp3 audit insert failed",
			"action", e.Action,
			"workspace_id", e.WorkspaceID,
			"document_id", e.DocumentID,
			"err", err,
		)
	}
}
```

- [ ] **Step 2: Write unit test (resolver stubbed)**

`internal/modules/sp3/audit/service_test.go`:

```go
package audit

import (
	"context"
	"net"
	"testing"
)

type stubResolver struct {
	name string
	err  error
}

func (s stubResolver) ResolveUsername(ctx context.Context, uid int64) (string, error) {
	return s.name, s.err
}

func TestLog_ContextCaptureKeysWorkInIsolation(t *testing.T) {
	ctx := context.Background()
	ip := net.ParseIP("127.0.0.1")
	ctx = WithIP(ctx, ip)
	ctx = WithUA(ctx, "ua/1.0")

	gotIP, _ := ctx.Value(ipKey{}).(net.IP)
	gotUA, _ := ctx.Value(uaKey{}).(string)
	if !gotIP.Equal(ip) {
		t.Fatalf("ip mismatch: %v vs %v", gotIP, ip)
	}
	if gotUA != "ua/1.0" {
		t.Fatalf("ua mismatch: %q", gotUA)
	}
}
```

(Note: the deep behaviour of `Log()` is covered by integration tests in domain services from T5–T8. This unit test guards the context-key contract; the resolver path is exercised in integration paths.)

- [ ] **Step 3: Run unit test**

Run:
```powershell
go test ./internal/modules/sp3/audit -v
```
Expected: 1 PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/audit/service.go internal/modules/sp3/audit/service_test.go
git commit -m "feat(sp3/audit): service — context capture + actor resolve + best-effort"
```

---

## Task 4: HTTP handler + tiered permission gate

**Files:**
- Create: `internal/modules/sp3/audit/permission.go`
- Create: `internal/modules/sp3/audit/handler.go`
- Create: `internal/modules/sp3/audit/handler_test.go`

- [ ] **Step 1: Write permission gate**

`internal/modules/sp3/audit/permission.go`:

```go
package audit

import (
	"context"
	"fmt"
)

// Authorizer abstracts the cross-package role checks used by the audit
// handler. Implemented by an adapter in module.go that wraps
// workspace.Service + core's superuser check.
type Authorizer interface {
	// IsSuperuser returns true if the user has core platform admin rights.
	IsSuperuser(ctx context.Context, userID int64) (bool, error)
	// IsWorkspaceMember returns true if userID belongs to the workspace.
	IsWorkspaceMember(ctx context.Context, workspaceID, userID int64) (bool, error)
	// HasAnyRole returns true if userID holds any of the named roles in workspace.
	HasAnyRole(ctx context.Context, workspaceID, userID int64, roles []string) (bool, error)
	// AdminWorkspaces lists workspace_ids where userID is admin_sp3.
	AdminWorkspaces(ctx context.Context, userID int64) ([]int64, error)
	// DocWorkspace looks up the workspace_id for a document.
	DocWorkspace(ctx context.Context, documentID int64) (int64, error)
}

// QueryRequest captures the inbound filter from the handler. Authorize
// returns the (possibly narrowed) ListParams the repo should run, or an
// error.
type QueryRequest struct {
	CallerID     int64
	WorkspaceID  *int64
	DocumentID   *int64
	ActorUserID  *int64
}

// Authorize implements the tiered gate from the spec (5 rules).
func Authorize(ctx context.Context, az Authorizer, req QueryRequest) (ListParams, error) {
	out := ListParams{
		WorkspaceID: req.WorkspaceID,
		DocumentID:  req.DocumentID,
		ActorUserID: req.ActorUserID,
	}

	// Rule 1: document_id set → require workspace membership of doc.workspace_id.
	if req.DocumentID != nil {
		wsID, err := az.DocWorkspace(ctx, *req.DocumentID)
		if err != nil {
			return ListParams{}, fmt.Errorf("doc lookup: %w", err)
		}
		ok, err := az.IsWorkspaceMember(ctx, wsID, req.CallerID)
		if err != nil {
			return ListParams{}, err
		}
		if !ok {
			return ListParams{}, ErrForbidden
		}
		return out, nil
	}

	// Rule 2: workspace_id set, no document_id → require drafter+ in that workspace.
	if req.WorkspaceID != nil {
		ok, err := az.HasAnyRole(ctx, *req.WorkspaceID, req.CallerID,
			[]string{"drafter", "reviewer", "approver", "admin_sp3"})
		if err != nil {
			return ListParams{}, err
		}
		if !ok {
			return ListParams{}, ErrForbidden
		}
		return out, nil
	}

	// Rule 3: actor_user_id == caller and no scope → own activity, always allowed.
	if req.ActorUserID != nil && *req.ActorUserID == req.CallerID {
		return out, nil
	}

	// Rule 4: no scope → superuser OR admin_sp3 somewhere → narrow to admin workspaces.
	super, err := az.IsSuperuser(ctx, req.CallerID)
	if err != nil {
		return ListParams{}, err
	}
	if super {
		return out, nil
	}
	adminWs, err := az.AdminWorkspaces(ctx, req.CallerID)
	if err != nil {
		return ListParams{}, err
	}
	if len(adminWs) > 0 {
		out.WorkspaceIDs = adminWs
		return out, nil
	}

	// Rule 5: everything else → 403.
	return ListParams{}, ErrForbidden
}
```

- [ ] **Step 2: Write handler**

`internal/modules/sp3/audit/handler.go`:

```go
package audit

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

type Handler struct {
	repo *Repository
	az   Authorizer
}

func NewHandler(repo *Repository, az Authorizer) *Handler {
	return &Handler{repo: repo, az: az}
}

func (h *Handler) Mount(r chi.Router) {
	r.Get("/audit", h.list)
}

type listEnvelope struct {
	Data []responseRow      `json:"data"`
	Meta map[string]any     `json:"meta"`
}

type responseRow struct {
	ID          int64                  `json:"id"`
	OccurredAt  string                 `json:"occurred_at"`
	Actor       *actorRef              `json:"actor,omitempty"`
	WorkspaceID *int64                 `json:"workspace_id,omitempty"`
	DocumentID  *int64                 `json:"document_id,omitempty"`
	Action      string                 `json:"action"`
	TargetKind  *string                `json:"target_kind,omitempty"`
	TargetID    *int64                 `json:"target_id,omitempty"`
	Metadata    json.RawMessage        `json:"metadata,omitempty"`
	Success     bool                   `json:"success"`
}

type actorRef struct {
	ID       *int64  `json:"id,omitempty"`
	Username *string `json:"username,omitempty"`
}

func parseInt64Param(q, key string) (*int64, error) {
	v := q
	if v == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	q := r.URL.Query()

	wsID, err := parseInt64Param(q.Get("workspace_id"), "workspace_id")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid workspace_id")); return }
	docID, err := parseInt64Param(q.Get("document_id"), "document_id")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid document_id")); return }
	actorID, err := parseInt64Param(q.Get("actor_user_id"), "actor_user_id")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid actor_user_id")); return }

	params, err := Authorize(r.Context(), h.az, QueryRequest{
		CallerID:    uid,
		WorkspaceID: wsID,
		DocumentID:  docID,
		ActorUserID: actorID,
	})
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			apierror.Write(w, r, apierror.Forbidden("audit not accessible with these filters"))
			return
		}
		apierror.Write(w, r, apierror.Internal(err))
		return
	}

	if a := q.Get("action"); a != "" {
		params.Action = a
	}
	if p := q.Get("action_prefix"); p != "" {
		params.ActionPrefix = p
	}
	if s := q.Get("from"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			params.From = &t
		}
	}
	if s := q.Get("to"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			params.To = &t
		}
	}
	if s := q.Get("cursor"); s != "" {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			params.Cursor = n
		}
	}
	if s := q.Get("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			params.Limit = n
		}
	}

	rows, err := h.repo.List(r.Context(), params)
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }

	data := make([]responseRow, 0, len(rows))
	for _, row := range rows {
		rr := responseRow{
			ID:          row.ID,
			OccurredAt:  row.OccurredAt.Format(time.RFC3339Nano),
			WorkspaceID: row.WorkspaceID,
			DocumentID:  row.DocumentID,
			Action:      row.Action,
			TargetKind:  row.TargetKind,
			TargetID:    row.TargetID,
			Metadata:    row.Metadata,
			Success:     row.Success,
		}
		if row.ActorUserID != nil || row.ActorUsername != nil {
			rr.Actor = &actorRef{ID: row.ActorUserID, Username: row.ActorUsername}
		}
		data = append(data, rr)
	}
	next := ""
	if params.Limit > 0 && len(rows) == params.Limit {
		next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	} else if params.Limit == 0 && len(rows) == 50 {
		next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(listEnvelope{
		Data: data,
		Meta: map[string]any{"next_cursor": next},
	})
}
```

- [ ] **Step 3: Write permission gate unit test**

`internal/modules/sp3/audit/handler_test.go`:

```go
package audit

import (
	"context"
	"errors"
	"testing"
)

type stubAz struct {
	super       map[int64]bool
	wsMember    map[[2]int64]bool
	roles       map[[2]int64][]string
	adminWs     map[int64][]int64
	docWs       map[int64]int64
}

func (s stubAz) IsSuperuser(ctx context.Context, uid int64) (bool, error) { return s.super[uid], nil }
func (s stubAz) IsWorkspaceMember(ctx context.Context, ws, uid int64) (bool, error) {
	return s.wsMember[[2]int64{ws, uid}], nil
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
func (s stubAz) AdminWorkspaces(ctx context.Context, uid int64) ([]int64, error) { return s.adminWs[uid], nil }
func (s stubAz) DocWorkspace(ctx context.Context, doc int64) (int64, error) {
	if ws, ok := s.docWs[doc]; ok { return ws, nil }
	return 0, errors.New("doc not found")
}

func TestAuthorize_DocFilter_MemberPasses(t *testing.T) {
	az := stubAz{
		docWs:    map[int64]int64{42: 7},
		wsMember: map[[2]int64]bool{{7, 100}: true},
	}
	docID := int64(42)
	_, err := Authorize(context.Background(), az, QueryRequest{
		CallerID: 100, DocumentID: &docID,
	})
	if err != nil { t.Fatalf("want pass, got %v", err) }
}

func TestAuthorize_DocFilter_NonMemberForbidden(t *testing.T) {
	az := stubAz{docWs: map[int64]int64{42: 7}}
	docID := int64(42)
	_, err := Authorize(context.Background(), az, QueryRequest{
		CallerID: 100, DocumentID: &docID,
	})
	if !errors.Is(err, ErrForbidden) { t.Fatalf("want ErrForbidden, got %v", err) }
}

func TestAuthorize_WsFilter_DrafterPasses(t *testing.T) {
	az := stubAz{
		roles: map[[2]int64][]string{{7, 100}: {"drafter"}},
	}
	wsID := int64(7)
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100, WorkspaceID: &wsID})
	if err != nil { t.Fatalf("want pass, got %v", err) }
}

func TestAuthorize_WsFilter_UserBiasaForbidden(t *testing.T) {
	az := stubAz{
		roles: map[[2]int64][]string{{7, 100}: {"user"}},
	}
	wsID := int64(7)
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100, WorkspaceID: &wsID})
	if !errors.Is(err, ErrForbidden) { t.Fatalf("want ErrForbidden, got %v", err) }
}

func TestAuthorize_OwnActivity_Passes(t *testing.T) {
	az := stubAz{}
	a := int64(100)
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100, ActorUserID: &a})
	if err != nil { t.Fatalf("want pass, got %v", err) }
}

func TestAuthorize_GlobalSuperuser_Unscoped(t *testing.T) {
	az := stubAz{super: map[int64]bool{100: true}}
	out, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100})
	if err != nil { t.Fatalf("want pass, got %v", err) }
	if len(out.WorkspaceIDs) != 0 { t.Fatalf("want unscoped, got %v", out.WorkspaceIDs) }
}

func TestAuthorize_GlobalAdminSp3_NarrowsToAdminWs(t *testing.T) {
	az := stubAz{adminWs: map[int64][]int64{100: {1, 2, 3}}}
	out, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100})
	if err != nil { t.Fatalf("want pass, got %v", err) }
	if len(out.WorkspaceIDs) != 3 { t.Fatalf("want 3 ws, got %v", out.WorkspaceIDs) }
}

func TestAuthorize_GlobalNoRole_Forbidden(t *testing.T) {
	az := stubAz{}
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100})
	if !errors.Is(err, ErrForbidden) { t.Fatalf("want ErrForbidden, got %v", err) }
}
```

- [ ] **Step 4: Run tests**

Run:
```powershell
go test ./internal/modules/sp3/audit -v
```
Expected: all PASS (~10 tests including existing).

- [ ] **Step 5: Commit**

```bash
git add internal/modules/sp3/audit/permission.go internal/modules/sp3/audit/handler.go internal/modules/sp3/audit/handler_test.go
git commit -m "feat(sp3/audit): HTTP handler + tiered permission gate (5 rules)"
```

---

## Task 5: Wire `audit.Service` into `module.go` + instrument `document.Service`

**Files:**
- Modify: `internal/modules/sp3/module.go`
- Modify: `internal/modules/sp3/document/service.go`
- Modify (if exists): tests that construct `document.NewService(...)` need new arg
- Create: `internal/modules/sp3/document/audit_int_test.go`

- [ ] **Step 1: Add `AuditLogger` interface to document package**

In `internal/modules/sp3/document/service.go`, near the existing `WorkflowNotifier` interface, add:

```go
// AuditLogger is the narrow contract for emitting audit events from this
// service. Wired in module.go to the concrete audit.Service.
type AuditLogger interface {
	Log(ctx context.Context, entry AuditEntry)
}

// AuditEntry mirrors audit.Entry but is declared locally so the document
// package doesn't import audit (and avoids a cycle).
type AuditEntry struct {
	WorkspaceID  *int64
	DocumentID   *int64
	Action       string
	TargetKind   string
	TargetID     *int64
	Metadata     map[string]any
	Success      bool
	ErrorMessage string
}
```

- [ ] **Step 2: Extend `NewService` signature**

Change `func NewService(repo *Repository, roles RoleResolver, codec Materializer, notifier WorkflowNotifier) *Service` to:

```go
func NewService(
	repo *Repository,
	roles RoleResolver,
	codec Materializer,
	notifier WorkflowNotifier,
	auditLog AuditLogger,
) *Service {
	return &Service{
		repo:      repo,
		roles:     roles,
		codec:     codec,
		notifier:  notifier,
		auditLog:  auditLog,
	}
}
```

Add `auditLog AuditLogger` to the `Service` struct fields.

- [ ] **Step 3: Add helper for emitting audit**

In `document/service.go`:

```go
// emitAudit is a thin helper that no-ops when auditLog is nil (tests/legacy).
func (s *Service) emitAudit(ctx context.Context, e AuditEntry) {
	if s.auditLog == nil { return }
	if e.Success == false && e.ErrorMessage == "" {
		// default to success=true when caller did not opt in to failure recording
		e.Success = true
	} else if e.ErrorMessage == "" {
		e.Success = true
	}
	s.auditLog.Log(ctx, e)
}
```

- [ ] **Step 4: Instrument the 5 document actions**

In each method, AFTER the existing successful return / commit, BEFORE the function returns to the caller, add a `s.emitAudit(...)` call:

```go
// In Create:
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
	Action: "doc.create", TargetKind: "document", TargetID: &doc.ID,
	Metadata: map[string]any{"title": doc.Title, "type": doc.Type},
})

// In Update — if title changed:
if input.Title != nil && *input.Title != oldTitle {
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
		Action: "doc.rename", TargetKind: "document", TargetID: &doc.ID,
		Metadata: map[string]any{"old": oldTitle, "new": *input.Title},
	})
}
// — if type changed:
if input.Type != nil && *input.Type != oldType {
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
		Action: "doc.retype", TargetKind: "document", TargetID: &doc.ID,
		Metadata: map[string]any{"old": oldType, "new": *input.Type},
	})
}

// In Delete (archive):
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
	Action: "doc.archive", TargetKind: "document", TargetID: &doc.ID,
})

// In TransitionDoc (after the snapshot is recorded AND notifier fires):
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
	Action: "workflow.transition", TargetKind: "document", TargetID: &doc.ID,
	Metadata: map[string]any{
		"from": prevStatus,
		"to":   newStatus,
		"note": transitionNote,
	},
})
```

If a `Restore` method exists (un-archive), instrument with `Action: "doc.restore"`. If not present in current code, skip — leave a comment.

- [ ] **Step 5: Wire concrete `audit.Service` in `module.go`**

Add import:
```go
"dms-2/internal/modules/sp3/audit"
```

In `Boot(...)`, after `m.workflowNotifier = workflow_notify.NewNotifier(...)` and BEFORE `m.docSvc = document.NewService(...)`:

```go
auditRepo := audit.NewRepository(deps.DB)
m.auditSvc = audit.NewService(auditRepo, email.NewDBResolver(deps.DB))
```

Add `auditSvc *audit.Service` to the `Module` struct.

Then update `m.docSvc = document.NewService(...)` to pass `docAuditLogger{svc: m.auditSvc}` as the 5th argument.

Add the adapter alongside `mentionRepoAdapter`:

```go
// docAuditLogger adapts audit.Service → document.AuditLogger.
type docAuditLogger struct{ svc *audit.Service }

func (a docAuditLogger) Log(ctx context.Context, e document.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID:  e.WorkspaceID,
		DocumentID:   e.DocumentID,
		Action:       e.Action,
		TargetKind:   e.TargetKind,
		TargetID:     e.TargetID,
		Metadata:     e.Metadata,
		Success:      e.Success,
		ErrorMessage: e.ErrorMessage,
	})
}
```

- [ ] **Step 6: Wire audit handler routes in `MountRoutes`**

In `MountRoutes`, alongside other handlers, after `ackHandler`:

```go
auditHandler := audit.NewHandler(auditRepo, auditAuthzAdapter{ws: m.wsSvc, docRepo: m.docRepo})
// In the auth-gated group:
auditHandler.Mount(r)
```

Add the authorizer adapter:

```go
// auditAuthzAdapter satisfies audit.Authorizer using workspace.Service + docRepo.
type auditAuthzAdapter struct {
	ws      *workspace.Service
	docRepo *document.Repository
}

func (a auditAuthzAdapter) IsSuperuser(ctx context.Context, uid int64) (bool, error) {
	// Until SP3 has its own superuser concept, defer to core perm — caller
	// of audit handler is already authenticated; treat as not-superuser.
	// admin_sp3 via AdminWorkspaces covers the global case.
	return false, nil
}

func (a auditAuthzAdapter) IsWorkspaceMember(ctx context.Context, ws, uid int64) (bool, error) {
	return a.ws.IsWorkspaceMember(ctx, ws, uid)
}

func (a auditAuthzAdapter) HasAnyRole(ctx context.Context, ws, uid int64, roles []string) (bool, error) {
	res, err := a.ws.ResolveUserRoles(ctx, ws, uid)
	if err != nil { return false, err }
	for _, want := range roles {
		for _, have := range res.Roles {
			if want == have { return true, nil }
		}
	}
	return false, nil
}

func (a auditAuthzAdapter) AdminWorkspaces(ctx context.Context, uid int64) ([]int64, error) {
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

func (a auditAuthzAdapter) DocWorkspace(ctx context.Context, docID int64) (int64, error) {
	doc, err := a.docRepo.Get(ctx, docID)
	if err != nil { return 0, err }
	return doc.WorkspaceID, nil
}
```

- [ ] **Step 7: Update callers of `document.NewService` in tests**

Run:
```powershell
grep -rn "document.NewService" internal/
```

Each test must pass a 5th arg — use `nil` since tests don't need audit:
```go
svc := document.NewService(repo, roles, codec, notifier, nil)
```

This is safe because `emitAudit` no-ops on nil.

- [ ] **Step 8: Write integration test for document audit emission**

`internal/modules/sp3/document/audit_int_test.go`:

```go
//go:build integration

package document_test

// This test verifies that document.Service writes audit_log entries for
// each instrumented action. Uses the concrete audit.Service end-to-end —
// no stubs — so we catch wiring regressions.

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

func TestDocService_EmitsAuditOnCreate(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var pid, uid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u','x',false) RETURNING id`, pid).Scan(&uid))

	// Build the full document.Service with audit wired.
	wsRepo := workspace.NewRepository(pool)
	wsSvc := workspace.NewService(wsRepo)
	ws, err := wsSvc.Create(auth.WithUserID(ctx, uid), workspace.CreateInput{Name: "w", Slug: "w"})
	require.NoError(t, err)

	auditSvc := audit.NewService(audit.NewRepository(pool), email.NewDBResolver(pool))
	docRepo := document.NewRepository(pool)
	docSvc := document.NewService(docRepo, wsSvc, document.NewHTTPYjsCodec(), nil,
		docAuditLoggerLite{svc: auditSvc})

	doc, err := docSvc.Create(auth.WithUserID(ctx, uid), document.CreateInput{
		WorkspaceID: ws.ID, Title: "T", Type: "sop",
	})
	require.NoError(t, err)

	rows, err := audit.NewRepository(pool).List(ctx, audit.ListParams{DocumentID: &doc.ID})
	require.NoError(t, err)
	require.NotEmpty(t, rows, "audit row should exist for doc.create")
	require.Equal(t, "doc.create", rows[0].Action)
	require.Equal(t, uid, *rows[0].ActorUserID)
}

// docAuditLoggerLite is a test-local copy of the adapter declared in module.go
// (avoiding the sp3 package import which would cycle through document).
type docAuditLoggerLite struct{ svc *audit.Service }

func (a docAuditLoggerLite) Log(ctx context.Context, e document.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, DocumentID: e.DocumentID,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID,
		Metadata: e.Metadata, Success: e.Success, ErrorMessage: e.ErrorMessage,
	})
}
```

If `auth.WithUserID` doesn't exist, inspect `internal/modules/core/auth` for the context-injection helper used by other tests (e.g. `auth.WithUserCtx` or `auth.SetUserID`). Match the existing pattern.

- [ ] **Step 9: Run tests + verify build**

Run:
```powershell
go build ./...
go test ./internal/modules/sp3/document -v
go test -tags=integration ./internal/modules/sp3/document -v
```
Expected: build clean, unit + integration PASS.

- [ ] **Step 10: Commit**

```bash
git add internal/modules/sp3/audit internal/modules/sp3/module.go internal/modules/sp3/document/service.go internal/modules/sp3/document/audit_int_test.go
# Also any test files modified to add nil arg
git commit -m "feat(sp3/audit): wire audit.Service + instrument document.Service (5 actions)"
```

---

## Task 6: Instrument `workspace.Service` (workspace + members + roles)

**Files:**
- Modify: `internal/modules/sp3/workspace/service.go`
- Modify: `internal/modules/sp3/module.go` (pass auditLogger adapter)
- Create: `internal/modules/sp3/workspace/audit_int_test.go`

- [ ] **Step 1: Add `AuditLogger` interface to workspace package**

In `internal/modules/sp3/workspace/service.go`, near the existing imports:

```go
// AuditLogger emits audit events. Wired by module.go to audit.Service.
type AuditLogger interface {
	Log(ctx context.Context, entry AuditEntry)
}

type AuditEntry struct {
	WorkspaceID  *int64
	DocumentID   *int64
	Action       string
	TargetKind   string
	TargetID     *int64
	Metadata     map[string]any
	Success      bool
	ErrorMessage string
}
```

- [ ] **Step 2: Extend `NewService` signature**

Change `func NewService(repo *Repository) *Service` to:

```go
func NewService(repo *Repository, auditLog AuditLogger) *Service {
	return &Service{repo: repo, auditLog: auditLog}
}
```

Add `auditLog AuditLogger` to the `Service` struct.

- [ ] **Step 3: emitAudit helper**

```go
func (s *Service) emitAudit(ctx context.Context, e AuditEntry) {
	if s.auditLog == nil { return }
	if e.ErrorMessage == "" { e.Success = true }
	s.auditLog.Log(ctx, e)
}
```

- [ ] **Step 4: Instrument workspace actions**

In `Create` (after success):
```go
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: &ws.ID, Action: "workspace.create",
	TargetKind: "workspace", TargetID: &ws.ID,
	Metadata: map[string]any{"name": ws.Name, "slug": ws.Slug},
})
```

In `Update` (after success — capture before/after of changed fields):
```go
changed := map[string]any{}
oldFields := map[string]any{}
newFields := map[string]any{}
if input.Name != nil && *input.Name != prev.Name {
	changed["name"] = true; oldFields["name"] = prev.Name; newFields["name"] = *input.Name
}
if input.DeptCode != nil && (prev.DeptCode == nil || *input.DeptCode != *prev.DeptCode) {
	changed["dept_code"] = true
	oldFields["dept_code"] = prev.DeptCode
	newFields["dept_code"] = *input.DeptCode
}
if input.NumberingPattern != nil && *input.NumberingPattern != prev.NumberingPattern {
	changed["numbering_pattern"] = true
	oldFields["numbering_pattern"] = prev.NumberingPattern
	newFields["numbering_pattern"] = *input.NumberingPattern
}
if len(changed) > 0 {
	keys := make([]string, 0, len(changed))
	for k := range changed { keys = append(keys, k) }
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &ws.ID, Action: "workspace.update",
		TargetKind: "workspace", TargetID: &ws.ID,
		Metadata: map[string]any{"changed": keys, "old": oldFields, "new": newFields},
	})
}
```

(Adjust field list to match the actual `UpdateInput` struct in workspace package. Inspect `model.go` to confirm the exact pointer fields. The above is illustrative; refine to whatever fields actually exist.)

In `Delete`:
```go
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: &id, Action: "workspace.delete",
	TargetKind: "workspace", TargetID: &id,
})
```

In `AddMember`:
```go
// Resolve username so audit row carries it even if user deleted later — use repo or
// take the username from the input if available.
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: &workspaceID, Action: "workspace.member.add",
	TargetKind: "member", TargetID: &userID,
	Metadata: map[string]any{"user_id": userID},
})
```

In `RemoveMember`:
```go
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: &workspaceID, Action: "workspace.member.remove",
	TargetKind: "member", TargetID: &userID,
	Metadata: map[string]any{"user_id": userID},
})
```

In `GrantRole`:
```go
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: &workspaceID, Action: "workspace.role.grant",
	TargetKind: "role", TargetID: &assignmentID,
	Metadata: map[string]any{
		"role": role, "principal_type": principalType, "principal_id": principalID,
	},
})
```

In `RevokeRole`:
```go
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: nil, // RevokeRole only has id; resolve workspace by looking up assignment first
	Action: "workspace.role.revoke",
	TargetKind: "role", TargetID: &id,
})
```

(For `RevokeRole`, if `wsID` is not available from the input, fetch via `repo.GetRoleAssignment(id)` before deletion, then emit with the right workspace_id. Adjust as needed.)

- [ ] **Step 5: Update `module.go` to pass workspace audit adapter**

```go
type wsAuditLogger struct{ svc *audit.Service }

func (a wsAuditLogger) Log(ctx context.Context, e workspace.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, DocumentID: e.DocumentID,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID,
		Metadata: e.Metadata, Success: e.Success, ErrorMessage: e.ErrorMessage,
	})
}
```

In `Boot`:
```go
m.wsSvc = workspace.NewService(wsRepo, wsAuditLogger{svc: m.auditSvc})
```

⚠️ Move `m.auditSvc = audit.NewService(...)` ABOVE `m.wsSvc = workspace.NewService(...)` since now `wsSvc` depends on `auditSvc`. Verify Boot order.

- [ ] **Step 6: Update workspace tests**

Find tests building `workspace.NewService(...)`:
```powershell
grep -rn "workspace.NewService" internal/
```

Each: pass `nil` as second arg.

- [ ] **Step 7: Write integration test**

`internal/modules/sp3/workspace/audit_int_test.go`:

```go
//go:build integration

package workspace_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

type wsLite struct{ svc *audit.Service }

func (a wsLite) Log(ctx context.Context, e workspace.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, Action: e.Action, TargetKind: e.TargetKind,
		TargetID: e.TargetID, Metadata: e.Metadata, Success: e.Success,
	})
}

func TestWsService_EmitsAuditOnCreate(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var pid, uid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u','x',false) RETURNING id`, pid).Scan(&uid))

	auditSvc := audit.NewService(audit.NewRepository(pool), email.NewDBResolver(pool))
	wsSvc := workspace.NewService(workspace.NewRepository(pool), wsLite{svc: auditSvc})

	ws, err := wsSvc.Create(auth.WithUserID(ctx, uid), workspace.CreateInput{Name: "W", Slug: "w"})
	require.NoError(t, err)

	rows, err := audit.NewRepository(pool).List(ctx, audit.ListParams{WorkspaceID: &ws.ID})
	require.NoError(t, err)
	require.NotEmpty(t, rows)
	require.Equal(t, "workspace.create", rows[0].Action)
}
```

- [ ] **Step 8: Verify build + tests**

Run:
```powershell
go build ./...
go test -tags=integration ./internal/modules/sp3/workspace -v
```

- [ ] **Step 9: Commit**

```bash
git add internal/modules/sp3/workspace internal/modules/sp3/module.go
git commit -m "feat(sp3/audit): instrument workspace.Service (workspace + member + role actions)"
```

---

## Task 7: Instrument `comment.Service` (7 actions)

**Files:**
- Modify: `internal/modules/sp3/comment/service.go`
- Modify: `internal/modules/sp3/module.go`
- Create: `internal/modules/sp3/comment/audit_int_test.go`

- [ ] **Step 1: Add interface, extend constructor**

In `comment/service.go`, add `AuditLogger` + `AuditEntry` types (same pattern as document/workspace).

Change `NewService(repo, docs, roles, mentions, emails, ws)` to 7 args:
```go
func NewService(repo *Repository, docs docRepo, roles roleResolver,
	mentions mentionRepo, emails emailEnqueuer, ws wsLookup,
	auditLog AuditLogger) *Service { ... }
```

Add field + `emitAudit` helper (same as Task 5/6).

- [ ] **Step 2: Instrument 7 actions**

After each successful operation, emit:

```go
// Create (after commit):
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: &wsID, DocumentID: &docID,
	Action: "comment.create", TargetKind: "comment", TargetID: &c.ID,
	Metadata: map[string]any{"anchor_id": c.AnchorID, "anchor_quote": c.AnchorQuote},
})

// Update (body edit):
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: &wsID, DocumentID: &docID,
	Action: "comment.update", TargetKind: "comment", TargetID: &c.ID,
})

// Delete:
s.emitAudit(ctx, AuditEntry{ ... Action: "comment.delete", TargetKind: "comment", TargetID: &id })

// Resolve / Unresolve:
s.emitAudit(ctx, AuditEntry{ ... Action: "comment.resolve" })  // or "comment.unresolve"

// React / Unreact:
s.emitAudit(ctx, AuditEntry{ ...
	Action: "comment.react",
	Metadata: map[string]any{"emoji": emoji},
})
```

For each method, locate the existing successful-return path. The workspace_id / document_id are typically already on the comment record — load if needed.

- [ ] **Step 3: Wire adapter in `module.go`**

```go
type commentAuditLogger struct{ svc *audit.Service }

func (a commentAuditLogger) Log(ctx context.Context, e comment.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, DocumentID: e.DocumentID,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID,
		Metadata: e.Metadata, Success: e.Success, ErrorMessage: e.ErrorMessage,
	})
}
```

Update `commentSvc := comment.NewService(...)` to pass `commentAuditLogger{svc: m.auditSvc}` as 7th arg.

- [ ] **Step 4: Update comment tests with nil arg**

```powershell
grep -rn "comment.NewService" internal/
```

- [ ] **Step 5: Write integration test**

`internal/modules/sp3/comment/audit_int_test.go`:

```go
//go:build integration

package comment_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/modules/sp3/comment"
	// ... import other deps comment.NewService needs
	"dms-2/internal/platform/testdb"
)

// Use the existing test helpers in this package (look at comment_int_test.go
// for a working full-stack seeder — copy its setup function and pass it the
// audit-wired comment.Service constructor).
```

(This task should mirror the test setup pattern that already exists in `comment/comment_int_test.go`. The agent is expected to copy the setup harness and just verify that the audit row is recorded.)

- [ ] **Step 6: Verify + commit**

Run:
```powershell
go build ./...
go test -tags=integration ./internal/modules/sp3/comment -v
git add internal/modules/sp3/comment internal/modules/sp3/module.go
git commit -m "feat(sp3/audit): instrument comment.Service (7 actions)"
```

---

## Task 8: Instrument `ack.Service` + `template.Service`

**Files:**
- Modify: `internal/modules/sp3/ack/service.go`
- Modify: `internal/modules/sp3/template/service.go`
- Modify: `internal/modules/sp3/module.go`
- Create: `internal/modules/sp3/ack/audit_int_test.go`
- Create: `internal/modules/sp3/template/audit_int_test.go`

- [ ] **Step 1: Ack — add interface + constructor arg + instrument 2 actions**

In `ack/service.go`, add `AuditLogger` + `AuditEntry` types. Extend constructor:

```go
func NewService(repo *Repository, docs docRepo, roles roleResolver, auditLog AuditLogger) *Service {
	return &Service{ ..., auditLog: auditLog }
}
```

In `Ack(ctx, docID, uid)` after success:
```go
s.emitAudit(ctx, AuditEntry{
	WorkspaceID: &wsID, DocumentID: &docID,
	Action: "ack.ack", TargetKind: "snapshot", TargetID: &snapshotID,
	Metadata: map[string]any{"snapshot_id": snapshotID},
})
```

In `Unack(ctx, docID, uid)` after success:
```go
s.emitAudit(ctx, AuditEntry{ ... Action: "ack.unack", ... })
```

- [ ] **Step 2: Template — add interface + constructor arg + instrument 3 actions**

In `template/service.go`, add `AuditLogger` + `AuditEntry`. Extend `NewService`:

```go
func NewService(repo *Repository, auth Authorizer, auditLog AuditLogger) *Service {
	return &Service{repo: repo, auth: auth, auditLog: auditLog}
}
```

In `Create`, `Update`, `Delete` — emit with action `template.create`, `template.update`, `template.delete`. For `Update`, include the same `{changed, old, new}` shape as workspace.update.

- [ ] **Step 3: Wire adapters in `module.go`**

```go
type ackAuditLogger struct{ svc *audit.Service }
func (a ackAuditLogger) Log(ctx context.Context, e ack.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{ /* mapping */ })
}
type templateAuditLogger struct{ svc *audit.Service }
func (a templateAuditLogger) Log(ctx context.Context, e template.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{ /* mapping */ })
}
```

Update `ack.NewService(...)` and `template.NewService(...)` call sites in `MountRoutes`.

- [ ] **Step 4: Update existing tests with nil args**

`grep -rn "ack.NewService\|template.NewService" internal/`

- [ ] **Step 5: Write minimal integration tests for both**

Mirror the comment audit test pattern — one assert per action proving an audit row was written.

- [ ] **Step 6: Verify + commit**

```powershell
go build ./...
go test -tags=integration ./internal/modules/sp3/ack ./internal/modules/sp3/template -v
git add internal/modules/sp3/ack internal/modules/sp3/template internal/modules/sp3/module.go
git commit -m "feat(sp3/audit): instrument ack.Service + template.Service"
```

---

## Task 9: Frontend API client + types

**Files:**
- Create: `web/src/api/sp3-audit.ts`

- [ ] **Step 1: Write API client**

`web/src/api/sp3-audit.ts`:

```typescript
import { ApiError, ApiErrorBody, ApiResponse } from './types';

export interface AuditActor {
  id?: number;
  username?: string;
}

export interface AuditEntry {
  id: number;
  occurred_at: string;
  actor?: AuditActor;
  workspace_id?: number;
  document_id?: number;
  action: string;
  target_kind?: string;
  target_id?: number;
  metadata?: unknown;
  success: boolean;
}

export interface AuditListResponse {
  data: AuditEntry[];
  meta: { next_cursor: string };
}

export interface AuditListFilter {
  workspace_id?: number;
  document_id?: number;
  actor_user_id?: number;
  action?: string;
  action_prefix?: string;
  from?: string;        // ISO8601
  to?: string;
  cursor?: string;
  limit?: number;
}

function buildQuery(f: AuditListFilter): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) {
    if (v == null || v === '') continue;
    p.set(k, String(v));
  }
  return p.toString() ? '?' + p.toString() : '';
}

export async function listAudit(filter: AuditListFilter): Promise<AuditListResponse> {
  const res = await fetch('/api/v1/sp3/audit' + buildQuery(filter), {
    credentials: 'same-origin',
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error
      ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return json as AuditListResponse;
}
```

- [ ] **Step 2: Typecheck**

```powershell
cd web && npx tsc --noEmit -p .
```

- [ ] **Step 3: Commit**

```bash
git add web/src/api/sp3-audit.ts
git commit -m "feat(sp3/audit): frontend API client + types"
```

---

## Task 10: Shared frontend components — formatter + entry row + query hook

**Files:**
- Create: `web/src/modules/sp3/audit/formatAuditAction.ts`
- Create: `web/src/modules/sp3/audit/formatAuditAction.test.ts`
- Create: `web/src/modules/sp3/audit/useAuditQuery.ts`
- Create: `web/src/modules/sp3/audit/AuditEntryRow.tsx`

- [ ] **Step 1: Friendly description formatter**

`web/src/modules/sp3/audit/formatAuditAction.ts`:

```typescript
import type { AuditEntry } from '@/api/sp3-audit';

/**
 * Map an audit action + metadata to a friendly Indonesian sentence.
 * Returns a React-friendly array of segments — { text } | { bold } — so
 * the caller can render bold spans without dangerouslySetInnerHTML.
 */
export type FormatSegment = { text: string } | { bold: string };

interface MetaShape {
  old?: string;
  new?: string;
  from?: string;
  to?: string;
  note?: string;
  title?: string;
  type?: string;
  name?: string;
  slug?: string;
  user_id?: number;
  username?: string;
  role?: string;
  principal_type?: string;
  principal_id?: number;
  emoji?: string;
  snapshot_id?: number;
  anchor_quote?: string;
  changed?: string[];
}

export function formatAuditAction(entry: AuditEntry): FormatSegment[] {
  const m = (entry.metadata ?? {}) as MetaShape;
  switch (entry.action) {
    case 'doc.create':
      return [{ text: 'membuat dokumen ' }, { bold: m.title ?? '(tanpa judul)' }];
    case 'doc.rename':
      return [
        { text: 'mengubah judul: ' }, { bold: m.old ?? '?' },
        { text: ' → ' }, { bold: m.new ?? '?' },
      ];
    case 'doc.retype':
      return [
        { text: 'mengubah tipe: ' }, { bold: m.old ?? '?' },
        { text: ' → ' }, { bold: m.new ?? '?' },
      ];
    case 'doc.archive':
      return [{ text: 'mengarsipkan dokumen' }];
    case 'doc.restore':
      return [{ text: 'memulihkan dokumen' }];
    case 'workflow.transition': {
      const note = m.note ? ` — "${m.note}"` : '';
      return [
        { text: 'memindahkan ke ' }, { bold: m.to ?? '?' },
        { text: ` (dari ${m.from ?? '?'})${note}` },
      ];
    }
    case 'workspace.create':
      return [{ text: 'membuat workspace ' }, { bold: m.name ?? '(tanpa nama)' }];
    case 'workspace.update':
      return [
        { text: 'mengubah workspace (' },
        { bold: (m.changed ?? []).join(', ') },
        { text: ')' },
      ];
    case 'workspace.delete':
      return [{ text: 'menghapus workspace' }];
    case 'workspace.member.add':
      return [
        { text: 'menambah anggota ' },
        { bold: m.username ?? `#${m.user_id ?? '?'}` },
      ];
    case 'workspace.member.remove':
      return [
        { text: 'menghapus anggota ' },
        { bold: m.username ?? `#${m.user_id ?? '?'}` },
      ];
    case 'workspace.role.grant':
      return [
        { text: 'memberi peran ' }, { bold: m.role ?? '?' },
        { text: ' ke ' }, { bold: m.username ?? `${m.principal_type ?? '?'}#${m.principal_id ?? '?'}` },
      ];
    case 'workspace.role.revoke':
      return [
        { text: 'mencabut peran ' }, { bold: m.role ?? '?' },
        { text: ' dari ' }, { bold: m.username ?? `${m.principal_type ?? '?'}#${m.principal_id ?? '?'}` },
      ];
    case 'comment.create':
      return [{ text: 'membuat komentar' }];
    case 'comment.update':
      return [{ text: 'mengubah komentar' }];
    case 'comment.delete':
      return [{ text: 'menghapus komentar' }];
    case 'comment.resolve':
      return [{ text: 'menyelesaikan komentar' }];
    case 'comment.unresolve':
      return [{ text: 'membuka kembali komentar' }];
    case 'comment.react':
      return [{ text: 'memberi reaksi ' }, { bold: m.emoji ?? '?' }];
    case 'comment.unreact':
      return [{ text: 'mencabut reaksi ' }, { bold: m.emoji ?? '?' }];
    case 'ack.ack':
      return [
        { text: 'ack versi ' },
        { bold: m.snapshot_id ? `#${m.snapshot_id}` : '?' },
      ];
    case 'ack.unack':
      return [
        { text: 'batal ack versi ' },
        { bold: m.snapshot_id ? `#${m.snapshot_id}` : '?' },
      ];
    case 'template.create':
      return [{ text: 'membuat template ' }, { bold: m.name ?? '(tanpa nama)' }];
    case 'template.update':
      return [{ text: 'mengubah template' }];
    case 'template.delete':
      return [{ text: 'menghapus template' }];
    default:
      return [{ text: entry.action }];
  }
}
```

- [ ] **Step 2: Unit tests for formatter**

`web/src/modules/sp3/audit/formatAuditAction.test.ts`:

```typescript
import { describe, it, expect } from 'vitest';
import { formatAuditAction } from './formatAuditAction';

const entry = (action: string, metadata: unknown = {}) => ({
  id: 1, occurred_at: '', action, success: true, metadata,
});

describe('formatAuditAction', () => {
  it('formats doc.rename with bold old/new', () => {
    const out = formatAuditAction(entry('doc.rename', { old: 'A', new: 'B' }));
    expect(out).toEqual([
      { text: 'mengubah judul: ' }, { bold: 'A' },
      { text: ' → ' }, { bold: 'B' },
    ]);
  });

  it('formats workflow.transition with note', () => {
    const out = formatAuditAction(entry('workflow.transition', {
      from: 'draft', to: 'in_review', note: 'check yes',
    }));
    expect(out).toContainEqual({ bold: 'in_review' });
    expect(JSON.stringify(out)).toContain('check yes');
  });

  it('falls back to raw action for unknown', () => {
    const out = formatAuditAction(entry('unknown.action', {}));
    expect(out).toEqual([{ text: 'unknown.action' }]);
  });

  it('renders workspace.role.grant with role + recipient', () => {
    const out = formatAuditAction(entry('workspace.role.grant', {
      role: 'reviewer', username: 'andi',
    }));
    expect(out).toContainEqual({ bold: 'reviewer' });
    expect(out).toContainEqual({ bold: 'andi' });
  });
});
```

- [ ] **Step 3: TanStack Query hook with cursor pagination**

`web/src/modules/sp3/audit/useAuditQuery.ts`:

```typescript
import { useInfiniteQuery } from '@tanstack/react-query';
import { listAudit, type AuditListFilter, type AuditListResponse } from '@/api/sp3-audit';

/**
 * Infinite-paginated audit query. Returns flat `entries` array assembled
 * from all loaded pages, plus `hasMore` + `loadMore` for the UI.
 */
export function useAuditQuery(filter: AuditListFilter) {
  const q = useInfiniteQuery<AuditListResponse>({
    queryKey: ['sp3-audit', filter],
    queryFn: ({ pageParam }) =>
      listAudit({ ...filter, cursor: pageParam as string | undefined }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (lastPage) => lastPage.meta.next_cursor || undefined,
  });
  const entries = q.data?.pages.flatMap((p) => p.data) ?? [];
  return {
    entries,
    isLoading: q.isLoading,
    isError: q.isError,
    hasMore: !!q.hasNextPage,
    loadMore: () => q.fetchNextPage(),
    isFetchingMore: q.isFetchingNextPage,
    refetch: q.refetch,
  };
}
```

- [ ] **Step 4: AuditEntryRow component**

`web/src/modules/sp3/audit/AuditEntryRow.tsx`:

```tsx
import { useState } from 'react';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { formatRelative } from 'date-fns';
import { id as idLocale } from 'date-fns/locale';
import type { AuditEntry } from '@/api/sp3-audit';
import { formatAuditAction } from './formatAuditAction';

interface Props {
  entry: AuditEntry;
  /** When true, hides the actor name (used in own-activity surface). */
  hideActor?: boolean;
}

export function AuditEntryRow({ entry, hideActor = false }: Props) {
  const [expanded, setExpanded] = useState(false);
  const segments = formatAuditAction(entry);
  const when = (() => {
    try {
      return formatRelative(new Date(entry.occurred_at), new Date(), { locale: idLocale });
    } catch {
      return entry.occurred_at;
    }
  })();
  const actorName = entry.actor?.username ?? '(tidak diketahui)';

  return (
    <div className="border-b py-2 text-sm">
      <div className="flex items-start gap-2">
        <button
          onClick={() => setExpanded((v) => !v)}
          className="mt-0.5 text-muted-foreground hover:text-foreground"
          aria-label={expanded ? 'Tutup detail' : 'Buka detail'}
        >
          {expanded ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
        </button>
        <div className="flex-1 min-w-0">
          <div className="leading-snug">
            {!hideActor && <span className="font-medium">{actorName} </span>}
            {segments.map((s, i) =>
              'bold' in s
                ? <strong key={i}>{s.bold}</strong>
                : <span key={i}>{s.text}</span>
            )}
          </div>
          <div className="text-xs text-muted-foreground mt-0.5">{when}</div>
          {expanded && entry.metadata != null && (
            <pre className="mt-2 text-xs bg-muted p-2 rounded max-h-48 overflow-auto">
              {JSON.stringify(entry.metadata, null, 2)}
            </pre>
          )}
        </div>
      </div>
    </div>
  );
}
```

- [ ] **Step 5: Run tests + typecheck**

```powershell
cd web
npm run -s test -- formatAuditAction || npx vitest run src/modules/sp3/audit/formatAuditAction.test.ts
npx tsc --noEmit -p .
```

Expected: vitest 4 PASS, tsc clean.

- [ ] **Step 6: Commit**

```bash
git add web/src/modules/sp3/audit
git commit -m "feat(sp3/audit): shared FE components (formatter + entry row + query hook)"
```

---

## Task 11: Filter bar component

**Files:**
- Create: `web/src/modules/sp3/audit/AuditFilterBar.tsx`

- [ ] **Step 1: Write filter bar**

`web/src/modules/sp3/audit/AuditFilterBar.tsx`:

```tsx
import { Input } from '@/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/ui/select';
import type { AuditListFilter } from '@/api/sp3-audit';

const CATEGORY_PREFIX: { label: string; value: string }[] = [
  { label: 'Semua', value: '' },
  { label: 'Dokumen', value: 'doc.' },
  { label: 'Workflow', value: 'workflow.' },
  { label: 'Workspace', value: 'workspace.' },
  { label: 'Komentar', value: 'comment.' },
  { label: 'Ack', value: 'ack.' },
  { label: 'Template', value: 'template.' },
];

interface Props {
  filter: AuditListFilter;
  onChange: (next: AuditListFilter) => void;
  /** Hide certain controls when caller already auto-scopes (per-doc surface). */
  showCategory?: boolean;
  showDateRange?: boolean;
  showActorSearch?: boolean;
}

/**
 * Filter bar used by per-workspace, global, and user-profile audit pages.
 * Per-document timeline doesn't render this — its surface is intrinsically
 * scoped and uses no extra filters.
 */
export function AuditFilterBar({
  filter, onChange,
  showCategory = true, showDateRange = true, showActorSearch = false,
}: Props) {
  return (
    <div className="flex flex-wrap items-end gap-3">
      {showCategory && (
        <div className="space-y-1">
          <label className="text-xs text-muted-foreground">Kategori</label>
          <Select
            value={filter.action_prefix ?? ''}
            onValueChange={(v) => onChange({ ...filter, action_prefix: v || undefined, cursor: undefined })}
          >
            <SelectTrigger className="w-44"><SelectValue placeholder="Semua" /></SelectTrigger>
            <SelectContent>
              {CATEGORY_PREFIX.map((c) => (
                <SelectItem key={c.value || 'all'} value={c.value}>{c.label}</SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      )}
      {showActorSearch && (
        <div className="space-y-1">
          <label className="text-xs text-muted-foreground">Pelaku (user ID)</label>
          <Input
            type="number"
            value={filter.actor_user_id ?? ''}
            onChange={(e) => {
              const v = e.target.value === '' ? undefined : Number(e.target.value);
              onChange({ ...filter, actor_user_id: v, cursor: undefined });
            }}
            placeholder="ID user"
            className="w-32"
          />
        </div>
      )}
      {showDateRange && (
        <>
          <div className="space-y-1">
            <label className="text-xs text-muted-foreground">Dari</label>
            <Input
              type="date"
              value={filter.from?.slice(0, 10) ?? ''}
              onChange={(e) => {
                const v = e.target.value ? `${e.target.value}T00:00:00Z` : undefined;
                onChange({ ...filter, from: v, cursor: undefined });
              }}
            />
          </div>
          <div className="space-y-1">
            <label className="text-xs text-muted-foreground">Sampai</label>
            <Input
              type="date"
              value={filter.to?.slice(0, 10) ?? ''}
              onChange={(e) => {
                const v = e.target.value ? `${e.target.value}T23:59:59Z` : undefined;
                onChange({ ...filter, to: v, cursor: undefined });
              }}
            />
          </div>
        </>
      )}
    </div>
  );
}
```

- [ ] **Step 2: Typecheck**

```powershell
cd web && npx tsc --noEmit -p .
```

- [ ] **Step 3: Commit**

```bash
git add web/src/modules/sp3/audit/AuditFilterBar.tsx
git commit -m "feat(sp3/audit): AuditFilterBar component (category + actor + date range)"
```

---

## Task 12: Per-document timeline panel + History trigger

**Files:**
- Create: `web/src/modules/sp3/audit/DocAuditPanel.tsx`
- Modify: `web/src/modules/sp3/documents/DocumentPageCollab.tsx`

- [ ] **Step 1: Write panel**

`web/src/modules/sp3/audit/DocAuditPanel.tsx`:

```tsx
import { X } from 'lucide-react';
import { Button } from '@/ui/button';
import { Skeleton } from '@/ui/skeleton';
import { useAuditQuery } from './useAuditQuery';
import { AuditEntryRow } from './AuditEntryRow';

interface Props {
  docId: number;
  onClose: () => void;
}

export function DocAuditPanel({ docId, onClose }: Props) {
  const q = useAuditQuery({ document_id: docId, limit: 50 });

  return (
    <aside className="w-[360px] shrink-0 border-l bg-card flex flex-col h-full">
      <header className="px-4 py-3 border-b flex items-center justify-between">
        <h2 className="text-sm font-semibold">Riwayat</h2>
        <Button variant="ghost" size="icon" onClick={onClose} aria-label="Tutup">
          <X className="h-4 w-4" />
        </Button>
      </header>
      <div className="flex-1 overflow-y-auto px-3 py-2">
        {q.isLoading && (
          <div className="space-y-2 p-2">
            {Array.from({ length: 6 }).map((_, i) => <Skeleton key={i} className="h-10" />)}
          </div>
        )}
        {q.isError && (
          <div className="p-4 text-sm text-destructive">Gagal memuat riwayat</div>
        )}
        {!q.isLoading && q.entries.length === 0 && (
          <div className="p-6 text-center text-sm text-muted-foreground">
            Belum ada aktivitas tercatat.
          </div>
        )}
        {q.entries.map((e) => <AuditEntryRow key={e.id} entry={e} />)}
        {q.hasMore && (
          <div className="p-3 text-center">
            <Button variant="outline" size="sm" onClick={() => q.loadMore()} disabled={q.isFetchingMore}>
              {q.isFetchingMore ? 'Memuat…' : 'Muat lebih banyak'}
            </Button>
          </div>
        )}
      </div>
    </aside>
  );
}
```

- [ ] **Step 2: Wire History toggle in `DocumentPageCollab.tsx`**

Add import:
```tsx
import { History } from 'lucide-react';
import { DocAuditPanel } from '../audit/DocAuditPanel';
```

Add state near `commentsOpen`:
```tsx
const [auditOpen, setAuditOpen] = useState(false);
```

Add button in header beside the comments icon:
```tsx
<Button
  variant={auditOpen ? 'secondary' : 'ghost'}
  size="icon"
  onClick={() => setAuditOpen((v) => !v)}
  title="Riwayat dokumen"
  aria-label="Toggle riwayat dokumen"
>
  <History className="h-4 w-4" />
</Button>
```

Add render in the main editor row (sibling of CommentSidebar):
```tsx
{auditOpen && (
  <DocAuditPanel docId={documentId} onClose={() => setAuditOpen(false)} />
)}
```

- [ ] **Step 3: Typecheck**

```powershell
cd web && npx tsc --noEmit -p .
```

- [ ] **Step 4: Commit**

```bash
git add web/src/modules/sp3/audit/DocAuditPanel.tsx web/src/modules/sp3/documents/DocumentPageCollab.tsx
git commit -m "feat(sp3/audit): per-document timeline panel + History toggle"
```

---

## Task 13: Per-workspace audit page + route + sidebar entry

**Files:**
- Create: `web/src/modules/sp3/audit/WorkspaceAuditPage.tsx`
- Modify: `web/src/modules/sp3/index.tsx` (add route)
- Modify: `web/src/app/shell/Sp3Sidebar.tsx` (add Audit item to workspace dropdown — visible to drafter+)

- [ ] **Step 1: Write page**

`web/src/modules/sp3/audit/WorkspaceAuditPage.tsx`:

```tsx
import { useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { ChevronLeft } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { Button } from '@/ui/button';
import { Skeleton } from '@/ui/skeleton';
import type { AuditListFilter } from '@/api/sp3-audit';
import { useAuditQuery } from './useAuditQuery';
import { AuditEntryRow } from './AuditEntryRow';
import { AuditFilterBar } from './AuditFilterBar';

export function WorkspaceAuditPage() {
  const { id } = useParams<{ id: string }>();
  const workspaceId = Number(id);
  const [filter, setFilter] = useState<AuditListFilter>({
    workspace_id: workspaceId, limit: 50,
  });
  const q = useAuditQuery(filter);

  return (
    <PageContainer>
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b mb-4">
        <Link to={`/sp3/workspaces/${workspaceId}`} className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
          <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
        </Link>
      </header>

      <h1 className="text-2xl font-semibold mb-4">Audit Workspace</h1>

      <div className="mb-6">
        <AuditFilterBar
          filter={filter}
          onChange={(next) => setFilter({ ...next, workspace_id: workspaceId })}
          showCategory
          showActorSearch
          showDateRange
        />
      </div>

      {q.isLoading && (
        <div className="space-y-2">
          {Array.from({ length: 6 }).map((_, i) => <Skeleton key={i} className="h-12" />)}
        </div>
      )}
      {q.isError && <div className="text-destructive">Gagal memuat audit</div>}
      {!q.isLoading && q.entries.length === 0 && (
        <div className="text-center text-sm text-muted-foreground p-12">
          Belum ada aktivitas tercatat.
        </div>
      )}
      <div className="divide-y">
        {q.entries.map((e) => <AuditEntryRow key={e.id} entry={e} />)}
      </div>
      {q.hasMore && (
        <div className="mt-4 text-center">
          <Button variant="outline" onClick={() => q.loadMore()} disabled={q.isFetchingMore}>
            {q.isFetchingMore ? 'Memuat…' : 'Muat lebih banyak'}
          </Button>
        </div>
      )}
    </PageContainer>
  );
}
```

- [ ] **Step 2: Add route**

In `web/src/modules/sp3/index.tsx`, add import:

```tsx
import { WorkspaceAuditPage } from './audit/WorkspaceAuditPage';
```

Add route between `templates/:tplId` and `doc/:docId`:

```tsx
<Route path="workspaces/:id/audit" element={<WorkspaceAuditPage />} />
```

- [ ] **Step 3: Add sidebar workspace-dropdown menu item (drafter+ only)**

The sidebar's `WorkspaceRow` component renders a `DropdownMenu` with Settings/Rename/Hapus. Add "Audit" between Rename and the Hapus separator. To role-gate, we'd need to call `useResolvedRoles(ws.id, user.id)` inside `WorkspaceRow` — but that adds a query per workspace row. For simplicity, render unconditionally; the audit page itself 403s if caller lacks role. We can hide-by-role later if needed.

Add icon import:
```tsx
import { ..., ScrollText } from 'lucide-react';
```

In the dropdown (after Rename, before Separator):
```tsx
<DropdownMenuItem onClick={() => nav(`/sp3/workspaces/${ws.id}/audit`)}>
  <ScrollText className="w-4 h-4 mr-2" /> Audit
</DropdownMenuItem>
```

- [ ] **Step 4: Typecheck**

```powershell
cd web && npx tsc --noEmit -p .
```

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/sp3/audit/WorkspaceAuditPage.tsx web/src/modules/sp3/index.tsx web/src/app/shell/Sp3Sidebar.tsx
git commit -m "feat(sp3/audit): per-workspace audit page + route + sidebar entry"
```

---

## Task 14: Global admin audit page + user-profile activity + README

**Files:**
- Create: `web/src/modules/sp3/audit/GlobalAuditPage.tsx`
- Create: `web/src/modules/sp3/audit/MyActivityPage.tsx`
- Modify: `web/src/modules/sp3/index.tsx` (2 new routes)
- Modify: `web/src/app/shell/Sp3Sidebar.tsx` (add conditional Global link + MyActivity in UserMenu)
- Modify: `README.md` (F14 section)

- [ ] **Step 1: Global audit page**

`web/src/modules/sp3/audit/GlobalAuditPage.tsx`:

```tsx
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { ChevronLeft } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { Button } from '@/ui/button';
import { Skeleton } from '@/ui/skeleton';
import type { AuditListFilter } from '@/api/sp3-audit';
import { useAuditQuery } from './useAuditQuery';
import { AuditEntryRow } from './AuditEntryRow';
import { AuditFilterBar } from './AuditFilterBar';

export function GlobalAuditPage() {
  const [filter, setFilter] = useState<AuditListFilter>({ limit: 50 });
  const q = useAuditQuery(filter);

  return (
    <PageContainer>
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b mb-4">
        <Link to="/sp3" className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
          <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
        </Link>
      </header>
      <h1 className="text-2xl font-semibold mb-4">Audit Global</h1>
      <div className="mb-6">
        <AuditFilterBar
          filter={filter}
          onChange={setFilter}
          showCategory
          showActorSearch
          showDateRange
        />
      </div>
      {q.isLoading && (
        <div className="space-y-2">
          {Array.from({ length: 6 }).map((_, i) => <Skeleton key={i} className="h-12" />)}
        </div>
      )}
      {q.isError && <div className="text-destructive">Tidak dapat menampilkan audit (mungkin Anda bukan admin)</div>}
      {!q.isLoading && q.entries.length === 0 && (
        <div className="text-center text-sm text-muted-foreground p-12">
          Belum ada aktivitas tercatat.
        </div>
      )}
      <div className="divide-y">
        {q.entries.map((e) => <AuditEntryRow key={e.id} entry={e} />)}
      </div>
      {q.hasMore && (
        <div className="mt-4 text-center">
          <Button variant="outline" onClick={() => q.loadMore()} disabled={q.isFetchingMore}>
            {q.isFetchingMore ? 'Memuat…' : 'Muat lebih banyak'}
          </Button>
        </div>
      )}
    </PageContainer>
  );
}
```

- [ ] **Step 2: My activity page**

`web/src/modules/sp3/audit/MyActivityPage.tsx`:

```tsx
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { ChevronLeft } from 'lucide-react';
import { useAuth } from '@/app/auth/AuthContext';
import { PageContainer } from '@/components/PageContainer';
import { Button } from '@/ui/button';
import { Skeleton } from '@/ui/skeleton';
import type { AuditListFilter } from '@/api/sp3-audit';
import { useAuditQuery } from './useAuditQuery';
import { AuditEntryRow } from './AuditEntryRow';
import { AuditFilterBar } from './AuditFilterBar';

export function MyActivityPage() {
  const { user } = useAuth();
  const myId = user?.id ?? 0;
  const [filter, setFilter] = useState<AuditListFilter>({
    actor_user_id: myId, limit: 50,
  });
  const q = useAuditQuery(filter);

  return (
    <PageContainer>
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b mb-4">
        <Link to="/sp3" className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
          <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
        </Link>
      </header>
      <h1 className="text-2xl font-semibold mb-4">Aktivitas Saya</h1>
      <div className="mb-6">
        <AuditFilterBar
          filter={filter}
          onChange={(next) => setFilter({ ...next, actor_user_id: myId })}
          showCategory
          showDateRange
        />
      </div>
      {q.isLoading && <div className="space-y-2">{Array.from({ length: 6 }).map((_, i) => <Skeleton key={i} className="h-12" />)}</div>}
      {q.isError && <div className="text-destructive">Gagal memuat aktivitas</div>}
      {!q.isLoading && q.entries.length === 0 && (
        <div className="text-center text-sm text-muted-foreground p-12">
          Belum ada aktivitas.
        </div>
      )}
      <div className="divide-y">
        {q.entries.map((e) => <AuditEntryRow key={e.id} entry={e} hideActor />)}
      </div>
      {q.hasMore && (
        <div className="mt-4 text-center">
          <Button variant="outline" onClick={() => q.loadMore()} disabled={q.isFetchingMore}>
            {q.isFetchingMore ? 'Memuat…' : 'Muat lebih banyak'}
          </Button>
        </div>
      )}
    </PageContainer>
  );
}
```

- [ ] **Step 3: Routes**

In `web/src/modules/sp3/index.tsx`:

```tsx
import { GlobalAuditPage } from './audit/GlobalAuditPage';
import { MyActivityPage } from './audit/MyActivityPage';
```

Add routes:

```tsx
<Route path="audit" element={<GlobalAuditPage />} />
<Route path="me/audit" element={<MyActivityPage />} />
```

- [ ] **Step 4: Sidebar conditional Global link + UserMenu activity link**

In `Sp3Sidebar.tsx`, add an "Audit Global" link near the "Workspace baru" button at the bottom — render only if user has `admin_sp3` in at least one workspace (best-effort: check the loaded `workspacesQuery.data` via a separate hook OR render unconditionally and let the page 403). For simplicity in this iteration:

```tsx
<div className="px-4 mt-2">
  <Button asChild variant="ghost" size="sm" className="w-full justify-start">
    <Link to="/sp3/audit">
      <ScrollText className="w-4 h-4 mr-2" /> Audit Global
    </Link>
  </Button>
</div>
```

(The server-side gate ensures only admin_sp3 / superuser see results. UI hiding can be tightened later.)

In `UserMenu.tsx` (sidebar bottom), add a "Aktivitas saya" item. Read `web/src/app/shell/UserMenu.tsx` first to match its DropdownMenuItem pattern, then add:

```tsx
<DropdownMenuItem onClick={() => nav('/sp3/me/audit')}>
  <Activity className="w-4 h-4 mr-2" /> Aktivitas saya
</DropdownMenuItem>
```

(Import `Activity` from lucide-react.)

- [ ] **Step 5: README section**

Append to `README.md` (insert after "Document templates (F12)" section, before "Comments — margin layout"):

```markdown
## Audit log (F14)

SP3 mencatat setiap aksi pengguna (CRUD dokumen, transisi workflow, perubahan keanggotaan/role workspace, komentar, ack, template) ke tabel `sp3_audit_log` — lengkap dengan IP, user agent, dan metadata `{old,new}` untuk perubahan kecil. Logging sync best-effort: gagal insert audit tidak akan mem-batalkan aksi user.

REST: `GET /api/v1/sp3/audit?workspace_id=&document_id=&actor_user_id=&action=&action_prefix=&from=&to=&cursor=&limit=`. Permission tiered berdasarkan kombinasi filter:

| Scope filter | Allowed if |
|---|---|
| `document_id` | caller member of doc's workspace |
| `workspace_id` only | caller has drafter/reviewer/approver/admin_sp3 in workspace |
| `actor_user_id == caller` only | always (own activity) |
| No scope (global) | superuser OR admin_sp3 somewhere (auto-narrows to caller's admin workspaces) |

4 UI surface:
- **Per-document timeline**: ikon `History` di doc chrome → side panel
- **Per-workspace audit**: sidebar workspace menu → "Audit" → `/sp3/workspaces/:id/audit`
- **Global admin**: sidebar bawah "Audit Global" → `/sp3/audit`
- **Aktivitas saya**: UserMenu → "Aktivitas saya" → `/sp3/me/audit`
```

- [ ] **Step 6: Typecheck + commit**

```powershell
cd web && npx tsc --noEmit -p .
```

```bash
git add web/src/modules/sp3/audit web/src/modules/sp3/index.tsx web/src/app/shell/Sp3Sidebar.tsx web/src/app/shell/UserMenu.tsx README.md
git commit -m "feat(sp3/audit): global + my-activity pages + sidebar entries + README"
```

---

## Spec coverage check

| Spec requirement | Task |
|---|---|
| `sp3_audit_log` table + 4 indexes | T1 |
| Model + repository + cursor pagination | T2 |
| Service w/ context capture + actor resolve + best-effort | T3 |
| Tiered permission gate (5 rules) | T4 |
| Document instrumentation (5 actions) | T5 |
| Workflow transition audit | T5 |
| Workspace + members + roles instrumentation | T6 |
| Comment instrumentation (7 actions) | T7 |
| Ack + template instrumentation | T8 |
| Frontend types + API client | T9 |
| Friendly description formatter + entry row + query hook | T10 |
| AuditFilterBar | T11 |
| Per-document timeline panel + History toggle | T12 |
| Per-workspace audit page + route + sidebar entry | T13 |
| Global admin + my-activity pages + sidebar/UserMenu entries + README | T14 |

All spec requirements have a task. Plan ready for execution.
