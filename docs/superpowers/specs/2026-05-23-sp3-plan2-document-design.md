# SP3 Plan 2 — Document Submodule + TipTap Editor — Design Spec

**Date**: 2026-05-23
**Branch**: `SP3-plan2-document` (from `SP3`, after shell-notion merged)
**Scope**: Document CRUD + TipTap rich-text editor + autosave + revision history. Workflow lifecycle (approval), comments, diagram embed, templates, analytics, notifications are explicitly deferred.

## Motivation

SP3 Plan 1 (workspace + team + role) and the SP3-ui-polish + SP3-shell-notion refactors gave us a Notion-style sidebar with workspace tree. The tree currently shows a placeholder document area ("Belum ada dokumen", disabled "+ Dokumen Baru"). Plan 2 makes those real.

The deliverable: **Drafter bisa bikin & edit dokumen rich text di TipTap, autosave + history tersimpan**. No workflow, no approvals — that's Plan 3.

This is a focused subset of the original SP3 spec (`docs/superpowers/specs/2026-05-22-sp3-design.md`). The full feature surface (F1–F16) splits across Plans 1–4:

| Plan | Features | Status |
|---|---|---|
| 1 | F1–F3 workspace + team + role | done |
| 2 | F4 document CRUD + F5 TipTap editor + F11 numbering (deferred to publish) + autosave/revisions | **this spec** |
| 3 | F8–F10 workflow lifecycle + F13 ack + F7 comments | future |
| 4 | F6 diagram embed + F12 templates + F15 email + F16 analytics + M1 chat + M2 OCR | future |

## Design Direction

Stay within the existing architecture. No new infrastructure. Backend reuses the Go module pattern from workspace/team (model → repository → service → handler). Frontend reuses shadcn primitives + react-query. TipTap as a frontend-only library (in-browser) — does not violate the vertical-stack preference, since the backend just persists JSON.

**Locked decisions (from brainstorming)**:
- **Numbering**: `document_number` stays NULL in Plan 2. Assigned at first publish in Plan 3. UI shows "Draft" placeholder where the number would be.
- **Visibility**: Only `drafter` + `admin_sp3` (and any role above drafter — i.e. reviewer/approver also see drafts) see documents. Role `user` sees empty list. Backend filters by role resolution; frontend does an early-skip view-only mode.
- **Deletion**: soft delete via `status='archived'`. Recoverable in principle (out of scope for Plan 2 UI). List excludes archived.
- **Editor**: Notion-style with slash commands (`/`), bubble menu, tables, task list. Built on TipTap StarterKit + extensions.
- **Save**: 5s idle debounce autosave + manual Save button + flush-on-navigate. Every save creates a revision row.

## Section 1 — Data Model

### Migration 0003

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
  document_number      VARCHAR(255),       -- NULL until Plan 3 publish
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

Down migration: drop both tables and the 3 enums (reverse order, `IF EXISTS`).

### Deferred to Plan 3+ (NOT in this migration)

- `due_date`, `template_id`, `published_version_id` columns on `sp3_document`
- `sp3_document_version` table (immutable snapshots at publish)
- `sp3_workflow_transition` table (state machine audit)
- `sp3_comment` table

These get added via separate migrations as those features land. Designing for them now: the enum already has all 5 statuses, and `save_type` already has `transition` for workflow row inserts.

### Notes

- `working_content_json` defaults to `{}` (empty object). The frontend treats this as "blank document" and seeds the TipTap editor with an empty paragraph on first open.
- Soft delete: setting `status='archived'` is reversible by another UPDATE. Plan 2 UI does not surface "Restore"; the data is preserved for Plan 3+.
- ON DELETE RESTRICT on `workspace_id` prevents accidental workspace deletion when documents exist. The workspace `Delete` handler in Plan 1 already forwards the pg error; user gets a meaningful 409.

## Section 2 — API Endpoints

All routes mount under existing `/api/v1/sp3/` with auth middleware applied. Document routes:

| Method | Path | Body | Returns | Description |
|---|---|---|---|---|
| `GET` | `/sp3/workspace/{wid}/document` | — | `[]Document` | List drafts in workspace. Empty if caller is workspace member but only has `user` role. |
| `POST` | `/sp3/workspace/{wid}/document` | `CreateDocumentInput` | `Document` (201) | Create draft. Caller becomes `created_by`. |
| `GET` | `/sp3/document/{id}` | — | `Document` | Get single document with full `working_content_json`. |
| `PATCH` | `/sp3/document/{id}` | `UpdateDocumentInput` | `Document` | Update title and/or content. If `content` present, inserts a revision row. |
| `DELETE` | `/sp3/document/{id}` | — | `204` | Soft delete (`status='archived'`). |
| `GET` | `/sp3/document/{id}/revision` | `?limit=50` | `[]RevisionSummary` | Revision list (no content_json). |
| `GET` | `/sp3/document/{id}/revision/{rid}` | — | `Revision` | Single revision with full content_json. |

### Permission gating

Reuses `ResolveUserRoles` from Plan 1 (`internal/modules/sp3/workspace/service.go`).

| Endpoint | Required roles (any one matches) |
|---|---|
| List / Get | drafter, reviewer, approver, admin_sp3 (NOT pure `user`) |
| Create | drafter, admin_sp3 |
| Update | drafter, admin_sp3 |
| Delete | (creator OR admin_sp3) AND member of workspace |
| Revisions | drafter, reviewer, approver, admin_sp3 |

403 when caller is not a workspace member, OR when caller is a member but lacks any required role for the endpoint. 404 reserved for "document does not exist" (or has been archived in a hard sense — out of scope for Plan 2). Rationale: hiding existence is not load-bearing when we already gate by workspace membership; consistent 403 is simpler to reason about.

### Request / response shapes

```go
type CreateDocumentInput struct {
    Title string `json:"title" validate:"required,min=1,max=500"`
    Type  string `json:"type"  validate:"required,oneof=kebijakan sop juknis"`
}

type UpdateDocumentInput struct {
    Title    *string          `json:"title,omitempty"   validate:"omitempty,min=1,max=500"`
    Content  *json.RawMessage `json:"content,omitempty"`  // TipTap JSON; opaque to backend
    SaveType *string          `json:"save_type,omitempty" validate:"omitempty,oneof=autosave manual"`
}
```

PATCH semantics: any combination of fields. Title-only update does NOT create a revision (title is metadata, not content). Content-update always creates a revision row. If `save_type` missing on content update, defaults to `autosave`. If only title sent (no content), `save_type` ignored.

```go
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

## Section 3 — Frontend Architecture

### File layout

```
NEW files:
web/src/api/sp3-document.ts                                  # API client
web/src/modules/sp3/documents/types.ts                       # Document + Revision types
web/src/modules/sp3/documents/DocumentEditor.tsx             # /sp3/workspaces/:id/doc/:docId
web/src/modules/sp3/documents/DocumentList.tsx               # Card grid for workspace Home
web/src/modules/sp3/documents/CreateDocumentDialog.tsx       # Type+title picker
web/src/modules/sp3/documents/RevisionDrawer.tsx             # Side drawer for history
web/src/modules/sp3/documents/hooks/useAutosave.ts           # Debounce + flush-on-nav
web/src/modules/sp3/documents/editor/extensions.ts           # TipTap extensions config
web/src/modules/sp3/documents/editor/SlashCommand.tsx        # Slash command extension
web/src/modules/sp3/documents/editor/BubbleToolbar.tsx       # Floating format toolbar
web/src/modules/sp3/documents/editor/EditorChrome.tsx        # Title + toolbar wrapper
web/src/modules/sp3/documents/editor/SaveStatusPill.tsx      # "Tersimpan / Menyimpan..." indicator

MODIFIED files:
web/src/modules/sp3/index.tsx                                # New route /workspaces/:id/doc/:docId
web/src/modules/sp3/workspaces/Home.tsx                      # Embed DocumentList + create button
web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx          # Real doc list (replace placeholder)

DELETED files:
web/src/modules/sp3/workspaces/DocumentPlaceholder.tsx       # Replaced by DocumentEditor
```

### Routes

| URL | Page | Sidebar state |
|---|---|---|
| `/sp3/workspaces/:id` | Home (DocumentList grid + create button) | workspace expanded |
| `/sp3/workspaces/:id/doc/:docId` | DocumentEditor | workspace + doc highlighted |
| `/sp3/workspaces/:id/settings` | Settings (unchanged from shell-notion) | workspace highlighted |

### Component contracts

**`<DocumentList workspaceId={number} canCreate={boolean} />`**
- Fetches via `useQuery(['sp3-documents', workspaceId])`
- Renders card grid: 3 columns desktop, 2 mobile (although mobile out of scope per polish branch — desktop assumption fine)
- Each card: title, type badge, "diperbarui X menit lalu", click → `/sp3/workspaces/:id/doc/:docId`
- Empty state: `<EmptyState icon={FileText} title="Belum ada dokumen" cta={canCreate ? <CreateButton /> : undefined} />`

**`<CreateDocumentDialog trigger={ReactNode} workspaceId={number} />`**
- Form: title (Input, required, max 500) + type (Select: Kebijakan/SOP/Juknis)
- Submit → POST → navigate to editor → close
- Toast on error
- Trigger pattern same as `<CreateUserDialog>` from polish

**`<DocumentEditor />`** (route component)
- Reads `:id` (workspaceId) and `:docId` from params
- Fetches document via `useQuery(['sp3-document', docId])`
- Renders: top bar (back link to workspace, title input, type badge, SaveStatusPill, ⋯ menu), editor area, optional RevisionDrawer
- `<EditorChrome>` wraps the TipTap `EditorContent`
- Permission check: derives `canEdit` from `useResolvedRoles(workspaceId)`. If false → editor is `editable={false}` and Save button hidden, "View only" badge shown.

**`useAutosave({ documentId, content, debounceMs, enabled }) → { saveStatus, flush, forceManualSave }`**
- `saveStatus`: `'idle' | 'saving' | 'saved' | 'error'`
- Internal: `latestContentRef` always points to most-recent content. Debounce timer kicks off save with `save_type='autosave'`. `forceManualSave()` cancels debounce, calls save with `save_type='manual'`, awaits. `flush()` calls save synchronously with current ref content if dirty.
- On mount → register `beforeunload` handler that calls `flush()` (best-effort; sync XHR or `navigator.sendBeacon`).
- React Router navigation block: use `useBlocker` from react-router v6.4+ to flush before route transition.
- On unmount → also flush (covers tab close where beforeunload may not fire on mobile/some browsers).

**`<RevisionDrawer documentId={number} onClose={() => void} />`**
- shadcn `Sheet` (right-side slide-out). Requires installing `sheet` via `npx shadcn@latest add sheet` in commit 6 (TipTap setup commit).
- List: timestamp, save_type icon (📌 manual, 🔄 autosave), saved_by username
- Click revision row → fetch full content → preview in read-only TipTap (separate instance)
- No restore action in Plan 2; preview only.

### State management

- Document content state: `useState` for current editing content, mirrored into TipTap via `useEditor`. `onUpdate` callback writes back to React state.
- Save state: in `useAutosave` hook (encapsulated). Exposes `saveStatus` for the pill.
- Active document ID: derived from URL params. No global state needed.
- Sidebar's workspace tree (Sp3Sidebar) fetches documents per expanded workspace lazily via separate queries.

### Permission flow (frontend)

The backend is authoritative. Frontend does best-effort early-skip for UX:

```tsx
// new hook: useResolvedRoles
function useResolvedRoles(workspaceId: number, userId: number | undefined) {
  return useQuery({
    queryKey: ['sp3-roles-resolved', workspaceId, userId],
    queryFn: () => fetchResolvedRoles(workspaceId, userId!),
    enabled: workspaceId > 0 && userId != null,
  });
}
```

Endpoint already exists from Plan 1: `GET /sp3/workspace/:wid/role/resolve/:userId`. Returns `{roles: string[]}`. Frontend derives `canEdit`, `canCreate`, `canDelete` from this.

`role 'user'` sees read-only view + cannot create. `drafter` sees editor + can create. `admin_sp3` sees everything + can delete.

## Section 4 — TipTap Setup

### npm dependencies

```
@tiptap/react              ^2.10  React integration
@tiptap/pm                 ^2.10  ProseMirror peer
@tiptap/starter-kit        ^2.10  bundled core extensions
@tiptap/extension-link     ^2.10
@tiptap/extension-task-list   ^2.10
@tiptap/extension-task-item   ^2.10
@tiptap/extension-table       ^2.10
@tiptap/extension-table-row   ^2.10
@tiptap/extension-table-cell  ^2.10
@tiptap/extension-table-header ^2.10
@tiptap/extension-placeholder ^2.10
@tiptap/extension-bubble-menu ^2.10
@tiptap/suggestion         ^2.10  drives slash command
tippy.js                   ^6.x   popover positioning for slash command
@tailwindcss/typography    ^0.5   prose utility classes
```

15 deps. All MIT. Bundle impact: ~120kb gzipped on the lazy-loaded `DocumentEditor` chunk. Acceptable.

Pin to TipTap 2.x latest stable at install time. Avoid 3.x preview (API breaking).

### Editor configuration

```ts
// editor/extensions.ts
import StarterKit from '@tiptap/starter-kit';
import Link from '@tiptap/extension-link';
import TaskList from '@tiptap/extension-task-list';
import TaskItem from '@tiptap/extension-task-item';
import Table from '@tiptap/extension-table';
import TableRow from '@tiptap/extension-table-row';
import TableCell from '@tiptap/extension-table-cell';
import TableHeader from '@tiptap/extension-table-header';
import Placeholder from '@tiptap/extension-placeholder';
import { SlashCommand } from './SlashCommand';

export const editorExtensions = [
  StarterKit.configure({
    heading: { levels: [1, 2, 3] },
  }),
  Link.configure({ openOnClick: false, autolink: true, HTMLAttributes: { rel: 'noopener noreferrer' } }),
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
  SlashCommand,
];
```

### Slash command extension

Built using `@tiptap/suggestion` + Tippy.js for popover positioning. Item registry (10 items):

```ts
const slashItems: SlashItem[] = [
  { title: 'Heading 1',     icon: Heading1,    keywords: ['h1'],      command: (e) => e.chain().focus().toggleHeading({ level: 1 }).run() },
  { title: 'Heading 2',     icon: Heading2,    keywords: ['h2'],      command: (e) => e.chain().focus().toggleHeading({ level: 2 }).run() },
  { title: 'Heading 3',     icon: Heading3,    keywords: ['h3'],      command: (e) => e.chain().focus().toggleHeading({ level: 3 }).run() },
  { title: 'Bulleted list', icon: List,        keywords: ['ul', 'bullet'], command: (e) => e.chain().focus().toggleBulletList().run() },
  { title: 'Numbered list', icon: ListOrdered, keywords: ['ol', 'number'], command: (e) => e.chain().focus().toggleOrderedList().run() },
  { title: 'Task list',     icon: CheckSquare, keywords: ['todo', 'task'], command: (e) => e.chain().focus().toggleTaskList().run() },
  { title: 'Quote',         icon: Quote,       keywords: ['blockquote'], command: (e) => e.chain().focus().toggleBlockquote().run() },
  { title: 'Code block',    icon: Code,        keywords: ['code', 'pre'], command: (e) => e.chain().focus().toggleCodeBlock().run() },
  { title: 'Divider',       icon: Minus,       keywords: ['hr', 'rule'], command: (e) => e.chain().focus().setHorizontalRule().run() },
  { title: 'Table 3×3',     icon: TableIcon,   keywords: ['table'],      command: (e) => e.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run() },
];
```

Filter: substring match on `title.toLowerCase()` OR any of `keywords`. Renderer: custom popover (NOT shadcn's Command, since we need at-cursor positioning via Tippy; the shadcn Command primitive expects a controlled wrapper).

Keyboard:
- `↑` / `↓` cycle selection (wrap)
- `Enter` confirm
- `Esc` close
- Type filters; backspace beyond `/` closes

### BubbleMenu

Shows when text selection is non-empty. Buttons: Bold, Italic, Strike, Inline Code, Link (popover for URL), Heading toggle (H1/H2), List toggle. Renders via `@tiptap/extension-bubble-menu`.

### Tailwind prose

Plan 2 enables `@tailwindcss/typography`. Editor wrapper: `<div className="prose prose-sm max-w-none focus:outline-none">`. The `prose-sm` size + `max-w-none` lets the content fill the editor card without typography's default narrow column.

Add plugin to `tailwind.config.js`:
```js
plugins: [
  require('tailwindcss-animate'),
  require('@tailwindcss/typography'),
],
```

## Section 5 — Acceptance Criteria

1. Migration 0003 creates `sp3_document`, `sp3_document_revision`, plus enums `sp3_document_type`, `sp3_document_status`, `sp3_save_type`. Down migration drops all in reverse order.
2. `POST /sp3/workspace/:wid/document` creates draft (status='draft'), returns 201 with Document JSON. Requires drafter or admin_sp3.
3. `GET /sp3/workspace/:wid/document` returns drafts when caller has drafter+ role. Empty array when caller only has 'user' role. 403 if not a member.
4. `GET /sp3/document/:id` returns single document with full `working_content`. 403 when caller is non-member or lacks drafter+ role; 404 when the document does not exist.
5. `PATCH /sp3/document/:id`: title-only updates do NOT create revision. Content updates create a revision row with the provided `save_type` (default 'autosave'). 403 if not drafter+.
6. `DELETE /sp3/document/:id` sets `status='archived'`. List endpoint excludes archived. Allowed for creator or admin_sp3.
7. `GET /sp3/document/:id/revision` returns revisions ordered `saved_at DESC`. `?limit=50` honored.
8. Frontend workspace Home shows document grid card list when documents exist; EmptyState with CTA when empty (CTA only visible for drafter+).
9. CreateDocumentDialog: pick type + title, submit → redirect to `/sp3/workspaces/:id/doc/:docId`.
10. Sidebar `WorkspaceDocTree` shows real documents per expanded workspace; active document highlighted; click navigates.
11. DocumentEditor renders TipTap with StarterKit, tables, task list, link, bubble menu, slash commands. Editable for drafter+, read-only for `user` role.
12. Autosave: 5s debounce after edit → PATCH `save_type='autosave'`. Manual Save button (top-right): flush immediately, `save_type='manual'`. Navigate-away (react-router blocker + beforeunload): flush.
13. Save status pill shows `Tersimpan` / `Menyimpan...` / `Belum disimpan` reflecting real state.
14. RevisionDrawer (slide-in panel): list of revisions, click → preview in read-only TipTap. No restore in Plan 2.
15. Permissions verified backend-side. Frontend's view-only mode is best-effort UX, NOT a security boundary.
16. `npm run typecheck` PASS. `npm run build` PASS. `go test ./internal/modules/sp3/...` PASS. All 4 existing E2E (sp3-workspace, smoke, partner CRUD, partner detail) still PASS. New E2E covers create doc + edit + autosave verification.

## Section 6 — Non-Goals (explicit)

- ❌ Workflow lifecycle (draft → review → approved) — Plan 3
- ❌ Multi-reviewer / multi-approver — Plan 3
- ❌ Visibility rule "last approved only for role 'user'" — Plan 3
- ❌ Acknowledge "sudah dibaca" — Plan 3
- ❌ Comments + threaded replies + resolve — Plan 3
- ❌ Diagram embed (Mermaid / Excalidraw / drawio) — Plan 4
- ❌ Template library (system + workspace) — Plan 4
- ❌ Analytics dashboard — Plan 4
- ❌ Email notifications — Plan 4
- ❌ AI Chat / PDF Import (M1/M2 placeholders) — Phase 2 entirely
- ❌ Document number assignment (NULL until Plan 3 publish flow)
- ❌ Revision restore / rollback action (preview only in Plan 2)
- ❌ Diff view between revisions (just timestamp list)
- ❌ Real-time collaboration / multi-cursor / OT/CRDT
- ❌ Document export (PDF / DOCX)

## Section 7 — Migration plan (commit ordering)

**Backend (4 commits)**
1. `feat(sp3): migration 0003 — sp3_document + sp3_document_revision + enums`
2. `feat(sp3/document): model + repository (CRUD + revision insert)`
3. `feat(sp3/document): service with role-resolution permission gating`
4. `feat(sp3/document): handler — 7 routes + auth role checks`

**Frontend foundation (3 commits)**
5. `chore(web): install TipTap ecosystem + @tailwindcss/typography (15 deps)`
6. `feat(web/sp3/documents): TipTap extensions.ts + EditorChrome + SaveStatusPill`
7. `feat(web/sp3/documents): SlashCommand extension + slash items + BubbleToolbar`

**Frontend pages (4 commits)**
8. `feat(web/sp3/documents): API client + types`
9. `feat(web/sp3/documents): DocumentEditor page + useAutosave hook`
10. `feat(web/sp3/documents): CreateDocumentDialog + DocumentList grid + Home integration`
11. `feat(web/sp3/documents): WorkspaceDocTree fetches real document list`

**Routing + cleanup (2 commits)**
12. `refactor(web/sp3): wire /workspaces/:id/doc/:docId → DocumentEditor; remove DocumentPlaceholder`
13. `feat(web/sp3/documents): RevisionDrawer with read-only preview`

**Verify (1 commit)**
14. `test(sp3): E2E create document + edit + autosave + revision list; verify all suites green`

14 commits total.

## Section 8 — Decisions Locked

- **Numbering deferred**: `document_number` stays NULL in Plan 2. Plan 3's publish flow assigns it. UI shows "Draft" wherever the number would go.
- **Visibility strict**: Pure `user` role sees empty list. Drafter+ sees all (drafter, reviewer, approver, admin_sp3).
- **Soft delete via status='archived'**. List excludes archived. No "Restore" UI in Plan 2.
- **TipTap 2.x latest stable**. Avoid 3.x preview.
- **Slash command + bubble menu** — Notion-style; uses TipTap `Suggestion` + Tippy.js.
- **15 npm deps** (14 TipTap-ecosystem + `@tailwindcss/typography`). All MIT.
- **Save semantics**: title-only PATCH does NOT create revision row. Content updates always create revision.
- **Save triggers**: 5s idle debounce (autosave) + manual Save button + flush-on-navigate via react-router blocker + flush-on-unmount + best-effort `beforeunload`.
- **Permission check on server is authoritative**. Frontend's view-only mode is UX, not security.
- **No realtime collab** — single-writer assumption. Concurrent edits from two browsers will produce "last write wins" on the working_content; revisions preserve both sequences for forensics.

## Risks / known unknowns

1. **Slash command positioning** — Tippy.js setup at virtual cursor reference is well-documented but takes iteration. Plan: implement straight from TipTap's official Suggestion + Tippy example, then iterate visual polish.
2. **React 18 StrictMode + TipTap** — known bug with double-mount in dev. Mitigation: confirm StrictMode is OFF for the editor route or use the documented `immediatelyRender: false` option in `useEditor`.
3. **Autosave race condition** — fast typing then navigation in the debounce window. Mitigation: `useAutosave` keeps a `latestContentRef`; `flush()` always uses the ref's current value, not a captured closure.
4. **Bundle size** — DocumentEditor chunk grows ~120kb gzipped. Mitigation: it's already lazy-loaded via the existing `Sp3Module` dynamic import.
5. **`beforeunload` best-effort** — modern browsers limit sync XHR in unload. We use `navigator.sendBeacon` for the final flush. If it fails, last 5s of edits may be lost on tab-close. Tradeoff acceptable for Plan 2.
