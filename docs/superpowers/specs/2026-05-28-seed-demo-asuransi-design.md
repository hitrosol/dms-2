# Seed Demo Data — Asuransi (Client Presentation)

**Date:** 2026-05-28
**Branch:** `SP3-seed-demo`
**Goal:** Reset the environment and produce realistic insurance-industry demo data for a client presentation. Data must look natural: real workflow transitions, authentic audit trail, allocated document numbers, and embedded diagrams.

## Scope

A new idempotent seeding command `cmd/seed-demo` plus a `make seed-demo` target. It builds the full `document.Service` (same wiring as `module.go`) so all data flows through real service code paths — never hand-inserted snapshots/audit rows.

Out of scope: comments, acknowledgements, PDF imports, analytics fixtures. Not needed for this demo.

## Reset & Run Order

Body content and workflow transitions require the Hocuspocus sidecar (materialize/seed endpoints). Run order:

1. `docker compose down` then `docker compose up -d postgres` (fresh DB)
2. `make migrate`
3. `make seed` (bootstrap superadmin — kept for safety)
4. Start the Hocuspocus sidecar (needs `COLLAB_INTERNAL_TOKEN`)
5. `make seed-demo`

The command is idempotent (upsert by username / slug / title), so re-running is safe.

## Users & Partners (10, person-only)

Internal single-company app — every user is a `person` partner whose name equals the user's display name. No organization partners.

- 10 person partners with realistic Indonesian names, emails, basic person fields.
- 10 `core_user` rows, password `demo12345`, `must_change_password=false`.
- 1 user is `core.superadmin` **and** workspace `admin_sp3` (the presenter login).
- Distributed across 3 teams and workspace roles.

### Role / team distribution

| # | Role (workspace) | Team |
|---|---|---|
| 1 | admin_sp3 (+ core.superadmin) | Underwriting |
| 2,3 | approver | Klaim, Underwriting |
| 4,5 | reviewer | Pemasaran, Klaim |
| 6–10 | drafter / user | Pemasaran, Underwriting, Klaim (spread) |

All 10 are workspace members. Roles assigned via `sp3_workspace_role_assignment` (principal_type='user'); team membership via `sp3_team_member`.

## Workspace

- Name **"Asuransi Nusantara"**, slug `asuransi`.
- `dept_code` = NULL (empty) → numbers render as `SOP/2026/001`.
- `numbering_pattern` = default `{TYPE}/{DEPT}/{YYYY}/{NNN}`.
- 3 teams: **Pemasaran**, **Underwriting**, **Klaim**.

## Documents (12 — insurance themed)

3 types × 4 documents. Bodies are realistic TipTap JSON (headings, paragraphs, lists). Mermaid flow diagrams embedded in 3 documents.

| Type | Titles |
|---|---|
| **sop** | Akuisisi Nasabah Baru *(Mermaid: sales funnel)* · Follow-up Prospek · Proses Klaim Asuransi *(Mermaid: claim flow)* · Underwriting Polis |
| **kebijakan** | Perlindungan Data Nasabah · Anti-Fraud Klaim · Komisi Agen · Retensi Dokumen Polis |
| **juknis** | Pengisian Form SPAJ · Verifikasi Dokumen Klaim · Penggunaan Aplikasi Agen · Perhitungan Premi *(Mermaid: premium calc flow)* |

### Body format

Bodies are **TipTap / ProseMirror JSON** (not raw HTML) — the editor's content model. Headings are real semantic nodes (`heading` with `attrs.level` 1–3), rendering as Heading 1/2/3 in the editor. Available node/mark types (from `editor/extensions.ts`): heading (levels 1–3), paragraph, bold/italic/strike/code marks, bulletList, orderedList, taskList, blockquote, codeBlock, horizontalRule, link, table (+row/cell/header), image, columns layout, diagram (Mermaid).

### Document structure templates (baked into each doc)

Every document follows a baseline structure so they look like real controlled documents. H1 = title, H2 = sections.

- **SOP** (H1 title) → H2 sections: **Tujuan**, **Ruang Lingkup**, **Definisi**, **Prosedur** (orderedList of steps; Mermaid flow where noted), **Dokumen Terkait**.
- **Kebijakan** (H1 title) → H2 sections: **Dasar Kebijakan**, **Ruang Lingkup**, **Pernyataan Kebijakan** (bulletList), **Tanggung Jawab**, **Sanksi**.
- **Juknis** (H1 title) → H2 sections: **Pendahuluan**, **Persiapan**, **Langkah-langkah** (orderedList; Mermaid flow where noted), **Catatan Penting** (blockquote/table where relevant).

Content is realistic insurance-domain prose per title (not lorem ipsum). At least one document includes a table (e.g., Perhitungan Premi rate table) to showcase the table node.

### Diagrams

Mermaid only (renders client-side from `source` text; no baked preview needed). Node shape:
```json
{ "type": "diagram", "attrs": { "diagramId": "<uuid>", "kind": "mermaid", "source": "flowchart TD\n  A[...] --> B[...]", "version": 1, "width": null, "align": "left", "preview": "" } }
```
Excalidraw / Drawio are NOT seeded (require pre-baked SVG previews) — demoable live during the presentation.

### Status distribution (per type: 1 approved / 1 pending / 2 draft)

- **1 approved** per type → driven through full chain, gets a real document number.
- **1 mid-pipeline** per type → either `in_review` or `pending_approval`.
- **2 draft** per type.

Total: ~3 approved, ~3 in pipeline, ~6 draft.

## Data Flow (authentic, via service layer)

For each document:
1. `service.Create(ctx, wsID, drafterID, …)` — emits `document.create` audit. Actor = drafter (ctx carries `auth.WithUser`).
2. Seed body: call `codec.Seed(contentJSON)` → Yjs update binary → append to `sp3_document_yjs_update` (reuse the `UpdateBodyJSON` adapter from `module.go`). Then `searchSync.UpsertSearchText` so it appears in global search.
3. For non-draft docs, drive transitions via `service.TransitionDoc` with the correct actor per edge:
   - drafter: draft → in_review
   - reviewer: in_review → pending_approval
   - approver: pending_approval → approved
   Each call materializes state, writes a `transition` snapshot, allocates the document number (on first `approved`), and emits a `workflow.transition` audit row + (best-effort) email fan-out.

Actor identity per call is injected through context (`auth.WithUser`) so `audit_log.actor_user_id` and snapshot `taken_by` are correct — producing a natural multi-actor trail.

## Idempotency

- Users upserted by username; partners created only when the user is new.
- Workspace upserted by slug; teams by (workspace, name); members/roles `ON CONFLICT DO NOTHING`.
- Documents matched by (workspace_id, title). On re-run, a document that already exists is skipped for body re-seed and transitions to avoid duplicate snapshots/audit noise.

## Testing / Verification

- Run the full reset + seed flow against the dev DB.
- Verify in the UI: login as presenter, see workspace + 12 docs, open a Mermaid doc (diagram renders), open an approved doc (has document number + snapshot history), check the audit log surface shows create + transition entries with correct actors, confirm global search finds seeded body text.
- No automated test suite for the seed command itself (consistent with `seed-e2e`).
