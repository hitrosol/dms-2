# Shell + Workspace UX Notion Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Restructure DMS-2 shell to a 2-zone layout (sidebar full-height + top column with Topbar+main) with Notion-style sectioned workspace tree in SP3, Claude-Code-style bottom-left user menu, and top bar with app switcher dropdown + breadcrumb + quick action placeholders. Document content area stays placeholder pending Plan 2.

**Architecture:** Backend gets a new `sp3_workspace_favorite` table and two favorite endpoints, plus `GET /auth/me` for user identity. Frontend shell removes the AppSwitcher rail and dispatches the sidebar by URL prefix (`/sp3/*` → `Sp3Sidebar`, `/admin/*` → `AdminSidebar`). SP3 sidebar shows workspaces bucketed client-side into MY / SHARED / FAVORITES via `created_by == user.id` + `is_favorite`. Old `Detail.tsx` (4-tab) is split into a workspace home (`/sp3/workspaces/:id`), a settings sub-page (`/sp3/workspaces/:id/settings`), and a document placeholder (`/sp3/workspaces/:id/doc/:docId`).

**Tech Stack:** Go (existing chi router + pgxpool + go-playground/validator) + React 18 + Vite + TypeScript + Tailwind + shadcn/ui (already installed in SP3 from polish branch) + react-query + lucide-react + sonner. No new npm dependencies.

**Spec:** `docs/superpowers/specs/2026-05-23-shell-notion-redesign-design.md`

**Branch:** `SP3-shell-notion` (active, from `SP3` which contains all polish work)

---

## Working environment

All commands run from `D:/DMS-2` unless specified. PowerShell is the user shell; Bash also available via the tool.

Services typically running in background:
- Postgres docker container: `docker compose up -d postgres`
- Backend server (run from `D:/DMS-2`):
  ```powershell
  $env:DATABASE_URL='postgres://dms:dms@localhost:5432/dms?sslmode=disable'; $env:PORT='8080'; $env:ENV='development'; $env:SESSION_COOKIE_SECURE='false'; $env:SESSION_IDLE_TIMEOUT_MIN='30'; $env:SESSION_ABSOLUTE_TIMEOUT_MIN='720'; go run ./cmd/server
  ```
- Vite dev server (from `D:/DMS-2/web`): `npm run dev`

For E2E (Playwright targets `http://localhost:8080`):
1. Build frontend: `make web-embed` (from polish branch — builds React + copies `web/dist` to `internal/platform/httpserver/webdist`)
2. Restart Go server so `go:embed` picks up new build
3. Run: `npm --prefix web run test:e2e`

Admin login: `admin` / `changeme123` (or `newpass123` if already rotated). Reset via `go run ./cmd/reset-admin` if needed.

---

## File Structure Plan

### Backend — created files

```
internal/modules/sp3/migrations/0002_workspace_favorite.up.sql          # NEW
internal/modules/sp3/migrations/0002_workspace_favorite.down.sql        # NEW
```

### Backend — modified files

```
internal/modules/sp3/workspace/model.go                                 # add IsFavorite field
internal/modules/sp3/workspace/repository.go                            # add Favorite/Unfavorite + tweak List/Get queries
internal/modules/sp3/workspace/service.go                               # add Favorite/Unfavorite
internal/modules/sp3/workspace/handler.go                               # add 2 favorite endpoints
internal/modules/core/auth/service.go                                   # add UserRepoAPI.Get + GetUser method
internal/modules/core/auth/handler.go                                   # add GET /auth/me endpoint
internal/modules/core/auth/password_test.go                             # add Get to fakeUserRepoExt
```

### Frontend — created files

```
web/src/app/shell/AppSwitcherDropdown.tsx        # NEW — replaces AppSwitcher.tsx
web/src/app/shell/AdminSidebar.tsx               # NEW — extracted from Sidebar.tsx
web/src/app/shell/Sp3Sidebar.tsx                 # NEW — workspace tree
web/src/app/shell/UserMenu.tsx                   # NEW — bottom-left popover
web/src/modules/sp3/state/sidebarState.ts        # NEW — localStorage helpers
web/src/api/sp3-favorite.ts                      # NEW — favorite API client
web/src/modules/sp3/workspaces/Landing.tsx       # NEW — /sp3 empty state
web/src/modules/sp3/workspaces/Home.tsx          # NEW — workspace home
web/src/modules/sp3/workspaces/Settings.tsx      # NEW — workspace settings (Members/Teams/General)
web/src/modules/sp3/workspaces/GeneralForm.tsx   # NEW — General tab form
web/src/modules/sp3/workspaces/DocumentPlaceholder.tsx  # NEW — Plan 2 placeholder
web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx     # NEW — placeholder doc tree in sidebar
```

### Frontend — modified files

```
web/src/api/sp3-workspace.ts                     # add is_favorite field to Workspace type
web/src/api/auth.ts                              # NEW or add to existing — getMe()
web/src/app/auth/AuthContext.tsx                 # fetch /auth/me on load → populate user.id
web/src/app/shell/Layout.tsx                     # 2-zone restructure
web/src/app/shell/Sidebar.tsx                    # dispatch Sp3Sidebar vs AdminSidebar by URL
web/src/app/shell/Topbar.tsx                     # add AppSwitcherDropdown + quick actions, remove user dropdown
web/src/modules/sp3/index.tsx                    # new route structure
web/src/modules/sp3/workspaces/route.tsx         # update exports
web/src/App.tsx                                  # redirect "/" → "/sp3"
web/tests/sp3-workspace.spec.ts                  # update for new routes/selectors
```

### Frontend — deleted files

```
web/src/app/shell/AppSwitcher.tsx                # rail gone
web/src/modules/sp3/workspaces/List.tsx          # sidebar replaces it
web/src/modules/sp3/workspaces/Detail.tsx        # split into Landing/Home/Settings
```

---

## Task 1: Backend migration — `sp3_workspace_favorite` table

**Files:**
- Create: `internal/modules/sp3/migrations/0002_workspace_favorite.up.sql`
- Create: `internal/modules/sp3/migrations/0002_workspace_favorite.down.sql`

- [ ] **Step 1: Create up migration**

```sql
-- internal/modules/sp3/migrations/0002_workspace_favorite.up.sql
BEGIN;

CREATE TABLE sp3_workspace_favorite (
  user_id      BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  workspace_id BIGINT NOT NULL REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  added_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (user_id, workspace_id)
);

CREATE INDEX idx_sp3_workspace_favorite_user ON sp3_workspace_favorite(user_id);

COMMIT;
```

- [ ] **Step 2: Create down migration**

```sql
-- internal/modules/sp3/migrations/0002_workspace_favorite.down.sql
BEGIN;
DROP TABLE IF EXISTS sp3_workspace_favorite;
COMMIT;
```

- [ ] **Step 3: Run migration**

```powershell
$env:DATABASE_URL='postgres://dms:dms@localhost:5432/dms?sslmode=disable'; go run ./cmd/migrate up
```

Expected: `time=... level=INFO msg="all migrations applied"` (and one new line indicating sp3 migration 0002).

- [ ] **Step 4: Verify table exists**

```bash
docker exec dms-2-postgres-1 psql -U dms -d dms -c "\d sp3_workspace_favorite"
```

Expected output includes columns `user_id`, `workspace_id`, `added_at` and PRIMARY KEY `(user_id, workspace_id)`.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/sp3/migrations/0002_workspace_favorite.up.sql internal/modules/sp3/migrations/0002_workspace_favorite.down.sql
git commit -m "feat(sp3): migration 0002 — sp3_workspace_favorite table"
```

---

## Task 2: Backend — favorite repository + service + handler + is_favorite in responses

**Files:**
- Modify: `internal/modules/sp3/workspace/model.go`
- Modify: `internal/modules/sp3/workspace/repository.go`
- Modify: `internal/modules/sp3/workspace/service.go`
- Modify: `internal/modules/sp3/workspace/handler.go`

- [ ] **Step 1: Add `IsFavorite` to Workspace struct**

Edit `internal/modules/sp3/workspace/model.go`, change the `Workspace` struct (lines 11-22) to:

```go
type Workspace struct {
	ID               int64           `json:"id"`
	Name             string          `json:"name"`
	Slug             string          `json:"slug"`
	Description      *string         `json:"description,omitempty"`
	NumberingPattern string          `json:"numbering_pattern"`
	Settings         json.RawMessage `json:"settings"`
	IsFavorite       bool            `json:"is_favorite"`
	CreatedAt        time.Time       `json:"created_at"`
	CreatedBy        *int64          `json:"created_by,omitempty"`
	UpdatedAt        time.Time       `json:"updated_at"`
	UpdatedBy        *int64          `json:"updated_by,omitempty"`
}
```

- [ ] **Step 2: Update repository.go — `Get`, `ListForUser`, `Create`, `Update` queries to project `is_favorite`**

Note: `Create` is called via `Service.Create` which doesn't know the calling user's ID. To avoid plumbing user IDs through every call, **new pattern**: keep `Create` returning a zero `IsFavorite` (just inserted, can't be favorited yet), and add a `userID` parameter to `Get` and `ListForUser`. `Update` calls `Get` internally so it'll propagate.

Replace `internal/modules/sp3/workspace/repository.go` contents wholesale with the updated version below. Key changes:
- `Get(ctx, id)` → `Get(ctx, id, userID)` — userID may be 0 for system contexts (returns is_favorite=false)
- `ListForUser` unchanged signature but now LEFT JOINs favorite table and projects `is_favorite`
- `Update(ctx, id, in)` → `Update(ctx, id, userID, in)` — passes userID through to inner Get
- `Create` unchanged (new workspace cannot be favorite for anyone yet)
- New methods: `AddFavorite`, `RemoveFavorite`

```go
package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound  = errors.New("workspace: not found")
	ErrSlugTaken = errors.New("workspace: slug already used")
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, in CreateInput) (*Workspace, error) {
	pattern := "{TYPE}/{DEPT}/{YYYY}/{NNN}"
	if in.NumberingPattern != nil && *in.NumberingPattern != "" {
		pattern = *in.NumberingPattern
	}
	var ws Workspace
	err := r.db.QueryRow(ctx, `
		INSERT INTO sp3_workspace (name, slug, description, numbering_pattern)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, slug, description, numbering_pattern, settings_json,
		          created_at, created_by, updated_at, updated_by`,
		in.Name, in.Slug, in.Description, pattern,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Description,
		&ws.NumberingPattern, &ws.Settings,
		&ws.CreatedAt, &ws.CreatedBy, &ws.UpdatedAt, &ws.UpdatedBy)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrSlugTaken
		}
		return nil, fmt.Errorf("create workspace: %w", err)
	}
	ws.IsFavorite = false
	return &ws, nil
}

// Get fetches a workspace and includes the current user's favorite flag.
// Pass userID=0 to skip the favorite lookup (always false).
func (r *Repository) Get(ctx context.Context, id, userID int64) (*Workspace, error) {
	var ws Workspace
	err := r.db.QueryRow(ctx, `
		SELECT w.id, w.name, w.slug, w.description, w.numbering_pattern, w.settings_json,
		       w.created_at, w.created_by, w.updated_at, w.updated_by,
		       (f.user_id IS NOT NULL) AS is_favorite
		  FROM sp3_workspace w
		  LEFT JOIN sp3_workspace_favorite f
		         ON f.workspace_id = w.id AND f.user_id = $2
		 WHERE w.id = $1`, id, userID,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Description,
		&ws.NumberingPattern, &ws.Settings,
		&ws.CreatedAt, &ws.CreatedBy, &ws.UpdatedAt, &ws.UpdatedBy,
		&ws.IsFavorite)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get workspace: %w", err)
	}
	return &ws, nil
}

func (r *Repository) Update(ctx context.Context, id, userID int64, in UpdateInput) (*Workspace, error) {
	sets := []string{}
	args := []any{}
	idx := 1
	if in.Name != nil {
		sets = append(sets, fmt.Sprintf("name = $%d", idx))
		args = append(args, *in.Name)
		idx++
	}
	if in.Description != nil {
		sets = append(sets, fmt.Sprintf("description = $%d", idx))
		args = append(args, *in.Description)
		idx++
	}
	if in.NumberingPattern != nil {
		sets = append(sets, fmt.Sprintf("numbering_pattern = $%d", idx))
		args = append(args, *in.NumberingPattern)
		idx++
	}
	if len(sets) == 0 {
		return r.Get(ctx, id, userID)
	}
	args = append(args, id)
	q := fmt.Sprintf("UPDATE sp3_workspace SET %s WHERE id = $%d", strings.Join(sets, ", "), idx)
	tag, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("update workspace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return r.Get(ctx, id, userID)
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, "DELETE FROM sp3_workspace WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete workspace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListForUser returns workspaces where the user is a member, with is_favorite
// flag populated from their personal favorite table row (if any).
func (r *Repository) ListForUser(ctx context.Context, userID int64) ([]*Workspace, error) {
	rows, err := r.db.Query(ctx, `
		SELECT w.id, w.name, w.slug, w.description, w.numbering_pattern, w.settings_json,
		       w.created_at, w.created_by, w.updated_at, w.updated_by,
		       (f.user_id IS NOT NULL) AS is_favorite
		  FROM sp3_workspace w
		  JOIN sp3_workspace_member m ON m.workspace_id = w.id
		  LEFT JOIN sp3_workspace_favorite f
		         ON f.workspace_id = w.id AND f.user_id = $1
		 WHERE m.user_id = $1
		 ORDER BY w.name`, userID)
	if err != nil {
		return nil, fmt.Errorf("list workspaces for user: %w", err)
	}
	defer rows.Close()
	out := []*Workspace{}
	for rows.Next() {
		var ws Workspace
		if err := rows.Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Description,
			&ws.NumberingPattern, &ws.Settings,
			&ws.CreatedAt, &ws.CreatedBy, &ws.UpdatedAt, &ws.UpdatedBy,
			&ws.IsFavorite); err != nil {
			return nil, err
		}
		out = append(out, &ws)
	}
	return out, rows.Err()
}

// AddFavorite idempotently marks workspace as favorite for the user.
func (r *Repository) AddFavorite(ctx context.Context, workspaceID, userID int64) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sp3_workspace_favorite (workspace_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, workspaceID, userID)
	return err
}

// RemoveFavorite idempotently removes a favorite (no-op if not present).
func (r *Repository) RemoveFavorite(ctx context.Context, workspaceID, userID int64) error {
	_, err := r.db.Exec(ctx,
		"DELETE FROM sp3_workspace_favorite WHERE workspace_id=$1 AND user_id=$2",
		workspaceID, userID)
	return err
}

// WorkspaceExists returns true if the row exists. Used by favorite handler
// to return 404 before touching the favorite table.
func (r *Repository) WorkspaceExists(ctx context.Context, id int64) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM sp3_workspace WHERE id = $1)", id).Scan(&exists)
	return exists, err
}

// --- Member operations ---

func (r *Repository) AddMember(ctx context.Context, workspaceID, userID int64) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sp3_workspace_member (workspace_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, workspaceID, userID)
	return err
}

func (r *Repository) RemoveMember(ctx context.Context, workspaceID, userID int64) error {
	_, err := r.db.Exec(ctx,
		"DELETE FROM sp3_workspace_member WHERE workspace_id=$1 AND user_id=$2",
		workspaceID, userID)
	return err
}

func (r *Repository) ListMembers(ctx context.Context, workspaceID int64) ([]Member, error) {
	rows, err := r.db.Query(ctx, `
		SELECT workspace_id, user_id, added_at, added_by
		  FROM sp3_workspace_member WHERE workspace_id = $1`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.WorkspaceID, &m.UserID, &m.AddedAt, &m.AddedBy); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *Repository) IsMember(ctx context.Context, workspaceID, userID int64) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM sp3_workspace_member WHERE workspace_id=$1 AND user_id=$2)",
		workspaceID, userID).Scan(&exists)
	return exists, err
}

// --- Role assignment operations ---

func (r *Repository) GrantRole(ctx context.Context, workspaceID int64, role string,
	principalType string, principalID int64) (*RoleAssignment, error) {
	var ra RoleAssignment
	err := r.db.QueryRow(ctx, `
		INSERT INTO sp3_workspace_role_assignment
			(workspace_id, role, principal_type, principal_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (workspace_id, role, principal_type, principal_id) DO UPDATE
		SET workspace_id = EXCLUDED.workspace_id
		RETURNING id, workspace_id, role::text, principal_type::text, principal_id,
		          granted_at, granted_by`,
		workspaceID, role, principalType, principalID,
	).Scan(&ra.ID, &ra.WorkspaceID, &ra.Role, &ra.PrincipalType,
		&ra.PrincipalID, &ra.GrantedAt, &ra.GrantedBy)
	if err != nil {
		return nil, fmt.Errorf("grant role: %w", err)
	}
	return &ra, nil
}

func (r *Repository) RevokeRole(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, "DELETE FROM sp3_workspace_role_assignment WHERE id=$1", id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) ListRoleAssignments(ctx context.Context, workspaceID int64) ([]RoleAssignment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, workspace_id, role::text, principal_type::text, principal_id,
		       granted_at, granted_by
		  FROM sp3_workspace_role_assignment WHERE workspace_id = $1
		 ORDER BY role, principal_type, principal_id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RoleAssignment{}
	for rows.Next() {
		var ra RoleAssignment
		if err := rows.Scan(&ra.ID, &ra.WorkspaceID, &ra.Role, &ra.PrincipalType,
			&ra.PrincipalID, &ra.GrantedAt, &ra.GrantedBy); err != nil {
			return nil, err
		}
		out = append(out, ra)
	}
	return out, rows.Err()
}

func (r *Repository) ResolveUserRoles(ctx context.Context, workspaceID, userID int64) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT role::text FROM sp3_workspace_role_assignment
		 WHERE workspace_id = $1
		   AND principal_type = 'user'
		   AND principal_id = $2
		UNION
		SELECT DISTINCT ra.role::text
		  FROM sp3_workspace_role_assignment ra
		  JOIN sp3_team_member tm ON tm.team_id = ra.principal_id
		 WHERE ra.workspace_id = $1
		   AND ra.principal_type = 'team'
		   AND tm.user_id = $2
		 ORDER BY 1`, workspaceID, userID)
	if err != nil {
		return nil, fmt.Errorf("resolve user roles: %w", err)
	}
	defer rows.Close()
	roles := []string{}
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
```

- [ ] **Step 3: Update service.go — propagate userID + add Favorite/Unfavorite**

Replace `internal/modules/sp3/workspace/service.go` contents wholesale:

```go
package workspace

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/go-playground/validator/v10"
)

var (
	ErrInvalidRole          = errors.New("invalid role")
	ErrInvalidPrincipalType = errors.New("invalid principal_type")
	ErrUserNotMember        = errors.New("user is not a workspace member")
)

var validRoles = map[string]bool{
	"drafter": true, "reviewer": true, "approver": true, "admin_sp3": true, "user": true,
}
var validPrincipalTypes = map[string]bool{
	"user": true, "team": true,
}

var slugRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)

type Service struct {
	repo     *Repository
	validate *validator.Validate
}

func NewService(repo *Repository) *Service {
	v := validator.New(validator.WithRequiredStructEnabled())
	_ = v.RegisterValidation("alphanumdash", func(fl validator.FieldLevel) bool {
		return slugRE.MatchString(fl.Field().String())
	})
	return &Service{repo: repo, validate: v}
}

func (s *Service) Create(ctx context.Context, in CreateInput) (*Workspace, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	return s.repo.Create(ctx, in)
}

func (s *Service) Get(ctx context.Context, id, userID int64) (*Workspace, error) {
	return s.repo.Get(ctx, id, userID)
}

func (s *Service) Update(ctx context.Context, id, userID int64, in UpdateInput) (*Workspace, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	return s.repo.Update(ctx, id, userID, in)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}

func (s *Service) ListForUser(ctx context.Context, userID int64) ([]*Workspace, error) {
	return s.repo.ListForUser(ctx, userID)
}

// AddFavorite returns ErrNotFound if the workspace doesn't exist; otherwise
// the favorite row is upserted (no-op if already favorited).
func (s *Service) AddFavorite(ctx context.Context, workspaceID, userID int64) error {
	exists, err := s.repo.WorkspaceExists(ctx, workspaceID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return s.repo.AddFavorite(ctx, workspaceID, userID)
}

// RemoveFavorite returns ErrNotFound if the workspace doesn't exist; otherwise
// the favorite row is deleted (no-op if not present).
func (s *Service) RemoveFavorite(ctx context.Context, workspaceID, userID int64) error {
	exists, err := s.repo.WorkspaceExists(ctx, workspaceID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return s.repo.RemoveFavorite(ctx, workspaceID, userID)
}

// --- Members ---

func (s *Service) AddMember(ctx context.Context, workspaceID, userID int64) error {
	return s.repo.AddMember(ctx, workspaceID, userID)
}

func (s *Service) RemoveMember(ctx context.Context, workspaceID, userID int64) error {
	return s.repo.RemoveMember(ctx, workspaceID, userID)
}

func (s *Service) ListMembers(ctx context.Context, workspaceID int64) ([]Member, error) {
	return s.repo.ListMembers(ctx, workspaceID)
}

// --- Role assignments ---

func (s *Service) GrantRole(ctx context.Context, workspaceID int64,
	role, principalType string, principalID int64) (*RoleAssignment, error) {
	if !validRoles[role] {
		return nil, fmt.Errorf("%w: %s", ErrInvalidRole, role)
	}
	if !validPrincipalTypes[principalType] {
		return nil, fmt.Errorf("%w: %s", ErrInvalidPrincipalType, principalType)
	}
	if principalType == "user" {
		ok, err := s.repo.IsMember(ctx, workspaceID, principalID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrUserNotMember
		}
	}
	return s.repo.GrantRole(ctx, workspaceID, role, principalType, principalID)
}

func (s *Service) RevokeRole(ctx context.Context, id int64) error {
	return s.repo.RevokeRole(ctx, id)
}

func (s *Service) ListRoleAssignments(ctx context.Context, workspaceID int64) ([]RoleAssignment, error) {
	return s.repo.ListRoleAssignments(ctx, workspaceID)
}

func (s *Service) ResolveUserRoles(ctx context.Context, workspaceID, userID int64) (*ResolvedRoles, error) {
	roles, err := s.repo.ResolveUserRoles(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	return &ResolvedRoles{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Roles:       roles,
	}, nil
}
```

- [ ] **Step 4: Update handler.go — favorite routes + propagate userID to Get/Update**

Find `handler.go` route block (current lines 22-43) and the `get` / `update` / `create` handlers. The required changes:
- Add `r.Post("/favorite", h.favorite)` and `r.Delete("/favorite", h.unfavorite)` inside the `/{id}` route group.
- In `h.get`, extract user ID from context and pass to `svc.Get(ctx, id, uid)`.
- In `h.update`, same — pass user ID to `svc.Update(ctx, id, uid, in)`.
- `h.create` is unchanged (new workspace's IsFavorite is always false; struct zero-value handles it).

Replace `internal/modules/sp3/workspace/handler.go` wholesale:

```go
package workspace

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

func (h *Handler) Mount(r chi.Router) {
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
		})
	})
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func idParam(r *http.Request, key string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, key), 10, 64)
}

// --- Workspace CRUD ---

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	out, err := h.svc.ListForUser(r.Context(), uid)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	ws, err := h.svc.Create(r.Context(), in)
	if errors.Is(err, ErrSlugTaken) {
		apierror.Write(w, r, apierror.Conflict("slug already used"))
		return
	}
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	if uid, ok := auth.UserIDFromContext(r.Context()); ok {
		_ = h.svc.AddMember(r.Context(), ws.ID, uid)
		_, _ = h.svc.GrantRole(r.Context(), ws.ID, "admin_sp3", "user", uid)
	}
	writeOK(w, http.StatusCreated, ws)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	uid, _ := auth.UserIDFromContext(r.Context())
	ws, err := h.svc.Get(r.Context(), id, uid)
	if errors.Is(err, ErrNotFound) {
		apierror.Write(w, r, apierror.NotFound("workspace"))
		return
	}
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, ws)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	uid, _ := auth.UserIDFromContext(r.Context())
	ws, err := h.svc.Update(r.Context(), id, uid, in)
	if errors.Is(err, ErrNotFound) {
		apierror.Write(w, r, apierror.NotFound("workspace"))
		return
	}
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	writeOK(w, http.StatusOK, ws)
}

func (h *Handler) del(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("workspace"))
			return
		}
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Favorites ---

func (h *Handler) favorite(w http.ResponseWriter, r *http.Request) {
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
	if err := h.svc.AddFavorite(r.Context(), id, uid); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("workspace"))
			return
		}
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) unfavorite(w http.ResponseWriter, r *http.Request) {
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
	if err := h.svc.RemoveFavorite(r.Context(), id, uid); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("workspace"))
			return
		}
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Members ---

type addMemberReq struct {
	UserID int64 `json:"user_id"`
}

func (h *Handler) listMembers(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	out, err := h.svc.ListMembers(r.Context(), wid)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) addMember(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	var req addMemberReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	if err := h.svc.AddMember(r.Context(), wid, req.UserID); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request) {
	wid, err1 := idParam(r, "id")
	uid, err2 := idParam(r, "userId")
	if err1 != nil || err2 != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	if err := h.svc.RemoveMember(r.Context(), wid, uid); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Roles ---

type grantRoleReq struct {
	Role          string `json:"role"`
	PrincipalType string `json:"principal_type"`
	PrincipalID   int64  `json:"principal_id"`
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	out, err := h.svc.ListRoleAssignments(r.Context(), wid)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) grantRole(w http.ResponseWriter, r *http.Request) {
	wid, err := idParam(r, "id")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	var req grantRoleReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	out, err := h.svc.GrantRole(r.Context(), wid, req.Role, req.PrincipalType, req.PrincipalID)
	if errors.Is(err, ErrInvalidRole) || errors.Is(err, ErrInvalidPrincipalType) || errors.Is(err, ErrUserNotMember) {
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
		return
	}
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusCreated, out)
}

func (h *Handler) revokeRole(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "assignmentId")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	if err := h.svc.RevokeRole(r.Context(), id); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("assignment"))
			return
		}
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) resolveRoles(w http.ResponseWriter, r *http.Request) {
	wid, err1 := idParam(r, "id")
	uid, err2 := idParam(r, "userId")
	if err1 != nil || err2 != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	out, err := h.svc.ResolveUserRoles(r.Context(), wid, uid)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, out)
}
```

- [ ] **Step 5: Run go tests + go vet to verify no regression**

```bash
go vet ./internal/modules/sp3/... 2>&1 | tail -5
go test ./internal/modules/sp3/... 2>&1 | tail -10
```

Expected: vet clean (no output), tests PASS. If any existing test in `workspace/repository_int_test.go` or similar calls `Get(ctx, id)` without the userID param, the test file needs updating — pass `0` as the user ID where favorite state doesn't matter. Look at the failing test output and update inline.

- [ ] **Step 6: Smoke test endpoints with curl**

Start backend if not already running (see "Working environment"). Then:

```bash
# Login + save cookie
curl -s -c /tmp/c.txt -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"changeme123"}' > /dev/null

# Use existing workspace id (replace 1 with a real one) — favorite it
curl -s -b /tmp/c.txt -X POST http://localhost:8080/api/v1/sp3/workspace/1/favorite -w "POST favorite: %{http_code}\n" -o /dev/null

# List — verify is_favorite=true for that workspace
curl -s -b /tmp/c.txt http://localhost:8080/api/v1/sp3/workspace | head -c 300; echo

# Unfavorite
curl -s -b /tmp/c.txt -X DELETE http://localhost:8080/api/v1/sp3/workspace/1/favorite -w "DELETE favorite: %{http_code}\n" -o /dev/null

# Nonexistent workspace → 404
curl -s -b /tmp/c.txt -X POST http://localhost:8080/api/v1/sp3/workspace/99999/favorite -w "404 expected: %{http_code}\n" -o /dev/null
```

Expected: both POST/DELETE return `204`, the LIST shows `"is_favorite":true` then `false`, nonexistent returns `404`.

- [ ] **Step 7: Commit**

```bash
git add internal/modules/sp3/workspace/model.go internal/modules/sp3/workspace/repository.go internal/modules/sp3/workspace/service.go internal/modules/sp3/workspace/handler.go
git commit -m "feat(sp3/workspace): favorite endpoints + is_favorite in responses"
```

---

## Task 3: Backend — `GET /auth/me` endpoint

**Files:**
- Modify: `internal/modules/core/auth/service.go`
- Modify: `internal/modules/core/auth/handler.go`
- Modify: `internal/modules/core/auth/password_test.go`

- [ ] **Step 1: Extend `UserRepoAPI` to include `Get`**

Edit `internal/modules/core/auth/service.go`, change the `UserRepoAPI` interface (current lines 20-24) to:

```go
type UserRepoAPI interface {
	GetByUsername(ctx context.Context, username string) (*user.User, error)
	Get(ctx context.Context, id int64) (*user.User, error)
	RecordLoginSuccess(ctx context.Context, id int64) error
	RecordLoginFailure(ctx context.Context, id int64, maxAttempts, lockoutMin int) error
}
```

Note: `*user.Repository` already has `Get(ctx, id) (*user.User, error)` so the production impl satisfies the new interface without changes. Only fakes in tests need updating.

- [ ] **Step 2: Add `GetUser` method to auth Service**

In `internal/modules/core/auth/service.go`, add this method after `Login` and before `ChangePassword` (roughly after line 111):

```go
// GetUser fetches the user by ID via the shared repository. Used by the
// /auth/me endpoint to populate frontend identity.
func (s *Service) GetUser(ctx context.Context, id int64) (*user.User, error) {
	return s.users.Get(ctx, id)
}
```

- [ ] **Step 3: Add `me` handler + route**

In `internal/modules/core/auth/handler.go`, modify `Mount` (line 29-35) to add `me`:

```go
func (h *Handler) Mount(r chi.Router) {
	r.Route("/auth", func(r chi.Router) {
		r.Post("/login", h.login)
		r.Post("/logout", h.logout)
		r.Post("/change-password", h.changePassword)
		r.Get("/me", h.me)
	})
}
```

Then add this handler function at the end of the file (after `changePassword`):

```go
type meResponseData struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	uid, ok := UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	u, err := h.svc.GetUser(r.Context(), uid)
	if err != nil {
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data": meResponseData{ID: u.ID, Username: u.Username},
	})
}
```

- [ ] **Step 4: Add `Get` to test fake `fakeUserRepoExt` in password_test.go**

Read `internal/modules/core/auth/password_test.go` to find the `fakeUserRepoExt` struct (lines 25-30 region). Add a `Get` method that matches the interface:

Look at the existing `password_test.go` to find this block:

```go
func (f *fakeUserRepoExt) RecordLoginSuccess(_ context.Context, _ int64) error { return nil }
func (f *fakeUserRepoExt) RecordLoginFailure(_ context.Context, _ int64, _ int, _ int) error {
	return nil
}
```

Right above or below those, add (if missing):

```go
func (f *fakeUserRepoExt) Get(_ context.Context, id int64) (*user.User, error) {
	if f.u == nil || f.u.ID != id {
		return nil, errors.New("not found")
	}
	return f.u, nil
}
```

If the file doesn't import `errors`, add it. If `f.u` field doesn't exist (struct may store user differently), look at how `GetByUsername` is implemented in the same file and mirror its data source.

- [ ] **Step 5: Run tests**

```bash
go test ./internal/modules/core/auth/... 2>&1 | tail -10
```

Expected: PASS. If a different fake (in another test file) is also missing `Get`, add the same method there.

- [ ] **Step 6: Smoke test endpoint**

```bash
# Re-login (cookies may have expired)
curl -s -c /tmp/c.txt -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"changeme123"}' > /dev/null

# Hit /auth/me
curl -s -b /tmp/c.txt http://localhost:8080/api/v1/auth/me
```

Expected output: `{"data":{"id":1,"username":"admin"}}` (or whatever the admin user ID is).

- [ ] **Step 7: Commit**

```bash
git add internal/modules/core/auth/service.go internal/modules/core/auth/handler.go internal/modules/core/auth/password_test.go
git commit -m "feat(core/auth): GET /auth/me returns current user identity"
```

---

## Task 4: Frontend — AuthContext fetches `/auth/me` + exposes `user.id`

**Files:**
- Create: `web/src/api/auth.ts`
- Modify: `web/src/app/auth/AuthContext.tsx`
- Modify: `web/src/api/types.ts` (already has CurrentUser type, verify shape)

- [ ] **Step 1: Verify `CurrentUser` type shape in api/types.ts**

Open `web/src/api/types.ts`. The existing `CurrentUser` type is:

```ts
export type CurrentUser = { id: number; username: string; full_name?: string };
```

If `id` field is missing or named differently, fix it to match the shape above.

- [ ] **Step 2: Create `web/src/api/auth.ts`**

```ts
import { api } from './client';
import type { CurrentUser } from './types';

export async function getMe(): Promise<CurrentUser> {
  return api<CurrentUser>('/auth/me');
}
```

- [ ] **Step 3: Modify `web/src/app/auth/AuthContext.tsx` to call `getMe` on bootstrap and after login**

Replace `web/src/app/auth/AuthContext.tsx` wholesale:

```tsx
import { createContext, ReactNode, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { api } from '../../api/client';
import { getMe } from '../../api/auth';
import { CurrentUser, MenuNode } from '../../api/types';

type LoginResponse = { user_id: number; must_change_password: boolean };

type AuthState = {
  user: CurrentUser | null;
  menus: MenuNode[];
  mustChangePassword: boolean;
  ready: boolean;
};

type AuthApi = AuthState & {
  login(username: string, password: string): Promise<void>;
  logout(): Promise<void>;
  refreshMenus(): Promise<void>;
};

const Ctx = createContext<AuthApi | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AuthState>({
    user: null, menus: [], mustChangePassword: false, ready: false,
  });

  const refreshMenus = useCallback(async () => {
    try {
      const menus = await api<MenuNode[]>('/menus/me');
      setState((s) => ({ ...s, menus }));
    } catch {
      // ignore; menus will be empty
    }
  }, []);

  useEffect(() => {
    // optimistic: try to fetch menus + identity in parallel
    (async () => {
      try {
        const [menus, me] = await Promise.all([
          api<MenuNode[]>('/menus/me'),
          getMe(),
        ]);
        setState({ user: me, menus, mustChangePassword: false, ready: true });
      } catch {
        setState((s) => ({ ...s, ready: true }));
      }
    })();
  }, []);

  const login = useCallback(async (username: string, password: string) => {
    const res = await api<LoginResponse>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    });
    // After login, refresh identity + menus
    const [me, menus] = await Promise.all([
      getMe().catch(() => ({ id: res.user_id, username })),
      api<MenuNode[]>('/menus/me').catch(() => []),
    ]);
    setState((s) => ({
      ...s,
      user: me,
      menus,
      mustChangePassword: res.must_change_password,
    }));
  }, []);

  const logout = useCallback(async () => {
    await api<void>('/auth/logout', { method: 'POST' });
    setState({ user: null, menus: [], mustChangePassword: false, ready: true });
  }, []);

  const value = useMemo(() => ({ ...state, login, logout, refreshMenus }), [state, login, logout, refreshMenus]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthApi {
  const v = useContext(Ctx);
  if (!v) throw new Error('useAuth outside AuthProvider');
  return v;
}
```

- [ ] **Step 4: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -3
```

Expected: 0 errors. If errors arise from `user.username` being undefined elsewhere, that's pre-existing — leave alone.

- [ ] **Step 5: Smoke test (manual, optional)**

Restart vite dev (or rely on HMR). Open browser → login. Then in DevTools network tab, verify `GET /api/v1/auth/me` returns `{"data":{"id":N,"username":"admin"}}`. Verify `useAuth().user` has populated `.id` (use React DevTools or temp console.log in a page).

- [ ] **Step 6: Commit**

```bash
git add web/src/api/auth.ts web/src/app/auth/AuthContext.tsx web/src/api/types.ts
git commit -m "feat(web/auth): AuthContext fetches /auth/me + exposes user.id"
```

---

## Task 5: Frontend — Layout restructure to 2-zone (sidebar + Topbar/main)

**Files:**
- Modify: `web/src/app/shell/Layout.tsx`

- [ ] **Step 1: Rewrite Layout.tsx**

Replace `web/src/app/shell/Layout.tsx` wholesale:

```tsx
import { Outlet } from 'react-router-dom';
import { Sidebar } from './Sidebar';
import { Topbar } from './Topbar';

/**
 * Two-zone shell:
 *   ┌─────────────┬────────────────────────┐
 *   │   Sidebar   │  Topbar                │
 *   │ (full-      ├────────────────────────┤
 *   │  height)    │  main (overflow-auto)  │
 *   └─────────────┴────────────────────────┘
 *
 * Sidebar is its own column, containing workspace tree + UserMenu at bottom.
 * Topbar + main share the right-hand flex column. Removes the old narrow
 * AppSwitcher rail; app switching moves into the Topbar dropdown.
 */
export function Layout() {
  return (
    <div className="min-h-screen flex bg-background text-foreground">
      <Sidebar />
      <div className="flex-1 flex flex-col min-w-0">
        <Topbar />
        <main className="flex-1 overflow-auto">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
```

- [ ] **Step 2: Verify typecheck (will fail temporarily on Topbar imports)**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -5
```

Topbar.tsx still imports AppSwitcher etc. — that's fine, the next tasks fix it. Just note errors and proceed.

If typecheck fails on the new Layout itself, fix immediately. If failures are all in Topbar / Sidebar / AppSwitcher (existing files we'll rewrite next), proceed.

- [ ] **Step 3: Commit**

```bash
git add web/src/app/shell/Layout.tsx
git commit -m "refactor(web/shell): remove AppSwitcher rail, restructure Layout to 2-zone"
```

(Note: build will be broken between this commit and Task 8 since intermediate files reference deleted/changed code. The series is meant to be applied in order. After Task 8 the build returns to green.)

---

## Task 6: Frontend — `AppSwitcherDropdown` component + new `Topbar` (with placeholders)

**Files:**
- Create: `web/src/app/shell/AppSwitcherDropdown.tsx`
- Modify: `web/src/app/shell/Topbar.tsx`

- [ ] **Step 1: Create `AppSwitcherDropdown.tsx`**

```tsx
import { useNavigate, useLocation } from 'react-router-dom';
import {
  LayoutDashboard, FileText, Box, ChevronDown, Check,
  type LucideIcon,
} from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';
import type { MenuNode } from '@/api/types';

const iconMap: Record<string, LucideIcon> = {
  admin: LayoutDashboard,
  sp3: FileText,
};

function pickIcon(node: MenuNode): LucideIcon {
  const slug = node.code.split('.')[1] ?? '';
  return iconMap[slug] ?? Box;
}

function firstLeafRoute(app: MenuNode): string {
  const leaf = app.children?.find((c) => c.route);
  return leaf?.route ?? '/';
}

export function AppSwitcherDropdown() {
  const { menus } = useAuth();
  const nav = useNavigate();
  const loc = useLocation();
  const apps = menus.filter((m) => m.is_app);

  // Determine current app by URL prefix
  const currentApp = apps.find((a) => {
    const prefix = '/' + (a.code.split('.')[1] ?? '');
    return loc.pathname.startsWith(prefix);
  });
  const CurrentIcon = currentApp ? pickIcon(currentApp) : Box;

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button className="flex items-center gap-1.5 hover:bg-muted px-2 py-1 rounded-md transition-colors">
          <CurrentIcon className="w-4 h-4 text-muted-foreground" />
          <span className="text-sm font-medium">{currentApp?.label ?? 'Pilih App'}</span>
          <ChevronDown className="w-3.5 h-3.5 text-muted-foreground" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-56">
        {apps.map((a) => {
          const Icon = pickIcon(a);
          const isCurrent = currentApp?.code === a.code;
          return (
            <DropdownMenuItem
              key={a.code}
              onClick={() => nav(firstLeafRoute(a))}
              className="cursor-pointer"
            >
              <Icon className="w-4 h-4 mr-2" />
              <span className="flex-1">{a.label}</span>
              {isCurrent && <Check className="w-4 h-4 text-primary" />}
            </DropdownMenuItem>
          );
        })}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
```

- [ ] **Step 2: Rewrite Topbar.tsx**

Replace `web/src/app/shell/Topbar.tsx` wholesale:

```tsx
import { useLocation } from 'react-router-dom';
import { ChevronRight, Search, Bell } from 'lucide-react';
import { AppSwitcherDropdown } from './AppSwitcherDropdown';
import { Button } from '@/ui/button';

// Map URL segments to human labels for breadcrumb
const segmentLabels: Record<string, string> = {
  admin: 'Admin',
  sp3: 'Panduan Perusahaan',
  users: 'Users',
  user: 'User',
  partner: 'Partner',
  workspaces: 'Workspace',
  groups: 'Groups',
  permissions: 'Permissions',
  modules: 'Modules',
  settings: 'Settings',
  audit: 'Audit',
  sessions: 'Sessions',
  doc: 'Dokumen',
  new: 'Baru',
};

function labelFor(seg: string): string {
  if (segmentLabels[seg]) return segmentLabels[seg];
  if (/^\d+$/.test(seg)) return `#${seg}`;
  return seg.charAt(0).toUpperCase() + seg.slice(1);
}

export function Topbar() {
  const loc = useLocation();
  // Drop first segment if it matches an app slug (admin/sp3) — app already
  // shown by AppSwitcherDropdown; breadcrumb starts from sub-pages.
  const allSegments = loc.pathname.split('/').filter(Boolean);
  const isAppRoot = allSegments[0] === 'admin' || allSegments[0] === 'sp3';
  const segments = isAppRoot ? allSegments.slice(1) : allSegments;

  return (
    <header className="h-12 bg-card border-b border-border px-4 flex items-center justify-between shrink-0">
      <div className="flex items-center gap-3 min-w-0">
        <AppSwitcherDropdown />
        {segments.length > 0 && (
          <>
            <ChevronRight className="w-3.5 h-3.5 text-muted-foreground shrink-0" />
            <nav className="flex items-center gap-1.5 text-sm min-w-0" aria-label="Breadcrumb">
              {segments.map((seg, idx) => {
                const isLast = idx === segments.length - 1;
                return (
                  <span key={idx} className="flex items-center gap-1.5">
                    {idx > 0 && <ChevronRight className="w-3.5 h-3.5 text-muted-foreground" />}
                    <span
                      aria-current={isLast ? 'page' : undefined}
                      className={isLast ? 'text-foreground font-medium truncate' : 'text-muted-foreground truncate'}
                    >
                      {labelFor(seg)}
                    </span>
                  </span>
                );
              })}
            </nav>
          </>
        )}
      </div>
      <div className="flex items-center gap-1 shrink-0">
        <Button variant="ghost" size="icon" disabled title="Search (placeholder)">
          <Search className="w-4 h-4" />
        </Button>
        <Button variant="ghost" size="icon" disabled title="Notifications (placeholder)">
          <Bell className="w-4 h-4" />
        </Button>
        <kbd className="text-xs text-muted-foreground border border-border rounded px-1.5 py-0.5 ml-1 font-mono">⌘K</kbd>
      </div>
    </header>
  );
}
```

- [ ] **Step 3: Verify typecheck (still broken on Sidebar; that's expected)**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -5
```

Errors should now be limited to `Sidebar.tsx` (which still has old logic) and possibly `AppSwitcher.tsx` (about to be deleted). If `Topbar.tsx` itself has errors, fix immediately.

- [ ] **Step 4: Commit**

```bash
git add web/src/app/shell/AppSwitcherDropdown.tsx web/src/app/shell/Topbar.tsx
git commit -m "feat(web/shell): Topbar with AppSwitcherDropdown + breadcrumb + quick action placeholders"
```

---

## Task 7: Frontend — `UserMenu` component (bottom-left)

**Files:**
- Create: `web/src/app/shell/UserMenu.tsx`

- [ ] **Step 1: Create UserMenu.tsx**

```tsx
import { useNavigate } from 'react-router-dom';
import { ChevronUp, User as UserIcon, KeyRound, Settings, LogOut } from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem,
  DropdownMenuSeparator, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';

export function UserMenu() {
  const { user, menus, logout } = useAuth();
  const nav = useNavigate();
  const isAdmin = menus.some((m) => m.code === 'core' && m.is_app);

  const initials = (user?.username ?? '?').slice(0, 2).toUpperCase();
  const displayName = user?.username ?? 'Guest';

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button className="w-full flex items-center gap-2 px-3 py-2 hover:bg-muted/50 border-t border-border transition-colors">
          <div className="w-7 h-7 rounded-full bg-primary text-primary-foreground flex items-center justify-center text-xs font-semibold shrink-0">
            {initials}
          </div>
          <span className="flex-1 truncate text-sm font-medium text-foreground text-left">{displayName}</span>
          <ChevronUp className="w-4 h-4 text-muted-foreground shrink-0" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent side="top" align="start" className="w-56">
        <DropdownMenuItem disabled>
          <UserIcon className="w-4 h-4 mr-2" /> Profil
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => nav('/auth/change-password')}>
          <KeyRound className="w-4 h-4 mr-2" /> Ubah Password
        </DropdownMenuItem>
        {isAdmin && (
          <DropdownMenuItem onClick={() => nav('/admin/settings')}>
            <Settings className="w-4 h-4 mr-2" /> Settings
          </DropdownMenuItem>
        )}
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onClick={() => logout()}
          className="text-destructive focus:text-destructive"
        >
          <LogOut className="w-4 h-4 mr-2" /> Logout
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
```

- [ ] **Step 2: Add `/auth/change-password` route to App.tsx** (preparation for UserMenu nav target)

Read `web/src/App.tsx` first. If `/auth/change-password` is not already a routable URL (currently `ChangePasswordPage` renders only on `mustChangePassword=true`), add a route inside the authenticated `<Layout>` block:

Edit `web/src/App.tsx` — inside the existing `<Routes><Route element={<Layout />}>` block, add:

```tsx
<Route path="/auth/change-password" element={<ChangePasswordPage />} />
```

And add the import at top if missing:

```tsx
import { ChangePasswordPage } from './app/auth/ChangePasswordPage';
```

(If the existing App.tsx already mounts ChangePasswordPage conditionally on `mustChangePassword`, leave that conditional intact — the new explicit route is for the "user-initiated" change flow accessed via UserMenu, not the forced-flow.)

- [ ] **Step 3: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -5
```

Errors should still be limited to Sidebar.tsx (next task fixes it). UserMenu.tsx itself should be error-free.

- [ ] **Step 4: Commit**

```bash
git add web/src/app/shell/UserMenu.tsx web/src/App.tsx
git commit -m "feat(web/shell): UserMenu bottom-left popover"
```

---

## Task 8: Frontend — Sidebar router (dispatches Sp3Sidebar vs AdminSidebar) + AdminSidebar

**Files:**
- Create: `web/src/app/shell/AdminSidebar.tsx`
- Modify: `web/src/app/shell/Sidebar.tsx`

This task creates `AdminSidebar` (extract current SP3-ui-polish Sidebar logic) and rewrites `Sidebar.tsx` as a router. `Sp3Sidebar` is a separate file created in Task 9 — for now stub it with a placeholder so typecheck passes.

- [ ] **Step 1: Create stub Sp3Sidebar.tsx**

```tsx
// web/src/app/shell/Sp3Sidebar.tsx
// Stub — implemented in Task 9.

import { UserMenu } from './UserMenu';

export function Sp3Sidebar() {
  return (
    <aside className="w-64 bg-card border-r border-border flex flex-col shrink-0">
      <div className="flex-1 p-4 text-sm text-muted-foreground italic">
        Sp3Sidebar — coming in Task 9
      </div>
      <UserMenu />
    </aside>
  );
}
```

- [ ] **Step 2: Create AdminSidebar.tsx** (extracted from current `Sidebar.tsx`)

```tsx
import { Link, useLocation } from 'react-router-dom';
import {
  Users, Building2, KeyRound, ShieldCheck, Settings as SettingsIcon,
  History, Boxes, Activity, FileText, Layers,
  type LucideIcon,
} from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import { cn } from '@/lib/utils';
import { UserMenu } from './UserMenu';
import type { MenuNode } from '@/api/types';

const menuIconMap: Record<string, LucideIcon> = {
  'core.user': Users,
  'core.partner': Building2,
  'core.group': KeyRound,
  'core.permission': ShieldCheck,
  'core.module': Boxes,
  'core.setting': SettingsIcon,
  'core.audit': Activity,
  'core.session': History,
  'sp3.workspace': FileText,
  'sp3.template': Layers,
};

function pickMenuIcon(code: string): LucideIcon | undefined {
  const prefix = code.split('.').slice(0, 2).join('.');
  return menuIconMap[prefix];
}

export function AdminSidebar() {
  const { menus } = useAuth();
  const loc = useLocation();

  const currentApp = menus.find((m) => {
    if (!m.is_app) return false;
    const prefix = '/' + (m.code.split('.')[1] ?? '');
    return loc.pathname.startsWith(prefix);
  });
  const items = currentApp?.children ?? [];

  return (
    <aside className="w-52 bg-card border-r border-border flex flex-col shrink-0">
      <div className="flex-1 py-4 overflow-y-auto">
        <div className="px-5 mb-2 text-xs uppercase tracking-wider text-muted-foreground font-semibold">
          {currentApp?.label ?? '—'}
        </div>
        {items.map((m) => renderItem(m, loc.pathname))}
      </div>
      <UserMenu />
    </aside>
  );
}

function renderItem(m: MenuNode, currentPath: string) {
  if (m.route) {
    const active = currentPath === m.route || currentPath.startsWith(m.route + '/');
    const Icon = pickMenuIcon(m.code);
    return (
      <Link
        key={m.code}
        to={m.route}
        aria-current={active ? 'page' : undefined}
        className={cn(
          'flex items-center gap-2 px-5 py-2 text-sm transition-colors',
          active
            ? 'bg-accent text-accent-foreground font-medium border-r-2 border-primary'
            : 'text-foreground/80 hover:bg-muted',
        )}
      >
        {Icon && <Icon className="w-4 h-4 shrink-0" />}
        <span className="truncate">{m.label}</span>
      </Link>
    );
  }
  return (
    <div
      key={m.code}
      className="px-5 mt-4 mb-1 text-xs uppercase tracking-wider text-muted-foreground font-semibold"
    >
      {m.label}
    </div>
  );
}
```

- [ ] **Step 3: Rewrite Sidebar.tsx as router**

Replace `web/src/app/shell/Sidebar.tsx` wholesale:

```tsx
import { useLocation } from 'react-router-dom';
import { AdminSidebar } from './AdminSidebar';
import { Sp3Sidebar } from './Sp3Sidebar';

/**
 * Dispatches to the appropriate per-app sidebar based on URL prefix.
 *   /admin/* → AdminSidebar (flat menu of admin sub-modules)
 *   /sp3/*   → Sp3Sidebar (workspace tree with My/Shared/Favorites sections)
 *   /        → Sp3Sidebar (default landing)
 *
 * UserMenu (bottom-pinned avatar + popover) lives inside each sidebar so it
 * stays consistent regardless of which sidebar variant is active.
 */
export function Sidebar() {
  const loc = useLocation();
  if (loc.pathname.startsWith('/admin')) return <AdminSidebar />;
  return <Sp3Sidebar />;
}
```

- [ ] **Step 4: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -5
```

Should be clean now (0 errors). The build pipeline is restored.

- [ ] **Step 5: Smoke test (browser)**

Restart vite if needed. Navigate to `/admin/users` — should still work (AdminSidebar shows admin menu, UserMenu bottom-left works, AppSwitcher in topbar). Navigate to `/sp3/workspaces` — should show stub Sp3Sidebar with "coming in Task 9" placeholder text. Admin menu links work, log out works.

- [ ] **Step 6: Commit**

```bash
git add web/src/app/shell/Sp3Sidebar.tsx web/src/app/shell/AdminSidebar.tsx web/src/app/shell/Sidebar.tsx
git commit -m "feat(web/shell): Sidebar dispatches Sp3Sidebar vs AdminSidebar by URL"
```

---

## Task 9: Frontend — `Sp3Sidebar` with sectioned workspace tree

**Files:**
- Create: `web/src/modules/sp3/state/sidebarState.ts`
- Create: `web/src/api/sp3-favorite.ts`
- Modify: `web/src/api/sp3-workspace.ts` (add `is_favorite` to Workspace type)
- Modify: `web/src/modules/sp3/workspaces/types.ts` (verify Workspace shape)
- Create: `web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx`
- Replace stub: `web/src/app/shell/Sp3Sidebar.tsx`

- [ ] **Step 1: Update Workspace type to include is_favorite + created_by**

Read `web/src/modules/sp3/workspaces/types.ts`. Find the `Workspace` interface and ensure it has:

```ts
export interface Workspace {
  id: number;
  name: string;
  slug: string;
  description?: string | null;
  numbering_pattern: string;
  settings?: unknown;
  is_favorite: boolean;
  created_at: string;
  created_by?: number | null;
  updated_at: string;
  updated_by?: number | null;
}
```

Add `is_favorite: boolean;` and `created_by?: number | null;` if missing. Keep other existing fields.

- [ ] **Step 2: Create localStorage helper**

```ts
// web/src/modules/sp3/state/sidebarState.ts
const STORAGE_KEY = 'sp3-sidebar-state-v1';

export interface PersistedSidebarState {
  sections: { my: boolean; shared: boolean; favorites: boolean };
  expandedWorkspaceIds: number[];
}

const DEFAULT: PersistedSidebarState = {
  sections: { my: true, shared: true, favorites: true },
  expandedWorkspaceIds: [],
};

export function loadSidebarState(): PersistedSidebarState {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return DEFAULT;
    const parsed = JSON.parse(raw) as Partial<PersistedSidebarState>;
    return {
      sections: { ...DEFAULT.sections, ...(parsed.sections ?? {}) },
      expandedWorkspaceIds: parsed.expandedWorkspaceIds ?? [],
    };
  } catch {
    return DEFAULT;
  }
}

export function saveSidebarState(state: PersistedSidebarState) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
  } catch {
    // localStorage unavailable; non-fatal
  }
}
```

- [ ] **Step 3: Create favorite API client**

```ts
// web/src/api/sp3-favorite.ts
import { api } from './client';

export async function favoriteWorkspace(workspaceId: number): Promise<void> {
  await api<void>(`/sp3/workspace/${workspaceId}/favorite`, { method: 'POST' });
}

export async function unfavoriteWorkspace(workspaceId: number): Promise<void> {
  await api<void>(`/sp3/workspace/${workspaceId}/favorite`, { method: 'DELETE' });
}
```

- [ ] **Step 4: Create WorkspaceDocTree placeholder**

```tsx
// web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx
import { FileText, Plus } from 'lucide-react';

interface Props {
  workspaceId: number;
}

/**
 * Placeholder document tree shown inside an expanded workspace row.
 *
 * Plan 1 (this branch): no real documents exist yet. Render a static empty
 * state + a disabled "+ Dokumen Baru" row with a Plan 2 tooltip.
 *
 * Plan 2 will swap the contents with a real document tree from the backend
 * — the consumer (Sp3Sidebar) keeps the same props shape so no callers need
 * to change.
 */
export function WorkspaceDocTree({ workspaceId: _workspaceId }: Props) {
  return (
    <div className="text-xs text-muted-foreground">
      <div className="flex items-center gap-2 px-3 py-1 italic">
        <FileText className="w-3.5 h-3.5 shrink-0" />
        <span>Belum ada dokumen</span>
      </div>
      <div
        className="flex items-center gap-2 px-3 py-1 opacity-50 cursor-not-allowed"
        title="Tersedia di Plan 2"
      >
        <Plus className="w-3.5 h-3.5 shrink-0" />
        <span>+ Dokumen Baru</span>
      </div>
    </div>
  );
}
```

- [ ] **Step 5: Implement Sp3Sidebar.tsx (replace stub)**

```tsx
// web/src/app/shell/Sp3Sidebar.tsx
import { useEffect, useMemo, useState } from 'react';
import { useLocation, useNavigate, useParams, Link } from 'react-router-dom';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import {
  ChevronDown, ChevronRight, Star, MoreHorizontal, Plus,
  Settings as SettingsIcon, Edit as EditIcon, Trash2,
  Star as StarIcon,
} from 'lucide-react';
import { toast } from 'sonner';
import { useAuth } from '../auth/AuthContext';
import {
  loadSidebarState, saveSidebarState,
  type PersistedSidebarState,
} from '@/modules/sp3/state/sidebarState';
import { fetchWorkspaces, deleteWorkspace } from '@/api/sp3-workspace';
import { favoriteWorkspace, unfavoriteWorkspace } from '@/api/sp3-favorite';
import { ApiError } from '@/api/types';
import type { Workspace } from '@/modules/sp3/workspaces/types';
import { Button } from '@/ui/button';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem,
  DropdownMenuSeparator, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';
import { cn } from '@/lib/utils';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { UserMenu } from './UserMenu';
import { WorkspaceDocTree } from '@/modules/sp3/workspaces/WorkspaceDocTree';

type SectionKey = 'my' | 'shared' | 'favorites';

const SECTION_LABELS: Record<SectionKey, string> = {
  my: 'MY WORKSPACES',
  shared: 'SHARED WITH ME',
  favorites: 'FAVORITES',
};

function bucketize(workspaces: Workspace[], userId: number | undefined) {
  const my: Workspace[] = [];
  const shared: Workspace[] = [];
  const favorites: Workspace[] = [];
  for (const w of workspaces) {
    if (userId != null && w.created_by === userId) {
      my.push(w);
    } else {
      shared.push(w);
    }
    if (w.is_favorite) favorites.push(w);
  }
  return { my, shared, favorites };
}

export function Sp3Sidebar() {
  const { user } = useAuth();
  const qc = useQueryClient();
  const loc = useLocation();
  const params = useParams();
  const activeWorkspaceId = params.id ? Number(params.id) : null;

  const [state, setState] = useState<PersistedSidebarState>(() => loadSidebarState());
  const [pendingDelete, setPendingDelete] = useState<{ id: number; name: string } | null>(null);

  // Auto-expand the active workspace in URL
  useEffect(() => {
    if (activeWorkspaceId != null && !state.expandedWorkspaceIds.includes(activeWorkspaceId)) {
      setState((s) => ({
        ...s,
        expandedWorkspaceIds: [...s.expandedWorkspaceIds, activeWorkspaceId],
      }));
    }
  }, [activeWorkspaceId, state.expandedWorkspaceIds]);

  // Debounced save to localStorage
  useEffect(() => {
    const t = setTimeout(() => saveSidebarState(state), 200);
    return () => clearTimeout(t);
  }, [state]);

  const workspacesQuery = useQuery({
    queryKey: ['sp3-workspaces'],
    queryFn: fetchWorkspaces,
  });

  const favoriteMut = useMutation({
    mutationFn: async (ws: Workspace) => {
      if (ws.is_favorite) {
        await unfavoriteWorkspace(ws.id);
      } else {
        await favoriteWorkspace(ws.id);
      }
    },
    onMutate: async (ws) => {
      await qc.cancelQueries({ queryKey: ['sp3-workspaces'] });
      const prev = qc.getQueryData<Workspace[]>(['sp3-workspaces']);
      if (prev) {
        qc.setQueryData<Workspace[]>(
          ['sp3-workspaces'],
          prev.map((w) => (w.id === ws.id ? { ...w, is_favorite: !w.is_favorite } : w)),
        );
      }
      return { prev };
    },
    onError: (_err, _ws, ctx) => {
      if (ctx?.prev) qc.setQueryData(['sp3-workspaces'], ctx.prev);
      toast.error('Gagal toggle favorite');
    },
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ['sp3-workspaces'] });
    },
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => deleteWorkspace(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sp3-workspaces'] });
      toast.success('Workspace dihapus');
      setPendingDelete(null);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menghapus';
      toast.error(msg);
    },
  });

  const toggleSection = (key: SectionKey) => {
    setState((s) => ({ ...s, sections: { ...s.sections, [key]: !s.sections[key] } }));
  };

  const toggleWorkspaceExpand = (id: number) => {
    setState((s) => ({
      ...s,
      expandedWorkspaceIds: s.expandedWorkspaceIds.includes(id)
        ? s.expandedWorkspaceIds.filter((x) => x !== id)
        : [...s.expandedWorkspaceIds, id],
    }));
  };

  const buckets = useMemo(
    () => bucketize(workspacesQuery.data ?? [], user?.id),
    [workspacesQuery.data, user?.id],
  );

  return (
    <aside className="w-64 bg-card border-r border-border flex flex-col shrink-0">
      <div className="px-4 py-3 border-b border-border">
        <div className="text-sm font-semibold text-foreground">Panduan Perusahaan</div>
      </div>

      <div className="flex-1 overflow-y-auto py-2">
        {workspacesQuery.isLoading && (
          <div className="px-4 py-2 text-xs text-muted-foreground italic">Memuat...</div>
        )}
        {workspacesQuery.isError && (
          <div className="px-4 py-2 text-xs text-destructive">Gagal memuat workspaces</div>
        )}

        {(['my', 'shared', 'favorites'] as SectionKey[]).map((key) => (
          <Section
            key={key}
            label={SECTION_LABELS[key]}
            expanded={state.sections[key]}
            onToggle={() => toggleSection(key)}
            withStar={key === 'favorites'}
          >
            {buckets[key].length === 0 ? (
              <div className="px-6 py-1 text-xs text-muted-foreground italic">
                {key === 'favorites' ? 'Belum ada favorit' : 'Belum ada workspace'}
              </div>
            ) : (
              buckets[key].map((w) => (
                <WorkspaceRow
                  key={`${key}-${w.id}`}
                  ws={w}
                  active={activeWorkspaceId === w.id}
                  expanded={state.expandedWorkspaceIds.includes(w.id)}
                  onToggleExpand={() => toggleWorkspaceExpand(w.id)}
                  onToggleFavorite={() => favoriteMut.mutate(w)}
                  onAskDelete={() => setPendingDelete({ id: w.id, name: w.name })}
                />
              ))
            )}
          </Section>
        ))}

        <div className="px-4 mt-4">
          <Button asChild variant="outline" size="sm" className="w-full justify-start">
            <Link to="/sp3/workspaces/new">
              <Plus className="w-4 h-4 mr-2" /> Workspace baru
            </Link>
          </Button>
        </div>
      </div>

      <UserMenu />

      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(o) => { if (!o) setPendingDelete(null); }}
        title="Hapus workspace?"
        description={pendingDelete ? `Workspace "${pendingDelete.name}" dan semua data terkait akan dihapus.` : ''}
        destructive
        confirmLabel="Hapus"
        loading={deleteMut.isPending}
        onConfirm={() => pendingDelete && deleteMut.mutate(pendingDelete.id)}
      />
    </aside>
  );
}

// ── Section component ───────────────────────────────────────────────────

interface SectionProps {
  label: string;
  expanded: boolean;
  withStar?: boolean;
  onToggle: () => void;
  children: React.ReactNode;
}

function Section({ label, expanded, withStar, onToggle, children }: SectionProps) {
  return (
    <div className="mb-2">
      <button
        onClick={onToggle}
        className="w-full flex items-center gap-1 px-4 py-1 text-xs uppercase tracking-wider text-muted-foreground font-semibold hover:text-foreground"
      >
        {expanded ? <ChevronDown className="w-3 h-3" /> : <ChevronRight className="w-3 h-3" />}
        {withStar && <StarIcon className="w-3 h-3 fill-warning text-warning" />}
        <span>{label}</span>
      </button>
      {expanded && <div className="mt-0.5">{children}</div>}
    </div>
  );
}

// ── Workspace row component ─────────────────────────────────────────────

interface WorkspaceRowProps {
  ws: Workspace;
  active: boolean;
  expanded: boolean;
  onToggleExpand: () => void;
  onToggleFavorite: () => void;
  onAskDelete: () => void;
}

function WorkspaceRow({
  ws, active, expanded,
  onToggleExpand, onToggleFavorite, onAskDelete,
}: WorkspaceRowProps) {
  const nav = useNavigate();
  const initials = ws.name.slice(0, 2).toUpperCase();

  return (
    <>
      <div
        className={cn(
          'group flex items-center gap-1 px-3 py-1 hover:bg-muted/50 transition-colors',
          active && 'bg-accent text-accent-foreground',
        )}
      >
        <button
          onClick={onToggleExpand}
          className="w-4 h-4 flex items-center justify-center shrink-0"
          aria-label={expanded ? 'Collapse' : 'Expand'}
        >
          {expanded ? <ChevronDown className="w-3 h-3" /> : <ChevronRight className="w-3 h-3" />}
        </button>
        <div className="w-5 h-5 rounded bg-accent text-accent-foreground flex items-center justify-center text-[10px] font-semibold shrink-0">
          {initials}
        </div>
        <Link
          to={`/sp3/workspaces/${ws.id}`}
          className={cn('flex-1 truncate text-sm', active && 'font-medium')}
        >
          {ws.name}
        </Link>
        <button
          onClick={onToggleFavorite}
          className="opacity-0 group-hover:opacity-100 transition-opacity shrink-0 p-0.5"
          aria-label={ws.is_favorite ? 'Hapus dari favorit' : 'Tambah ke favorit'}
        >
          <Star
            className={cn(
              'w-3.5 h-3.5',
              ws.is_favorite ? 'fill-warning text-warning opacity-100' : 'text-muted-foreground',
            )}
          />
        </button>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              className="opacity-0 group-hover:opacity-100 transition-opacity shrink-0 p-0.5"
              aria-label="Workspace actions"
            >
              <MoreHorizontal className="w-3.5 h-3.5 text-muted-foreground" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-48">
            <DropdownMenuItem onClick={() => nav(`/sp3/workspaces/${ws.id}/settings`)}>
              <SettingsIcon className="w-4 h-4 mr-2" /> Settings
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => nav(`/sp3/workspaces/${ws.id}/settings`)}>
              <EditIcon className="w-4 h-4 mr-2" /> Rename
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onClick={onAskDelete}
              className="text-destructive focus:text-destructive"
            >
              <Trash2 className="w-4 h-4 mr-2" /> Hapus
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      {expanded && (
        <div className="pl-9 py-0.5">
          <WorkspaceDocTree workspaceId={ws.id} />
        </div>
      )}
    </>
  );
}
```

- [ ] **Step 6: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -5
```

Expected: 0 errors. Common issues:
- `Workspace` type missing `is_favorite` or `created_by` → fix in Step 1
- Missing `import { ApiError } from '@/api/types'` → re-check imports

- [ ] **Step 7: Smoke test (manual)**

Vite dev server hot-reloads. Open `/sp3/workspaces`:
- Sidebar shows 3 sections with chevron expand/collapse
- Workspaces appear in correct section (created by me → MY)
- Hover on workspace row reveals star + ⋯ icons
- Click star → toggles favorite (workspace appears/disappears from FAVORITES section)
- Click ⋯ → dropdown with Settings, Rename, Hapus
- Click Hapus → ConfirmDialog
- "+ Workspace baru" button navigates to /sp3/workspaces/new
- Expand workspace → shows "Belum ada dokumen" + disabled "+ Dokumen Baru"

- [ ] **Step 8: Commit**

```bash
git add web/src/modules/sp3/state/sidebarState.ts web/src/api/sp3-favorite.ts web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx web/src/app/shell/Sp3Sidebar.tsx web/src/modules/sp3/workspaces/types.ts
git commit -m "feat(web/sp3): Sp3Sidebar with sectioned workspace tree + favorite + actions"
```

---

## Task 10: Frontend — Routing refactor (Landing, Home, Settings, DocumentPlaceholder)

**Files:**
- Create: `web/src/modules/sp3/workspaces/Landing.tsx`
- Create: `web/src/modules/sp3/workspaces/Home.tsx`
- Create: `web/src/modules/sp3/workspaces/Settings.tsx`
- Create: `web/src/modules/sp3/workspaces/DocumentPlaceholder.tsx`
- Modify: `web/src/modules/sp3/index.tsx`
- Modify: `web/src/modules/sp3/workspaces/route.tsx`
- Modify: `web/src/App.tsx` (redirect `/` → `/sp3`)

`WorkspaceGeneralForm` is added in Task 11 — Settings.tsx imports it but with stub content for now to keep this commit compilable.

- [ ] **Step 1: Create Landing.tsx**

```tsx
// web/src/modules/sp3/workspaces/Landing.tsx
import { FileText } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { EmptyState } from '@/components/EmptyState';

export function Landing() {
  return (
    <PageContainer>
      <EmptyState
        icon={FileText}
        title="Pilih workspace"
        description="Pilih workspace dari sidebar di kiri untuk mulai, atau buat workspace baru."
      />
    </PageContainer>
  );
}
```

- [ ] **Step 2: Create Home.tsx**

```tsx
// web/src/modules/sp3/workspaces/Home.tsx
import { useParams, Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { FileText, Settings as SettingsIcon } from 'lucide-react';
import { fetchWorkspace } from '@/api/sp3-workspace';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Button } from '@/ui/button';
import { Skeleton } from '@/ui/skeleton';
import { EmptyState } from '@/components/EmptyState';

export function Home() {
  const { id } = useParams<{ id: string }>();
  const wsId = Number(id);

  const { data: ws, isLoading, error } = useQuery({
    queryKey: ['sp3-workspace', wsId],
    queryFn: () => fetchWorkspace(wsId),
    enabled: !Number.isNaN(wsId),
  });

  if (isLoading) {
    return (
      <PageContainer>
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-32 w-full" />
      </PageContainer>
    );
  }
  if (error || !ws) {
    return (
      <PageContainer>
        <p className="text-sm text-destructive">Workspace tidak ditemukan.</p>
      </PageContainer>
    );
  }

  return (
    <PageContainer>
      <div className="flex items-start justify-between gap-4">
        <div className="flex items-start gap-3 min-w-0">
          <div className="w-12 h-12 rounded-xl bg-accent text-accent-foreground flex items-center justify-center font-semibold shrink-0">
            {ws.name.slice(0, 2).toUpperCase()}
          </div>
          <div className="min-w-0 flex-1">
            <h1 className="text-2xl font-semibold">{ws.name}</h1>
            <div className="mt-1 text-sm text-muted-foreground font-mono">{ws.slug}</div>
            {ws.description && (
              <p className="mt-2 text-sm text-foreground/80">{ws.description}</p>
            )}
          </div>
        </div>
        <Button asChild variant="outline">
          <Link to={`/sp3/workspaces/${ws.id}/settings`}>
            <SettingsIcon className="w-4 h-4 mr-2" /> Settings
          </Link>
        </Button>
      </div>

      <Card className="p-0">
        <EmptyState
          icon={FileText}
          title="Belum ada dokumen"
          description="Dokumen akan muncul di sini setelah modul document selesai dibangun (Plan 2)."
        />
      </Card>
    </PageContainer>
  );
}
```

- [ ] **Step 3: Create Settings.tsx (with placeholder for GeneralForm)**

```tsx
// web/src/modules/sp3/workspaces/Settings.tsx
import { useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { ChevronLeft } from 'lucide-react';
import { fetchWorkspace } from '@/api/sp3-workspace';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/ui/tabs';
import { Skeleton } from '@/ui/skeleton';
import { MemberPanel } from './MemberPanel';
import { TeamPanel } from './TeamPanel';

export function Settings() {
  const { id } = useParams<{ id: string }>();
  const wsId = Number(id);
  const [tab, setTab] = useState('members');

  const { data: ws, isLoading, error } = useQuery({
    queryKey: ['sp3-workspace', wsId],
    queryFn: () => fetchWorkspace(wsId),
    enabled: !Number.isNaN(wsId),
  });

  if (isLoading) {
    return (
      <PageContainer>
        <Skeleton className="h-8 w-48" />
      </PageContainer>
    );
  }
  if (error || !ws) {
    return (
      <PageContainer>
        <p className="text-sm text-destructive">Workspace tidak ditemukan.</p>
      </PageContainer>
    );
  }

  return (
    <PageContainer>
      <Link
        to={`/sp3/workspaces/${ws.id}`}
        className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1"
      >
        <ChevronLeft className="w-4 h-4" /> {ws.name}
      </Link>
      <PageHeader
        title="Settings"
        subtitle={`Pengaturan untuk workspace "${ws.name}".`}
      />
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="members">Members &amp; Roles</TabsTrigger>
          <TabsTrigger value="teams">Teams</TabsTrigger>
          <TabsTrigger value="general">General</TabsTrigger>
        </TabsList>
        <TabsContent value="members">
          <Card className="p-6">
            <MemberPanel workspaceId={wsId} />
          </Card>
        </TabsContent>
        <TabsContent value="teams">
          <Card className="p-6">
            <TeamPanel workspaceId={wsId} />
          </Card>
        </TabsContent>
        <TabsContent value="general">
          <Card className="p-6">
            <p className="text-sm text-muted-foreground italic">
              General form — coming in Task 11.
            </p>
          </Card>
        </TabsContent>
      </Tabs>
    </PageContainer>
  );
}
```

- [ ] **Step 4: Create DocumentPlaceholder.tsx**

```tsx
// web/src/modules/sp3/workspaces/DocumentPlaceholder.tsx
import { useParams, Link } from 'react-router-dom';
import { ChevronLeft, FileText } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { EmptyState } from '@/components/EmptyState';

export function DocumentPlaceholder() {
  const { id, docId } = useParams<{ id: string; docId: string }>();

  return (
    <PageContainer>
      <Link
        to={`/sp3/workspaces/${id}`}
        className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1"
      >
        <ChevronLeft className="w-4 h-4" /> Workspace
      </Link>
      <EmptyState
        icon={FileText}
        title={`Dokumen #${docId}`}
        description="Editor akan tersedia di Plan 2 (TipTap rich text + diagram embed)."
      />
    </PageContainer>
  );
}
```

- [ ] **Step 5: Update route.tsx exports**

Replace `web/src/modules/sp3/workspaces/route.tsx` wholesale:

```tsx
export { Landing } from './Landing';
export { Home } from './Home';
export { Settings } from './Settings';
export { DocumentPlaceholder } from './DocumentPlaceholder';
export { WorkspaceNew } from './Form';
```

- [ ] **Step 6: Update modules/sp3/index.tsx route table**

Replace `web/src/modules/sp3/index.tsx` wholesale:

```tsx
import { Routes, Route } from 'react-router-dom';
import { Landing, Home, Settings, DocumentPlaceholder, WorkspaceNew } from './workspaces/route';

export default function Sp3Module() {
  return (
    <Routes>
      <Route index element={<Landing />} />
      <Route path="workspaces/new" element={<WorkspaceNew />} />
      <Route path="workspaces/:id" element={<Home />} />
      <Route path="workspaces/:id/settings" element={<Settings />} />
      <Route path="workspaces/:id/doc/:docId" element={<DocumentPlaceholder />} />
    </Routes>
  );
}
```

- [ ] **Step 7: Update App.tsx — redirect `/` to `/sp3`**

Read `web/src/App.tsx`. Find the line:

```tsx
<Route index element={<Navigate to="/admin/users" replace />} />
```

Replace with:

```tsx
<Route index element={<Navigate to="/sp3" replace />} />
```

- [ ] **Step 8: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -5
```

Expected: 0 errors. The deleted `WorkspaceList` and `WorkspaceDetail` are no longer imported anywhere — but they still exist as source files (we delete them in Task 13).

- [ ] **Step 9: Smoke test**

- Open `/` → redirects to `/sp3` → Landing page shows "Pilih workspace"
- Click a workspace in sidebar → `/sp3/workspaces/:id` → Home page with avatar + name + Settings button + EmptyState
- Click Settings button → `/sp3/workspaces/:id/settings` → tabs Members / Teams / General
- Members tab: MemberPanel works (add user via picker)
- Teams tab: TeamPanel works
- General tab: shows "General form — coming in Task 11"

- [ ] **Step 10: Commit**

```bash
git add web/src/modules/sp3/workspaces/Landing.tsx web/src/modules/sp3/workspaces/Home.tsx web/src/modules/sp3/workspaces/Settings.tsx web/src/modules/sp3/workspaces/DocumentPlaceholder.tsx web/src/modules/sp3/workspaces/route.tsx web/src/modules/sp3/index.tsx web/src/App.tsx
git commit -m "refactor(web/sp3): split Detail into Landing/Home/Settings + new routes"
```

---

## Task 11: Frontend — `WorkspaceGeneralForm` for Settings General tab

**Files:**
- Create: `web/src/modules/sp3/workspaces/GeneralForm.tsx`
- Modify: `web/src/modules/sp3/workspaces/Settings.tsx`
- Modify: `web/src/api/sp3-workspace.ts` (verify `updateWorkspace` exists)

- [ ] **Step 1: Verify `updateWorkspace` is in api/sp3-workspace.ts**

Read `web/src/api/sp3-workspace.ts`. The existing exports should include:

```ts
export async function updateWorkspace(id: number, data: UpdateWorkspaceInput): Promise<Workspace>;
```

If missing, add it (the polish branch already has it). If `UpdateWorkspaceInput` type is missing, define it inline or import from `workspaces/types`.

- [ ] **Step 2: Create GeneralForm.tsx**

```tsx
// web/src/modules/sp3/workspaces/GeneralForm.tsx
import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { updateWorkspace } from '@/api/sp3-workspace';
import { ApiError } from '@/api/types';
import type { Workspace } from './types';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Textarea } from '@/ui/textarea';
import { Button } from '@/ui/button';

interface Props {
  workspace: Workspace;
}

export function GeneralForm({ workspace }: Props) {
  const qc = useQueryClient();
  const [name, setName] = useState(workspace.name);
  const [description, setDescription] = useState(workspace.description ?? '');
  const [pattern, setPattern] = useState(workspace.numbering_pattern);

  const mut = useMutation({
    mutationFn: () =>
      updateWorkspace(workspace.id, {
        name,
        description: description || undefined,
        numbering_pattern: pattern,
      }),
    onSuccess: (ws) => {
      qc.invalidateQueries({ queryKey: ['sp3-workspace', ws.id] });
      qc.invalidateQueries({ queryKey: ['sp3-workspaces'] });
      toast.success('Pengaturan disimpan');
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menyimpan';
      toast.error(msg);
    },
  });

  const dirty =
    name !== workspace.name ||
    description !== (workspace.description ?? '') ||
    pattern !== workspace.numbering_pattern;

  return (
    <form
      onSubmit={(e) => { e.preventDefault(); mut.mutate(); }}
      className="space-y-4 max-w-xl"
    >
      <div className="space-y-1.5">
        <Label htmlFor="name">Nama</Label>
        <Input
          id="name"
          value={name}
          onChange={(e) => setName(e.target.value)}
          required
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="slug">Slug</Label>
        <Input
          id="slug"
          value={workspace.slug}
          disabled
          className="font-mono bg-muted text-muted-foreground"
        />
        <p className="text-xs text-muted-foreground">
          Slug tidak dapat diubah setelah workspace dibuat.
        </p>
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="description">Deskripsi</Label>
        <Textarea
          id="description"
          rows={3}
          value={description}
          onChange={(e) => setDescription(e.target.value)}
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="pattern">Pola Penomoran Dokumen</Label>
        <Input
          id="pattern"
          value={pattern}
          onChange={(e) => setPattern(e.target.value)}
          className="font-mono"
        />
        <p className="text-xs text-muted-foreground">
          Token: <code>{'{TYPE}'}</code>, <code>{'{DEPT}'}</code>, <code>{'{YYYY}'}</code>, <code>{'{NNN}'}</code>.
        </p>
      </div>
      <div className="flex justify-end gap-2 pt-2">
        <Button type="submit" disabled={mut.isPending || !dirty}>
          {mut.isPending ? 'Menyimpan...' : 'Simpan'}
        </Button>
      </div>
    </form>
  );
}
```

- [ ] **Step 3: Wire GeneralForm into Settings.tsx**

Edit `web/src/modules/sp3/workspaces/Settings.tsx` — find this block:

```tsx
<TabsContent value="general">
  <Card className="p-6">
    <p className="text-sm text-muted-foreground italic">
      General form — coming in Task 11.
    </p>
  </Card>
</TabsContent>
```

Replace with:

```tsx
<TabsContent value="general">
  <Card className="p-6">
    <GeneralForm workspace={ws} />
  </Card>
</TabsContent>
```

And add the import near the top of the file:

```tsx
import { GeneralForm } from './GeneralForm';
```

- [ ] **Step 4: Verify typecheck**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -5
```

Expected: 0 errors.

- [ ] **Step 5: Smoke test**

- Go to `/sp3/workspaces/:id/settings` → General tab
- Form pre-fills with name + slug (disabled) + description + pattern
- Change name → click Simpan → toast success → workspace name updates in sidebar (after invalidation)
- Slug field is disabled and grayed out

- [ ] **Step 6: Commit**

```bash
git add web/src/modules/sp3/workspaces/GeneralForm.tsx web/src/modules/sp3/workspaces/Settings.tsx
git commit -m "feat(web/sp3): WorkspaceGeneralForm for settings General tab"
```

---

## Task 12: Update E2E test for new routes/selectors

**Files:**
- Modify: `web/tests/sp3-workspace.spec.ts`

The existing E2E test navigates `/sp3/workspaces` (the list page) which no longer exists. Update flow to:
1. Login → land on `/sp3` (Landing)
2. Click "Workspace baru" in sidebar → form
3. Submit → redirect to `/sp3/workspaces/:id` (Home)
4. Verify Home page shows workspace name + Settings button
5. Click Settings button → `/sp3/workspaces/:id/settings`
6. Verify tabs Members / Teams / General
7. Click Teams tab → create team
8. Click Members & Roles tab → verify auto-granted admin_sp3 role

- [ ] **Step 1: Replace web/tests/sp3-workspace.spec.ts**

```ts
import { test, expect, type Page } from '@playwright/test';

/**
 * SP3 workspace happy path after shell-notion redesign:
 *   login → land on /sp3 (Landing)
 *   → click "Workspace baru" in sidebar → form
 *   → submit → redirect to /sp3/workspaces/:id (Home)
 *   → click Settings → /sp3/workspaces/:id/settings
 *   → Teams tab → create team
 *   → Members & Roles tab → verify admin_sp3 role badge
 *
 * Workspace list no longer exists as a dedicated page — sidebar IS the list.
 * Settings page hosts Members/Teams/General tabs (previously in Detail).
 */
test('sp3 workspace create + team + auto admin_sp3 role assignment', async ({ page }) => {
  const wsName = `QA Workspace ${Date.now()}`;
  const teamName = `QA Team ${Date.now()}`;

  await loginAsAdmin(page);

  // After login, land on /sp3 (the redirect from /)
  await page.goto('/');
  await expect(page).toHaveURL(/\/sp3$/);
  // Landing empty state
  await expect(page.getByRole('heading', { name: 'Pilih workspace' })).toBeVisible();

  // ── Create new workspace via sidebar "Workspace baru" CTA ───────────────
  await page.getByRole('link', { name: /Workspace baru/ }).click();
  await expect(page).toHaveURL(/\/sp3\/workspaces\/new$/);
  await expect(page.getByRole('heading', { name: 'Workspace Baru' })).toBeVisible();

  await page.fill('input[placeholder="HRD Pusat"]', wsName);
  await page.click('button[type="submit"]:has-text("Simpan")');

  // ── Should redirect to /sp3/workspaces/:id (Home page) ──────────────────
  await expect(page).toHaveURL(/\/sp3\/workspaces\/\d+$/);
  await expect(page.locator('h1', { hasText: wsName })).toBeVisible();
  // Home page has a Settings button
  await expect(page.getByRole('link', { name: /Settings/ })).toBeVisible();

  // ── Navigate to Settings ────────────────────────────────────────────────
  await page.getByRole('link', { name: /Settings/ }).click();
  await expect(page).toHaveURL(/\/sp3\/workspaces\/\d+\/settings$/);
  await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible();

  // Verify all 3 tabs present (Radix Tabs use role="tab")
  await expect(page.getByRole('tab', { name: 'Members & Roles' })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Teams' })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'General' })).toBeVisible();

  // ── Switch to Teams tab → create team ───────────────────────────────────
  await page.getByRole('tab', { name: 'Teams' }).click();
  await expect(page.getByRole('heading', { name: 'Teams' })).toBeVisible();
  await expect(page.getByText('Belum ada team')).toBeVisible();

  await page.fill('input[placeholder="Nama team baru"]', teamName);
  await page.getByRole('button', { name: 'Team', exact: true }).click();

  // Team should appear in list
  await expect(page.locator('li', { hasText: teamName })).toBeVisible();

  // ── Switch to Members & Roles tab → verify admin_sp3 role ──────────────
  await page.getByRole('tab', { name: 'Members & Roles' }).click();
  await expect(page.getByRole('heading', { name: 'Role Assignments' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Anggota Workspace' })).toBeVisible();

  // RoleBadge renders the role as text inside a Badge div
  await expect(page.getByText('admin_sp3', { exact: true }).first()).toBeVisible();
});

/**
 * Robust admin login: try both candidate passwords, rotate if must-change.
 */
async function loginAsAdmin(page: Page) {
  const candidates = ['changeme123', 'newpass123'];
  let loggedIn = false;
  let mustChange = false;
  for (const pwd of candidates) {
    const res = await page.request.post('/api/v1/auth/login', {
      data: { username: 'admin', password: pwd },
      headers: { 'Content-Type': 'application/json' },
      failOnStatusCode: false,
    });
    if (res.ok()) {
      const body = await res.json();
      const data = body.data ?? body;
      mustChange = !!data.must_change_password;
      loggedIn = true;
      break;
    }
  }
  if (!loggedIn) throw new Error('admin login failed with all candidate passwords');

  if (mustChange) {
    const rot = await page.request.post('/api/v1/auth/change-password', {
      data: { current: 'changeme123', new: 'newpass123' },
      headers: { 'Content-Type': 'application/json' },
      failOnStatusCode: false,
    });
    if (!rot.ok()) throw new Error(`change-password failed: ${rot.status()}`);
    const res = await page.request.post('/api/v1/auth/login', {
      data: { username: 'admin', password: 'newpass123' },
      headers: { 'Content-Type': 'application/json' },
      failOnStatusCode: false,
    });
    if (!res.ok()) throw new Error('post-rotation login failed');
  }
}
```

- [ ] **Step 2: Build + embed + restart backend + run E2E**

```bash
make web-embed
```

Stop the running backend (use TaskStop on the backend's bash ID, or kill the go process). Restart:

```powershell
Set-Location D:\DMS-2; $env:DATABASE_URL='postgres://dms:dms@localhost:5432/dms?sslmode=disable'; $env:PORT='8080'; $env:ENV='development'; $env:SESSION_COOKIE_SECURE='false'; $env:SESSION_IDLE_TIMEOUT_MIN='30'; $env:SESSION_ABSOLUTE_TIMEOUT_MIN='720'; go run ./cmd/server
```

Wait for "http: listening addr=:8080". Then:

```bash
npm --prefix web run test:e2e -- sp3-workspace 2>&1 | tail -10
```

Expected: 1 passed.

- [ ] **Step 3: Run all E2E (verify smoke + partner didn't break)**

```bash
npm --prefix web run test:e2e 2>&1 | tail -15
```

Expected: 4 passed (smoke, partner CRUD, partner detail, sp3 workspace). If smoke breaks because the landing redirect now goes to `/sp3` (where there's no admin menu), check smoke.spec.ts — it expects `/admin/users` heading post-login. Update if needed: change the post-login navigation in smoke.spec to navigate to `/admin/users` explicitly via top bar `<AppSwitcherDropdown>` click, OR change the assertion to land on the SP3 landing page heading.

Smoke is a separate concern; if breaking, edit `web/tests/smoke.spec.ts`'s post-login assertion from `getByRole('heading', { name: 'Users' })` to either `getByRole('heading', { name: 'Pilih workspace' })` (Landing) OR navigate to /admin/users first.

- [ ] **Step 4: Commit**

```bash
git add web/tests/sp3-workspace.spec.ts web/tests/smoke.spec.ts
git commit -m "test(sp3): update E2E for shell-notion routing (settings sub-page + sidebar nav)"
```

(Add `web/tests/smoke.spec.ts` to the add list only if you actually modified it.)

---

## Task 13: Delete deprecated files

**Files:**
- Delete: `web/src/app/shell/AppSwitcher.tsx`
- Delete: `web/src/modules/sp3/workspaces/List.tsx`
- Delete: `web/src/modules/sp3/workspaces/Detail.tsx`

- [ ] **Step 1: Verify no remaining imports**

```bash
cd /d/DMS-2 && grep -r "from.*AppSwitcher['\"]" web/src/ 2>&1 | head -5
cd /d/DMS-2 && grep -r "from.*workspaces/List['\"]" web/src/ 2>&1 | head -5
cd /d/DMS-2 && grep -r "from.*workspaces/Detail['\"]" web/src/ 2>&1 | head -5
```

(Note: `AppSwitcherDropdown` matches the AppSwitcher pattern — be careful with the regex. The strict grep above with `from.*AppSwitcher['\"]` will match both — verify any matches are imports of `AppSwitcherDropdown`, not the deleted `AppSwitcher`. Either is fine: dropdown is the new name.)

Expected: only `AppSwitcherDropdown` matches remain. `List` and `Detail` (workspaces) should have zero references.

- [ ] **Step 2: Delete files**

```bash
rm web/src/app/shell/AppSwitcher.tsx
rm web/src/modules/sp3/workspaces/List.tsx
rm web/src/modules/sp3/workspaces/Detail.tsx
```

- [ ] **Step 3: Verify typecheck + build**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -3
cd /d/DMS-2 && npm --prefix web run build 2>&1 | tail -10
```

Expected: 0 errors, build succeeds.

- [ ] **Step 4: Re-run E2E to confirm still green**

```bash
make web-embed
```

Stop and restart backend (so the new embedded build is loaded), then:

```bash
npm --prefix web run test:e2e 2>&1 | tail -10
```

Expected: 4 passed.

- [ ] **Step 5: Commit**

```bash
git add -A web/src/app/shell/AppSwitcher.tsx web/src/modules/sp3/workspaces/List.tsx web/src/modules/sp3/workspaces/Detail.tsx
git commit -m "chore(web): remove deprecated List.tsx, AppSwitcher.tsx, Detail.tsx"
```

(`git add -A` with the explicit paths lets git record the deletion. Alternative: `git rm <paths>` before the commit step.)

---

## Task 14: Final acceptance verification + memory update

**Files:** None (verification only).

- [ ] **Step 1: Re-run full verification suite**

```bash
cd /d/DMS-2 && npm --prefix web run typecheck 2>&1 | tail -3
cd /d/DMS-2 && npm --prefix web run build 2>&1 | tail -5
go test ./internal/modules/sp3/... ./internal/modules/core/auth/... 2>&1 | tail -5
make web-embed
# Then restart backend manually (see Working environment).
npm --prefix web run test:e2e 2>&1 | tail -10
```

Expected: typecheck 0 errors, build PASS, go test PASS, all 4 E2E PASS.

- [ ] **Step 2: Manual smoke checklist** (open `http://localhost:8080`)

- [ ] Land on `/sp3` (Landing page "Pilih workspace")
- [ ] Sidebar shows 3 sections (MY / SHARED / FAVORITES) — sections collapsible
- [ ] Workspaces appear in MY (created by admin)
- [ ] Hover on workspace row reveals star + ⋯ icons
- [ ] Click star → workspace appears in FAVORITES section (network: POST /favorite)
- [ ] Click star again → removed from FAVORITES (DELETE /favorite)
- [ ] Click chevron → expand → see "Belum ada dokumen" + disabled "+ Dokumen Baru"
- [ ] Click workspace name → /sp3/workspaces/:id (Home page)
- [ ] Click Settings button → /sp3/workspaces/:id/settings — 3 tabs
- [ ] Members tab → UserPicker dropdown works
- [ ] Teams tab → create team works
- [ ] General tab → form pre-fills, edit name + Simpan → toast success, name updates in sidebar
- [ ] Top bar: app switcher dropdown opens with Admin / SP3 options + Check on current
- [ ] Click Admin → navigate to /admin/users, sidebar swaps to AdminSidebar
- [ ] Bottom user menu popover (avatar+name → click) shows: Profil disabled, Ubah Password, Logout
- [ ] Click Ubah Password → /auth/change-password loads
- [ ] Logout from popover → land on LoginPage
- [ ] Persist test: reload page mid-session → expanded sections + workspaces stay expanded (localStorage)

- [ ] **Step 3: Update memory (if Claude Code session)**

This step only applies when running via Claude Code with auto-memory. If executing manually, skip.

Edit `C:/Users/User/.claude/projects/D--DMS-2/memory/MEMORY.md` — append:

```markdown
- [SP3-shell-notion branch complete](session_2026-05-23-shell-notion.md) — Notion-style sectioned sidebar + Claude-Code-like shell, 14 commits, ready merge ke SP3
```

Create `C:/Users/User/.claude/projects/D--DMS-2/memory/session_2026-05-23-shell-notion.md`:

```markdown
---
name: session-2026-05-23-shell-notion
description: SP3-shell-notion branch — shell + workspace UX Notion redesign completed
metadata:
  type: project
---

Branch `SP3-shell-notion` (dari SP3) selesai 2026-05-23. 14 commits.

Backend: migration 0002 (sp3_workspace_favorite table), POST/DELETE /sp3/workspace/:id/favorite, is_favorite field di workspace responses, GET /auth/me.

Frontend: shell restructure (Layout 2-zone, AppSwitcherDropdown di Topbar, UserMenu bottom-left, Sidebar dispatch Sp3 vs Admin), Sp3Sidebar dengan sectioned tree (MY/SHARED/FAVORITES via client-side bucketize), routing baru (delete List+Detail, add Landing/Home/Settings/DocumentPlaceholder), localStorage-backed sidebar state. All 4 E2E green, typecheck + build PASS.

Ready untuk merge ke `SP3` (lihat [[feedback-sp3-branch-workflow]] — JANGAN merge ke main).
```

- [ ] **Step 4: Inform user of completion**

Output a summary:
```
SP3-shell-notion branch siap (14 commits).
- typecheck PASS, build PASS, go test PASS, 4 E2E PASS
- Manual smoke covers all acceptance criteria
- Backend: 1 new migration + 2 favorite endpoints + GET /auth/me
- Frontend: new shell (2-zone) + sectioned workspace sidebar + Notion-style routing

Branch local, not pushed, not merged. User decides next:
(a) Merge to SP3
(b) Review commit-by-commit
(c) Further iteration
```

---

## Self-Review Checklist (run after all tasks)

- [ ] Each commit applied cleanly (no merge conflicts)
- [ ] No `console.error` or runtime crashes in browser DevTools during smoke
- [ ] `web/src/app/shell/Sp3Sidebar.tsx` exists and replaces stub
- [ ] `web/src/modules/sp3/workspaces/{Landing,Home,Settings,DocumentPlaceholder,GeneralForm,WorkspaceDocTree}.tsx` all exist
- [ ] `web/src/app/shell/AppSwitcher.tsx`, `web/src/modules/sp3/workspaces/List.tsx`, `Detail.tsx` are deleted
- [ ] Acceptance criteria #1–#14 from spec all met
- [ ] No raw color utility classes leaked (`bg-slate-*`, etc.) — same hygiene as polish branch
- [ ] No backend test fakes left missing the new `Get` method on `UserRepoAPI`

Plan complete.
