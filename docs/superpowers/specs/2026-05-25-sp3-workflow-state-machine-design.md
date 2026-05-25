# SP3 — Workflow State Machine + Visibility Gate (F8 / F9 / F10) Design

**Date:** 2026-05-25
**Branch target:** `SP3-workflow` → merge ke `SP3`
**Status:** Approved, ready for implementation plan
**Bundled features:** F8 (workflow state machine), F9 (transitions with role gates), F10 (visibility gate for user biasa)

## Goal

Implement the document approval workflow backbone of SP3. Document lifecycle: `draft → in_review → pending_approval → approved → archived`, with role-gated transitions, immutable snapshots per approval, and visibility filtering so user biasa only sees approved (or previously-approved) documents.

This unlocks downstream features F13 (ack per approved version), F14 (audit extended), F15 (workflow email notif), F16 (analytics dashboard).

## Non-goals (this plan)

- F13 acknowledge "sudah dibaca" — separate plan (depends on this).
- F14 audit trail extended viewer — separate plan; this plan emits audit log events best-effort.
- F15 email notification on transition — separate plan; transition handler can emit events for future subscriber.
- F16 dashboard analytics — separate plan.
- Parallel/quorum reviewer model — single-reviewer model only Phase 1.
- Diff viewer for "current revision vs published version" — Phase 1 ships side-by-side modal only; no inline diff.
- Workflow templates per document type (kebijakan/sop/juknis) — same workflow for all types Phase 1.
- Auto-approve on schedule — manual transitions only.

## Background

SP3 document submodule shipped Plan 2-4 (collab + comments + diagram). Existing infrastructure already laid out:

- `sp3_document_status` ENUM with all 5 states: `draft`, `in_review`, `pending_approval`, `approved`, `archived`.
- `Document.Status` column tracked, default `'draft'`.
- `sp3_document_snapshot` table with `workflow_status` column (stamps each snapshot with the doc's state at capture time) and `kind ENUM ('manual', 'transition', 'auto')`.
- `/published` REST endpoints already filter to `workflow_status = 'approved'` snapshots and return latest. `TestService_GetPublished_HidesUnapprovedDoc` exists.
- `sp3_workspace_role` ENUM defined: `drafter, reviewer, approver, admin_sp3, user`.
- Workspace role assignment table + `UserRolesIn(workspaceID, userID)` lookup exists.

What's missing: **transition API**, **per-transition role gates**, **frontend status badge + action buttons**, **state-aware edit lock UI**, and **visibility filter for biasa user on workspace doc list**.

## Versioning semantics (critical)

A document is a long-lived entity with multiple approved snapshots over time (v1, v2, v3...).

**Revision flow:**
1. Doc approved → snapshot `kind='transition'`, `workflow_status='approved'` created. This is **v1**.
2. User biasa sees v1 via `/published` (which returns latest approved snapshot).
3. Admin or drafter clicks **"Revisi"** on approved doc → confirm → `doc.status` transitions back to `draft`. Working Yjs content unlocks.
4. During this revision cycle (status ∈ {draft, in_review, pending_approval}):
   - User biasa: still sees v1 (PublishedView reads latest approved snapshot — unchanged until new approval).
   - Reviewer/approver: sees working content (the in-progress revision) via the editor. Optional "Lihat versi yang dipublish" link to view v1 in a SnapshotPreview dialog.
5. Approver final-approves revision → new snapshot `workflow_status='approved'` created. This is **v2**.
6. User biasa now sees v2 (next call to `/published` returns the newer snapshot).
7. v1 snapshot persists in history (audit trail).

This works because the existing `/published` endpoint returns the latest approved snapshot, decoupled from current `doc.status`. No new versioning infrastructure required.

## State machine

### Transition matrix

| From | To | Action label | Required role |
|---|---|---|---|
| draft | in_review | "Kirim ke Review" | drafter, admin_sp3 |
| in_review | draft | "Kembalikan ke Draft" | reviewer, admin_sp3 |
| in_review | pending_approval | "Setujui Review" | reviewer, admin_sp3 |
| pending_approval | in_review | "Kembalikan ke Review" | approver, admin_sp3 |
| pending_approval | approved | "Setujui Final" | approver, admin_sp3 |
| approved | draft | "Revisi (Siklus Baru)" | drafter, admin_sp3 |
| approved | archived | "Arsipkan" | admin_sp3 |
| archived | draft | "Buka Kembali" | admin_sp3 |

`admin_sp3` is workspace-level admin and can trigger any transition (superset).

### Edit lock per state

| State | Edit content (working Yjs) | Notes |
|---|---|---|
| draft | yes | full edit |
| in_review | yes | drafter can fix issues during review without rollback |
| pending_approval | yes | same — drafter fixes before final approval |
| approved | **no** | working content frozen; "Revisi" button transitions back to draft to unlock |
| archived | **no** | fully locked; "Buka Kembali" by admin |

Lock enforced at two layers:
1. **Hocuspocus collab gate**: `decideMode` (in `collab_authz.go`) returns viewer mode (not editor) when `doc.status ∈ {approved, archived}`, regardless of caller's workspace role.
2. **Frontend defense**: editor passes `editable: false` when status is locked. Banner shown with revision instructions.

Each transition writes a snapshot (`kind='transition'`, `workflow_status=<new state>`, optional `transition_note`).

## Visibility (F10)

User with **only the `user` role** in a workspace is a "biasa viewer". Other roles (drafter/reviewer/approver/admin_sp3) are "working viewers".

**Biasa viewer access:**
- Workspace doc list: only documents with ≥1 approved snapshot in history (regardless of current status).
- Direct URL `/sp3/.../doc/{id}`: front-end already routes to PublishedView for biasa role. PublishedView calls `/published/{docId}` which returns latest approved snapshot. If none → 404.
- WS connection to Hocuspocus: rejected for biasa role (existing collab_authz rule).
- Search results: subset of doc list — filtered same way (when search is built).

**Working viewer access:**
- Workspace doc list: all docs in workspace, every state.
- Direct URL: live editor (with role-appropriate edit lock per state).
- "Lihat versi yang dipublish" link: opens latest approved snapshot in SnapshotPreview dialog. Only shown when status ≠ approved AND ≥1 approved snapshot exists.

## Architecture

### Files

**New backend:**
```
internal/modules/sp3/document/
  ├── workflow.go              ← state machine: ValidTransitions, CanTransition, AllowedTransitionsForRole
  ├── workflow_test.go         ← unit tests for state machine
  └── (modified existing files below)
```

**Modified backend:**
- `internal/modules/sp3/document/service.go` — add `TransitionDoc(ctx, docID, to, note, callerUserID)`; add viewer-kind to list query helper.
- `internal/modules/sp3/document/repository.go` — add list-filtering by viewer kind (biasa adds EXISTS approved snapshot filter); add `UpdateStatus(docID, expectedFrom, newStatus, tx)` for optimistic concurrency.
- `internal/modules/sp3/document/handler.go` — register `POST /transition`, `GET /transitions` routes; route biasa users away from `/load`.
- `internal/modules/sp3/document/collab_authz.go` — `decideMode` returns viewer when status ∈ {approved, archived}.
- `internal/modules/sp3/document/service_int_test.go` — add transition + visibility + revision-cycle integration tests.
- `internal/modules/sp3/migrations/0006_workflow_transition.up.sql` (+ down) — add `transition_note TEXT` column to `sp3_document_snapshot`. Verify `idx_sp3_document_snapshot_document_id_workflow_status` exists; add if missing.
- `cmd/seed-e2e/main.go` — provision `e2e_reviewer` + `e2e_approver` users with proper workspace role assignments.

**New frontend:**
```
web/src/modules/sp3/documents/workflow/
  ├── WorkflowStatusBadge.tsx          ← presentational badge per status
  ├── WorkflowActions.tsx              ← fetch /transitions, render action buttons
  ├── TransitionDialog.tsx             ← confirm modal with note textarea
  ├── WorkflowLockBanner.tsx           ← banner shown when status ∈ {approved, archived}
  ├── PublishedVersionPreview.tsx      ← dialog wrapping SnapshotPreview at latest approved snapshot
  └── useWorkflowTransitions.ts        ← React Query hook for /transitions
```

**Modified frontend:**
- `web/src/api/sp3-document.ts` — add `postTransition(docID, to, note)`, `fetchTransitions(docID)`.
- `web/src/modules/sp3/documents/DocumentPageCollab.tsx` — wire WorkflowStatusBadge + WorkflowActions in header; gate editor mode by status (read-only when locked); show WorkflowLockBanner.
- `web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx` — add WorkflowStatusBadge per row (drafter+ view) or hide entirely (biasa view).
- `web/src/modules/sp3/documents/DocumentList.tsx` — same as above for list view.
- `web/src/modules/sp3/documents/editor/extensions.ts` — no change needed (read-only handled via editor `editable` prop, not extensions).

**New E2E spec:**
- `web/tests/sp3-document-workflow.spec.ts` — 6-test workflow scenarios (see Testing).

**No frontend unit tests** (consistent with Phase 1-3 of diagram embed: no Vitest infra).

### Schema delta

```sql
-- 0006_workflow_transition.up.sql
BEGIN;

ALTER TABLE sp3_document_snapshot
  ADD COLUMN transition_note TEXT;

-- Index already exists per 0004_collab; verify in plan step before adding:
-- CREATE INDEX IF NOT EXISTS idx_sp3_document_snapshot_doc_status
--   ON sp3_document_snapshot(document_id, workflow_status);

COMMIT;
```

Snapshot model gains `TransitionNote *string`. Optional everywhere it's surfaced.

### REST API

#### `POST /sp3/workspaces/{wid}/doc/{did}/transition`

Body:
```json
{ "to": "in_review", "note": "Mohon review section payroll." }
```

Validation:
- `to` ∈ {draft, in_review, pending_approval, approved, archived}
- `note` optional, max 2000 chars

Process:
1. Load doc, verify workspace membership.
2. Resolve caller's effective workspace roles via `workspace.UserRolesIn(wid, userID)`.
3. Validate `CanTransition(doc.Status, body.To, roles)` → 403 if not allowed.
4. Begin transaction:
   - Materialize current Yjs state → ContentJSON.
   - Create snapshot row: `{kind: 'transition', workflow_status: body.To, transition_note: body.note, yjs_state, content_json, label: null, taken_by: callerUserID}`.
   - `UPDATE sp3_document SET status = $newStatus, updated_at = NOW() WHERE id = $docID AND status = $expectedFrom`. If 0 rows → conflict → rollback → 409.
   - Best-effort `audit.Log({module: "sp3.document", action: "transition", data: {doc_id, from, to, note}})`.
5. Commit. Return `{document, snapshot}`.

Errors:
- 403: role not allowed for this transition
- 400: invalid `to` value or invalid transition from current state
- 409: concurrent modification (status changed between load and update)
- 422: validation (note too long)
- 500: snapshot/transaction failure

#### `GET /sp3/workspaces/{wid}/doc/{did}/transitions`

Response:
```json
{
  "current_status": "in_review",
  "available": [
    { "to": "draft", "label": "Kembalikan ke Draft" },
    { "to": "pending_approval", "label": "Setujui Review" }
  ]
}
```

Computes intersection of `ValidTransitions[current]` ∩ caller's workspace roles. Empty `available` means no actions available (e.g., biasa user viewing approved doc, or doc is in a terminal state for the role).

#### Existing endpoints adjusted

- `GET /sp3/workspaces/{wid}/documents` — biasa user: append EXISTS-approved-snapshot filter.
- `GET /sp3/workspaces/{wid}/doc/{did}/load` — biasa user: 403 (frontend routes them to `/published`).

### Backend: state machine module

`workflow.go`:

```go
package document

type Transition struct {
  From         string
  To           string
  RequiredRole string  // The minimum/specific role tier; admin_sp3 always allowed
  Label        string
}

var ValidTransitions = map[string][]Transition{
  "draft":            { {From: "draft",            To: "in_review",        RequiredRole: "drafter",   Label: "Kirim ke Review"} },
  "in_review":        { {From: "in_review",        To: "draft",            RequiredRole: "reviewer",  Label: "Kembalikan ke Draft"},
                        {From: "in_review",        To: "pending_approval", RequiredRole: "reviewer",  Label: "Setujui Review"} },
  "pending_approval": { {From: "pending_approval", To: "in_review",        RequiredRole: "approver",  Label: "Kembalikan ke Review"},
                        {From: "pending_approval", To: "approved",         RequiredRole: "approver",  Label: "Setujui Final"} },
  "approved":         { {From: "approved",         To: "draft",            RequiredRole: "drafter",   Label: "Revisi (Siklus Baru)"},
                        {From: "approved",         To: "archived",         RequiredRole: "admin_sp3", Label: "Arsipkan"} },
  "archived":         { {From: "archived",         To: "draft",            RequiredRole: "admin_sp3", Label: "Buka Kembali"} },
}

func hasRole(roles []string, want string) bool {
  for _, r := range roles {
    if r == want || r == "admin_sp3" {
      return true
    }
  }
  return false
}

func CanTransition(from, to string, callerRoles []string) bool {
  for _, t := range ValidTransitions[from] {
    if t.To == to && hasRole(callerRoles, t.RequiredRole) {
      return true
    }
  }
  return false
}

func AllowedTransitionsForRole(from string, callerRoles []string) []Transition {
  var out []Transition
  for _, t := range ValidTransitions[from] {
    if hasRole(callerRoles, t.RequiredRole) {
      out = append(out, t)
    }
  }
  return out
}
```

### Frontend: WorkflowActions + Status Badge

`WorkflowStatusBadge.tsx`:
```tsx
const COLORS: Record<DocumentStatus, string> = {
  draft:           'bg-gray-100 text-gray-700',
  in_review:       'bg-blue-100 text-blue-700',
  pending_approval:'bg-amber-100 text-amber-800',
  approved:        'bg-green-100 text-green-700',
  archived:        'bg-slate-200 text-slate-600',
};
const LABELS: Record<DocumentStatus, string> = {
  draft:           'Draft',
  in_review:       'Review',
  pending_approval:'Persetujuan',
  approved:        'Disetujui',
  archived:        'Diarsipkan',
};
// Renders <span> with rounded pill style. Props: status, size?
```

`WorkflowActions.tsx`:
```tsx
function WorkflowActions({ docId }: Props) {
  const { data } = useWorkflowTransitions(docId);  // fetches /transitions
  if (!data || data.available.length === 0) return null;
  return (
    <div className="flex gap-1">
      {data.available.map(t => (
        <TransitionButton key={t.to} transition={t} docId={docId} />
      ))}
    </div>
  );
}
```

`TransitionDialog.tsx`: shadcn Dialog with note textarea + primary/secondary actions. POST `/transition` on confirm → React Query invalidate `['sp3-doc', docId]`, `['sp3-doc-transitions', docId]`.

`WorkflowLockBanner.tsx`: amber-bg banner for `approved`, slate-bg for `archived`. Always visible at top of editor area when in those states. Hidden for working states.

`PublishedVersionPreview.tsx`: kebab-menu-triggered dialog. Internally renders existing `SnapshotPreview` with the latest approved snapshot fetched via `/published`. Phase 1: no diff, just side preview. (Phase 2: side-by-side diff via existing diff highlight infrastructure from collab.)

### Editor integration

`DocumentPageCollab.tsx` flow change:
1. Fetch doc metadata.
2. If `doc.status ∈ {approved, archived}` AND user is "working viewer" (not biasa): render editor with `editable: false`, show `WorkflowLockBanner`.
3. If status is editable: render as today (live editor mode).
4. If user is biasa: render `PublishedView` (existing logic).
5. Header always shows `WorkflowStatusBadge` + `WorkflowActions` for working viewers; hidden for biasa.

Hocuspocus `decideMode` in `collab_authz.go` already returns viewer mode for biasa role. Add additional rule: regardless of role, if `doc.status ∈ {approved, archived}`, return viewer mode (working content frozen).

## Backward compat

- Existing documents (created during dev/Plan 2-3) all have `doc.status = 'draft'` (default). They have no approved snapshots. User biasa won't see them (correct per F10 semantics).
- No data migration needed.
- For testing/demo: seed-e2e provisions at least one doc that's been transitioned through to `approved` (cycle: draft → in_review → pending_approval → approved). Otherwise biasa user sees empty workspace.

## Error handling

| Scenario | Behavior |
|---|---|
| Transition role-gate violation | 403; frontend toast "Tidak punya izin untuk transition ini" |
| Invalid `from → to` (shouldn't reach via UI) | 400; defensive |
| Concurrent transition race (2 approvers click bersamaan) | First wins; second gets 409 + "Status sudah berubah, refresh" toast |
| Snapshot materialize fails (yjs render error) | Transaction rollback; doc.status unchanged; 500; slog error |
| User biasa hits `/load` directly | 403; frontend already routes biasa to PublishedView |
| Orphaned approved status (status=approved but no snapshot — shouldn't happen) | 404 from `/published`; admin can re-approve to re-create snapshot |
| Note > 2000 chars | 422 validation |
| Audit log call fails | Best-effort; transition still succeeds; warn-level log |

## Testing

### Backend unit (`workflow_test.go`)
- `TestCanTransition` table-driven matrix: every (from, to, role) combo from valid + invalid set.
- `TestAllowedTransitionsForRole`: admin_sp3 sees all available; reviewer in draft sees nothing; drafter in pending_approval sees nothing; etc.

### Backend integration (`service_int_test.go` additions)
- `TestTransitionDoc_HappyPath`: drafter draft→in_review, reviewer in_review→pending_approval, approver pending_approval→approved. Assert snapshot per step. Assert `doc.status` updated.
- `TestTransitionDoc_ForbiddenForRole`: drafter tries to approve → 403.
- `TestTransitionDoc_InvalidFromTo`: send `to=archived` from `draft` → 400.
- `TestTransitionDoc_ApprovedToDraft_StartsNewCycle`: approve doc → click revisi → status=draft → previous approved snapshot still queryable via `/published` (returns v1). New approval creates v2. `/published` returns v2 after.
- `TestTransitionDoc_ConcurrentRace`: simulate two transitions same expected-from; second gets 409.
- `TestListDocs_BiasaFiltersToApprovedOnly`: biasa user list returns only docs with ≥1 approved snapshot.
- `TestListDocs_DrafterSeesAll`: drafter sees all states.
- `TestGetLoad_BiasaRejected`: biasa user GET /load → 403.
- `TestGetTransitions_DrafterDraftDoc`: returns only `{to: in_review}`.
- `TestGetTransitions_BiasaAnyDoc`: returns empty (biasa can't transition anything).

### Frontend E2E (`web/tests/sp3-document-workflow.spec.ts`)

6 scenarios, requires `seed-e2e` extension for `e2e_reviewer` + `e2e_approver` workspace roles:

1. **Drafter starts review**: log in as e2e_admin (has drafter role), open doc, click "Kirim ke Review", verify badge changes to "Review".
2. **Reviewer approves review**: log in as e2e_reviewer, open same doc, see "Setujui Review" button, click, verify badge changes to "Persetujuan".
3. **Approver approves final**: log in as e2e_approver, open same doc, click "Setujui Final", verify badge "Disetujui" + WorkflowLockBanner visible + editor read-only.
4. **Biasa sees approved**: log in as e2e_biasa (separate browser context), navigate workspace, verify doc appears in list (was hidden before approval). Open doc → render PublishedView with content.
5. **Drafter clicks Revisi**: as drafter, on approved doc, click "Revisi", confirm dialog, verify badge changes to "Draft", editor unlocks. Type new content. Reload as biasa user → STILL sees v1 (not new revision).
6. **Re-approve creates v2**: cycle revision through review→pending_approval→approved. Reload as biasa → now sees v2 (with new content).

### Manual smoke pre-merge

- Full cycle with each role (drafter/reviewer/approver).
- Concurrent edit while in_review (multi-tab); transitions work normally.
- Revision cycle: approve, revise, approve again. Verify biasa sees latest-approved.
- Hocuspocus log: editor connect attempt to approved doc → viewer mode forced.
- Workspace doc list as biasa: empty when no docs approved; populated after first approval.
- Try invalid transition via curl directly (e.g., POST approve as drafter): 403.

## Risks

| Risk | Mitigation |
|---|---|
| Concurrent transition race (2 approvers click bersamaan) | Optimistic check `WHERE status = $expectedFrom` in UPDATE; 0 rows → 409 |
| Snapshot table grows on every transition | Transitions infrequent (workflow scale, not edit scale). Auto-snapshot from edit is more frequent and already tolerated. |
| Edit lock bypass via Hocuspocus WS | `decideMode` extended to return viewer when status ∈ {approved, archived} — defense at protocol level, not just frontend |
| F10 list filter EXISTS subquery slow on large doc lists | Index `idx_sp3_document_snapshot_doc_status` on `(document_id, workflow_status)` ensures lookup is index-only. Verify exists in plan; add migration if missing. |
| Role assignment changes mid-cycle | Existing transitions remain valid history; future actions gated by current roles. Acceptable. |
| Revision split-brain: published v1 visible to biasa while working revision in progress | By design — matches user intent. Reviewer "Lihat versi yang dipublish" link provides comparison surface. |
| Approval without note (silent transition) | Note optional; some orgs may want it required. Phase 2 enhancement: per-workspace setting `require_transition_note`. |
| Audit log not wired | Best-effort; transition succeeds regardless. Test integration verifies snapshot creation always. |
| Hocuspocus mode change requires re-connect | When admin transitions doc approved→draft, currently-connected editors might still be in viewer mode until they reconnect. Acceptable Phase 1 — workflow transitions are infrequent; user can refresh. Phase 2: push awareness signal to all connected clients to force reconnect. |

## Forward compat for F13/F14/F15/F16

- F13 (ack per version): adds `sp3_document_ack` table referencing approved snapshot ID. Workflow already creates snapshots per approval, so ack target identity is stable.
- F14 (audit extended): transition handler already calls `audit.Log` best-effort. F14 builds UI to view audit log; backend stream already populated.
- F15 (email notif): transition handler emits event (e.g., `pg_notify` or in-process event bus) on each transition. F15 subscribes and sends email.
- F16 (analytics): reports query snapshot table by workflow_status + transitioned_at for metrics like "avg time in review", "approval throughput per approver".

## Open questions

None — all axes resolved in brainstorming.

## References

- Existing schema: `internal/modules/sp3/migrations/0003_document.up.sql` (status ENUM, snapshot table)
- Workspace roles: `internal/modules/sp3/migrations/0001_workspace_team.up.sql`
- Existing `/published` filter: `internal/modules/sp3/document/repository.go:511`
- Collab authz mode decision: `internal/modules/sp3/document/collab_authz.go:18`
- SP3 master spec: `docs/superpowers/specs/2026-05-22-sp3-design.md` (roadmap F8/F9/F10)
- Session logs: memory `[[project-dms2]]`, `[[session-2026-05-22-sp3-plan1]]`
