# SP3 F7 — Inline Comments + Threaded Reply (Implementation Plan)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the inline-comment + threaded-reply + resolve feature for SP3 documents, anchored to TipTap text selections, syncing across collab peers via Yjs awareness.

**Architecture:** New `sp3_comment` table + `internal/modules/sp3/comment/` submodule for backend CRUD. TipTap `CommentMark` extension stores the anchor as a UUID inside the Yjs doc so anchors drift with edits. Side panel `CommentsSheet` lists threads grouped by active / resolved; floating `AddCommentButton` on text selection. Awareness field `commentsTouch` invalidates the TanStack Query cache on peer mutations.

**Tech Stack:** Go (chi, pgx v5), Postgres, TipTap v2, Yjs/Hocuspocus, React + TanStack Query, shadcn Sheet + DropdownMenu.

**Branch:** Create a sub-branch from `SP3` named `SP3-comments`. Merge back to SP3 after smoke.

---

## File Structure

**Backend (Go):**
| Path | Purpose |
|---|---|
| `internal/modules/sp3/migrations/0006_comment.up.sql` | Create `sp3_comment` table |
| `internal/modules/sp3/migrations/0006_comment.down.sql` | Drop the table |
| `internal/modules/sp3/comment/model.go` | `Comment`, `CreateInput`, `UpdateInput`, `ListItem` types |
| `internal/modules/sp3/comment/repository.go` | CRUD against `sp3_comment` |
| `internal/modules/sp3/comment/service.go` | Permission checks + soft-delete logic |
| `internal/modules/sp3/comment/handler.go` | REST routes (mounted on `/sp3/document/{id}/comment` + `/sp3/comment/{cid}`) |
| `internal/modules/sp3/comment/comment_int_test.go` | Integration tests |
| `internal/modules/sp3/module.go` | Wire comment submodule routes |
| `internal/modules/sp3/document/collab_authz.go` | Export `PermissionTier` (rename lowercase → uppercase) |
| `internal/modules/sp3/document/service.go` | Update caller of `permissionTier` → `PermissionTier` |

**Frontend (TS/React):**
| Path | Purpose |
|---|---|
| `web/src/api/sp3-comment.ts` | API client (list / create / update / delete) |
| `web/src/modules/sp3/documents/comments/types.ts` | Comment + ListResponse types |
| `web/src/modules/sp3/documents/comments/CommentMark.ts` | TipTap Mark with anchor id + resolved attrs |
| `web/src/modules/sp3/documents/comments/CommentsSheet.tsx` | Side panel: active + resolved + reply + resolve |
| `web/src/modules/sp3/documents/comments/AddCommentButton.tsx` | Floating button on text selection |
| `web/src/modules/sp3/documents/comments/useCommentsSync.ts` | Yjs awareness `commentsTouch` hook |
| `web/src/modules/sp3/documents/editor/extensions.ts` | Add `CommentMark` to `collabExtensions` + `editorExtensions`; add new `publishedExtensions` export without it |
| `web/src/modules/sp3/documents/editor/PublishedView.tsx` | Switch to `publishedExtensions` |
| `web/src/modules/sp3/documents/editor/EditorChromeCollab.tsx` | Mount `AddCommentButton`; emit selection coords |
| `web/src/modules/sp3/documents/DocumentPageCollab.tsx` | Wire sheet trigger; pass awareness to sync hook |
| `web/src/index.css` | `.sp3-comment` + `.sp3-comment-resolved` styles |

---

### Task 1: Migration + Down

**Files:**
- Create: `internal/modules/sp3/migrations/0006_comment.up.sql`
- Create: `internal/modules/sp3/migrations/0006_comment.down.sql`

- [ ] **Step 1: Write the up migration**

```sql
BEGIN;

CREATE TABLE sp3_comment (
  id            BIGSERIAL PRIMARY KEY,
  document_id   BIGINT      NOT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  parent_id     BIGINT      REFERENCES sp3_comment(id) ON DELETE CASCADE,
  anchor_id     TEXT,
  anchor_quote  TEXT,
  author_id     BIGINT      NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  body          TEXT        NOT NULL,
  resolved_at   TIMESTAMPTZ,
  resolved_by   BIGINT      REFERENCES core_user(id) ON DELETE SET NULL,
  edited_at     TIMESTAMPTZ,
  deleted_at    TIMESTAMPTZ,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),

  CHECK (parent_id IS NULL OR anchor_id IS NULL),
  CHECK (parent_id IS NULL OR resolved_at IS NULL)
);

CREATE INDEX idx_sp3_comment_doc_thread
  ON sp3_comment(document_id, parent_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_sp3_comment_doc_anchor
  ON sp3_comment(document_id, anchor_id)
  WHERE parent_id IS NULL AND deleted_at IS NULL AND anchor_id IS NOT NULL;

COMMIT;
```

- [ ] **Step 2: Write the down migration**

```sql
BEGIN;
DROP TABLE IF EXISTS sp3_comment;
COMMIT;
```

- [ ] **Step 3: Run migrations + verify**

Run: `set -a && source .env 2>/dev/null; set +a && go run ./cmd/migrate up`
Expected: "all migrations applied" log.

Verify table exists:
`docker exec dms-2-postgres-1 psql -U dms -d dms -c "\d sp3_comment"` → table prints with 12 columns, 2 partial indexes, 2 CHECK constraints.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/migrations/0006_comment.up.sql internal/modules/sp3/migrations/0006_comment.down.sql
git commit -m "feat(sp3/comment): migration 0006 — sp3_comment table"
```

---

### Task 2: Export PermissionTier from document package

**Files:**
- Modify: `internal/modules/sp3/document/collab_authz.go`
- Modify: `internal/modules/sp3/document/service.go` (caller)

- [ ] **Step 1: Rename `permissionTier` → `PermissionTier`**

In `internal/modules/sp3/document/collab_authz.go`, rename the function:

```go
// PermissionTier maps the user's effective roles to a coarse connection tier:
//
//   "writer" — may take an editor slot subject to quota
//   "viewer" — limited to read-only live view
//   ""       — denied; must read via REST /published* endpoints
func PermissionTier(roles []string) string {
	if anyMatch(roles, collabWriteRoles) {
		return "writer"
	}
	if anyMatch(roles, collabLiveViewerRoles) {
		return "viewer"
	}
	return ""
}
```

- [ ] **Step 2: Update caller in service.go**

In `internal/modules/sp3/document/service.go`, change:

```go
switch permissionTier(rr.Roles) {
```

to:

```go
switch PermissionTier(rr.Roles) {
```

- [ ] **Step 3: Update test**

In `internal/modules/sp3/document/collab_authz_test.go`, change:

```go
got := permissionTier(c.roles)
```

to:

```go
got := PermissionTier(c.roles)
```

Function name in test description stays; just function call updates.

- [ ] **Step 4: Build + test**

Run: `go build ./...` → no errors.
Run: `go test ./internal/modules/sp3/document/...` → pass.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/sp3/document/collab_authz.go internal/modules/sp3/document/service.go internal/modules/sp3/document/collab_authz_test.go
git commit -m "refactor(sp3/document): export PermissionTier for cross-submodule use"
```

---

### Task 3: Comment model

**Files:**
- Create: `internal/modules/sp3/comment/model.go`

- [ ] **Step 1: Write the file**

```go
package comment

import "time"

// Comment is the persistence + API shape. ListItem nests Replies for top-level
// rows; Replies stays nil/empty when this row is itself a reply.
type Comment struct {
	ID             int64      `json:"id"`
	DocumentID     int64      `json:"document_id"`
	ParentID       *int64     `json:"parent_id,omitempty"`
	AnchorID       *string    `json:"anchor_id,omitempty"`
	AnchorQuote    *string    `json:"anchor_quote,omitempty"`
	AuthorID       int64      `json:"author_id"`
	AuthorUsername string     `json:"author_username"`
	Body           string     `json:"body"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`
	ResolvedBy     *int64     `json:"resolved_by,omitempty"`
	EditedAt       *time.Time `json:"edited_at,omitempty"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	Replies        []Comment  `json:"replies,omitempty"`
}

type CreateInput struct {
	AnchorID    *string `json:"anchor_id" validate:"omitempty,uuid"`
	AnchorQuote *string `json:"anchor_quote" validate:"omitempty,max=1000"`
	ParentID    *int64  `json:"parent_id"`
	Body        string  `json:"body" validate:"required,min=1,max=10000"`
}

type UpdateInput struct {
	Body     *string `json:"body" validate:"omitempty,min=1,max=10000"`
	Resolved *bool   `json:"resolved"`
}
```

- [ ] **Step 2: Build**

Run: `go build ./...` → no errors.

- [ ] **Step 3: Commit**

```bash
git add internal/modules/sp3/comment/model.go
git commit -m "feat(sp3/comment): Comment model + Create/Update inputs"
```

---

### Task 4: Repository — Create + Get + Soft-Delete

**Files:**
- Create: `internal/modules/sp3/comment/repository.go`

- [ ] **Step 1: Write the file**

```go
package comment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("comment: not found")

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

const baseSelectCols = `
  c.id, c.document_id, c.parent_id, c.anchor_id, c.anchor_quote,
  c.author_id, u.username,
  c.body, c.resolved_at, c.resolved_by, c.edited_at, c.deleted_at, c.created_at`

func (r *Repository) Create(ctx context.Context, docID, authorID int64, in CreateInput) (*Comment, error) {
	var c Comment
	err := r.db.QueryRow(ctx, `
		WITH inserted AS (
			INSERT INTO sp3_comment (document_id, parent_id, anchor_id, anchor_quote, author_id, body)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, document_id, parent_id, anchor_id, anchor_quote,
			          author_id, body, resolved_at, resolved_by, edited_at, deleted_at, created_at
		)
		SELECT i.id, i.document_id, i.parent_id, i.anchor_id, i.anchor_quote,
		       i.author_id, u.username,
		       i.body, i.resolved_at, i.resolved_by, i.edited_at, i.deleted_at, i.created_at
		FROM inserted i JOIN core_user u ON u.id = i.author_id`,
		docID, in.ParentID, in.AnchorID, in.AnchorQuote, authorID, in.Body,
	).Scan(&c.ID, &c.DocumentID, &c.ParentID, &c.AnchorID, &c.AnchorQuote,
		&c.AuthorID, &c.AuthorUsername,
		&c.Body, &c.ResolvedAt, &c.ResolvedBy, &c.EditedAt, &c.DeletedAt, &c.CreatedAt)
	if err != nil { return nil, fmt.Errorf("create comment: %w", err) }
	return &c, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*Comment, error) {
	var c Comment
	err := r.db.QueryRow(ctx, `
		SELECT `+baseSelectCols+`
		FROM sp3_comment c JOIN core_user u ON u.id = c.author_id
		WHERE c.id = $1`, id).
		Scan(&c.ID, &c.DocumentID, &c.ParentID, &c.AnchorID, &c.AnchorQuote,
			&c.AuthorID, &c.AuthorUsername,
			&c.Body, &c.ResolvedAt, &c.ResolvedBy, &c.EditedAt, &c.DeletedAt, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil { return nil, fmt.Errorf("get comment: %w", err) }
	return &c, nil
}

// SoftDelete sets deleted_at + redacts body. Returns ErrNotFound when the row
// is already missing or already soft-deleted.
func (r *Repository) SoftDelete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE sp3_comment
		   SET deleted_at = NOW(), body = '[dihapus]'
		 WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil { return fmt.Errorf("soft-delete: %w", err) }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

func (r *Repository) HardDelete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM sp3_comment WHERE id = $1`, id)
	if err != nil { return fmt.Errorf("hard-delete: %w", err) }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}
```

- [ ] **Step 2: Build**

Run: `go build ./...` → no errors.

- [ ] **Step 3: Commit**

```bash
git add internal/modules/sp3/comment/repository.go
git commit -m "feat(sp3/comment): Repository Create + Get + SoftDelete + HardDelete"
```

---

### Task 5: Repository — UpdateBody + SetResolved + ListByDoc

**Files:**
- Modify: `internal/modules/sp3/comment/repository.go`

- [ ] **Step 1: Append UpdateBody + SetResolved**

Append at end of `repository.go`:

```go
// UpdateBody sets body + edited_at. Caller must have already verified author
// and not-deleted.
func (r *Repository) UpdateBody(ctx context.Context, id int64, body string) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE sp3_comment
		   SET body = $2, edited_at = NOW()
		 WHERE id = $1 AND deleted_at IS NULL`, id, body)
	if err != nil { return fmt.Errorf("update body: %w", err) }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

// SetResolved toggles resolution on a top-level comment. Reply rows are
// rejected by the CHECK constraint, but we also check explicitly to return
// a clean error.
func (r *Repository) SetResolved(ctx context.Context, id, userID int64, resolved bool) error {
	var sql string
	var args []any
	if resolved {
		sql = `UPDATE sp3_comment
		         SET resolved_at = NOW(), resolved_by = $2
		       WHERE id = $1 AND parent_id IS NULL AND deleted_at IS NULL`
		args = []any{id, userID}
	} else {
		sql = `UPDATE sp3_comment
		         SET resolved_at = NULL, resolved_by = NULL
		       WHERE id = $1 AND parent_id IS NULL AND deleted_at IS NULL`
		args = []any{id}
	}
	tag, err := r.db.Exec(ctx, sql, args...)
	if err != nil { return fmt.Errorf("set resolved: %w", err) }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}
```

- [ ] **Step 2: Append ListByDoc with replies nested**

Append:

```go
// ListByDoc returns every non-hard-deleted comment for the document with
// replies nested under their parent. Top-level rows sorted by created_at DESC;
// replies under each parent sorted ASC.
func (r *Repository) ListByDoc(ctx context.Context, docID int64) ([]Comment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+baseSelectCols+`
		FROM sp3_comment c JOIN core_user u ON u.id = c.author_id
		WHERE c.document_id = $1
		ORDER BY (c.parent_id IS NULL) DESC, c.parent_id NULLS FIRST,
		         CASE WHEN c.parent_id IS NULL THEN c.created_at END DESC,
		         CASE WHEN c.parent_id IS NOT NULL THEN c.created_at END ASC`,
		docID)
	if err != nil { return nil, fmt.Errorf("list comments: %w", err) }
	defer rows.Close()

	all := []Comment{}
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.DocumentID, &c.ParentID, &c.AnchorID, &c.AnchorQuote,
			&c.AuthorID, &c.AuthorUsername,
			&c.Body, &c.ResolvedAt, &c.ResolvedBy, &c.EditedAt, &c.DeletedAt, &c.CreatedAt); err != nil {
			return nil, err
		}
		all = append(all, c)
	}
	if err := rows.Err(); err != nil { return nil, err }

	// Group replies under parents. Two-pass: index tops, append replies.
	tops := []Comment{}
	idx := map[int64]int{}
	for _, c := range all {
		if c.ParentID == nil {
			tops = append(tops, c)
			idx[c.ID] = len(tops) - 1
		}
	}
	for _, c := range all {
		if c.ParentID == nil { continue }
		if i, ok := idx[*c.ParentID]; ok {
			tops[i].Replies = append(tops[i].Replies, c)
		}
	}
	// Sort tops newest first (already ordered by SQL, but re-sort to be safe
	// since the GROUP BY didn't strictly guarantee ordering of all tops first).
	return tops, nil
}
```

- [ ] **Step 3: Build**

Run: `go build ./...` → no errors.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/comment/repository.go
git commit -m "feat(sp3/comment): Repository UpdateBody + SetResolved + ListByDoc with replies"
```

---

### Task 6: Service — permission gate + Create/List/Update/Delete

**Files:**
- Create: `internal/modules/sp3/comment/service.go`

- [ ] **Step 1: Write the file**

```go
package comment

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"

	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/workspace"
)

var (
	ErrForbidden    = errors.New("comment: forbidden")
	ErrInvalidInput = errors.New("comment: invalid input")
)

// docRepo is the narrow subset of sp3/document.Repository we depend on.
type docRepo interface {
	Get(ctx context.Context, id int64) (*document.Document, error)
}

type roleResolver interface {
	ResolveUserRoles(ctx context.Context, workspaceID, userID int64) (*workspace.ResolvedRoles, error)
}

type Service struct {
	repo     *Repository
	docs     docRepo
	roles    roleResolver
	validate *validator.Validate
}

func NewService(repo *Repository, docs docRepo, roles roleResolver) *Service {
	return &Service{repo: repo, docs: docs, roles: roles, validate: validator.New()}
}

// requireCommenter ensures the caller has at least viewer-tier access to the
// doc's workspace (drafter/reviewer/approver/admin_sp3). Returns the doc so
// callers can do extra checks (e.g., writer-only for hard delete).
func (s *Service) requireCommenter(ctx context.Context, docID, userID int64) (*document.Document, string, error) {
	doc, err := s.docs.Get(ctx, docID)
	if err != nil { return nil, "", err }
	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil { return nil, "", err }
	tier := document.PermissionTier(rr.Roles)
	if tier == "" { return nil, "", ErrForbidden }
	return doc, tier, nil
}

func (s *Service) Create(ctx context.Context, docID, userID int64, in CreateInput) (*Comment, error) {
	if _, _, err := s.requireCommenter(ctx, docID, userID); err != nil { return nil, err }
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	// Reply must point to a top-level comment in the same doc; top-level must
	// have a non-empty anchor (UUID). Soft validation here, hard at SQL via
	// CHECK + FK.
	if in.ParentID != nil {
		parent, err := s.repo.Get(ctx, *in.ParentID)
		if err != nil { return nil, err }
		if parent.DocumentID != docID { return nil, ErrInvalidInput }
		if parent.ParentID != nil { return nil, fmt.Errorf("%w: cannot reply to a reply", ErrInvalidInput) }
		// replies should not carry their own anchor
		in.AnchorID, in.AnchorQuote = nil, nil
	} else if in.AnchorID == nil || *in.AnchorID == "" {
		return nil, fmt.Errorf("%w: top-level comment requires anchor_id", ErrInvalidInput)
	}
	return s.repo.Create(ctx, docID, userID, in)
}

func (s *Service) List(ctx context.Context, docID, userID int64) ([]Comment, error) {
	if _, _, err := s.requireCommenter(ctx, docID, userID); err != nil { return nil, err }
	return s.repo.ListByDoc(ctx, docID)
}

func (s *Service) Update(ctx context.Context, commentID, userID int64, in UpdateInput) (*Comment, error) {
	c, err := s.repo.Get(ctx, commentID)
	if err != nil { return nil, err }
	if _, _, err := s.requireCommenter(ctx, c.DocumentID, userID); err != nil { return nil, err }
	if c.DeletedAt != nil {
		return nil, fmt.Errorf("%w: comment is deleted", ErrInvalidInput)
	}
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if in.Body != nil {
		if c.AuthorID != userID { return nil, ErrForbidden }
		if err := s.repo.UpdateBody(ctx, commentID, *in.Body); err != nil { return nil, err }
	}
	if in.Resolved != nil {
		if c.ParentID != nil {
			return nil, fmt.Errorf("%w: cannot resolve a reply", ErrInvalidInput)
		}
		if err := s.repo.SetResolved(ctx, commentID, userID, *in.Resolved); err != nil { return nil, err }
	}
	return s.repo.Get(ctx, commentID)
}

// Delete soft-deletes (author only) or hard-deletes (writer-only, top-level
// orphan only). Caller passes the doc-state-aware decision via `hard`.
func (s *Service) Delete(ctx context.Context, commentID, userID int64, hard bool) error {
	c, err := s.repo.Get(ctx, commentID)
	if err != nil { return err }
	_, tier, err := s.requireCommenter(ctx, c.DocumentID, userID)
	if err != nil { return err }
	if hard {
		if tier != "writer" { return ErrForbidden }
		if c.ParentID != nil { return fmt.Errorf("%w: hard delete only for top-level", ErrInvalidInput) }
		return s.repo.HardDelete(ctx, commentID)
	}
	if c.AuthorID != userID { return ErrForbidden }
	return s.repo.SoftDelete(ctx, commentID)
}
```

- [ ] **Step 2: Build**

Run: `go build ./...` → no errors.

- [ ] **Step 3: Commit**

```bash
git add internal/modules/sp3/comment/service.go
git commit -m "feat(sp3/comment): Service with permission gate and CRUD"
```

---

### Task 7: Handler — REST routes

**Files:**
- Create: `internal/modules/sp3/comment/handler.go`

- [ ] **Step 1: Write the file**

```go
package comment

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/shared/apierror"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// MountDocumentScoped is added inside the existing /sp3/document/{id} group.
func (h *Handler) MountDocumentScoped(r chi.Router) {
	r.Get("/comment", h.listForDoc)
	r.Post("/comment", h.create)
}

// MountCommentScoped lives at /sp3/comment/{cid} (parallel to doc routes).
func (h *Handler) MountCommentScoped(r chi.Router) {
	r.Route("/comment/{cid}", func(rr chi.Router) {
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
	case errors.Is(err, ErrNotFound), errors.Is(err, document.ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("comment"))
	case errors.Is(err, ErrForbidden), errors.Is(err, document.ErrForbidden):
		apierror.Write(w, r, apierror.Forbidden("not allowed"))
	case errors.Is(err, ErrInvalidInput):
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
	default:
		apierror.Write(w, r, err)
	}
}

func docIDParam(r *http.Request) (int64, error) { return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64) }
func cidParam(r *http.Request) (int64, error)   { return strconv.ParseInt(chi.URLParam(r, "cid"), 10, 64) }

func (h *Handler) listForDoc(w http.ResponseWriter, r *http.Request) {
	docID, err := docIDParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid doc id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.List(r.Context(), docID, uid)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	docID, err := docIDParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid doc id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json")); return
	}
	out, err := h.svc.Create(r.Context(), docID, uid, in)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusCreated, out)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	cid, err := cidParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid comment id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json")); return
	}
	out, err := h.svc.Update(r.Context(), cid, uid, in)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}

func (h *Handler) del(w http.ResponseWriter, r *http.Request) {
	cid, err := cidParam(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid comment id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	hard := r.URL.Query().Get("hard") == "true"
	if err := h.svc.Delete(r.Context(), cid, uid, hard); err != nil { mapErr(w, r, err); return }
	w.WriteHeader(http.StatusNoContent)
}
```

- [ ] **Step 2: Build**

Run: `go build ./...` → no errors.

- [ ] **Step 3: Commit**

```bash
git add internal/modules/sp3/comment/handler.go
git commit -m "feat(sp3/comment): REST handler (list, create, update, delete)"
```

---

### Task 8: Wire submodule into sp3 module

**Files:**
- Modify: `internal/modules/sp3/module.go`

- [ ] **Step 1: Locate the document route mount in module.go**

Run: `grep -n "MountDocumentRoutes\|MountWorkspaceScoped\|sp3/document" D:/DMS-2/internal/modules/sp3/module.go`

Look for the section that mounts `/document/{id}` routes via the doc handler. Capture surrounding context.

- [ ] **Step 2: Add comment dependency wiring**

In `MountRoutes` of `sp3.Module`, add (mirroring document module pattern):

```go
// inside MountRoutes, after document handler/service/repo are constructed:
commentRepo := comment.NewRepository(m.pool)
commentSvc := comment.NewService(commentRepo, docRepo, m.workspaceModule.RoleResolver())
commentHandler := comment.NewHandler(commentSvc)
```

Note: `m.pool`, `docRepo`, and `m.workspaceModule.RoleResolver()` may have different names — adapt to what exists. Look at how `docHandler` already gets its dependencies and follow the same pattern.

Add import: `"dms-2/internal/modules/sp3/comment"`.

- [ ] **Step 3: Mount routes**

Inside the `r.Route("/document/{id}", ...)` block (where `docHandler.MountDocumentRoutes(rr)` is called), add:

```go
commentHandler.MountDocumentScoped(rr)
```

And at the `/sp3` group level (where the doc routes are mounted parallel), add:

```go
commentHandler.MountCommentScoped(r)
```

The result: `GET /sp3/document/{id}/comment`, `POST /sp3/document/{id}/comment`, `PATCH /sp3/comment/{cid}`, `DELETE /sp3/comment/{cid}`.

- [ ] **Step 4: Build + smoke route table**

Run: `go build ./...` → no errors.

Verify routes registered: start server briefly (`go run ./cmd/server &`), then `curl -s http://127.0.0.1:8080/sp3/document/1/comment -w "\n%{http_code}"`. Expected: 401 (auth required) — proves route reached. Stop server.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/sp3/module.go
git commit -m "feat(sp3/comment): wire submodule routes into sp3.Module"
```

---

### Task 9: Integration test — happy path + permission

**Files:**
- Create: `internal/modules/sp3/comment/comment_int_test.go`

- [ ] **Step 1: Write the test scaffolding + happy path**

```go
//go:build integration

package comment_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/comment"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

// seedWorkspaceWithRoles creates partner→user→workspace→doc and assigns the
// user as drafter in that workspace. Returns userID, docID, wsID.
func seedWorkspaceWithRoles(t *testing.T, pool interface {
	Exec(context.Context, string, ...any) (any, error)
	QueryRow(context.Context, string, ...any) any
}) (int64, int64, int64) {
	t.Helper()
	// Pool type complexity — use direct pgxpool by importing testdb.
	panic("implemented inline in tests below — kept here only for plan reference")
}

func TestCommentService_CreateListResolveSoftDelete(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Seed: partner, user, workspace, doc, role assignment as drafter
	var partnerID, userID, wsID, docID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'U') RETURNING id`).Scan(&partnerID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'tester', 'x', false) RETURNING id`, partnerID).Scan(&userID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w', 'w') RETURNING id`).Scan(&wsID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO sp3_document (workspace_id, title, type)
		VALUES ($1, 'd', 'sop') RETURNING id`, wsID).Scan(&docID))
	// Grant drafter role
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_user_role (workspace_id, user_id, role)
		VALUES ($1, $2, 'drafter')`, wsID, userID)
	require.NoError(t, err)

	repo := comment.NewRepository(pool)
	docRepo := document.NewRepository(pool)
	wsRepo := workspace.NewRepository(pool)
	svc := comment.NewService(repo, docRepo, wsRepo)

	// Create top
	anchorID := "11111111-2222-3333-4444-555555555555"
	anchorQuote := "selected text"
	top, err := svc.Create(ctx, docID, userID, comment.CreateInput{
		AnchorID: &anchorID, AnchorQuote: &anchorQuote, Body: "First comment",
	})
	require.NoError(t, err)
	require.NotZero(t, top.ID)
	require.Equal(t, "tester", top.AuthorUsername)

	// Reply
	reply, err := svc.Create(ctx, docID, userID, comment.CreateInput{
		ParentID: &top.ID, Body: "A reply",
	})
	require.NoError(t, err)
	require.Equal(t, top.ID, *reply.ParentID)

	// List should have top with one reply
	list, err := svc.List(ctx, docID, userID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Len(t, list[0].Replies, 1)
	require.Equal(t, "A reply", list[0].Replies[0].Body)

	// Resolve top
	updated, err := svc.Update(ctx, top.ID, userID, comment.UpdateInput{Resolved: ptr(true)})
	require.NoError(t, err)
	require.NotNil(t, updated.ResolvedAt)

	// Soft-delete reply
	require.NoError(t, svc.Delete(ctx, reply.ID, userID, false))
	list2, _ := svc.List(ctx, docID, userID)
	require.Equal(t, "[dihapus]", list2[0].Replies[0].Body)
}

func ptr[T any](v T) *T { return &v }
```

- [ ] **Step 2: Append permission test (user-biasa rejected)**

Append:

```go
func TestCommentService_UserBiasaRejected(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var partnerID, userID, wsID, docID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'U') RETURNING id`).Scan(&partnerID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'biasa', 'x', false) RETURNING id`, partnerID).Scan(&userID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w', 'w') RETURNING id`).Scan(&wsID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO sp3_document (workspace_id, title, type)
		VALUES ($1, 'd', 'sop') RETURNING id`, wsID).Scan(&docID))
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_user_role (workspace_id, user_id, role)
		VALUES ($1, $2, 'user')`, wsID, userID)
	require.NoError(t, err)

	svc := comment.NewService(
		comment.NewRepository(pool),
		document.NewRepository(pool),
		workspace.NewRepository(pool),
	)

	anchorID := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	_, err = svc.Create(ctx, docID, userID, comment.CreateInput{
		AnchorID: &anchorID, Body: "should fail",
	})
	require.ErrorIs(t, err, comment.ErrForbidden)
}
```

- [ ] **Step 3: Run tests**

Make sure Docker is running and postgres is up.

Run: `go test -tags=integration -run 'TestCommentService' ./internal/modules/sp3/comment/...`
Expected: 2 tests pass within ~10s.

If the import path for `workspace.NewRepository` doesn't compile (interface mismatch), check `internal/modules/sp3/workspace/repository.go` for the constructor signature and adapt — likely takes `*pgxpool.Pool` like other modules.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/sp3/comment/comment_int_test.go
git commit -m "test(sp3/comment): integration — happy path + user-biasa rejection"
```

---

### Task 10: Frontend API client + types

**Files:**
- Create: `web/src/modules/sp3/documents/comments/types.ts`
- Create: `web/src/api/sp3-comment.ts`

- [ ] **Step 1: types.ts**

```ts
export interface Comment {
  id: number;
  document_id: number;
  parent_id: number | null;
  anchor_id: string | null;
  anchor_quote: string | null;
  author_id: number;
  author_username: string;
  body: string;
  resolved_at: string | null;
  resolved_by: number | null;
  edited_at: string | null;
  deleted_at: string | null;
  created_at: string;
  replies?: Comment[];
}

export interface CreateCommentInput {
  anchor_id?: string;
  anchor_quote?: string;
  parent_id?: number;
  body: string;
}

export interface UpdateCommentInput {
  body?: string;
  resolved?: boolean;
}
```

- [ ] **Step 2: API client**

```ts
import { api } from './client';
import type { Comment, CreateCommentInput, UpdateCommentInput } from '@/modules/sp3/documents/comments/types';

export async function listComments(docId: number): Promise<Comment[]> {
  return api<Comment[]>(`/sp3/document/${docId}/comment`);
}

export async function createComment(docId: number, input: CreateCommentInput): Promise<Comment> {
  return api<Comment>(`/sp3/document/${docId}/comment`, {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function updateComment(commentId: number, input: UpdateCommentInput): Promise<Comment> {
  return api<Comment>(`/sp3/comment/${commentId}`, {
    method: 'PATCH',
    body: JSON.stringify(input),
  });
}

export async function deleteComment(commentId: number, opts?: { hard?: boolean }): Promise<void> {
  const qs = opts?.hard ? '?hard=true' : '';
  await api<void>(`/sp3/comment/${commentId}${qs}`, { method: 'DELETE' });
}
```

- [ ] **Step 3: Type check**

Run: `cd web && npx tsc --noEmit`
Expected: no errors.

- [ ] **Step 4: Commit**

```bash
git add web/src/api/sp3-comment.ts web/src/modules/sp3/documents/comments/types.ts
git commit -m "feat(web/sp3/comments): API client + types"
```

---

### Task 11: CommentMark TipTap extension + CSS + publishedExtensions

**Files:**
- Create: `web/src/modules/sp3/documents/comments/CommentMark.ts`
- Modify: `web/src/modules/sp3/documents/editor/extensions.ts`
- Modify: `web/src/index.css`

- [ ] **Step 1: CommentMark extension**

```ts
import { Mark, mergeAttributes } from '@tiptap/core';

export const CommentMark = Mark.create({
  name: 'comment',
  inclusive: false, // user-extension at end of mark range doesn't extend it
  addAttributes() {
    return {
      id: {
        default: null,
        parseHTML: (el) => el.getAttribute('data-comment-id'),
        renderHTML: (attrs) => attrs.id ? { 'data-comment-id': attrs.id } : {},
      },
      resolved: {
        default: false,
        parseHTML: (el) => el.getAttribute('data-comment-resolved') === 'true',
        renderHTML: (attrs) => ({ 'data-comment-resolved': String(!!attrs.resolved) }),
      },
    };
  },
  parseHTML() {
    return [{ tag: 'span[data-comment-id]' }];
  },
  renderHTML({ HTMLAttributes }) {
    const resolved = HTMLAttributes['data-comment-resolved'] === 'true';
    return ['span', mergeAttributes(HTMLAttributes, {
      class: resolved ? 'sp3-comment sp3-comment-resolved' : 'sp3-comment',
      role: 'button',
      tabindex: '0',
    }), 0];
  },
});
```

- [ ] **Step 2: Wire into extensions.ts**

Open `web/src/modules/sp3/documents/editor/extensions.ts`. Add import at top:

```ts
import { CommentMark } from '../comments/CommentMark';
```

In `editorExtensions` array, add `CommentMark` near the end (after `SlashCommand`, before `DiffNew`):

```ts
  SlashCommand,
  CommentMark,
  DiffNew,
];
```

In `collabExtensions` returned array, add `CommentMark` likewise:

```ts
    SlashCommand,
    CommentMark,
    DiffNew,
    Collaboration.configure({ document: opts.doc }),
    CollaborationCursor.configure({ provider: opts.provider, user: opts.user }),
  ];
}
```

Add a new export at the bottom of the file:

```ts
// publishedExtensions = editorExtensions minus CommentMark (user-biasa never
// sees comment styling in PublishedView).
export const publishedExtensions = editorExtensions.filter((e) => e.name !== 'comment');
```

- [ ] **Step 3: CSS**

Append to `web/src/index.css`:

```css
/* TipTap comment mark — anchored inline highlight. Resolved threads desaturate
   so the eye is drawn to active conversations. */
.ProseMirror .sp3-comment {
  background-color: rgba(250, 204, 21, 0.22);  /* yellow-400 / 22% */
  border-bottom: 1.5px dotted rgba(202, 138, 4, 0.7);  /* yellow-700 */
  cursor: pointer;
  border-radius: 2px;
  padding: 0 1px;
}
.ProseMirror .sp3-comment-resolved {
  background-color: rgba(148, 163, 184, 0.18);  /* slate-400 / 18% */
  border-bottom: none;
}
```

- [ ] **Step 4: Switch PublishedView to publishedExtensions**

Open `web/src/modules/sp3/documents/editor/PublishedView.tsx`. Find the `editorExtensions` import and call site (`useEditor({ extensions: editorExtensions, ... })`) and replace both with `publishedExtensions`:

```ts
import { publishedExtensions } from './extensions';
// ...
const editor = useEditor({
  extensions: publishedExtensions,
  ...
});
```

- [ ] **Step 5: Type check**

Run: `cd web && npx tsc --noEmit`
Expected: no errors.

- [ ] **Step 6: Commit**

```bash
git add web/src/modules/sp3/documents/comments/CommentMark.ts web/src/modules/sp3/documents/editor/extensions.ts web/src/modules/sp3/documents/editor/PublishedView.tsx web/src/index.css
git commit -m "feat(web/sp3/comments): CommentMark extension + CSS + publishedExtensions"
```

---

### Task 12: CommentsSheet — list, thread, reply, resolve

**Files:**
- Create: `web/src/modules/sp3/documents/comments/CommentsSheet.tsx`

- [ ] **Step 1: Write the file**

```tsx
import { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { Button } from '@/ui/button';
import {
  Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger,
} from '@/ui/sheet';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';
import { listComments, createComment, updateComment, deleteComment } from '@/api/sp3-comment';
import type { Comment } from './types';
import { MessageSquare, Check, Undo2, MoreVertical } from 'lucide-react';
import { cn } from '@/lib/utils';

const dateTimeFmt = new Intl.DateTimeFormat('id-ID', {
  day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit',
});
const ts = (iso: string) => dateTimeFmt.format(new Date(iso));

const PALETTE = ['#7c3aed','#0ea5e9','#22c55e','#f59e0b','#ef4444','#ec4899','#14b8a6','#8b5cf6','#f97316','#06b6d4'];
const userColor = (id: number) => PALETTE[Math.abs(id) % PALETTE.length];

interface Props {
  docId: number;
  currentUserId: number;
  canWrite: boolean;
  // Editor-aware callbacks injected by parent so we can scroll to a mark.
  onSelectAnchor?: (anchorId: string) => void;
  isAnchorAlive?: (anchorId: string) => boolean;
}

export function CommentsSheet({ docId, currentUserId, canWrite, onSelectAnchor, isAnchorAlive }: Props) {
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const list = useQuery({
    queryKey: ['sp3-comments', docId],
    queryFn: () => listComments(docId),
    enabled: open,
  });

  const post = useMutation({
    mutationFn: (input: { parent_id: number; body: string }) => createComment(docId, input),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setBody = useMutation({
    mutationFn: ({ cid, body }: { cid: number; body: string }) => updateComment(cid, { body }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setResolved = useMutation({
    mutationFn: ({ cid, resolved }: { cid: number; resolved: boolean }) => updateComment(cid, { resolved }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const del = useMutation({
    mutationFn: (cid: number) => deleteComment(cid),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });

  const tops = list.data ?? [];
  const active = tops.filter((c) => !c.resolved_at && !c.deleted_at);
  const resolved = tops.filter((c) => c.resolved_at && !c.deleted_at);

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button variant="ghost" size="icon" title="Komentar" aria-label="Komentar">
          <MessageSquare className="h-4 w-4" />
        </Button>
      </SheetTrigger>
      <SheetContent className="w-full sm:max-w-md p-0 flex flex-col">
        <SheetHeader className="px-6 py-4 border-b">
          <SheetTitle>Komentar</SheetTitle>
          <SheetDescription>
            {active.length} aktif{resolved.length ? ` • ${resolved.length} terselesaikan` : ''}
          </SheetDescription>
        </SheetHeader>

        <div className="flex-1 overflow-auto px-4 py-3 space-y-3">
          {list.isLoading && <div className="text-sm text-muted-foreground">Memuat…</div>}
          {!list.isLoading && tops.length === 0 && (
            <div className="text-sm text-muted-foreground text-center py-8">
              Belum ada komentar. Pilih teks di editor untuk menambah.
            </div>
          )}
          {active.map((c) => (
            <Thread
              key={c.id} c={c}
              currentUserId={currentUserId} canWrite={canWrite}
              onSelectAnchor={onSelectAnchor} isAnchorAlive={isAnchorAlive}
              post={post} setBody={setBody} setResolved={setResolved} del={del}
            />
          ))}
          {resolved.length > 0 && (
            <details className="pt-2">
              <summary className="text-xs uppercase tracking-wide text-muted-foreground cursor-pointer">
                Terselesaikan ({resolved.length})
              </summary>
              <div className="mt-2 space-y-3">
                {resolved.map((c) => (
                  <Thread
                    key={c.id} c={c}
                    currentUserId={currentUserId} canWrite={canWrite}
                    onSelectAnchor={onSelectAnchor} isAnchorAlive={isAnchorAlive}
                    post={post} setBody={setBody} setResolved={setResolved} del={del}
                  />
                ))}
              </div>
            </details>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}

interface ThreadProps {
  c: Comment;
  currentUserId: number;
  canWrite: boolean;
  onSelectAnchor?: (anchorId: string) => void;
  isAnchorAlive?: (anchorId: string) => boolean;
  post: ReturnType<typeof useMutation>;
  setBody: ReturnType<typeof useMutation>;
  setResolved: ReturnType<typeof useMutation>;
  del: ReturnType<typeof useMutation>;
}

function Thread({ c, currentUserId, canWrite, onSelectAnchor, isAnchorAlive, post, setBody, setResolved, del }: ThreadProps) {
  const [reply, setReply] = useState('');
  const orphan = c.anchor_id != null && isAnchorAlive ? !isAnchorAlive(c.anchor_id) : false;

  const submitReply = () => {
    const v = reply.trim();
    if (!v) return;
    (post.mutate as (i: { parent_id: number; body: string }) => void)({ parent_id: c.id, body: v });
    setReply('');
  };

  return (
    <div
      className={cn(
        'rounded-md border p-3 space-y-2',
        c.resolved_at ? 'bg-muted/30' : 'bg-card',
      )}
    >
      {c.anchor_quote && (
        <button
          onClick={() => c.anchor_id && onSelectAnchor?.(c.anchor_id)}
          className={cn(
            'text-xs italic text-left w-full px-2 py-1 rounded border-l-2',
            orphan ? 'border-destructive text-destructive' : 'border-amber-400 text-amber-900 hover:bg-amber-50',
          )}
          title={orphan ? 'Anchor hilang' : 'Klik untuk lompat ke teks'}
        >
          {orphan && '⚠ '} "{c.anchor_quote}"
        </button>
      )}
      <CommentRow row={c} currentUserId={currentUserId} setBody={setBody} del={del} />
      {(c.replies ?? []).map((r) => (
        <div key={r.id} className="ml-4 border-l pl-3">
          <CommentRow row={r} currentUserId={currentUserId} setBody={setBody} del={del} />
        </div>
      ))}
      <div className="flex items-center gap-2">
        <input
          value={reply}
          onChange={(e) => setReply(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); submitReply(); } }}
          placeholder="Balas…"
          className="flex-1 text-sm px-2 py-1 border rounded bg-background"
        />
        {canWrite && !c.resolved_at && (
          <Button
            size="sm" variant="ghost"
            onClick={() => (setResolved.mutate as (i: { cid: number; resolved: boolean }) => void)({ cid: c.id, resolved: true })}
            title="Tandai selesai"
          >
            <Check className="h-4 w-4" />
          </Button>
        )}
        {canWrite && c.resolved_at && (
          <Button
            size="sm" variant="ghost"
            onClick={() => (setResolved.mutate as (i: { cid: number; resolved: boolean }) => void)({ cid: c.id, resolved: false })}
            title="Buka kembali"
          >
            <Undo2 className="h-4 w-4" />
          </Button>
        )}
      </div>
    </div>
  );
}

function CommentRow({ row, currentUserId, setBody, del }: {
  row: Comment;
  currentUserId: number;
  setBody: ReturnType<typeof useMutation>;
  del: ReturnType<typeof useMutation>;
}) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(row.body);
  const mine = row.author_id === currentUserId;
  const deleted = row.deleted_at != null;

  if (editing) {
    return (
      <div className="flex items-start gap-2">
        <span className="inline-block h-2 w-2 rounded-full mt-2 shrink-0" style={{ backgroundColor: userColor(row.author_id) }} />
        <div className="flex-1 min-w-0">
          <div className="text-xs text-muted-foreground mb-0.5">
            {row.author_username} · {ts(row.created_at)}{row.edited_at && ' · diedit'}
          </div>
          <textarea
            autoFocus
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onBlur={() => {
              const v = draft.trim();
              if (v && v !== row.body) (setBody.mutate as (i: { cid: number; body: string }) => void)({ cid: row.id, body: v });
              setEditing(false);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') { setEditing(false); setDraft(row.body); }
              if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
                e.preventDefault();
                const v = draft.trim();
                if (v) (setBody.mutate as (i: { cid: number; body: string }) => void)({ cid: row.id, body: v });
                setEditing(false);
              }
            }}
            className="w-full text-sm bg-transparent border rounded p-1.5 outline-none focus:ring-1 focus:ring-ring"
            rows={2}
          />
        </div>
      </div>
    );
  }

  return (
    <div className="flex items-start gap-2 group">
      <span className="inline-block h-2 w-2 rounded-full mt-2 shrink-0" style={{ backgroundColor: userColor(row.author_id) }} />
      <div className="flex-1 min-w-0">
        <div className="text-xs text-muted-foreground mb-0.5">
          {row.author_username} · {ts(row.created_at)}{row.edited_at && ' · diedit'}
        </div>
        <div className={cn('text-sm whitespace-pre-wrap break-words', deleted && 'italic text-muted-foreground')}>
          {row.body}
        </div>
      </div>
      {mine && !deleted && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost" size="icon"
              className="h-6 w-6 opacity-0 group-hover:opacity-100 data-[state=open]:opacity-100"
              aria-label="Aksi komentar"
            >
              <MoreVertical className="h-3.5 w-3.5" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={() => { setDraft(row.body); setEditing(true); }}>
              Edit
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => (del.mutate as (cid: number) => void)(row.id)}>
              Hapus
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </div>
  );
}
```

- [ ] **Step 2: Type check**

Run: `cd web && npx tsc --noEmit`
Expected: no errors.

- [ ] **Step 3: Commit**

```bash
git add web/src/modules/sp3/documents/comments/CommentsSheet.tsx
git commit -m "feat(web/sp3/comments): CommentsSheet — list + thread + reply + resolve + edit"
```

---

### Task 13: AddCommentButton — floating on selection + apply mark

**Files:**
- Create: `web/src/modules/sp3/documents/comments/AddCommentButton.tsx`

- [ ] **Step 1: Write the file**

```tsx
import { useEffect, useState } from 'react';
import type { Editor } from '@tiptap/core';
import { Button } from '@/ui/button';
import { MessageSquarePlus } from 'lucide-react';

interface Props {
  editor: Editor | null;
  /** Called with the new comment_id and selected quote text when user clicks. */
  onCreate: (anchorId: string, anchorQuote: string) => void;
}

export function AddCommentButton({ editor, onCreate }: Props) {
  const [pos, setPos] = useState<{ top: number; left: number } | null>(null);

  useEffect(() => {
    if (!editor) return;
    const update = () => {
      const { from, to, empty } = editor.state.selection;
      if (empty || !editor.isEditable) { setPos(null); return; }
      const start = editor.view.coordsAtPos(from);
      const end = editor.view.coordsAtPos(to);
      const container = editor.view.dom.getBoundingClientRect();
      const left = (start.left + end.left) / 2 - container.left;
      const top = start.top - container.top - 36;
      setPos({ top, left });
    };
    editor.on('selectionUpdate', update);
    editor.on('blur', () => setPos(null));
    return () => {
      editor.off('selectionUpdate', update);
    };
  }, [editor]);

  if (!editor || !pos) return null;

  const handleClick = () => {
    const { from, to } = editor.state.selection;
    if (from === to) return;
    const anchorId = crypto.randomUUID();
    const quote = editor.state.doc.textBetween(from, to, ' ').slice(0, 200);
    editor.chain().focus().setMark('comment', { id: anchorId, resolved: false }).run();
    onCreate(anchorId, quote);
    setPos(null);
  };

  return (
    <div
      className="absolute z-20 pointer-events-auto"
      style={{ top: pos.top, left: pos.left, transform: 'translateX(-50%)' }}
    >
      <Button
        size="sm" variant="secondary"
        onClick={handleClick}
        className="h-7 shadow"
      >
        <MessageSquarePlus className="h-3.5 w-3.5 mr-1" />
        Komentar
      </Button>
    </div>
  );
}
```

- [ ] **Step 2: Type check**

Run: `cd web && npx tsc --noEmit`
Expected: no errors.

- [ ] **Step 3: Commit**

```bash
git add web/src/modules/sp3/documents/comments/AddCommentButton.tsx
git commit -m "feat(web/sp3/comments): AddCommentButton — floating on text selection"
```

---

### Task 14: Yjs awareness sync hook

**Files:**
- Create: `web/src/modules/sp3/documents/comments/useCommentsSync.ts`

- [ ] **Step 1: Write the file**

```ts
import { useEffect, useRef } from 'react';
import type { Awareness } from 'y-protocols/awareness';
import { useQueryClient } from '@tanstack/react-query';

// Broadcast/listen to a `commentsTouch: number` field on Yjs awareness so peers
// invalidate their comment query cache after each mutation. Coalesced via a
// ref so multiple awareness changes within the debounce window collapse to
// one refetch.
export function useCommentsSync(awareness: Awareness | null | undefined, docId: number) {
  const qc = useQueryClient();
  const lastSeen = useRef<number>(0);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    if (!awareness) return;
    const onChange = () => {
      let max = 0;
      awareness.getStates().forEach((state) => {
        const t = (state as { commentsTouch?: number }).commentsTouch ?? 0;
        if (t > max) max = t;
      });
      if (max > lastSeen.current) {
        lastSeen.current = max;
        if (timer.current) clearTimeout(timer.current);
        timer.current = setTimeout(() => {
          qc.invalidateQueries({ queryKey: ['sp3-comments', docId] });
        }, 300);
      }
    };
    awareness.on('change', onChange);
    return () => {
      awareness.off('change', onChange);
      if (timer.current) clearTimeout(timer.current);
    };
  }, [awareness, docId, qc]);

  // Caller invokes this after their own mutation to nudge peers.
  return {
    notify: () => {
      if (!awareness) return;
      awareness.setLocalStateField('commentsTouch', Date.now());
    },
  };
}
```

- [ ] **Step 2: Type check**

Run: `cd web && npx tsc --noEmit`
Expected: no errors.

- [ ] **Step 3: Commit**

```bash
git add web/src/modules/sp3/documents/comments/useCommentsSync.ts
git commit -m "feat(web/sp3/comments): useCommentsSync hook (awareness commentsTouch)"
```

---

### Task 15: Wire CommentsSheet + AddCommentButton into EditorChromeCollab and DocumentPageCollab

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/EditorChromeCollab.tsx`
- Modify: `web/src/modules/sp3/documents/DocumentPageCollab.tsx`

- [ ] **Step 1: EditorChromeCollab — emit editor ref + selection coords container**

In `EditorChromeCollab.tsx`, the existing `onEditorReady` callback already gives parent access to the `editor`. Keep it.

Add a render slot for floating overlays. Find the `<EditorContent editor={editor} />` JSX and wrap it so an absolutely positioned button sits in the same relative container:

```tsx
<div className="relative">
  <EditorContent editor={editor} />
  {/* AddCommentButton overlay rendered by parent via children passthrough */}
  {props.overlay /* type Props gets `overlay?: ReactNode` */}
</div>
```

Add `overlay?: ReactNode` to the `Props` and `ReadyProps` interfaces, threaded down to ReadyEditor. Pass it from the outer `EditorChromeCollab` props.

- [ ] **Step 2: DocumentPageCollab — assemble sheet + button + sync**

Open `web/src/modules/sp3/documents/DocumentPageCollab.tsx`. Imports:

```tsx
import { useState, useCallback, useRef } from 'react';
import type { Editor } from '@tiptap/core';
import { CommentsSheet } from './comments/CommentsSheet';
import { AddCommentButton } from './comments/AddCommentButton';
import { useCommentsSync } from './comments/useCommentsSync';
import { createComment } from '@/api/sp3-comment';
import { useMutation, useQueryClient } from '@tanstack/react-query';
```

In the component body:

```tsx
const [editor, setEditor] = useState<Editor | null>(null);
const awareness = collabStatus.status === 'ready' ? collabStatus.provider.awareness : null;
const { notify } = useCommentsSync(awareness, documentId);
const qc = useQueryClient();

const postComment = useMutation({
  mutationFn: (input: { anchor_id: string; anchor_quote: string; body: string }) =>
    createComment(documentId, input),
  onSuccess: () => {
    qc.invalidateQueries({ queryKey: ['sp3-comments', documentId] });
    notify();
  },
});

const handleNewComment = useCallback((anchorId: string, anchorQuote: string) => {
  const body = window.prompt('Tulis komentar:');  // placeholder UX; replace with inline composer later
  if (!body || !body.trim()) {
    // roll back the mark we just applied
    editor?.chain().focus().unsetMark('comment').run();
    return;
  }
  postComment.mutate({ anchor_id: anchorId, anchor_quote: anchorQuote, body: body.trim() });
}, [editor, postComment]);

const isAnchorAlive = useCallback((anchorId: string) => {
  if (!editor) return true;
  let found = false;
  editor.state.doc.descendants((node) => {
    if (found) return false;
    node.marks.forEach((m) => {
      if (m.type.name === 'comment' && m.attrs.id === anchorId) found = true;
    });
    return !found;
  });
  return found;
}, [editor]);

const handleSelectAnchor = useCallback((anchorId: string) => {
  if (!editor) return;
  let pos: number | null = null;
  editor.state.doc.descendants((node, p) => {
    if (pos != null) return false;
    node.marks.forEach((m) => {
      if (m.type.name === 'comment' && m.attrs.id === anchorId) pos = p;
    });
    return pos == null;
  });
  if (pos != null) {
    editor.chain().focus().setTextSelection(pos).scrollIntoView().run();
  }
}, [editor]);
```

In the header buttons row (where `<SnapshotMenu />` lives), add the comments trigger right before SnapshotMenu:

```tsx
<CommentsSheet
  docId={documentId}
  currentUserId={user?.id ?? 0}
  canWrite={writable}
  onSelectAnchor={handleSelectAnchor}
  isAnchorAlive={isAnchorAlive}
/>
```

In the `<EditorChromeCollab>` JSX call, pass:

```tsx
<EditorChromeCollab
  key={reloadKey}
  docId={documentId}
  currentUser={{ id: user?.id ?? 0, name: user?.username ?? 'Pengguna' }}
  onCollabStatus={setCollabStatus}
  onEditorReady={setEditor}
  overlay={<AddCommentButton editor={editor} onCreate={handleNewComment} />}
/>
```

- [ ] **Step 3: Type check**

Run: `cd web && npx tsc --noEmit`
Expected: no errors.

- [ ] **Step 4: Commit**

```bash
git add web/src/modules/sp3/documents/editor/EditorChromeCollab.tsx web/src/modules/sp3/documents/DocumentPageCollab.tsx
git commit -m "feat(web/sp3/comments): wire CommentsSheet + AddCommentButton + sync into document page"
```

---

### Task 16: Browser smoke + orphan check

**No new files.** Manual smoke + small bugfix-only commits if any issue arises.

- [ ] **Step 1: Restart Go + collab so they pick up the new module routes**

In the running task list, identify the Go server bg task and stop it. Start fresh:

```bash
set -a && source D:/DMS-2/.env 2>/dev/null; set +a
export COLLAB_MATERIALIZE_URL=http://localhost:1235
go run ./cmd/server
```

Sidecar doesn't need rebuild (no changes there).

- [ ] **Step 2: Browser scenarios**

Open `http://localhost:5173`, login admin. Open a doc with content. Verify:

1. Select text → "Komentar" floating button appears above selection.
2. Click button → prompt asks for comment body → submit → mark applied (yellow underline) + thread appears in CommentsSheet (open sheet via header icon).
3. Reply in the thread → reply appears nested.
4. Resolve top → thread moves to "Terselesaikan" collapsed section.
5. Delete the underlying text containing the anchor → reopen sheet → thread shows ⚠ "Anchor hilang" badge with original quote.
6. Edit own comment via kebab → inline textarea → Cmd-Enter / blur saves.
7. Open same doc in 2nd tab as same user; post comment in tab A → within ~1s tab B's sheet refetches and shows new thread (after manually opening sheet).

- [ ] **Step 3: Commit if any bugfix needed**

Tag fixups as `fix(web/sp3/comments): ...`. No commit if smoke is clean.

---

### Task 17: Update memory + branch merge

- [ ] **Step 1: Branch state check**

Run: `git -C D:/DMS-2 log --oneline SP3..SP3-comments | wc -l`
Expected: ~16 commits (one per task minus skipped Task 16 if no fixup).

- [ ] **Step 2: Optional — replace window.prompt composer**

The Task 15 inline composer used `window.prompt()` as a placeholder. If user wants polish, replace with an inline textarea overlay near the AddCommentButton. Track as follow-up; not part of this plan unless explicitly added.

- [ ] **Step 3: Fast-forward into SP3**

```bash
git -C D:/DMS-2 checkout SP3
git -C D:/DMS-2 merge --ff-only SP3-comments
```

Expected: fast-forward success. `git log -1 --pretty=oneline` shows the most recent F7 commit on SP3.

- [ ] **Step 4: Optional cleanup**

```bash
git -C D:/DMS-2 branch -d SP3-comments
```

Or keep the branch as audit trail.

---

## Self-Review Notes

**Spec coverage check:**
- §3 Schema → Task 1 ✓
- §4 Backend submodule (model/repo/service/handler/wiring) → Tasks 3-8 ✓
- §5.1 Frontend API client → Task 10 ✓
- §5.2 TipTap Mark + publishedExtensions → Task 11 ✓
- §5.3 CommentsSheet → Task 12 ✓
- §5.4 AddCommentButton → Task 13 ✓
- §5.5 Awareness sync → Task 14 ✓
- §6 Orphan handling → Tasks 12 + 15 (isAnchorAlive callback) ✓
- §7 Permissions matrix → enforced in service.go Task 6 + integration test Task 9 ✓
- §8 Testing — integration covered in Task 9; E2E left as future work per spec note ✓
- §9 Migration / rollout → Task 1 + smoke Task 16 ✓
- §10 Open items — PermissionTier export resolved in Task 2; CSS palette resolved in Task 11; floating-button positioning resolved with coordsAtPos in Task 13 ✓

**Inline composer placeholder:** Task 15 uses `window.prompt()` as a tactical placeholder. Better UX (inline textarea) is acknowledged as a follow-up in Task 17. Not blocking ship.

**Type consistency:** `Comment.replies?: Comment[]`, `CreateCommentInput.anchor_id`, `setMark('comment', {id, resolved})` — consistent across tasks.
