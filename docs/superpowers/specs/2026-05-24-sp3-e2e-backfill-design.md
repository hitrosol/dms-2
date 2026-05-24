# SP3 E2E Backfill — Smoke Tier (Design)

**Date:** 2026-05-24
**Status:** Approved, awaiting implementation plan
**Author:** Panca Putra Pakpahan (with Claude Opus 4.7)
**Branch target:** sub-branch from `SP3` (e.g. `SP3-e2e-smoke`)

## 1. Context

SP3 sudah ship banyak fitur tanpa Playwright coverage: document CRUD, Yjs editor + collab, auto-snapshot + named versions, per-user editor dedup, per-author diff highlight, inline comments + threaded reply + emoji reactions. Phase 6 dari plan asli (collab E2E, 8 specs) ditunda saat merge SP3-collab; sekarang scope-nya membesar karena ada comments juga.

Tujuan: **regression guard "fitur masih jalan"** — bukan exhaustive coverage. Lima smoke spec, happy-path saja. Selalu jadikan branch lain dapat aman menambah fitur tanpa accidentally break flow.

Non-goals:
- Multi-tab / multi-user realtime sync (perlu multiple browser contexts, timing-sensitive)
- Quota fallback (perlu 6 distinct users + 6 contexts)
- Comment orphan after text deletion (timing-sensitive)
- Diff highlight visual regression (brittle DOM color queries)
- Workflow state machine (belum dibangun — F8/F9)
- E2E untuk fitur yang belum ada (template library, auto-numbering, dst)

## 2. Decisions

| Decision | Pilihan | Rationale |
|---|---|---|
| Coverage tier | Smoke per fitur (5 specs) | Cukup buat tahu kalau ada regresi, gak over-invest waktu |
| Fixture strategy | Extend `cmd/seed-e2e` | Sudah ada pola; idempotent; cocok dengan single-worker Playwright |
| Server target | `make e2e` existing path (embedded React + Go :8080) | Sesuai `playwright.config.ts baseURL`, CI-friendly |
| Browser contexts | Single context per spec | Multi-user scenarios deferred |

## 3. Specs

Total 5 spec files di `web/tests/`. Pattern: login helper di awal, navigate ke pre-seeded workspace + doc, assert 1-3 hal kunci, cleanup minimal.

### 3.1 `sp3-document-crud.spec.ts`
- Login e2e_admin → land at /sp3
- Open seeded "E2E Workspace" via sidebar
- Click "Dokumen baru" → form → submit dengan title `QA Doc ${Date.now()}` + type SOP
- Redirect ke /sp3/workspaces/:wid/document/:did → editor page loaded
- Back to workspace home → list shows new doc
- Open kebab → Arsipkan → confirm dialog → kebab confirm → toast "Dokumen diarsipkan"
- List no longer shows the doc

### 3.2 `sp3-document-editor.spec.ts`
- Login + navigate to seeded "E2E Document"
- Wait for editor mode (status pill "ready", editor `[contenteditable=true]`)
- Type unique text "QA edit ${Date.now()}" di editor
- Wait ~2s untuk Yjs save (per onStoreDocument cadence)
- Reload page (`page.reload()`)
- Assert editor contains the typed text (substring match)

### 3.3 `sp3-document-snapshot.spec.ts`
- Login + navigate to seeded doc
- Type some content (so snapshot has something to capture)
- POST to `/api/_internal/collab/auto-snapshot` via `page.request` (using INTERNAL_TOKEN from env) atau gunakan `page.evaluate` untuk fetch
  - Alternative: skip the manual trigger and use lower `AUTO_SNAPSHOT_QUIET_MS=3000` from compose env + wait. Plan picks one.
- Click History icon di header → Riwayat sheet opens
- Most recent snapshot row visible (timestamp formatted in id-ID)
- Open kebab on that row → "Name this version"
- Inline input appears → type "QA Named ${Date.now()}" → Enter
- Row now shows the name as primary line + timestamp below
- "Remove name" via kebab → row reverts to timestamp-only

### 3.4 `sp3-document-comment.spec.ts`
- Login + navigate to seeded doc
- Type a sentence like "Pilih saya untuk komentar"
- Select text via Playwright (`page.locator('.ProseMirror').selectText('Pilih saya')` pattern; may need keyboard or mouse-drag fallback)
- BubbleToolbar appears → click Komentar button (MessageSquarePlus icon)
- InlineCommentComposer opens → type "Komen pertama" → Enter
- Toggle CommentsPanel via MessageSquare header button
- Panel shows 1 active thread with body "Komen pertama"
- Click thread anchor quote → editor scrolls back to the marked range (assert focus or selection)
- Reply: type "Balasan QA" di "Balas…" input → Enter
- Reply nested under top, visible in panel
- Click 👍 chip in picker (smile-plus → emoji picker) on the top comment → chip "👍 1" appears with reacted_by_me styling
- Hover chip → tooltip mentions e2e_admin username (use `title` attribute assertion)

### 3.5 `sp3-document-published.spec.ts`
- Login as e2e_biasa
- Navigate to /sp3/workspaces/:e2e-ws/document/:e2e-doc
- Assert NOT the editor (`page.locator('.ProseMirror')` not present in editable mode)
- Assert PublishedView empty state or fallback message present ("Belum ada versi yang dipublikasikan" or similar)
- Logout via header user menu → back to login

## 4. Fixtures — `cmd/seed-e2e/main.go` extensions

Existing `seed-e2e` creates `e2e_admin` (superadmin). Extend to also provision:

```
1. User: e2e_biasa (password e2epass123, must_change_password=false)
   - Same shape as e2e_admin (partner + user + bcrypt hash)
   - NOT added to core.superadmin group — plain user
2. Workspace: "E2E Workspace" (slug "e2e-workspace")
   - Created with e2e_admin as creator → auto-assigns admin_sp3 role
   - Idempotent: SELECT by slug first, skip create if exists
3. Role assignment: sp3_workspace_role_assignment row
   - workspace_id = E2E Workspace
   - principal_type='user', principal_id=e2e_biasa.id, role='user'
4. Document: "E2E Document" in E2E Workspace
   - type='sop', created_by=e2e_admin
   - Empty content (Yjs state cache stays empty)
   - Idempotent: SELECT by (workspace_id, title) first
```

Seed expose fixture IDs via stdout (or env file) so tests can read them:
```
seed-e2e: e2e_workspace_id=<id> e2e_document_id=<id> e2e_biasa_id=<id>
```

Tests read these via `process.env.E2E_WORKSPACE_ID` etc., or by querying `/api/v1/sp3/workspace?slug=e2e-workspace` after login. Plan picks the cleaner option.

Idempotency: re-running seed-e2e on a populated DB updates no-op state (passwords refreshed, role reassigned via ON CONFLICT).

## 5. Helpers

Extract `web/tests/helpers/auth.ts`:
```ts
export async function loginAs(page: Page, username: string, password: string): Promise<void>
```

Other shared helpers (e.g. waitForEditorReady, navigateToSeededDoc) live inline per-spec until duplicate appears in 2+ files — then extract.

## 6. Run target

Add to `Makefile`:

```makefile
seed-e2e:
	go run ./cmd/seed-e2e

# Full E2E loop: db + sidecar + build embedded frontend + seed + Go server + Playwright.
# Stops the Go server it spawned via trap on exit.
e2e-full: db-up collab-up web-embed seed-e2e
	@echo "Starting Go server in background"
	@(go run ./cmd/server &); echo $$! > /tmp/dms2-e2e-server.pid
	@sleep 3
	@cd web && npm run test:e2e; ret=$$?; \
	  kill `cat /tmp/dms2-e2e-server.pid` 2>/dev/null; \
	  rm -f /tmp/dms2-e2e-server.pid; \
	  exit $$ret
```

Plus README update with the 1-line command.

## 7. Stability concerns

- **Yjs save latency:** `onStoreDocument` fires on each change; `STATE_CACHE_SECONDS_BATCH=30` is the cache refresh, but the op-log row appears immediately. Reload should read content via load endpoint that replays op log. A 2s wait should be safe.
- **BubbleToolbar timing:** Tippy.js animates in ~100ms; Playwright's `click()` waits for actionable.
- **CommentsPanel mount:** Sheet → docked panel; React's useQuery `enabled: open` only fires on open. Click toggle then wait for first comment row.
- **Single worker:** prevents DB collision but means total run time = sum, not max.

## 8. Out-of-scope (deferred)

| Item | Why deferred |
|---|---|
| Multi-tab presence dedup | Needs 2 contexts, comparison assertions |
| Realtime sync (typing in A appears in B) | Timing-sensitive, flaky |
| Diff highlight visual | DOM color assertions are brittle |
| Quota fallback (6th editor → viewer) | Needs 5+ user contexts |
| Workflow transitions | F8/F9 not built |
| User-biasa hard-deny edge cases | Mixed with F10 visibility, defer to F10 work |

These get their own spec when their backing feature lands or when smoke proves a regression we missed.

## 9. Estimation

| Phase | Tasks | Effort |
|---|---|---|
| 1. Extend seed-e2e (user, workspace, doc, role) | 4 SQL + Go writes | 1-2 jam |
| 2. Helpers (loginAs, env-via-ID resolution) | small file | 30 min |
| 3. Spec: CRUD | 1 spec, ~40 lines | 30 min |
| 4. Spec: Editor type+persist | 1 spec, ~30 lines + Yjs wait tuning | 1 jam |
| 5. Spec: Snapshot rename | 1 spec, ~50 lines incl internal API call | 1-2 jam |
| 6. Spec: Comment thread + reaction | 1 spec, ~70 lines (heaviest) | 2 jam |
| 7. Spec: Published view as e2e_biasa | 1 spec, ~25 lines | 30 min |
| 8. Makefile target + README | small | 30 min |
| 9. Run + fix flakies | iterative | 1-3 jam |
| **Total** | | **~8-11 jam** |

Pas untuk 1 hari kerja fokus.

## 10. Open items for plan

- **Snapshot trigger method**: lewat internal API (faster) atau `AUTO_SNAPSHOT_QUIET_MS=3000` env + sleep (more realistic). Plan picks. Default lean: internal API call from test, faster and deterministic.
- **Fixture ID exposure**: stdout parse vs API lookup. Plan picks. Default: API lookup (`GET /sp3/workspace?slug=...`) — keeps fixtures self-locating, no env passing.
- **e2e_biasa workspace membership**: confirm `principal_type='user'` with `role='user'` is enough for canRead (yes, per code).
- **Doc archive button location**: kebab in workspace doc list or in doc page? Verify against current UI; spec lines reflect actual flow.
