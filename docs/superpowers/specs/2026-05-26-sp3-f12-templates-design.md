# SP3 F12 — Template Library

**Date:** 2026-05-26
**Branch:** `SP3-templates` (from `SP3`)
**Status:** Spec — pending implementation plan

## Background

Saat ini user yang membuat document baru di SP3 selalu memulai dari halaman kosong. Tidak ada konsep template — tiap dokumen Kebijakan / SOP / Juknis ditulis dari nol. Akibatnya: format tidak konsisten antar dokumen, struktur dasar (Tujuan, Ruang Lingkup, Definisi, Prosedur, dll.) harus diketik ulang setiap kali.

F12 menutup gap ini dengan template library: koleksi dokumen pre-defined yang bisa digunakan sebagai starting point saat create document baru.

## Goals

1. User bisa pilih template saat buat document baru (selain "Blank").
2. Tiap workspace bisa punya template-nya sendiri (custom workflow internal).
3. System ship dengan default templates untuk Kebijakan / SOP / Juknis (3 minimal).
4. Drafter+ di workspace bisa CRUD template workspace; tidak ada cara dari app untuk modifikasi system templates.

## Non-goals

- "Save as template" dari kebab document existing — defer (user buat template baru lewat halaman gallery saja).
- Template variables / placeholders (`{{date}}`, `{{author}}`) — defer.
- Template versioning / history — template plain, edit langsung overwrite.
- Tag / category bebas selain Document Type — defer.
- Featured / pinned templates — defer.
- Cross-workspace template sharing (di luar system) — defer.
- Collaborative editing untuk template (Yjs) — template editor single-user; last-write-wins.

## Feature decisions

| Decision | Outcome |
|---|---|
| Sumber template | System (workspace_id=NULL) + workspace (workspace_id=N) |
| Isi template | Full TipTap JSON body — saat dipilih, doc baru di-create dengan body copy dari template |
| Permission CRUD workspace template | Drafter+ (drafter, reviewer, approver, admin_sp3). User-biasa tidak boleh |
| Permission CRUD system template | Read-only via app; managed via `cmd/seed-sp3-templates` seed script |
| Create-doc flow | 2-step dialog: pick template → title+type |
| Default template di picker | "Blank" (current behavior) |
| Management UI | Page `/sp3/workspaces/{id}/templates` — gallery + editor |
| Kategori | Filter by Document Type (kebijakan/SOP/juknis) — sama dengan existing |
| Body size cap | 256KB (lebih besar dari comment 64KB karena template = full doc) |
| Editor template | Reuse `EditorChrome` (non-collab) dengan extensions yang sama |

## Architecture — backend

### Migration `0013_document_template`

```sql
BEGIN;

CREATE TABLE sp3_document_template (
  id            BIGSERIAL PRIMARY KEY,
  workspace_id  BIGINT REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  -- workspace_id NULL = system template (read-only via app)
  name          TEXT NOT NULL,
  type          TEXT NOT NULL CHECK (type IN ('kebijakan','sop','juknis')),
  body_json     JSONB NOT NULL,
  created_by    BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_sp3_template_ws_type ON sp3_document_template (workspace_id, type);

COMMIT;
```

Down: `DROP TABLE sp3_document_template;`

### New package `internal/modules/sp3/template/`

```
template/
  model.go            — Template, CreateInput, UpdateInput types
  repository.go       — CRUD via pgx
  repository_int_test.go
  service.go          — Permission-gated CRUD + body size validation
  service_test.go     — Unit (mock roles)
  handler.go          — chi routes
```

### Service contract

```go
// internal/modules/sp3/template/model.go
type Template struct {
  ID          int64           `json:"id"`
  WorkspaceID *int64          `json:"workspace_id,omitempty"` // null = system
  Name        string          `json:"name"`
  Type        string          `json:"type"`
  BodyJSON    json.RawMessage `json:"body_json"`
  CreatedBy   *int64          `json:"created_by,omitempty"`
  CreatedAt   time.Time       `json:"created_at"`
  UpdatedAt   time.Time       `json:"updated_at"`
}

type CreateInput struct {
  Name     string          `json:"name" validate:"required,min=1,max=200"`
  Type     string          `json:"type" validate:"required,oneof=kebijakan sop juknis"`
  BodyJSON json.RawMessage `json:"body_json" validate:"required"`
}

type UpdateInput struct {
  Name     *string          `json:"name" validate:"omitempty,min=1,max=200"`
  Type     *string          `json:"type" validate:"omitempty,oneof=kebijakan sop juknis"`
  BodyJSON *json.RawMessage `json:"body_json"`
}
```

```go
// Service signatures
ListForWorkspace(ctx, workspaceID, callerID, typeFilter *string) ([]Template, error)
Get(ctx, templateID, callerID, workspaceContextID int64) (*Template, error)
Create(ctx, workspaceID, callerID int64, in CreateInput) (*Template, error)
Update(ctx, templateID, callerID, workspaceContextID int64, in UpdateInput) (*Template, error)
Delete(ctx, templateID, callerID, workspaceContextID int64) error
```

Permission gate (each method): caller must be drafter / reviewer / approver / admin_sp3 in `workspaceContextID` (or `workspaceID` for Create). `Get` allows system templates + workspace-member templates. `Update` + `Delete` refuse when `template.workspace_id IS NULL` (system templates immutable via app).

`ListForWorkspace` returns: union of system templates + workspace templates (filtered by `typeFilter` when provided). Caller passes its current workspace context (workspaceID); system templates always included.

Body JSON validation: same shape as `validateProseDoc` in `comment.Service` (root type "doc", non-empty content), with size cap 256KB.

### HTTP handler

```
GET    /api/v1/sp3/workspace/{ws}/template          — list (filter ?type=)
POST   /api/v1/sp3/workspace/{ws}/template          — create workspace template
GET    /api/v1/sp3/template/{id}                    — get one
PATCH  /api/v1/sp3/template/{id}                    — update workspace template (rejects system)
DELETE /api/v1/sp3/template/{id}                    — delete workspace template (rejects system)
```

`PATCH` and `DELETE` require workspace context — derived server-side from `template.workspace_id` (workspace template) or rejected (system template).

Mount via `module.go MountRoutes` inside the existing auth group.

### Document.Create wiring

Extend `internal/modules/sp3/document/model.go CreateInput`:

```go
type CreateInput struct {
  Title      string `json:"title" validate:"required,min=1,max=200"`
  Type       string `json:"type"  validate:"required,oneof=kebijakan sop juknis"`
  TemplateID *int64 `json:"template_id,omitempty"`
}
```

`document.Service.Create` flow:
1. Validate as before
2. If `TemplateID != nil`: load template via `template.Service.Get(ctx, *templateID, callerID, workspaceID)` (re-uses permission gate)
3. Materialize template body to initial Yjs state (use existing `codec.MaterializeFromJSON` or whatever sets up the doc's first Yjs update). Seed `sp3_document_yjs_update` with this initial state so the doc opens with template content.
4. Otherwise: empty doc (current behavior).

If `codec` doesn't have `MaterializeFromJSON`, add it: convert ProseMirror JSON → Yjs binary update via the same `tiptapSerializer` logic used by the collab sidecar (mirror pattern).

### Seed script

`cmd/seed-sp3-templates/main.go` — idempotent UPSERT by `(workspace_id IS NULL, name, type)`. Initial 3 templates:

- **SOP Skeleton** (type=sop): heading "Tujuan" + "Ruang Lingkup" + "Definisi" + "Prosedur" + "Referensi"
- **Kebijakan Skeleton** (type=kebijakan): heading "Latar Belakang" + "Pernyataan Kebijakan" + "Ruang Lingkup" + "Tanggung Jawab" + "Sanksi"
- **Juknis Skeleton** (type=juknis): heading "Tujuan" + "Sasaran" + "Langkah-Langkah" + "Output" + "Catatan"

Each template body is a `{type:"doc", content:[{type:"heading", attrs:{level:2}, content:[{type:"text", text:"Tujuan"}]}, {type:"paragraph"}, ...]}` JSON document.

Invoked manually: `go run ./cmd/seed-sp3-templates`. Idempotent — safe to re-run after editing.

## Architecture — frontend

### File layout

```
web/src/modules/sp3/templates/
  TemplateGalleryPage.tsx          — route /sp3/workspaces/{wsId}/templates
  TemplateEditorPage.tsx           — route /sp3/workspaces/{wsId}/templates/{tplId}
  TemplatePicker.tsx               — embedded in CreateDocumentDialog step 1
  TemplateCard.tsx                 — shared card UI for picker + gallery
  types.ts                         — Template, CreateTemplateInput, UpdateTemplateInput

web/src/api/sp3-template.ts        — listTemplates / get / create / update / delete

web/src/modules/sp3/documents/CreateDocumentDialog.tsx  — refactor to 2-step
web/src/app/shell/Sp3Sidebar.tsx                        — add "Templates" entry
web/src/App.tsx (or router file)                        — register 2 new routes
```

### Step 1: TemplatePicker

Card grid inside the existing `Dialog` content. Sections:

```
[Filter: Semua | Kebijakan | SOP | Juknis]

┌────────┐ ┌────────┐ ┌────────┐
│ Blank  │ │  ...   │ │  ...   │
│ (empty)│ │        │ │        │
└────────┘ └────────┘ └────────┘

System Templates
┌────────┐ ┌────────┐ ┌────────┐
│ SOP    │ │  Keb.  │ │ Juknis │
│Skeleton│ │Skeleton│ │Skeleton│
└────────┘ └────────┘ └────────┘

Workspace Templates
┌────────┐ ┌────────┐
│  ...   │ │  ...   │
└────────┘ └────────┘
```

- Card: name + type badge + 50-char preview from body_json (use `mention.ExtractSnippet` from F7 with limit 50)
- Selected card outlined blue, default = "Blank"
- "Lanjut →" button advances to Step 2

### Step 2: Title + Type

Same Input + Select as current `CreateDocumentDialog`:
- Type auto-filled from selected template, **read-only** when template != Blank
- Title field editable
- "← Kembali" button returns to Step 1
- "Buat" button calls `createDocument({title, type, template_id: selected !== 'blank' ? selected.id : undefined})`

### TemplateGalleryPage

Route: `/sp3/workspaces/{wsId}/templates`. Sections per spec Section 3 — system templates (read-only cards) + workspace templates (with kebab Edit/Duplicate/Delete).

"Template baru" button: opens TemplateEditorPage with a brand-new empty template (calls POST then navigates).

### TemplateEditorPage

Route: `/sp3/workspaces/{wsId}/templates/{tplId}`. Reuses `EditorChrome` (the non-collab variant) with content = template.body_json. Top toolbar adds:
- Input `nama template` (editable)
- Select `type`
- "Simpan" → PATCH
- "Batal" → navigate back

System templates: read-only banner + disable inputs / save button.

### Sidebar

Add a "Templates" link in the workspace context section of `Sp3Sidebar.tsx`. Visible to all workspace members; the gallery page itself gates write actions by role.

### API client `sp3-template.ts`

```ts
listTemplates(workspaceId: number, type?: string): Promise<Template[]>
getTemplate(id: number): Promise<Template>
createTemplate(workspaceId: number, input: CreateTemplateInput): Promise<Template>
updateTemplate(id: number, input: UpdateTemplateInput): Promise<Template>
deleteTemplate(id: number): Promise<void>
```

## Edge cases

| Kasus | Perilaku |
|---|---|
| User pilih template lalu template dihapus (race) | Service Create returns 404 → frontend redirect ke step 1 + toast |
| Body > 256KB | 400 response, frontend toast "Konten terlalu besar (max 256KB)" |
| Workspace dihapus | FK CASCADE → template workspace ikut hilang. System templates tetap |
| User workspace A akses template workspace B via ID | 403 forbidden |
| PATCH / DELETE system template | 403 "system template read-only" |
| Type berubah saat edit template | Allowed. Doc yang sudah pakai template tsb tidak terpengaruh (template hanya di-copy saat create, tidak ada reference link) |
| Concurrent edit template (2 admin) | Last-write-wins via `updated_at`. Acceptable trade-off |
| Empty body_json | 400 "body required" (`{type:"doc",content:[]}` allowed sebagai skeleton minimal — boleh tapi peringatan ringan, atau reject ketat? Spec: reject untuk konsistensi dengan comment validation) |
| Template name duplicate | Allowed (no unique constraint). UI optional warning |
| System seed re-run | UPSERT idempotent — bisa rerun aman |
| User-biasa coba GET /workspace/{ws}/template | 403 (drafter+ required) |
| User-biasa coba GET /template/{id} | 403 |

## Testing strategy

### Unit (Go)

- `template.Service` permission gate: user-biasa → forbidden; drafter → allow
- `template.Service` system template guard: drafter PATCH system → forbidden
- `template.Service` body validation: 256KB cap, root type "doc"

### Integration (Go, `+build integration`)

- Workspace A drafter creates 2 templates → list returns those + system seeds
- Workspace B drafter calls `GET /template/{ws-A-template-id}` → 403
- Reviewer PATCH workspace template → success
- Reviewer DELETE system template → 403
- `document.Service.Create` with valid `template_id` → resulting doc's initial Yjs state materializes to template body content

### E2E (Playwright)

Defer per pattern terakhir (comments, workflow-email, editor-layout semua skip E2E). Manual smoke menggantikan.

### Manual smoke (sebelum merge)

1. `go run ./cmd/seed-sp3-templates` → check `SELECT name, type FROM sp3_document_template WHERE workspace_id IS NULL`
2. Open workspace → "Document baru" → step 1 picker: Blank + 3 system templates muncul
3. Pilih SOP Skeleton → step 2 type=sop locked → input title "SOP Test" → Buat → doc terbuka dengan body sesuai template
4. Sidebar "Templates" → `/sp3/workspaces/.../templates`
5. "Template baru" → editor open empty → tambah heading + text → Simpan name "My Template" type=sop
6. Back ke gallery → "My Template" muncul di Workspace Templates section
7. Create doc lagi → step 1 picker: + "My Template" muncul juga
8. Edit "My Template" → modify body → save → create doc baru pakai template → konten sesuai edit
9. Delete "My Template" → confirm → hilang dari gallery
10. Coba akses system template editor → banner "read-only" + Simpan disabled

## Rollout — urutan commit di branch `SP3-templates`

1. Migration `0013_document_template` (up + down)
2. Template package: model + repository + repository_int_test
3. Template service + service_test (unit)
4. Template handler + wire ke `module.go`
5. `cmd/seed-sp3-templates` (3 system templates)
6. `document.CreateInput.TemplateID` + document.Service.Create flow update + integration test
7. Frontend API client `sp3-template.ts`
8. `TemplatePicker.tsx` + refactor `CreateDocumentDialog` ke 2-step
9. `TemplateGalleryPage.tsx` + route registration
10. `TemplateEditorPage.tsx` + route registration
11. Sidebar `Sp3Sidebar.tsx` — entry "Templates"
12. README touch — section "Templates (F12)"

Selesai → fast-forward merge ke `SP3`. Estimasi: ~12 commits, sedang.

## Open questions

Tidak ada saat penulisan. Catatan untuk reviewer:
- `codec.MaterializeFromJSON` may not exist yet. If absent, plan should include adding it (~30 lines mirroring the existing `tiptapSerializer.ts` in sidecar but going JSON→Yjs binary). Cost-acceptable.
- Body size cap 256KB — soft constraint, can be raised later if templates with images embedded grow.
