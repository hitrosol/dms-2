# DMS-2 Platform

Modular monolith platform foundation (Go + React + Postgres) for building DMS, HRIS, ERP, RME, and other domain applications on a shared core.

See [`docs/superpowers/specs/2026-05-21-platform-core-mvp-design.md`](docs/superpowers/specs/2026-05-21-platform-core-mvp-design.md) for the full design spec.

## Status

**Phase 1 — Core MVP complete.** Single-tenant deployment. The platform provides identity, auth, RBAC, audit, settings, and a module framework.

**SP3 (DMS) — Plans 1 & 2 complete, collab feature in flight.** Workspaces, teams, document creation, TipTap rich-text editor with image upload and snapshots all merged to the `SP3` branch. The `SP3-collab` branch adds Yjs/Hocuspocus real-time co-editing — per-user editor quotas, auto-snapshots, per-author diff highlights — and is awaiting E2E coverage before merge.

## Quickstart (development)

```powershell
# 1. Start Postgres
docker compose up -d postgres

# 2. Run migrations
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
$env:PORT = "8080"
$env:ENV = "development"
$env:SESSION_COOKIE_SECURE = "false"
go run ./cmd/migrate up

# 3. Seed initial admin
$env:SEED_ADMIN_USERNAME = "admin"
$env:SEED_ADMIN_EMAIL = "admin@dms.local"
$env:SEED_ADMIN_NAME = "Admin Demo"
$env:SEED_ADMIN_PASSWORD = "changeme123"
go run ./cmd/seed

# 4. Start Go server (terminal 1)
go run ./cmd/server

# 5. Start Vite dev server (terminal 2)
cd web
npm install
npm run dev
```

Open <http://localhost:5173> and log in as `admin` / `changeme123`. You'll be forced to change password on first login.

## Collab (SP3 real-time editing)

Live editing for SP3 documents runs over a Hocuspocus sidecar (Node) that
shares the Postgres database with the Go server. Pull the SP3-collab branch
to use it.

```powershell
# 1. Start Postgres + the Hocuspocus sidecar
docker compose up -d postgres collab

# 2. Required env vars (in .env or shell)
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
$env:COLLAB_PG_PASSWORD = "dev_collab_pw_local"
$env:COLLAB_INTERNAL_TOKEN = "dev_collab_internal_token_local_32hex"
$env:COLLAB_MATERIALIZE_URL = "http://localhost:1235"

# 3. Migrate and seed (same as core)
go run ./cmd/migrate up
go run ./cmd/seed

# 4. Run Go server + Vite (two terminals)
go run ./cmd/server
cd web; npm run dev
```

Or just `make dev-collab` once env vars are set — it brings up Postgres,
the collab container, and the Go server.

### Sidecar tuning (optional)

| Env var | Default | What it does |
|---|---|---|
| `HEARTBEAT_INTERVAL_MS` | `10000` | How often the sidecar posts the authoritative editor-session snapshot to Go for reconciliation. Lower = faster leak recovery, more chatter. |
| `AUTO_SNAPSHOT_QUIET_MS` | `300000` | Per-doc debounce: a snapshot fires this many ms after the last `onChange`. Set to e.g. `10000` in dev to verify the auto-snapshot loop quickly. |
| `STATE_CACHE_UPDATES_BATCH` | `50` | Op-log entries between Yjs state-cache refreshes (affects load performance, not correctness). |
| `STATE_CACHE_SECONDS_BATCH` | `30` | Same, time-based ceiling. |
| `MENTION_DEBOUNCE_MS` | `15000` | Debounce before the sidecar propagates doc-body `@mention` diffs to Go for email processing. See [Comments — @mention](#comments--margin-layout--mention-f7-refreshed). |

Both are wired through `docker-compose.yml` — set them in your shell or
`.env` before `docker compose up` and they propagate.

### Notes for local dev

- **Vite proxy uses `127.0.0.1`, not `localhost`.** Node on Windows resolves
  `localhost` to `::1` first; Hocuspocus + Go both bind IPv4-only, which
  surfaces as `ECONNREFUSED` from `/collab` and `/api` proxies if you switch
  back to `localhost`.
- The `VITE_COLLAB_WS_URL` env (set in `web/.env.development`) points to
  `ws://localhost:5173/collab` so the browser WS goes through the Vite
  proxy. In a Docker / prod build, point it directly at the Hocuspocus host.
- Editor quota is 5 *unique users* per doc, not 5 connections — same user
  with multiple tabs only consumes one slot. See
  `internal/modules/sp3/document/repository.go:ClaimEditorSlot`.

## Diagram embed (Mermaid + Excalidraw + Drawio)

- Slash command `/diagram` → flat menu with **Mermaid**, **Excalidraw**, **Drawio** items (grouped).
- **Mermaid**: text source side-by-side editor + live preview (debounce 300ms). 64KB cap. ~600KB lazy chunk.
- **Excalidraw**: full-card canvas in blocking fullscreen modal + Save/Save&Exit/Close. 256KB cap. ~1MB lazy chunk.
- **Drawio**: iframe to `embed.diagrams.net` in blocking fullscreen modal + Save/Save&Exit/Close. 512KB cap. SVG snapshot cached for fast view mode. Drawio requires internet — editor loads from `embed.diagrams.net`; XML stays in the iframe sandbox (data tidak upload ke pihak ketiga). ~5KB driver + ~26KB DOMPurify (sanitize SVG).
- Source disimpan sebagai TipTap node attribute (sync via Y.js). Snapshot/restore inherits.
- Edit lock per node via awareness — user lain lihat banner kuning dan tombol Edit disabled.
- Resize handle (drag pojok kanan-bawah) + alignment (left/center/right) via toolbar.

Framework `DiagramNode` extensible — driver baru tinggal tambah file di `drivers/` + register di `registry.ts` + tambah icon di SlashCommand.

## Workflow state machine (F8/F9/F10)

- 5 states: `draft`, `in_review`, `pending_approval`, `approved`, `archived`.
- Role-gated transitions via workspace roles (`drafter`, `reviewer`, `approver`, `admin_sp3`). `admin_sp3` can do any transition.
- Each transition writes an immutable `sp3_document_snapshot` row (`kind='transition'`) capturing content + `workflow_status` + optional `transition_note` + author. Optimistic concurrency: handler rejects on stale status.
- **Edit lock (F9):** content editable in `draft`, `in_review`, `pending_approval`. Hocuspocus `decideMode` forces viewer-mode for `approved`/`archived` (server-enforced). Banner shown in editor.
- **Versioning:** approved snapshots are immutable v1, v2, ... "Revisi (Siklus Baru)" transition (approved → draft) starts a new revision cycle. `PublishedView` always renders the latest approved snapshot regardless of current `doc.status`.
- **Visibility gate (F10):** users with only the `user` role see the workspace doc list filtered to docs with ≥1 approved snapshot ever (`HasApprovedSnapshot`). `/document/{id}/load` for biasa returns 403 (routed client-side to `PublishedView`). Live Hocuspocus collab session is denied entirely for biasa.
- REST: `POST /api/v1/sp3/document/{id}/transition` (body `{to, note}`); `GET /api/v1/sp3/document/{id}/transitions` returns the legal next moves for the caller.

Unlocks downstream features F13 (ack), F14 (extended audit), F15 (workflow email notif), F16 (analytics).

## Auto-numbering (F11)

- Each workspace has a `numbering_pattern` (default `{TYPE}/{DEPT}/{YYYY}/{NNN}`) and optional `dept_code`. Pattern + dept_code are editable on the workspace Settings → General tab; a live preview renders the next SOP-of-this-year so the operator can see the shape before saving.
- Placeholders: `{TYPE}` (uppercased — `SOP` / `KEBIJAKAN` / `JUKNIS`), `{DEPT}`, `{YYYY}`, `{MM}`, and `{N}` / `{NN}` / `{NNN}` / `{NNNN}` (counter, padding follows the N-count). An empty `{DEPT}` collapses adjacent `/` or `-` separators so the rendered number stays clean.
- Counter is scoped to `(workspace, doc_type, year)` and stored in `sp3_numbering_counter`. The row is upserted with `ON CONFLICT DO UPDATE counter+1 RETURNING counter` inside the same transaction as the Approve transition — row lock serializes concurrent allocations. Counter resets implicitly when the `year` part of the key changes.
- The number is assigned on the **first** transition into `approved`. Once stamped, the value is sticky — later Revisi → Approve cycles keep the same `document_number`.
- Pattern is validated server-side at workspace Create/Update (`numbering.ValidatePattern`) — unknown placeholders and patterns without a counter token are rejected. The settings UI also surfaces a warning when `numbering_used=true` to flag that a pattern change won't re-number existing documents.

## Acknowledgement (F13)

- Per-user, per-approved-snapshot "sudah dibaca" ledger in `sp3_acknowledgement(user_id, snapshot_id, ack_at)` — primary key enforces one ack per (user, version). Ack rows attach to the actual approved snapshot, so the ledger is intrinsically versioned and CASCADE-drops with the snapshot or the user.
- REST under `/api/v1/sp3/document/{id}/ack`:
  - `GET` — returns the caller's ack status, the X/Y counter for the latest version, the acknowledged list + timestamps, the pending list of workspace members who haven't acked, and a chronological per-version breakdown with rolled-up counts.
  - `POST` — ack the latest approved snapshot; idempotent (re-ack returns the original `ack_at`).
  - `DELETE` — un-ack the latest approved snapshot; idempotent.
- Authorization is workspace membership — every role (drafter/reviewer/approver/admin_sp3/user) may ack. Returns 409 when the document has no approved version yet.
- UI:
  - `AckChip` — compact "N/M sudah baca" pill in the document header; hidden when there's no approved version yet, emerald-tinted with ✓ when the caller has acked the latest.
  - `AckButton` — prominent CTA at the bottom of the user-biasa published view; turns into a confirmation banner with timestamp + Batalkan once acked.
  - `AckPanel` — side sheet opened from the chip. Biasa users see only the acknowledged list; owners (drafter/reviewer/approver/admin_sp3) get three tabs — Sudah (with timestamps), Belum, and Per-versi (chronological with rolled-up counts, latest highlighted).

## Document templates (F12)

- Per-workspace template library plus three built-in **system templates** (`SOP Skeleton`, `Kebijakan Skeleton`, `Juknis Skeleton`) seeded via `go run ./cmd/seed-sp3-templates`. System rows have `workspace_id IS NULL` and are immutable through the app — only the seed command can update them.
- Workspace templates are CRUD-able by `drafter`/`reviewer`/`approver`/`admin_sp3`. Any workspace member can list and use them. System templates appear in every workspace's listing alongside its own.
- "Dokumen Baru" dialog is a 2-step flow: pick type + title → pick template (or "Dokumen Kosong"). On create the doc page applies the chosen `body_json` once via `editor.commands.setContent(...)`; y-prosemirror translates that into Yjs ops so the template propagates to all peers.
- Gallery at `/sp3/workspaces/{id}/templates` (sidebar workspace menu → **Template**) — type filter chips, search, "+ Template Baru" creates a workspace template and opens it in a single-user editor (`EditorChrome`). System cards open in a read-only preview dialog.
- REST: `GET/POST /api/v1/sp3/workspace/{wsID}/template`, `GET/PATCH/DELETE /api/v1/sp3/workspace/{wsID}/template/{tplID}`. Body validation rejects empty `body_json` or root-type ≠ `"doc"`. `type` ∈ {`kebijakan`, `sop`, `juknis`}.

## Audit log (F14)

SP3 mencatat setiap aksi pengguna (CRUD dokumen, transisi workflow, perubahan keanggotaan/role workspace, komentar, ack, template) ke tabel `sp3_audit_log` — lengkap dengan IP, user agent, dan metadata `{old,new}` untuk perubahan kecil. Logging sync best-effort: gagal insert audit tidak akan membatalkan aksi user.

REST: `GET /api/v1/sp3/audit?workspace_id=&document_id=&actor_user_id=&action=&action_prefix=&from=&to=&cursor=&limit=`. Permission tiered berdasarkan kombinasi filter:

| Scope filter | Allowed if |
|---|---|
| `document_id` | caller member of doc's workspace |
| `workspace_id` only | caller has drafter/reviewer/approver/admin_sp3 in workspace |
| `actor_user_id == caller` only | always (own activity) |
| No scope (global) | superuser OR admin_sp3 somewhere (auto-narrows to caller's admin workspaces) |

4 UI surface:
- **Per-document timeline**: ikon `History` di doc chrome → side panel
- **Per-workspace audit**: sidebar workspace menu → "Audit" → `/sp3/workspaces/:id/audit`
- **Global admin**: sidebar bawah "Audit Global" → `/sp3/audit`
- **Aktivitas saya**: UserMenu → "Aktivitas saya" → `/sp3/me/audit`

## Analytics dashboard (F16)

Dashboard ringkas dari data yang sudah ada — tidak ada instrumentasi baru, hanya agregasi SQL atas `sp3_document`, `sp3_document_snapshot`, `sp3_acknowledgement`, dan `sp3_audit_log`.

REST: `GET /api/v1/sp3/analytics/summary?workspace_id=&from=&to=`. Default time window: trailing 30 hari. Permission gated:

| Filter | Allowed if |
|---|---|
| `workspace_id` set | caller has drafter/reviewer/approver/admin_sp3 in workspace |
| No workspace_id (global) | caller is admin_sp3 in at least one workspace (auto-narrows to admin workspaces) |

2 UI surface:
- **Per-workspace**: sidebar workspace menu → "Analytics" → `/sp3/workspaces/:id/analytics`
- **Global admin**: sidebar bawah "Analytics Global" → `/sp3/analytics`

Metric yang ditampilkan: count by type/status, ack pending total, avg waktu draft → approved, approved per day, top approver, top kontributor, top pending ack, breakdown aktivitas per kategori, dan (global only) ack rate per workspace. Charts via recharts.

## Comments — margin layout + @mention (F7, refreshed)

Comments now live in a right-margin rail beside the text they reference (Google-Docs style). Click the comment toolbar icon to open a sidebar with the full list — filterable by status (`Semua` / `Open` / `Resolved`) and `Untuk saya` (mentions of the current user). Comments whose anchored text is deleted appear in the sidebar's **Original Content Deleted** section. Resolved comments disappear from the margin but remain in the sidebar.

### @mention

Type `@` in either the document body or any comment composer to mention a workspace member. The mention is a TipTap node, persisted in Yjs (document body) or in `body_json` (comments). Mentioned users see them in the sidebar's `Untuk saya` filter and receive an email notification (when SMTP is configured).

Multiple mentions to the same recipient within `EMAIL_COALESCE_WINDOW_SEC` (default 60s) collapse into a single summary email.

### Email infrastructure

The same outbox (`sp3_email_outbox`) + worker also serves future workflow emails (F15). Set `SMTP_*` env vars to enable delivery; with `SMTP_HOST` empty the worker logs `[email noop]` and marks rows as sent — useful for dev.

### Tunable env

| Var | Default | What it does |
|---|---|---|
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM`, `SMTP_TLS` | (see `.env.example`) | SMTP credentials. Empty `SMTP_HOST` = dev noop. |
| `EMAIL_WORKER_INTERVAL_SEC` | `5` | How often the worker polls the outbox. |
| `EMAIL_COALESCE_WINDOW_SEC` | `60` | Coalesce window before sending — also acts as a min-delay before any email leaves. |
| `MENTION_DEBOUNCE_MS` | `15000` | Sidecar debounce before propagating doc-body mention diffs to Go. Also listed in [Sidecar tuning](#sidecar-tuning-optional). |

## Workflow email notifications (F15)

When a document moves through the workflow, SP3 emails the next-step
stakeholders automatically. Reuses the same outbox + worker as @mention emails
— set `SMTP_HOST` to enable real delivery.

| Transition | Recipients |
|---|---|
| Draft → In Review | All reviewers in the workspace |
| In Review → Pending Approval | All approvers |
| Pending Approval → Approved | Drafter + all reviewers + all approvers |
| In Review → Draft (reject) | Drafter |
| Pending Approval → In Review (reject) | All reviewers |

The actor (user who clicked the transition button) is always excluded from
recipients. Notifications fire asynchronously after the transition commits;
errors are logged but never block the transition response.

### Tunable env

| Var | Default | What it does |
|---|---|---|
| `APP_BASE_URL` | `http://localhost:5173` | Base URL used in email links (`{base}/sp3/workspaces/{ws}/doc/{id}`). |

## Tests

```powershell
go test ./...                       # unit tests
go test -tags=integration ./...     # integration tests (requires Docker)
make seed-e2e                       # provision E2E fixtures (idempotent)
make e2e-full                       # full E2E loop (db + collab + build + test)
```

## Production build

```powershell
docker build -t dms-2:latest .
docker run -p 8080:8080 -e DATABASE_URL=postgres://... dms-2:latest
```

The Docker image builds React, embeds it into the Go binary, and ships a single binary alongside `migrate` and `seed` CLIs.

## Layout

| Path | Purpose |
|---|---|
| `cmd/server` | HTTP server entrypoint |
| `cmd/migrate` | Migration CLI (`up`, `status`) |
| `cmd/seed` | Initial admin bootstrap (idempotent) |
| `internal/platform/` | Cross-cutting: `db`, `log`, `config`, `crypto`, `httpserver`, **`modulekit`** |
| `internal/modules/core/` | Core module: `person`, `user`, `auth`, `session`, `group`, `permission`, `menu`, `setting`, `audit` |
| `internal/shared/` | Types shared across modules (`apierror`, `id`) |
| `web/` | React frontend (Vite + TS + Tailwind + TanStack Query) |
| `docs/superpowers/specs/` | Design specifications |
| `docs/superpowers/plans/` | Implementation plans |

## Adding a new module

A module implements `modulekit.Module`. Steps:

1. Create `internal/modules/<name>/` with `module.go` implementing the interface.
2. Add `migrations/0001_init.up.sql` + `.down.sql` for schema.
3. Declare `Permissions()`, `MenuItems()`, `Settings()`.
4. Add `import _ "dms-2/internal/modules/<name>"` to `cmd/server/main.go`.
5. Rebuild and redeploy. Migrations and registrations run on next boot.

See `internal/modules/core/` for a reference implementation.

## Key architectural decisions

- **Single-tenant per deployment** — no multi-tenancy in MVP
- **Compile-time modular monolith** — modules registered via blank import + `init()`, not runtime plugins
- **Shared schema, prefixed tables** — `core_users`, future `hris_employees`, etc. — FK across modules works naturally
- **Session-cookie auth** — Postgres-backed sessions, opaque 32-byte ID, HttpOnly + SameSite=Lax
- **String-coded permissions** — `<module>.<resource>.<action>`, registered by modules
- **Group DAG implication** — `admin implies user`, transitive closure resolved at session creation
- **Partner model** — `core_partner` is identity (person or organization), `core_users` adds login; a Partner can exist without a User

See the design spec for full rationale and trade-offs.

## PDF import + OCR (F17)

Bulk-import PDF dokumen perusahaan ke workspace. Setiap PDF jadi `sp3_document` biasa (tipe `kebijakan`/`sop`/`juknis`), body diisi oleh pipeline OCR async di background. PDF original disimpan sebagai attachment.

**OCR providers** (env-driven, pluggable):
- `mistral` — Mistral OCR API, output structured markdown, ~$1/1000 pages
- `claude` — Anthropic Claude vision, kirim PDF langsung
- `sumopod` — Sumopod (OpenAI-compatible vision); butuh `ghostscript` di image untuk render PDF→PNG

Default via `SP3_OCR_PROVIDER` (fallback `mistral`). Per-provider API key:

| Env | For |
|---|---|
| `MISTRAL_API_KEY` | Mistral OCR |
| `ANTHROPIC_API_KEY` | Claude |
| `SUMOPOD_API_KEY` + `SUMOPOD_BASE_URL` + `SUMOPOD_VISION_MODEL` | Sumopod |
| `SP3_IMPORT_MAX_PDF_MB` | Per-file size cap (default 50) |
| `SP3_IMPORT_WORKER_INTERVAL_SEC` | Poll interval (default 5) |
| `SP3_IMPORT_OCR_TIMEOUT_SEC` | Per-call timeout (default 300) |
| `SP3_IMPORT_OCR_MAX_ATTEMPTS` | Retry budget (default 3) |

**Pipeline:** native per-page text-extract (via `github.com/ledongthuc/pdf`) attempted first; pages without sufficient text get OCR fallback. Worker uses `FOR UPDATE SKIP LOCKED` for safe concurrent workers. Status: `pending` → `processing` → `completed` | `failed`. Failed rows retry with exponential backoff.

**UI:**
- Sidebar workspace menu → "Import PDF" → 2-step dialog (drag-drop multi-file → metadata batch + per-file override)
- Workspace Home → "Import PDF" button (alongside "Dokumen Baru")
- Document list → status badge ("Memproses" / "Antrian" / "OCR gagal")

**Search (F17 by-product):** Postgres FTS across native + imported docs via `tsvector` GENERATED columns. Search bar di workspace Home → `/sp3/workspaces/:id/search?q=`. Returns ranked results with `ts_headline` snippets.

Phase 2 (F18) akan menambahkan embeddings + RAG + AI chat di atas data ini.

## Export ke PDF

Export dokumen apa pun ke file PDF asli (bisa di-download), lengkap dengan watermark status workflow (`DRAFT` / `IN REVIEW` / `PENDING APPROVAL` / `APPROVED` / `ARCHIVED`).

- **Endpoints:**
  - `GET /api/v1/sp3/document/{id}/export.pdf` — export dokumen live (watermark = status dokumen saat ini). User `biasa` diblok (harus pakai versi published).
  - `GET /api/v1/sp3/document/{id}/snapshot/{sid}/export.pdf` — export versi/snapshot tertentu (watermark = status snapshot itu).
- **Mekanisme:** rendering dilakukan di sidecar collab via puppeteer (headless Chromium). Go me-materialize konten (live via Yjs codec, snapshot via `content_json` tersimpan), meng-inline gambar jadi data URI, lalu POST ke sidecar `POST /internal/render-pdf`. Hasil di-stream sebagai `application/pdf`.
- **Page furniture:** header = judul + nomor dokumen (F11, `—` kalau belum dialokasikan); footer = tanggal export + nama exporter + "Halaman X dari Y".
- **Fidelity node kompleks:** gambar di-inline; Drawio pakai cached SVG preview; Mermaid di-render di puppeteer dari source; Excalidraw pakai preview kalau ada, selain itu tampil placeholder; PDF embed jadi placeholder berlabel (tidak digabung ke PDF).
- **Audit (F14):** tiap export menulis `sp3_audit_log` dengan action `doc.export_pdf`.
- **UI:** tombol Export PDF di header dokumen + item "Export PDF" di tiap versi pada menu Riwayat versi.

Dependency baru: image sidecar kini menyertakan Chromium + `puppeteer-core` + `mermaid`.
