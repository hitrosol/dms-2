# SP3 — Diagram Embed (F6) Design

**Date:** 2026-05-25
**Branch target:** `SP3-diagram-mermaid` (Phase 1) → merge ke `SP3`
**Status:** Approved, ready for implementation plan

## Goal

Tambahkan kemampuan embed diagram ke dalam SP3 document editor. Mendukung **3 jenis driver** (Mermaid, Excalidraw, Drawio) lewat satu framework `DiagramNode` yang extensible, **dirilis bertahap** (Phase 1 Mermaid → Phase 2 Excalidraw → Phase 3 Drawio).

Spec ini menjelaskan arsitektur untuk ketiganya, tapi **scope implementasi hanya Phase 1 (Mermaid)**. Phase 2 & 3 dapat plan terpisah dengan spec turunan jika ada perubahan UX/kontrak.

## Non-goals (Phase 1)

- Export diagram ke gambar (PNG/PDF) — tunggu Phase 2 platform `attachment` module.
- Versi diagram terpisah (rollback diagram tanpa rollback dokumen) — cukup pakai snapshot dokumen yang sudah ada.
- Komentar inline di dalam isi diagram (bukan di sekitarnya) — diagram node bersifat `atom`, tidak punya text range internal. Komentar bisa di-attach di paragraph sekitarnya.
- Visual regression test untuk SVG rendering — terlalu rapuh.
- Mobile responsive polish penuh (stacked layout cukup).
- Markdown shortcut auto-convert (` ```mermaid ` → diagram node) — defer ke Phase 2.

## Background

SP3 document editor saat ini sudah punya:
- TipTap dengan custom node (Image, Comment mark, dll)
- Y.js + Hocuspocus collab via `useCollabAwareness` (sudah ada per-user dedup; field `editingDiagramId` baru akan ditambahkan untuk lock)
- Snapshot per dokumen (ProseMirror JSON tersnapshot otomatis)
- SlashCommand menu, BubbleToolbar
- PublishedView read-only (schema parallel di `publishedExtensions.ts`)

Diagram embed adalah fitur F6 di roadmap SP3 Phase 1. User pilih Mermaid + Excalidraw + Drawio (ketiganya), dengan phasing Mermaid dulu.

## Architecture

### Framework "DiagramNode" generic

```
TipTap Document
  └── DiagramNode (custom node, type="diagram", atom, draggable)
        ├── attrs: { diagramId, kind, source, version }
        ├── NodeView (React)
        │     ├── Mode "view": render preview (read-only)
        │     └── Mode "edit": load driver chunk → editor + preview side-by-side
        └── Drivers (lazy, satu file per kind)
              ├── drivers/mermaid.tsx    ← Phase 1
              ├── drivers/excalidraw.tsx ← Phase 2
              └── drivers/drawio.tsx     ← Phase 3
```

**Prinsip:**
- 1 TipTap node type, 1 schema, 1 Y.js sync path. Diagram baru = tambah driver, tidak sentuh editor core.
- Setiap driver export interface seragam: `{ View, Editor, validate?, defaultSource, label, icon }`.
- Insertion: slash command `/diagram` → submenu pilih kind.
- Lock: pakai existing `useCollabAwareness`. Tambah field `editingDiagramId` di awareness state.
- Published view: NodeView yang sama, force mode "view".

### Komponen frontend baru (Phase 1)

```
web/src/modules/sp3/documents/editor/diagram/
  ├── DiagramNode.ts              ← TipTap Node extension (schema, attrs, parseHTML, renderHTML)
  ├── DiagramNodeView.tsx         ← React NodeView (view/edit mode + lock awareness)
  ├── DiagramSlashItem.ts         ← Daftarin di SlashCommand sebagai item "Diagram"
  ├── DiagramKindPicker.tsx       ← Submenu pilih kind (Phase 1: Mermaid only)
  ├── drivers/
  │     ├── types.ts              ← interface DiagramDriver
  │     ├── registry.ts           ← Map<kind, lazy(() => import('./<kind>'))>
  │     └── mermaid.tsx           ← Driver Mermaid (View + Editor + validate)
  └── DiagramLockBanner.tsx       ← Banner "Sedang diedit oleh …" + read-only overlay
```

### Backend

**Nothing.** Diagram source disimpan sebagai TipTap node attribute di ProseMirror JSON, sync otomatis lewat Y.js + snapshot existing. Tidak ada tabel baru, endpoint baru, migration, atau perubahan handler.

## Data model

### TipTap node schema (Phase 1, locked)

```ts
DiagramNode = {
  name: 'diagram',
  group: 'block',
  atom: true,                    // tidak punya isi text
  draggable: true,
  attrs: {
    diagramId: { default: null }, // UUID v4, generate saat insert
    kind:      { default: 'mermaid' }, // 'mermaid' | 'excalidraw' | 'drawio'
    source:    { default: '' },        // text source per kind
    version:   { default: 1 },         // schema version per-kind
  },
  parseHTML: [{ tag: 'div[data-diagram-id]' }],
  renderHTML: ({ HTMLAttributes }) => [
    'div',
    {
      'data-diagram-id': HTMLAttributes.diagramId,
      'data-kind':       HTMLAttributes.kind,
      'data-source':     HTMLAttributes.source,
      'data-version':    HTMLAttributes.version,
    },
    0,
  ],
}
```

### Kenapa `source` cukup string flat

- Y.js sync gratis untuk string scalar.
- Mermaid: source text natural.
- Excalidraw (Phase 2): `JSON.stringify(elements)` — scene Excalidraw simple <50KB tipikal.
- Drawio (Phase 3): XML mxGraph text-based.
- Future: kalau scene Excalidraw membesar, driver bisa pindah ke attachment storage (Phase 2 platform module) dengan attr `source = "attachment://<id>"` — kontrak attribute tetap.

### Size cap

- Hard cap **64KB per node attr `source`**, di-enforce di TipTap node `addAttributes` transform: truncate + warning toast.
- Alasan: Y.js update message besar bikin sync lag; juga lindungi DB row size.
- Cap bisa di-override per driver di Phase 2 (Excalidraw boleh 256KB di driver-nya).

## UX (Phase 1 — Mermaid)

### Insertion

- Slash command `/diagram` → submenu `DiagramKindPicker` daftar kind tersedia.
- Phase 1: hanya entry "Mermaid". Phase 2/3 tambah "Excalidraw" & "Drawio" otomatis dari `registry`.
- Pilih kind → insert `DiagramNode` dengan `defaultSource` driver, langsung masuk **edit mode**.

### View mode (default)

- Card border tipis, render diagram saja (SVG dari `mermaid.render()`).
- Hover → tampil mini-toolbar atas-kanan: **Edit / Hapus / Salin kode**.
- Klik di luar card = stay in view mode (tidak auto-edit).

### Edit mode

- Klik **Edit** → node expand: 2 kolom side-by-side
  - **Kiri:** textarea Mermaid source (font monospace, plain textarea Phase 1; syntax highlight CodeMirror jadi pertimbangan Phase 2)
  - **Kanan:** preview live (re-render debounced 300ms)
- Header strip: judul "Mermaid diagram" + tombol **Selesai** (Esc juga release).
- Save: perubahan `source` di-push ke Y.js setiap debounce (sama seperti editor utama).
- Selesai → collapse + release lock.

### Mobile (<768px)

- Stacked: source di atas, preview di bawah.
- Layar sangat kecil: toggle tab "Kode | Preview".

### Error syntax

- `mermaid.parse(source)` throw → preview pane tampil banner merah:
  ```
  ⚠️  Sintaks Mermaid tidak valid
  Line 3: Expected ARROW_POINT, got 'foo'
  ```
- Source tetap di textarea — user bisa fix.

### Empty source

- Insert default → langsung edit mode, tidak save kosong.
- User hapus semua text → preview pane tampil placeholder "Tulis kode Mermaid di kiri…".
- Save dengan empty diperbolehkan (user mungkin sengaja blank).

### View mode dengan source rusak

- Card error inline: "⚠️ Diagram tidak valid — klik Edit untuk perbaiki". **Tidak crash document.**

## Collab lock

### Mekanisme

- Pakai existing `useCollabAwareness` (sudah ada untuk per-user dedup).
- Tambah field di awareness state: `editingDiagramId: string | null`.
- User A klik **Edit** → push awareness `{ editingDiagramId: <node.diagramId> }`.
- Sebelum push: cek apakah user lain (peer awareness) sudah punya field `editingDiagramId === <node.diagramId>`. Kalau ya, tampil banner kuning "Sedang diedit oleh X, mohon tunggu" + tombol Edit disabled.
- User B di tab lain lihat node A masuk mode edit (via awareness change listener) → display overlay "✏️ Sedang diedit oleh Foo" di atas preview, tombol Edit disabled.

### Release

- User A klik **Selesai** / **Esc** / **close tab** / **30 detik idle** (no source change).
- Awareness disconnect cleanup gratis (~5s) handle force-close / network drop.
- `diagramId` = stable UUID v4 di-generate saat insert (simpan di attrs), bukan TipTap pos.

### Edge cases

- **Race condition** (2 user klik Edit hampir bersamaan): yang awareness commit duluan di local Y state = menang. Yang lain langsung lihat lock banner. Akan di-test E2E.
- **Self-lock** (user A buka 2 tab, edit di tab 1 lalu tab 2): tab kedua lihat lock dari tab pertama (clientID Y.js beda per tab). Acceptable — user pilih satu tab.

## Published view

- `publishedExtensions.ts` daftar `DiagramNode` (sama seperti editor schema).
- `DiagramNodeView` force mode "view" di PublishedView (props `readOnly={true}`), tidak render tombol Edit/Hapus.
- Driver Mermaid lazy-loaded sama seperti editor (user biasa juga download chunk ~500KB, sekali, cached).

## Snapshot & diff

- Snapshot dokumen (existing) menyimpan ProseMirror JSON → diagram source ikut tersnapshot otomatis. Restore → diagram kembali ke state lama. **No work.**
- Diff highlight (existing per-author): perubahan attr `source` terhitung di level node attr change. Tampilkan border node berwarna author terakhir.

## Komentar interaksi

- CommentMark di-attach ke text range. Diagram = atom node, tidak punya text internal → komentar tidak bisa di-attach ke isi diagram.
- Komentar tentang diagram bisa di-attach ke paragraph sekitarnya (existing behavior).
- Akan didokumentasikan sebagai limitation Phase 1 di README.

## Driver interface (untuk Phase 2 & 3)

```ts
// drivers/types.ts
export interface DiagramDriver {
  kind: string;                         // 'mermaid' | 'excalidraw' | 'drawio'
  label: string;                        // "Mermaid" — untuk KindPicker
  icon: React.ComponentType;            // ikon di KindPicker
  defaultSource: string;                // source awal saat insert
  validate?(source: string): { ok: true } | { ok: false; error: string };
  View: React.ComponentType<{ source: string; version: number }>;
  Editor: React.ComponentType<{
    source: string;
    version: number;
    onChange: (source: string) => void;
    onClose: () => void;
  }>;
  maxSourceBytes?: number;              // override default 64KB
}
```

### registry.ts

```ts
const drivers = {
  mermaid:    () => import('./mermaid'),
  // excalidraw: () => import('./excalidraw'), // Phase 2
  // drawio:     () => import('./drawio'),     // Phase 3
};
```

### Phase 2 (Excalidraw)

- Tambah `excalidraw: () => import('./excalidraw')` di registry.
- Driver Excalidraw: `View` render preview SVG (Excalidraw `exportToSvg`), `Editor` mount `<Excalidraw>` dengan onChange → debounce → set attr `source = JSON.stringify(elements)`.
- Awareness lock pakai mekanisme sama.
- **Tidak sentuh:** node, slash, lock, published view, snapshot, diff.

### Phase 3 (Drawio)

- Driver Drawio: `View` render iframe ke `https://embed.diagrams.net/?embed=1` dengan postMessage load XML. `Editor` sama tapi editable + listener save → set attr `source = xml`.
- CSP allowance untuk `frame-src embed.diagrams.net` ditambah saat Phase 3 mulai.

## Copy-paste

- TipTap copy diagram node → paste di doc lain: bekerja (attrs ikut).
- `diagramId` jangan duplicate — paste handler regenerate UUID baru kalau detect duplicate ID di doc tujuan (cegah lock conflict palsu).

## Driver loading failure

- `import('./drivers/mermaid')` chunk gagal load (offline, CDN down) → NodeView fallback card:
  ```
  Driver Mermaid gagal dimuat. Cek koneksi & refresh.
  [tombol Coba lagi]
  ```
- Source aman, hanya rendering gagal.

## Testing strategy

### Backend
Nothing.

### Frontend unit (Vitest)
- `drivers/mermaid.tsx` → `validate(source)` return `{ok, error?}` benar untuk: syntax valid (flowchart sederhana), syntax invalid (token salah), empty string (ok).
- `DiagramNode.ts` → schema serialization roundtrip: insert node dengan attrs → toJSON → fromJSON → attrs identik.
- `registry.ts` → lazy-load promise resolve & return shape `{View, Editor, validate, defaultSource}`.

### Frontend component (React Testing Library)
- `DiagramNodeView` view-mode → render preview, tidak ada textarea.
- `DiagramNodeView` edit-mode → klik Edit reveal textarea + preview, ketik trigger debounce, Esc collapse.
- `DiagramLockBanner` → render banner dengan nama user dari awareness mock.

### E2E (Playwright) — 2 spec baru

1. **`web/e2e/sp3-document-diagram-mermaid.spec.ts`** — single-user happy path
   - Buka dokumen, slash `/diagram` → pilih Mermaid → masuk edit mode
   - Ketik flowchart sederhana → preview pane render SVG (cek `<svg>` ada)
   - Klik Selesai → collapse ke view mode, SVG tetap
   - Reload page → diagram persist
2. **`web/e2e/sp3-document-diagram-lock.spec.ts`** — multi-user lock
   - 2 browser context, login user beda di workspace yang sama
   - User A insert diagram + klik Edit
   - User B refresh / wait awareness → lihat banner "Sedang diedit oleh A" + tombol Edit disabled
   - User A Selesai → banner User B hilang, tombol Edit enabled
   - User B Edit → bisa edit normal

### Tidak ditest
- Visual regression SVG.
- Network failure driver load (manual smoke).
- Mobile stacked layout (manual smoke).

### seed-e2e
Tidak ada perubahan. Pakai fixtures existing (admin + biasa user + workspace + doc).

### Smoke checklist manual sebelum merge

- [ ] Insert diagram via slash, ketik, lihat preview, Selesai, reload → state persist
- [ ] Open di tab kedua, edit di tab pertama, cek lock banner
- [ ] Restore snapshot dokumen yang berisi diagram → diagram balik ke state lama
- [ ] Buka PublishedView (user biasa) → diagram render read-only, tidak ada tombol Edit
- [ ] Network throttle "Slow 3G" + buka doc berisi diagram → driver chunk load (lambat tapi sukses)

## Risks

| Risk | Mitigation |
|---|---|
| Mermaid bundle besar (~500KB) bikin doc dengan diagram lambat load | Lazy-load + Vite code-split — tidak kena initial bundle. Sekali load di-cache. |
| Lock leak kalau awareness disconnect tidak fire | Y.awareness sudah handle disconnect (~5s). 30s idle timeout sebagai backup. |
| Race condition 2 user lock bersamaan | E2E test covers. Awareness commit order menentukan winner deterministically. |
| Mermaid breaking change antar versi | Pin version di package.json. `version: 1` di attrs untuk migrasi format kalau perlu. |
| Source 64KB cap kena di Excalidraw besar | Driver override `maxSourceBytes`. Phase 2 evaluasi attachment storage. |

## Open questions

Tidak ada. Semua axis sudah dijawab user.

## Implementation phasing

- **Phase 1 (this spec):** Framework `DiagramNode` + driver Mermaid + lock + published view + tests. Branch `SP3-diagram-mermaid`. Merge ke `SP3`.
- **Phase 2 (separate spec/plan later):** Driver Excalidraw. Branch `SP3-diagram-excalidraw`.
- **Phase 3 (separate spec/plan later):** Driver Drawio + CSP allowance. Branch `SP3-diagram-drawio`.

## References

- Editor: `web/src/modules/sp3/documents/editor/EditorChromeCollab.tsx`, `SlashCommand.tsx`, `BubbleToolbar.tsx`
- Collab: `internal/modules/sp3/document/collab_handler.go`, `yjs_codec.go`
- Awareness: existing `useCollabAwareness` hook (lihat memory [[session-2026-05-24-sp3-collab-perUserDedup]])
- Published view: `web/src/modules/sp3/documents/editor/PublishedView.tsx`
- Schema: `web/src/modules/sp3/documents/editor/extensions.ts` + `publishedExtensions.ts`
- Snapshot: `internal/modules/sp3/document/snapshot_int_test.go`
- Komentar: `web/src/modules/sp3/documents/comments/CommentsPanel.tsx`
- Prior session log: memory [[session-2026-05-24-pause]]
