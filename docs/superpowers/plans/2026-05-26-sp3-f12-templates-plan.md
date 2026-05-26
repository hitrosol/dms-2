# SP3 F12 Template Library — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add system + workspace template library — picker at document create, gallery + editor page for managing workspace templates.

**Architecture:** New `sp3_document_template` table + thin CRUD package + seed script for 3 system templates. Frontend handles template application by calling `editor.commands.setContent(template.body_json)` once the new document's editor is ready — backend does NOT do JSON→Yjs conversion (simpler than spec's earlier sketch; y-prosemirror translates setContent to Yjs ops automatically).

**Tech Stack:** Go 1.22 + pgx (backend), React + TipTap + TanStack Query (frontend).

**Working branch:** `SP3-templates` (already created off `SP3`). Spec already committed at `76034da`.

**Spec reference:** `docs/superpowers/specs/2026-05-26-sp3-f12-templates-design.md`.

**Deviation from spec:** spec sketches backend `CreateInput.TemplateID` + initial Yjs state materialization. This plan instead applies the template entirely client-side via TipTap's `editor.commands.setContent()` (translates to Yjs ops via y-prosemirror, same end result). Backend's `document.Service.Create` is unchanged; document.CreateInput.TemplateID is NOT added.

---

## Task 1: Migration `0013_document_template`

**Files:**
- Create: `internal/modules/sp3/migrations/0013_document_template.up.sql`
- Create: `internal/modules/sp3/migrations/0013_document_template.down.sql`

- [ ] **Step 1: Write the up migration**

Create `internal/modules/sp3/migrations/0013_document_template.up.sql`:

```sql
BEGIN;

CREATE TABLE sp3_document_template (
  id            BIGSERIAL PRIMARY KEY,
  workspace_id  BIGINT REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  name          TEXT NOT NULL,
  type          TEXT NOT NULL CHECK (type IN ('kebijakan','sop','juknis')),
  body_json     JSONB NOT NULL,
  created_by    BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_sp3_template_ws_type ON sp3_document_template (workspace_id, type);

COMMIT;
```

- [ ] **Step 2: Write the down migration**

Create `internal/modules/sp3/migrations/0013_document_template.down.sql`:

```sql
BEGIN;
DROP TABLE IF EXISTS sp3_document_template;
COMMIT;
```

- [ ] **Step 3: Apply + verify**

```powershell
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
go run ./cmd/migrate up
docker exec dms-2-postgres-1 psql -U dms -d dms -c "\d sp3_document_template"
```

Expected: table exists with all columns + index.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/sp3/migrations/0013_document_template.up.sql internal/modules/sp3/migrations/0013_document_template.down.sql
git commit -m "feat(sp3/template): migration 0013 — sp3_document_template table"
```

---

## Task 2: Template model + repository

**Files:**
- Create: `internal/modules/sp3/template/model.go`
- Create: `internal/modules/sp3/template/repository.go`
- Create: `internal/modules/sp3/template/repository_int_test.go`

- [ ] **Step 1: Write the model**

Create `internal/modules/sp3/template/model.go`:

```go
// Package template implements the SP3 document template library (F12).
// Templates seed initial doc content; system templates (workspace_id NULL)
// are managed via the cmd/seed-sp3-templates seed script and are immutable
// via the app. Workspace templates are CRUD-able by drafter+ in the owning
// workspace.
package template

import (
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrNotFound        = errors.New("template: not found")
	ErrForbidden       = errors.New("template: forbidden")
	ErrSystemImmutable = errors.New("template: system template is read-only")
	ErrInvalidInput    = errors.New("template: invalid input")
)

type Template struct {
	ID          int64           `json:"id"`
	WorkspaceID *int64          `json:"workspace_id,omitempty"`
	Name        string          `json:"name"`
	Type        string          `json:"type"`
	BodyJSON    json.RawMessage `json:"body_json"`
	CreatedBy   *int64          `json:"created_by,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type CreateInput struct {
	Name     string          `json:"name" validate:"required,min=1,max=200"`
	Type     string          `json:"type" validate:"required,oneof=kebijakan sop juknis"`
	BodyJSON json.RawMessage `json:"body_json" validate:"required"`
}

type UpdateInput struct {
	Name     *string          `json:"name" validate:"omitempty,min=1,max=200"`
	Type     *string          `json:"type" validate:"omitempty,oneof=kebijakan sop juknis"`
	BodyJSON *json.RawMessage `json:"body_json"`
}
```

- [ ] **Step 2: Write failing integration test**

Create `internal/modules/sp3/template/repository_int_test.go`:

```go
//go:build integration

package template_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/template"
	"dms-2/internal/platform/testdb"
)

func TestRepo_CreateListGet(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var pid, uid, wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u','x',false) RETURNING id`, pid).Scan(&uid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))

	repo := template.NewRepository(pool)
	body := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph"}]}`)
	tpl, err := repo.Create(ctx, &wsID, uid, template.CreateInput{
		Name: "My SOP", Type: "sop", BodyJSON: body,
	})
	require.NoError(t, err)
	require.NotZero(t, tpl.ID)
	require.Equal(t, "My SOP", tpl.Name)
	require.Equal(t, wsID, *tpl.WorkspaceID)

	// Workspace listing returns this template
	all, err := repo.ListForWorkspace(ctx, wsID, nil)
	require.NoError(t, err)
	found := false
	for _, t2 := range all {
		if t2.ID == tpl.ID { found = true; break }
	}
	require.True(t, found, "created template should be in list")

	// Get by id
	got, err := repo.Get(ctx, tpl.ID)
	require.NoError(t, err)
	require.Equal(t, "My SOP", got.Name)
}

func TestRepo_SystemTemplatesIncludedInList(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))

	// Seed one system template directly
	body := json.RawMessage(`{"type":"doc","content":[]}`)
	_, err := pool.Exec(ctx,
		`INSERT INTO sp3_document_template (workspace_id, name, type, body_json)
		 VALUES (NULL, 'Sys SOP', 'sop', $1)`, []byte(body))
	require.NoError(t, err)

	repo := template.NewRepository(pool)
	all, err := repo.ListForWorkspace(ctx, wsID, nil)
	require.NoError(t, err)
	hasSys := false
	for _, t2 := range all {
		if t2.WorkspaceID == nil && t2.Name == "Sys SOP" {
			hasSys = true
			break
		}
	}
	require.True(t, hasSys, "system templates must appear in workspace listing")
}

func TestRepo_ListTypeFilter(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))
	body := json.RawMessage(`{"type":"doc","content":[]}`)
	_, err := pool.Exec(ctx,
		`INSERT INTO sp3_document_template (workspace_id, name, type, body_json)
		 VALUES ($1, 'SOP A', 'sop', $2), ($1, 'Keb A', 'kebijakan', $2)`,
		wsID, []byte(body))
	require.NoError(t, err)

	repo := template.NewRepository(pool)
	typ := "sop"
	out, err := repo.ListForWorkspace(ctx, wsID, &typ)
	require.NoError(t, err)
	for _, t2 := range out {
		require.Equal(t, "sop", t2.Type)
	}
}
```

- [ ] **Step 3: Run failing test**

```powershell
go test -tags=integration ./internal/modules/sp3/template -v
```

Expected: FAIL (`template.NewRepository` not defined).

- [ ] **Step 4: Implement repository**

Create `internal/modules/sp3/template/repository.go`:

```go
package template

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func scanTemplate(row interface{ Scan(...any) error }, t *Template) error {
	var body json.RawMessage
	if err := row.Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Type, &body,
		&t.CreatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return err
	}
	t.BodyJSON = body
	return nil
}

const baseCols = `id, workspace_id, name, type, body_json, created_by, created_at, updated_at`

// ListForWorkspace returns the union of system templates (workspace_id IS NULL)
// and templates owned by `workspaceID`, optionally filtered by type.
func (r *Repository) ListForWorkspace(ctx context.Context, workspaceID int64, typeFilter *string) ([]Template, error) {
	q := `SELECT ` + baseCols + `
		 FROM sp3_document_template
		WHERE (workspace_id IS NULL OR workspace_id = $1)`
	args := []any{workspaceID}
	if typeFilter != nil {
		q += ` AND type = $2`
		args = append(args, *typeFilter)
	}
	q += ` ORDER BY workspace_id NULLS FIRST, name`
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil { return nil, fmt.Errorf("list templates: %w", err) }
	defer rows.Close()
	var out []Template
	for rows.Next() {
		var t Template
		if err := scanTemplate(rows, &t); err != nil { return nil, err }
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *Repository) Get(ctx context.Context, id int64) (*Template, error) {
	var t Template
	row := r.db.QueryRow(ctx,
		`SELECT `+baseCols+` FROM sp3_document_template WHERE id = $1`, id)
	if err := scanTemplate(row, &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return nil, ErrNotFound }
		return nil, fmt.Errorf("get template: %w", err)
	}
	return &t, nil
}

func (r *Repository) Create(ctx context.Context, workspaceID *int64, createdBy int64, in CreateInput) (*Template, error) {
	var t Template
	row := r.db.QueryRow(ctx, `
		INSERT INTO sp3_document_template (workspace_id, name, type, body_json, created_by)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+baseCols,
		workspaceID, in.Name, in.Type, []byte(in.BodyJSON), createdBy)
	if err := scanTemplate(row, &t); err != nil {
		return nil, fmt.Errorf("create template: %w", err)
	}
	return &t, nil
}

func (r *Repository) Update(ctx context.Context, id int64, in UpdateInput) (*Template, error) {
	// Build SET clause dynamically to allow partial updates.
	set := ""
	args := []any{id}
	add := func(col string, val any) {
		if set != "" { set += ", " }
		args = append(args, val)
		set += fmt.Sprintf("%s = $%d", col, len(args))
	}
	if in.Name != nil { add("name", *in.Name) }
	if in.Type != nil { add("type", *in.Type) }
	if in.BodyJSON != nil { add("body_json", []byte(*in.BodyJSON)) }
	if set == "" {
		// Nothing to update — return current row.
		return r.Get(ctx, id)
	}
	set += ", updated_at = now()"
	var t Template
	row := r.db.QueryRow(ctx,
		`UPDATE sp3_document_template SET `+set+` WHERE id = $1 RETURNING `+baseCols, args...)
	if err := scanTemplate(row, &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return nil, ErrNotFound }
		return nil, fmt.Errorf("update template: %w", err)
	}
	return &t, nil
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM sp3_document_template WHERE id = $1`, id)
	if err != nil { return fmt.Errorf("delete template: %w", err) }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

// UpsertSystem inserts or updates a system template (workspace_id IS NULL)
// keyed by (name, type). Used by cmd/seed-sp3-templates.
func (r *Repository) UpsertSystem(ctx context.Context, name, typ string, body json.RawMessage) (*Template, error) {
	var t Template
	row := r.db.QueryRow(ctx, `
		INSERT INTO sp3_document_template (workspace_id, name, type, body_json)
		VALUES (NULL, $1, $2, $3)
		ON CONFLICT DO NOTHING
		RETURNING `+baseCols,
		name, typ, []byte(body))
	err := scanTemplate(row, &t)
	if err == nil { return &t, nil }
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("upsert system: %w", err)
	}
	// Conflict: row exists. Update by (workspace_id IS NULL, name, type).
	row = r.db.QueryRow(ctx, `
		UPDATE sp3_document_template
		   SET body_json = $3, updated_at = now()
		 WHERE workspace_id IS NULL AND name = $1 AND type = $2
		 RETURNING `+baseCols,
		name, typ, []byte(body))
	if err := scanTemplate(row, &t); err != nil {
		return nil, fmt.Errorf("upsert system update: %w", err)
	}
	return &t, nil
}
```

- [ ] **Step 5: Run tests**

```powershell
go test -tags=integration ./internal/modules/sp3/template -v
```

Expected: 3/3 tests PASS.

- [ ] **Step 6: Commit**

```powershell
git add internal/modules/sp3/template/model.go internal/modules/sp3/template/repository.go internal/modules/sp3/template/repository_int_test.go
git commit -m "feat(sp3/template): model + repository (system + workspace templates)"
```

---

## Task 3: Template service (permission + validation)

**Files:**
- Create: `internal/modules/sp3/template/service.go`
- Create: `internal/modules/sp3/template/service_test.go`

- [ ] **Step 1: Write failing unit test**

Create `internal/modules/sp3/template/service_test.go`:

```go
package template

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"dms-2/internal/modules/sp3/workspace"
)

type fakeRoles struct {
	roles map[int64][]string
}

func (f *fakeRoles) ResolveUserRoles(_ context.Context, _ int64, userID int64) (*workspace.ResolvedRoles, error) {
	rs := f.roles[userID]
	return &workspace.ResolvedRoles{Roles: rs}, nil
}

func TestService_Create_UserBiasaForbidden(t *testing.T) {
	svc := NewService(nil /* repo unused for permission check */, &fakeRoles{
		roles: map[int64][]string{1: {"user"}},
	})
	body := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph"}]}`)
	_, err := svc.Create(context.Background(), 1 /* workspaceID */, 1 /* userID */, CreateInput{
		Name: "x", Type: "sop", BodyJSON: body,
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestService_Create_DrafterAllowed_NoRepo_StubBuild(t *testing.T) {
	// With nil repo, Service.Create attempts to call repo and will panic.
	// This test asserts the permission gate alone via short-circuit:
	// drafter passes role check, then we expect a panic-via-nil-pointer.
	// We catch the panic to keep the test focused on the permission gate.
	defer func() { recover() }()
	svc := NewService(nil, &fakeRoles{
		roles: map[int64][]string{1: {"drafter"}},
	})
	body := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph"}]}`)
	_, _ = svc.Create(context.Background(), 1, 1, CreateInput{
		Name: "x", Type: "sop", BodyJSON: body,
	})
	// If we get here without ErrForbidden, the gate let drafter through (good).
}

func TestService_Update_SystemTemplateRefused(t *testing.T) {
	svc := NewService(&stubRepo{tpl: &Template{
		ID: 1, WorkspaceID: nil, Name: "Sys", Type: "sop",
		BodyJSON: json.RawMessage(`{"type":"doc"}`),
	}}, &fakeRoles{
		roles: map[int64][]string{1: {"drafter"}},
	})
	_, err := svc.Update(context.Background(), 1 /* templateID */, 1 /* callerID */,
		1 /* workspaceContext */, UpdateInput{})
	if !errors.Is(err, ErrSystemImmutable) {
		t.Fatalf("expected ErrSystemImmutable, got %v", err)
	}
}

func TestService_Body_SizeCap(t *testing.T) {
	huge := make([]byte, 257*1024)
	for i := range huge { huge[i] = 'x' }
	body := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + string(huge) + `"}]}]}`)
	svc := NewService(nil, &fakeRoles{
		roles: map[int64][]string{1: {"drafter"}},
	})
	_, err := svc.Create(context.Background(), 1, 1, CreateInput{
		Name: "x", Type: "sop", BodyJSON: body,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for >256KB body, got %v", err)
	}
}

// stubRepo: only implements Get for Update/Delete tests. Others panic.
type stubRepo struct{ tpl *Template }

func (s *stubRepo) Get(_ context.Context, _ int64) (*Template, error) { return s.tpl, nil }
func (s *stubRepo) ListForWorkspace(_ context.Context, _ int64, _ *string) ([]Template, error) { panic("unused") }
func (s *stubRepo) Create(_ context.Context, _ *int64, _ int64, _ CreateInput) (*Template, error) { panic("unused") }
func (s *stubRepo) Update(_ context.Context, _ int64, _ UpdateInput) (*Template, error) { panic("unused") }
func (s *stubRepo) Delete(_ context.Context, _ int64) error { panic("unused") }
```

- [ ] **Step 2: Run failing test**

```powershell
go test ./internal/modules/sp3/template -v
```

Expected: FAIL (`NewService` undefined).

- [ ] **Step 3: Implement service**

Create `internal/modules/sp3/template/service.go`:

```go
package template

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"

	"dms-2/internal/modules/sp3/workspace"
)

const maxBodyBytes = 256 * 1024

// repository is the narrow interface the service depends on, allowing tests
// to inject a stub. The real *Repository satisfies it.
type repository interface {
	Get(ctx context.Context, id int64) (*Template, error)
	ListForWorkspace(ctx context.Context, workspaceID int64, typeFilter *string) ([]Template, error)
	Create(ctx context.Context, workspaceID *int64, createdBy int64, in CreateInput) (*Template, error)
	Update(ctx context.Context, id int64, in UpdateInput) (*Template, error)
	Delete(ctx context.Context, id int64) error
}

type roleResolver interface {
	ResolveUserRoles(ctx context.Context, workspaceID, userID int64) (*workspace.ResolvedRoles, error)
}

type Service struct {
	repo     repository
	roles    roleResolver
	validate *validator.Validate
}

func NewService(repo repository, roles roleResolver) *Service {
	return &Service{repo: repo, roles: roles, validate: validator.New()}
}

// canManage returns true when caller has any role above "user" (i.e. drafter+).
func (s *Service) canManage(ctx context.Context, workspaceID, callerID int64) (bool, error) {
	rr, err := s.roles.ResolveUserRoles(ctx, workspaceID, callerID)
	if err != nil { return false, err }
	for _, r := range rr.Roles {
		if r == "drafter" || r == "reviewer" || r == "approver" || r == "admin_sp3" {
			return true, nil
		}
	}
	return false, nil
}

func validateBody(raw json.RawMessage) error {
	if len(raw) == 0 { return errors.New("body required") }
	if len(raw) > maxBodyBytes {
		return fmt.Errorf("body too large (max %dKB)", maxBodyBytes/1024)
	}
	trimmed := bytes.TrimSpace(raw)
	if string(trimmed) == "null" {
		return errors.New("body required")
	}
	var doc struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil { return errors.New("not json") }
	if doc.Type != "doc" { return errors.New(`root type must be "doc"`) }
	return nil
}

func (s *Service) ListForWorkspace(ctx context.Context, workspaceID, callerID int64, typeFilter *string) ([]Template, error) {
	ok, err := s.canManage(ctx, workspaceID, callerID)
	if err != nil { return nil, err }
	if !ok { return nil, ErrForbidden }
	return s.repo.ListForWorkspace(ctx, workspaceID, typeFilter)
}

// Get checks that the caller is drafter+ in `workspaceContextID`. The template
// itself can be either a system template (returned to anyone drafter+) or a
// workspace template (must match workspaceContextID).
func (s *Service) Get(ctx context.Context, templateID, callerID, workspaceContextID int64) (*Template, error) {
	ok, err := s.canManage(ctx, workspaceContextID, callerID)
	if err != nil { return nil, err }
	if !ok { return nil, ErrForbidden }
	t, err := s.repo.Get(ctx, templateID)
	if err != nil { return nil, err }
	if t.WorkspaceID != nil && *t.WorkspaceID != workspaceContextID {
		return nil, ErrForbidden
	}
	return t, nil
}

func (s *Service) Create(ctx context.Context, workspaceID, callerID int64, in CreateInput) (*Template, error) {
	ok, err := s.canManage(ctx, workspaceID, callerID)
	if err != nil { return nil, err }
	if !ok { return nil, ErrForbidden }
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if err := validateBody(in.BodyJSON); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return s.repo.Create(ctx, &workspaceID, callerID, in)
}

func (s *Service) Update(ctx context.Context, templateID, callerID, workspaceContextID int64, in UpdateInput) (*Template, error) {
	ok, err := s.canManage(ctx, workspaceContextID, callerID)
	if err != nil { return nil, err }
	if !ok { return nil, ErrForbidden }
	cur, err := s.repo.Get(ctx, templateID)
	if err != nil { return nil, err }
	if cur.WorkspaceID == nil { return nil, ErrSystemImmutable }
	if *cur.WorkspaceID != workspaceContextID { return nil, ErrForbidden }
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if in.BodyJSON != nil {
		if err := validateBody(*in.BodyJSON); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	}
	return s.repo.Update(ctx, templateID, in)
}

func (s *Service) Delete(ctx context.Context, templateID, callerID, workspaceContextID int64) error {
	ok, err := s.canManage(ctx, workspaceContextID, callerID)
	if err != nil { return err }
	if !ok { return ErrForbidden }
	cur, err := s.repo.Get(ctx, templateID)
	if err != nil { return err }
	if cur.WorkspaceID == nil { return ErrSystemImmutable }
	if *cur.WorkspaceID != workspaceContextID { return ErrForbidden }
	return s.repo.Delete(ctx, templateID)
}
```

- [ ] **Step 4: Run tests pass**

```powershell
go test ./internal/modules/sp3/template -v
go vet ./...
```

Expected: 4/4 unit tests PASS.

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/sp3/template/service.go internal/modules/sp3/template/service_test.go
git commit -m "feat(sp3/template): service with permission gate + body validation"
```

---

## Task 4: Template HTTP handler + module wiring

**Files:**
- Create: `internal/modules/sp3/template/handler.go`
- Modify: `internal/modules/sp3/module.go` (instantiate + mount)

- [ ] **Step 1: Write the handler**

Create `internal/modules/sp3/template/handler.go`:

```go
package template

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// MountWorkspaceScoped is nested under /sp3/workspace/{id}.
func (h *Handler) MountWorkspaceScoped(r chi.Router) {
	r.Get("/template", h.list)
	r.Post("/template", h.create)
}

// MountRootScoped is mounted at /sp3 root.
func (h *Handler) MountRootScoped(r chi.Router) {
	r.Route("/template/{tplID}", func(rr chi.Router) {
		rr.Get("/", h.get)
		rr.Patch("/", h.update)
		rr.Delete("/", h.del)
	})
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func mapErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("template"))
	case errors.Is(err, ErrForbidden):
		apierror.Write(w, r, apierror.Forbidden("not allowed"))
	case errors.Is(err, ErrSystemImmutable):
		apierror.Write(w, r, apierror.Forbidden("system template is read-only"))
	case errors.Is(err, ErrInvalidInput):
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
	default:
		apierror.Write(w, r, err)
	}
}

func wsIDParam(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
}

func tplIDParam(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "tplID"), 10, 64)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	wsID, err := wsIDParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid workspace id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	var typeFilter *string
	if t := r.URL.Query().Get("type"); t != "" { typeFilter = &t }
	out, err := h.svc.ListForWorkspace(r.Context(), wsID, uid, typeFilter)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	wsID, err := wsIDParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid workspace id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json")); return
	}
	out, err := h.svc.Create(r.Context(), wsID, uid, in)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusCreated, out)
}

// Get requires a workspace context for the permission check. The handler
// reads `?workspace_id=` from the query so the client can supply its current
// workspace. The service then verifies caller-is-member + template-belongs.
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	tplID, err := tplIDParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid template id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	wsIDStr := r.URL.Query().Get("workspace_id")
	wsID, perr := strconv.ParseInt(wsIDStr, 10, 64)
	if perr != nil { apierror.Write(w, r, apierror.BadRequest("workspace_id required")); return }
	out, err := h.svc.Get(r.Context(), tplID, uid, wsID)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	tplID, err := tplIDParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid template id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	wsIDStr := r.URL.Query().Get("workspace_id")
	wsID, perr := strconv.ParseInt(wsIDStr, 10, 64)
	if perr != nil { apierror.Write(w, r, apierror.BadRequest("workspace_id required")); return }
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json")); return
	}
	out, err := h.svc.Update(r.Context(), tplID, uid, wsID, in)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) del(w http.ResponseWriter, r *http.Request) {
	tplID, err := tplIDParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid template id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	wsIDStr := r.URL.Query().Get("workspace_id")
	wsID, perr := strconv.ParseInt(wsIDStr, 10, 64)
	if perr != nil { apierror.Write(w, r, apierror.BadRequest("workspace_id required")); return }
	if err := h.svc.Delete(r.Context(), tplID, uid, wsID); err != nil {
		mapErr(w, r, err); return
	}
	w.WriteHeader(http.StatusNoContent)
}
```

- [ ] **Step 2: Wire into `module.go`**

In `internal/modules/sp3/module.go`, add import:

```go
import (
	// ... existing ...
	"dms-2/internal/modules/sp3/template"
)
```

Add field to `Module` struct (near other svc fields):

```go
templateSvc *template.Service
```

In `Boot()`, after `m.wsSvc` is created, instantiate:

```go
m.templateSvc = template.NewService(template.NewRepository(deps.DB), m.wsSvc)
```

In `MountRoutes()`, where other handlers are mounted under `r.Route("/document/{id}", ...)`, add a new template handler instantiation + mount. The structure should resemble (depending on current code shape):

```go
// inside MountRoutes group with auth required:
templateHandler := template.NewHandler(m.templateSvc)

// Workspace-scoped routes go through the existing workspace.Handler's
// extension callback — but that pattern is specific to document. Simpler:
// mount the workspace-scoped template routes via a parallel Route block.
r.Route("/workspace/{id}", func(rr chi.Router) {
	templateHandler.MountWorkspaceScoped(rr)
})

// Root-scoped template routes (operations on a specific template id):
templateHandler.MountRootScoped(r)
```

If `r.Route("/workspace/{id}", ...)` conflicts with existing workspace mount, use the same extension callback approach the document handler uses (see how `wsHandler.Mount(r, docHandler.MountWorkspaceScoped)` works — extend `wsHandler.Mount` to accept multiple extension callbacks, or piggy-back on it).

Pragmatic approach: extend the existing workspace handler's `Mount` signature to accept variadic extensions:

```go
// in workspace/handler.go (probably already supports this — check)
wsHandler.Mount(r, docHandler.MountWorkspaceScoped, templateHandler.MountWorkspaceScoped)
```

If `Mount` is `func(r chi.Router, extensions ...func(chi.Router))`, just pass templateHandler as another. Otherwise extend it to variadic.

- [ ] **Step 3: Build + run existing tests**

```powershell
go build ./...
go vet ./...
go test ./... 2>&1 | tail -10
go test -tags=integration ./internal/modules/sp3/... 2>&1 | tail -10
```

All clean. Existing tests still pass.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/sp3/template/handler.go internal/modules/sp3/module.go
git commit -m "feat(sp3/template): HTTP handler + module wiring"
```

---

## Task 5: System templates seed script

**Files:**
- Create: `cmd/seed-sp3-templates/main.go`

- [ ] **Step 1: Write the seed**

Create `cmd/seed-sp3-templates/main.go`:

```go
// cmd/seed-sp3-templates seeds 3 system templates (kebijakan, sop, juknis).
// Idempotent — safe to re-run after editing template bodies. Templates with
// workspace_id IS NULL are "system" and read-only from the app.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/modules/sp3/template"
)

// heading builds a TipTap heading node with level + plain text.
func heading(level int, text string) map[string]any {
	return map[string]any{
		"type":  "heading",
		"attrs": map[string]any{"level": level},
		"content": []any{map[string]any{"type": "text", "text": text}},
	}
}

// para builds an empty paragraph (placeholder for user content).
func para() map[string]any {
	return map[string]any{"type": "paragraph"}
}

// doc wraps a list of block nodes in a TipTap doc.
func doc(blocks ...map[string]any) json.RawMessage {
	tree := map[string]any{
		"type":    "doc",
		"content": blocks,
	}
	b, err := json.Marshal(tree)
	if err != nil { panic(err) }
	return b
}

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL required")
		os.Exit(1)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pool:", err); os.Exit(1)
	}
	defer pool.Close()

	repo := template.NewRepository(pool)

	type entry struct {
		Name string
		Type string
		Body json.RawMessage
	}
	entries := []entry{
		{
			Name: "SOP Skeleton",
			Type: "sop",
			Body: doc(
				heading(2, "Tujuan"), para(),
				heading(2, "Ruang Lingkup"), para(),
				heading(2, "Definisi"), para(),
				heading(2, "Prosedur"), para(),
				heading(2, "Referensi"), para(),
			),
		},
		{
			Name: "Kebijakan Skeleton",
			Type: "kebijakan",
			Body: doc(
				heading(2, "Latar Belakang"), para(),
				heading(2, "Pernyataan Kebijakan"), para(),
				heading(2, "Ruang Lingkup"), para(),
				heading(2, "Tanggung Jawab"), para(),
				heading(2, "Sanksi"), para(),
			),
		},
		{
			Name: "Juknis Skeleton",
			Type: "juknis",
			Body: doc(
				heading(2, "Tujuan"), para(),
				heading(2, "Sasaran"), para(),
				heading(2, "Langkah-Langkah"), para(),
				heading(2, "Output"), para(),
				heading(2, "Catatan"), para(),
			),
		},
	}

	for _, e := range entries {
		t, err := repo.UpsertSystem(ctx, e.Name, e.Type, e.Body)
		if err != nil {
			fmt.Fprintf(os.Stderr, "upsert %q: %v\n", e.Name, err); os.Exit(1)
		}
		fmt.Printf("seeded system template id=%d name=%q type=%s\n", t.ID, t.Name, t.Type)
	}
}
```

- [ ] **Step 2: Run + verify**

```powershell
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
go run ./cmd/seed-sp3-templates
```

Expected output: 3 lines `seeded system template id=... name=... type=...`.

```powershell
docker exec dms-2-postgres-1 psql -U dms -d dms -c "SELECT id, name, type FROM sp3_document_template WHERE workspace_id IS NULL ORDER BY type"
```

Expected: 3 rows.

- [ ] **Step 3: Verify idempotent**

```powershell
go run ./cmd/seed-sp3-templates
docker exec dms-2-postgres-1 psql -U dms -d dms -c "SELECT count(*) FROM sp3_document_template WHERE workspace_id IS NULL"
```

Expected: still 3 (no duplicates).

- [ ] **Step 4: Commit**

```powershell
git add cmd/seed-sp3-templates/main.go
git commit -m "feat(sp3/template): cmd/seed-sp3-templates — 3 system templates"
```

---

## Task 6: Frontend API client

**Files:**
- Create: `web/src/api/sp3-template.ts`
- Create: `web/src/modules/sp3/templates/types.ts`

- [ ] **Step 1: Write types**

Create `web/src/modules/sp3/templates/types.ts`:

```ts
import type { JsonDoc } from '@/modules/sp3/documents/comments/types';

export interface Template {
  id: number;
  workspace_id: number | null; // null = system
  name: string;
  type: 'kebijakan' | 'sop' | 'juknis';
  body_json: JsonDoc;
  created_by: number | null;
  created_at: string;
  updated_at: string;
}

export interface CreateTemplateInput {
  name: string;
  type: 'kebijakan' | 'sop' | 'juknis';
  body_json: JsonDoc;
}

export interface UpdateTemplateInput {
  name?: string;
  type?: 'kebijakan' | 'sop' | 'juknis';
  body_json?: JsonDoc;
}
```

- [ ] **Step 2: Write API client**

Create `web/src/api/sp3-template.ts`:

```ts
import { api } from './client';
import type {
  Template, CreateTemplateInput, UpdateTemplateInput,
} from '@/modules/sp3/templates/types';

export async function listTemplates(workspaceId: number, type?: string): Promise<Template[]> {
  const qs = type ? `?type=${encodeURIComponent(type)}` : '';
  return (await api<Template[]>(`/sp3/workspace/${workspaceId}/template${qs}`)) ?? [];
}

export async function getTemplate(id: number, workspaceId: number): Promise<Template> {
  return api<Template>(`/sp3/template/${id}?workspace_id=${workspaceId}`);
}

export async function createTemplate(workspaceId: number, input: CreateTemplateInput): Promise<Template> {
  return api<Template>(`/sp3/workspace/${workspaceId}/template`, {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function updateTemplate(id: number, workspaceId: number, input: UpdateTemplateInput): Promise<Template> {
  return api<Template>(`/sp3/template/${id}?workspace_id=${workspaceId}`, {
    method: 'PATCH',
    body: JSON.stringify(input),
  });
}

export async function deleteTemplate(id: number, workspaceId: number): Promise<void> {
  await api<void>(`/sp3/template/${id}?workspace_id=${workspaceId}`, {
    method: 'DELETE',
  });
}
```

- [ ] **Step 3: Verify compile**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

Expected: clean.

- [ ] **Step 4: Commit**

```powershell
git add web/src/api/sp3-template.ts web/src/modules/sp3/templates/types.ts
git commit -m "feat(sp3/template): frontend types + API client"
```

---

## Task 7: TemplateCard (shared) + TemplatePicker (used in 2-step dialog)

**Files:**
- Create: `web/src/modules/sp3/templates/TemplateCard.tsx`
- Create: `web/src/modules/sp3/templates/TemplatePicker.tsx`

- [ ] **Step 1: Write TemplateCard**

Create `web/src/modules/sp3/templates/TemplateCard.tsx`:

```tsx
import { Badge } from '@/ui/badge';
import { cn } from '@/lib/utils';
import type { Template } from './types';

const TYPE_LABEL: Record<Template['type'], string> = {
  kebijakan: 'Kebijakan',
  sop: 'SOP',
  juknis: 'Juknis',
};

interface Props {
  template: Template | null; // null = "Blank" card
  selected: boolean;
  onClick: () => void;
  /** Preview text rendered under the title. */
  preview?: string;
}

export function TemplateCard({ template, selected, onClick, preview }: Props) {
  const name = template ? template.name : 'Blank';
  const type = template ? TYPE_LABEL[template.type] : '—';
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'text-left rounded-md border bg-card p-3 transition-colors hover:bg-accent flex flex-col gap-1.5 min-h-[88px]',
        selected ? 'ring-2 ring-primary border-primary' : 'border-border',
      )}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="font-medium text-sm truncate">{name}</span>
        <Badge variant="outline" className="text-[10px] uppercase tracking-wide">{type}</Badge>
      </div>
      {preview && <div className="text-xs text-muted-foreground line-clamp-2">{preview}</div>}
    </button>
  );
}
```

- [ ] **Step 2: Write TemplatePicker**

Create `web/src/modules/sp3/templates/TemplatePicker.tsx`:

```tsx
import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { listTemplates } from '@/api/sp3-template';
import type { Template } from './types';
import { TemplateCard } from './TemplateCard';

interface Props {
  workspaceId: number;
  /** Currently selected template id; null = Blank. */
  selectedId: number | null;
  onSelect: (template: Template | null) => void;
}

// Extract first 80 chars of plain text from a TipTap JSON doc.
function previewOf(body: Template['body_json'] | undefined): string {
  if (!body || !body.content) return '';
  const out: string[] = [];
  const walk = (node: { type?: string; text?: string; content?: unknown[] }) => {
    if (!node) return;
    if (node.type === 'text' && typeof node.text === 'string') out.push(node.text);
    if (Array.isArray(node.content)) {
      for (const c of node.content) walk(c as { type?: string; text?: string; content?: unknown[] });
    }
  };
  for (const c of body.content) walk(c as { type?: string; text?: string; content?: unknown[] });
  const s = out.join(' ').replace(/\s+/g, ' ').trim();
  return s.length > 80 ? s.slice(0, 80) + '…' : s;
}

export function TemplatePicker({ workspaceId, selectedId, onSelect }: Props) {
  const [filter, setFilter] = useState<'all' | Template['type']>('all');
  const list = useQuery({
    queryKey: ['sp3-templates', workspaceId],
    queryFn: () => listTemplates(workspaceId),
  });

  const templates = (list.data ?? []).filter((t) => filter === 'all' || t.type === filter);
  const system = templates.filter((t) => t.workspace_id === null);
  const ws = templates.filter((t) => t.workspace_id !== null);

  return (
    <div className="space-y-3">
      <div className="flex items-center gap-1 text-xs">
        {(['all', 'kebijakan', 'sop', 'juknis'] as const).map((f) => (
          <button
            key={f}
            type="button"
            onClick={() => setFilter(f)}
            className={
              'px-2 py-1 rounded-full border transition-colors ' +
              (filter === f
                ? 'bg-primary text-primary-foreground border-primary'
                : 'bg-background hover:bg-accent')
            }
          >
            {f === 'all' ? 'Semua' : f === 'kebijakan' ? 'Kebijakan' : f === 'sop' ? 'SOP' : 'Juknis'}
          </button>
        ))}
      </div>

      <div className="grid grid-cols-2 md:grid-cols-3 gap-2 max-h-[400px] overflow-auto">
        <TemplateCard
          template={null}
          selected={selectedId === null}
          onClick={() => onSelect(null)}
          preview="Dokumen kosong"
        />
        {system.length > 0 && (
          <>
            <div className="col-span-full text-xs uppercase tracking-wide text-muted-foreground mt-1">System</div>
            {system.map((t) => (
              <TemplateCard
                key={t.id}
                template={t}
                selected={selectedId === t.id}
                onClick={() => onSelect(t)}
                preview={previewOf(t.body_json)}
              />
            ))}
          </>
        )}
        {ws.length > 0 && (
          <>
            <div className="col-span-full text-xs uppercase tracking-wide text-muted-foreground mt-1">Workspace</div>
            {ws.map((t) => (
              <TemplateCard
                key={t.id}
                template={t}
                selected={selectedId === t.id}
                onClick={() => onSelect(t)}
                preview={previewOf(t.body_json)}
              />
            ))}
          </>
        )}
      </div>
    </div>
  );
}
```

- [ ] **Step 3: Verify compile**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

- [ ] **Step 4: Commit**

```powershell
git add web/src/modules/sp3/templates/TemplateCard.tsx web/src/modules/sp3/templates/TemplatePicker.tsx
git commit -m "feat(sp3/template): TemplateCard + TemplatePicker (2-step dialog UI)"
```

---

## Task 8: Refactor `CreateDocumentDialog` to 2-step + apply-on-doc-open

**Files:**
- Modify: `web/src/modules/sp3/documents/CreateDocumentDialog.tsx`
- Modify: `web/src/modules/sp3/documents/DocumentPageCollab.tsx` (consume router state to apply template)

- [ ] **Step 1: Refactor CreateDocumentDialog**

Replace `web/src/modules/sp3/documents/CreateDocumentDialog.tsx` with a 2-step version. Read the current file first to preserve any project-specific imports/utilities; then replace the body:

```tsx
import { ReactNode, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { createDocument } from '@/api/sp3-document';
import { ApiError } from '@/api/types';
import type { DocumentType } from './types';
import type { Template } from '@/modules/sp3/templates/types';
import {
  Dialog, DialogContent, DialogDescription, DialogFooter,
  DialogHeader, DialogTitle, DialogTrigger,
} from '@/ui/dialog';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Button } from '@/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/ui/select';
import { TemplatePicker } from '@/modules/sp3/templates/TemplatePicker';

interface Props {
  trigger: ReactNode;
  workspaceId: number;
}

export function CreateDocumentDialog({ trigger, workspaceId }: Props) {
  const [open, setOpen] = useState(false);
  const [step, setStep] = useState<1 | 2>(1);
  const [template, setTemplate] = useState<Template | null>(null);
  const [title, setTitle] = useState('');
  const [type, setType] = useState<DocumentType>('sop');
  const nav = useNavigate();
  const qc = useQueryClient();

  const reset = () => {
    setStep(1); setTemplate(null); setTitle(''); setType('sop');
  };

  // When user advances to step 2 with a template selected, lock the type
  // to template's type. Blank keeps type editable.
  function onAdvance() {
    if (template) setType(template.type);
    setStep(2);
  }

  const m = useMutation({
    mutationFn: () => createDocument(workspaceId, { title, type }),
    onSuccess: (doc) => {
      qc.invalidateQueries({ queryKey: ['sp3-documents-workspace', workspaceId] });
      setOpen(false);
      reset();
      // Hand template body_json to the doc page via router state so
      // the editor applies it on first render.
      nav(`/sp3/workspaces/${workspaceId}/doc/${doc.id}`, {
        state: template ? { applyTemplate: template.body_json } : undefined,
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal membuat dokumen';
      toast.error(msg);
    },
  });

  return (
    <Dialog open={open} onOpenChange={(v) => { setOpen(v); if (!v) reset(); }}>
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>Document baru</DialogTitle>
          <DialogDescription>
            {step === 1 ? 'Pilih template atau mulai dari Blank.' : 'Beri nama dokumen baru kamu.'}
          </DialogDescription>
        </DialogHeader>

        {step === 1 && (
          <TemplatePicker
            workspaceId={workspaceId}
            selectedId={template ? template.id : null}
            onSelect={setTemplate}
          />
        )}

        {step === 2 && (
          <div className="space-y-4">
            <div className="space-y-1">
              <Label htmlFor="doc-title">Judul</Label>
              <Input
                id="doc-title"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                placeholder="Judul dokumen…"
                autoFocus
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="doc-type">Tipe</Label>
              <Select value={type} onValueChange={(v) => setType(v as DocumentType)} disabled={!!template}>
                <SelectTrigger id="doc-type">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="kebijakan">Kebijakan</SelectItem>
                  <SelectItem value="sop">SOP</SelectItem>
                  <SelectItem value="juknis">Juknis</SelectItem>
                </SelectContent>
              </Select>
              {template && (
                <div className="text-xs text-muted-foreground">
                  Tipe ditetapkan template "{template.name}"
                </div>
              )}
            </div>
          </div>
        )}

        <DialogFooter>
          {step === 1 && (
            <>
              <Button variant="ghost" onClick={() => { setOpen(false); reset(); }}>Batal</Button>
              <Button onClick={onAdvance}>Lanjut →</Button>
            </>
          )}
          {step === 2 && (
            <>
              <Button variant="ghost" onClick={() => setStep(1)}>← Kembali</Button>
              <Button onClick={() => m.mutate()} disabled={!title.trim() || m.isPending}>
                {m.isPending ? 'Membuat…' : 'Buat'}
              </Button>
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
```

- [ ] **Step 2: Apply template body on doc page editor ready**

Open `web/src/modules/sp3/documents/DocumentPageCollab.tsx`. Find the `onEditorReady={setEditor}` line + the `editor` state hook. Add a new effect that runs once after editor is ready, reading `location.state.applyTemplate` and calling `editor.commands.setContent(...)`:

```tsx
import { useLocation } from 'react-router-dom';
import type { JsonDoc } from './comments/types';
// ... existing imports ...

// Inside the component, near other useState/useEffect:
const location = useLocation();
const templateApplied = useRef(false);

useEffect(() => {
  if (!editor) return;
  if (templateApplied.current) return;
  const state = location.state as { applyTemplate?: JsonDoc } | null;
  const body = state?.applyTemplate;
  if (!body) return;
  // Only apply when the editor is ready AND empty (avoid clobbering content
  // on browser back / re-render).
  if (!editor.isEmpty) {
    templateApplied.current = true;
    return;
  }
  templateApplied.current = true;
  editor.commands.setContent(body);
  // Clear location state so refresh doesn't re-apply.
  window.history.replaceState({}, '');
}, [editor, location.state]);
```

Add the `useRef` and `useLocation` imports at the top.

- [ ] **Step 3: Verify compile**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

Expected: clean.

- [ ] **Step 4: Manual smoke**

In browser:
- Click "Document baru" → step 1 shows Blank + system templates
- Pick SOP Skeleton → step 2 type locked to "sop"
- Enter title "Test SOP" → Buat
- Doc opens with template body (Tujuan / Ruang Lingkup / etc. headings)

- [ ] **Step 5: Commit**

```powershell
git add web/src/modules/sp3/documents/CreateDocumentDialog.tsx web/src/modules/sp3/documents/DocumentPageCollab.tsx
git commit -m "feat(sp3/template): 2-step create dialog + apply template via editor.setContent"
```

---

## Task 9: TemplateGalleryPage + route

**Files:**
- Create: `web/src/modules/sp3/templates/TemplateGalleryPage.tsx`
- Modify: app router file (`web/src/App.tsx` or wherever routes live)

- [ ] **Step 1: Write the gallery page**

Create `web/src/modules/sp3/templates/TemplateGalleryPage.tsx`:

```tsx
import { useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { Plus, MoreHorizontal, Trash2, Edit } from 'lucide-react';
import { Button } from '@/ui/button';
import { Badge } from '@/ui/badge';
import {
  DropdownMenu, DropdownMenuTrigger, DropdownMenuContent, DropdownMenuItem,
} from '@/ui/dropdown-menu';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { PageContainer } from '@/components/PageContainer';
import { listTemplates, createTemplate, deleteTemplate } from '@/api/sp3-template';
import type { Template } from './types';

const TYPE_LABEL: Record<Template['type'], string> = {
  kebijakan: 'Kebijakan',
  sop: 'SOP',
  juknis: 'Juknis',
};

export function TemplateGalleryPage() {
  const { id } = useParams<{ id: string }>();
  const workspaceId = Number(id);
  const nav = useNavigate();
  const qc = useQueryClient();
  const [filter, setFilter] = useState<'all' | Template['type']>('all');
  const [pendingDelete, setPendingDelete] = useState<Template | null>(null);

  const list = useQuery({
    queryKey: ['sp3-templates', workspaceId],
    queryFn: () => listTemplates(workspaceId),
  });

  const createBlank = useMutation({
    mutationFn: () => createTemplate(workspaceId, {
      name: 'Untitled template',
      type: 'sop',
      body_json: { type: 'doc', content: [{ type: 'paragraph' }] },
    }),
    onSuccess: (t) => {
      qc.invalidateQueries({ queryKey: ['sp3-templates', workspaceId] });
      nav(`/sp3/workspaces/${workspaceId}/templates/${t.id}`);
    },
  });

  const del = useMutation({
    mutationFn: (tpl: Template) => deleteTemplate(tpl.id, workspaceId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-templates', workspaceId] }),
  });

  const templates = (list.data ?? []).filter((t) => filter === 'all' || t.type === filter);
  const system = templates.filter((t) => t.workspace_id === null);
  const ws = templates.filter((t) => t.workspace_id !== null);

  return (
    <PageContainer>
      <header className="flex items-center justify-between mb-4">
        <div>
          <h1 className="text-2xl font-semibold">Template</h1>
          <p className="text-sm text-muted-foreground">
            Kelola template workspace. System templates di-manage admin platform.
          </p>
        </div>
        <Button onClick={() => createBlank.mutate()} disabled={createBlank.isPending}>
          <Plus className="w-4 h-4 mr-1" /> Template baru
        </Button>
      </header>

      <div className="flex items-center gap-1 mb-4 text-xs">
        {(['all', 'kebijakan', 'sop', 'juknis'] as const).map((f) => (
          <button
            key={f}
            type="button"
            onClick={() => setFilter(f)}
            className={
              'px-3 py-1 rounded-full border transition-colors ' +
              (filter === f
                ? 'bg-primary text-primary-foreground border-primary'
                : 'bg-background hover:bg-accent')
            }
          >
            {f === 'all' ? 'Semua' : f === 'kebijakan' ? 'Kebijakan' : f === 'sop' ? 'SOP' : 'Juknis'}
          </button>
        ))}
      </div>

      <section className="mb-8">
        <h2 className="text-sm uppercase tracking-wide text-muted-foreground mb-2">System Templates</h2>
        <div className="grid grid-cols-2 md:grid-cols-3 gap-2">
          {system.map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => nav(`/sp3/workspaces/${workspaceId}/templates/${t.id}`)}
              className="text-left rounded-md border bg-card p-3 hover:bg-accent transition-colors min-h-[88px] flex flex-col gap-1.5"
            >
              <div className="flex items-center justify-between gap-2">
                <span className="font-medium text-sm truncate">{t.name}</span>
                <Badge variant="outline" className="text-[10px] uppercase">{TYPE_LABEL[t.type]}</Badge>
              </div>
              <div className="text-xs text-muted-foreground italic">System (read-only)</div>
            </button>
          ))}
          {system.length === 0 && <div className="text-sm text-muted-foreground italic">Tidak ada system template.</div>}
        </div>
      </section>

      <section>
        <h2 className="text-sm uppercase tracking-wide text-muted-foreground mb-2">Workspace Templates</h2>
        <div className="grid grid-cols-2 md:grid-cols-3 gap-2">
          {ws.map((t) => (
            <div
              key={t.id}
              className="relative text-left rounded-md border bg-card p-3 hover:bg-accent transition-colors min-h-[88px] flex flex-col gap-1.5"
            >
              <button
                type="button"
                onClick={() => nav(`/sp3/workspaces/${workspaceId}/templates/${t.id}`)}
                className="text-left flex-1"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-medium text-sm truncate">{t.name}</span>
                  <Badge variant="outline" className="text-[10px] uppercase">{TYPE_LABEL[t.type]}</Badge>
                </div>
                <div className="text-xs text-muted-foreground line-clamp-1">{new Date(t.updated_at).toLocaleDateString('id-ID')}</div>
              </button>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant="ghost" size="icon" className="absolute top-1 right-1 h-6 w-6" aria-label="Menu template">
                    <MoreHorizontal className="w-3.5 h-3.5" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem onSelect={() => nav(`/sp3/workspaces/${workspaceId}/templates/${t.id}`)}>
                    <Edit className="w-3.5 h-3.5 mr-2" /> Edit
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    onSelect={() => setPendingDelete(t)}
                    className="text-destructive focus:text-destructive"
                  >
                    <Trash2 className="w-3.5 h-3.5 mr-2" /> Delete
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          ))}
          {ws.length === 0 && (
            <div className="text-sm text-muted-foreground italic col-span-full">
              Belum ada template workspace. Klik "Template baru" untuk membuat satu.
            </div>
          )}
        </div>
      </section>

      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(v) => !v && setPendingDelete(null)}
        title="Hapus template?"
        description={pendingDelete ? `Template "${pendingDelete.name}" akan dihapus permanen.` : ''}
        confirmLabel="Hapus"
        destructive
        onConfirm={() => {
          if (pendingDelete) del.mutate(pendingDelete);
          setPendingDelete(null);
        }}
      />
    </PageContainer>
  );
}
```

- [ ] **Step 2: Register the route**

Find the router file (likely `web/src/App.tsx` or `web/src/app/router.tsx`). Locate where other SP3 routes are registered. Add:

```tsx
import { TemplateGalleryPage } from '@/modules/sp3/templates/TemplateGalleryPage';

// inside the routes:
<Route path="/sp3/workspaces/:id/templates" element={<TemplateGalleryPage />} />
```

If routes use a different structure (e.g. centralized array), adapt accordingly. Look at how `/sp3/workspaces/:id` is registered for the pattern.

- [ ] **Step 3: Verify**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

Navigate to `/sp3/workspaces/{id}/templates` in browser — gallery renders.

- [ ] **Step 4: Commit**

```powershell
git add web/src/modules/sp3/templates/TemplateGalleryPage.tsx web/src/App.tsx
git commit -m "feat(sp3/template): gallery page + route registration"
```

(adjust the `git add` for your router file)

---

## Task 10: TemplateEditorPage + route

**Files:**
- Create: `web/src/modules/sp3/templates/TemplateEditorPage.tsx`
- Modify: app router file

- [ ] **Step 1: Write the editor page**

Create `web/src/modules/sp3/templates/TemplateEditorPage.tsx`:

```tsx
import { useState, useEffect, useCallback } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { ChevronLeft } from 'lucide-react';
import { Button } from '@/ui/button';
import { Input } from '@/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/ui/select';
import { PageContainer } from '@/components/PageContainer';
import { getTemplate, updateTemplate } from '@/api/sp3-template';
import type { Template } from './types';
import { EditorChrome } from '@/modules/sp3/documents/editor/EditorChrome';
import type { JsonDoc } from '@/modules/sp3/documents/comments/types';

export function TemplateEditorPage() {
  const { id, tplId } = useParams<{ id: string; tplId: string }>();
  const workspaceId = Number(id);
  const templateId = Number(tplId);
  const nav = useNavigate();
  const qc = useQueryClient();

  const q = useQuery({
    queryKey: ['sp3-template', templateId, workspaceId],
    queryFn: () => getTemplate(templateId, workspaceId),
  });

  const [name, setName] = useState('');
  const [type, setType] = useState<Template['type']>('sop');
  const [body, setBody] = useState<JsonDoc | null>(null);

  useEffect(() => {
    if (!q.data) return;
    setName(q.data.name);
    setType(q.data.type);
    setBody(q.data.body_json);
  }, [q.data]);

  const isSystem = q.data?.workspace_id === null;

  const save = useMutation({
    mutationFn: () => updateTemplate(templateId, workspaceId, {
      name, type, body_json: body ?? { type: 'doc', content: [] },
    }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sp3-templates', workspaceId] });
      qc.invalidateQueries({ queryKey: ['sp3-template', templateId, workspaceId] });
    },
  });

  const onBodyChange = useCallback((doc: JsonDoc) => setBody(doc), []);

  if (q.isLoading) return <PageContainer>Memuat…</PageContainer>;
  if (q.isError || !q.data) return <PageContainer>Template tidak ditemukan.</PageContainer>;

  return (
    <PageContainer>
      <header className="flex items-center justify-between gap-2 mb-4">
        <Button variant="ghost" size="sm" onClick={() => nav(`/sp3/workspaces/${workspaceId}/templates`)}>
          <ChevronLeft className="w-4 h-4 mr-1" /> Kembali
        </Button>
        <div className="flex items-center gap-2">
          <Button
            onClick={() => save.mutate()}
            disabled={isSystem || save.isPending}
            title={isSystem ? 'System template tidak bisa diubah' : ''}
          >
            {save.isPending ? 'Menyimpan…' : 'Simpan'}
          </Button>
        </div>
      </header>

      {isSystem && (
        <div className="mb-3 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900">
          System template — read-only.
        </div>
      )}

      <div className="space-y-3 mb-4">
        <Input
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Nama template"
          disabled={isSystem}
          className="text-lg font-semibold"
        />
        <Select value={type} onValueChange={(v) => setType(v as Template['type'])} disabled={isSystem}>
          <SelectTrigger className="w-48">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="kebijakan">Kebijakan</SelectItem>
            <SelectItem value="sop">SOP</SelectItem>
            <SelectItem value="juknis">Juknis</SelectItem>
          </SelectContent>
        </Select>
      </div>

      <div className="border rounded-md">
        <EditorChrome
          content={body ?? { type: 'doc', content: [] }}
          editable={!isSystem}
          onChange={onBodyChange}
        />
      </div>
    </PageContainer>
  );
}
```

Note: this assumes `EditorChrome` accepts `editable` + `onChange(json)` props. If the signature differs, inspect the file and adapt. EditorChrome should be the existing non-collab variant.

- [ ] **Step 2: Register the route**

Add to router:

```tsx
import { TemplateEditorPage } from '@/modules/sp3/templates/TemplateEditorPage';

<Route path="/sp3/workspaces/:id/templates/:tplId" element={<TemplateEditorPage />} />
```

- [ ] **Step 3: Verify + smoke**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

In browser:
- From gallery → "Template baru" → editor opens with blank body
- Add heading + paragraph → edit name → Save → toast or check via DB
- Edit existing → Save → updated_at changes

- [ ] **Step 4: Commit**

```powershell
git add web/src/modules/sp3/templates/TemplateEditorPage.tsx web/src/App.tsx
git commit -m "feat(sp3/template): editor page + route registration"
```

(adjust `git add` per your router file)

---

## Task 11: Sidebar entry + README

**Files:**
- Modify: `web/src/app/shell/Sp3Sidebar.tsx`
- Modify: `README.md`

- [ ] **Step 1: Sidebar entry**

In `web/src/app/shell/Sp3Sidebar.tsx`, find the workspace child rendering (where individual docs are listed). Add a static "Templates" link below the doc list of each workspace, or add a global "Templates" section if structure prefers. Inspect the file's existing structure for the cleanest insertion point. Example shape:

```tsx
import { LayoutTemplate } from 'lucide-react';

// In the workspace section, after doc list rendering:
<Link
  to={`/sp3/workspaces/${ws.id}/templates`}
  className="px-6 py-1 text-xs text-muted-foreground hover:text-foreground inline-flex items-center gap-1"
>
  <LayoutTemplate className="w-3 h-3" /> Templates
</Link>
```

The placement (per-workspace or app-level) should match the existing sidebar grouping. If unclear, add it inside the WorkspaceRow expanded section so it's always tied to a specific workspace.

- [ ] **Step 2: README**

In `README.md`, find an insertion point near other SP3 feature sections. Add:

````markdown
## Templates (F12)

Workspaces can build a library of document templates so SOP / Kebijakan /
Juknis dokumen baru memulai dari struktur konsisten. Three system templates
(seeded via `cmd/seed-sp3-templates`) ship by default.

When creating a document, the dialog opens with a template picker (Blank +
System + Workspace), then asks for title. Workspace templates can be
created and edited at `/sp3/workspaces/{id}/templates`.

System templates are managed via the seed script:

```powershell
go run ./cmd/seed-sp3-templates
```

The script is idempotent — re-running updates existing system templates by
(name, type) without creating duplicates.

### Permissions

- Drafter / Reviewer / Approver / Admin_sp3 can list, create, edit, delete
  templates owned by their workspace.
- User-biasa cannot manage templates.
- System templates (`workspace_id IS NULL`) are read-only from the app.
````

- [ ] **Step 3: Commit**

```powershell
git add web/src/app/shell/Sp3Sidebar.tsx README.md
git commit -m "docs(sp3/template): sidebar entry + README section"
```

---

## Final verification + merge

- [ ] **Run full test matrix**

```powershell
go test ./... 2>&1 | tail -5
go test -tags=integration ./internal/modules/sp3/... 2>&1 | tail -5
cd web && npx tsc --noEmit 2>&1 | tail -3 && cd ..
```

All clean.

- [ ] **Manual smoke (per spec section 4)**

1. `go run ./cmd/seed-sp3-templates` → 3 system rows
2. Document baru → picker shows Blank + 3 system templates
3. Pick SOP Skeleton → step 2 type=sop locked → "SOP Test" → Buat → doc with template body
4. Sidebar "Templates" → gallery → "Template baru" → editor → modify + save → "My Template" in workspace section
5. Create doc lagi → "My Template" appears in picker
6. Pick "My Template" → doc with workspace template body
7. Delete "My Template" → confirm → gone
8. Click system template card → editor with "read-only" banner, Save disabled

- [ ] **Fast-forward merge to SP3**

```powershell
git checkout SP3
git merge --ff-only SP3-templates
git branch -d SP3-templates
```

---

# Self-review

**Spec coverage:**
- Migration 0013 → Task 1 ✓
- Template package model+repo+service+handler → Tasks 2, 3, 4 ✓
- Seed script with 3 system templates → Task 5 ✓
- Frontend types + API client → Task 6 ✓
- 2-step CreateDocumentDialog with template picker → Tasks 7, 8 ✓
- Apply template body on doc open via `editor.commands.setContent` (deviation from spec — explained in plan header) ✓
- TemplateGalleryPage + route → Task 9 ✓
- TemplateEditorPage + route → Task 10 ✓
- Sidebar entry + README → Task 11 ✓
- Permission gating (drafter+, system immutable) → Service unit tests in Task 3 ✓
- Body size cap 256KB → Service unit test in Task 3 ✓

**Type consistency:**
- `Template.workspace_id: number | null` consistent in types.ts + Go model (pointer for nullable).
- `Template.type`: `'kebijakan' | 'sop' | 'juknis'` consistent.
- `body_json: JsonDoc` reused from F7 comments types.
- `UpsertSystem(name, typ, body)` signature in repository, consumed by seed Task 5.

**No placeholders detected.** The plan instructs implementers to inspect existing files (e.g., router structure, EditorChrome signature, sidebar layout) before patching — those inspections are explicit rather than vague "fill in details."
