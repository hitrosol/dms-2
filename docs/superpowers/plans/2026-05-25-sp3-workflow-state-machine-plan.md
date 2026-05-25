# SP3 Workflow State Machine + Visibility Gate — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship F8 (state machine) + F9 (role-gated transitions) + F10 (biasa user visibility gate) as a bundled feature. Drafts go through `draft → in_review → pending_approval → approved → archived` with per-transition role gates. User biasa only sees approved versions; revisions are invisible until re-approved.

**Architecture:** State machine module (`workflow.go`) + transition REST endpoint (`POST /transition`, `GET /transitions`) + biasa-filtered list query. Each transition creates a snapshot (existing `kind='transition'` infrastructure). Editor locked at Hocuspocus protocol level via `decideMode` for approved/archived states. Frontend status badge + action buttons + lock banner.

**Tech Stack:** Go (chi router, pgx, existing modulekit pattern), React 18 + TanStack Query, shadcn/ui (Dialog), Tailwind, Playwright E2E.

**Spec reference:** `docs/superpowers/specs/2026-05-25-sp3-workflow-state-machine-design.md`

**Branch target:** `SP3-workflow` (sub-branch dari `SP3`) → fast-forward ke `SP3`.

---

## File Structure

**New backend:**
```
internal/modules/sp3/document/
  ├── workflow.go              ← state machine: ValidTransitions, CanTransition, AllowedTransitionsForRole
  └── workflow_test.go         ← unit tests
internal/modules/sp3/migrations/
  ├── 0006_workflow_transition.up.sql
  └── 0006_workflow_transition.down.sql
```

**Modified backend:**
- `internal/modules/sp3/document/model.go` — add `TransitionNote *string` to Snapshot + SnapshotSummary
- `internal/modules/sp3/document/repository.go` — add `UpdateStatus(tx, docID, expectedFrom, newStatus) error`; add `ListForViewerKind(ctx, wid, viewerKind, callerUserID) ([]Document, error)` (biasa adds EXISTS approved filter); add `HasApprovedSnapshot(ctx, docID) bool`; extend snapshot create to accept TransitionNote
- `internal/modules/sp3/document/service.go` — add `TransitionDoc(ctx, docID, callerUserID, to, note) (*TransitionResult, error)`; add `AvailableTransitions(ctx, docID, callerUserID) (*AvailableTransitions, error)`; helper `effectiveViewerKind(roles) string` (`"biasa"` vs `"working"`)
- `internal/modules/sp3/document/service_int_test.go` — add tests for transitions + visibility + revision cycle
- `internal/modules/sp3/document/handler.go` — register `POST /transition`, `GET /transitions`; biasa-gate on `/load` (403) and on `listForWorkspace` (filter via viewer kind)
- `internal/modules/sp3/document/collab_authz.go` — return `""` (denied) for editor mode when status ∈ {approved, archived}; viewer still allowed for live read
- `cmd/seed-e2e/main.go` — add `e2e_reviewer` + `e2e_approver` users + workspace role assignments; transition seed E2E document through to `approved` so biasa list isn't empty

**New frontend:**
```
web/src/modules/sp3/documents/workflow/
  ├── WorkflowStatusBadge.tsx          ← presentational
  ├── WorkflowActions.tsx              ← fetches /transitions, renders buttons
  ├── TransitionDialog.tsx             ← confirm + note textarea
  ├── WorkflowLockBanner.tsx           ← approved/archived banner
  ├── PublishedVersionPreview.tsx      ← view latest approved snapshot
  ├── useWorkflowTransitions.ts        ← React Query hook
  └── types.ts                         ← DocumentStatus union + helpers
```

**Modified frontend:**
- `web/src/api/sp3-document.ts` — add `postTransition(docID, to, note)`, `fetchTransitions(docID)`
- `web/src/modules/sp3/documents/DocumentPageCollab.tsx` — wire status badge + actions + lock banner; force editor `editable: false` when locked
- `web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx` — add status badge per row (working viewer); hide entire status for biasa
- `web/src/modules/sp3/documents/DocumentList.tsx` — same as above

**New E2E:**
- `web/tests/sp3-document-workflow.spec.ts` — 6 scenarios

**No backend test infra changes; no frontend unit tests (consistent with prior phases).**

---

## Pre-flight

- [ ] **Step 0.1: Sub-branch dari SP3**

```bash
git checkout SP3
git pull --ff-only 2>/dev/null || true
git checkout -b SP3-workflow
```

Expected: branch `SP3-workflow` aktif, head match SP3 (`7caba73` atau lebih baru).

- [ ] **Step 0.2: Pastikan stack up**

```bash
docker compose up -d postgres collab
```

Expected: containers running.

- [ ] **Step 0.3: Verify migrations applied baseline**

```bash
set -a && source .env && set +a
go run ./cmd/migrate up
```

Expected: "no pending migrations" atau success applying latest. The 0001-0005 migrations should already be present.

---

## Task 1: Schema migration — add `transition_note` column

**Files:**
- Create: `internal/modules/sp3/migrations/0006_workflow_transition.up.sql`
- Create: `internal/modules/sp3/migrations/0006_workflow_transition.down.sql`

- [ ] **Step 1.1: Write the migration up**

Create `internal/modules/sp3/migrations/0006_workflow_transition.up.sql`:

```sql
BEGIN;

ALTER TABLE sp3_document_snapshot
  ADD COLUMN transition_note TEXT;

-- Ensure (document_id, workflow_status) is indexed for the F10 biasa filter:
-- WHERE EXISTS (SELECT 1 FROM sp3_document_snapshot s
--               WHERE s.document_id = d.id AND s.workflow_status = 'approved')
-- Index already exists from 0004_collab.up.sql per spec; CREATE IF NOT EXISTS as safety.
CREATE INDEX IF NOT EXISTS idx_sp3_document_snapshot_doc_status
  ON sp3_document_snapshot(document_id, workflow_status);

COMMIT;
```

- [ ] **Step 1.2: Write the migration down**

Create `internal/modules/sp3/migrations/0006_workflow_transition.down.sql`:

```sql
BEGIN;

DROP INDEX IF EXISTS idx_sp3_document_snapshot_doc_status;
ALTER TABLE sp3_document_snapshot DROP COLUMN IF EXISTS transition_note;

COMMIT;
```

- [ ] **Step 1.3: Run migration**

```bash
set -a && source .env && set +a
go run ./cmd/migrate up
```

Expected: applies 0006, no errors. Verify with:

```bash
psql "$DATABASE_URL" -c "\d sp3_document_snapshot" | grep transition_note
```

Expected: `transition_note | text |` row shown.

- [ ] **Step 1.4: Commit**

```bash
git add internal/modules/sp3/migrations/0006_workflow_transition.up.sql \
        internal/modules/sp3/migrations/0006_workflow_transition.down.sql
git commit -m "feat(sp3/workflow): migration 0006 — add transition_note column + index"
```

---

## Task 2: State machine module + unit tests

**Files:**
- Create: `internal/modules/sp3/document/workflow.go`
- Create: `internal/modules/sp3/document/workflow_test.go`

- [ ] **Step 2.1: Write workflow.go**

```go
package document

// Transition describes a legal state-machine edge. Plain data — no behavior.
type Transition struct {
	From         string
	To           string
	RequiredRole string // Caller must have this role OR admin_sp3.
	Label        string // UI button label.
}

// ValidTransitions maps a current status to the set of legal outgoing transitions.
// Each entry encodes both the target state and the role required to trigger it.
//
// admin_sp3 is always allowed (handled in hasRole).
var ValidTransitions = map[string][]Transition{
	"draft": {
		{From: "draft", To: "in_review", RequiredRole: "drafter", Label: "Kirim ke Review"},
	},
	"in_review": {
		{From: "in_review", To: "draft", RequiredRole: "reviewer", Label: "Kembalikan ke Draft"},
		{From: "in_review", To: "pending_approval", RequiredRole: "reviewer", Label: "Setujui Review"},
	},
	"pending_approval": {
		{From: "pending_approval", To: "in_review", RequiredRole: "approver", Label: "Kembalikan ke Review"},
		{From: "pending_approval", To: "approved", RequiredRole: "approver", Label: "Setujui Final"},
	},
	"approved": {
		{From: "approved", To: "draft", RequiredRole: "drafter", Label: "Revisi (Siklus Baru)"},
		{From: "approved", To: "archived", RequiredRole: "admin_sp3", Label: "Arsipkan"},
	},
	"archived": {
		{From: "archived", To: "draft", RequiredRole: "admin_sp3", Label: "Buka Kembali"},
	},
}

// hasRole returns true if callerRoles contains either the wanted role or admin_sp3.
func hasRole(callerRoles []string, want string) bool {
	for _, r := range callerRoles {
		if r == want || r == "admin_sp3" {
			return true
		}
	}
	return false
}

// CanTransition validates a proposed (from → to) move against the caller's roles.
// Returns true iff the transition is in ValidTransitions[from] and the caller's
// roles satisfy its RequiredRole.
func CanTransition(from, to string, callerRoles []string) bool {
	for _, t := range ValidTransitions[from] {
		if t.To == to && hasRole(callerRoles, t.RequiredRole) {
			return true
		}
	}
	return false
}

// AllowedTransitionsForRole returns the subset of ValidTransitions[from] that the
// caller's roles can trigger. Empty slice if none.
func AllowedTransitionsForRole(from string, callerRoles []string) []Transition {
	out := []Transition{}
	for _, t := range ValidTransitions[from] {
		if hasRole(callerRoles, t.RequiredRole) {
			out = append(out, t)
		}
	}
	return out
}
```

- [ ] **Step 2.2: Write workflow_test.go**

```go
package document

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCanTransition(t *testing.T) {
	cases := []struct {
		name        string
		from        string
		to          string
		roles       []string
		want        bool
	}{
		// Happy paths
		{"drafter sends to review", "draft", "in_review", []string{"drafter"}, true},
		{"reviewer approves review", "in_review", "pending_approval", []string{"reviewer"}, true},
		{"reviewer returns to draft", "in_review", "draft", []string{"reviewer"}, true},
		{"approver returns to review", "pending_approval", "in_review", []string{"approver"}, true},
		{"approver final-approves", "pending_approval", "approved", []string{"approver"}, true},
		{"drafter starts revision", "approved", "draft", []string{"drafter"}, true},
		{"admin archives approved", "approved", "archived", []string{"admin_sp3"}, true},
		{"admin reopens archived", "archived", "draft", []string{"admin_sp3"}, true},

		// admin_sp3 superpowers
		{"admin sends to review", "draft", "in_review", []string{"admin_sp3"}, true},
		{"admin approves final", "pending_approval", "approved", []string{"admin_sp3"}, true},
		{"admin archives draft - INVALID transition even for admin", "draft", "archived", []string{"admin_sp3"}, false},

		// Role gate violations
		{"drafter cannot approve review", "in_review", "pending_approval", []string{"drafter"}, false},
		{"reviewer cannot final-approve", "pending_approval", "approved", []string{"reviewer"}, false},
		{"approver cannot start revision", "approved", "draft", []string{"approver"}, false},
		{"user cannot transition anything", "draft", "in_review", []string{"user"}, false},
		{"empty roles", "draft", "in_review", []string{}, false},

		// Invalid from→to
		{"draft to approved skipping states", "draft", "approved", []string{"admin_sp3"}, false},
		{"approved to in_review", "approved", "in_review", []string{"admin_sp3"}, false},
		{"archived to approved", "archived", "approved", []string{"admin_sp3"}, false},

		// Multi-role: any matching role allows
		{"user+drafter combined", "draft", "in_review", []string{"user", "drafter"}, true},
		{"reviewer+approver combined sends to review", "in_review", "pending_approval", []string{"reviewer", "approver"}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CanTransition(tc.from, tc.to, tc.roles)
			require.Equal(t, tc.want, got, "from=%s to=%s roles=%v", tc.from, tc.to, tc.roles)
		})
	}
}

func TestAllowedTransitionsForRole(t *testing.T) {
	// admin_sp3 in 'in_review' should see both available transitions
	got := AllowedTransitionsForRole("in_review", []string{"admin_sp3"})
	require.Len(t, got, 2)

	// drafter in 'in_review' has no actions (drafter cannot review)
	got = AllowedTransitionsForRole("in_review", []string{"drafter"})
	require.Len(t, got, 0)

	// reviewer in 'draft' has no actions (reviewer cannot start review)
	got = AllowedTransitionsForRole("draft", []string{"reviewer"})
	require.Len(t, got, 0)

	// drafter in 'draft' has exactly one action
	got = AllowedTransitionsForRole("draft", []string{"drafter"})
	require.Len(t, got, 1)
	require.Equal(t, "in_review", got[0].To)

	// approver in 'pending_approval' has two
	got = AllowedTransitionsForRole("pending_approval", []string{"approver"})
	require.Len(t, got, 2)

	// admin in 'approved' has two (revisi + archive)
	got = AllowedTransitionsForRole("approved", []string{"admin_sp3"})
	require.Len(t, got, 2)

	// user in any state has zero
	for _, status := range []string{"draft", "in_review", "pending_approval", "approved", "archived"} {
		got = AllowedTransitionsForRole(status, []string{"user"})
		require.Len(t, got, 0, "user should have no actions in %s", status)
	}
}
```

- [ ] **Step 2.3: Run tests**

```bash
cd /d/DMS-2
go test ./internal/modules/sp3/document/ -run "TestCanTransition|TestAllowedTransitionsForRole" -v
```

Expected: all tests pass.

- [ ] **Step 2.4: Commit**

```bash
git add internal/modules/sp3/document/workflow.go \
        internal/modules/sp3/document/workflow_test.go
git commit -m "feat(sp3/workflow): state machine module + unit tests"
```

---

## Task 3: Repository — UpdateStatus + viewer-kind list + HasApprovedSnapshot

**Files:**
- Modify: `internal/modules/sp3/document/repository.go`
- Modify: `internal/modules/sp3/document/model.go`

- [ ] **Step 3.1: Add TransitionNote to Snapshot model**

Edit `internal/modules/sp3/document/model.go`. Find the `Snapshot` struct (around line 47). After `LastUpdateID`, add:

```go
	TransitionNote *string `json:"transition_note,omitempty"`
```

Find the `SnapshotSummary` struct (around line 70). After `Label`, add:

```go
	TransitionNote *string `json:"transition_note,omitempty"`
```

- [ ] **Step 3.2: Extend CreateSnapshotInput in repository.go**

Read `internal/modules/sp3/document/repository.go` around line 340 to find the snapshot create struct. Add `TransitionNote *string` field, and update the INSERT SQL to include `transition_note` column.

Locate the existing block (around line 348):

```go
type createSnapshotInput struct {
	DocumentID     int64
	TakenBy        int64
	Kind           string
	Label          *string
	WorkflowStatus string
	YjsState       []byte
	ContentJSON    []byte
	LastUpdateID   *int64
}
```

Add field:

```go
type createSnapshotInput struct {
	DocumentID     int64
	TakenBy        int64
	Kind           string
	Label          *string
	WorkflowStatus string
	YjsState       []byte
	ContentJSON    []byte
	LastUpdateID   *int64
	TransitionNote *string
}
```

Find the corresponding INSERT statement. Currently it looks something like:

```go
INSERT INTO sp3_document_snapshot
    (document_id, taken_by, kind, label, workflow_status,
     yjs_state, content_json, last_update_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, taken_at, kind::text, label,
          workflow_status::text, yjs_state, content_json, last_update_id
```

Change to (add transition_note column + binding + return):

```go
INSERT INTO sp3_document_snapshot
    (document_id, taken_by, kind, label, workflow_status,
     yjs_state, content_json, last_update_id, transition_note)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, taken_at, kind::text, label,
          workflow_status::text, yjs_state, content_json, last_update_id, transition_note
```

And update the Exec args + Scan args to include `in.TransitionNote` (after `in.LastUpdateID`) and `&s.TransitionNote` (after `&s.LastUpdateID`).

Also update the GET snapshot queries to include `transition_note` column. Find any `SELECT id, taken_by, taken_at, kind::text, label, workflow_status::text, yjs_state, content_json, last_update_id FROM sp3_document_snapshot` and append `, transition_note` to the column list and `&s.TransitionNote` to corresponding Scan.

For the lighter list query (SnapshotSummary, around line 452 `SELECT s.id, s.taken_by, ..., s.workflow_status::text, contributors_jsonb`), append `s.transition_note` to columns and scan into `&s.TransitionNote` (insert before `&contribJSON`).

- [ ] **Step 3.3: Add UpdateStatus method to repository.go**

Append at the end of `repository.go`:

```go
// UpdateStatus changes the doc's status, but ONLY if its current status matches
// expectedFrom. Used for optimistic concurrency on workflow transitions — if
// two callers race to transition the same doc, the second one fails (0 rows).
//
// Returns true if the update applied, false if no rows matched (caller should
// reload and retry or surface a 409).
func (r *Repository) UpdateStatus(ctx context.Context, tx pgx.Tx, docID int64, expectedFrom, newStatus string) (bool, error) {
	tag, err := tx.Exec(ctx,
		`UPDATE sp3_document SET status = $1, updated_at = NOW() WHERE id = $2 AND status = $3`,
		newStatus, docID, expectedFrom)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
```

Verify that `pgx.Tx` import + `context` import are present (they are from earlier usage).

- [ ] **Step 3.4: Add HasApprovedSnapshot method**

Append:

```go
// HasApprovedSnapshot returns true if the document has at least one snapshot
// with workflow_status='approved'. Used by the biasa-user visibility filter
// (workspace doc list + /load gate).
func (r *Repository) HasApprovedSnapshot(ctx context.Context, docID int64) (bool, error) {
	var has bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(
		   SELECT 1 FROM sp3_document_snapshot
		   WHERE document_id = $1 AND workflow_status = 'approved'
		 )`, docID).Scan(&has)
	return has, err
}
```

- [ ] **Step 3.5: Add viewer-kind list query**

Find the existing `ListByWorkspace` method (around line 240). It has a signature like `func (r *Repository) ListByWorkspace(ctx context.Context, workspaceID int64) ([]Document, error)`.

Add a new method (do NOT modify the existing one — Service decides which to call):

```go
// ListByWorkspaceForBiasa is like ListByWorkspace but filters out documents
// that have never had an approved snapshot. Used when caller's only role is
// 'user' (no working privileges).
func (r *Repository) ListByWorkspaceForBiasa(ctx context.Context, workspaceID int64) ([]Document, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, workspace_id, title, type::text, document_number, status::text,
		       yjs_state_cache, yjs_cache_update_id, active_editor_count,
		       created_at, created_by, updated_at, updated_by
		  FROM sp3_document d
		 WHERE d.workspace_id = $1
		   AND EXISTS (
		     SELECT 1 FROM sp3_document_snapshot s
		     WHERE s.document_id = d.id AND s.workflow_status = 'approved'
		   )
		 ORDER BY title ASC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	docs := []Document{}
	for rows.Next() {
		var doc Document
		if err := rows.Scan(
			&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Type,
			&doc.DocumentNumber, &doc.Status, &doc.YjsStateCache, &doc.YjsCacheUpdateID,
			&doc.ActiveEditorCount,
			&doc.CreatedAt, &doc.CreatedBy, &doc.UpdatedAt, &doc.UpdatedBy,
		); err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	return docs, rows.Err()
}
```

(The exact column list should match `ListByWorkspace` — copy from the existing method to ensure all columns + Scan args align. If `ListByWorkspace` selects fewer or different columns, mirror it.)

- [ ] **Step 3.6: Verify build**

```bash
cd /d/DMS-2
go build ./internal/modules/sp3/document/
```

Expected: clean.

- [ ] **Step 3.7: Commit**

```bash
git add internal/modules/sp3/document/repository.go \
        internal/modules/sp3/document/model.go
git commit -m "feat(sp3/workflow): repository — UpdateStatus + biasa list + HasApprovedSnapshot + TransitionNote"
```

---

## Task 4: Service — TransitionDoc + AvailableTransitions + integration tests

**Files:**
- Modify: `internal/modules/sp3/document/service.go`
- Modify: `internal/modules/sp3/document/service_int_test.go`

- [ ] **Step 4.1: Add response types + helpers in service.go**

Edit `internal/modules/sp3/document/service.go`. Near other type definitions (top of file after imports), add:

```go
// TransitionResult is the payload returned after a successful transition.
type TransitionResult struct {
	Document *Document `json:"document"`
	Snapshot *Snapshot `json:"snapshot"`
}

// AvailableTransitions describes which transitions the caller may trigger from
// the current state.
type AvailableTransitions struct {
	CurrentStatus string       `json:"current_status"`
	Available     []Transition `json:"available"`
}

// effectiveViewerKind classifies a workspace-member's roles for visibility
// purposes. Returns "biasa" iff the only role is "user" (i.e., the user is
// strictly read-only and only sees approved snapshots). Anything else
// (drafter, reviewer, approver, admin_sp3) — including in combination with
// "user" — returns "working".
func effectiveViewerKind(roles []string) string {
	hasWorking := false
	for _, r := range roles {
		if r != "user" {
			hasWorking = true
			break
		}
	}
	if hasWorking {
		return "working"
	}
	return "biasa"
}
```

Also add error sentinel for conflict if not already present:

```go
var ErrTransitionConflict = errors.New("document: status changed concurrently")
```

(Place near the existing `ErrForbidden` etc. block.)

- [ ] **Step 4.2: Add TransitionDoc service method**

Append to `service.go`:

```go
// TransitionDoc moves a document from its current status to `to`, atomically:
//  1. Validates caller's workspace roles allow the transition.
//  2. Begins a DB transaction.
//  3. Materializes current Yjs state to a snapshot with workflow_status=to.
//  4. UPDATEs sp3_document.status = to WHERE status = currentStatus (optimistic
//     concurrency); rolls back to ErrTransitionConflict if 0 rows.
//  5. Commits and returns the updated doc + snapshot.
//
// `note` is optional (empty string = no note). Audit logging is best-effort and
// does not roll back the transition if it fails.
func (s *Service) TransitionDoc(ctx context.Context, workspaceID, docID, callerUserID int64, to, note string) (*TransitionResult, error) {
	// Load doc.
	doc, err := s.repo.GetByID(ctx, docID)
	if err != nil {
		return nil, err
	}
	if doc.WorkspaceID != workspaceID {
		return nil, ErrNotFound
	}

	// Resolve caller's roles.
	resolved, err := s.roles.ResolveUserRoles(ctx, workspaceID, callerUserID)
	if err != nil {
		return nil, err
	}
	if !CanTransition(doc.Status, to, resolved.Roles) {
		return nil, ErrForbidden
	}

	// Note bounds (defensive — handler should validate too).
	if len(note) > 2000 {
		return nil, fmt.Errorf("%w: transition note too long", ErrInvalidInput)
	}

	// Materialize current state for the snapshot.
	chunks, lastUpdateID, err := s.repo.LoadYjsChunks(ctx, docID)
	if err != nil {
		return nil, err
	}
	mat, err := s.codec.Materialize(ctx, docID, chunks)
	if err != nil {
		return nil, err
	}

	// Run within transaction so status update + snapshot are atomic.
	tx, err := s.repo.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var notePtr *string
	if note != "" {
		notePtr = &note
	}

	snap, err := s.repo.createSnapshotInTx(ctx, tx, createSnapshotInput{
		DocumentID:     docID,
		TakenBy:        callerUserID,
		Kind:           "transition",
		Label:          nil,
		WorkflowStatus: to,
		YjsState:       mat.MergedState,
		ContentJSON:    mat.ContentJSON,
		LastUpdateID:   lastUpdateID,
		TransitionNote: notePtr,
	})
	if err != nil {
		return nil, err
	}

	ok, err := s.repo.UpdateStatus(ctx, tx, docID, doc.Status, to)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrTransitionConflict
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	// Refresh doc with new status. (We could just mutate doc.Status here, but
	// re-fetching gets updated_at and any trigger-derived fields fresh.)
	doc, err = s.repo.GetByID(ctx, docID)
	if err != nil {
		return nil, err
	}

	return &TransitionResult{Document: doc, Snapshot: snap}, nil
}
```

Note: `createSnapshotInTx` may need to be added to repository.go if there's currently no transaction-accepting variant. If the existing `createSnapshot` takes ctx + input only (no tx), add a sibling method:

```go
// createSnapshotInTx is createSnapshot but uses the provided transaction.
// Used by TransitionDoc so the snapshot + status update commit atomically.
func (r *Repository) createSnapshotInTx(ctx context.Context, tx pgx.Tx, in createSnapshotInput) (*Snapshot, error) {
	var s Snapshot
	err := tx.QueryRow(ctx,
		`INSERT INTO sp3_document_snapshot
		    (document_id, taken_by, kind, label, workflow_status,
		     yjs_state, content_json, last_update_id, transition_note)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 RETURNING id, taken_at, kind::text, label,
		           workflow_status::text, yjs_state, content_json, last_update_id, transition_note`,
		in.DocumentID, in.TakenBy, in.Kind, in.Label, in.WorkflowStatus,
		in.YjsState, in.ContentJSON, in.LastUpdateID, in.TransitionNote,
	).Scan(&s.ID, &s.TakenAt, &s.Kind, &s.Label,
		&s.WorkflowStatus, &s.YjsState, &s.ContentJSON, &s.LastUpdateID, &s.TransitionNote)
	if err != nil {
		return nil, err
	}
	s.DocumentID = in.DocumentID
	s.TakenBy = in.TakenBy
	return &s, nil
}
```

Add this to repository.go alongside the existing createSnapshot method. Adjust the existing `createSnapshot` (non-tx) to call `createSnapshotInTx` via a freshly-acquired transaction OR leave both as separate impls — the simpler approach is leaving them parallel for now.

`LoadYjsChunks` should already exist (used by snapshot service path). If named differently, mirror what `Service.CreateSnapshot` calls.

- [ ] **Step 4.3: Add AvailableTransitions service method**

Append:

```go
// AvailableTransitions returns the legal next transitions for the caller given
// the document's current status and the caller's workspace roles. Returns an
// empty Available slice if the caller has no actions (e.g., biasa user, or
// drafter on an in_review doc).
func (s *Service) AvailableTransitions(ctx context.Context, workspaceID, docID, callerUserID int64) (*AvailableTransitions, error) {
	doc, err := s.repo.GetByID(ctx, docID)
	if err != nil {
		return nil, err
	}
	if doc.WorkspaceID != workspaceID {
		return nil, ErrNotFound
	}

	resolved, err := s.roles.ResolveUserRoles(ctx, workspaceID, callerUserID)
	if err != nil {
		return nil, err
	}
	if len(resolved.Roles) == 0 {
		return nil, ErrForbidden
	}

	return &AvailableTransitions{
		CurrentStatus: doc.Status,
		Available:     AllowedTransitionsForRole(doc.Status, resolved.Roles),
	}, nil
}
```

- [ ] **Step 4.4: Add visibility helpers to the Service surface**

Append:

```go
// EffectiveViewerKind exposes the viewerKind classifier for handler use.
func (s *Service) EffectiveViewerKind(ctx context.Context, workspaceID, callerUserID int64) (string, error) {
	resolved, err := s.roles.ResolveUserRoles(ctx, workspaceID, callerUserID)
	if err != nil {
		return "", err
	}
	if len(resolved.Roles) == 0 {
		return "", ErrForbidden
	}
	return effectiveViewerKind(resolved.Roles), nil
}

// ListForWorkspaceByViewer dispatches to ListByWorkspace or ListByWorkspaceForBiasa
// based on the caller's effective viewer kind.
func (s *Service) ListForWorkspaceByViewer(ctx context.Context, workspaceID, callerUserID int64) ([]Document, error) {
	kind, err := s.EffectiveViewerKind(ctx, workspaceID, callerUserID)
	if err != nil {
		return nil, err
	}
	if kind == "biasa" {
		return s.repo.ListByWorkspaceForBiasa(ctx, workspaceID)
	}
	return s.repo.ListByWorkspace(ctx, workspaceID)
}
```

- [ ] **Step 4.5: Build**

```bash
cd /d/DMS-2
go build ./internal/modules/sp3/document/
```

Expected: clean. Fix any compile errors from method-name mismatches (LoadYjsChunks etc.) by inspecting existing snapshot create path in Service and mirroring its calls.

- [ ] **Step 4.6: Write integration tests**

Edit `internal/modules/sp3/document/service_int_test.go`. Add at the bottom (or in a new section):

```go
// --- Workflow transition tests ---

func TestService_TransitionDoc_HappyPath(t *testing.T) {
	ctx, svc, _, wsID, drafterUID, reviewerUID, approverUID, _ := setupWorkflowTest(t)
	defer teardown()

	docID := mustCreateDoc(t, ctx, svc, wsID, drafterUID, "Test SOP", "sop")

	// draft → in_review (drafter)
	res, err := svc.TransitionDoc(ctx, wsID, docID, drafterUID, "in_review", "Mohon review")
	require.NoError(t, err)
	require.Equal(t, "in_review", res.Document.Status)
	require.Equal(t, "in_review", res.Snapshot.WorkflowStatus)
	require.Equal(t, "transition", res.Snapshot.Kind)
	require.NotNil(t, res.Snapshot.TransitionNote)
	require.Equal(t, "Mohon review", *res.Snapshot.TransitionNote)

	// in_review → pending_approval (reviewer)
	res, err = svc.TransitionDoc(ctx, wsID, docID, reviewerUID, "pending_approval", "")
	require.NoError(t, err)
	require.Equal(t, "pending_approval", res.Document.Status)
	require.Nil(t, res.Snapshot.TransitionNote)

	// pending_approval → approved (approver)
	res, err = svc.TransitionDoc(ctx, wsID, docID, approverUID, "approved", "Disetujui")
	require.NoError(t, err)
	require.Equal(t, "approved", res.Document.Status)
}

func TestService_TransitionDoc_ForbiddenForRole(t *testing.T) {
	ctx, svc, _, wsID, drafterUID, _, _, _ := setupWorkflowTest(t)
	defer teardown()

	docID := mustCreateDoc(t, ctx, svc, wsID, drafterUID, "Test", "sop")
	// drafter cannot approve final from pending_approval (or from anything else)
	_, err := svc.TransitionDoc(ctx, wsID, docID, drafterUID, "pending_approval", "")
	require.ErrorIs(t, err, ErrForbidden)
}

func TestService_TransitionDoc_InvalidFromTo(t *testing.T) {
	ctx, svc, _, wsID, _, _, _, adminUID := setupWorkflowTest(t)
	defer teardown()

	docID := mustCreateDoc(t, ctx, svc, wsID, adminUID, "Test", "sop")
	// admin cannot skip from draft directly to approved
	_, err := svc.TransitionDoc(ctx, wsID, docID, adminUID, "approved", "")
	require.ErrorIs(t, err, ErrForbidden) // CanTransition returns false → ErrForbidden
}

func TestService_TransitionDoc_ApprovedToDraft_StartsNewCycle(t *testing.T) {
	ctx, svc, _, wsID, drafterUID, reviewerUID, approverUID, _ := setupWorkflowTest(t)
	defer teardown()

	docID := mustCreateDoc(t, ctx, svc, wsID, drafterUID, "Test", "sop")

	// Drive doc to approved.
	_, err := svc.TransitionDoc(ctx, wsID, docID, drafterUID, "in_review", "")
	require.NoError(t, err)
	_, err = svc.TransitionDoc(ctx, wsID, docID, reviewerUID, "pending_approval", "")
	require.NoError(t, err)
	_, err = svc.TransitionDoc(ctx, wsID, docID, approverUID, "approved", "")
	require.NoError(t, err)

	// Latest published should now exist.
	pub, err := svc.GetPublished(ctx, docID)
	require.NoError(t, err)
	require.Equal(t, "approved", pub.WorkflowStatus)
	v1ID := pub.ID

	// Revisi: approved → draft (drafter).
	_, err = svc.TransitionDoc(ctx, wsID, docID, drafterUID, "draft", "Mau revisi")
	require.NoError(t, err)

	// Doc is now in 'draft' but the v1 approved snapshot still exists and is
	// still returned by GetPublished.
	pub, err = svc.GetPublished(ctx, docID)
	require.NoError(t, err)
	require.Equal(t, v1ID, pub.ID, "GetPublished should still return v1 during revision")

	// Drive new cycle through to approved again.
	_, err = svc.TransitionDoc(ctx, wsID, docID, drafterUID, "in_review", "")
	require.NoError(t, err)
	_, err = svc.TransitionDoc(ctx, wsID, docID, reviewerUID, "pending_approval", "")
	require.NoError(t, err)
	_, err = svc.TransitionDoc(ctx, wsID, docID, approverUID, "approved", "")
	require.NoError(t, err)

	// GetPublished now returns v2.
	pub, err = svc.GetPublished(ctx, docID)
	require.NoError(t, err)
	require.NotEqual(t, v1ID, pub.ID, "GetPublished should now return v2 (newer approved snapshot)")
}

func TestService_TransitionDoc_ConcurrentRace(t *testing.T) {
	ctx, svc, repo, wsID, drafterUID, _, _, _ := setupWorkflowTest(t)
	defer teardown()

	docID := mustCreateDoc(t, ctx, svc, wsID, drafterUID, "Test", "sop")

	// Simulate race: someone else moves the doc to in_review out-of-band first.
	tx, err := repo.db.Begin(ctx)
	require.NoError(t, err)
	ok, err := repo.UpdateStatus(ctx, tx, docID, "draft", "in_review")
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, tx.Commit(ctx))

	// Now caller (still expecting draft) tries to transition. Should fail.
	_, err = svc.TransitionDoc(ctx, wsID, docID, drafterUID, "in_review", "")
	require.ErrorIs(t, err, ErrTransitionConflict)
}

func TestService_ListForWorkspaceByViewer_BiasaFiltersToApprovedOnly(t *testing.T) {
	ctx, svc, _, wsID, drafterUID, reviewerUID, approverUID, biasaUID := setupWorkflowTest(t)
	defer teardown()

	// Create one doc that stays in draft, and one we'll drive to approved.
	draftID := mustCreateDoc(t, ctx, svc, wsID, drafterUID, "Draft Only", "sop")
	approvedID := mustCreateDoc(t, ctx, svc, wsID, drafterUID, "Will Approve", "sop")
	_, _ = svc.TransitionDoc(ctx, wsID, approvedID, drafterUID, "in_review", "")
	_, _ = svc.TransitionDoc(ctx, wsID, approvedID, reviewerUID, "pending_approval", "")
	_, _ = svc.TransitionDoc(ctx, wsID, approvedID, approverUID, "approved", "")

	// Drafter sees both.
	listD, err := svc.ListForWorkspaceByViewer(ctx, wsID, drafterUID)
	require.NoError(t, err)
	require.Len(t, listD, 2)

	// Biasa user sees only the approved one.
	listB, err := svc.ListForWorkspaceByViewer(ctx, wsID, biasaUID)
	require.NoError(t, err)
	require.Len(t, listB, 1)
	require.Equal(t, approvedID, listB[0].ID)
	_ = draftID
}

func TestService_AvailableTransitions(t *testing.T) {
	ctx, svc, _, wsID, drafterUID, _, _, _ := setupWorkflowTest(t)
	defer teardown()

	docID := mustCreateDoc(t, ctx, svc, wsID, drafterUID, "Test", "sop")
	av, err := svc.AvailableTransitions(ctx, wsID, docID, drafterUID)
	require.NoError(t, err)
	require.Equal(t, "draft", av.CurrentStatus)
	require.Len(t, av.Available, 1)
	require.Equal(t, "in_review", av.Available[0].To)
}
```

Setup helpers — add near the top of the test file or in a sibling file `workflow_int_setup_test.go` if cleaner:

```go
// setupWorkflowTest provisions:
//   - a workspace
//   - 4 users with respective workspace roles:
//     drafter, reviewer, approver, biasa (user role only), admin
//
// Returns ctx, svc, repo, wsID, drafterUID, reviewerUID, approverUID, biasaUID.
//
// Uses the existing test container infrastructure (look at existing
// service_int_test.go setup for the pattern — `setupServiceTest` or similar).
func setupWorkflowTest(t *testing.T) (context.Context, *Service, *Repository, int64, int64, int64, int64, int64) {
	// Adapt to existing patterns: existing tests in this file likely have a
	// helper for service + workspace + user provisioning. Compose with role
	// assignments for the 4 needed roles + admin.
	// ... (implementer fills in based on existing setup helper pattern)
	t.Helper()
	// PLACEHOLDER — implementer MUST use existing setup pattern from this file.
	// See existing TestService_GetPublished_HidesUnapprovedDoc for reference.
	panic("setupWorkflowTest must be adapted to existing service_int_test.go pattern")
}

func mustCreateDoc(t *testing.T, ctx context.Context, svc *Service, wsID, creatorUID int64, title, typ string) int64 {
	t.Helper()
	doc, err := svc.Create(ctx, wsID, creatorUID, CreateInput{Title: title, Type: typ})
	require.NoError(t, err)
	return doc.ID
}
```

**IMPORTANT:** the `setupWorkflowTest` helper IS a placeholder. The implementer MUST replace the panic with a real implementation that follows the existing test setup pattern in `service_int_test.go`. Read that file before implementing this step.

- [ ] **Step 4.7: Run integration tests**

```bash
cd /d/DMS-2
go test ./internal/modules/sp3/document/ -run "TestService_(TransitionDoc|ListForWorkspaceByViewer|AvailableTransitions)" -v
```

Expected: all pass. If `setupWorkflowTest` placeholder panics, implementer must complete it first.

- [ ] **Step 4.8: Commit**

```bash
git add internal/modules/sp3/document/service.go \
        internal/modules/sp3/document/repository.go \
        internal/modules/sp3/document/service_int_test.go
git commit -m "feat(sp3/workflow): service — TransitionDoc + AvailableTransitions + biasa viewer routing + integration tests"
```

---

## Task 5: Handler — POST /transition, GET /transitions, biasa gate on /load + listForWorkspace

**Files:**
- Modify: `internal/modules/sp3/document/handler.go`

- [ ] **Step 5.1: Register routes**

Edit `handler.go`. Find `MountDocumentRoutes`. After the existing routes (around the `/restore/{sid}` line), add:

```go
	r.Post("/transition", h.transition)
	r.Get("/transitions", h.listTransitions)
```

- [ ] **Step 5.2: Add handler methods**

Append to `handler.go`:

```go
type transitionInput struct {
	To   string `json:"to"   validate:"required,oneof=draft in_review pending_approval approved archived"`
	Note string `json:"note" validate:"omitempty,max=2000"`
}

func (h *Handler) transition(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, err := auth.UserIDFromContext(ctx)
	if err != nil {
		apierror.Write(w, r, apierror.Unauthorized("login required"))
		return
	}
	wid, err := idParam(r, "wid")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}
	did, err := idParam(r, "did")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid document id"))
		return
	}

	var in transitionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid body"))
		return
	}

	res, err := h.svc.TransitionDoc(ctx, wid, did, userID, in.To, in.Note)
	switch {
	case errors.Is(err, ErrTransitionConflict):
		apierror.Write(w, r, apierror.Conflict("status berubah, mohon refresh"))
		return
	case err != nil:
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, res)
}

func (h *Handler) listTransitions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, err := auth.UserIDFromContext(ctx)
	if err != nil {
		apierror.Write(w, r, apierror.Unauthorized("login required"))
		return
	}
	wid, err := idParam(r, "wid")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}
	did, err := idParam(r, "did")
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid document id"))
		return
	}

	av, err := h.svc.AvailableTransitions(ctx, wid, did, userID)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeOK(w, http.StatusOK, av)
}
```

(Imports already present from existing handlers: `auth`, `apierror`, `json`, etc.)

If `apierror.Conflict` doesn't exist, use `apierror.Write(w, r, apierror.New(http.StatusConflict, "conflict", "status berubah, mohon refresh"))` or similar. Check `internal/shared/apierror/` for available helpers.

- [ ] **Step 5.3: Biasa gate on /load**

Find the existing `load` handler. At the top after `userID` + `did` extraction, add:

```go
	// Biasa user has no live editor access — route them to /published instead.
	wid, _ := idParam(r, "wid")
	kind, err := h.svc.EffectiveViewerKind(ctx, wid, userID)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	if kind == "biasa" {
		apierror.Write(w, r, apierror.Forbidden("biasa user must use /published endpoint"))
		return
	}
```

(If the existing handler already extracts `wid`, reuse it. Place the check before the live-state retrieval.)

- [ ] **Step 5.4: Biasa filter on listForWorkspace**

Find the existing `listForWorkspace` handler. Replace its current call to `h.svc.ListByWorkspace(ctx, wid)` with `h.svc.ListForWorkspaceByViewer(ctx, wid, userID)`.

If the handler doesn't yet extract `userID`, add the standard pattern at the top:

```go
	ctx := r.Context()
	userID, err := auth.UserIDFromContext(ctx)
	if err != nil {
		apierror.Write(w, r, apierror.Unauthorized("login required"))
		return
	}
```

- [ ] **Step 5.5: Build + smoke**

```bash
cd /d/DMS-2
go build ./...
```

Expected: clean.

- [ ] **Step 5.6: Commit**

```bash
git add internal/modules/sp3/document/handler.go
git commit -m "feat(sp3/workflow): handler — POST /transition + GET /transitions + biasa gate"
```

---

## Task 6: Hocuspocus collab_authz — viewer mode for approved/archived

**Files:**
- Modify: `internal/modules/sp3/document/collab_authz.go`

- [ ] **Step 6.1: Extend PermissionTier to accept doc status**

Currently `PermissionTier(roles []string) string` only checks roles. We need it to also know the doc status. Two options: change signature (breaking — touches callers) OR add a sibling function.

Add a sibling function. Append to `collab_authz.go`:

```go
// PermissionTierForStatus combines role-based tier with status-based lock.
// When the document is approved or archived, no caller — even drafter or
// admin_sp3 — gets editor mode at the protocol level. Viewer mode is still
// granted to roles that have it; biasa is still denied.
func PermissionTierForStatus(roles []string, status string) string {
	base := PermissionTier(roles)
	if base == "" {
		return ""
	}
	if status == "approved" || status == "archived" {
		// Downgrade writer to viewer; viewer stays viewer.
		if base == "writer" {
			return "viewer"
		}
	}
	return base
}
```

- [ ] **Step 6.2: Find existing PermissionTier callers and switch them to the new function**

```bash
grep -rn "PermissionTier(" /d/DMS-2/internal/modules/sp3/document/ | grep -v _test.go
```

Expect 1-2 call sites (likely in collab_handler.go or similar). For each call site, the caller has access to doc.Status (the WS handler loads the doc) — change the call from `PermissionTier(roles)` to `PermissionTierForStatus(roles, doc.Status)`.

- [ ] **Step 6.3: Build**

```bash
cd /d/DMS-2
go build ./internal/modules/sp3/document/
```

Expected: clean.

- [ ] **Step 6.4: Add unit test for the new function**

Append to a `collab_authz_test.go` (file already exists per `Glob` earlier):

```go
func TestPermissionTierForStatus(t *testing.T) {
	cases := []struct {
		roles  []string
		status string
		want   string
	}{
		{[]string{"drafter"}, "draft", "writer"},
		{[]string{"drafter"}, "in_review", "writer"},
		{[]string{"drafter"}, "pending_approval", "writer"},
		{[]string{"drafter"}, "approved", "viewer"},
		{[]string{"drafter"}, "archived", "viewer"},
		{[]string{"admin_sp3"}, "approved", "viewer"},
		{[]string{"reviewer"}, "approved", "viewer"},
		{[]string{"reviewer"}, "draft", "viewer"},
		{[]string{"user"}, "approved", ""}, // denied regardless of status
		{[]string{"user"}, "draft", ""},
	}
	for _, tc := range cases {
		got := PermissionTierForStatus(tc.roles, tc.status)
		if got != tc.want {
			t.Errorf("roles=%v status=%s: got %q want %q", tc.roles, tc.status, got, tc.want)
		}
	}
}
```

- [ ] **Step 6.5: Run tests**

```bash
go test ./internal/modules/sp3/document/ -run "TestPermissionTierForStatus" -v
```

Expected: PASS.

- [ ] **Step 6.6: Commit**

```bash
git add internal/modules/sp3/document/collab_authz.go \
        internal/modules/sp3/document/collab_authz_test.go \
        internal/modules/sp3/document/collab_handler.go
git commit -m "feat(sp3/workflow): collab_authz — viewer mode forced for approved/archived"
```

(Only include `collab_handler.go` if that's where you flipped the caller; adjust to actual modified files.)

---

## Task 7: seed-e2e — provision reviewer + approver users + approved seed doc

**Files:**
- Modify: `cmd/seed-e2e/main.go`
- Modify: `web/tests/helpers/auth.ts`

- [ ] **Step 7.1: Add reviewer + approver users to seed**

Read `cmd/seed-e2e/main.go`. Find the existing `e2e_admin` + `e2e_biasa` user provisioning (likely a slice or sequence of upserts).

Add two more user upserts following the same pattern. Their plaintext password should match the existing convention (likely the same as biasa or admin — check existing test helpers).

After upserting, add workspace role assignments:
- `e2e_reviewer` → `reviewer` role in the e2e workspace
- `e2e_approver` → `approver` role in the e2e workspace

The existing seed already provisions `e2e_admin` with `drafter` (and maybe `admin_sp3`) role in the workspace — follow that pattern. If unsure about which SQL/repo call to use for role assignment, search for "WorkspaceRoleAssignment" or "InsertRole" in `internal/modules/sp3/workspace/repository.go` and use the corresponding service method.

Example shape (adapt to actual seed code):

```go
reviewerID := upsertUser(ctx, db, "e2e_reviewer", "Reviewer E2E", "reviewer@e2e.local", seedPassword)
approverID := upsertUser(ctx, db, "e2e_approver", "Approver E2E", "approver@e2e.local", seedPassword)

assignWorkspaceRole(ctx, db, workspaceID, "user", reviewerID, "reviewer")
assignWorkspaceRole(ctx, db, workspaceID, "user", approverID, "approver")
```

- [ ] **Step 7.2: Drive seed doc to 'approved' state**

After the existing document creation, add a sequence to transition the seed E2E doc from `draft` to `approved` so the biasa user has at least one visible doc on first run.

Approach: directly call `svc.TransitionDoc` 3 times in a row (drafter → reviewer → approver). Or for speed, raw SQL: update doc.status to 'approved' + manually insert one snapshot with workflow_status='approved'.

For seed simplicity, use raw SQL — faster than fully booting the service:

```go
// Seed an approved snapshot so biasa user has one visible doc on first run.
_, err = db.Exec(ctx, `
	INSERT INTO sp3_document_snapshot
	  (document_id, taken_by, kind, label, workflow_status, content_json, transition_note)
	VALUES ($1, $2, 'transition', NULL, 'approved', '{}'::jsonb, 'Seed approved version')
`, docID, adminID)
if err != nil { return err }

_, err = db.Exec(ctx, `UPDATE sp3_document SET status='approved' WHERE id=$1`, docID)
if err != nil { return err }
```

- [ ] **Step 7.3: Add helpers/auth.ts exports**

Edit `web/tests/helpers/auth.ts`. Add (mirror existing E2E_ADMIN / E2E_BIASA shape):

```ts
export const E2E_REVIEWER = { username: 'e2e_reviewer', password: '<seed password>' };
export const E2E_APPROVER = { username: 'e2e_approver', password: '<seed password>' };
```

(Use the same password as E2E_ADMIN. Confirm by `grep` for E2E_ADMIN.)

- [ ] **Step 7.4: Run seed**

```bash
cd /d/DMS-2
set -a && source .env && set +a
go run ./cmd/seed-e2e
```

Expected: 4 user upserts log lines (admin, biasa, reviewer, approver) + workspace + doc. Verify in DB:

```bash
psql "$DATABASE_URL" -c "SELECT username FROM core_user WHERE username LIKE 'e2e_%'"
```

Expected: 4 rows.

```bash
psql "$DATABASE_URL" -c "SELECT id, status FROM sp3_document WHERE title='E2E Document'"
```

Expected: status = `approved`.

- [ ] **Step 7.5: Commit**

```bash
git add cmd/seed-e2e/main.go web/tests/helpers/auth.ts
git commit -m "feat(seed-e2e): provision reviewer + approver users + approved seed doc"
```

---

## Task 8: Frontend API client + React Query hook

**Files:**
- Modify: `web/src/api/sp3-document.ts`
- Create: `web/src/modules/sp3/documents/workflow/types.ts`
- Create: `web/src/modules/sp3/documents/workflow/useWorkflowTransitions.ts`

- [ ] **Step 8.1: Add types.ts**

Create `web/src/modules/sp3/documents/workflow/types.ts`:

```ts
export type DocumentStatus = 'draft' | 'in_review' | 'pending_approval' | 'approved' | 'archived';

export interface WorkflowTransition {
  to: DocumentStatus;
  label: string;
}

export interface AvailableTransitions {
  current_status: DocumentStatus;
  available: WorkflowTransition[];
}

export interface TransitionResult {
  document: {
    id: number;
    status: DocumentStatus;
    title: string;
    // ... other Document fields the editor may need; can be loose `Record<string, unknown>` and types refined later
  };
  snapshot: {
    id: number;
    workflow_status: DocumentStatus;
    transition_note?: string | null;
  };
}

export const STATUS_LABELS: Record<DocumentStatus, string> = {
  draft: 'Draft',
  in_review: 'Review',
  pending_approval: 'Persetujuan',
  approved: 'Disetujui',
  archived: 'Diarsipkan',
};
```

- [ ] **Step 8.2: Add API methods**

Edit `web/src/api/sp3-document.ts`. Append:

```ts
import type { AvailableTransitions, TransitionResult, DocumentStatus } from '@/modules/sp3/documents/workflow/types';

export async function fetchTransitions(workspaceID: number, docID: number): Promise<AvailableTransitions> {
  const r = await fetch(`/sp3/workspaces/${workspaceID}/doc/${docID}/transitions`, {
    credentials: 'include',
  });
  if (!r.ok) throw new Error(`fetchTransitions failed: ${r.status}`);
  const body = await r.json();
  return body.data as AvailableTransitions;
}

export async function postTransition(workspaceID: number, docID: number, to: DocumentStatus, note: string): Promise<TransitionResult> {
  const r = await fetch(`/sp3/workspaces/${workspaceID}/doc/${docID}/transition`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ to, note }),
  });
  if (!r.ok) {
    const errBody = await r.json().catch(() => null);
    const msg = errBody?.error?.message ?? `transition failed: ${r.status}`;
    throw new Error(msg);
  }
  const body = await r.json();
  return body.data as TransitionResult;
}
```

(Adjust import alias `@/modules/sp3/...` to whatever the project uses — check existing imports in this file.)

- [ ] **Step 8.3: Add React Query hook**

Create `web/src/modules/sp3/documents/workflow/useWorkflowTransitions.ts`:

```ts
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { fetchTransitions, postTransition } from '@/api/sp3-document';
import type { DocumentStatus } from './types';

export function useWorkflowTransitions(workspaceID: number, docID: number) {
  return useQuery({
    queryKey: ['sp3-doc-transitions', workspaceID, docID],
    queryFn: () => fetchTransitions(workspaceID, docID),
    staleTime: 5_000,
  });
}

export function useTransitionMutation(workspaceID: number, docID: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { to: DocumentStatus; note: string }) =>
      postTransition(workspaceID, docID, vars.to, vars.note),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sp3-doc', docID] });
      qc.invalidateQueries({ queryKey: ['sp3-doc-transitions', workspaceID, docID] });
      qc.invalidateQueries({ queryKey: ['sp3-workspace-docs', workspaceID] });
    },
  });
}
```

- [ ] **Step 8.4: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean. If alias `@/` doesn't resolve, switch to relative imports.

- [ ] **Step 8.5: Commit**

```bash
git add web/src/api/sp3-document.ts \
        web/src/modules/sp3/documents/workflow/types.ts \
        web/src/modules/sp3/documents/workflow/useWorkflowTransitions.ts
git commit -m "feat(sp3/workflow): API client + React Query hooks"
```

---

## Task 9: Frontend — WorkflowStatusBadge + WorkflowLockBanner

**Files:**
- Create: `web/src/modules/sp3/documents/workflow/WorkflowStatusBadge.tsx`
- Create: `web/src/modules/sp3/documents/workflow/WorkflowLockBanner.tsx`

- [ ] **Step 9.1: Write WorkflowStatusBadge.tsx**

```tsx
import { STATUS_LABELS, type DocumentStatus } from './types';

const COLORS: Record<DocumentStatus, string> = {
  draft:            'bg-gray-100 text-gray-700 border-gray-200',
  in_review:        'bg-blue-100 text-blue-700 border-blue-200',
  pending_approval: 'bg-amber-100 text-amber-800 border-amber-200',
  approved:         'bg-green-100 text-green-700 border-green-200',
  archived:         'bg-slate-200 text-slate-600 border-slate-300',
};

interface Props {
  status: DocumentStatus;
  size?: 'sm' | 'md';
}

export function WorkflowStatusBadge({ status, size = 'md' }: Props) {
  const colorClass = COLORS[status];
  const sizeClass = size === 'sm'
    ? 'text-[10px] px-1.5 py-0.5'
    : 'text-xs px-2 py-0.5';
  return (
    <span
      className={`inline-flex items-center rounded-full border font-medium ${colorClass} ${sizeClass}`}
      title={STATUS_LABELS[status]}
    >
      {STATUS_LABELS[status]}
    </span>
  );
}
```

- [ ] **Step 9.2: Write WorkflowLockBanner.tsx**

```tsx
import { Lock, CheckCircle } from 'lucide-react';
import type { DocumentStatus } from './types';

interface Props {
  status: DocumentStatus;
}

export function WorkflowLockBanner({ status }: Props) {
  if (status === 'approved') {
    return (
      <div className="flex items-start gap-2 px-4 py-2 bg-green-50 border-b border-green-200 text-sm text-green-900">
        <CheckCircle className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          <strong>Disetujui</strong> · Versi terbaru ini sudah dipublish dan dapat dilihat user.
          Klik <em>Revisi</em> di header untuk memulai siklus baru.
        </div>
      </div>
    );
  }
  if (status === 'archived') {
    return (
      <div className="flex items-start gap-2 px-4 py-2 bg-slate-100 border-b border-slate-300 text-sm text-slate-700">
        <Lock className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          <strong>Diarsipkan</strong> · Dokumen ini tidak dapat diedit. Admin dapat memilih
          <em> Buka Kembali</em> di header.
        </div>
      </div>
    );
  }
  return null;
}
```

- [ ] **Step 9.3: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean.

- [ ] **Step 9.4: Commit**

```bash
git add web/src/modules/sp3/documents/workflow/WorkflowStatusBadge.tsx \
        web/src/modules/sp3/documents/workflow/WorkflowLockBanner.tsx
git commit -m "feat(sp3/workflow): WorkflowStatusBadge + WorkflowLockBanner components"
```

---

## Task 10: Frontend — WorkflowActions + TransitionDialog

**Files:**
- Create: `web/src/modules/sp3/documents/workflow/TransitionDialog.tsx`
- Create: `web/src/modules/sp3/documents/workflow/WorkflowActions.tsx`

- [ ] **Step 10.1: Write TransitionDialog.tsx**

```tsx
import { useState } from 'react';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { Textarea } from '@/components/ui/textarea';
import { useTransitionMutation } from './useWorkflowTransitions';
import { STATUS_LABELS, type DocumentStatus, type WorkflowTransition } from './types';
import { toast } from 'sonner';

interface Props {
  workspaceID: number;
  docID: number;
  currentStatus: DocumentStatus;
  transition: WorkflowTransition;
  open: boolean;
  onClose: () => void;
}

function transitionWarning(from: DocumentStatus, to: DocumentStatus): string | null {
  if (from === 'approved' && to === 'draft') {
    return 'Memulai siklus revisi baru. Versi yang dipublish saat ini akan tetap terlihat user biasa sampai revisi disetujui.';
  }
  if (from === 'approved' && to === 'archived') {
    return 'Setelah diarsipkan, dokumen tidak terlihat user biasa. Dapat dibuka kembali oleh admin.';
  }
  if (from === 'archived' && to === 'draft') {
    return 'Membuka dokumen yang diarsipkan untuk diedit kembali.';
  }
  return null;
}

export function TransitionDialog({ workspaceID, docID, currentStatus, transition, open, onClose }: Props) {
  const [note, setNote] = useState('');
  const mut = useTransitionMutation(workspaceID, docID);
  const warning = transitionWarning(currentStatus, transition.to);

  function handleConfirm() {
    mut.mutate(
      { to: transition.to, note },
      {
        onSuccess: () => {
          toast.success(`Status diubah ke "${STATUS_LABELS[transition.to]}"`);
          setNote('');
          onClose();
        },
        onError: (err: Error) => {
          toast.error(err.message);
        },
      },
    );
  }

  return (
    <Dialog open={open} onOpenChange={(o) => { if (!o) onClose(); }}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{transition.label}</DialogTitle>
        </DialogHeader>
        <div className="space-y-3">
          <div className="text-sm">
            Status: <strong>{STATUS_LABELS[currentStatus]}</strong> → <strong>{STATUS_LABELS[transition.to]}</strong>
          </div>
          {warning && (
            <div className="text-xs text-amber-900 bg-amber-50 border border-amber-200 rounded p-2">
              {warning}
            </div>
          )}
          <div className="space-y-1">
            <label className="text-xs font-medium text-muted-foreground">Catatan (opsional)</label>
            <Textarea
              value={note}
              onChange={(e) => setNote(e.target.value)}
              placeholder="Mis: mohon review section payroll"
              rows={3}
              maxLength={2000}
            />
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={mut.isPending}>Batal</Button>
          <Button onClick={handleConfirm} disabled={mut.isPending}>
            {mut.isPending ? 'Memproses…' : transition.label}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
```

(Import paths for shadcn `Dialog`, `Button`, `Textarea` may differ — check existing dialog/button imports in `web/src/modules/sp3/`. Adjust accordingly. If `sonner` toast is used elsewhere — confirm via `grep sonner web/src` — keep; else swap for whatever toast utility exists or fall back to `alert()`.)

- [ ] **Step 10.2: Write WorkflowActions.tsx**

```tsx
import { useState } from 'react';
import { Button } from '@/components/ui/button';
import { useWorkflowTransitions } from './useWorkflowTransitions';
import { TransitionDialog } from './TransitionDialog';
import type { DocumentStatus, WorkflowTransition } from './types';

interface Props {
  workspaceID: number;
  docID: number;
  currentStatus: DocumentStatus;
}

export function WorkflowActions({ workspaceID, docID, currentStatus }: Props) {
  const { data, isLoading } = useWorkflowTransitions(workspaceID, docID);
  const [openFor, setOpenFor] = useState<WorkflowTransition | null>(null);

  if (isLoading) return <div className="text-xs text-muted-foreground">Memuat aksi…</div>;
  if (!data || data.available.length === 0) return null;

  const primary = data.available.find((t) =>
    t.to === 'in_review' || t.to === 'pending_approval' || t.to === 'approved'
  );
  const others = data.available.filter((t) => t !== primary);

  return (
    <div className="flex items-center gap-1">
      {others.map((t) => (
        <Button
          key={t.to}
          variant="outline"
          size="sm"
          onClick={() => setOpenFor(t)}
        >
          {t.label}
        </Button>
      ))}
      {primary && (
        <Button
          variant="default"
          size="sm"
          onClick={() => setOpenFor(primary)}
        >
          {primary.label}
        </Button>
      )}
      {openFor && (
        <TransitionDialog
          workspaceID={workspaceID}
          docID={docID}
          currentStatus={currentStatus}
          transition={openFor}
          open={!!openFor}
          onClose={() => setOpenFor(null)}
        />
      )}
    </div>
  );
}
```

- [ ] **Step 10.3: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean.

- [ ] **Step 10.4: Commit**

```bash
git add web/src/modules/sp3/documents/workflow/TransitionDialog.tsx \
        web/src/modules/sp3/documents/workflow/WorkflowActions.tsx
git commit -m "feat(sp3/workflow): WorkflowActions + TransitionDialog"
```

---

## Task 11: Frontend — Integrate badge + actions + lock banner into DocumentPageCollab

**Files:**
- Modify: `web/src/modules/sp3/documents/DocumentPageCollab.tsx`

- [ ] **Step 11.1: Wire components into header**

Read current `DocumentPageCollab.tsx`. The component renders a doc with editor. We need to:
1. Show `WorkflowStatusBadge` next to title.
2. Show `WorkflowActions` next to badge (only for working viewers — the `/transitions` endpoint returns empty for biasa, so component renders nothing → safe to always include).
3. Show `WorkflowLockBanner` above editor for approved/archived states.
4. Force `editable: false` on editor when status ∈ {approved, archived}.

Add imports:
```tsx
import { WorkflowStatusBadge } from './workflow/WorkflowStatusBadge';
import { WorkflowActions } from './workflow/WorkflowActions';
import { WorkflowLockBanner } from './workflow/WorkflowLockBanner';
import type { DocumentStatus } from './workflow/types';
```

Find where the doc title is rendered in the header. Add badge + actions next to it:

```tsx
<div className="flex items-center gap-2">
  <h1>{doc.title}</h1>
  <WorkflowStatusBadge status={doc.status as DocumentStatus} />
  <WorkflowActions workspaceID={workspaceID} docID={docID} currentStatus={doc.status as DocumentStatus} />
</div>
```

Find where the editor container starts. Add LockBanner just above:

```tsx
<WorkflowLockBanner status={doc.status as DocumentStatus} />
{/* existing editor */}
```

Find where the editor is configured. The collaborative editor uses `useEditor` with `editable: ...` (or similar). Add a derived flag:

```tsx
const isStatusLocked = doc.status === 'approved' || doc.status === 'archived';
```

Pass this to the editor's editable: depending on the current code shape, you may need to add `editable: !isStatusLocked` to the `useEditor` options. If editable is already controlled by `mode === 'editor'`, AND the additional gate:

```tsx
editable: mode === 'editor' && !isStatusLocked,
```

- [ ] **Step 11.2: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean.

- [ ] **Step 11.3: Commit**

```bash
git add web/src/modules/sp3/documents/DocumentPageCollab.tsx
git commit -m "feat(sp3/workflow): wire status badge + actions + lock banner into DocumentPageCollab"
```

---

## Task 12: Frontend — Status badge in WorkspaceDocTree + DocumentList; visibility-aware fetching

**Files:**
- Modify: `web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx`
- Modify: `web/src/modules/sp3/documents/DocumentList.tsx`

- [ ] **Step 12.1: Add status badge to workspace doc tree rows**

Read `WorkspaceDocTree.tsx`. Find where each doc row is rendered. Add `WorkflowStatusBadge` next to title.

```tsx
import { WorkflowStatusBadge } from '../documents/workflow/WorkflowStatusBadge';
import type { DocumentStatus } from '../documents/workflow/types';

// In the row render:
<div className="flex items-center gap-2 ...">
  <span>{doc.title}</span>
  <WorkflowStatusBadge status={doc.status as DocumentStatus} size="sm" />
</div>
```

Backend already filters the list result for biasa users (Task 5 change). For biasa, the only docs in the list are approved-ever ones, so the badge they see is the document's current status (might be `draft` if revision is happening). Still useful — they understand "this doc has approved content visible to me, but is being revised". Acceptable Phase 1 disclosure.

If we want to *hide* the badge from biasa entirely (cleaner UX — don't expose internal cycle state), gate on viewer kind. Phase 1: leave badge visible for everyone; biasa sees their workflow-cycle visibility hint. Iterate later if confusing.

- [ ] **Step 12.2: Same for DocumentList.tsx**

Apply identical badge addition pattern.

- [ ] **Step 12.3: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean.

- [ ] **Step 12.4: Commit**

```bash
git add web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx \
        web/src/modules/sp3/documents/DocumentList.tsx
git commit -m "feat(sp3/workflow): show status badge in workspace doc tree + list"
```

---

## Task 13: E2E spec — full workflow scenarios

**Files:**
- Create: `web/tests/sp3-document-workflow.spec.ts`

**Why:** End-to-end coverage of the cycle with role switching, biasa visibility, and revision flow.

- [ ] **Step 13.1: Write spec**

```ts
import { expect, test, type Browser } from '@playwright/test';
import {
  E2E_ADMIN,
  E2E_BIASA,
  E2E_REVIEWER,
  E2E_APPROVER,
  fetchE2EDocumentId,
  fetchE2EWorkspaceId,
  loginAs,
} from './helpers/auth';

async function openDocAs(browser: Browser, creds: { username: string; password: string }) {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await loginAs(page, creds);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);
  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  return { ctx, page, wsId, docId };
}

test.describe('SP3 workflow state machine', () => {
  test('full cycle: drafter → reviewer → approver → biasa visibility → revisi → re-approve', async ({ browser }) => {
    // Seeded doc is in 'approved' state. Start by drafter clicking Revisi to get to draft.
    const { ctx: ctxAdmin, page: pageAdmin, docId } = await openDocAs(browser, E2E_ADMIN);

    // Locator helper: status badge text inside the doc page header.
    const badge = pageAdmin.locator('[data-diagram-id], header').first();
    // More robust: search for the badge by its known text content.
    async function statusOnPage(page = pageAdmin) {
      // Badge component renders one of the STATUS_LABELS texts.
      const labels = ['Draft', 'Review', 'Persetujuan', 'Disetujui', 'Diarsipkan'];
      for (const label of labels) {
        if (await page.getByText(label, { exact: true }).first().isVisible().catch(() => false)) return label;
      }
      return null;
    }

    // Verify seeded state is 'Disetujui' (approved).
    await expect(pageAdmin.getByText('Disetujui', { exact: true }).first()).toBeVisible({ timeout: 10_000 });

    // Click Revisi → confirm dialog → confirm.
    await pageAdmin.getByRole('button', { name: /Revisi/ }).first().click();
    // TransitionDialog shows; click the action button (label "Revisi (Siklus Baru)").
    await pageAdmin.getByRole('button', { name: /Revisi.*Siklus Baru/ }).last().click();
    await expect(pageAdmin.getByText('Draft', { exact: true }).first()).toBeVisible({ timeout: 10_000 });

    // Drafter sends to review.
    await pageAdmin.getByRole('button', { name: /Kirim ke Review/ }).first().click();
    await pageAdmin.getByRole('button', { name: /Kirim ke Review/ }).last().click(); // dialog confirm
    await expect(pageAdmin.getByText('Review', { exact: true }).first()).toBeVisible({ timeout: 10_000 });

    // Switch to reviewer.
    const { ctx: ctxRev, page: pageRev } = await openDocAs(browser, E2E_REVIEWER);
    await expect(pageRev.getByText('Review', { exact: true }).first()).toBeVisible({ timeout: 10_000 });
    await pageRev.getByRole('button', { name: /Setujui Review/ }).first().click();
    await pageRev.getByRole('button', { name: /Setujui Review/ }).last().click();
    await expect(pageRev.getByText('Persetujuan', { exact: true }).first()).toBeVisible({ timeout: 10_000 });

    // Switch to approver.
    const { ctx: ctxApp, page: pageApp } = await openDocAs(browser, E2E_APPROVER);
    await expect(pageApp.getByText('Persetujuan', { exact: true }).first()).toBeVisible({ timeout: 10_000 });
    await pageApp.getByRole('button', { name: /Setujui Final/ }).first().click();
    await pageApp.getByRole('button', { name: /Setujui Final/ }).last().click();
    await expect(pageApp.getByText('Disetujui', { exact: true }).first()).toBeVisible({ timeout: 10_000 });

    // Biasa sees doc list with at least the approved doc.
    const ctxBiasa = await browser.newContext();
    const pageBiasa = await ctxBiasa.newPage();
    await loginAs(pageBiasa, E2E_BIASA);
    const wsIdBiasa = await fetchE2EWorkspaceId(pageBiasa);
    await pageBiasa.goto(`/sp3/workspaces/${wsIdBiasa}`);
    // Workspace doc list shows the doc title.
    await expect(pageBiasa.getByText('E2E Document').first()).toBeVisible({ timeout: 10_000 });

    // Biasa can open doc → renders published view.
    await pageBiasa.goto(`/sp3/workspaces/${wsIdBiasa}/doc/${docId}`);
    // No Edit toolbar — workflow actions empty for biasa.
    await expect(pageBiasa.getByRole('button', { name: /Setujui|Kirim|Revisi|Arsipkan/ })).toHaveCount(0);

    await ctxAdmin.close();
    await ctxRev.close();
    await ctxApp.close();
    await ctxBiasa.close();
  });

  test('biasa user cannot transition or edit', async ({ browser }) => {
    const { ctx, page, wsId, docId } = await openDocAs(browser, E2E_BIASA);
    // No transition buttons visible.
    await expect(page.getByRole('button', { name: /Setujui|Kirim|Revisi|Arsipkan|Buka Kembali/ })).toHaveCount(0);
    // Verify /transitions API returns empty list (or 403 — both acceptable).
    const res = await page.request.get(`/sp3/workspaces/${wsId}/doc/${docId}/transitions`);
    if (res.ok()) {
      const body = await res.json();
      expect(body.data.available).toEqual([]);
    } else {
      expect([403, 404]).toContain(res.status());
    }
    await ctx.close();
  });
});
```

The spec is sketchy on robustness — drafter→review action buttons may need re-selection by exact name. The implementer should adapt selectors after first test run.

- [ ] **Step 13.2: Run spec**

Pre-req: rebuild embed + restart server with the latest backend changes.

```bash
cd /d/DMS-2
rm -rf internal/platform/httpserver/webdist/assets internal/platform/httpserver/webdist/index.html 2>/dev/null
cd web && npm run build && cd ..
cp -r web/dist/* internal/platform/httpserver/webdist/
# PowerShell kill stale :8080
# Restart go server in background with .env

cd /d/DMS-2/web
npx playwright test sp3-document-workflow --reporter=list
```

Expected: PASS. If selectors miss, debug and iterate.

- [ ] **Step 13.3: Commit**

```bash
git add web/tests/sp3-document-workflow.spec.ts
git commit -m "test(web/e2e): SP3 workflow full cycle scenarios"
```

---

## Task 14: README + final verification

**Files:**
- Modify: `README.md`

- [ ] **Step 14.1: Update README**

Add new section after existing SP3 features (Comments, Diagram embed, etc.):

```markdown
### Workflow state machine (F8/F9/F10)

- 5 states: `draft`, `in_review`, `pending_approval`, `approved`, `archived`.
- Role-gated transitions via existing workspace roles (`drafter`, `reviewer`, `approver`, `admin_sp3`). Admin can do anything.
- Each transition creates an immutable snapshot (`kind='transition'`) capturing the content + workflow status + optional note + transition author.
- **Edit lock:** content editable in `draft`, `in_review`, `pending_approval`. Locked at protocol level (Hocuspocus `decideMode`) for `approved` and `archived`. Banner shown in editor.
- **Versioning:** approved snapshots are immutable v1, v2... "Revisi" transition (approved → draft) starts a new cycle. PublishedView always shows latest approved snapshot regardless of current `doc.status`.
- **Visibility gate (F10):** user with only the `user` role sees workspace doc list filtered to docs with ≥1 approved snapshot ever. Direct `/load` endpoint denied for biasa (routed to PublishedView). Live editor (Hocuspocus) denied entirely.
- REST API: `POST /sp3/workspaces/{wid}/doc/{did}/transition` (body: `{to, note}`), `GET /sp3/workspaces/{wid}/doc/{did}/transitions`.

Unlocks downstream features F13 (ack), F14 (audit extended), F15 (workflow email notif), F16 (analytics).
```

- [ ] **Step 14.2: Final verification**

```bash
cd /d/DMS-2/web && npm run typecheck && npm run build
cd /d/DMS-2 && go build ./...
go test ./internal/modules/sp3/document/ -run "TestCanTransition|TestAllowedTransitionsForRole|TestPermissionTierForStatus|TestService_Transition|TestService_ListForWorkspaceByViewer|TestService_AvailableTransitions" -v
```

All must succeed.

- [ ] **Step 14.3: Commit**

```bash
cd /d/DMS-2
git add README.md
git commit -m "docs(sp3): workflow state machine + visibility gate section"
```

---

## Merge ke SP3

- [ ] **Step M.1: Clean working tree**

```bash
cd /d/DMS-2
git checkout HEAD -- internal/platform/httpserver/webdist/ 2>/dev/null
git clean -fd internal/platform/httpserver/webdist/ 2>&1 | tail -3
```

- [ ] **Step M.2: Fast-forward merge**

```bash
git checkout SP3
git merge --ff-only SP3-workflow
git log --oneline -1
```

Expected: fast-forward; head is the README commit.

- [ ] **Step M.3: Post-merge verify**

```bash
cd web && npm run typecheck
cd .. && go build ./...
```

- [ ] **Step M.4: Delete sub-branch + repopulate webdist + restart server**

```bash
git branch -d SP3-workflow
cd /d/DMS-2/web && npm run build && cd ..
cp -r web/dist/* internal/platform/httpserver/webdist/
# Kill stale :8080 + restart server background
```

- [ ] **Step M.5: Update memory**

Create `session_2026-05-25-sp3-workflow.md` summarizing F8/F9/F10 ship. Append to `MEMORY.md`.

---

## Risks & mitigations

| Risk | Detection | Mitigation |
|---|---|---|
| Hocuspocus PermissionTier callers missed in Step 6.2 | E2E lock test fails / editor still editable on approved | Grep for ALL `PermissionTier(` usages — should be 1-2 spots. Fix each. |
| `LoadYjsChunks`, `createSnapshotInTx`, `Materialize` names mismatch existing impl | Build error in Task 4 | Read existing `Service.CreateSnapshot` flow to find exact names; mirror. |
| `setupWorkflowTest` helper PLACEHOLDER never replaced | Test panic | Implementer MUST read existing `service_int_test.go` setup helper and adapt. |
| seed-e2e SQL approach to "approve" doc misses required columns | Seed fails | Use `INSERT ... SELECT *` shape or fully populate all NOT NULL columns of `sp3_document_snapshot`. Test by running seed locally. |
| Shadcn `Dialog`/`Button`/`Textarea` imports differ from project pattern | Build error | Check existing dialog imports in `web/src/modules/sp3/`. Adjust. |
| `editable: !isStatusLocked` doesn't take effect because TipTap editor was constructed before doc loaded | Editor still editable after status change | Verify by inspecting `useEditor({editable: ...})` — TipTap allows runtime `editor.setEditable(false)` if not in initial config. May need `useEffect(() => editor.setEditable(!isStatusLocked), [editor, isStatusLocked])`. |
| Optimistic concurrency races with auto-snapshot from sidecar | Transition + auto-snapshot conflict | Auto-snapshot doesn't change `doc.status`, only inserts snapshot row. No race. |
| WS connection in editor mode persists after admin transitions to approved | User sees stale editable state until refresh | Phase 1 acceptable — Phase 2 might push awareness signal. Document. |
| Biasa user has no docs in workspace → empty state confusing | Manual smoke shows blank | Add empty-state copy in `DocumentList` / `WorkspaceDocTree`: "Belum ada dokumen yang dipublish." |

---

## Estimated effort

- Tasks 1-2 (migration + state machine): ~1.5h
- Tasks 3-4 (repository + service + integration tests): ~5h (the heaviest — needs careful integration test setup)
- Tasks 5-6 (handler + collab_authz): ~1.5h
- Task 7 (seed-e2e): ~1h
- Tasks 8-12 (frontend: API + components + integration): ~5h
- Task 13 (E2E spec): ~3h (multi-user role switching is fiddly)
- Task 14 + merge: ~1h
- **Total: ~18 hours** (~2 sessions)
