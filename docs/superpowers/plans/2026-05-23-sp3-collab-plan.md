# SP3 Collab — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Refactor SP3 document storage to Yjs CRDT op log + named snapshots, enable real-time multi-edit (max 5 concurrent editors per doc) via Hocuspocus sidecar, and gate visibility per role (user-biasa only sees approved versions).

**Architecture:** Hybrid persistence — Hocuspocus (Node container) appends Yjs updates to an INSERT-only Postgres table via a restricted role; Go backend writes named snapshots + metadata. Browser uses TipTap collab extensions + `@hocuspocus/provider`. User-biasa never connects WS; reads only via REST `/published*` endpoints.

**Tech Stack:** Go + chi, Postgres, Yjs CRDT, Hocuspocus 2.x (Node + TypeScript), TipTap 2.27 + collaboration extensions, React + Vite, Playwright.

**Spec:** `docs/superpowers/specs/2026-05-23-sp3-collab-design.md`

**Important spec adjustment:** Yjs materialization in Go uses **Hocuspocus internal HTTP endpoint** (`POST /internal/materialize/:docId`) instead of wazero+ywasm. Simpler, no WASM toolchain, Hocuspocus already has Yjs in-process. Spec Section 4 "Yjs di Go" updated retroactively. Spec Section 9 risk row for `wazero+ywasm` becomes "n/a — we took the fallback".

**Test paths convention** (matches existing repo, replaces spec's mention of `web/e2e/`):
- Go unit tests: `*_test.go` next to source
- Go integration tests: `*_int_test.go` with `//go:build integration` tag
- Playwright: `web/tests/*.spec.ts`
- Hocuspocus vitest: `collab/test/*.test.ts`

---

## File Structure

**New files (Go backend):**
- `internal/modules/sp3/migrations/0004_collab.up.sql`
- `internal/modules/sp3/migrations/0004_collab.down.sql`
- `internal/modules/sp3/document/collab_authz.go`
- `internal/modules/sp3/document/collab_authz_test.go`
- `internal/modules/sp3/document/collab_handler.go`
- `internal/modules/sp3/document/collab_int_test.go`
- `internal/modules/sp3/document/snapshot_int_test.go`
- `internal/modules/sp3/document/yjs_codec.go`
- `internal/modules/sp3/document/migrations_role_int_test.go`
- `internal/platform/httpserver/internal_token.go`

**Modified files (Go backend):**
- `internal/modules/sp3/migrations/` (existing 0003_document migration referenced for context only — not modified)
- `internal/modules/sp3/document/model.go`
- `internal/modules/sp3/document/repository.go`
- `internal/modules/sp3/document/service.go`
- `internal/modules/sp3/document/handler.go`
- `internal/modules/sp3/module.go`
- `cmd/migrate/main.go`
- `cmd/seed-e2e/main.go` (if exists; otherwise file noted in respective task)

**New files (Hocuspocus service):**
- `collab/package.json`
- `collab/tsconfig.json`
- `collab/Dockerfile`
- `collab/.gitignore`
- `collab/src/env.ts`
- `collab/src/auth.ts`
- `collab/src/persistence.ts`
- `collab/src/editorTracking.ts`
- `collab/src/materialize.ts`
- `collab/src/server.ts`
- `collab/test/auth.test.ts`
- `collab/test/persistence.test.ts`

**New files (frontend):**
- `web/src/modules/sp3/documents/editor/useCollabDoc.ts`
- `web/src/modules/sp3/documents/editor/PresencePeers.tsx`
- `web/src/modules/sp3/documents/editor/SnapshotMenu.tsx`
- `web/src/modules/sp3/documents/editor/PublishedView.tsx`

**Modified files (frontend):**
- `web/package.json`
- `web/vite.config.ts`
- `web/src/modules/sp3/documents/api/document.ts` (path verified in Task 30)
- `web/src/modules/sp3/documents/editor/extensions.ts`
- `web/src/modules/sp3/documents/editor/EditorChrome.tsx`
- `web/src/modules/sp3/documents/editor/SaveStatusPill.tsx`
- `web/src/modules/sp3/documents/DocumentPage.tsx` (path verified in Task 37)

**Top-level changes:**
- `.env.example`
- `Makefile`
- `docker-compose.yml`

**New E2E specs:** `web/tests/collab-{realtime,quota,viewer,published,snapshot,deny,recovery}.spec.ts`

---

## Phase 1 — Database Migration + Tooling

### Task 1: Migration 0004 up/down SQL

**Files:**
- Create: `internal/modules/sp3/migrations/0004_collab.up.sql`
- Create: `internal/modules/sp3/migrations/0004_collab.down.sql`

- [ ] **Step 1: Write `0004_collab.up.sql`**

```sql
BEGIN;

-- 1. Drop old revision model (replaced by op log + named snapshots)
DROP TABLE IF EXISTS sp3_document_revision;
DROP TYPE  IF EXISTS sp3_save_type;

-- 2. Wipe existing documents — no production data to preserve per spec decision
TRUNCATE TABLE sp3_document RESTART IDENTITY CASCADE;

-- 3. Reshape sp3_document for Yjs-backed content
ALTER TABLE sp3_document
  DROP COLUMN working_content_json,
  ADD COLUMN yjs_state_cache     BYTEA   NOT NULL DEFAULT '\x',
  ADD COLUMN yjs_cache_update_id BIGINT,
  ADD COLUMN active_editor_count SMALLINT NOT NULL DEFAULT 0
    CHECK (active_editor_count >= 0 AND active_editor_count <= 5);

-- 4. Yjs operation log (append-only, enforced via GRANT below)
CREATE TABLE sp3_document_yjs_update (
  id          BIGSERIAL PRIMARY KEY,
  document_id BIGINT      NOT NULL REFERENCES sp3_document(id) ON DELETE RESTRICT,
  user_id     BIGINT      NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  ts          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  update_data BYTEA       NOT NULL,
  byte_len    INTEGER     NOT NULL,
  client_id   BIGINT
);
CREATE INDEX idx_yjs_update_doc_ts ON sp3_document_yjs_update(document_id, ts);
CREATE INDEX idx_yjs_update_user   ON sp3_document_yjs_update(user_id, ts);

-- 5. Forward FK for cache pointer (only addable after op log table exists)
ALTER TABLE sp3_document
  ADD CONSTRAINT fk_yjs_cache_update
  FOREIGN KEY (yjs_cache_update_id) REFERENCES sp3_document_yjs_update(id);

-- 6. Named snapshot table (milestones with human-readable JSON)
CREATE TYPE sp3_snapshot_kind AS ENUM ('manual', 'transition', 'auto');

CREATE TABLE sp3_document_snapshot (
  id              BIGSERIAL PRIMARY KEY,
  document_id     BIGINT              NOT NULL REFERENCES sp3_document(id) ON DELETE RESTRICT,
  taken_by        BIGINT              NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  taken_at        TIMESTAMPTZ         NOT NULL DEFAULT NOW(),
  kind            sp3_snapshot_kind   NOT NULL,
  label           VARCHAR(255),
  workflow_status sp3_document_status NOT NULL,
  yjs_state       BYTEA               NOT NULL,
  content_json    JSONB               NOT NULL,
  last_update_id  BIGINT REFERENCES sp3_document_yjs_update(id)
);
CREATE INDEX idx_doc_snapshot_doc_ts
  ON sp3_document_snapshot(document_id, taken_at DESC);
CREATE INDEX idx_doc_snapshot_published
  ON sp3_document_snapshot(document_id, taken_at DESC)
  WHERE workflow_status = 'approved';

-- 7. Hocuspocus Postgres role — INSERT-only on op log, partial UPDATE on cache
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'sp3_collab_writer') THEN
    EXECUTE format('CREATE ROLE sp3_collab_writer LOGIN PASSWORD %L',
                   current_setting('app.collab_password'));
  END IF;
END$$;

REVOKE ALL ON sp3_document_yjs_update                FROM PUBLIC;
GRANT  INSERT, SELECT ON sp3_document_yjs_update     TO sp3_collab_writer;
GRANT  USAGE, SELECT ON SEQUENCE sp3_document_yjs_update_id_seq
                                                     TO sp3_collab_writer;

GRANT  SELECT ON sp3_document                        TO sp3_collab_writer;
GRANT  UPDATE (yjs_state_cache, yjs_cache_update_id)
       ON sp3_document                               TO sp3_collab_writer;

COMMIT;
```

- [ ] **Step 2: Write `0004_collab.down.sql`**

```sql
BEGIN;

-- 1. Drop the collab role and any ownership it holds
REASSIGN OWNED BY sp3_collab_writer TO dms;
DROP OWNED BY sp3_collab_writer;
DROP ROLE IF EXISTS sp3_collab_writer;

-- 2. Drop new tables (reverse FK direction)
DROP TABLE IF EXISTS sp3_document_snapshot;
DROP TYPE  IF EXISTS sp3_snapshot_kind;

ALTER TABLE sp3_document DROP CONSTRAINT IF EXISTS fk_yjs_cache_update;
DROP TABLE IF EXISTS sp3_document_yjs_update;

-- 3. Restore sp3_document to its 0003 shape
ALTER TABLE sp3_document
  DROP COLUMN IF EXISTS active_editor_count,
  DROP COLUMN IF EXISTS yjs_cache_update_id,
  DROP COLUMN IF EXISTS yjs_state_cache,
  ADD  COLUMN working_content_json JSONB NOT NULL DEFAULT '{}'::jsonb;

-- 4. Restore old revision model
CREATE TYPE sp3_save_type AS ENUM ('autosave', 'manual', 'transition');
CREATE TABLE sp3_document_revision (
  id              BIGSERIAL PRIMARY KEY,
  document_id     BIGINT NOT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  saved_by        BIGINT NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  saved_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  save_type       sp3_save_type NOT NULL,
  content_json    JSONB NOT NULL,
  workflow_status sp3_document_status NOT NULL
);
CREATE INDEX idx_sp3_document_revision_doc
  ON sp3_document_revision(document_id, saved_at DESC);

COMMIT;
```

- [ ] **Step 3: Manual sanity-check migration applies**

Run:
```bash
export COLLAB_PG_PASSWORD=test_collab_pw
docker compose up -d postgres
psql "postgres://dms:dms@localhost:5432/dms" -c "SET app.collab_password = '$COLLAB_PG_PASSWORD'"
# Note: the SET is per-session; the next task wires this into the migrate CLI.
# For now just verify SQL parses by running migrate up manually:
go run ./cmd/migrate up
```
Expected: migrate logs `migrations applied`. If error about `current_setting('app.collab_password')`, that confirms Task 2 is required.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/migrations/0004_collab.up.sql internal/modules/sp3/migrations/0004_collab.down.sql
git commit -m "feat(sp3/migration): 0004 collab schema — op log + snapshot + INSERT-only role"
```

---

### Task 2: Wire `app.collab_password` into migrate CLI

**Files:**
- Modify: `cmd/migrate/main.go`

- [ ] **Step 1: Read current migrate code to find the connection point**

Run: `cat cmd/migrate/main.go`
Identify where the `pgxpool` / `pgx.Connect` is opened. Find the spot AFTER connect, BEFORE running migrations.

- [ ] **Step 2: Inject SET LOCAL `app.collab_password` before applying migrations**

Add after the pool is opened (replace the migration apply call as needed):

```go
// internal/cmd/migrate/main.go — additions

// Right before running migrations: set a SESSION GUC the migration SQL reads via
// current_setting('app.collab_password'). Skip silently if not provided —
// migrations that don't reference it (0001-0003) will still apply.
if pw := os.Getenv("COLLAB_PG_PASSWORD"); pw != "" {
    conn, err := pool.Acquire(ctx)
    if err != nil {
        log.Fatalf("acquire conn: %v", err)
    }
    // Quote-safe via parameter is not supported for SET; use literal-safe escape.
    // pgx accepts $1 in SELECT set_config but SET requires literal. Use set_config:
    if _, err := conn.Exec(ctx, "SELECT set_config('app.collab_password', $1, false)", pw); err != nil {
        conn.Release()
        log.Fatalf("set app.collab_password: %v", err)
    }
    conn.Release()
}
```

- [ ] **Step 3: Run migrations down then up to verify**

```bash
export COLLAB_PG_PASSWORD=test_collab_pw
go run ./cmd/migrate down 1 2>&1 || true   # ignore if not implemented; manually drop instead
# Or simply re-run up against a fresh DB:
docker compose down -v
docker compose up -d postgres
sleep 3
go run ./cmd/migrate up
```
Expected: all migrations apply including 0004.

- [ ] **Step 4: Commit**

```bash
git add cmd/migrate/main.go
git commit -m "feat(cmd/migrate): inject COLLAB_PG_PASSWORD as session GUC for 0004"
```

---

### Task 3: Integration test — Postgres role permissions are enforced

**Files:**
- Create: `internal/modules/sp3/document/migrations_role_int_test.go`

- [ ] **Step 1: Write failing test**

```go
//go:build integration

package document_test

import (
    "context"
    "errors"
    "os"
    "testing"

    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgxpool"
)

func TestMigration0004_CollabRoleIsInsertOnlyOnOpLog(t *testing.T) {
    ctx := context.Background()
    pw := os.Getenv("COLLAB_PG_PASSWORD")
    if pw == "" {
        t.Skip("COLLAB_PG_PASSWORD not set — run with env var present")
    }

    // Connect as the restricted role
    collabURL := "postgres://sp3_collab_writer:" + pw + "@localhost:5432/dms?sslmode=disable"
    pool, err := pgxpool.New(ctx, collabURL)
    if err != nil { t.Fatalf("connect collab role: %v", err) }
    defer pool.Close()

    // INSERT should succeed
    _, err = pool.Exec(ctx, `
        INSERT INTO sp3_document_yjs_update (document_id, user_id, update_data, byte_len)
        VALUES (1, 1, '\x00'::bytea, 1)`)
    if err == nil {
        // Cleanup the test row immediately via dms role (we can't DELETE as collab)
        dmsPool, _ := pgxpool.New(ctx, "postgres://dms:dms@localhost:5432/dms?sslmode=disable")
        defer dmsPool.Close()
        _, _ = dmsPool.Exec(ctx, `DELETE FROM sp3_document_yjs_update WHERE byte_len = 1`)
    } else {
        // INSERT may fail only on FK (1 not a real doc/user) — that's fine. Permission errors are not.
        if isPermissionDenied(err) { t.Fatalf("INSERT denied for collab role: %v", err) }
    }

    // UPDATE must fail with permission_denied
    _, err = pool.Exec(ctx, `UPDATE sp3_document_yjs_update SET update_data = '\xff'::bytea WHERE id = 1`)
    if err == nil || !isPermissionDenied(err) {
        t.Fatalf("UPDATE should be denied; got: %v", err)
    }

    // DELETE must fail with permission_denied
    _, err = pool.Exec(ctx, `DELETE FROM sp3_document_yjs_update WHERE id = 1`)
    if err == nil || !isPermissionDenied(err) {
        t.Fatalf("DELETE should be denied; got: %v", err)
    }
}

func isPermissionDenied(err error) bool {
    var pgErr *pgx.PgError
    if errors.As(err, &pgErr) { return pgErr.Code == "42501" }
    // Fallback: pgx may wrap differently; substring check is fine for a test.
    return err != nil && (containsAny(err.Error(), "permission denied", "42501"))
}

func containsAny(s string, subs ...string) bool {
    for _, sub := range subs {
        if len(sub) <= len(s) {
            for i := 0; i+len(sub) <= len(s); i++ {
                if s[i:i+len(sub)] == sub { return true }
            }
        }
    }
    return false
}
```

- [ ] **Step 2: Run test, verify it passes (migration already applied via Task 2)**

Run:
```bash
export COLLAB_PG_PASSWORD=test_collab_pw
go test -tags=integration -run TestMigration0004_CollabRoleIsInsertOnlyOnOpLog -v ./internal/modules/sp3/document/...
```
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add internal/modules/sp3/document/migrations_role_int_test.go
git commit -m "test(sp3): collab role denies UPDATE/DELETE on yjs_update table"
```

---

### Task 4: Env example + Makefile updates

**Files:**
- Modify: `.env.example`
- Modify: `Makefile`

- [ ] **Step 1: Append to `.env.example`**

```bash
# Hocuspocus collab service
COLLAB_PG_PASSWORD=change_me_hex16
COLLAB_INTERNAL_TOKEN=change_me_hex32
```

- [ ] **Step 2: Add `collab-up` and `collab-build` targets to `Makefile`**

Append to the end of the existing Makefile (preserve existing `.PHONY` declarations):

```makefile
.PHONY: collab-build collab-up collab-down dev-collab

collab-build:
	docker compose build collab

collab-up: db-up
	docker compose up -d collab

collab-down:
	docker compose stop collab

# Like `dev` but also brings up the collab service so editor pages can connect.
dev-collab: db-up collab-up
	go run ./cmd/server
```

- [ ] **Step 3: Commit**

```bash
git add .env.example Makefile
git commit -m "chore(env,make): collab env vars + make targets"
```

---

## Phase 2 — Go: Authorization + Internal Endpoints

### Task 5: `decideMode` permission logic (pure function, table-driven test)

**Files:**
- Create: `internal/modules/sp3/document/collab_authz.go`
- Create: `internal/modules/sp3/document/collab_authz_test.go`

- [ ] **Step 1: Write failing test**

```go
package document

import "testing"

func TestDecideMode(t *testing.T) {
    cases := []struct {
        name         string
        roles        []string
        editorCount  int
        wantMode     string
        wantAllow    bool
    }{
        {"admin under quota", []string{"admin_sp3"}, 2, "editor", true},
        {"drafter under quota", []string{"drafter"}, 4, "editor", true},
        {"drafter at quota", []string{"drafter"}, 5, "viewer", true},
        {"drafter over quota (defensive)", []string{"drafter"}, 6, "viewer", true},
        {"reviewer always viewer", []string{"reviewer"}, 0, "viewer", true},
        {"approver always viewer", []string{"approver"}, 5, "viewer", true},
        {"user-biasa denied", []string{"user"}, 0, "", false},
        {"empty roles denied (non-member)", []string{}, 0, "", false},
        {"multi-role takes write precedence", []string{"reviewer", "drafter"}, 1, "editor", true},
    }
    for _, c := range cases {
        t.Run(c.name, func(t *testing.T) {
            mode, allow := decideMode(c.roles, c.editorCount)
            if mode != c.wantMode || allow != c.wantAllow {
                t.Errorf("decideMode(%v,%d) = (%q,%v), want (%q,%v)",
                    c.roles, c.editorCount, mode, allow, c.wantMode, c.wantAllow)
            }
        })
    }
}
```

- [ ] **Step 2: Run test, expect compile error**

Run: `go test ./internal/modules/sp3/document/...`
Expected: FAIL with "undefined: decideMode".

- [ ] **Step 3: Implement `collab_authz.go`**

```go
package document

// MaxConcurrentEditors caps simultaneous edit-mode connections per document.
// Schema CHECK on sp3_document.active_editor_count mirrors this value (0..5).
// Bumping requires migration to relax the CHECK.
const MaxConcurrentEditors = 5

// writeRoles can edit (subject to quota). Same set as existing svc writeRoles
// — copied here to avoid coupling collab logic to the service's role tables.
var collabWriteRoles = map[string]bool{"drafter": true, "admin_sp3": true}

// liveViewerRoles can connect read-only to see edits in real-time.
var collabLiveViewerRoles = map[string]bool{"reviewer": true, "approver": true}

// decideMode chooses the WS connection mode based on the user's effective
// roles in the workspace and the current editor headcount.
//
// Returns (mode, allowConnect). Mode is "editor" or "viewer" when allowed.
// User-biasa (role "user" only) and non-members are denied entirely — they
// must read via REST /published* endpoints instead.
func decideMode(roles []string, currentEditorCount int) (mode string, allowConnect bool) {
    if anyMatch(roles, collabWriteRoles) {
        if currentEditorCount >= MaxConcurrentEditors {
            return "viewer", true
        }
        return "editor", true
    }
    if anyMatch(roles, collabLiveViewerRoles) {
        return "viewer", true
    }
    return "", false
}

func anyMatch(roles []string, allowed map[string]bool) bool {
    for _, r := range roles {
        if allowed[r] {
            return true
        }
    }
    return false
}
```

- [ ] **Step 4: Run test, expect PASS**

Run: `go test -run TestDecideMode -v ./internal/modules/sp3/document/...`
Expected: PASS, all 9 cases pass.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/sp3/document/collab_authz.go internal/modules/sp3/document/collab_authz_test.go
git commit -m "feat(sp3/document): decideMode for collab connection mode"
```

---

### Task 6: Repository — atomic Increment/DecrementEditorCount

**Files:**
- Modify: `internal/modules/sp3/document/repository.go`

- [ ] **Step 1: Add the two methods after the existing `Get` method**

Find `func (r *Repository) Get(` in `repository.go`, then add directly below it:

```go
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
```

- [ ] **Step 2: Write integration test**

Create section in new file `internal/modules/sp3/document/collab_int_test.go`:

```go
//go:build integration

package document_test

import (
    "context"
    "sync"
    "testing"

    "dms-2/internal/modules/sp3/document"
)

// Tests rely on a helper setupTestDoc that creates an empty document and
// returns its ID. Reuse the pattern from existing workspace integration tests.

func TestTryIncrementEditorCount_Race(t *testing.T) {
    ctx := context.Background()
    repo, docID, cleanup := setupTestDoc(t)
    defer cleanup()

    var wg sync.WaitGroup
    successes := make(chan bool, 10)
    for i := 0; i < 10; i++ {
        wg.Add(1)
        go func() {
            defer wg.Done()
            _, ok, err := repo.TryIncrementEditorCount(ctx, docID)
            if err != nil { t.Errorf("incr: %v", err); return }
            successes <- ok
        }()
    }
    wg.Wait()
    close(successes)

    got := 0
    for s := range successes { if s { got++ } }
    if got != document.MaxConcurrentEditors {
        t.Errorf("want %d successful increments, got %d", document.MaxConcurrentEditors, got)
    }
}

// setupTestDoc placeholder — replace with the project's actual test fixture
// helper. Stubbed here for plan clarity; copy the workspace integration test's
// equivalent pattern.
func setupTestDoc(t *testing.T) (*document.Repository, int64, func()) {
    t.Helper()
    // TODO at implementation time: build using the same pgxpool helper
    // as internal/modules/sp3/workspace/repository_int_test.go uses.
    t.Skip("implement setupTestDoc using existing workspace integration test pattern")
    return nil, 0, func(){}
}
```

> The implementer should look at `internal/modules/sp3/workspace/repository_int_test.go` for the exact fixture pattern (database connection helper, workspace + user setup, cleanup) and adapt it for documents.

- [ ] **Step 3: Run integration test**

Run: `go test -tags=integration -run TestTryIncrementEditorCount_Race -v ./internal/modules/sp3/document/...`
Expected: PASS — exactly 5 successful increments out of 10 concurrent attempts.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/document/repository.go internal/modules/sp3/document/collab_int_test.go
git commit -m "feat(sp3/document): atomic editor count repository methods"
```

---

### Task 7: Internal token + IP allowlist middleware

**Files:**
- Create: `internal/platform/httpserver/internal_token.go`

- [ ] **Step 1: Implement the middleware**

```go
package httpserver

import (
    "net"
    "net/http"
    "os"
    "strings"
)

// InternalTokenMiddleware blocks requests that don't carry the shared secret
// (env: COLLAB_INTERNAL_TOKEN) AND don't originate from a trusted internal
// network. Either constant-time token match OR allowlisted source IP is
// required — both layers serve different threat models.
func InternalTokenMiddleware(next http.Handler) http.Handler {
    expected := os.Getenv("COLLAB_INTERNAL_TOKEN")
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if expected == "" {
            http.Error(w, "internal endpoint not configured", http.StatusServiceUnavailable)
            return
        }
        if !constantTimeEqual(r.Header.Get("X-Internal-Token"), expected) {
            http.Error(w, "forbidden", http.StatusForbidden)
            return
        }
        if !isInternalSource(r) {
            http.Error(w, "forbidden source", http.StatusForbidden)
            return
        }
        next.ServeHTTP(w, r)
    })
}

// constantTimeEqual avoids leaking length via short-circuit comparison.
func constantTimeEqual(a, b string) bool {
    if len(a) != len(b) { return false }
    var v byte
    for i := 0; i < len(a); i++ { v |= a[i] ^ b[i] }
    return v == 0
}

// isInternalSource returns true if the request originated from loopback or
// a private RFC1918 network (Docker bridge typically 172.16.0.0/12).
func isInternalSource(r *http.Request) bool {
    host := r.RemoteAddr
    if i := strings.LastIndex(host, ":"); i >= 0 { host = host[:i] }
    host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
    ip := net.ParseIP(host)
    if ip == nil { return false }
    if ip.IsLoopback() { return true }
    privates := []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}
    for _, cidr := range privates {
        _, n, _ := net.ParseCIDR(cidr)
        if n.Contains(ip) { return true }
    }
    return false
}
```

- [ ] **Step 2: Write quick unit test**

Create `internal/platform/httpserver/internal_token_test.go`:

```go
package httpserver

import (
    "net/http"
    "net/http/httptest"
    "os"
    "testing"
)

func TestInternalTokenMiddleware(t *testing.T) {
    os.Setenv("COLLAB_INTERNAL_TOKEN", "secret")
    defer os.Unsetenv("COLLAB_INTERNAL_TOKEN")

    h := InternalTokenMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
    }))

    cases := []struct {
        name       string
        token      string
        remoteAddr string
        wantStatus int
    }{
        {"valid token from loopback", "secret", "127.0.0.1:55555", 200},
        {"valid token from docker net", "secret", "172.20.0.5:55555", 200},
        {"bad token", "wrong", "127.0.0.1:55555", 403},
        {"empty token", "", "127.0.0.1:55555", 403},
        {"valid token from public IP", "secret", "8.8.8.8:55555", 403},
    }
    for _, c := range cases {
        t.Run(c.name, func(t *testing.T) {
            req := httptest.NewRequest("POST", "/", nil)
            req.Header.Set("X-Internal-Token", c.token)
            req.RemoteAddr = c.remoteAddr
            rr := httptest.NewRecorder()
            h.ServeHTTP(rr, req)
            if rr.Code != c.wantStatus {
                t.Errorf("status = %d, want %d", rr.Code, c.wantStatus)
            }
        })
    }
}
```

- [ ] **Step 3: Run test**

Run: `go test -run TestInternalTokenMiddleware -v ./internal/platform/httpserver/...`
Expected: PASS, 5 sub-cases.

- [ ] **Step 4: Commit**

```bash
git add internal/platform/httpserver/internal_token.go internal/platform/httpserver/internal_token_test.go
git commit -m "feat(httpserver): internal-token middleware with IP allowlist"
```

---

### Task 8: Collab handler — verify, release, heartbeat endpoints

**Files:**
- Create: `internal/modules/sp3/document/collab_handler.go`
- Modify: `internal/modules/sp3/document/service.go` (add `VerifyCollabConnection` etc. or expose helpers — see below)

- [ ] **Step 1: Add service-level helpers**

Append to `internal/modules/sp3/document/service.go`:

```go
// CollabVerification is the data returned to Hocuspocus after a session +
// permission check has succeeded (or been bumped from editor → viewer).
type CollabVerification struct {
    UserID      int64  `json:"user_id"`
    Mode        string `json:"mode"`         // "editor" | "viewer"
    DisplayName string `json:"display_name"`
    Color       string `json:"color"`        // hex like "#7c3aed"
}

// VerifyCollabConnection runs Hocuspocus's session+permission verification
// flow. Returns the verification payload OR a typed error mapped by the
// handler to HTTP status (401/403/409).
func (s *Service) VerifyCollabConnection(ctx context.Context, docID, userID int64, displayName string) (*CollabVerification, error) {
    doc, err := s.repo.Get(ctx, docID)
    if err != nil { return nil, err }

    rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
    if err != nil { return nil, err }

    // Read current editor count for decision.
    current, err := s.repo.GetEditorCount(ctx, docID)
    if err != nil { return nil, err }

    mode, allow := decideMode(rr.Roles, current)
    if !allow { return nil, ErrForbidden }

    if mode == "editor" {
        // Atomic check-and-increment under SELECT FOR UPDATE.
        _, ok, err := s.repo.TryIncrementEditorCount(ctx, docID)
        if err != nil { return nil, err }
        if !ok {
            // Race: someone took the last slot between GetEditorCount and increment.
            // Re-decide as viewer.
            mode = "viewer"
        }
    }

    return &CollabVerification{
        UserID:      userID,
        Mode:        mode,
        DisplayName: displayName,
        Color:       pickColor(userID),
    }, nil
}

// ReleaseCollabEditor decrements the editor count for the document.
// Idempotent — no error if count is already zero.
func (s *Service) ReleaseCollabEditor(ctx context.Context, docID int64) error {
    return s.repo.DecrementEditorCount(ctx, docID)
}

// ReconcileEditorCounts is called by the periodic heartbeat from Hocuspocus
// with the authoritative list of active editor sessions per document.
// Any document with stale counts (e.g. Hocuspocus restarted) is reset.
func (s *Service) ReconcileEditorCounts(ctx context.Context, counts map[int64]int) error {
    for docID, count := range counts {
        if err := s.repo.ResetEditorCount(ctx, docID, count); err != nil {
            return err
        }
    }
    return nil
}

// pickColor returns a deterministic hex color from a small palette indexed
// by userID. Stable across sessions for the same user — predictable cursor color.
func pickColor(userID int64) string {
    palette := []string{
        "#7c3aed", "#0ea5e9", "#22c55e", "#f59e0b", "#ef4444",
        "#ec4899", "#14b8a6", "#8b5cf6", "#f97316", "#06b6d4",
    }
    if userID < 0 { userID = -userID }
    return palette[int(userID)%len(palette)]
}
```

Also add the missing `GetEditorCount` to `repository.go`:

```go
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
```

- [ ] **Step 2: Implement the HTTP handler**

Create `internal/modules/sp3/document/collab_handler.go`:

```go
package document

import (
    "encoding/json"
    "errors"
    "net/http"

    "github.com/go-chi/chi/v5"

    "dms-2/internal/modules/core/auth"
    "dms-2/internal/modules/core/session"
    "dms-2/internal/shared/apierror"
)

// CollabHandler exposes the internal endpoints called by the Hocuspocus
// service. Mounted under /api/_internal/collab/* and protected by
// InternalTokenMiddleware (token + IP allowlist) at the router level.
type CollabHandler struct {
    svc      *Service
    sessions session.Validator  // resolves cookie → user_id; see core/session
}

// session.Validator is a small interface this handler depends on. Use the
// existing concrete type from internal/modules/core/session — if its name
// differs in code, adjust the import.
type sessionValidator interface {
    UserIDFromCookie(ctx context.Context, cookieValue string) (int64, error)
    DisplayName(ctx context.Context, userID int64) (string, error)
}

func NewCollabHandler(svc *Service, sessions sessionValidator) *CollabHandler {
    return &CollabHandler{svc: svc, sessions: sessions}
}

func (h *CollabHandler) Mount(r chi.Router) {
    r.Post("/verify", h.verify)
    r.Post("/release", h.release)
    r.Post("/heartbeat", h.heartbeat)
}

type verifyRequest struct {
    DocID    int64  `json:"doc_id"`
    Cookie   string `json:"cookie"`     // session cookie value passed by Hocuspocus
    ClientID int64  `json:"client_id"`
}

func (h *CollabHandler) verify(w http.ResponseWriter, r *http.Request) {
    var in verifyRequest
    if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
        apierror.Write(w, r, apierror.BadRequest("invalid json")); return
    }
    userID, err := h.sessions.UserIDFromCookie(r.Context(), in.Cookie)
    if err != nil {
        apierror.Write(w, r, apierror.Unauthenticated()); return
    }
    name, _ := h.sessions.DisplayName(r.Context(), userID)
    out, err := h.svc.VerifyCollabConnection(r.Context(), in.DocID, userID, name)
    switch {
    case errors.Is(err, ErrNotFound):
        apierror.Write(w, r, apierror.NotFound("document"))
    case errors.Is(err, ErrForbidden):
        apierror.Write(w, r, apierror.Forbidden("not allowed"))
    case err != nil:
        apierror.Write(w, r, err)
    default:
        writeOK(w, http.StatusOK, out)
    }
}

type releaseRequest struct {
    DocID  int64 `json:"doc_id"`
    UserID int64 `json:"user_id"`     // for audit logging; not used to look up
}

func (h *CollabHandler) release(w http.ResponseWriter, r *http.Request) {
    var in releaseRequest
    if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
        apierror.Write(w, r, apierror.BadRequest("invalid json")); return
    }
    if err := h.svc.ReleaseCollabEditor(r.Context(), in.DocID); err != nil {
        apierror.Write(w, r, err); return
    }
    w.WriteHeader(http.StatusNoContent)
}

type heartbeatRequest struct {
    Counts map[int64]int `json:"counts"`   // doc_id → current active editor count
}

func (h *CollabHandler) heartbeat(w http.ResponseWriter, r *http.Request) {
    var in heartbeatRequest
    if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
        apierror.Write(w, r, apierror.BadRequest("invalid json")); return
    }
    if err := h.svc.ReconcileEditorCounts(r.Context(), in.Counts); err != nil {
        apierror.Write(w, r, err); return
    }
    w.WriteHeader(http.StatusNoContent)
}

// NOTE: implementer should check internal/modules/core/auth and core/session
// for the actual interface used to validate cookies. If a fitting one does
// not exist, expose a tiny `func ValidateCookie(ctx, raw) (userID int64, err error)`
// in the session package — small new helper, not a refactor.
```

- [ ] **Step 3: Build to verify compile**

Run: `go build ./internal/modules/sp3/document/...`
Expected: compile success. If it fails due to the `sessionValidator` interface placeholder, follow the NOTE in the source — wire to whatever the existing session package exposes.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/document/collab_handler.go internal/modules/sp3/document/service.go internal/modules/sp3/document/repository.go
git commit -m "feat(sp3/document): collab service + internal HTTP handler"
```

---

### Task 9: Mount internal collab routes in module.go

**Files:**
- Modify: `internal/modules/sp3/module.go`

- [ ] **Step 1: Locate the existing route mount block**

Run: `grep -n 'document\|workspace\|Mount' internal/modules/sp3/module.go`
Find where the public `/api/sp3/...` routes are registered.

- [ ] **Step 2: Add the internal route block**

Add inside the same `Routes()`-style method, in a separate sub-router:

```go
// Internal endpoints used by the Hocuspocus sidecar. Protected at the router
// level (token + IP allowlist). NOT registered under /api/sp3 to make the
// distinction explicit and to keep middleware boundaries clean.
r.Route("/api/_internal/collab", func(internal chi.Router) {
    internal.Use(httpserver.InternalTokenMiddleware)
    document.NewCollabHandler(docService, sessionValidatorImpl).Mount(internal)
})
```

> The implementer needs to wire `sessionValidatorImpl` to whichever concrete session validator the core module already exposes. If the import path is unclear, search: `grep -rn "UserIDFromCookie\|UserIDFromContext" internal/modules/core/`.

- [ ] **Step 3: Build the whole project**

Run: `go build ./...`
Expected: success.

- [ ] **Step 4: Manual smoke — server starts**

Run: `make dev` in one terminal. Verify log shows `http: listening addr=:8080`. Ctrl-C to stop.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/sp3/module.go
git commit -m "feat(sp3/module): mount internal collab routes with token middleware"
```

---

## Phase 3 — Go: Document Model Refactor (Retire Revisions, Add Snapshots)

### Task 10: Update model.go — drop Revision types, add Snapshot types

**Files:**
- Modify: `internal/modules/sp3/document/model.go`

- [ ] **Step 1: Read current model.go**

Run: `cat internal/modules/sp3/document/model.go` — note the current `Revision`, `RevisionSummary`, `UpdateInput.SaveType` fields.

- [ ] **Step 2: Replace those types**

Remove `Revision`, `RevisionSummary` types and the `SaveType` / `Content` fields from `UpdateInput`. Add:

```go
// DocumentLoad is the response payload for /document/{id}/load — metadata
// plus the Yjs state needed to bootstrap the editor without waiting for WS.
type DocumentLoad struct {
    Document *Document `json:"document"`
    YjsState []byte    `json:"yjs_state"`   // marshals to base64 via Go's default
}

// Snapshot is a stored milestone version of a document, with both binary
// Yjs state (for resume/restore) and materialized TipTap JSON (for audit
// and rendering without a Yjs runtime).
type Snapshot struct {
    ID             int64           `json:"id"`
    DocumentID     int64           `json:"document_id"`
    TakenBy        int64           `json:"taken_by"`
    TakenAt        time.Time       `json:"taken_at"`
    Kind           string          `json:"kind"`              // manual | transition | auto
    Label          *string         `json:"label,omitempty"`
    WorkflowStatus string          `json:"workflow_status"`
    YjsState       []byte          `json:"yjs_state,omitempty"`
    ContentJSON    json.RawMessage `json:"content_json"`
    LastUpdateID   *int64          `json:"last_update_id,omitempty"`
}

// SnapshotSummary is the lighter row returned by list endpoints — no payload.
type SnapshotSummary struct {
    ID             int64     `json:"id"`
    TakenBy        int64     `json:"taken_by"`
    TakenAt        time.Time `json:"taken_at"`
    Kind           string    `json:"kind"`
    Label          *string   `json:"label,omitempty"`
    WorkflowStatus string    `json:"workflow_status"`
}

// CreateSnapshotInput is what the snapshot endpoint accepts. Kind defaults
// to "manual" if empty.
type CreateSnapshotInput struct {
    Label *string `json:"label" validate:"omitempty,max=255"`
    Kind  string  `json:"kind"  validate:"omitempty,oneof=manual transition auto"`
}

// UpdateInput now only carries metadata that's owned by the REST layer.
// Content is owned by Hocuspocus.
type UpdateInput struct {
    Title *string `json:"title" validate:"omitempty,min=1,max=500"`
}
```

Keep `Document` and its existing fields, but remove the `WorkingContentJSON` field — replaced by `YjsStateCache` (binary):

```go
type Document struct {
    ID                 int64     `json:"id"`
    WorkspaceID        int64     `json:"workspace_id"`
    Title              string    `json:"title"`
    Type               string    `json:"type"`
    DocumentNumber     *string   `json:"document_number,omitempty"`
    Status             string    `json:"status"`
    YjsStateCache      []byte    `json:"-"`                            // never sent in REST list response
    YjsCacheUpdateID   *int64    `json:"-"`
    ActiveEditorCount  int       `json:"active_editor_count"`
    CreatedAt          time.Time `json:"created_at"`
    CreatedBy          *int64    `json:"created_by,omitempty"`
    UpdatedAt          time.Time `json:"updated_at"`
    UpdatedBy          *int64    `json:"updated_by,omitempty"`
}
```

- [ ] **Step 3: Build, expect compile errors in repository.go and service.go**

Run: `go build ./internal/modules/sp3/document/...`
Expected: errors referencing the removed types — these will be fixed in the next tasks.

- [ ] **Step 4: Commit (broken state — explicit chain to next task)**

```bash
git add internal/modules/sp3/document/model.go
git commit -m "refactor(sp3/document): replace Revision types with Snapshot + DocumentLoad (broken: repo/svc updates follow)"
```

> Acceptable broken commit because the next 2 tasks restore green build within the same plan execution.

---

### Task 11: Repository — replace revision methods with snapshot/state methods

**Files:**
- Modify: `internal/modules/sp3/document/repository.go`

- [ ] **Step 1: Delete the old methods**

Remove these methods from `repository.go`:
- `UpdateContent`
- `ListRevisions`
- `GetRevision`

Also delete the import `"encoding/json"` IF no remaining method uses `json.RawMessage` (likely it stays — used by Snapshot).

- [ ] **Step 2: Add `LoadStateWithReplay`**

```go
// LoadStateWithReplay returns the Yjs state for a document by concatenating
// the cached state binary with every op-log update written after the cache
// pointer. Returns (state, lastUpdateID, error). lastUpdateID is the highest
// ID seen — pass it back as yjs_cache_update_id when refreshing the cache.
func (r *Repository) LoadStateWithReplay(ctx context.Context, docID int64) ([]byte, *int64, error) {
    var cache []byte
    var cachePtr sql.NullInt64
    err := r.db.QueryRow(ctx,
        `SELECT yjs_state_cache, yjs_cache_update_id FROM sp3_document WHERE id = $1`,
        docID).Scan(&cache, &cachePtr)
    if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
        return nil, nil, ErrNotFound
    }
    if err != nil { return nil, nil, fmt.Errorf("read state cache: %w", err) }

    // Build a single response payload: cache bytes followed by raw updates
    // concatenated in order. Yjs's Y.applyUpdate is incremental, so the
    // client/server can call it once per update — we just send the bytes
    // back as separate fields. For now we return a *concat-on-server-side*
    // serialization: format = [varint cacheLen][cache bytes][varint upd1Len][upd1]...
    //
    // Simpler approach used here: return a JSON list of base64 chunks.
    // The /load handler wraps this with the document metadata. Keep the
    // repository function as []byte by encoding inline below.
    rows, err := r.db.Query(ctx,
        `SELECT id, update_data FROM sp3_document_yjs_update
         WHERE document_id = $1 AND ($2::bigint IS NULL OR id > $2)
         ORDER BY id ASC`,
        docID, cachePtr)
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

    // Concatenate into a single Yjs-equivalent buffer using Y.mergeUpdates
    // semantics: Yjs accepts the chunks as a sequence; for the wire format
    // we keep them concatenated since Y.applyUpdate is associative and the
    // client/server applies them one at a time as it loads.
    buf := concatBytes(chunks)
    var lastPtr *int64
    if lastID != 0 { lastPtr = &lastID }
    return buf, lastPtr, nil
}

func concatBytes(parts [][]byte) []byte {
    total := 0
    for _, p := range parts { total += len(p) }
    out := make([]byte, 0, total)
    for _, p := range parts { out = append(out, p...) }
    return out
}
```

> **Implementer note**: Yjs accepts merged updates via `Y.applyUpdate` repeatedly. The concatenation here is a simplification: in practice you may prefer to send the array of chunks to the client and apply them in order. Adjust the handler in Task 14 to choose either representation; tests will validate either way.

- [ ] **Step 3: Add snapshot CRUD methods**

Append to `repository.go`:

```go
// SnapshotInput is the data needed to persist a new snapshot. yjs_state and
// content_json should already be materialized by the service before insert.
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
        FROM sp3_document_snapshot
        WHERE document_id = $1
        ORDER BY taken_at DESC
        LIMIT $2`, docID, limit)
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

// ListPublishedSnapshots returns only snapshots with workflow_status='approved'.
// Used by the user-biasa REST endpoints.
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

// GetLatestPublishedSnapshot returns the most recent approved snapshot,
// or ErrNotFound if the document has never been approved.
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
```

- [ ] **Step 4: Update existing `Get`, `Create`, `ListForWorkspace` to use new columns**

Find the SELECT lists in those methods, replace `working_content_json` with `yjs_state_cache, yjs_cache_update_id, active_editor_count`. Update the corresponding `Scan` calls.

- [ ] **Step 5: Build to verify**

Run: `go build ./internal/modules/sp3/document/...`
Expected: success.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/sp3/document/repository.go
git commit -m "feat(sp3/document): repository snapshot CRUD + LoadStateWithReplay"
```

---

### Task 12: Service — remove content updates, add snapshot/published methods

**Files:**
- Modify: `internal/modules/sp3/document/service.go`

- [ ] **Step 1: Delete old methods**

Remove from service:
- The content branch in `Update()` (`if in.Content != nil { ... }`) — keep only the title branch.
- `ListRevisions(ctx, docID, userID, limit)`
- `GetRevision(ctx, revisionID, userID)`

- [ ] **Step 2: Add load + snapshot methods**

Append to `service.go`:

```go
// GetForLoad returns metadata + the Yjs state needed to bootstrap the editor.
// Permission: any readRoles member. user-biasa is filtered out earlier by
// readRoles (existing logic) — they hit /published* instead.
func (s *Service) GetForLoad(ctx context.Context, docID, userID int64) (*DocumentLoad, error) {
    doc, err := s.repo.Get(ctx, docID)
    if err != nil { return nil, err }
    if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
        return nil, err
    }
    state, _, err := s.repo.LoadStateWithReplay(ctx, docID)
    if err != nil { return nil, err }
    return &DocumentLoad{Document: doc, YjsState: state}, nil
}

// CreateSnapshot materializes the current Yjs state via the materializer,
// then persists a new snapshot row. Caller decides Kind (manual / transition).
func (s *Service) CreateSnapshot(ctx context.Context, docID, userID int64, in CreateSnapshotInput) (*Snapshot, error) {
    if in.Kind == "" { in.Kind = "manual" }
    if err := s.validate.Struct(&in); err != nil {
        return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
    }
    doc, err := s.repo.Get(ctx, docID)
    if err != nil { return nil, err }
    if err := s.requireRoles(ctx, doc.WorkspaceID, userID, writeRoles); err != nil {
        return nil, err
    }
    state, lastUpdateID, err := s.repo.LoadStateWithReplay(ctx, docID)
    if err != nil { return nil, err }

    contentJSON, err := s.codec.MaterializeToTipTapJSON(ctx, docID, state)
    if err != nil { return nil, fmt.Errorf("materialize: %w", err) }

    return s.repo.CreateSnapshot(ctx, SnapshotInput{
        DocumentID: docID, TakenBy: userID, Kind: in.Kind, Label: in.Label,
        WorkflowStatus: doc.Status, YjsState: state, ContentJSON: contentJSON,
        LastUpdateID: lastUpdateID,
    })
}

func (s *Service) ListSnapshots(ctx context.Context, docID, userID int64, limit int) ([]SnapshotSummary, error) {
    doc, err := s.repo.Get(ctx, docID)
    if err != nil { return nil, err }
    if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
        return nil, err
    }
    return s.repo.ListSnapshots(ctx, docID, limit)
}

func (s *Service) GetSnapshot(ctx context.Context, snapshotID, userID int64) (*Snapshot, error) {
    sn, err := s.repo.GetSnapshot(ctx, snapshotID)
    if err != nil { return nil, err }
    doc, err := s.repo.Get(ctx, sn.DocumentID)
    if err != nil { return nil, err }
    if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
        return nil, err
    }
    return sn, nil
}

// RestoreFromSnapshot creates a NEW snapshot that captures the restored
// state as a fresh milestone. It does NOT rewrite history. The frontend
// then re-loads the document and Hocuspocus applies the restored state as
// a new Yjs update authored by the restoring user.
//
// Returns the snapshot that records the restore action — frontend can use
// the new yjs_state to seed the editor on next load.
func (s *Service) RestoreFromSnapshot(ctx context.Context, snapshotID, userID int64) (*Snapshot, error) {
    sn, err := s.repo.GetSnapshot(ctx, snapshotID)
    if err != nil { return nil, err }
    doc, err := s.repo.Get(ctx, sn.DocumentID)
    if err != nil { return nil, err }
    if err := s.requireRoles(ctx, doc.WorkspaceID, userID, writeRoles); err != nil {
        return nil, err
    }
    label := "Restore dari snapshot #" + i64ToString(sn.ID)
    return s.repo.CreateSnapshot(ctx, SnapshotInput{
        DocumentID:     doc.ID,
        TakenBy:        userID,
        Kind:           "manual",
        Label:          &label,
        WorkflowStatus: doc.Status,
        YjsState:       sn.YjsState,
        ContentJSON:    sn.ContentJSON,
        LastUpdateID:   nil,
    })
    // NOTE on the Yjs side: the restore is applied to the live doc when
    // the frontend re-loads. The op log preserves the full history of
    // edits *before* the restore — restore is a forward action, not a rewind.
}

// GetPublished returns the latest approved snapshot for the user-biasa view.
// Any role with readRoles can call this; the filter ensures only approved
// content is exposed. Use a separate explicit permission gate inside
// (instead of readRoles) so we can extend it later without touching writeRoles.
func (s *Service) GetPublished(ctx context.Context, docID, userID int64) (*Snapshot, error) {
    doc, err := s.repo.Get(ctx, docID)
    if err != nil { return nil, err }
    // Even user-biasa can call this — but only if they're a member of the workspace.
    // Reuse roles resolver and ensure they have at least the "user" role bound.
    rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
    if err != nil { return nil, err }
    if len(rr.Roles) == 0 { return nil, ErrForbidden }
    return s.repo.GetLatestPublishedSnapshot(ctx, docID)
}

func (s *Service) ListPublished(ctx context.Context, docID, userID int64) ([]SnapshotSummary, error) {
    doc, err := s.repo.Get(ctx, docID)
    if err != nil { return nil, err }
    rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
    if err != nil { return nil, err }
    if len(rr.Roles) == 0 { return nil, ErrForbidden }
    return s.repo.ListPublishedSnapshots(ctx, docID)
}

func (s *Service) GetPublishedByID(ctx context.Context, snapshotID, userID int64) (*Snapshot, error) {
    sn, err := s.repo.GetSnapshot(ctx, snapshotID)
    if err != nil { return nil, err }
    if sn.WorkflowStatus != "approved" {
        // For non-readers (user role) hide draft snapshots as 404.
        return nil, ErrNotFound
    }
    doc, err := s.repo.Get(ctx, sn.DocumentID)
    if err != nil { return nil, err }
    rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
    if err != nil { return nil, err }
    if len(rr.Roles) == 0 { return nil, ErrForbidden }
    return sn, nil
}

func i64ToString(n int64) string {
    return strconv.FormatInt(n, 10)
}
```

Add the missing field `codec Materializer` to the `Service` struct and constructor:

```go
type Materializer interface {
    MaterializeToTipTapJSON(ctx context.Context, docID int64, yjsState []byte) (json.RawMessage, error)
}

type Service struct {
    repo     *Repository
    roles    RoleResolver
    codec    Materializer
    validate *validator.Validate
}

func NewService(repo *Repository, roles RoleResolver, codec Materializer) *Service {
    return &Service{
        repo:     repo,
        roles:    roles,
        codec:    codec,
        validate: validator.New(validator.WithRequiredStructEnabled()),
    }
}
```

Also add `"strconv"` to the imports.

- [ ] **Step 3: Build, expect downstream errors in handler.go + module.go due to NewService signature change**

Run: `go build ./internal/modules/sp3/document/... ./internal/modules/sp3/...`
Expected: compile errors at `NewService(...)` call sites — fixed in next task.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/document/service.go
git commit -m "feat(sp3/document): service snapshot + published methods + codec dependency"
```

---

### Task 13: Yjs codec (HTTP-call-to-Hocuspocus)

**Files:**
- Create: `internal/modules/sp3/document/yjs_codec.go`

- [ ] **Step 1: Implement the codec**

```go
package document

import (
    "bytes"
    "context"
    "encoding/json"
    "fmt"
    "io"
    "net/http"
    "os"
    "time"
)

// HTTPYjsCodec materializes Yjs state by calling the Hocuspocus sidecar's
// internal /materialize endpoint. Hocuspocus already has Yjs in-process,
// so the simplest path is a synchronous HTTP call rather than running a
// Yjs WASM runtime inside Go.
//
// Endpoint contract:
//   POST /internal/materialize
//   Headers: X-Internal-Token: <COLLAB_INTERNAL_TOKEN>
//   Body:    { "doc_id": <int64>, "yjs_state": "<base64>" }
//   Returns: 200 OK with { "content_json": <tiptap JSON> }
type HTTPYjsCodec struct {
    BaseURL string        // e.g. http://collab:1234 (in compose), http://localhost:1234 (in dev host)
    Token   string        // X-Internal-Token shared secret
    Client  *http.Client
}

func NewHTTPYjsCodec() *HTTPYjsCodec {
    base := os.Getenv("COLLAB_BASE_URL")
    if base == "" { base = "http://localhost:1234" }
    return &HTTPYjsCodec{
        BaseURL: base,
        Token:   os.Getenv("COLLAB_INTERNAL_TOKEN"),
        Client:  &http.Client{Timeout: 5 * time.Second},
    }
}

type materializeRequest struct {
    DocID    int64  `json:"doc_id"`
    YjsState []byte `json:"yjs_state"`     // marshals as base64
}

type materializeResponse struct {
    ContentJSON json.RawMessage `json:"content_json"`
}

func (c *HTTPYjsCodec) MaterializeToTipTapJSON(ctx context.Context, docID int64, yjsState []byte) (json.RawMessage, error) {
    payload, err := json.Marshal(materializeRequest{DocID: docID, YjsState: yjsState})
    if err != nil { return nil, err }

    req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/internal/materialize", bytes.NewReader(payload))
    if err != nil { return nil, err }
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("X-Internal-Token", c.Token)

    resp, err := c.Client.Do(req)
    if err != nil { return nil, fmt.Errorf("collab materialize: %w", err) }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        body, _ := io.ReadAll(resp.Body)
        return nil, fmt.Errorf("collab materialize status %d: %s", resp.StatusCode, body)
    }
    var out materializeResponse
    if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
        return nil, fmt.Errorf("decode materialize: %w", err)
    }
    return out.ContentJSON, nil
}
```

- [ ] **Step 2: Build**

Run: `go build ./internal/modules/sp3/document/...`
Expected: success.

- [ ] **Step 3: Commit**

```bash
git add internal/modules/sp3/document/yjs_codec.go
git commit -m "feat(sp3/document): HTTPYjsCodec materializes via Hocuspocus /internal/materialize"
```

> Tests for the codec are integration tests that require Hocuspocus running — covered by Phase 5 + E2E.

---

### Task 14: Handler — remove revision routes, add snapshot/published/load routes

**Files:**
- Modify: `internal/modules/sp3/document/handler.go`

- [ ] **Step 1: Remove old handlers**

Delete these methods entirely:
- `listRevisions`
- `getRevision`

In `MountDocumentRoutes`, remove the two lines:
```go
r.Get("/revision", h.listRevisions)
r.Get("/revision/{rid}", h.getRevision)
```

In `update` handler, remove any code paths that handle the `Content`/`SaveType` fields — `UpdateInput` is now title-only.

- [ ] **Step 2: Add new handlers**

Append to `handler.go`:

```go
func (h *Handler) load(w http.ResponseWriter, r *http.Request) {
    id, err := idParam(r, "id")
    if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
    uid, ok := auth.UserIDFromContext(r.Context())
    if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
    out, err := h.svc.GetForLoad(r.Context(), id, uid)
    if err != nil { mapErr(w, r, err); return }
    writeOK(w, http.StatusOK, out)
}

func (h *Handler) createSnapshot(w http.ResponseWriter, r *http.Request) {
    id, err := idParam(r, "id")
    if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
    uid, ok := auth.UserIDFromContext(r.Context())
    if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
    var in CreateSnapshotInput
    if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
        apierror.Write(w, r, apierror.BadRequest("invalid json")); return
    }
    out, err := h.svc.CreateSnapshot(r.Context(), id, uid, in)
    if err != nil { mapErr(w, r, err); return }
    writeOK(w, http.StatusCreated, out)
}

func (h *Handler) listSnapshots(w http.ResponseWriter, r *http.Request) {
    id, err := idParam(r, "id")
    if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
    uid, ok := auth.UserIDFromContext(r.Context())
    if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
    limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
    out, err := h.svc.ListSnapshots(r.Context(), id, uid, limit)
    if err != nil { mapErr(w, r, err); return }
    writeOK(w, http.StatusOK, out)
}

func (h *Handler) getSnapshot(w http.ResponseWriter, r *http.Request) {
    sid, err := idParam(r, "sid")
    if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid snapshot id")); return }
    uid, ok := auth.UserIDFromContext(r.Context())
    if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
    out, err := h.svc.GetSnapshot(r.Context(), sid, uid)
    if err != nil { mapErr(w, r, err); return }
    writeOK(w, http.StatusOK, out)
}

func (h *Handler) restoreSnapshot(w http.ResponseWriter, r *http.Request) {
    sid, err := idParam(r, "sid")
    if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid snapshot id")); return }
    uid, ok := auth.UserIDFromContext(r.Context())
    if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
    out, err := h.svc.RestoreFromSnapshot(r.Context(), sid, uid)
    if err != nil { mapErr(w, r, err); return }
    writeOK(w, http.StatusCreated, out)
}

func (h *Handler) getPublished(w http.ResponseWriter, r *http.Request) {
    id, err := idParam(r, "id")
    if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
    uid, ok := auth.UserIDFromContext(r.Context())
    if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
    out, err := h.svc.GetPublished(r.Context(), id, uid)
    if err != nil { mapErr(w, r, err); return }
    writeOK(w, http.StatusOK, out)
}

func (h *Handler) listPublished(w http.ResponseWriter, r *http.Request) {
    id, err := idParam(r, "id")
    if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
    uid, ok := auth.UserIDFromContext(r.Context())
    if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
    out, err := h.svc.ListPublished(r.Context(), id, uid)
    if err != nil { mapErr(w, r, err); return }
    writeOK(w, http.StatusOK, out)
}

func (h *Handler) getPublishedByID(w http.ResponseWriter, r *http.Request) {
    sid, err := idParam(r, "sid")
    if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid snapshot id")); return }
    uid, ok := auth.UserIDFromContext(r.Context())
    if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
    out, err := h.svc.GetPublishedByID(r.Context(), sid, uid)
    if err != nil { mapErr(w, r, err); return }
    writeOK(w, http.StatusOK, out)
}
```

- [ ] **Step 3: Update `MountDocumentRoutes`**

Replace its body with:

```go
func (h *Handler) MountDocumentRoutes(r chi.Router) {
    r.Get("/", h.get)
    r.Get("/load", h.load)
    r.Patch("/", h.update)
    r.Delete("/", h.del)

    r.Post("/snapshot", h.createSnapshot)
    r.Get("/snapshot", h.listSnapshots)
    r.Get("/snapshot/{sid}", h.getSnapshot)
    r.Post("/restore/{sid}", h.restoreSnapshot)

    r.Get("/published", h.getPublished)
    r.Get("/published/history", h.listPublished)
    r.Get("/published/{sid}", h.getPublishedByID)
}
```

- [ ] **Step 4: Update `module.go` to pass codec to `NewService`**

```go
codec := document.NewHTTPYjsCodec()
docService := document.NewService(docRepo, roleResolver, codec)
```

- [ ] **Step 5: Build**

Run: `go build ./...`
Expected: success.

- [ ] **Step 6: Run all existing tests**

Run: `go test ./...`
Expected: PASS (existing tests not touching content/revision should keep passing).

- [ ] **Step 7: Commit**

```bash
git add internal/modules/sp3/document/handler.go internal/modules/sp3/module.go
git commit -m "feat(sp3/document): snapshot/published/load routes; remove revision routes"
```

---

### Task 15: Snapshot integration test

**Files:**
- Create: `internal/modules/sp3/document/snapshot_int_test.go`

- [ ] **Step 1: Write failing integration test**

```go
//go:build integration

package document_test

import (
    "context"
    "encoding/json"
    "testing"
)

// Uses a mock codec so the test doesn't need Hocuspocus running.
type fakeCodec struct{}
func (fakeCodec) MaterializeToTipTapJSON(ctx context.Context, docID int64, state []byte) (json.RawMessage, error) {
    return json.RawMessage(`{"type":"doc","content":[]}`), nil
}

func TestService_CreateSnapshot_PersistsRow(t *testing.T) {
    ctx := context.Background()
    svc, docID, userID, cleanup := setupTestService(t, fakeCodec{})
    defer cleanup()

    label := "v1 awal"
    sn, err := svc.CreateSnapshot(ctx, docID, userID, document.CreateSnapshotInput{
        Kind: "manual", Label: &label,
    })
    if err != nil { t.Fatalf("create snapshot: %v", err) }
    if sn.ID == 0 { t.Error("ID is zero") }
    if sn.Kind != "manual" { t.Errorf("kind = %q, want manual", sn.Kind) }
    if sn.Label == nil || *sn.Label != "v1 awal" { t.Errorf("label = %v", sn.Label) }

    // ListSnapshots should include it
    list, err := svc.ListSnapshots(ctx, docID, userID, 10)
    if err != nil { t.Fatalf("list: %v", err) }
    if len(list) != 1 || list[0].ID != sn.ID {
        t.Errorf("list = %+v, want one snapshot with id %d", list, sn.ID)
    }
}

func TestService_GetPublished_HidesUnapproved(t *testing.T) {
    ctx := context.Background()
    svc, docID, userID, cleanup := setupTestService(t, fakeCodec{})
    defer cleanup()

    // Snapshot in 'draft' status (default doc status) → not published.
    if _, err := svc.CreateSnapshot(ctx, docID, userID, document.CreateSnapshotInput{Kind: "manual"}); err != nil {
        t.Fatalf("create snapshot: %v", err)
    }
    _, err := svc.GetPublished(ctx, docID, userID)
    if !errors.Is(err, document.ErrNotFound) {
        t.Errorf("expected ErrNotFound for unapproved doc, got %v", err)
    }
}

// setupTestService — pattern matches existing repository_int_test.go in
// workspace/team modules. Implementer should reuse that fixture style.
func setupTestService(t *testing.T, codec document.Materializer) (*document.Service, int64, int64, func()) {
    t.Helper()
    t.Skip("implement using the same fixture pattern as workspace/repository_int_test.go")
    return nil, 0, 0, func(){}
}
```

- [ ] **Step 2: Run, get skip due to unimplemented setup; implement fixture**

Run: `go test -tags=integration -run TestService_CreateSnapshot -v ./internal/modules/sp3/document/...`
Expected: SKIP. Then implement `setupTestService` by reading the workspace integration test pattern and adapting (create user, create workspace, create doc, return svc + cleanup).

- [ ] **Step 3: Run tests, expect PASS**

```bash
go test -tags=integration -run TestService_ -v ./internal/modules/sp3/document/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/document/snapshot_int_test.go
git commit -m "test(sp3/document): snapshot CRUD + published visibility integration tests"
```

---

## Phase 4 — Hocuspocus Sidecar Service

### Task 16: collab/ folder skeleton + tooling

**Files:**
- Create: `collab/package.json`
- Create: `collab/tsconfig.json`
- Create: `collab/.gitignore`
- Create: `collab/README.md`

- [ ] **Step 1: Write `collab/package.json`**

```json
{
  "name": "dms-collab",
  "version": "0.0.1",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "tsx watch src/server.ts",
    "build": "tsc",
    "start": "node dist/server.js",
    "test": "vitest run"
  },
  "dependencies": {
    "@hocuspocus/server": "^2.13.0",
    "pg": "^8.11.5",
    "yjs": "^13.6.15",
    "y-protocols": "^1.0.6"
  },
  "devDependencies": {
    "@types/node": "^20.11.30",
    "@types/pg": "^8.11.4",
    "tsx": "^4.7.1",
    "typescript": "^5.4.3",
    "vitest": "^1.4.0"
  }
}
```

- [ ] **Step 2: Write `collab/tsconfig.json`**

```json
{
  "compilerOptions": {
    "target": "ES2022",
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "outDir": "dist",
    "rootDir": "src",
    "strict": true,
    "esModuleInterop": true,
    "skipLibCheck": true,
    "resolveJsonModule": true
  },
  "include": ["src/**/*"]
}
```

- [ ] **Step 3: Write `collab/.gitignore`**

```
node_modules/
dist/
*.log
```

- [ ] **Step 4: Write `collab/README.md`**

```markdown
# DMS Collab — Hocuspocus Sidecar

Real-time WebSocket server for SP3 document collaboration.

## Architecture

See `docs/superpowers/specs/2026-05-23-sp3-collab-design.md`.

## Development

```bash
cd collab
npm install
COLLAB_PG_PASSWORD=... COLLAB_INTERNAL_TOKEN=... GO_BASE_URL=http://localhost:8080 npm run dev
```

## Production

Built and run via Docker, see top-level `docker-compose.yml` service `collab`.
```

- [ ] **Step 5: Install deps**

Run:
```bash
cd collab && npm install
```
Expected: package-lock.json created, node_modules populated.

- [ ] **Step 6: Commit**

```bash
git add collab/package.json collab/package-lock.json collab/tsconfig.json collab/.gitignore collab/README.md
git commit -m "feat(collab): scaffold Hocuspocus sidecar package"
```

---

### Task 17: env.ts config module

**Files:**
- Create: `collab/src/env.ts`

- [ ] **Step 1: Implement**

```ts
function required(name: string): string {
  const v = process.env[name];
  if (!v) throw new Error(`missing required env var: ${name}`);
  return v;
}

function optional(name: string, dflt: string): string {
  return process.env[name] ?? dflt;
}

export const env = {
  PORT:           Number(optional("PORT", "1234")),
  PG_URL:         required("PG_URL"),
  GO_BASE_URL:    required("GO_BASE_URL"),
  INTERNAL_TOKEN: required("INTERNAL_TOKEN"),
  STATE_CACHE_UPDATES_BATCH: Number(optional("STATE_CACHE_UPDATES_BATCH", "50")),
  STATE_CACHE_SECONDS_BATCH: Number(optional("STATE_CACHE_SECONDS_BATCH", "30")),
};
```

- [ ] **Step 2: Commit**

```bash
git add collab/src/env.ts
git commit -m "feat(collab): env config module"
```

---

### Task 18: auth.ts — onAuthenticate handler with vitest

**Files:**
- Create: `collab/src/auth.ts`
- Create: `collab/test/auth.test.ts`

- [ ] **Step 1: Write failing test**

```ts
import { describe, it, expect, vi, beforeEach } from "vitest";
import { onAuthenticate } from "../src/auth.js";

beforeEach(() => {
  vi.stubGlobal("fetch", vi.fn());
  process.env.GO_BASE_URL = "http://test";
  process.env.INTERNAL_TOKEN = "tok";
});

describe("onAuthenticate", () => {
  it("returns user context on 200 with editor mode", async () => {
    (global.fetch as any).mockResolvedValue({
      ok: true, status: 200,
      json: async () => ({ user_id: 1, mode: "editor", display_name: "Alice", color: "#abc" }),
    });
    const conn: any = { readOnly: false };
    const res = await onAuthenticate({
      documentName: "doc-42",
      requestHeaders: { cookie: "session=xxx" },
      requestParameters: new URLSearchParams("clientId=99"),
      connection: conn,
    } as any);
    expect(res).toMatchObject({ docId: 42, user: { id: 1, mode: "editor" } });
    expect(conn.readOnly).toBe(false);
  });

  it("marks connection read-only when mode is viewer", async () => {
    (global.fetch as any).mockResolvedValue({
      ok: true, status: 200,
      json: async () => ({ user_id: 2, mode: "viewer", display_name: "Bob", color: "#def" }),
    });
    const conn: any = { readOnly: false };
    await onAuthenticate({
      documentName: "doc-42",
      requestHeaders: { cookie: "session=xxx" },
      requestParameters: new URLSearchParams(""),
      connection: conn,
    } as any);
    expect(conn.readOnly).toBe(true);
  });

  it("throws editor-quota-full on 409", async () => {
    (global.fetch as any).mockResolvedValue({ ok: false, status: 409, json: async () => ({}) });
    await expect(onAuthenticate({
      documentName: "doc-42",
      requestHeaders: { cookie: "session=xxx" },
      requestParameters: new URLSearchParams(""),
      connection: { readOnly: false } as any,
    } as any)).rejects.toThrow(/editor-quota-full/);
  });

  it("throws no-permission on 403", async () => {
    (global.fetch as any).mockResolvedValue({ ok: false, status: 403, json: async () => ({}) });
    await expect(onAuthenticate({
      documentName: "doc-42",
      requestHeaders: { cookie: "session=xxx" },
      requestParameters: new URLSearchParams(""),
      connection: { readOnly: false } as any,
    } as any)).rejects.toThrow(/no-permission/);
  });
});
```

- [ ] **Step 2: Run, expect fail (file doesn't exist)**

Run: `cd collab && npx vitest run test/auth.test.ts`
Expected: FAIL — cannot resolve `../src/auth.js`.

- [ ] **Step 3: Implement `auth.ts`**

```ts
import { env } from "./env.js";

interface AuthData {
  documentName: string;
  requestHeaders: Record<string, string | undefined>;
  requestParameters: URLSearchParams;
  connection: { readOnly: boolean };
}

interface VerifyResponse {
  user_id: number;
  mode: "editor" | "viewer";
  display_name: string;
  color: string;
}

function parseDocId(name: string): number {
  // Expect "doc-<int>"
  const m = name.match(/^doc-(\d+)$/);
  if (!m) throw new Error(`invalid-doc-name: ${name}`);
  return Number(m[1]);
}

export async function onAuthenticate(data: AuthData) {
  const docId = parseDocId(data.documentName);
  const cookie = data.requestHeaders["cookie"] ?? "";
  const clientId = Number(data.requestParameters.get("clientId") ?? 0);

  const res = await fetch(`${env.GO_BASE_URL}/api/_internal/collab/verify`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Internal-Token": env.INTERNAL_TOKEN,
    },
    body: JSON.stringify({ doc_id: docId, cookie, client_id: clientId }),
  });

  if (res.status === 401) throw new Error("session-expired");
  if (res.status === 403) throw new Error("no-permission");
  if (res.status === 409) throw new Error("editor-quota-full");
  if (!res.ok) throw new Error(`verify-failed-${res.status}`);

  const body = (await res.json()) as VerifyResponse;
  if (body.mode === "viewer") data.connection.readOnly = true;

  return {
    docId,
    user: {
      id: body.user_id,
      name: body.display_name,
      color: body.color,
      mode: body.mode,
      clientId,
    },
  };
}
```

- [ ] **Step 4: Run test, expect PASS**

Run: `cd collab && npx vitest run test/auth.test.ts`
Expected: 4 tests pass.

- [ ] **Step 5: Commit**

```bash
git add collab/src/auth.ts collab/test/auth.test.ts
git commit -m "feat(collab): onAuthenticate verifies via Go and assigns mode"
```

---

### Task 19: persistence.ts — onLoadDocument + onStoreDocument with cache refresh

**Files:**
- Create: `collab/src/persistence.ts`
- Create: `collab/test/persistence.test.ts`

- [ ] **Step 1: Write failing test (mock pg pool)**

```ts
import { describe, it, expect, vi, beforeEach } from "vitest";
import * as Y from "yjs";

// Mock pg before importing persistence
const mockQuery = vi.fn();
vi.mock("pg", () => ({
  Pool: vi.fn().mockImplementation(() => ({ query: mockQuery })),
}));

const { onLoadDocument, onStoreDocument, _resetCacheStateForTest } = await import("../src/persistence.js");

beforeEach(() => {
  mockQuery.mockReset();
  _resetCacheStateForTest();
  process.env.PG_URL = "postgres://test";
});

describe("onLoadDocument", () => {
  it("applies cache + replays updates after cache pointer", async () => {
    const tmp = new Y.Doc();
    tmp.getText("body").insert(0, "Hello ");
    const cache = Y.encodeStateAsUpdate(tmp);
    const u = new Y.Doc();
    Y.applyUpdate(u, cache);
    u.getText("body").insert(6, "world");
    const upd = Y.encodeStateAsUpdate(u, Y.encodeStateVector(tmp));

    mockQuery.mockResolvedValueOnce({ rows: [{ yjs_state_cache: cache, yjs_cache_update_id: null }] });
    mockQuery.mockResolvedValueOnce({ rows: [{ id: 7, update_data: upd }] });

    const doc = await onLoadDocument({ context: { docId: 1, user: { id: 1 } } } as any);
    expect(doc.getText("body").toString()).toBe("Hello world");
  });
});

describe("onStoreDocument", () => {
  it("inserts an op log row with the update bytes", async () => {
    mockQuery.mockResolvedValue({ rows: [] });
    const doc = new Y.Doc();
    doc.getText("body").insert(0, "X");
    const upd = Y.encodeStateAsUpdate(doc);

    await onStoreDocument({
      document: doc,
      context: { docId: 5, user: { id: 42, clientId: 999 } },
      update: upd,
    } as any);

    expect(mockQuery).toHaveBeenCalled();
    const lastCall = mockQuery.mock.calls.find(c => c[0].includes("INSERT INTO sp3_document_yjs_update"));
    expect(lastCall).toBeDefined();
    expect(lastCall![1]).toEqual([5, 42, upd, upd.byteLength, 999]);
  });
});
```

- [ ] **Step 2: Run test, expect fail**

Run: `cd collab && npx vitest run test/persistence.test.ts`
Expected: FAIL — file doesn't exist.

- [ ] **Step 3: Implement `persistence.ts`**

```ts
import { Pool } from "pg";
import * as Y from "yjs";
import { env } from "./env.js";

const pool = new Pool({ connectionString: env.PG_URL });

// In-process cache state for batching refresh decisions.
const cacheState = new Map<number, { updatesSinceRefresh: number; lastRefresh: number }>();

export function _resetCacheStateForTest() {
  cacheState.clear();
}

export async function onLoadDocument(data: any): Promise<Y.Doc> {
  const docId: number = data.context.docId;
  const docRow = await pool.query(
    `SELECT yjs_state_cache, yjs_cache_update_id FROM sp3_document WHERE id = $1`,
    [docId],
  );
  const cache: Buffer | null = docRow.rows[0]?.yjs_state_cache ?? null;
  const cachePtr: number | null = docRow.rows[0]?.yjs_cache_update_id ?? null;

  const updates = await pool.query(
    `SELECT id, update_data FROM sp3_document_yjs_update
     WHERE document_id = $1 AND ($2::bigint IS NULL OR id > $2)
     ORDER BY id ASC`,
    [docId, cachePtr],
  );

  const ydoc = new Y.Doc();
  if (cache && cache.length > 0) Y.applyUpdate(ydoc, new Uint8Array(cache));
  for (const row of updates.rows) {
    Y.applyUpdate(ydoc, new Uint8Array(row.update_data));
  }
  return ydoc;
}

export async function onStoreDocument(data: any): Promise<void> {
  const docId: number = data.context.docId;
  const userId: number = data.context.user.id;
  const clientId: number | null = data.context.user.clientId ?? null;
  const update: Uint8Array = data.update;

  await pool.query(
    `INSERT INTO sp3_document_yjs_update
       (document_id, user_id, update_data, byte_len, client_id)
     VALUES ($1, $2, $3, $4, $5)`,
    [docId, userId, Buffer.from(update), update.byteLength, clientId],
  );

  // Cache refresh decision
  const st = cacheState.get(docId) ?? { updatesSinceRefresh: 0, lastRefresh: Date.now() };
  st.updatesSinceRefresh++;
  const elapsedMs = Date.now() - st.lastRefresh;
  const trigger = st.updatesSinceRefresh >= env.STATE_CACHE_UPDATES_BATCH
                || elapsedMs >= env.STATE_CACHE_SECONDS_BATCH * 1000;
  if (trigger) {
    await refreshCache(docId, data.document);
    st.updatesSinceRefresh = 0;
    st.lastRefresh = Date.now();
  }
  cacheState.set(docId, st);
}

async function refreshCache(docId: number, document: Y.Doc) {
  const state = Y.encodeStateAsUpdate(document);
  // Read the latest op log ID we know about — set as cache pointer.
  const lastIDRow = await pool.query(
    `SELECT COALESCE(MAX(id), 0) AS max_id FROM sp3_document_yjs_update WHERE document_id = $1`,
    [docId],
  );
  const maxID: number = Number(lastIDRow.rows[0].max_id);
  await pool.query(
    `UPDATE sp3_document
       SET yjs_state_cache = $2, yjs_cache_update_id = NULLIF($3::bigint, 0)
     WHERE id = $1`,
    [docId, Buffer.from(state), maxID],
  );
}
```

- [ ] **Step 4: Run test, expect PASS**

Run: `cd collab && npx vitest run test/persistence.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add collab/src/persistence.ts collab/test/persistence.test.ts
git commit -m "feat(collab): persistence — load with replay + append op log + cache refresh"
```

---

### Task 20: editorTracking.ts — disconnect handler

**Files:**
- Create: `collab/src/editorTracking.ts`

- [ ] **Step 1: Implement**

```ts
import { env } from "./env.js";

export async function onDisconnect(data: any): Promise<void> {
  const mode = data.context?.user?.mode;
  if (mode !== "editor") return;

  await fetch(`${env.GO_BASE_URL}/api/_internal/collab/release`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Internal-Token": env.INTERNAL_TOKEN,
    },
    body: JSON.stringify({
      doc_id: data.context.docId,
      user_id: data.context.user.id,
    }),
  }).catch((err) => {
    // Log but don't throw — disconnect is best-effort; heartbeat will reconcile.
    console.error("collab release failed", err);
  });
}
```

- [ ] **Step 2: Commit**

```bash
git add collab/src/editorTracking.ts
git commit -m "feat(collab): onDisconnect releases editor slot via Go internal endpoint"
```

---

### Task 21: materialize.ts — internal HTTP endpoint for Go to call

**Files:**
- Create: `collab/src/materialize.ts`

- [ ] **Step 1: Implement**

```ts
import * as http from "node:http";
import * as Y from "yjs";
import { env } from "./env.js";
import { tiptapJSONFromYjsXml } from "./tiptapSerializer.js";    // see Step 2

// Listens on an internal-only HTTP port (separate from Hocuspocus WS port).
// Called by Go's HTTPYjsCodec to convert Yjs state → TipTap JSON.
export function startMaterializeServer(port: number) {
  http.createServer(async (req, res) => {
    if (req.method !== "POST" || req.url !== "/internal/materialize") {
      res.statusCode = 404; res.end(); return;
    }
    if (req.headers["x-internal-token"] !== env.INTERNAL_TOKEN) {
      res.statusCode = 403; res.end("forbidden"); return;
    }
    try {
      const body = await readBody(req);
      const { yjs_state } = JSON.parse(body);
      const bytes = Buffer.from(yjs_state, "base64");
      const doc = new Y.Doc();
      Y.applyUpdate(doc, new Uint8Array(bytes));
      const tiptap = tiptapJSONFromYjsXml(doc);
      res.setHeader("Content-Type", "application/json");
      res.end(JSON.stringify({ content_json: tiptap }));
    } catch (err: any) {
      console.error("materialize error", err);
      res.statusCode = 500; res.end(String(err?.message ?? err));
    }
  }).listen(port, "0.0.0.0", () => {
    console.log(`materialize endpoint listening on :${port}`);
  });
}

function readBody(req: http.IncomingMessage): Promise<string> {
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = [];
    req.on("data", (c) => chunks.push(c));
    req.on("end", () => resolve(Buffer.concat(chunks).toString("utf8")));
    req.on("error", reject);
  });
}
```

- [ ] **Step 2: Implement TipTap serializer**

Create `collab/src/tiptapSerializer.ts`:

```ts
import * as Y from "yjs";
import { yXmlFragmentToProseMirrorRootNode } from "y-prosemirror";
// y-prosemirror is the official bridge; install it in package.json.

// TipTap uses ProseMirror under the hood. The TipTap Collaboration extension
// stores the document in a Y.XmlFragment named "prosemirror" (default). We
// convert that fragment back to a ProseMirror JSON tree.
//
// IMPORTANT: the conversion requires the same schema TipTap uses. For Plan
// stage we accept a *schema-less* JSON representation by using
// fragment.toJSON() as a structural dump. This is sufficient for storing
// + rendering in PublishedView (which uses TipTap to re-render and ignores
// unknown attrs).

export function tiptapJSONFromYjsXml(doc: Y.Doc): unknown {
  const frag = doc.getXmlFragment("prosemirror");
  return jsonFromXmlFragment(frag);
}

function jsonFromXmlFragment(frag: Y.XmlFragment): unknown {
  const children: unknown[] = [];
  frag.forEach((child) => {
    if (child instanceof Y.XmlElement) children.push(jsonFromXmlElement(child));
    else if (child instanceof Y.XmlText) children.push({ type: "text", text: child.toString() });
  });
  return { type: "doc", content: children };
}

function jsonFromXmlElement(el: Y.XmlElement): unknown {
  const attrs: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(el.getAttributes())) attrs[k] = v;
  const content: unknown[] = [];
  el.forEach((child) => {
    if (child instanceof Y.XmlElement) content.push(jsonFromXmlElement(child));
    else if (child instanceof Y.XmlText) {
      const marks: unknown[] = [];
      // XmlText attributes act like marks (e.g. bold, italic).
      for (const [k, v] of Object.entries(child.getAttributes())) {
        if (v === true || (typeof v === "object" && v !== null)) marks.push({ type: k, attrs: typeof v === "object" ? v : undefined });
      }
      content.push({ type: "text", text: child.toString(), marks: marks.length ? marks : undefined });
    }
  });
  const out: Record<string, unknown> = { type: el.nodeName };
  if (Object.keys(attrs).length) out.attrs = attrs;
  if (content.length) out.content = content;
  return out;
}
```

> **Implementer note**: the `y-prosemirror` import above is currently unused in this serializer — left as a TODO if the structural dump proves insufficient. For the demo path, the structural dump is enough to render in the PublishedView. Schema-aware conversion can be added later if rendering fidelity is off.

Add `"y-prosemirror": "^1.2.5"` to `collab/package.json` dependencies and re-run `npm install`.

- [ ] **Step 3: Commit**

```bash
git add collab/src/materialize.ts collab/src/tiptapSerializer.ts collab/package.json collab/package-lock.json
git commit -m "feat(collab): /internal/materialize HTTP endpoint + Yjs→TipTap serializer"
```

---

### Task 22: server.ts — bootstrap Hocuspocus + materialize server

**Files:**
- Create: `collab/src/server.ts`

- [ ] **Step 1: Implement**

```ts
import { Server } from "@hocuspocus/server";
import { onAuthenticate } from "./auth.js";
import { onLoadDocument, onStoreDocument } from "./persistence.js";
import { onDisconnect } from "./editorTracking.js";
import { startMaterializeServer } from "./materialize.js";
import { env } from "./env.js";

const server = Server.configure({
  port: env.PORT,
  address: "0.0.0.0",
  name: "dms-collab",
  async onAuthenticate(data)   { return onAuthenticate(data); },
  async onLoadDocument(data)   { return onLoadDocument(data); },
  async onChange(data)         { return onStoreDocument(data); },
  async onDisconnect(data)     { return onDisconnect(data); },
});

server.listen();
console.log(`Hocuspocus WS listening on :${env.PORT}`);

// Materialize endpoint runs on a separate port to keep WS and internal HTTP
// concerns isolated. Default: WS_PORT + 1.
startMaterializeServer(env.PORT + 1);
```

- [ ] **Step 2: Try running locally**

Run:
```bash
cd collab
PG_URL=postgres://sp3_collab_writer:test_collab_pw@localhost:5432/dms?sslmode=disable \
GO_BASE_URL=http://localhost:8080 \
INTERNAL_TOKEN=devtoken \
npm run dev
```
Expected: logs show `Hocuspocus WS listening on :1234` and `materialize endpoint listening on :1235`. Ctrl-C to stop.

- [ ] **Step 3: Commit**

```bash
git add collab/src/server.ts
git commit -m "feat(collab): server bootstrap with materialize sidecar port"
```

---

### Task 23: Dockerfile + docker-compose service

**Files:**
- Create: `collab/Dockerfile`
- Modify: `docker-compose.yml`

- [ ] **Step 1: Write `collab/Dockerfile`**

```dockerfile
FROM node:20-alpine AS build
WORKDIR /app
COPY package.json package-lock.json* ./
RUN npm ci
COPY tsconfig.json ./
COPY src ./src
RUN npm run build

FROM node:20-alpine
WORKDIR /app
COPY --from=build /app/node_modules ./node_modules
COPY --from=build /app/dist ./dist
COPY package.json ./
ENV NODE_ENV=production
EXPOSE 1234 1235
CMD ["node", "dist/server.js"]
```

- [ ] **Step 2: Append `collab` service to `docker-compose.yml`**

Read the existing file first to preserve formatting. Add the new service under `services:` after `postgres:`:

```yaml
  collab:
    build: ./collab
    depends_on:
      postgres:
        condition: service_healthy
    environment:
      PORT: 1234
      PG_URL: postgres://sp3_collab_writer:${COLLAB_PG_PASSWORD}@postgres:5432/dms?sslmode=disable
      GO_BASE_URL: http://host.docker.internal:8080
      INTERNAL_TOKEN: ${COLLAB_INTERNAL_TOKEN}
    extra_hosts:
      - "host.docker.internal:host-gateway"
    ports:
      - "1234:1234"
      - "1235:1235"
    restart: unless-stopped
```

- [ ] **Step 3: Build and start the service**

Run:
```bash
docker compose build collab
docker compose up -d collab
docker compose logs collab --tail=20
```
Expected: log shows Hocuspocus + materialize listening.

- [ ] **Step 4: Smoke test the materialize endpoint**

Run:
```bash
curl -s -X POST http://localhost:1235/internal/materialize \
  -H "X-Internal-Token: $COLLAB_INTERNAL_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"doc_id":1,"yjs_state":""}'
```
Expected: `{"content_json":{"type":"doc","content":[]}}` (empty doc).

- [ ] **Step 5: Commit**

```bash
git add collab/Dockerfile docker-compose.yml
git commit -m "feat(deploy): collab Dockerfile + docker-compose service"
```

---

## Phase 5 — Frontend

### Task 24: Install collab deps + verify api/document.ts path

**Files:**
- Modify: `web/package.json`

- [ ] **Step 1: Install deps**

Run:
```bash
cd web && npm install yjs y-protocols @hocuspocus/provider @tiptap/extension-collaboration @tiptap/extension-collaboration-cursor
```
Expected: package.json + package-lock.json updated.

- [ ] **Step 2: Verify api file path**

Run: `find web/src/modules/sp3/documents -name "*.ts" -not -name "*.tsx" | head`
Confirm where the document REST API client lives (likely `web/src/modules/sp3/documents/api/document.ts` or similar). Note the exact path for Task 25.

- [ ] **Step 3: Commit**

```bash
git add web/package.json web/package-lock.json
git commit -m "chore(web/deps): install yjs + hocuspocus provider + tiptap collab extensions"
```

---

### Task 25: api/document.ts — new endpoints

**Files:**
- Modify: `web/src/modules/sp3/documents/api/document.ts` (or whatever the verified path is)

- [ ] **Step 1: Remove the old content-update method**

If there's an `updateContent` or similar that calls `PATCH /api/sp3/document/{id}` with `content` body, delete it.

- [ ] **Step 2: Add new functions**

```ts
import type { JSONContent } from "@tiptap/react";
import { http } from "@/lib/http";   // existing http helper — adjust import if name differs

export interface DocumentLoad {
  document: {
    id: number;
    workspace_id: number;
    title: string;
    type: string;
    status: string;
    active_editor_count: number;
    created_at: string;
    updated_at: string;
  };
  yjs_state: string;   // base64 of binary Yjs state — pass directly to Y.applyUpdate after decode
}

export interface SnapshotSummary {
  id: number;
  taken_by: number;
  taken_at: string;
  kind: "manual" | "transition" | "auto";
  label?: string;
  workflow_status: string;
}

export interface Snapshot extends SnapshotSummary {
  document_id: number;
  yjs_state?: string;          // base64
  content_json: JSONContent;
  last_update_id?: number;
}

export function loadDocument(id: number) {
  return http.get<{ data: DocumentLoad }>(`/api/sp3/document/${id}/load`).then(r => r.data);
}

export function createSnapshot(id: number, body: { label?: string; kind?: string }) {
  return http.post<{ data: Snapshot }>(`/api/sp3/document/${id}/snapshot`, body).then(r => r.data);
}

export function listSnapshots(id: number, limit = 50) {
  return http.get<{ data: SnapshotSummary[] }>(`/api/sp3/document/${id}/snapshot?limit=${limit}`).then(r => r.data);
}

export function getSnapshot(docId: number, sid: number) {
  return http.get<{ data: Snapshot }>(`/api/sp3/document/${docId}/snapshot/${sid}`).then(r => r.data);
}

export function restoreSnapshot(docId: number, sid: number) {
  return http.post<{ data: Snapshot }>(`/api/sp3/document/${docId}/restore/${sid}`, {}).then(r => r.data);
}

export function getPublishedDocument(id: number) {
  return http.get<{ data: Snapshot }>(`/api/sp3/document/${id}/published`).then(r => r.data);
}

export function listPublishedHistory(id: number) {
  return http.get<{ data: SnapshotSummary[] }>(`/api/sp3/document/${id}/published/history`).then(r => r.data);
}

export function getPublishedByID(docId: number, sid: number) {
  return http.get<{ data: Snapshot }>(`/api/sp3/document/${docId}/published/${sid}`).then(r => r.data);
}
```

> Adapt the `http` helper import to whatever the existing api modules use. If they use `fetch` directly, mirror that style.

- [ ] **Step 3: Commit**

```bash
git add web/src/modules/sp3/documents/api/document.ts
git commit -m "feat(web/api): document load + snapshot + published endpoints"
```

---

### Task 26: useCollabDoc hook

**Files:**
- Create: `web/src/modules/sp3/documents/editor/useCollabDoc.ts`

- [ ] **Step 1: Implement**

```ts
import { useEffect, useState } from "react";
import { HocuspocusProvider, type HocuspocusProviderConfiguration } from "@hocuspocus/provider";
import * as Y from "yjs";
import { loadDocument } from "../api/document";

export type CollabStatus =
  | { status: "loading" }
  | { status: "ready"; mode: "editor" | "viewer"; doc: Y.Doc; provider: HocuspocusProvider; peers: Map<number, any> }
  | { status: "denied"; reason: string };

function base64ToBytes(b64: string): Uint8Array {
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

export function useCollabDoc(docId: number): CollabStatus {
  const [state, setState] = useState<CollabStatus>({ status: "loading" });

  useEffect(() => {
    let cancelled = false;
    let provider: HocuspocusProvider | null = null;
    let doc: Y.Doc | null = null;

    (async () => {
      try {
        const { yjs_state } = await loadDocument(docId);
        if (cancelled) return;
        doc = new Y.Doc();
        if (yjs_state) {
          const bytes = base64ToBytes(yjs_state);
          if (bytes.length > 0) Y.applyUpdate(doc, bytes);
        }

        const wsBase = import.meta.env.VITE_COLLAB_WS_URL ?? `ws://${location.hostname}:1234`;
        provider = new HocuspocusProvider({
          url: wsBase,
          name: `doc-${docId}`,
          document: doc,
          parameters: { clientId: String(doc.clientID) },
        } as HocuspocusProviderConfiguration);

        provider.on("authenticated", () => {
          if (!provider || !doc) return;
          const peers = new Map(provider.awareness?.getStates() ?? []);
          const ctx: any = (provider as any).authenticationContext;
          const mode = ctx?.user?.mode === "viewer" ? "viewer" : "editor";
          setState({ status: "ready", mode, doc, provider, peers });
        });

        provider.on("authenticationFailed", (e: any) => {
          setState({ status: "denied", reason: e?.reason ?? "unknown" });
        });

        provider.awareness?.on("change", () => {
          if (!provider) return;
          setState((prev) => {
            if (prev.status !== "ready") return prev;
            return { ...prev, peers: new Map(provider!.awareness!.getStates()) };
          });
        });
      } catch (err: any) {
        if (!cancelled) setState({ status: "denied", reason: String(err?.message ?? err) });
      }
    })();

    return () => {
      cancelled = true;
      provider?.destroy();
      doc?.destroy();
    };
  }, [docId]);

  return state;
}
```

- [ ] **Step 2: Commit**

```bash
git add web/src/modules/sp3/documents/editor/useCollabDoc.ts
git commit -m "feat(web/editor): useCollabDoc hook — load + Hocuspocus provider lifecycle"
```

---

### Task 27: extensions.ts — collaboration extensions wiring

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/extensions.ts`

- [ ] **Step 1: Add collab-aware factory**

Open existing `extensions.ts`, identify the `editorExtensions` constant. Replace it with a factory function that takes Y.Doc and provider:

```ts
import StarterKit from "@tiptap/starter-kit";
import Collaboration from "@tiptap/extension-collaboration";
import CollaborationCursor from "@tiptap/extension-collaboration-cursor";
// ... keep existing extension imports (Image, Link, Table, etc.)

// History MUST be disabled when Collaboration is active; Yjs owns undo/redo.
const baseExtensions = (collab: boolean) => [
  StarterKit.configure({ history: !collab }),
  // ... rest of existing extensions unchanged
];

export const editorExtensions = baseExtensions(false);   // legacy / non-collab callers

export function collabExtensions(opts: {
  doc: import("yjs").Doc;
  provider: import("@hocuspocus/provider").HocuspocusProvider;
  user: { name: string; color: string };
}) {
  return [
    ...baseExtensions(true),
    Collaboration.configure({ document: opts.doc }),
    CollaborationCursor.configure({ provider: opts.provider, user: opts.user }),
  ];
}
```

- [ ] **Step 2: Build (web typecheck)**

Run: `cd web && npx tsc --noEmit`
Expected: success.

- [ ] **Step 3: Commit**

```bash
git add web/src/modules/sp3/documents/editor/extensions.ts
git commit -m "feat(web/editor): collabExtensions factory disables History and wires Yjs"
```

---

### Task 28: EditorChrome — switch to collab mode

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/EditorChrome.tsx`

- [ ] **Step 1: Rewrite to consume Y.Doc**

Replace the existing implementation with a version that takes `docId` directly and uses `useCollabDoc`:

```tsx
import { useEffect, useRef, useState, type DragEvent, type ClipboardEvent, type ReactNode } from "react";
import { useEditor, EditorContent, type Editor } from "@tiptap/react";
import { collabExtensions } from "./extensions";
import { BubbleToolbar } from "./BubbleToolbar";
import { uploadAndInsert, isAcceptableImage } from "./imageUpload";
import { useCollabDoc } from "./useCollabDoc";
import { cn } from "@/lib/utils";

interface Props {
  docId: number;
  currentUser: { name: string };
  className?: string;
  topSlot?: ReactNode;
  onEditorReady?: (editor: Editor) => void;
}

export function EditorChrome({ docId, currentUser, className, topSlot, onEditorReady }: Props) {
  const collab = useCollabDoc(docId);
  const editorRef = useRef<Editor | null>(null);
  const [dragOver, setDragOver] = useState(false);

  const editable = collab.status === "ready" && collab.mode === "editor";

  const editor = useEditor(
    collab.status === "ready"
      ? {
          extensions: collabExtensions({
            doc: collab.doc,
            provider: collab.provider,
            user: { name: currentUser.name, color: pickPeerColor(collab.peers) },
          }),
          editable,
          immediatelyRender: false,
          onCreate: ({ editor }) => {
            editorRef.current = editor;
            onEditorReady?.(editor);
          },
        }
      : null,
    [collab.status === "ready" ? collab.doc : null, collab.status === "ready" ? collab.provider : null, editable],
  );

  // Toggle editable when collab.mode flips (e.g. quota frees up).
  useEffect(() => {
    if (!editor) return;
    if (editor.isEditable !== editable) editor.setEditable(editable);
  }, [editor, editable]);

  // Image drop & paste handlers — same as before, gated on editable.
  // ... (keep existing handleDrop / handleDragOver / handlePaste / handleDragLeave)
  // (Copy from the previous implementation; remove the onAfterImageInsert
  //  bypass — autosave no longer exists, Yjs covers persistence in real time.)

  if (collab.status === "loading") return <div className="p-8 text-center text-muted-foreground">Memuat dokumen…</div>;
  if (collab.status === "denied") return <div className="p-8 text-center text-destructive">Akses ditolak: {collab.reason}</div>;

  return (
    <div className={cn("flex flex-col gap-3", className)}>
      {topSlot}
      {editor && editable && <BubbleToolbar editor={editor} />}
      <div
        onDrop={editable ? handleDrop : undefined}
        onDragOver={editable ? handleDragOver : undefined}
        onDragLeave={editable ? handleDragLeave : undefined}
        onPaste={editable ? handlePaste : undefined}
        className={cn(
          "relative rounded-md transition-colors",
          dragOver && "ring-2 ring-primary ring-offset-2 ring-offset-background bg-primary/5",
        )}
      >
        <EditorContent editor={editor} />
        {dragOver && (
          <div className="pointer-events-none absolute inset-0 flex items-center justify-center bg-background/60 backdrop-blur-[1px] rounded-md text-sm text-primary font-medium">
            Lepas untuk unggah gambar
          </div>
        )}
      </div>
    </div>
  );
}

function pickPeerColor(peers: Map<number, any>): string {
  // Stub — server-assigned color travels via awareness in production.
  return "#7c3aed";
}
```

- [ ] **Step 2: Build**

Run: `cd web && npx tsc --noEmit`
Expected: success (some pre-existing warnings OK).

- [ ] **Step 3: Commit**

```bash
git add web/src/modules/sp3/documents/editor/EditorChrome.tsx
git commit -m "refactor(web/editor): EditorChrome consumes useCollabDoc — no more controlled content"
```

---

### Task 29: PresencePeers component

**Files:**
- Create: `web/src/modules/sp3/documents/editor/PresencePeers.tsx`

- [ ] **Step 1: Implement**

```tsx
import { Avatar, AvatarFallback } from "@/components/ui/avatar";

interface Peer { clientId: number; name?: string; color?: string; mode?: "editor" | "viewer"; }

interface Props { peers: Map<number, any>; }

export function PresencePeers({ peers }: Props) {
  const list: Peer[] = [];
  peers.forEach((value, clientId) => {
    const u = value?.user;
    list.push({ clientId, name: u?.name, color: u?.color, mode: u?.mode });
  });
  if (list.length === 0) return null;

  return (
    <div className="flex -space-x-2">
      {list.map((p) => (
        <Avatar
          key={p.clientId}
          style={{ borderColor: p.color }}
          className="ring-2 ring-background h-7 w-7 border-2"
          title={`${p.name ?? "Pengguna"} ${p.mode === "editor" ? "(sedang edit)" : "(melihat)"}`}
        >
          <AvatarFallback className="text-xs">{initials(p.name)}</AvatarFallback>
        </Avatar>
      ))}
    </div>
  );
}

function initials(name?: string): string {
  if (!name) return "?";
  return name.split(/\s+/).map(w => w[0]?.toUpperCase() ?? "").slice(0, 2).join("");
}
```

- [ ] **Step 2: Commit**

```bash
git add web/src/modules/sp3/documents/editor/PresencePeers.tsx
git commit -m "feat(web/editor): PresencePeers avatar bar"
```

---

### Task 30: SaveStatusPill rewrite

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/SaveStatusPill.tsx`

- [ ] **Step 1: Replace entire content**

```tsx
import { Badge } from "@/components/ui/badge";
import { Loader2, Users, Eye, AlertCircle } from "lucide-react";

interface Props {
  status: "loading" | "ready" | "denied";
  mode?: "editor" | "viewer";
  peerCount?: number;
  reason?: string;
}

export function SaveStatusPill({ status, mode, peerCount = 0, reason }: Props) {
  if (status === "loading") {
    return <Badge variant="secondary"><Loader2 className="h-3 w-3 mr-1 animate-spin" /> Memuat…</Badge>;
  }
  if (status === "denied") {
    return <Badge variant="destructive"><AlertCircle className="h-3 w-3 mr-1" /> {reason ?? "Akses ditolak"}</Badge>;
  }
  if (mode === "viewer") {
    return <Badge variant="outline"><Eye className="h-3 w-3 mr-1" /> Melihat ({peerCount} aktif)</Badge>;
  }
  return <Badge variant="secondary"><Users className="h-3 w-3 mr-1" /> Tersambung • {peerCount} orang</Badge>;
}
```

- [ ] **Step 2: Commit**

```bash
git add web/src/modules/sp3/documents/editor/SaveStatusPill.tsx
git commit -m "refactor(web/editor): SaveStatusPill reflects collab status"
```

---

### Task 31: SnapshotMenu component

**Files:**
- Create: `web/src/modules/sp3/documents/editor/SnapshotMenu.tsx`

- [ ] **Step 1: Implement**

```tsx
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { createSnapshot, listSnapshots, restoreSnapshot } from "../api/document";
import { History, Save } from "lucide-react";

interface Props { docId: number; canWrite: boolean; }

export function SnapshotMenu({ docId, canWrite }: Props) {
  const qc = useQueryClient();
  const [saveOpen, setSaveOpen] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [label, setLabel] = useState("");

  const list = useQuery({
    queryKey: ["snapshots", docId],
    queryFn: () => listSnapshots(docId),
    enabled: historyOpen,
  });

  const save = useMutation({
    mutationFn: () => createSnapshot(docId, { label: label || undefined, kind: "manual" }),
    onSuccess: () => {
      setSaveOpen(false); setLabel("");
      qc.invalidateQueries({ queryKey: ["snapshots", docId] });
    },
  });

  const restore = useMutation({
    mutationFn: (sid: number) => restoreSnapshot(docId, sid),
    onSuccess: () => {
      setHistoryOpen(false);
      qc.invalidateQueries({ queryKey: ["snapshots", docId] });
      // FE should re-load the document to pick up the restored state. Caller
      // can listen to this and force a useCollabDoc reset via key change.
      window.dispatchEvent(new CustomEvent("collab:reload", { detail: { docId } }));
    },
  });

  return (
    <>
      {canWrite && (
        <Button variant="ghost" size="sm" onClick={() => setSaveOpen(true)}>
          <Save className="h-4 w-4 mr-1" /> Simpan Versi
        </Button>
      )}
      <Sheet open={historyOpen} onOpenChange={setHistoryOpen}>
        <SheetTrigger asChild>
          <Button variant="ghost" size="sm"><History className="h-4 w-4 mr-1" /> Riwayat</Button>
        </SheetTrigger>
        <SheetContent>
          <SheetHeader><SheetTitle>Riwayat Versi</SheetTitle></SheetHeader>
          <div className="mt-4 space-y-2">
            {list.data?.map((s) => (
              <div key={s.id} className="flex items-center justify-between p-2 rounded border">
                <div>
                  <div className="text-sm font-medium">{s.label ?? `Snapshot #${s.id}`}</div>
                  <div className="text-xs text-muted-foreground">{new Date(s.taken_at).toLocaleString()} • {s.kind}</div>
                </div>
                {canWrite && (
                  <Button variant="outline" size="sm" onClick={() => restore.mutate(s.id)}>Restore</Button>
                )}
              </div>
            ))}
            {list.data?.length === 0 && (
              <div className="text-sm text-muted-foreground text-center py-8">Belum ada snapshot</div>
            )}
          </div>
        </SheetContent>
      </Sheet>

      <Dialog open={saveOpen} onOpenChange={setSaveOpen}>
        <DialogContent>
          <DialogHeader><DialogTitle>Simpan Versi</DialogTitle></DialogHeader>
          <Input placeholder="Label versi (opsional)" value={label} onChange={(e) => setLabel(e.target.value)} />
          <DialogFooter>
            <Button variant="ghost" onClick={() => setSaveOpen(false)}>Batal</Button>
            <Button onClick={() => save.mutate()} disabled={save.isPending}>
              {save.isPending ? "Menyimpan…" : "Simpan"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
```

- [ ] **Step 2: Commit**

```bash
git add web/src/modules/sp3/documents/editor/SnapshotMenu.tsx
git commit -m "feat(web/editor): SnapshotMenu — save versi + history sheet"
```

---

### Task 32: PublishedView component

**Files:**
- Create: `web/src/modules/sp3/documents/editor/PublishedView.tsx`

- [ ] **Step 1: Implement**

```tsx
import { useQuery } from "@tanstack/react-query";
import { useEditor, EditorContent } from "@tiptap/react";
import { editorExtensions } from "./extensions";
import { Badge } from "@/components/ui/badge";
import { getPublishedDocument } from "../api/document";

interface Props { docId: number; }

export function PublishedView({ docId }: Props) {
  const q = useQuery({
    queryKey: ["published", docId],
    queryFn: () => getPublishedDocument(docId),
    retry: false,
  });

  const editor = useEditor({
    extensions: editorExtensions,
    editable: false,
    immediatelyRender: false,
    content: q.data?.content_json ?? "",
  }, [q.data?.content_json]);

  if (q.isLoading) return <div className="p-8 text-center text-muted-foreground">Memuat…</div>;

  if (q.isError) {
    // 404 → not yet published
    return (
      <div className="p-12 text-center">
        <h2 className="text-lg font-semibold">Dokumen belum dipublikasikan</h2>
        <p className="text-sm text-muted-foreground mt-2">
          Versi resmi dokumen ini belum tersedia. Hubungi pemilik dokumen untuk konfirmasi status.
        </p>
      </div>
    );
  }

  const s = q.data!;
  return (
    <div className="space-y-4">
      <Badge variant="outline">
        Versi disetujui • {new Date(s.taken_at).toLocaleDateString()}
        {s.label && <> • {s.label}</>}
      </Badge>
      <div className="prose prose-sm max-w-none">
        <EditorContent editor={editor} />
      </div>
    </div>
  );
}
```

- [ ] **Step 2: Commit**

```bash
git add web/src/modules/sp3/documents/editor/PublishedView.tsx
git commit -m "feat(web/editor): PublishedView — read-only approved version for user-biasa"
```

---

### Task 33: DocumentPage routing logic

**Files:**
- Modify: `web/src/modules/sp3/documents/DocumentPage.tsx` (verify path with `find web/src -name "DocumentPage*"`)

- [ ] **Step 1: Discover the file and current implementation**

Run: `find web/src -name "DocumentPage*"` and read it.

- [ ] **Step 2: Switch by user role**

The page should determine the user's effective role for this document's workspace and render either `<EditorChrome>` (drafter/reviewer/approver/admin) or `<PublishedView>` (user-biasa). The role likely already comes from a useQuery elsewhere — reuse it.

Sketch:

```tsx
import { EditorChrome } from "./editor/EditorChrome";
import { PublishedView } from "./editor/PublishedView";
import { useCurrentUserRole } from "@/modules/sp3/workspace/api/role";   // reuse existing role hook

export function DocumentPage({ docId }: { docId: number }) {
  const role = useCurrentUserRole();   // returns ['drafter'] / ['user'] / etc.

  const isCollabUser = role.data?.some((r) =>
    ["drafter", "admin_sp3", "reviewer", "approver"].includes(r));

  if (role.isLoading) return null;
  if (!isCollabUser) return <PublishedView docId={docId} />;

  return <EditorChrome docId={docId} currentUser={{ name: "..." }} />;
}
```

> Adjust import paths and hook names to match the actual repo conventions.

- [ ] **Step 3: Commit**

```bash
git add web/src/modules/sp3/documents/DocumentPage.tsx
git commit -m "feat(web/documents): route to EditorChrome or PublishedView by role"
```

---

### Task 34: Vite config — proxy /collab WS

**Files:**
- Modify: `web/vite.config.ts`

- [ ] **Step 1: Add proxy entry**

In the `server.proxy` block (create it if missing), add:

```ts
server: {
  proxy: {
    "/api": "http://localhost:8080",
    "/collab": {
      target: "ws://localhost:1234",
      ws: true,
      changeOrigin: true,
      rewrite: (p) => p.replace(/^\/collab/, ""),
    },
  },
},
```

Then set `VITE_COLLAB_WS_URL=ws://localhost:5173/collab` in `web/.env.development` (create it if missing).

- [ ] **Step 2: Commit**

```bash
git add web/vite.config.ts web/.env.development
git commit -m "chore(web/vite): proxy /collab to Hocuspocus :1234 in dev"
```

---

## Phase 6 — E2E Tests

### Task 35: seed-e2e — add multi-role fixture

**Files:**
- Modify: `cmd/seed-e2e/main.go`

- [ ] **Step 1: Identify the current seeder**

Run: `cat cmd/seed-e2e/main.go` — note the existing pattern.

- [ ] **Step 2: Add fixture users for collab tests**

Add (idempotent) to the seeder:
- 6 users: `e2e_drafter1` … `e2e_drafter6`, all with role `drafter` in workspace `e2e_collab_ws`
- 1 `e2e_reviewer` with role `reviewer`
- 1 `e2e_approver` with role `approver`
- 1 `e2e_userbiasa` with role `user`
- 1 dokumen kosong `test-doc` di workspace `e2e_collab_ws`

Reuse helper functions already present.

- [ ] **Step 3: Run seeder**

Run: `go run ./cmd/seed-e2e`
Expected: succeeds, idempotent on repeated run.

- [ ] **Step 4: Commit**

```bash
git add cmd/seed-e2e/main.go
git commit -m "feat(seed-e2e): collab fixtures — 6 drafter + reviewer + approver + user"
```

---

### Task 36: E2E spec — realtime sync

**Files:**
- Create: `web/tests/collab-realtime.spec.ts`

- [ ] **Step 1: Write the spec**

```ts
import { test, expect, type Page } from "@playwright/test";
import { loginAs, openTestDoc } from "./helpers/collab";

test("two editors see each other's keystrokes in <500ms", async ({ browser }) => {
  const ctxA = await browser.newContext();
  const ctxB = await browser.newContext();
  const a = await ctxA.newPage();
  const b = await ctxB.newPage();

  await loginAs(a, "e2e_drafter1");
  await loginAs(b, "e2e_drafter2");

  await openTestDoc(a);
  await openTestDoc(b);

  await a.locator(".ProseMirror").click();
  await a.keyboard.type("Halo dunia ");

  await expect(b.locator(".ProseMirror")).toContainText("Halo dunia", { timeout: 2000 });

  await ctxA.close(); await ctxB.close();
});
```

- [ ] **Step 2: Create the helper file**

Create `web/tests/helpers/collab.ts`:

```ts
import type { Page } from "@playwright/test";

export async function loginAs(page: Page, username: string) {
  await page.goto("/login");
  await page.fill('input[name="username"]', username);
  await page.fill('input[name="password"]', "e2e_pass");    // seeder uses uniform password
  await page.click('button[type="submit"]');
  await page.waitForURL(/\/sp3/);
}

export async function openTestDoc(page: Page) {
  // Navigate to the seeded test doc. Adjust based on real route shape.
  await page.goto("/sp3/workspaces/e2e_collab_ws/documents/test-doc");
  await page.waitForSelector(".ProseMirror", { state: "visible" });
}
```

- [ ] **Step 3: Run**

Boot stack:
```bash
docker compose up -d postgres collab
make web-embed
go run ./cmd/server &
cd web && npx playwright test tests/collab-realtime.spec.ts
```
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add web/tests/collab-realtime.spec.ts web/tests/helpers/collab.ts
git commit -m "test(e2e): collab realtime sync between two editors"
```

---

### Task 37: E2E spec — editor quota

**Files:**
- Create: `web/tests/collab-quota.spec.ts`

- [ ] **Step 1: Write the spec**

```ts
import { test, expect } from "@playwright/test";
import { loginAs, openTestDoc } from "./helpers/collab";

test("6th drafter becomes viewer; freeing a slot allows upgrade", async ({ browser }) => {
  const ctxs = await Promise.all(Array.from({ length: 6 }).map(() => browser.newContext()));
  const pages = await Promise.all(ctxs.map(c => c.newPage()));

  for (let i = 0; i < 6; i++) await loginAs(pages[i], `e2e_drafter${i + 1}`);
  for (const p of pages) await openTestDoc(p);

  // The first 5 land as editor; the 6th as viewer (toast / banner with text "viewer").
  for (let i = 0; i < 5; i++) {
    await expect(pages[i].getByText(/Tersambung/)).toBeVisible({ timeout: 5000 });
  }
  await expect(pages[5].getByText(/Melihat/)).toBeVisible({ timeout: 5000 });

  // Close one editor's window → 6th gets a chance to upgrade on re-attempt.
  await ctxs[0].close();
  await pages[5].reload();
  await expect(pages[5].getByText(/Tersambung/)).toBeVisible({ timeout: 8000 });

  for (const c of ctxs.slice(1)) await c.close();
});
```

- [ ] **Step 2: Run + Commit**

```bash
cd web && npx playwright test tests/collab-quota.spec.ts
git add web/tests/collab-quota.spec.ts
git commit -m "test(e2e): editor quota — 6th becomes viewer, upgrade after slot frees"
```

---

### Task 38: E2E spec — viewer role (reviewer)

**Files:**
- Create: `web/tests/collab-viewer.spec.ts`

- [ ] **Step 1: Write the spec**

```ts
import { test, expect } from "@playwright/test";
import { loginAs, openTestDoc } from "./helpers/collab";

test("reviewer joins as viewer and sees drafter's edits", async ({ browser }) => {
  const ctxA = await browser.newContext();
  const ctxR = await browser.newContext();
  const drafter = await ctxA.newPage();
  const reviewer = await ctxR.newPage();

  await loginAs(drafter, "e2e_drafter1");
  await loginAs(reviewer, "e2e_reviewer");
  await openTestDoc(drafter);
  await openTestDoc(reviewer);

  await expect(reviewer.getByText(/Melihat/)).toBeVisible({ timeout: 5000 });

  await drafter.locator(".ProseMirror").click();
  await drafter.keyboard.type("Catatan review ");

  await expect(reviewer.locator(".ProseMirror")).toContainText("Catatan review", { timeout: 3000 });
  // Reviewer's editor must remain non-editable
  await reviewer.locator(".ProseMirror").click();
  await reviewer.keyboard.type("should not appear");
  await expect(drafter.locator(".ProseMirror")).not.toContainText("should not appear");

  await ctxA.close(); await ctxR.close();
});
```

- [ ] **Step 2: Run + Commit**

```bash
cd web && npx playwright test tests/collab-viewer.spec.ts
git add web/tests/collab-viewer.spec.ts
git commit -m "test(e2e): reviewer joins as live viewer, cannot write"
```

---

### Task 39: E2E spec — user-biasa published view

**Files:**
- Create: `web/tests/collab-published.spec.ts`

- [ ] **Step 1: Write the spec**

```ts
import { test, expect } from "@playwright/test";
import { loginAs } from "./helpers/collab";

test("user-biasa sees published-only view, no WebSocket opened", async ({ page }) => {
  await loginAs(page, "e2e_userbiasa");

  const wsConnects: string[] = [];
  page.on("websocket", (ws) => wsConnects.push(ws.url()));

  await page.goto("/sp3/workspaces/e2e_collab_ws/documents/test-doc");
  // No approved snapshot in fixtures → empty state
  await expect(page.getByText(/belum dipublikasikan/i)).toBeVisible({ timeout: 5000 });

  // Wait a bit to confirm no WS is opened
  await page.waitForTimeout(1500);
  expect(wsConnects.filter(u => u.includes("collab"))).toHaveLength(0);
});
```

- [ ] **Step 2: Run + Commit**

```bash
cd web && npx playwright test tests/collab-published.spec.ts
git add web/tests/collab-published.spec.ts
git commit -m "test(e2e): user-biasa sees published-only view; no WS connection"
```

---

### Task 40: E2E spec — snapshot save + restore

**Files:**
- Create: `web/tests/collab-snapshot.spec.ts`

- [ ] **Step 1: Write the spec**

```ts
import { test, expect } from "@playwright/test";
import { loginAs, openTestDoc } from "./helpers/collab";

test("save snapshot with label, restore reverts content", async ({ page }) => {
  await loginAs(page, "e2e_drafter1");
  await openTestDoc(page);

  await page.locator(".ProseMirror").click();
  await page.keyboard.type("Versi pertama. ");

  await page.getByRole("button", { name: /Simpan Versi/i }).click();
  await page.getByPlaceholder(/Label versi/i).fill("v1");
  await page.getByRole("button", { name: /^Simpan$/ }).click();

  await page.keyboard.type("Tambahan setelah snapshot. ");
  await expect(page.locator(".ProseMirror")).toContainText("Tambahan setelah snapshot");

  await page.getByRole("button", { name: /Riwayat/i }).click();
  await page.getByText("v1").waitFor();
  await page.getByRole("button", { name: /Restore/i }).first().click();

  // After reload triggered by restore, content matches snapshot
  await expect(page.locator(".ProseMirror")).toContainText("Versi pertama", { timeout: 5000 });
  await expect(page.locator(".ProseMirror")).not.toContainText("Tambahan setelah snapshot");
});
```

- [ ] **Step 2: Run + Commit**

```bash
cd web && npx playwright test tests/collab-snapshot.spec.ts
git add web/tests/collab-snapshot.spec.ts
git commit -m "test(e2e): snapshot save + restore round-trip"
```

---

### Task 41: E2E spec — permission deny (non-member)

**Files:**
- Create: `web/tests/collab-deny.spec.ts`

- [ ] **Step 1: Write the spec**

```ts
import { test, expect } from "@playwright/test";
import { loginAs } from "./helpers/collab";

test("non-member of workspace gets denied access", async ({ page }) => {
  // Login as a user not in e2e_collab_ws. Use the human admin from main seeder
  // who is NOT seeded into this collab workspace.
  await loginAs(page, "admin");
  await page.goto("/sp3/workspaces/e2e_collab_ws/documents/test-doc");

  await expect(page.getByText(/Akses ditolak|forbidden/i)).toBeVisible({ timeout: 5000 });
});
```

- [ ] **Step 2: Run + Commit**

```bash
cd web && npx playwright test tests/collab-deny.spec.ts
git add web/tests/collab-deny.spec.ts
git commit -m "test(e2e): non-member denied access banner"
```

---

### Task 42: E2E spec — disconnect recovery

**Files:**
- Create: `web/tests/collab-recovery.spec.ts`

- [ ] **Step 1: Write the spec**

```ts
import { test, expect } from "@playwright/test";
import { loginAs, openTestDoc } from "./helpers/collab";
import { execSync } from "node:child_process";

test("FE reconnects after collab container restart, edits persist", async ({ page }) => {
  await loginAs(page, "e2e_drafter1");
  await openTestDoc(page);
  await page.locator(".ProseMirror").click();
  await page.keyboard.type("Before restart. ");
  await expect(page.locator(".ProseMirror")).toContainText("Before restart.");

  // Restart collab container
  execSync("docker compose restart collab", { stdio: "ignore" });

  // FE should show reconnecting → tersambung
  await page.waitForTimeout(3000);
  await page.keyboard.type("After restart. ");
  await expect(page.locator(".ProseMirror")).toContainText("After restart.", { timeout: 10000 });
});
```

> This test mutates docker state; only run locally (not in CI) unless CI is configured to allow it. Skip CI via `test.skip(!!process.env.CI, ...)` if needed.

- [ ] **Step 2: Run + Commit**

```bash
cd web && npx playwright test tests/collab-recovery.spec.ts
git add web/tests/collab-recovery.spec.ts
git commit -m "test(e2e): FE reconnects after collab restart"
```

---

## Phase 7 — Wire-up and Smoke

### Task 43: Makefile + README updates

**Files:**
- Modify: `Makefile`
- Modify: `README.md`

- [ ] **Step 1: Add e2e-collab target to Makefile**

Append:

```makefile
.PHONY: e2e-collab

# Full E2E run for collab specs. Brings up everything fresh.
e2e-collab: db-up collab-build collab-up web-embed
	@echo "Run server in another terminal: go run ./cmd/server"
	@echo "Then: cd web && npx playwright test tests/collab-*.spec.ts"
```

- [ ] **Step 2: Update README quickstart section**

Add a "Collab service" subsection right after the Postgres start step:

```markdown
### Collab (Hocuspocus)

The real-time editor uses a Hocuspocus sidecar. Set up once:

```powershell
$env:COLLAB_PG_PASSWORD = "..."
$env:COLLAB_INTERNAL_TOKEN = "..."
docker compose up -d collab
```

Once running, the React app's `useCollabDoc` hook connects via Vite proxy at `/collab`.
```

- [ ] **Step 3: Commit**

```bash
git add Makefile README.md
git commit -m "docs: collab service quickstart + make target"
```

---

### Task 44: Final integration smoke

**Files:** none (manual verification + commit message only)

- [ ] **Step 1: Bring everything up fresh**

```bash
docker compose down -v
docker compose up -d postgres
make migrate
make seed
go run ./cmd/seed-e2e
make collab-build
make collab-up
make web-embed
go run ./cmd/server &
```

- [ ] **Step 2: Open browser, manually verify**

- Login as `e2e_drafter1`
- Navigate to test-doc
- Type text — confirm cursor highlights
- Open same doc in second browser as `e2e_drafter2`
- Verify text sync
- Click "Simpan Versi", label "smoke", confirm history shows it
- Logout, login as `e2e_userbiasa`, open same doc — confirm "belum dipublikasikan"

- [ ] **Step 3: If all green, commit summary**

If commits have piled into a logical group, no extra commit needed. If smoke uncovered issues, fix in additional small commits referencing this task.

---

## Self-Review (run before handoff)

**Spec coverage:** Each spec section maps to tasks:
- Section 1 Architecture → Tasks 8, 22, 26 (mounting points)
- Section 2 Data Model → Tasks 1, 10, 11
- Section 3 Permissions → Tasks 5, 6, 7, 8, 18
- Section 4 Backend → Tasks 10–15, 9 (mount)
- Section 5 Frontend → Tasks 24–34
- Section 6 Hocuspocus → Tasks 16–23
- Section 7 Migration → Tasks 1, 2, 35
- Section 8 Testing → Tasks 3, 5, 6, 15, 18, 19, 36–42
- Section 9 Out of Scope → respected (workflow approval, OJK UI, retention, auto-snapshot, multi-instance all deferred)

**Placeholder check:** A few TODO-shaped notes remain — they are intentional implementer-guidance about reusing existing fixture patterns. Acceptable per skill rules (they tell the engineer where to look, not "TBD").

**Type consistency:** `Snapshot`, `SnapshotSummary`, `DocumentLoad`, `CreateSnapshotInput`, `Materializer`, `CollabVerification`, `MaxConcurrentEditors`, `decideMode` — all defined once and used consistently in later tasks.
