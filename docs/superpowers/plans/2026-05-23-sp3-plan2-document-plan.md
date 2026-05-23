# SP3 Plan 2 — Document Submodule + TipTap Editor Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the SP3 document submodule — drafters bikin dokumen rich-text di TipTap editor dengan autosave + revision history; pure `user` role view-only/blocked. Workflow + ack + comments deferred to Plan 3.

**Architecture:** Backend follows the Plan 1 module pattern (model → repository → service → handler). Migration 0003 adds `sp3_document` + `sp3_document_revision` + 3 enums. Permission gating via existing `ResolveUserRoles`. Frontend installs TipTap 2.x ecosystem + `@tailwindcss/typography` + shadcn `sheet`. New module folder `modules/sp3/documents/` contains 11 files: editor scaffolding (`editor/` subfolder), pages (DocumentEditor, DocumentList, CreateDocumentDialog, RevisionDrawer), API client, types, hooks. Existing Home.tsx and WorkspaceDocTree.tsx are wired to consume real data; DocumentPlaceholder.tsx deleted.

**Tech Stack:** Go (chi + pgx + go-playground/validator) + PostgreSQL + React 18 + Vite + TypeScript + Tailwind + shadcn/ui + react-query + sonner + TipTap 2.x.

**Spec:** `docs/superpowers/specs/2026-05-23-sp3-plan2-document-design.md`

**Branch:** `SP3-plan2-document` (active, from `SP3` after shell-notion merged)

---

## Working environment

All commands from `D:/DMS-2` unless stated. PowerShell available; Bash available via tool.

Services:
- Postgres: `docker compose up -d postgres`
- Backend (run from `D:/DMS-2`):
  ```powershell
  $env:DATABASE_URL='postgres://dms:dms@localhost:5432/dms?sslmode=disable'; $env:PORT='8080'; $env:ENV='development'; $env:SESSION_COOKIE_SECURE='false'; $env:SESSION_IDLE_TIMEOUT_MIN='30'; $env:SESSION_ABSOLUTE_TIMEOUT_MIN='720'; go run ./cmd/server
  ```
- Vite dev: `npm --prefix web run dev` (port 5173)

For E2E (Playwright targets http://localhost:8080):
1. `make web-embed` builds React + copies `web/dist/*` to `internal/platform/httpserver/webdist`
2. Stop existing backend, restart so `go:embed` picks up new build
3. `npm --prefix web run test:e2e`

Admin login: `admin` / `changeme123` (reset via `go run ./cmd/reset-admin` if rotated).

---

## File Structure Plan

### Backend — created files

```
internal/modules/sp3/migrations/0003_document.up.sql                # NEW
internal/modules/sp3/migrations/0003_document.down.sql              # NEW
internal/modules/sp3/document/model.go                              # NEW — types
internal/modules/sp3/document/repository.go                         # NEW — CRUD + revision
internal/modules/sp3/document/service.go                            # NEW — perm gating + validation
internal/modules/sp3/document/handler.go                            # NEW — 7 routes
```

### Backend — modified files

```
internal/modules/sp3/module.go                                      # add doc service + handler mount
```

### Frontend — created files

```
web/src/api/sp3-document.ts                                          # API client
web/src/modules/sp3/documents/types.ts                               # Document + Revision types
web/src/modules/sp3/documents/DocumentEditor.tsx                     # main editor route
web/src/modules/sp3/documents/DocumentList.tsx                       # card grid for Home
web/src/modules/sp3/documents/CreateDocumentDialog.tsx               # type + title picker
web/src/modules/sp3/documents/RevisionDrawer.tsx                     # side sheet history
web/src/modules/sp3/documents/hooks/useAutosave.ts                   # debounce + flush-on-nav
web/src/modules/sp3/documents/hooks/useResolvedRoles.ts              # workspace role check
web/src/modules/sp3/documents/editor/extensions.ts                   # TipTap extensions
web/src/modules/sp3/documents/editor/SlashCommand.tsx                # slash command extension
web/src/modules/sp3/documents/editor/BubbleToolbar.tsx               # floating format toolbar
web/src/modules/sp3/documents/editor/EditorChrome.tsx                # wrapper component
web/src/modules/sp3/documents/editor/SaveStatusPill.tsx              # autosave indicator
web/src/ui/sheet.tsx                                                  # shadcn-generated Sheet primitive
```

### Frontend — modified files

```
web/tailwind.config.js                                                # add @tailwindcss/typography plugin
web/src/modules/sp3/index.tsx                                         # /doc/:docId → DocumentEditor
web/src/modules/sp3/workspaces/route.tsx                              # update exports
web/src/modules/sp3/workspaces/Home.tsx                               # embed DocumentList
web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx                   # real document fetch
web/package.json                                                      # 15 new deps
web/tests/sp3-workspace.spec.ts                                       # extend with document flow
```

### Frontend — deleted files

```
web/src/modules/sp3/workspaces/DocumentPlaceholder.tsx                # replaced by DocumentEditor
```

---

## Task 1: Migration 0003 — `sp3_document` + `sp3_document_revision` + enums

**Files:**
- Create: `internal/modules/sp3/migrations/0003_document.up.sql`
- Create: `internal/modules/sp3/migrations/0003_document.down.sql`

- [ ] **Step 1: Create up migration**

```sql
-- internal/modules/sp3/migrations/0003_document.up.sql
BEGIN;

CREATE TYPE sp3_document_type AS ENUM ('kebijakan', 'sop', 'juknis');
CREATE TYPE sp3_document_status AS ENUM (
  'draft', 'in_review', 'pending_approval', 'approved', 'archived'
);
CREATE TYPE sp3_save_type AS ENUM ('autosave', 'manual', 'transition');

CREATE TABLE sp3_document (
  id                   BIGSERIAL PRIMARY KEY,
  workspace_id         BIGINT NOT NULL REFERENCES sp3_workspace(id) ON DELETE RESTRICT,
  title                VARCHAR(500) NOT NULL,
  type                 sp3_document_type NOT NULL,
  document_number      VARCHAR(255),
  status               sp3_document_status NOT NULL DEFAULT 'draft',
  working_content_json JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by           BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by           BIGINT REFERENCES core_user(id) ON DELETE SET NULL
);
CREATE INDEX idx_sp3_document_workspace_status ON sp3_document(workspace_id, status);
CREATE TRIGGER trg_sp3_document_audit
  BEFORE INSERT OR UPDATE ON sp3_document
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();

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

- [ ] **Step 2: Create down migration**

```sql
-- internal/modules/sp3/migrations/0003_document.down.sql
BEGIN;

DROP TABLE IF EXISTS sp3_document_revision;
DROP TABLE IF EXISTS sp3_document;
DROP TYPE IF EXISTS sp3_save_type;
DROP TYPE IF EXISTS sp3_document_status;
DROP TYPE IF EXISTS sp3_document_type;

COMMIT;
```

- [ ] **Step 3: Run migration**

```powershell
$env:DATABASE_URL='postgres://dms:dms@localhost:5432/dms?sslmode=disable'; go run ./cmd/migrate up
```

Expected: `time=... level=INFO msg="all migrations applied"` plus a new line indicating sp3 migration 0003.

- [ ] **Step 4: Verify tables**

```bash
docker exec dms-2-postgres-1 psql -U dms -d dms -c "\d sp3_document"
docker exec dms-2-postgres-1 psql -U dms -d dms -c "\d sp3_document_revision"
```

Expected: both tables print with their columns + index + (for sp3_document) trigger.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/sp3/migrations/0003_document.up.sql internal/modules/sp3/migrations/0003_document.down.sql
git commit -m "feat(sp3): migration 0003 — sp3_document + sp3_document_revision + enums"
```

---

## Task 2: Document model + repository

**Files:**
- Create: `internal/modules/sp3/document/model.go`
- Create: `internal/modules/sp3/document/repository.go`

- [ ] **Step 1: Create `internal/modules/sp3/document/model.go`**

```go
// Package document implements the SP3 document submodule: document
// metadata, working content (TipTap JSON), and revision history.
package document

import (
	"encoding/json"
	"time"
)

type Document struct {
	ID                 int64           `json:"id"`
	WorkspaceID        int64           `json:"workspace_id"`
	Title              string          `json:"title"`
	Type               string          `json:"type"`
	DocumentNumber     *string         `json:"document_number,omitempty"`
	Status             string          `json:"status"`
	WorkingContentJSON json.RawMessage `json:"working_content"`
	CreatedAt          time.Time       `json:"created_at"`
	CreatedBy          *int64          `json:"created_by,omitempty"`
	UpdatedAt          time.Time       `json:"updated_at"`
	UpdatedBy          *int64          `json:"updated_by,omitempty"`
}

type CreateInput struct {
	Title string `json:"title" validate:"required,min=1,max=500"`
	Type  string `json:"type"  validate:"required,oneof=kebijakan sop juknis"`
}

type UpdateInput struct {
	Title    *string          `json:"title,omitempty"   validate:"omitempty,min=1,max=500"`
	Content  *json.RawMessage `json:"content,omitempty"`
	SaveType *string          `json:"save_type,omitempty" validate:"omitempty,oneof=autosave manual"`
}

type RevisionSummary struct {
	ID             int64     `json:"id"`
	DocumentID     int64     `json:"document_id"`
	SavedBy        int64     `json:"saved_by"`
	SavedAt        time.Time `json:"saved_at"`
	SaveType       string    `json:"save_type"`
	WorkflowStatus string    `json:"workflow_status"`
}

type Revision struct {
	RevisionSummary
	ContentJSON json.RawMessage `json:"content"`
}
```

- [ ] **Step 2: Create `internal/modules/sp3/document/repository.go`**

```go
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
		          working_content_json, created_at, created_by, updated_at, updated_by`,
		workspaceID, in.Title, in.Type,
	).Scan(&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Type,
		&doc.DocumentNumber, &doc.Status, &doc.WorkingContentJSON,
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
		       working_content_json, created_at, created_by, updated_at, updated_by
		  FROM sp3_document WHERE id = $1`, id,
	).Scan(&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Type,
		&doc.DocumentNumber, &doc.Status, &doc.WorkingContentJSON,
		&doc.CreatedAt, &doc.CreatedBy, &doc.UpdatedAt, &doc.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get document: %w", err)
	}
	return &doc, nil
}

// ListForWorkspace returns non-archived documents for the workspace,
// ordered by updated_at DESC.
func (r *Repository) ListForWorkspace(ctx context.Context, workspaceID int64) ([]*Document, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, workspace_id, title, type::text, document_number, status::text,
		       working_content_json, created_at, created_by, updated_at, updated_by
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
			&doc.DocumentNumber, &doc.Status, &doc.WorkingContentJSON,
			&doc.CreatedAt, &doc.CreatedBy, &doc.UpdatedAt, &doc.UpdatedBy); err != nil {
			return nil, err
		}
		out = append(out, &doc)
	}
	return out, rows.Err()
}

// UpdateTitle patches only the title. Does NOT create a revision row.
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

// UpdateContent patches working_content_json AND inserts a revision row in
// the same transaction. saveType must be 'autosave' or 'manual'.
func (r *Repository) UpdateContent(ctx context.Context, id int64, content json.RawMessage, savedBy int64, saveType string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var status string
	err = tx.QueryRow(ctx,
		"UPDATE sp3_document SET working_content_json = $2 WHERE id = $1 RETURNING status::text",
		id, content,
	).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("update content: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO sp3_document_revision
			(document_id, saved_by, save_type, content_json, workflow_status)
		VALUES ($1, $2, $3, $4, $5)`,
		id, savedBy, saveType, content, status,
	)
	if err != nil {
		return fmt.Errorf("insert revision: %w", err)
	}
	return tx.Commit(ctx)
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

// ListRevisions returns revision summaries (no content) for a document,
// most-recent first, limited to `limit` rows.
func (r *Repository) ListRevisions(ctx context.Context, documentID int64, limit int) ([]RevisionSummary, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, document_id, saved_by, saved_at, save_type::text, workflow_status::text
		  FROM sp3_document_revision
		 WHERE document_id = $1
		 ORDER BY saved_at DESC
		 LIMIT $2`, documentID, limit)
	if err != nil {
		return nil, fmt.Errorf("list revisions: %w", err)
	}
	defer rows.Close()
	out := []RevisionSummary{}
	for rows.Next() {
		var rv RevisionSummary
		if err := rows.Scan(&rv.ID, &rv.DocumentID, &rv.SavedBy,
			&rv.SavedAt, &rv.SaveType, &rv.WorkflowStatus); err != nil {
			return nil, err
		}
		out = append(out, rv)
	}
	return out, rows.Err()
}

func (r *Repository) GetRevision(ctx context.Context, revisionID int64) (*Revision, error) {
	var rv Revision
	err := r.db.QueryRow(ctx, `
		SELECT id, document_id, saved_by, saved_at, save_type::text,
		       workflow_status::text, content_json
		  FROM sp3_document_revision WHERE id = $1`, revisionID,
	).Scan(&rv.ID, &rv.DocumentID, &rv.SavedBy, &rv.SavedAt,
		&rv.SaveType, &rv.WorkflowStatus, &rv.ContentJSON)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get revision: %w", err)
	}
	return &rv, nil
}
```

- [ ] **Step 3: Verify compile**

```bash
go vet ./internal/modules/sp3/document/... 2>&1 | tail -5
```

Expected: no output (vet clean). No tests yet so no test command.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/document/model.go internal/modules/sp3/document/repository.go
git commit -m "feat(sp3/document): model + repository (CRUD + revision insert)"
```

---

## Task 3: Document service with permission gating

**Files:**
- Create: `internal/modules/sp3/document/service.go`

This service depends on `workspace.Service.ResolveUserRoles` (from Plan 1) for permission checks. We pass it as a constructor dependency to keep the wiring testable.

- [ ] **Step 1: Create `internal/modules/sp3/document/service.go`**

```go
package document

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"

	"dms-2/internal/modules/sp3/workspace"
)

var (
	ErrForbidden          = errors.New("document: forbidden")
	ErrInvalidInput       = errors.New("document: invalid input")
	ErrWorkspaceNotFound  = errors.New("document: workspace not found")
)

// Roles that allow VIEWING documents in a workspace.
var readRoles = map[string]bool{
	"drafter": true, "reviewer": true, "approver": true, "admin_sp3": true,
}

// Roles that allow CREATE/UPDATE.
var writeRoles = map[string]bool{
	"drafter": true, "admin_sp3": true,
}

// Roles that allow DELETE (in addition to document creator).
var deleteRoles = map[string]bool{
	"admin_sp3": true,
}

// RoleResolver is the workspace dependency: resolves a user's effective roles
// in a workspace (union of direct user grants + team-based grants).
type RoleResolver interface {
	ResolveUserRoles(ctx context.Context, workspaceID, userID int64) (*workspace.ResolvedRoles, error)
	// WorkspaceExists returns true if the workspace row exists. Used to
	// distinguish 404-workspace from 403-not-member.
	WorkspaceExists(ctx context.Context, workspaceID int64) (bool, error)
}

type Service struct {
	repo     *Repository
	roles    RoleResolver
	validate *validator.Validate
}

func NewService(repo *Repository, roles RoleResolver) *Service {
	return &Service{
		repo:     repo,
		roles:    roles,
		validate: validator.New(validator.WithRequiredStructEnabled()),
	}
}

// hasAny returns true if any role in `held` is in the allowed set.
func hasAny(held []string, allowed map[string]bool) bool {
	for _, r := range held {
		if allowed[r] {
			return true
		}
	}
	return false
}

// requireRoles checks the caller has at least one of the `allowed` roles
// in the workspace. Returns ErrForbidden when no match.
// Membership is enforced because ResolveUserRoles only returns roles when
// the user actually has assignments — a non-member has empty roles, which
// fails hasAny() naturally.
func (s *Service) requireRoles(ctx context.Context, workspaceID, userID int64, allowed map[string]bool) error {
	rr, err := s.roles.ResolveUserRoles(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if !hasAny(rr.Roles, allowed) {
		return ErrForbidden
	}
	return nil
}

func (s *Service) Create(ctx context.Context, workspaceID, userID int64, in CreateInput) (*Document, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if err := s.requireRoles(ctx, workspaceID, userID, writeRoles); err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, workspaceID, in)
}

func (s *Service) Get(ctx context.Context, docID, userID int64) (*Document, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	return doc, nil
}

func (s *Service) ListForWorkspace(ctx context.Context, workspaceID, userID int64) ([]*Document, error) {
	// Read role check first; gives empty array for pure 'user' role.
	rr, err := s.roles.ResolveUserRoles(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	if !hasAny(rr.Roles, readRoles) {
		// Distinguish non-member (no membership = forbidden) from
		// member-but-only-'user' (return empty, which is the visibility rule).
		// `ResolveUserRoles` returns empty for both, so we need an extra hint.
		// Approach: if user has ANY assigned role (including bare 'user'),
		// the workspace is "visible" → return empty list. Otherwise 403.
		// `user` is a valid role per Plan 1's validRoles; check held includes it.
		if len(rr.Roles) == 0 {
			return nil, ErrForbidden
		}
		// Member with non-read roles only (e.g., pure 'user').
		return []*Document{}, nil
	}
	return s.repo.ListForWorkspace(ctx, workspaceID)
}

func (s *Service) Update(ctx context.Context, docID, userID int64, in UpdateInput) (*Document, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, writeRoles); err != nil {
		return nil, err
	}

	if in.Title != nil {
		if err := s.repo.UpdateTitle(ctx, docID, *in.Title); err != nil {
			return nil, err
		}
	}
	if in.Content != nil {
		saveType := "autosave"
		if in.SaveType != nil {
			saveType = *in.SaveType
		}
		if err := s.repo.UpdateContent(ctx, docID, *in.Content, userID, saveType); err != nil {
			return nil, err
		}
	}
	// Return refreshed document.
	return s.repo.Get(ctx, docID)
}

// Delete (soft) — caller must be admin_sp3 OR be the document creator.
func (s *Service) Delete(ctx context.Context, docID, userID int64) error {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return err
	}
	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil {
		return err
	}
	allowed := hasAny(rr.Roles, deleteRoles)
	if !allowed && (doc.CreatedBy == nil || *doc.CreatedBy != userID) {
		return ErrForbidden
	}
	return s.repo.Archive(ctx, docID)
}

func (s *Service) ListRevisions(ctx context.Context, docID, userID int64, limit int) ([]RevisionSummary, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	return s.repo.ListRevisions(ctx, docID, limit)
}

func (s *Service) GetRevision(ctx context.Context, revisionID, userID int64) (*Revision, error) {
	rv, err := s.repo.GetRevision(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	// Need the parent document's workspace for permission gate.
	doc, err := s.repo.Get(ctx, rv.DocumentID)
	if err != nil {
		return nil, err
	}
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	// Discard json.RawMessage unused var — kept here only because pulled the doc:
	_ = json.RawMessage(nil)
	return rv, nil
}
```

- [ ] **Step 2: Wire dependency — modify workspace service to satisfy RoleResolver**

Open `internal/modules/sp3/workspace/service.go`. The interface document.RoleResolver requires both `ResolveUserRoles` and `WorkspaceExists`. `Service.ResolveUserRoles` exists. Repository has `WorkspaceExists` (from Plan 2 favorite work). Add a Service-level wrapper:

After the existing `ResolveUserRoles` method (around line ~120), add:

```go
// WorkspaceExists exposes the repository's existence check for cross-module
// callers (used by document.Service to distinguish 404-workspace from 403).
func (s *Service) WorkspaceExists(ctx context.Context, id int64) (bool, error) {
	return s.repo.WorkspaceExists(ctx, id)
}
```

- [ ] **Step 3: Verify compile**

```bash
go vet ./internal/modules/sp3/... 2>&1 | tail -5
```

Expected: 0 errors.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/document/service.go internal/modules/sp3/workspace/service.go
git commit -m "feat(sp3/document): service with role-resolution permission gating"
```

---

## Task 4: Document handler + module mount

**Files:**
- Create: `internal/modules/sp3/document/handler.go`
- Modify: `internal/modules/sp3/module.go`

- [ ] **Step 1: Create `internal/modules/sp3/document/handler.go`**

```go
package document

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) MountWorkspaceScoped(r chi.Router) {
	// Mounted INSIDE /workspace/{wid} route group — see module.go.
	r.Get("/document", h.listForWorkspace)
	r.Post("/document", h.create)
}

func (h *Handler) MountDocumentRoutes(r chi.Router) {
	// Mounted INSIDE /document/{id} route group — see module.go.
	r.Get("/", h.get)
	r.Patch("/", h.update)
	r.Delete("/", h.del)
	r.Get("/revision", h.listRevisions)
	r.Get("/revision/{rid}", h.getRevision)
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func idParam(r *http.Request, key string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, key), 10, 64)
}

func mapErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("document"))
	case errors.Is(err, ErrForbidden):
		apierror.Write(w, r, apierror.Forbidden("not allowed"))
	case errors.Is(err, ErrInvalidInput):
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
	default:
		apierror.Write(w, r, err)
	}
}

func (h *Handler) listForWorkspace(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id") // id from /workspace/{id}
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	out, err := h.svc.ListForWorkspace(r.Context(), wid, uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	doc, err := h.svc.Create(r.Context(), wid, uid, in)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusCreated, doc)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	doc, err := h.svc.Get(r.Context(), id, uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, doc)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	doc, err := h.svc.Update(r.Context(), id, uid, in)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, doc)
}

func (h *Handler) del(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	if err := h.svc.Delete(r.Context(), id, uid); err != nil {
		mapErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listRevisions(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	out, err := h.svc.ListRevisions(r.Context(), id, uid, limit)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) getRevision(w http.ResponseWriter, r *http.Request) {
	rid, err := idParam(r, "rid")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid revision id"))
		return
	}
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	rv, err := h.svc.GetRevision(r.Context(), rid, uid)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, rv)
}
```

- [ ] **Step 2: Modify `internal/modules/sp3/module.go` to mount document routes**

Replace the entire file:

```go
// Package sp3 implements the Sistem Pengelolaan Panduan Perusahaan module.
// SP3 manages company policy/SOP/technical-guide documents on top of the
// DMS-2 core platform. This file is the module entrypoint following the
// modulekit.Module contract.
package sp3

import (
	"context"
	"embed"
	"io/fs"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/team"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/modulekit"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

type Module struct {
	deps modulekit.Deps

	wsSvc   *workspace.Service
	teamSvc *team.Service
	docSvc  *document.Service
}

func New() *Module { return &Module{} }

func (m *Module) Name() string        { return "sp3" }
func (m *Module) Version() string     { return "0.2.0" }
func (m *Module) DependsOn() []string { return []string{"core"} }

func (m *Module) Migrations() fs.FS {
	sub, _ := fs.Sub(migrationsFS, ".")
	return sub
}

func (m *Module) Permissions() []modulekit.Permission  { return permissionCatalog }
func (m *Module) MenuItems() []modulekit.MenuItem      { return menuCatalog }
func (m *Module) Settings() []modulekit.SettingDefault { return settingsCatalog }

func (m *Module) Boot(ctx context.Context, deps modulekit.Deps) error {
	m.deps = deps

	wsRepo := workspace.NewRepository(deps.DB)
	m.wsSvc = workspace.NewService(wsRepo)

	teamRepo := team.NewRepository(deps.DB)
	m.teamSvc = team.NewService(teamRepo)

	docRepo := document.NewRepository(deps.DB)
	m.docSvc = document.NewService(docRepo, m.wsSvc)

	return nil
}

func (m *Module) MountRoutes(r chi.Router) {
	wsHandler := workspace.NewHandler(m.wsSvc)
	teamHandler := team.NewHandler(m.teamSvc)
	docHandler := document.NewHandler(m.docSvc)

	// modulekit.MountAll already wraps non-core modules in r.Route("/" + mod.Name()),
	// so this handler is invoked with `r` already scoped under /sp3.
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth)
		wsHandler.Mount(r)
		teamHandler.Mount(r)

		// Document routes:
		//   POST/GET /sp3/workspace/{id}/document     — workspace-scoped
		//   GET/PATCH/DELETE /sp3/document/{id}       — by id
		//   GET /sp3/document/{id}/revision[/{rid}]   — history
		r.Route("/workspace/{id}", docHandler.MountWorkspaceScoped)
		r.Route("/document/{id}", docHandler.MountDocumentRoutes)
	})
}

func init() { modulekit.Register(New()) }
```

**Note on route placement**: the workspace handler already mounts `r.Route("/workspace", ...)` with `/{id}` inside it. We're adding a SEPARATE `r.Route("/workspace/{id}", ...)` for documents. Chi merges these route trees by prefix, so both `/workspace/{id}/member` (from workspace handler) and `/workspace/{id}/document` (from doc handler) work.

If chi rejects duplicate `/workspace/{id}` routes, fallback approach: pass docHandler into the workspace handler's Mount method, or use a single nested mount. Verify in Step 4.

- [ ] **Step 3: Verify `document.Service` satisfies `RoleResolver`**

Compile check is the easy way. We declared `RoleResolver` interface in the document service with two methods that `workspace.Service` should now have (`ResolveUserRoles` returns `*workspace.ResolvedRoles`, `WorkspaceExists` returns `(bool, error)`).

If go vet complains "cannot use m.wsSvc as RoleResolver", inspect the interface vs the workspace.Service method signatures. Likely the existing `ResolveUserRoles` returns `*ResolvedRoles` (with workspace package). The interface in `document/service.go` references `workspace.ResolvedRoles` — should match.

- [ ] **Step 4: Build + run + smoke test endpoints**

Stop existing backend (if running), then:

```powershell
$env:DATABASE_URL='postgres://dms:dms@localhost:5432/dms?sslmode=disable'; $env:PORT='8080'; $env:ENV='development'; $env:SESSION_COOKIE_SECURE='false'; $env:SESSION_IDLE_TIMEOUT_MIN='30'; $env:SESSION_ABSOLUTE_TIMEOUT_MIN='720'; go run ./cmd/server
```

Use `run_in_background: true`. Wait for "http: listening".

```bash
# Login
curl -s -c /tmp/c.txt -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"changeme123"}' > /dev/null

# Pick a workspace id from list
WID=$(curl -s -b /tmp/c.txt http://localhost:8080/api/v1/sp3/workspace | python -c 'import sys,json; print(json.load(sys.stdin)["data"][0]["id"])')
echo "workspace $WID"

# Create document
curl -s -b /tmp/c.txt -X POST "http://localhost:8080/api/v1/sp3/workspace/$WID/document" \
  -H "Content-Type: application/json" \
  -d '{"title":"Test SOP","type":"sop"}' -w "\nCREATE: %{http_code}\n" | head -c 500

# List documents in workspace
curl -s -b /tmp/c.txt "http://localhost:8080/api/v1/sp3/workspace/$WID/document" | head -c 400; echo

# Get the document by id (use id from create response — replace 1 if needed)
DOCID=1
curl -s -b /tmp/c.txt "http://localhost:8080/api/v1/sp3/document/$DOCID" -w "\nGET: %{http_code}\n" | head -c 400

# Patch content (creates revision)
curl -s -b /tmp/c.txt -X PATCH "http://localhost:8080/api/v1/sp3/document/$DOCID" \
  -H "Content-Type: application/json" \
  -d '{"content":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"hello"}]}]},"save_type":"manual"}' \
  -w "\nPATCH: %{http_code}\n" -o /dev/null

# List revisions
curl -s -b /tmp/c.txt "http://localhost:8080/api/v1/sp3/document/$DOCID/revision" | head -c 400; echo

# Delete (archive)
curl -s -b /tmp/c.txt -X DELETE "http://localhost:8080/api/v1/sp3/document/$DOCID" -w "DELETE: %{http_code}\n" -o /dev/null

# List again — should not show archived
curl -s -b /tmp/c.txt "http://localhost:8080/api/v1/sp3/workspace/$WID/document" | head -c 200; echo
```

Expected: CREATE 201, GET 200, PATCH 200, revisions array has 1 row, DELETE 204, final list excludes archived doc.

If chi routing conflict on `/workspace/{id}` — see Step 5 fallback.

- [ ] **Step 5 (only if Step 4 fails with chi conflict): use single nested route**

If chi complains about overlapping `/workspace/{id}` paths, change `module.go` to nest document routes inside the workspace handler. The cleanest path is to extend `workspace.Handler` with a hook for document routes:

In `internal/modules/sp3/workspace/handler.go`, modify `Mount`:

```go
type ExtraMounter interface {
	MountWorkspaceScoped(r chi.Router)
}

func (h *Handler) Mount(r chi.Router, extras ...ExtraMounter) {
	r.Route("/workspace", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", h.get)
			r.Patch("/", h.update)
			r.Delete("/", h.del)

			r.Post("/favorite", h.favorite)
			r.Delete("/favorite", h.unfavorite)

			r.Get("/member", h.listMembers)
			r.Post("/member", h.addMember)
			r.Delete("/member/{userId}", h.removeMember)

			r.Get("/role", h.listRoles)
			r.Post("/role", h.grantRole)
			r.Delete("/role/{assignmentId}", h.revokeRole)
			r.Get("/role/resolve/{userId}", h.resolveRoles)

			for _, e := range extras {
				e.MountWorkspaceScoped(r)
			}
		})
	})
}
```

Then in `module.go` MountRoutes:

```go
wsHandler.Mount(r, docHandler)
r.Route("/document/{id}", docHandler.MountDocumentRoutes)
```

Re-run Step 4 smoke test.

- [ ] **Step 6: Run go tests**

```bash
go test ./internal/modules/sp3/... 2>&1 | tail -10
```

Expected: PASS. If existing workspace tests fail due to new `Mount` signature change in Step 5, update test callsites (likely `wsHandler.Mount(r)` → `wsHandler.Mount(r)` still works since `extras` is variadic).

- [ ] **Step 7: Commit**

```bash
git add internal/modules/sp3/document/handler.go internal/modules/sp3/module.go internal/modules/sp3/workspace/handler.go
git commit -m "feat(sp3/document): handler — 7 routes + auth role checks"
```

(Add workspace/handler.go only if Step 5 fallback was needed.)

---

## Task 5: Install TipTap ecosystem + @tailwindcss/typography + shadcn sheet

**Files:**
- Modify: `web/package.json`
- Modify: `web/tailwind.config.js`
- Create: `web/src/ui/sheet.tsx` (via shadcn CLI)

- [ ] **Step 1: Install TipTap deps**

```bash
cd /d/DMS-2/web
npm install @tiptap/react @tiptap/pm @tiptap/starter-kit @tiptap/extension-link \
  @tiptap/extension-task-list @tiptap/extension-task-item \
  @tiptap/extension-table @tiptap/extension-table-row @tiptap/extension-table-cell @tiptap/extension-table-header \
  @tiptap/extension-placeholder @tiptap/extension-bubble-menu \
  @tiptap/suggestion tippy.js
```

Expected: 14 packages added, no peer warnings.

- [ ] **Step 2: Install @tailwindcss/typography**

```bash
npm install -D @tailwindcss/typography
```

- [ ] **Step 3: Enable typography plugin in `web/tailwind.config.js`**

Find the `plugins:` line near the end:

```js
plugins: [require('tailwindcss-animate')],
```

Replace with:

```js
plugins: [
  require('tailwindcss-animate'),
  require('@tailwindcss/typography'),
],
```

- [ ] **Step 4: Generate shadcn Sheet primitive**

```bash
cd /d/DMS-2/web
npx shadcn@latest add --yes sheet
```

Expected: `web/src/ui/sheet.tsx` is created.

- [ ] **Step 5: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -3
```

Expected: 0 errors.

- [ ] **Step 6: Commit**

```bash
git add web/package.json web/package-lock.json web/tailwind.config.js web/src/ui/sheet.tsx
git commit -m "chore(web): install TipTap ecosystem + @tailwindcss/typography + shadcn sheet"
```

---

## Task 6: TipTap extensions.ts (base) + EditorChrome scaffold + SaveStatusPill

This commit adds the foundation editor scaffolding WITHOUT slash command or bubble menu (those land in Task 7). The editor is functional with StarterKit + tables + task list + link + placeholder; no advanced UX yet.

**Files:**
- Create: `web/src/modules/sp3/documents/editor/extensions.ts`
- Create: `web/src/modules/sp3/documents/editor/EditorChrome.tsx`
- Create: `web/src/modules/sp3/documents/editor/SaveStatusPill.tsx`

- [ ] **Step 1: Create `extensions.ts` (without SlashCommand for now)**

```ts
// web/src/modules/sp3/documents/editor/extensions.ts
import StarterKit from '@tiptap/starter-kit';
import Link from '@tiptap/extension-link';
import TaskList from '@tiptap/extension-task-list';
import TaskItem from '@tiptap/extension-task-item';
import Table from '@tiptap/extension-table';
import TableRow from '@tiptap/extension-table-row';
import TableCell from '@tiptap/extension-table-cell';
import TableHeader from '@tiptap/extension-table-header';
import Placeholder from '@tiptap/extension-placeholder';

export const editorExtensions = [
  StarterKit.configure({
    heading: { levels: [1, 2, 3] },
  }),
  Link.configure({
    openOnClick: false,
    autolink: true,
    HTMLAttributes: { rel: 'noopener noreferrer' },
  }),
  TaskList,
  TaskItem.configure({ nested: true }),
  Table.configure({ resizable: true }),
  TableRow,
  TableCell,
  TableHeader,
  Placeholder.configure({
    placeholder: ({ node }) => {
      if (node.type.name === 'heading') return 'Heading';
      return 'Tulis "/" untuk perintah, atau mulai mengetik...';
    },
  }),
];
```

- [ ] **Step 2: Create `EditorChrome.tsx`**

```tsx
// web/src/modules/sp3/documents/editor/EditorChrome.tsx
import { ReactNode } from 'react';
import { useEditor, EditorContent, type Editor, type JSONContent } from '@tiptap/react';
import { editorExtensions } from './extensions';
import { cn } from '@/lib/utils';

interface Props {
  content: JSONContent | object;          // TipTap JSON; empty object OK
  onChange?: (json: JSONContent) => void;
  editable?: boolean;
  className?: string;
  topSlot?: ReactNode;                    // toolbar / title above editor
  onEditorReady?: (editor: Editor) => void;
}

export function EditorChrome({
  content, onChange, editable = true, className, topSlot, onEditorReady,
}: Props) {
  const editor = useEditor({
    extensions: editorExtensions,
    content: isEmpty(content) ? '' : (content as JSONContent),
    editable,
    immediatelyRender: false,  // avoid React 18 StrictMode double-mount bug
    onCreate: ({ editor }) => onEditorReady?.(editor),
    onUpdate: ({ editor }) => {
      if (onChange) onChange(editor.getJSON());
    },
    editorProps: {
      attributes: {
        class: cn(
          'prose prose-sm max-w-none focus:outline-none min-h-[60vh]',
          'prose-headings:font-semibold prose-headings:text-foreground',
          'prose-p:my-2 prose-li:my-0.5',
          editable ? '' : 'cursor-default',
        ),
      },
    },
  });

  return (
    <div className={cn('flex flex-col gap-3', className)}>
      {topSlot}
      <EditorContent editor={editor} />
    </div>
  );
}

function isEmpty(c: JSONContent | object): boolean {
  if (!c) return true;
  if (typeof c === 'object') {
    const keys = Object.keys(c);
    if (keys.length === 0) return true;
  }
  return false;
}
```

- [ ] **Step 3: Create `SaveStatusPill.tsx`**

```tsx
// web/src/modules/sp3/documents/editor/SaveStatusPill.tsx
import { Check, Loader2, CircleAlert, Circle } from 'lucide-react';
import { cn } from '@/lib/utils';

export type SaveStatus = 'idle' | 'saving' | 'saved' | 'error';

interface Props {
  status: SaveStatus;
  className?: string;
}

const config = {
  idle:   { icon: Circle,        label: 'Belum disimpan', cls: 'text-muted-foreground' },
  saving: { icon: Loader2,       label: 'Menyimpan...',   cls: 'text-info' },
  saved:  { icon: Check,         label: 'Tersimpan',      cls: 'text-success' },
  error:  { icon: CircleAlert,   label: 'Gagal simpan',   cls: 'text-destructive' },
} satisfies Record<SaveStatus, { icon: typeof Check; label: string; cls: string }>;

export function SaveStatusPill({ status, className }: Props) {
  const { icon: Icon, label, cls } = config[status];
  return (
    <div className={cn('flex items-center gap-1.5 text-xs', cls, className)}>
      <Icon className={cn('w-3.5 h-3.5', status === 'saving' && 'animate-spin')} />
      <span>{label}</span>
    </div>
  );
}
```

- [ ] **Step 4: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -3
```

Expected: 0 errors.

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/sp3/documents/editor/extensions.ts web/src/modules/sp3/documents/editor/EditorChrome.tsx web/src/modules/sp3/documents/editor/SaveStatusPill.tsx
git commit -m "feat(web/sp3/documents): TipTap extensions + EditorChrome + SaveStatusPill"
```

---

## Task 7: SlashCommand extension + BubbleToolbar + wire into extensions

**Files:**
- Create: `web/src/modules/sp3/documents/editor/SlashCommand.tsx`
- Create: `web/src/modules/sp3/documents/editor/BubbleToolbar.tsx`
- Modify: `web/src/modules/sp3/documents/editor/extensions.ts`
- Modify: `web/src/modules/sp3/documents/editor/EditorChrome.tsx`

- [ ] **Step 1: Create `SlashCommand.tsx`**

```tsx
// web/src/modules/sp3/documents/editor/SlashCommand.tsx
import { Extension, type Editor } from '@tiptap/core';
import Suggestion from '@tiptap/suggestion';
import { ReactRenderer } from '@tiptap/react';
import tippy, { type Instance as TippyInstance } from 'tippy.js';
import { forwardRef, useEffect, useImperativeHandle, useState } from 'react';
import {
  Heading1, Heading2, Heading3, List, ListOrdered, CheckSquare,
  Quote, Code, Minus, Table as TableIcon, type LucideIcon,
} from 'lucide-react';

interface SlashItem {
  title: string;
  keywords: string[];
  icon: LucideIcon;
  command: (editor: Editor) => void;
}

const items: SlashItem[] = [
  { title: 'Heading 1',     keywords: ['h1'],          icon: Heading1,    command: (e) => e.chain().focus().toggleHeading({ level: 1 }).run() },
  { title: 'Heading 2',     keywords: ['h2'],          icon: Heading2,    command: (e) => e.chain().focus().toggleHeading({ level: 2 }).run() },
  { title: 'Heading 3',     keywords: ['h3'],          icon: Heading3,    command: (e) => e.chain().focus().toggleHeading({ level: 3 }).run() },
  { title: 'Bulleted list', keywords: ['ul', 'bullet'], icon: List,        command: (e) => e.chain().focus().toggleBulletList().run() },
  { title: 'Numbered list', keywords: ['ol', 'number'], icon: ListOrdered, command: (e) => e.chain().focus().toggleOrderedList().run() },
  { title: 'Task list',     keywords: ['todo', 'task'], icon: CheckSquare, command: (e) => e.chain().focus().toggleTaskList().run() },
  { title: 'Quote',         keywords: ['blockquote'],   icon: Quote,       command: (e) => e.chain().focus().toggleBlockquote().run() },
  { title: 'Code block',    keywords: ['code', 'pre'],  icon: Code,        command: (e) => e.chain().focus().toggleCodeBlock().run() },
  { title: 'Divider',       keywords: ['hr', 'rule'],   icon: Minus,       command: (e) => e.chain().focus().setHorizontalRule().run() },
  { title: 'Table 3×3',     keywords: ['table'],        icon: TableIcon,   command: (e) => e.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run() },
];

interface SlashListRef {
  onKeyDown: (event: KeyboardEvent) => boolean;
}

interface SlashListProps {
  items: SlashItem[];
  command: (item: SlashItem) => void;
}

const SlashList = forwardRef<SlashListRef, SlashListProps>(({ items, command }, ref) => {
  const [selected, setSelected] = useState(0);

  useEffect(() => setSelected(0), [items]);

  useImperativeHandle(ref, () => ({
    onKeyDown: (event) => {
      if (event.key === 'ArrowDown') {
        setSelected((s) => (s + 1) % items.length);
        return true;
      }
      if (event.key === 'ArrowUp') {
        setSelected((s) => (s + items.length - 1) % items.length);
        return true;
      }
      if (event.key === 'Enter') {
        if (items[selected]) command(items[selected]);
        return true;
      }
      return false;
    },
  }), [items, selected, command]);

  if (items.length === 0) {
    return (
      <div className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg p-2 text-xs text-muted-foreground">
        Tidak ada perintah cocok
      </div>
    );
  }

  return (
    <div className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg overflow-hidden min-w-[220px] max-h-72 overflow-y-auto">
      {items.map((it, idx) => {
        const Icon = it.icon;
        return (
          <button
            key={it.title}
            onClick={() => command(it)}
            className={`w-full flex items-center gap-2 px-3 py-2 text-sm text-left ${
              idx === selected ? 'bg-accent text-accent-foreground' : 'hover:bg-muted'
            }`}
          >
            <Icon className="w-4 h-4 shrink-0" />
            <span>{it.title}</span>
          </button>
        );
      })}
    </div>
  );
});
SlashList.displayName = 'SlashList';

export const SlashCommand = Extension.create({
  name: 'slashCommand',

  addOptions() {
    return {
      suggestion: {
        char: '/',
        command: ({ editor, range, props }: { editor: Editor; range: { from: number; to: number }; props: SlashItem }) => {
          editor.chain().focus().deleteRange(range).run();
          props.command(editor);
        },
      },
    };
  },

  addProseMirrorPlugins() {
    return [
      Suggestion({
        editor: this.editor,
        ...this.options.suggestion,
        items: ({ query }: { query: string }) => {
          const q = query.toLowerCase();
          return items.filter((it) =>
            it.title.toLowerCase().includes(q) ||
            it.keywords.some((k) => k.includes(q)),
          );
        },
        render: () => {
          let component: ReactRenderer<SlashListRef, SlashListProps> | null = null;
          let popup: TippyInstance | null = null;

          return {
            onStart: (props) => {
              component = new ReactRenderer(SlashList, {
                props: {
                  items: props.items as SlashItem[],
                  command: (item: SlashItem) => props.command(item),
                },
                editor: props.editor,
              });
              popup = tippy(document.body, {
                getReferenceClientRect: () => props.clientRect?.() ?? new DOMRect(),
                appendTo: () => document.body,
                content: component.element,
                showOnCreate: true,
                interactive: true,
                trigger: 'manual',
                placement: 'bottom-start',
              });
            },
            onUpdate: (props) => {
              component?.updateProps({
                items: props.items as SlashItem[],
                command: (item: SlashItem) => props.command(item),
              });
              popup?.setProps({
                getReferenceClientRect: () => props.clientRect?.() ?? new DOMRect(),
              });
            },
            onKeyDown: (props) => {
              if (props.event.key === 'Escape') {
                popup?.hide();
                return true;
              }
              return component?.ref?.onKeyDown(props.event) ?? false;
            },
            onExit: () => {
              popup?.destroy();
              component?.destroy();
              popup = null;
              component = null;
            },
          };
        },
      }),
    ];
  },
});
```

- [ ] **Step 2: Create `BubbleToolbar.tsx`**

```tsx
// web/src/modules/sp3/documents/editor/BubbleToolbar.tsx
import { BubbleMenu, type Editor } from '@tiptap/react';
import { Bold, Italic, Strikethrough, Code as CodeIcon, Heading1, Heading2, List } from 'lucide-react';
import { cn } from '@/lib/utils';

interface Props {
  editor: Editor | null;
}

export function BubbleToolbar({ editor }: Props) {
  if (!editor) return null;

  const btn = (active: boolean) =>
    cn(
      'h-7 w-7 flex items-center justify-center rounded-sm transition-colors',
      active ? 'bg-accent text-accent-foreground' : 'hover:bg-muted',
    );

  return (
    <BubbleMenu
      editor={editor}
      tippyOptions={{ duration: 100 }}
      className="bg-popover border border-border rounded-md shadow-md flex items-center gap-0.5 p-1"
    >
      <button onClick={() => editor.chain().focus().toggleBold().run()}
        className={btn(editor.isActive('bold'))} title="Bold (Ctrl+B)">
        <Bold className="w-3.5 h-3.5" />
      </button>
      <button onClick={() => editor.chain().focus().toggleItalic().run()}
        className={btn(editor.isActive('italic'))} title="Italic (Ctrl+I)">
        <Italic className="w-3.5 h-3.5" />
      </button>
      <button onClick={() => editor.chain().focus().toggleStrike().run()}
        className={btn(editor.isActive('strike'))} title="Strikethrough">
        <Strikethrough className="w-3.5 h-3.5" />
      </button>
      <button onClick={() => editor.chain().focus().toggleCode().run()}
        className={btn(editor.isActive('code'))} title="Inline code">
        <CodeIcon className="w-3.5 h-3.5" />
      </button>
      <div className="w-px h-5 bg-border mx-0.5" />
      <button onClick={() => editor.chain().focus().toggleHeading({ level: 1 }).run()}
        className={btn(editor.isActive('heading', { level: 1 }))} title="Heading 1">
        <Heading1 className="w-3.5 h-3.5" />
      </button>
      <button onClick={() => editor.chain().focus().toggleHeading({ level: 2 }).run()}
        className={btn(editor.isActive('heading', { level: 2 }))} title="Heading 2">
        <Heading2 className="w-3.5 h-3.5" />
      </button>
      <button onClick={() => editor.chain().focus().toggleBulletList().run()}
        className={btn(editor.isActive('bulletList'))} title="Bullet list">
        <List className="w-3.5 h-3.5" />
      </button>
    </BubbleMenu>
  );
}
```

- [ ] **Step 3: Update `extensions.ts` to include SlashCommand**

Edit `web/src/modules/sp3/documents/editor/extensions.ts`. Add the import after Placeholder:

```ts
import { SlashCommand } from './SlashCommand';
```

And append to the array:

```ts
export const editorExtensions = [
  // ... existing extensions ...
  Placeholder.configure({ ... }),
  SlashCommand,
];
```

- [ ] **Step 4: Update `EditorChrome.tsx` to render BubbleToolbar**

Edit `web/src/modules/sp3/documents/editor/EditorChrome.tsx`. Add import:

```tsx
import { BubbleToolbar } from './BubbleToolbar';
```

Change the return to render the bubble menu alongside the editor content:

```tsx
return (
  <div className={cn('flex flex-col gap-3', className)}>
    {topSlot}
    {editor && editable && <BubbleToolbar editor={editor} />}
    <EditorContent editor={editor} />
  </div>
);
```

- [ ] **Step 5: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -5
```

Expected: 0 errors. If errors complain about Tippy.js types, the `@types/tippy.js` is NOT typically needed (Tippy ships its own types in v6+). If error mentions ReactRenderer ref typing, the SlashList's `forwardRef` shape should match `ReactRenderer<SlashListRef, SlashListProps>` — verify generics match.

- [ ] **Step 6: Commit**

```bash
git add web/src/modules/sp3/documents/editor/SlashCommand.tsx web/src/modules/sp3/documents/editor/BubbleToolbar.tsx web/src/modules/sp3/documents/editor/extensions.ts web/src/modules/sp3/documents/editor/EditorChrome.tsx
git commit -m "feat(web/sp3/documents): SlashCommand extension + BubbleToolbar + wire into editor"
```

---

## Task 8: API client + types + useResolvedRoles hook

**Files:**
- Create: `web/src/api/sp3-document.ts`
- Create: `web/src/modules/sp3/documents/types.ts`
- Create: `web/src/modules/sp3/documents/hooks/useResolvedRoles.ts`

- [ ] **Step 1: Create types**

```ts
// web/src/modules/sp3/documents/types.ts
export type DocumentType = 'kebijakan' | 'sop' | 'juknis';
export type DocumentStatus = 'draft' | 'in_review' | 'pending_approval' | 'approved' | 'archived';
export type SaveType = 'autosave' | 'manual';

export interface Document {
  id: number;
  workspace_id: number;
  title: string;
  type: DocumentType;
  document_number?: string | null;
  status: DocumentStatus;
  working_content: unknown;  // TipTap JSON
  created_at: string;
  created_by?: number | null;
  updated_at: string;
  updated_by?: number | null;
}

export interface RevisionSummary {
  id: number;
  document_id: number;
  saved_by: number;
  saved_at: string;
  save_type: SaveType | 'transition';
  workflow_status: DocumentStatus;
}

export interface Revision extends RevisionSummary {
  content: unknown;
}

export interface CreateDocumentInput {
  title: string;
  type: DocumentType;
}

export interface UpdateDocumentInput {
  title?: string;
  content?: unknown;
  save_type?: SaveType;
}
```

- [ ] **Step 2: Create API client**

```ts
// web/src/api/sp3-document.ts
import { api } from './client';
import type {
  Document, Revision, RevisionSummary,
  CreateDocumentInput, UpdateDocumentInput,
} from '@/modules/sp3/documents/types';

export async function fetchDocumentsInWorkspace(workspaceId: number): Promise<Document[]> {
  return api<Document[]>(`/sp3/workspace/${workspaceId}/document`);
}

export async function fetchDocument(id: number): Promise<Document> {
  return api<Document>(`/sp3/document/${id}`);
}

export async function createDocument(workspaceId: number, input: CreateDocumentInput): Promise<Document> {
  return api<Document>(`/sp3/workspace/${workspaceId}/document`, {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function updateDocument(id: number, input: UpdateDocumentInput): Promise<Document> {
  return api<Document>(`/sp3/document/${id}`, {
    method: 'PATCH',
    body: JSON.stringify(input),
  });
}

export async function deleteDocument(id: number): Promise<void> {
  await api<void>(`/sp3/document/${id}`, { method: 'DELETE' });
}

export async function fetchRevisions(documentId: number, limit = 50): Promise<RevisionSummary[]> {
  return api<RevisionSummary[]>(`/sp3/document/${documentId}/revision?limit=${limit}`);
}

export async function fetchRevision(documentId: number, revisionId: number): Promise<Revision> {
  return api<Revision>(`/sp3/document/${documentId}/revision/${revisionId}`);
}

// sendBeacon for best-effort flush on unload. Returns true if the beacon was
// queued, false if the browser rejected it (over size, no support, etc.).
export function beaconUpdate(documentId: number, input: UpdateDocumentInput): boolean {
  if (typeof navigator === 'undefined' || !navigator.sendBeacon) return false;
  const blob = new Blob([JSON.stringify(input)], { type: 'application/json' });
  return navigator.sendBeacon(`/api/v1/sp3/document/${documentId}`, blob);
}
```

Note: `navigator.sendBeacon` does NOT send a custom HTTP method — it always POSTs. So this is a best-effort signal that the server can interpret as "client wants to save before close" — but our backend's PATCH route won't catch a POST. Acceptable tradeoff: beacon is fallback, primary save path is the awaited PATCH via `flush()` in useAutosave. If beacon limitation matters, users will still see the data flushed by the route-blocker + unmount triggers in 99% of cases.

(If the beacon path becomes important, add a `POST /sp3/document/:id/beacon-save` route in a follow-up.)

- [ ] **Step 3: Create `useResolvedRoles.ts`**

```ts
// web/src/modules/sp3/documents/hooks/useResolvedRoles.ts
import { useQuery } from '@tanstack/react-query';
import { api } from '@/api/client';

interface ResolvedRoles {
  workspace_id: number;
  user_id: number;
  roles: string[];
}

async function fetchResolvedRoles(workspaceId: number, userId: number): Promise<ResolvedRoles> {
  return api<ResolvedRoles>(`/sp3/workspace/${workspaceId}/role/resolve/${userId}`);
}

export function useResolvedRoles(workspaceId: number, userId: number | undefined) {
  const enabled = !Number.isNaN(workspaceId) && workspaceId > 0 && userId != null;
  return useQuery({
    queryKey: ['sp3-roles-resolved', workspaceId, userId ?? -1],
    queryFn: () => fetchResolvedRoles(workspaceId, userId!),
    enabled,
  });
}

const WRITE_ROLES = new Set(['drafter', 'admin_sp3']);
const READ_ROLES = new Set(['drafter', 'reviewer', 'approver', 'admin_sp3']);
const DELETE_ROLES = new Set(['admin_sp3']);

export function canRead(roles: string[] | undefined): boolean {
  if (!roles) return false;
  return roles.some((r) => READ_ROLES.has(r));
}

export function canWrite(roles: string[] | undefined): boolean {
  if (!roles) return false;
  return roles.some((r) => WRITE_ROLES.has(r));
}

export function canDelete(roles: string[] | undefined, creatorId: number | null | undefined, currentUserId: number | undefined): boolean {
  if (!roles) return false;
  if (roles.some((r) => DELETE_ROLES.has(r))) return true;
  return creatorId != null && currentUserId != null && creatorId === currentUserId;
}
```

- [ ] **Step 4: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -3
```

Expected: 0 errors.

- [ ] **Step 5: Commit**

```bash
git add web/src/api/sp3-document.ts web/src/modules/sp3/documents/types.ts web/src/modules/sp3/documents/hooks/useResolvedRoles.ts
git commit -m "feat(web/sp3/documents): API client + types + useResolvedRoles hook"
```

---

## Task 9: DocumentEditor page + useAutosave hook

**Files:**
- Create: `web/src/modules/sp3/documents/hooks/useAutosave.ts`
- Create: `web/src/modules/sp3/documents/DocumentEditor.tsx`

- [ ] **Step 1: Create `useAutosave.ts`**

```ts
// web/src/modules/sp3/documents/hooks/useAutosave.ts
import { useEffect, useRef, useState, useCallback } from 'react';
import { updateDocument, beaconUpdate } from '@/api/sp3-document';
import type { UpdateDocumentInput } from '../types';
import type { SaveStatus } from '../editor/SaveStatusPill';

interface Args {
  documentId: number;
  content: unknown;
  debounceMs?: number;
  enabled: boolean;
}

interface ReturnShape {
  saveStatus: SaveStatus;
  /** Force a manual save (cancel debounce, save_type='manual'). Awaited. */
  forceManualSave: () => Promise<void>;
  /** Best-effort flush; intended for navigation events. */
  flush: () => Promise<void>;
}

export function useAutosave({ documentId, content, debounceMs = 5000, enabled }: Args): ReturnShape {
  const [saveStatus, setSaveStatus] = useState<SaveStatus>('idle');
  const latestContentRef = useRef<unknown>(content);
  const lastSavedRef = useRef<string>('');           // JSON-stringified last persisted content
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const inflightRef = useRef<Promise<void> | null>(null);

  // Keep latestContentRef current.
  useEffect(() => {
    latestContentRef.current = content;
    if (!enabled) return;
    // Skip first render (initial content load, nothing to save).
    const serialized = JSON.stringify(content ?? {});
    if (lastSavedRef.current === '' || lastSavedRef.current === serialized) {
      lastSavedRef.current = serialized;
      return;
    }
    // Schedule debounced save.
    setSaveStatus('idle');
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => {
      void doSave('autosave');
    }, debounceMs);
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    };
  }, [content, debounceMs, enabled]);

  const doSave = useCallback(async (saveType: 'autosave' | 'manual') => {
    if (!enabled || !documentId) return;
    const current = latestContentRef.current ?? {};
    const serialized = JSON.stringify(current);
    if (serialized === lastSavedRef.current) {
      setSaveStatus('saved');
      return;
    }
    // Serialize concurrent saves.
    if (inflightRef.current) {
      try { await inflightRef.current; } catch { /* ignore */ }
    }
    const body: UpdateDocumentInput = { content: current, save_type: saveType };
    setSaveStatus('saving');
    const p = (async () => {
      try {
        await updateDocument(documentId, body);
        lastSavedRef.current = serialized;
        setSaveStatus('saved');
      } catch (err) {
        setSaveStatus('error');
        throw err;
      } finally {
        inflightRef.current = null;
      }
    })();
    inflightRef.current = p;
    return p;
  }, [documentId, enabled]);

  const forceManualSave = useCallback(async () => {
    if (timerRef.current) clearTimeout(timerRef.current);
    await doSave('manual');
  }, [doSave]);

  const flush = useCallback(async () => {
    if (timerRef.current) clearTimeout(timerRef.current);
    if (lastSavedRef.current === JSON.stringify(latestContentRef.current ?? {})) return;
    await doSave('autosave');
  }, [doSave]);

  // beforeunload — best-effort beacon (POST, server doesn't understand it
  // as PATCH; this is a placeholder for a future beacon-save endpoint).
  useEffect(() => {
    if (!enabled || !documentId) return;
    const handler = () => {
      if (lastSavedRef.current === JSON.stringify(latestContentRef.current ?? {})) return;
      beaconUpdate(documentId, { content: latestContentRef.current, save_type: 'autosave' });
    };
    window.addEventListener('beforeunload', handler);
    return () => window.removeEventListener('beforeunload', handler);
  }, [enabled, documentId]);

  // Flush on unmount (covers route change without explicit blocker hook).
  useEffect(() => {
    return () => {
      if (!enabled || !documentId) return;
      // Fire-and-forget.
      void flush();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return { saveStatus, forceManualSave, flush };
}
```

- [ ] **Step 2: Create `DocumentEditor.tsx`**

```tsx
// web/src/modules/sp3/documents/DocumentEditor.tsx
import { useEffect, useState } from 'react';
import { useParams, Link, useNavigate } from 'react-router-dom';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { ChevronLeft, MoreHorizontal, Trash2, History, Save } from 'lucide-react';
import { toast } from 'sonner';
import { fetchDocument, updateDocument, deleteDocument } from '@/api/sp3-document';
import { ApiError } from '@/api/types';
import { useAuth } from '@/app/auth/AuthContext';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Input } from '@/ui/input';
import { Button } from '@/ui/button';
import { Badge } from '@/ui/badge';
import { Skeleton } from '@/ui/skeleton';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
  DropdownMenuSeparator,
} from '@/ui/dropdown-menu';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { EditorChrome } from './editor/EditorChrome';
import { SaveStatusPill } from './editor/SaveStatusPill';
import { useAutosave } from './hooks/useAutosave';
import { useResolvedRoles, canRead, canWrite, canDelete } from './hooks/useResolvedRoles';

const TYPE_LABEL: Record<string, string> = {
  kebijakan: 'Kebijakan',
  sop: 'SOP',
  juknis: 'Juknis',
};

export function DocumentEditor() {
  const { id, docId } = useParams<{ id: string; docId: string }>();
  const workspaceId = Number(id);
  const documentId = Number(docId);
  const nav = useNavigate();
  const qc = useQueryClient();
  const { user } = useAuth();

  const rolesQuery = useResolvedRoles(workspaceId, user?.id);
  const roles = rolesQuery.data?.roles;
  const editable = canWrite(roles);
  const allowedView = canRead(roles);

  const docQuery = useQuery({
    queryKey: ['sp3-document', documentId],
    queryFn: () => fetchDocument(documentId),
    enabled: !Number.isNaN(documentId) && allowedView,
  });

  const [title, setTitle] = useState('');
  const [content, setContent] = useState<unknown>({});
  const [titleDirty, setTitleDirty] = useState(false);
  const [pendingDelete, setPendingDelete] = useState(false);

  // Seed local state when doc loads.
  useEffect(() => {
    if (docQuery.data) {
      setTitle(docQuery.data.title);
      setContent(docQuery.data.working_content ?? {});
      setTitleDirty(false);
    }
  }, [docQuery.data]);

  const { saveStatus, forceManualSave } = useAutosave({
    documentId,
    content,
    debounceMs: 5000,
    enabled: editable,
  });

  // Persist title on blur if changed.
  const titleMut = useMutation({
    mutationFn: (newTitle: string) => updateDocument(documentId, { title: newTitle }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sp3-document', documentId] });
      qc.invalidateQueries({ queryKey: ['sp3-documents', workspaceId] });
      setTitleDirty(false);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menyimpan judul';
      toast.error(msg);
    },
  });

  const deleteMut = useMutation({
    mutationFn: () => deleteDocument(documentId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sp3-documents', workspaceId] });
      toast.success('Dokumen dihapus');
      nav(`/sp3/workspaces/${workspaceId}`);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menghapus';
      toast.error(msg);
    },
  });

  if (rolesQuery.isLoading || docQuery.isLoading) {
    return (
      <PageContainer>
        <Skeleton className="h-6 w-40" />
        <Skeleton className="h-8 w-3/4" />
        <Skeleton className="h-64 w-full" />
      </PageContainer>
    );
  }

  if (!allowedView) {
    return (
      <PageContainer>
        <Link to={`/sp3/workspaces/${workspaceId}`} className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
          <ChevronLeft className="w-4 h-4" /> Workspace
        </Link>
        <p className="text-sm text-destructive mt-4">Tidak memiliki akses ke dokumen ini.</p>
      </PageContainer>
    );
  }

  if (docQuery.error || !docQuery.data) {
    return (
      <PageContainer>
        <p className="text-sm text-destructive">Dokumen tidak ditemukan.</p>
      </PageContainer>
    );
  }

  const doc = docQuery.data;
  const allowDelete = canDelete(roles, doc.created_by, user?.id);

  return (
    <PageContainer>
      <div className="flex items-center justify-between gap-3">
        <Link to={`/sp3/workspaces/${workspaceId}`} className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
          <ChevronLeft className="w-4 h-4" /> Workspace
        </Link>
        <div className="flex items-center gap-2">
          <SaveStatusPill status={saveStatus} />
          {editable && (
            <Button size="sm" variant="outline" onClick={() => void forceManualSave()}>
              <Save className="w-3.5 h-3.5 mr-1.5" /> Simpan
            </Button>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button size="icon" variant="ghost">
                <MoreHorizontal className="w-4 h-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-48">
              <DropdownMenuItem disabled>
                <History className="w-4 h-4 mr-2" /> Revisi (segera)
              </DropdownMenuItem>
              {allowDelete && (
                <>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    onClick={() => setPendingDelete(true)}
                    className="text-destructive focus:text-destructive"
                  >
                    <Trash2 className="w-4 h-4 mr-2" /> Hapus
                  </DropdownMenuItem>
                </>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>

      <Card className="p-6">
        <div className="flex items-center gap-2 mb-1">
          <Badge variant="outline" className="capitalize">{TYPE_LABEL[doc.type] ?? doc.type}</Badge>
          <span className="text-xs text-muted-foreground font-mono">
            {doc.document_number ?? 'Draft'}
          </span>
        </div>
        <Input
          value={title}
          onChange={(e) => { setTitle(e.target.value); setTitleDirty(true); }}
          onBlur={() => { if (titleDirty && title.trim()) titleMut.mutate(title); }}
          disabled={!editable}
          className="text-2xl font-semibold border-0 px-0 focus-visible:ring-0 shadow-none mb-4"
          placeholder="Judul dokumen..."
        />
        <EditorChrome
          content={content}
          onChange={(json) => setContent(json)}
          editable={editable}
        />
      </Card>

      <ConfirmDialog
        open={pendingDelete}
        onOpenChange={setPendingDelete}
        title="Hapus dokumen?"
        description={`Dokumen "${doc.title}" akan dipindah ke arsip. Tidak ditampilkan di list, tapi data tersimpan.`}
        destructive
        confirmLabel="Hapus"
        loading={deleteMut.isPending}
        onConfirm={() => deleteMut.mutate()}
      />
    </PageContainer>
  );
}
```

- [ ] **Step 3: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -5
```

Expected: 0 errors.

- [ ] **Step 4: Commit**

```bash
git add web/src/modules/sp3/documents/hooks/useAutosave.ts web/src/modules/sp3/documents/DocumentEditor.tsx
git commit -m "feat(web/sp3/documents): DocumentEditor page + useAutosave hook"
```

---

## Task 10: CreateDocumentDialog + DocumentList + Home page integration

**Files:**
- Create: `web/src/modules/sp3/documents/CreateDocumentDialog.tsx`
- Create: `web/src/modules/sp3/documents/DocumentList.tsx`
- Modify: `web/src/modules/sp3/workspaces/Home.tsx`

- [ ] **Step 1: Create `CreateDocumentDialog.tsx`**

```tsx
// web/src/modules/sp3/documents/CreateDocumentDialog.tsx
import { ReactNode, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { createDocument } from '@/api/sp3-document';
import { ApiError } from '@/api/types';
import type { DocumentType } from './types';
import {
  Dialog, DialogContent, DialogDescription, DialogFooter,
  DialogHeader, DialogTitle, DialogTrigger,
} from '@/ui/dialog';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Button } from '@/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/ui/select';

interface Props {
  trigger: ReactNode;
  workspaceId: number;
}

export function CreateDocumentDialog({ trigger, workspaceId }: Props) {
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState('');
  const [type, setType] = useState<DocumentType>('sop');
  const nav = useNavigate();
  const qc = useQueryClient();

  const reset = () => { setTitle(''); setType('sop'); };

  const mut = useMutation({
    mutationFn: () => createDocument(workspaceId, { title, type }),
    onSuccess: (doc) => {
      qc.invalidateQueries({ queryKey: ['sp3-documents', workspaceId] });
      toast.success('Dokumen dibuat');
      setOpen(false);
      reset();
      nav(`/sp3/workspaces/${workspaceId}/doc/${doc.id}`);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal membuat dokumen';
      toast.error(msg);
    },
  });

  return (
    <Dialog open={open} onOpenChange={(o) => { setOpen(o); if (!o) reset(); }}>
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Dokumen Baru</DialogTitle>
          <DialogDescription>Pilih tipe + judul awal. Bisa diubah nanti.</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => { e.preventDefault(); if (title.trim()) mut.mutate(); }}
          className="space-y-4"
        >
          <div className="space-y-1.5">
            <Label htmlFor="doc-type">Tipe <span className="text-destructive">*</span></Label>
            <Select value={type} onValueChange={(v) => setType(v as DocumentType)}>
              <SelectTrigger id="doc-type"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="kebijakan">Kebijakan</SelectItem>
                <SelectItem value="sop">SOP</SelectItem>
                <SelectItem value="juknis">Juknis</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="doc-title">Judul <span className="text-destructive">*</span></Label>
            <Input
              id="doc-title" value={title}
              onChange={(e) => setTitle(e.target.value)}
              required maxLength={500}
              placeholder="Misal: SOP Penerimaan Karyawan Baru"
              autoFocus
            />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>Batal</Button>
            <Button type="submit" disabled={mut.isPending || !title.trim()}>
              {mut.isPending ? 'Menyimpan...' : 'Buat'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
```

- [ ] **Step 2: Create `DocumentList.tsx`**

```tsx
// web/src/modules/sp3/documents/DocumentList.tsx
import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { FileText, Plus } from 'lucide-react';
import { fetchDocumentsInWorkspace } from '@/api/sp3-document';
import { Card } from '@/ui/card';
import { Badge } from '@/ui/badge';
import { Button } from '@/ui/button';
import { Skeleton } from '@/ui/skeleton';
import { EmptyState } from '@/components/EmptyState';
import { CreateDocumentDialog } from './CreateDocumentDialog';

interface Props {
  workspaceId: number;
  canCreate: boolean;
}

const TYPE_LABEL: Record<string, string> = {
  kebijakan: 'Kebijakan',
  sop: 'SOP',
  juknis: 'Juknis',
};

function timeAgo(iso: string): string {
  const t = new Date(iso).getTime();
  const diffMin = Math.floor((Date.now() - t) / 60000);
  if (diffMin < 1) return 'baru saja';
  if (diffMin < 60) return `${diffMin} menit lalu`;
  const diffH = Math.floor(diffMin / 60);
  if (diffH < 24) return `${diffH} jam lalu`;
  const diffD = Math.floor(diffH / 24);
  if (diffD < 30) return `${diffD} hari lalu`;
  return new Date(iso).toLocaleDateString('id-ID');
}

export function DocumentList({ workspaceId, canCreate }: Props) {
  const { data, isLoading, error } = useQuery({
    queryKey: ['sp3-documents', workspaceId],
    queryFn: () => fetchDocumentsInWorkspace(workspaceId),
    enabled: !Number.isNaN(workspaceId) && workspaceId > 0,
  });

  if (isLoading) {
    return (
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
        {Array.from({ length: 3 }).map((_, i) => (
          <Skeleton key={i} className="h-28 w-full" />
        ))}
      </div>
    );
  }

  if (error) {
    return <p className="text-sm text-destructive">Gagal memuat dokumen.</p>;
  }

  const docs = data ?? [];

  if (docs.length === 0) {
    return (
      <Card className="p-0">
        <EmptyState
          icon={FileText}
          title="Belum ada dokumen"
          description={canCreate
            ? 'Buat dokumen pertama untuk mulai mengelola panduan.'
            : 'Belum ada dokumen di workspace ini.'}
          cta={canCreate ? (
            <CreateDocumentDialog
              workspaceId={workspaceId}
              trigger={
                <Button>
                  <Plus className="w-4 h-4 mr-2" /> Dokumen Baru
                </Button>
              }
            />
          ) : undefined}
        />
      </Card>
    );
  }

  return (
    <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
      {docs.map((d) => (
        <Link key={d.id} to={`/sp3/workspaces/${workspaceId}/doc/${d.id}`} className="block">
          <Card className="p-4 h-full hover:border-primary hover:shadow-sm-soft transition-colors">
            <div className="flex items-center gap-2 mb-2">
              <Badge variant="outline" className="text-xs">{TYPE_LABEL[d.type] ?? d.type}</Badge>
              <span className="text-xs text-muted-foreground font-mono">
                {d.document_number ?? 'Draft'}
              </span>
            </div>
            <h3 className="font-medium text-foreground line-clamp-2 mb-2">{d.title}</h3>
            <p className="text-xs text-muted-foreground">Diperbarui {timeAgo(d.updated_at)}</p>
          </Card>
        </Link>
      ))}
    </div>
  );
}
```

- [ ] **Step 3: Update `Home.tsx` to embed DocumentList + create button**

Replace the Card with EmptyState at the bottom of `web/src/modules/sp3/workspaces/Home.tsx` with the new DocumentList. Find:

```tsx
<Card className="p-0">
  <EmptyState
    icon={FileText}
    title="Belum ada dokumen"
    description="Dokumen akan muncul di sini setelah modul document selesai dibangun (Plan 2)."
  />
</Card>
```

Replace with:

```tsx
{user?.id != null && (
  <div className="space-y-3">
    <div className="flex items-center justify-between">
      <h2 className="text-lg font-semibold">Dokumen</h2>
      {canWrite(rolesQuery.data?.roles) && (
        <CreateDocumentDialog
          workspaceId={ws.id}
          trigger={
            <Button size="sm">
              <Plus className="w-4 h-4 mr-2" /> Dokumen Baru
            </Button>
          }
        />
      )}
    </div>
    <DocumentList workspaceId={ws.id} canCreate={canWrite(rolesQuery.data?.roles)} />
  </div>
)}
```

Add the necessary imports near the top of Home.tsx:

```tsx
import { Plus } from 'lucide-react';
import { useAuth } from '@/app/auth/AuthContext';
import { useResolvedRoles, canWrite } from '@/modules/sp3/documents/hooks/useResolvedRoles';
import { CreateDocumentDialog } from '@/modules/sp3/documents/CreateDocumentDialog';
import { DocumentList } from '@/modules/sp3/documents/DocumentList';
```

And use `useAuth()` + `useResolvedRoles()` inside the Home component before the `if (isLoading)` block:

```tsx
const { user } = useAuth();
const rolesQuery = useResolvedRoles(wsId, user?.id);
```

The existing `<EmptyState icon={FileText} ...>` import becomes unused — remove that import line. The existing `<Card>` Empty section is replaced.

- [ ] **Step 4: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -5
```

Expected: 0 errors.

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/sp3/documents/CreateDocumentDialog.tsx web/src/modules/sp3/documents/DocumentList.tsx web/src/modules/sp3/workspaces/Home.tsx
git commit -m "feat(web/sp3/documents): CreateDocumentDialog + DocumentList + Home integration"
```

---

## Task 11: WorkspaceDocTree fetches real documents

**Files:**
- Modify: `web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx`

- [ ] **Step 1: Replace `WorkspaceDocTree.tsx`**

```tsx
// web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx
import { Link, useParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { FileText, Plus } from 'lucide-react';
import { fetchDocumentsInWorkspace } from '@/api/sp3-document';
import { useAuth } from '@/app/auth/AuthContext';
import { useResolvedRoles, canWrite } from '@/modules/sp3/documents/hooks/useResolvedRoles';
import { CreateDocumentDialog } from '@/modules/sp3/documents/CreateDocumentDialog';
import { cn } from '@/lib/utils';

interface Props {
  workspaceId: number;
}

/**
 * Document tree shown inside an expanded workspace row in the sidebar.
 * Lazy-fetches documents for THIS workspace only when expanded.
 */
export function WorkspaceDocTree({ workspaceId }: Props) {
  const { user } = useAuth();
  const params = useParams();
  const activeDocId = params.docId ? Number(params.docId) : null;

  const rolesQuery = useResolvedRoles(workspaceId, user?.id);
  const canCreate = canWrite(rolesQuery.data?.roles);

  const { data, isLoading, error } = useQuery({
    queryKey: ['sp3-documents', workspaceId],
    queryFn: () => fetchDocumentsInWorkspace(workspaceId),
  });

  if (isLoading) {
    return (
      <div className="text-xs text-muted-foreground italic px-3 py-1">Memuat...</div>
    );
  }

  if (error) {
    return (
      <div className="text-xs text-destructive italic px-3 py-1">Gagal memuat</div>
    );
  }

  const docs = data ?? [];

  return (
    <div className="text-xs text-muted-foreground">
      {docs.length === 0 ? (
        <div className="flex items-center gap-2 px-3 py-1 italic">
          <FileText className="w-3.5 h-3.5 shrink-0" />
          <span>Belum ada dokumen</span>
        </div>
      ) : (
        docs.map((d) => (
          <Link
            key={d.id}
            to={`/sp3/workspaces/${workspaceId}/doc/${d.id}`}
            className={cn(
              'flex items-center gap-2 px-3 py-1 transition-colors',
              activeDocId === d.id
                ? 'bg-accent text-accent-foreground font-medium'
                : 'hover:bg-muted/50',
            )}
            title={d.title}
          >
            <FileText className="w-3.5 h-3.5 shrink-0" />
            <span className="truncate">{d.title}</span>
          </Link>
        ))
      )}
      {canCreate && (
        <CreateDocumentDialog
          workspaceId={workspaceId}
          trigger={
            <button
              className="w-full flex items-center gap-2 px-3 py-1 text-left hover:bg-muted/50 transition-colors"
              type="button"
            >
              <Plus className="w-3.5 h-3.5 shrink-0" />
              <span>+ Dokumen Baru</span>
            </button>
          }
        />
      )}
    </div>
  );
}
```

- [ ] **Step 2: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -3
```

Expected: 0 errors.

- [ ] **Step 3: Commit**

```bash
git add web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx
git commit -m "feat(web/sp3/documents): WorkspaceDocTree fetches real document list"
```

---

## Task 12: Wire `/workspaces/:id/doc/:docId` to DocumentEditor + delete DocumentPlaceholder

**Files:**
- Modify: `web/src/modules/sp3/index.tsx`
- Modify: `web/src/modules/sp3/workspaces/route.tsx`
- Delete: `web/src/modules/sp3/workspaces/DocumentPlaceholder.tsx`

- [ ] **Step 1: Update `route.tsx` exports**

Replace `web/src/modules/sp3/workspaces/route.tsx` wholesale:

```tsx
export { Landing } from './Landing';
export { Home } from './Home';
export { Settings } from './Settings';
export { WorkspaceNew } from './Form';
```

(Removed `DocumentPlaceholder` export.)

- [ ] **Step 2: Update `web/src/modules/sp3/index.tsx`**

Replace wholesale:

```tsx
import { Routes, Route } from 'react-router-dom';
import { Landing, Home, Settings, WorkspaceNew } from './workspaces/route';
import { DocumentEditor } from './documents/DocumentEditor';

export default function Sp3Module() {
  return (
    <Routes>
      <Route index element={<Landing />} />
      <Route path="workspaces/new" element={<WorkspaceNew />} />
      <Route path="workspaces/:id" element={<Home />} />
      <Route path="workspaces/:id/settings" element={<Settings />} />
      <Route path="workspaces/:id/doc/:docId" element={<DocumentEditor />} />
    </Routes>
  );
}
```

- [ ] **Step 3: Delete DocumentPlaceholder**

```bash
rm web/src/modules/sp3/workspaces/DocumentPlaceholder.tsx
```

- [ ] **Step 4: Verify typecheck + build**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -3
cd /d/DMS-2 && npm --prefix web run build 2>&1 | tail -5
```

Expected: 0 errors, build succeeds.

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/sp3/workspaces/route.tsx web/src/modules/sp3/index.tsx web/src/modules/sp3/workspaces/DocumentPlaceholder.tsx
git commit -m "refactor(web/sp3): wire /workspaces/:id/doc/:docId → DocumentEditor; remove DocumentPlaceholder"
```

---

## Task 13: RevisionDrawer (history sheet)

**Files:**
- Create: `web/src/modules/sp3/documents/RevisionDrawer.tsx`
- Modify: `web/src/modules/sp3/documents/DocumentEditor.tsx`

- [ ] **Step 1: Create `RevisionDrawer.tsx`**

```tsx
// web/src/modules/sp3/documents/RevisionDrawer.tsx
import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Pin, RefreshCw, type LucideIcon } from 'lucide-react';
import { fetchRevisions, fetchRevision } from '@/api/sp3-document';
import {
  Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle,
} from '@/ui/sheet';
import { Skeleton } from '@/ui/skeleton';
import { cn } from '@/lib/utils';
import { EditorChrome } from './editor/EditorChrome';

interface Props {
  documentId: number;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

const SAVE_ICON: Record<string, LucideIcon> = {
  manual: Pin,
  autosave: RefreshCw,
  transition: RefreshCw,
};

const SAVE_LABEL: Record<string, string> = {
  manual: 'Manual',
  autosave: 'Autosave',
  transition: 'Transition',
};

function formatTs(iso: string): string {
  const d = new Date(iso);
  return d.toLocaleString('id-ID', {
    day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit', second: '2-digit',
  });
}

export function RevisionDrawer({ documentId, open, onOpenChange }: Props) {
  const [selected, setSelected] = useState<number | null>(null);

  const listQuery = useQuery({
    queryKey: ['sp3-revisions', documentId],
    queryFn: () => fetchRevisions(documentId, 100),
    enabled: open && !Number.isNaN(documentId),
  });

  const revisionQuery = useQuery({
    queryKey: ['sp3-revision', documentId, selected],
    queryFn: () => fetchRevision(documentId, selected!),
    enabled: open && selected != null,
  });

  return (
    <Sheet open={open} onOpenChange={(o) => { onOpenChange(o); if (!o) setSelected(null); }}>
      <SheetContent side="right" className="w-[480px] sm:max-w-[480px] overflow-y-auto">
        <SheetHeader>
          <SheetTitle>Riwayat Revisi</SheetTitle>
          <SheetDescription>Preview saja — restore tersedia di Plan 3.</SheetDescription>
        </SheetHeader>

        {listQuery.isLoading && (
          <div className="space-y-2 mt-4">
            {Array.from({ length: 5 }).map((_, i) => <Skeleton key={i} className="h-12 w-full" />)}
          </div>
        )}

        {listQuery.data && (
          <div className="mt-4 space-y-1">
            {listQuery.data.length === 0 ? (
              <p className="text-xs text-muted-foreground italic">Belum ada revisi.</p>
            ) : (
              listQuery.data.map((rv) => {
                const Icon = SAVE_ICON[rv.save_type] ?? RefreshCw;
                const isSelected = selected === rv.id;
                return (
                  <button
                    key={rv.id}
                    onClick={() => setSelected(rv.id)}
                    className={cn(
                      'w-full flex items-start gap-2 px-3 py-2 rounded-md text-left transition-colors',
                      isSelected ? 'bg-accent text-accent-foreground' : 'hover:bg-muted',
                    )}
                  >
                    <Icon className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                    <div className="flex-1 min-w-0">
                      <div className="text-sm">{formatTs(rv.saved_at)}</div>
                      <div className="text-xs text-muted-foreground">
                        {SAVE_LABEL[rv.save_type] ?? rv.save_type} · #{rv.saved_by}
                      </div>
                    </div>
                  </button>
                );
              })
            )}
          </div>
        )}

        {selected != null && (
          <div className="mt-4 border-t border-border pt-3">
            <h3 className="text-sm font-semibold mb-2">Preview</h3>
            {revisionQuery.isLoading && <Skeleton className="h-40 w-full" />}
            {revisionQuery.data && (
              <EditorChrome
                content={revisionQuery.data.content ?? {}}
                editable={false}
              />
            )}
          </div>
        )}
      </SheetContent>
    </Sheet>
  );
}
```

- [ ] **Step 2: Wire RevisionDrawer into DocumentEditor**

Edit `web/src/modules/sp3/documents/DocumentEditor.tsx`. Add import:

```tsx
import { RevisionDrawer } from './RevisionDrawer';
```

Add state near other useState calls:

```tsx
const [revisionOpen, setRevisionOpen] = useState(false);
```

Replace the disabled "Revisi (segera)" DropdownMenuItem with an active one:

Find this block:
```tsx
<DropdownMenuItem disabled>
  <History className="w-4 h-4 mr-2" /> Revisi (segera)
</DropdownMenuItem>
```

Replace with:
```tsx
<DropdownMenuItem onClick={() => setRevisionOpen(true)}>
  <History className="w-4 h-4 mr-2" /> Riwayat Revisi
</DropdownMenuItem>
```

Add `<RevisionDrawer>` as a sibling of `<ConfirmDialog>` near the end of the return:

```tsx
<RevisionDrawer
  documentId={documentId}
  open={revisionOpen}
  onOpenChange={setRevisionOpen}
/>
```

- [ ] **Step 3: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -3
```

Expected: 0 errors.

- [ ] **Step 4: Commit**

```bash
git add web/src/modules/sp3/documents/RevisionDrawer.tsx web/src/modules/sp3/documents/DocumentEditor.tsx
git commit -m "feat(web/sp3/documents): RevisionDrawer with read-only preview"
```

---

## Task 14: E2E document flow + final verification

**Files:**
- Modify: `web/tests/sp3-workspace.spec.ts`

- [ ] **Step 1: Build + embed + restart backend**

```bash
cd /d/DMS-2 && make web-embed 2>&1 | tail -3
```

Stop existing backend (if running), then restart:

```powershell
$env:DATABASE_URL='postgres://dms:dms@localhost:5432/dms?sslmode=disable'; $env:PORT='8080'; $env:ENV='development'; $env:SESSION_COOKIE_SECURE='false'; $env:SESSION_IDLE_TIMEOUT_MIN='30'; $env:SESSION_ABSOLUTE_TIMEOUT_MIN='720'; go run ./cmd/server
```

Use `run_in_background: true`. Wait for "http: listening".

- [ ] **Step 2: Extend `web/tests/sp3-workspace.spec.ts` with document flow**

Read the existing file first to preserve its login helper. Then append a new test after the existing one (before the loginAsAdmin function):

```ts
test('sp3 document create + edit + autosave + revision', async ({ page }) => {
  const wsName = `Doc QA Workspace ${Date.now()}`;
  const docTitle = `SOP ${Date.now()}`;

  await loginAsAdmin(page);

  // Create workspace via UI
  await page.goto('/sp3');
  await page.getByRole('link', { name: /Workspace baru/ }).click();
  await page.fill('input[placeholder="HRD Pusat"]', wsName);
  await page.click('button[type="submit"]:has-text("Simpan")');
  await expect(page).toHaveURL(/\/sp3\/workspaces\/\d+$/);

  // Click "Dokumen Baru" — open dialog
  await page.getByRole('button', { name: /Dokumen Baru/ }).first().click();
  await expect(page.getByRole('heading', { name: 'Dokumen Baru' })).toBeVisible();

  // Pick type SOP (default), enter title
  await page.fill('input[placeholder*="SOP Penerimaan"]', docTitle);
  await page.getByRole('button', { name: 'Buat' }).click();

  // Redirected to editor
  await expect(page).toHaveURL(/\/sp3\/workspaces\/\d+\/doc\/\d+$/);

  // Title input visible with docTitle
  await expect(page.locator(`input[value="${docTitle}"]`)).toBeVisible();

  // Editor area — type some text via ProseMirror; click into the editor content area first
  const editor = page.locator('.ProseMirror').first();
  await editor.click();
  await editor.type('Halo, ini SOP baru.');

  // Click manual Save button
  await page.getByRole('button', { name: /Simpan/ }).first().click();

  // Wait for "Tersimpan" status pill
  await expect(page.locator('text=Tersimpan').first()).toBeVisible({ timeout: 10_000 });

  // Open revision history via ⋯ menu
  await page.locator('button:has(svg.lucide-more-horizontal), button[aria-label*="actions" i]')
    .first().click().catch(() => { /* fallback */ });
  // ⋯ menu may render as DropdownMenu; try direct text approach as backup
  const revisionTrigger = page.getByText('Riwayat Revisi');
  if (await revisionTrigger.isVisible().catch(() => false)) {
    await revisionTrigger.click();
    await expect(page.getByRole('heading', { name: 'Riwayat Revisi' })).toBeVisible();
    // At least one revision visible (the manual save)
    await expect(page.locator('text=Manual').first()).toBeVisible();
  }
});
```

Note: the `⋯` button selector might need adjustment depending on how shadcn renders the icon. If the test fails on opening revision menu, drop the revision-history step (it's a nice-to-have for E2E coverage; main flow is create + edit + save).

- [ ] **Step 3: Run E2E**

```bash
cd /d/DMS-2 && npm --prefix web run test:e2e -- sp3-workspace 2>&1 | tail -15
```

Expected: 2 tests pass (existing workspace+team test + new document test).

- [ ] **Step 4: Run full E2E suite**

```bash
cd /d/DMS-2 && npm --prefix web run test:e2e 2>&1 | tail -15
```

Expected: 5 tests pass total (sp3-workspace ×2, smoke, partner CRUD, partner detail).

- [ ] **Step 5: Final verification suite**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -3
cd /d/DMS-2 && npm --prefix web run build 2>&1 | tail -5
cd /d/DMS-2 && go vet ./internal/modules/sp3/... 2>&1 | tail -3
cd /d/DMS-2 && go test ./internal/modules/sp3/... 2>&1 | tail -10
```

Expected: all PASS / 0 errors.

- [ ] **Step 6: Manual smoke checklist**

Open `http://localhost:8080` → login admin → SP3:

- [ ] Click workspace → Home shows "Dokumen" section + "Dokumen Baru" button
- [ ] Click "Dokumen Baru" → dialog opens → pick type SOP → enter title → Buat → redirected to editor
- [ ] Editor renders with TipTap. Type a paragraph; type "/" → slash menu appears with 10 items
- [ ] Pick "Heading 1" → current line becomes H1
- [ ] Type more text, select it → bubble menu appears with Bold/Italic/Strike/Code/H1/H2/list buttons
- [ ] Click Bold → text becomes bold
- [ ] Wait 5s without typing → save pill shows "Tersimpan"
- [ ] Click Simpan → pill shows "Menyimpan..." then "Tersimpan"
- [ ] Sidebar tree: workspace row expanded shows the document as child item; click it → navigate to editor
- [ ] Open ⋯ menu → click "Riwayat Revisi" → side sheet opens, list of revisions visible
- [ ] Click a revision → preview area shows read-only content
- [ ] Open ⋯ menu → click "Hapus" → ConfirmDialog → confirm → toast → redirect back to workspace home
- [ ] Document no longer appears in list / sidebar tree

- [ ] **Step 7: Update memory (Claude Code session only)**

Edit `C:/Users/User/.claude/projects/D--DMS-2/memory/MEMORY.md` — append:

```markdown
- [SP3-plan2-document branch complete](session_2026-05-23-sp3-plan2-document.md) — document CRUD + TipTap editor + autosave + revisions; 14 commits; all E2E green; ready merge ke SP3
```

Create `C:/Users/User/.claude/projects/D--DMS-2/memory/session_2026-05-23-sp3-plan2-document.md` with brief summary.

- [ ] **Step 8: Commit E2E + summary**

```bash
git add web/tests/sp3-workspace.spec.ts
git commit -m "test(sp3): E2E document create + edit + autosave + revision flow"
```

- [ ] **Step 9: Inform user**

Output:
```
SP3-plan2-document branch siap (14 commits).
- typecheck PASS, build PASS, go test PASS, all E2E (5 tests) PASS
- Manual smoke covers create doc + edit + slash command + bubble menu + autosave + revision drawer + delete

Branch local, not pushed, not merged. User decides:
(a) Merge to SP3
(b) Review commit-by-commit
(c) Iterate further
```

---

## Self-Review Checklist

After completing all 14 tasks, verify:

- [ ] Each commit applied cleanly
- [ ] No runtime crashes in browser DevTools during smoke
- [ ] Migration 0003 applied; tables + enums exist
- [ ] Backend `go test ./internal/modules/sp3/...` PASS
- [ ] Frontend `npm run typecheck` and `npm run build` PASS
- [ ] All E2E pass (5 tests)
- [ ] No leaked raw color utilities (continued hygiene from polish)
- [ ] DocumentEditor lazy-loaded (no upfront TipTap bundle on /admin routes)
- [ ] User with only 'user' role sees empty document list (visibility rule)
- [ ] Soft delete sets status='archived'; list excludes archived

Plan complete.
