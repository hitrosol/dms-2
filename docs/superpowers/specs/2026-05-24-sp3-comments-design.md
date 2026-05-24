# SP3 F7 — Inline Comments + Threaded Reply (Design)

**Date:** 2026-05-24
**Status:** Approved, awaiting implementation plan
**Author:** Panca Putra Pakpahan (with Claude Opus 4.7)
**Branch target:** sub-branch from `SP3` (e.g. `SP3-comments`)

## 1. Konteks & Tujuan

Tambah fitur **inline comment + threaded reply + resolve** di SP3 document editor (F7 dari [`2026-05-22-sp3-design.md`](2026-05-22-sp3-design.md) section 2.1).

Tujuan:

- Drafter & reviewer/approver bisa beri feedback di lokasi tertentu di dokumen (anchored ke selection text)
- Diskusi flat 2-level: top-level comment + balasan
- Comment text-resilient: saat dokumen di-edit, anchor ikut bergeser (Yjs CRDT properties)
- Resolve / unresolve manual untuk menandai diskusi selesai
- Edit + soft-delete sendiri dengan jejak audit
- Sync near-real-time antar peer yang sedang membuka doc sama

Non-goals (Phase 2 atau ditolak):

- Reaction / emoji
- Mention `@user` dengan notifikasi
- Comment di Phase 2 image / table / specific block (cuma text-range untuk Phase 1)
- Resolved-thread search / filter UI advanced
- Comment notification via email (tunggu F15)

## 2. Decision summary

Dari brainstorming session 2026-05-24:

| Decision | Pilihan | Catatan |
|---|---|---|
| Sync mechanism | REST + Yjs awareness invalidation | Comment di Postgres; mark di Yjs; refetch trigger via awareness field |
| UI placement | Side panel kanan toggleable | Notion / GitHub style; trigger di header |
| Threading depth | Flat 2-level (top + replies) | Sesuai skema spec utama; cukup untuk konteks review |
| Resolve permission | Anyone who can comment | Drafter, reviewer, approver, admin_sp3 |
| Anchor lifecycle | Orphan (badge + `anchor_quote`) | Mark hilang → tetap bisa baca / resolve |
| Mutability | Edit + soft-delete own | `edited_at`, `deleted_at` markers; body diganti "[dihapus]" |
| User-biasa | 403 access | Comment extension tidak ke-load di PublishedView |

## 3. Data Model

Migration `internal/modules/sp3/migrations/0006_comment.up.sql`:

```sql
CREATE TABLE sp3_comment (
  id            BIGSERIAL PRIMARY KEY,
  document_id   BIGINT      NOT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  parent_id     BIGINT      REFERENCES sp3_comment(id) ON DELETE CASCADE,
  anchor_id     TEXT,        -- UUID, matches TipTap mark data-comment-id. NULL for replies.
  anchor_quote  TEXT,        -- selected text at post time, for orphan display.
  author_id     BIGINT      NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  body          TEXT        NOT NULL,
  resolved_at   TIMESTAMPTZ,
  resolved_by   BIGINT      REFERENCES core_user(id) ON DELETE SET NULL,
  edited_at     TIMESTAMPTZ,
  deleted_at    TIMESTAMPTZ,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),

  CHECK (parent_id IS NULL OR anchor_id IS NULL),  -- replies don't carry an anchor
  CHECK (parent_id IS NULL OR resolved_at IS NULL) -- replies can't be resolved independently
);

CREATE INDEX idx_sp3_comment_doc_thread
  ON sp3_comment(document_id, parent_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_sp3_comment_doc_anchor
  ON sp3_comment(document_id, anchor_id)
  WHERE parent_id IS NULL AND deleted_at IS NULL AND anchor_id IS NOT NULL;
```

**Soft-delete semantics:**
- `deleted_at IS NOT NULL` row tetap di DB, dikembalikan oleh list endpoint untuk preserve struktur thread, tapi `body` di-redact ke literal `"[dihapus]"` di response. Frontend render dengan styling muted/italic. Edit/resolve/reply ke row deleted ditolak (400).
- Top-level deleted dengan reply masih ada: tampilkan placeholder header + replies normal. Author / timestamp tetap ditampilkan untuk konteks audit.
- ON DELETE CASCADE pada `parent_id`: hard-delete top wipes replies. Hard-delete diizinkan hanya untuk orphan thread (anchor sudah hilang) oleh writer roles (drafter, admin_sp3) via DELETE endpoint dengan query param `?hard=true`. Default DELETE = soft.

**Anchor strategy:**
- `anchor_id` adalah UUID v4 generated di client saat comment baru dibuat (`crypto.randomUUID()`).
- Saat post, client juga apply TipTap Mark `comment` dengan attrs `{id: <anchor_id>, resolved: false}` ke selection. Mark masuk Yjs op log → sync ke peer secara natural.
- Saat list di-render, client side iterasi mark di editor.state.doc untuk build `Set<anchor_id>`. Comment yang `anchor_id IN set` = anchored; yang `anchor_id NOT IN set` = orphan.
- Replies: `anchor_id IS NULL`, `parent_id = <top_id>`. Tidak punya mark sendiri.

## 4. Backend

### 4.1 Submodule layout

`internal/modules/sp3/comment/`:

| File | Purpose |
|---|---|
| `model.go` | `Comment`, `ListInput`, `CreateInput`, `UpdateInput` types |
| `repository.go` | CRUD against `sp3_comment` table |
| `service.go` | Permission checks (call into existing `permissionTier`), validation, soft-delete |
| `handler.go` | REST routes mounted under `/sp3/document/{id}/comment` |

Submodule di-mount dari existing `sp3.Module.MountRoutes`, mirror pattern `document` submodule. Reuse `document.Repository.Get` untuk validate doc + workspace existence sebelum permission check.

### 4.2 REST endpoints

| Method | Path | Body | Response | Allowed |
|---|---|---|---|---|
| GET | `/sp3/document/{id}/comment` | — | `[{id, anchor_id, anchor_quote, parent_id, author_id, author_username, body, resolved_at, edited_at, deleted_at, created_at, replies: [...]}]` (nested top + replies, replies sorted asc) | drafter, reviewer, approver, admin_sp3 |
| POST | `/sp3/document/{id}/comment` | `{anchor_id?, anchor_quote?, parent_id?, body}` | created Comment | same |
| PATCH | `/sp3/comment/{cid}` | `{body?, resolved?}` | updated Comment | body→author only; resolved→anyone above |
| DELETE | `/sp3/comment/{cid}` | query `?hard=true` optional | 204 | soft → author only; hard → writer roles on orphan top-level only |

PATCH semantics:
- `{body: "..."}` → updates body + sets `edited_at = NOW()`. Allowed only when caller is author AND `deleted_at IS NULL`.
- `{resolved: true}` → sets `resolved_at = NOW(), resolved_by = caller`. Allowed for top-level (`parent_id IS NULL`) only; reply tidak punya resolve sendiri.
- `{resolved: false}` → clears both. Same permission.
- Combination `{body: "...", resolved: true}` allowed (rare, but coherent).

Error mapping (lewat existing `internal/shared/apierror`):
- doc tidak ada / caller bukan member workspace → 404 (hide existence)
- caller user-biasa → 403
- comment tidak ada → 404
- caller bukan author saat PATCH body / DELETE → 403
- empty body → 400

### 4.3 Service-level permission check

```go
// In comment.Service.requireCommenter(ctx, docID, userID):
doc := s.docRepo.Get(ctx, docID)         // 404 if not found
roles := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
if document.PermissionTier(roles.Roles) == "" { return ErrForbidden }
// "viewer" (reviewer/approver) and "writer" (drafter/admin_sp3) both pass
```

Reuse `document.PermissionTier` (exported function — currently unexported; will be uppercase'd or comment module gets own helper that calls same `anyMatch` logic). Decision: expose `document.PermissionTier` for cross-submodule use.

## 5. Frontend

### 5.1 API client

`web/src/api/sp3-comment.ts`:

```ts
export interface Comment {
  id: number;
  parent_id: number | null;
  anchor_id: string | null;
  anchor_quote: string | null;
  author_id: number;
  author_username: string;
  body: string;
  resolved_at: string | null;
  edited_at: string | null;
  deleted_at: string | null;
  created_at: string;
  replies: Comment[];   // only on top-level rows
}
listComments(docId): Promise<Comment[]>
createComment(docId, input): Promise<Comment>
updateComment(cid, input): Promise<Comment>
deleteComment(cid): Promise<void>
```

### 5.2 TipTap Mark extension

`web/src/modules/sp3/documents/comments/CommentMark.ts`:

```ts
export const CommentMark = Mark.create({
  name: 'comment',
  addAttributes: () => ({
    id:       { default: null, parseHTML: el => el.getAttribute('data-comment-id') },
    resolved: { default: false, parseHTML: el => el.getAttribute('data-comment-resolved') === 'true' },
  }),
  parseHTML: () => [{ tag: 'span[data-comment-id]' }],
  renderHTML: ({ HTMLAttributes }) => ['span', {
    'data-comment-id': HTMLAttributes.id,
    'data-comment-resolved': String(HTMLAttributes.resolved),
    'class': HTMLAttributes.resolved ? 'sp3-comment sp3-comment-resolved' : 'sp3-comment',
    'role': 'button',
    'tabindex': '0',
  }, 0],
  // No commands here — applied via editor.chain().setMark('comment', {id, resolved: false}) from CommentsPanel.
});
```

CSS in `index.css`:
- `.sp3-comment` → light yellow bg + bottom dotted border + cursor pointer
- `.sp3-comment-resolved` → lighter / grayed bg, no border

Included in `collabExtensions` (live editor — clickable to open thread) and `editorExtensions` (used by SnapshotPreview — marks render as styled spans, no interaction since no panel mounted). A new array `publishedExtensions` (= `editorExtensions` minus CommentMark) is used by `PublishedView` so user-biasa never sees comment styling — they get a clean approved doc.

### 5.3 Side panel — `CommentsSheet.tsx`

Trigger: tombol `MessageSquare` icon di document header (di sebelah History trigger).

Layout (`Sheet` dari shadcn, side="right"):

```
┌─────────────────────────────────────┐
│ Komentar (3 aktif, 2 terselesaikan) │ × close
│ ───────────────────────────────────  │
│  AKTIF                              │
│  ┌──────────────────────────────┐   │
│  │ "selected quote here..."     │   │
│  │ ● admin · 2 menit lalu       │   │
│  │ Tolong cek bagian ini        │   │
│  │   ↳ ● rafael · 1m            │   │
│  │     Sudah, OK                │   │
│  │   ── balas / resolve ──      │   │
│  └──────────────────────────────┘   │
│  ┌──────────────────────────────┐   │
│  │ ⚠ Anchor hilang              │   │
│  │ "old quote..."               │   │
│  │ ...                          │   │
│  └──────────────────────────────┘   │
│  ───────────────────────────────    │
│  TERSELESAIKAN (2)  [expand]        │
└─────────────────────────────────────┘
```

Behaviors:
- Sort: active section by `created_at DESC`, resolved section collapsed by default, sorted by `resolved_at DESC`
- Click thread → editor scroll ke anchor mark + highlight thread row 1.5s
- Click mark di editor → panel buka (if closed), scroll ke thread, highlight
- Inline reply: text input di bawah thread, Enter submit, Shift+Enter newline
- Resolve button: ikon Check, di-toggle
- Author actions (kebab): Edit, Hapus (soft)
- Each comment row: `● username · timestamp` (dot = pickColor warna user, sama dengan diff highlight + cursor)

### 5.4 Floating "Add comment" button — `AddCommentButton.tsx`

Render conditionally di EditorChromeCollab saat:
- `editor.state.selection` non-empty
- caller `canComment` (permissionTier !== '')

Position: floating absolute, sedikit di atas selection (use `editor.view.coordsAtPos`). Icon `MessagePlus`. Klik:
1. Generate `anchorId = crypto.randomUUID()`
2. `editor.chain().setMark('comment', {id: anchorId, resolved: false}).run()` — applies to current selection
3. Capture `anchorQuote = editor.state.doc.textBetween(from, to, ' ')` (truncated 200 char)
4. Open CommentsSheet, dispatch event `comments:new` with `{anchorId, anchorQuote}` 
5. CommentsSheet shows inline composer at top with anchor quote pre-filled

If user cancels composer → mark is rolled back (`editor.chain().unsetMark('comment').run()` over the range). If user submits empty → cancel.

### 5.5 Sync via Yjs awareness

In `useCollabDoc.ts`, expose existing awareness object. CommentsSheet hooks into it:

```ts
// On own mutation success:
provider.awareness.setLocalStateField('commentsTouch', Date.now());

// On any awareness change:
provider.awareness.on('change', () => {
  // Coalesce: if any peer's commentsTouch is newer than our last fetch → invalidate
  const max = Math.max(...peers.map(p => p.commentsTouch ?? 0));
  if (max > lastFetchTs) qc.invalidateQueries(['sp3-comments', docId]);
});
```

Debounce 300ms to prevent thrash when multiple peers update in rapid succession.

## 6. Orphan handling

Comments yang anchor_id-nya tidak ada di current editor doc state → diberi badge "⚠ Anchor hilang" + tetap tampilkan `anchor_quote` di header thread. Resolve / reply tetap bisa.

Hard delete dari side-panel: kebab menu → "Buang thread" untuk top-level orphan (allowed for writer roles only). Hard delete jarang, di-confirm dengan ConfirmDialog. Soft-delete default.

Detection runs every time editor doc changes (debounce 500ms) — walk top-level marks, collect anchor IDs, compare against comment list.

## 7. Permissions matrix

| Role | Read | Comment | Reply | Edit own | Soft-del own | Resolve | Hard-del orphan |
|---|---|---|---|---|---|---|---|
| drafter | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| reviewer | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | – |
| approver | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | – |
| admin_sp3 | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| user | – | – | – | – | – | – | – |
| non-member | – | – | – | – | – | – | – |

User-biasa: `PublishedView` uses a new `publishedExtensions` array that excludes `CommentMark`, so comment styling never reaches them. Backend additionally returns 403 on every comment endpoint when the caller has only the "user" role (covered by `permissionTier == ""` gate in `requireCommenter`).

## 8. Testing

**Unit (Go):** Repository.Create/List/Update/Delete dengan in-memory test db; permission edge cases.

**Integration (Go, `//go:build integration`):**
- Create top + reply + resolve, list returns nested
- Author edits own, non-author 403
- Soft-delete preserves audit (row stays, deleted_at set)
- Cross-workspace caller → 404
- User-biasa → 403 di semua endpoint

**E2E (Playwright, optional — bisa ditunda):**
- 2 tab buka doc: user A buat thread di selection, user B refetch ≤1s lihat thread
- User A resolve, user B lihat thread pindah ke resolved section
- User A delete text yang punya anchor → comment jadi orphan, badge muncul
- User B reply, user A lihat update

Coverage target: 80% line di submodule comment, 100% di service permission paths.

## 9. Migration / rollout

- Apply migration 0006 sebelum deploy. Idempotent (CREATE TABLE IF NOT EXISTS? no, gunakan pattern existing migrations — fail loud kalau sudah ada).
- Feature flag tidak diperlukan — comment kosong tidak break existing doc.
- Backward compat: existing snapshots tetap render normal; comment Mark cuma muncul saat ada `data-comment-id`.

## 10. Open items untuk plan

- Apakah `document.permissionTier` (currently unexported) jadi exported, atau comment module pakai own helper? **Decision di plan:** export from document package agar comment submodule tidak duplicate role tables.
- CSS palette untuk comment Mark unresolved vs resolved — match existing palette atau warna baru. **Decision di plan/implementasi:** match yellow accent dari existing UI.
- Float button positioning — coordsAtPos atau Tippy/Floating-UI? **Decision di plan:** use existing BubbleToolbar pattern (already in editor for link/table).

## 11. Estimasi effort

| Phase | Tasks | Effort |
|---|---|---|
| 1. DB + backend skeleton | Migration + model + repo + service + handler + 1 happy-path int test | 2-3 jam |
| 2. Frontend API + Mark + extensions wiring | CommentMark, types, API client | 1 jam |
| 3. Side panel UI | CommentsSheet (list + thread + reply + resolve) | 3-4 jam |
| 4. AddCommentButton + selection handling | Floating button, mark apply, event dispatch | 1-2 jam |
| 5. Yjs awareness sync | commentsTouch field + invalidation hook | 1 jam |
| 6. Orphan detection + badge | doc-walking effect + UI | 1 jam |
| 7. Edit / soft-delete + author kebab | Inline edit, delete confirm | 1-2 jam |
| 8. Permissions + tests | Integration tests + manual smoke | 2-3 jam |
| **Total** | | **~12-17 jam** |

Pas untuk 1-2 hari kerja kalau fokus. Bisa di-execute via subagent-driven-development sesuai pola SP3-collab.
