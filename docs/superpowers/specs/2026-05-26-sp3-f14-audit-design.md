# SP3 F14 — Audit log granular

**Date:** 2026-05-26
**Status:** Approved (brainstorm), pending implementation plan
**Branch:** `SP3-audit`
**Module:** SP3 (Sistem Pengelolaan Panduan Perusahaan)

## Goal

Instrument every meaningful SP3 user action into a dedicated audit log table, and expose four UI surfaces (per-document timeline, per-workspace page, global admin page, user-profile activity) so stakeholders can answer "who did what, when" without spelunking through git history or workflow snapshots.

This complements the existing workflow snapshot trail (F8/F9/F10), which captures **content versions** at each workflow transition. F14 captures **all user actions** (CRUD, transitions, membership changes, comment activity, acks, template edits) for compliance + traceability.

## Non-goals

- Replacing the workflow snapshot trail — snapshots stay the canonical source for "what did the document look like at v2"; audit log is "who clicked Approve at 14:32 with what note".
- Capturing per-keystroke editor edits — content history is the Yjs op-log + snapshots, not the audit log.
- View / read tracking (analytics-flavoured) — that is F16's surface.
- Cross-module audit consolidation — core's `core_audit_log` (login, permission grants, etc.) stays separate. SP3 owns its own table with typed `workspace_id` / `document_id` columns.

## Scope of audited actions

| Domain | Actions | Site |
|---|---|---|
| Document | `doc.create`, `doc.rename`, `doc.retype`, `doc.archive`, `doc.restore` | `document.Service` |
| Workflow | `workflow.transition` | `document.Service.TransitionDoc` |
| Workspace | `workspace.create`, `workspace.update`, `workspace.delete` | `workspace.Service` |
| Members | `workspace.member.add`, `workspace.member.remove` | `workspace.Service` |
| Roles | `workspace.role.grant`, `workspace.role.revoke` | `workspace.Service` |
| Comments | `comment.create`, `comment.update`, `comment.delete`, `comment.resolve`, `comment.unresolve`, `comment.react`, `comment.unreact` | `comment.Service` |
| Ack | `ack.ack`, `ack.unack` | `ack.Service` |
| Templates | `template.create`, `template.update`, `template.delete` | `template.Service` |

Naming convention: `<domain>.<verb>` — flat lower-snake.

## Schema

```sql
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

CREATE INDEX idx_sp3_audit_ws_time  ON sp3_audit_log (workspace_id, occurred_at DESC);
CREATE INDEX idx_sp3_audit_doc_time ON sp3_audit_log (document_id, occurred_at DESC);
CREATE INDEX idx_sp3_audit_actor_time ON sp3_audit_log (actor_user_id, occurred_at DESC);
CREATE INDEX idx_sp3_audit_time      ON sp3_audit_log (occurred_at DESC);
```

**Denormalization:**
- `actor_username` snapshot so a SET-NULL actor (deleted user) still renders as "andi" instead of "(deleted)".
- `workspace_id` / `document_id` denormalized columns enable fast filtering without joins. Trade-off: cascade-delete drops audit when workspace/doc is hard-deleted. Acceptable — SP3 only soft-deletes (archive); hard delete is rare and historically destructive anyway.

**Metadata convention (action-specific JSON shapes):**
| Action | Metadata shape |
|---|---|
| `doc.create` | `{"title": "...", "type": "sop"}` |
| `doc.rename` | `{"old": "X", "new": "Y"}` |
| `doc.retype` | `{"old": "sop", "new": "kebijakan"}` |
| `doc.archive` / `doc.restore` | `{}` |
| `workflow.transition` | `{"from": "draft", "to": "in_review", "note": "..."}` |
| `workspace.create` | `{"name": "...", "slug": "..."}` |
| `workspace.update` | `{"changed": ["name", "dept_code"], "old": {...}, "new": {...}}` |
| `workspace.member.add` / `.remove` | `{"username": "andi", "user_id": 42}` |
| `workspace.role.grant` / `.revoke` | `{"role": "reviewer", "principal_type": "user", "principal_id": 42}` |
| `comment.create` | `{"anchor_id": "...", "anchor_quote": "..."}` |
| `comment.resolve` / `.unresolve` / `.delete` | `{}` |
| `comment.react` / `.unreact` | `{"emoji": "👍"}` |
| `ack.ack` / `ack.unack` | `{"snapshot_id": 17}` |
| `template.create` | `{"name": "...", "type": "sop"}` |
| `template.update` | `{"changed": ["name"], "old": {...}, "new": {...}}` |
| `template.delete` | `{}` |

## Backend architecture

### Package layout

```
internal/modules/sp3/audit/
  model.go        -- Entry struct, sentinel errors
  repository.go   -- Insert, List(params) — cursor pagination
  service.go      -- Log(ctx, entry) — sync best-effort, captures ip/ua/actor
  handler.go      -- GET /api/v1/sp3/audit with permission gating
  permission.go   -- Tiered authorize logic
```

### Logger interface (injected into other services)

Domain packages depend on a narrow interface to avoid import cycles:

```go
// In each domain package (document, workspace, comment, ack, template):
type AuditLogger interface {
    Log(ctx context.Context, entry audit.Entry)
}
```

`audit.Service` satisfies this interface. Constructor signatures in domain services gain an `auditLogger` parameter (or use a no-op fallback for tests).

### Best-effort semantics

`audit.Service.Log()`:
- Resolves actor username via `email.DBResolver` (same one used by F7 mention / F15 workflow notif) — single lookup.
- Inserts via `repository.Insert`.
- On insert error: logs via `slog.Error("audit insert failed", ...)` and returns. Never propagates error to caller. The user-facing action is already committed; audit failure must not roll it back or surface as an HTTP error.

### Instrumentation pattern

Call sites in domain services (after the action's transaction commits):

```go
// In document.Service.TransitionDoc, AFTER successful commit:
s.auditLog.Log(ctx, audit.Entry{
    WorkspaceID: &doc.WorkspaceID,
    DocumentID:  &doc.ID,
    Action:      "workflow.transition",
    TargetKind:  "document",
    TargetID:    &doc.ID,
    Metadata: map[string]any{
        "from": prevStatus,
        "to":   newStatus,
        "note": note,
    },
})
```

This pattern is identical to how F15's `WorkflowNotifier` is wired (see `internal/modules/sp3/document/service.go`).

## REST API

### Single endpoint

```
GET /api/v1/sp3/audit
  ?workspace_id=BIGINT      (optional, filter)
  ?document_id=BIGINT       (optional, filter)
  ?actor_user_id=BIGINT     (optional, filter)
  ?action=TEXT              (optional, filter — exact match or prefix like "doc.")
  ?from=ISO8601             (optional, occurred_at >=)
  ?to=ISO8601               (optional, occurred_at <)
  ?cursor=TEXT              (optional, opaque cursor from previous response)
  ?limit=INT                (default 50, max 200)
```

### Permission gate (tiered)

Handler computes allowed-or-not based on the **shape of the filter set**:

1. `document_id` is set → resolve doc → caller must be member of `doc.workspace_id` → query allowed (auto-narrows to that doc).
2. `workspace_id` is set, no `document_id` → caller must have `drafter`/`reviewer`/`approver`/`admin_sp3` in that workspace → query allowed (auto-narrows to that workspace).
3. `actor_user_id == caller.id` and no `workspace_id`/`document_id` → always allowed (own activity).
4. No scope filter at all (global) → caller must be superuser OR `admin_sp3` in at least one workspace → query is auto-narrowed to workspaces where caller is `admin_sp3` (server-side IN clause).
5. Any combination not covered → 403.

Permission decisions surfaced as `apierror.Forbidden(...)` with reason.

### Response

```json
{
  "data": [
    {
      "id": 1234,
      "occurred_at": "2026-05-26T07:14:21Z",
      "actor": { "id": 42, "username": "andi" },
      "workspace_id": 1,
      "document_id": 17,
      "action": "workflow.transition",
      "target_kind": "document",
      "target_id": 17,
      "metadata": { "from": "draft", "to": "in_review", "note": "Mohon review" },
      "success": true
    }
  ],
  "meta": { "next_cursor": "1233" }
}
```

Cursor is the last entry's `id` (descending). `next_cursor` is empty when no more rows.

## UI surfaces

### A. Per-document timeline panel

- Trigger: `History` icon button (lucide `History` or `Activity`) in document chrome header, beside the comment icon.
- Layout: slide-in right panel, ~360px wide, mirroring `CommentSidebar` pattern.
- Auto-filter: `document_id={current}`.
- Grouping: date headings (`Hari ini`, `Kemarin`, `26 Mei 2026`).
- Entry rendering:
  - Actor avatar (initials) + friendly one-liner from `formatAuditAction(entry)`.
  - Relative timestamp (`5 menit lalu`).
  - Expand toggle → raw JSON metadata (debug / power user).
- Infinite scroll via cursor — load more when scrolled to bottom.

### B. Per-workspace audit page

- Route: `/sp3/workspaces/:id/audit`.
- Sidebar workspace dropdown menu → "Audit" item — visible only to `drafter`/`reviewer`/`approver`/`admin_sp3` of that workspace (gated by `useResolvedRoles`).
- Layout: full-width table on `PageContainer`.
- Filter bar (top):
  - Action category dropdown — All / Document / Workflow / Comments / Acks / Templates / Membership. Maps to action prefix.
  - Actor search — autocomplete from workspace member list.
  - Date range — two date inputs (from, to).
- Columns: timestamp | actor | action (friendly) | target (clickable link to doc page if `document_id` present) | metadata preview chip.
- "Load more" button at table foot.

### C. Global admin audit page

- Route: `/sp3/audit`.
- Sidebar link near `Template` entry — visible only if `useResolvedRoles` shows caller has `admin_sp3` in at least one workspace OR is superuser.
- Same table layout as (B), plus workspace filter chip (multi-select from workspaces where caller is `admin_sp3` / all if superuser).

### D. User-profile activity

- Route: `/sp3/me/audit`.
- Link in `UserMenu` (sidebar bottom) — "Aktivitas saya".
- Auto-filter: `actor_user_id={caller.id}`.
- Layout: same table minus the actor column (always self).

### Shared frontend components

- `audit/AuditEntryRow.tsx` — single row renderer, used by all 4 surfaces.
- `audit/AuditFilterBar.tsx` — filter bar; props control which filters are visible (e.g., per-doc surface only shows date range; global shows all).
- `audit/useAuditQuery.ts` — TanStack Query hook + cursor pagination logic.
- `audit/formatAuditAction.ts` — map `(action, metadata)` → friendly Indonesian sentence. Fallback: `<action>` + raw JSON.

Sample friendly descriptions:
| Action + metadata | Description |
|---|---|
| `doc.rename` `{"old":"A","new":"B"}` | "mengubah judul: **A** → **B**" |
| `workflow.transition` `{"from":"draft","to":"in_review"}` | "memindahkan ke **In Review**" |
| `comment.resolve` | "menyelesaikan komentar" |
| `ack.ack` `{"snapshot_id":17}` | "ack versi v2" (frontend resolves snapshot_id→version via existing snapshot API if needed; fallback "ack versi #17") |
| `workspace.role.grant` `{"role":"reviewer","username":"andi"}` | "memberi peran **reviewer** ke **andi**" |

## Permission model summary

| Surface | Allowed role |
|---|---|
| Per-document timeline | Any workspace member of doc's workspace |
| Per-workspace audit | `drafter` / `reviewer` / `approver` / `admin_sp3` |
| Global admin | `admin_sp3` (any workspace) OR superuser |
| User-profile activity | Self only |

Server-side handler enforces. Frontend renders conditional UI (hide sidebar entry / settings tab) based on `useResolvedRoles` to avoid 403s.

## Retention

- No automatic retention — entries kept indefinitely.
- Volume estimate at small/medium scale: ~50 actions/user/day × 100 active users = 5000 rows/day = ~1.8M rows/year. Index-supported queries stay sub-100ms at this scale. If volume becomes problematic, partition by `occurred_at` quarterly — not in scope here.

## Testing strategy

- **Integration tests** per domain service: action method executes → assert `sp3_audit_log` row exists with expected action + metadata. One test per action in the catalog above.
- **Permission unit tests**: handler's gate function with stubbed authorizer — each of the 5 numbered permission rules covered.
- **E2E smoke**: one happy-path Playwright test — login as drafter, rename a doc, open per-doc timeline, assert the rename entry appears with friendly description.
- Frontend `formatAuditAction.ts` — unit tests per action mapping.

## Migration touchpoints

1. New migration `0014_sp3_audit_log.up.sql` — table + 4 indexes.
2. `internal/modules/sp3/audit/` new package.
3. `internal/modules/sp3/module.go` — wire `audit.Service` into `document.Service`, `workspace.Service`, `comment.Service`, `ack.Service`, `template.Service` constructors.
4. Each domain service constructor gains an `auditLogger AuditLogger` parameter (with a no-op default for tests).
5. Each instrumented method body appends a `s.auditLog.Log(ctx, ...)` call after commit.
6. New routes: `GET /api/v1/sp3/audit` registered in `module.go`.
7. Frontend: `web/src/api/sp3-audit.ts`, `web/src/modules/sp3/audit/`, new routes in `web/src/modules/sp3/index.tsx`, sidebar links in `Sp3Sidebar.tsx`.

## Risks & open questions

- **Volume**: 5000 rows/day estimate may understate active workspaces during onboarding. Mitigation: cursor pagination + indexes; revisit retention if size > 50M rows.
- **Friendly description coverage**: every action needs a mapping; missing mappings fall back to raw JSON which is ugly. Mitigation: unit tests for `formatAuditAction.ts` covering every action enumerated above; PRs that add new actions must also add a mapping.
- **Soft delete of users**: deleted user FK SET NULLs; we keep `actor_username` snapshot so display stays readable. No churn risk.
- **CASCADE on workspace/doc delete**: trade-off accepted — hard delete is rare and intended to remove all traces.
