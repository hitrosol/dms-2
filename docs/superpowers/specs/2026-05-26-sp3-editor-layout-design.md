# SP3 Editor — Table dimension picker + Column layouts

**Date:** 2026-05-26
**Branch:** `SP3-editor-layout` (from `SP3`)
**Status:** Spec — pending implementation plan

## Background

Editor SP3 (TipTap collaborative) saat ini sudah punya extensi `Table` + `TableRow` + `TableCell` + `TableHeader`, tapi insertion lewat slash command hanya ada satu pilihan statis "Table 3×3" — user tidak bisa memilih jumlah baris/kolom saat insert. Ini berbeda dari pengalaman Notion / Odoo Knowledge yang punya grid picker (hover pilih ukuran).

Selain itu, editor belum punya konsep **column layout blocks**. Untuk membuat halaman dengan layout 2 kolom (mis. teks kiri + gambar kanan), user harus pakai tabel sebagai layout-hack — UX yang buruk dan tidak responsive di mobile.

## Goals

1. Slash command "Table" expose grid picker interaktif 8×8 untuk pilih ukuran saat insert.
2. Slash command tambahan: "2 columns", "3 columns", "4 columns" — insert block container N kolom.
3. Lebar tiap kolom bisa di-atur user via drag handle antara kolom; persist via Yjs.
4. Layout responsif: kolom auto-stack vertikal di viewport <640px.
5. Tidak break dokumen existing (no migration required — JSON content additive).

## Non-goals

- Nested column-in-column (YAGNI v1).
- Asymmetric width preset (30/70 button, sidebar layout). User drag manual.
- "Add column" / "remove column" mid-document operations — defer; user hapus block + insert ulang dengan jumlah berbeda.
- Header row default ON di table picker (default OFF; bisa toggle via existing cell context menu).
- Mid-edit column count change (mis. 3 → 4 columns dengan retain content).
- Print-friendly layout switch (cetak tetap horizontal flex).

## Feature decisions

| Decision | Outcome |
|---|---|
| Table picker grid size | 8×8 maksimum (cukup untuk 95% kasus). Klik cell di pojok max = 8×8 table. |
| Picker label format | Live update `"N × M"` di atas grid (mis. `"4 × 3"` saat hover) |
| Header row default | OFF — Notion convention. User bisa style row pertama secara manual |
| Picker trigger | Slash item "Table" → submenu/popover berisi picker. Esc / klik di luar = cancel |
| Column counts available | 2, 3, 4 — masing-masing slash item terpisah |
| Equal width default | Saat insert, semua kolom equal share (flex: 1 atau width attr null) |
| Column resize | Drag handle 6px antara kolom; clamp min 10% per kolom |
| Width persistence | Tersimpan sebagai `width` attr per `<column>` node — atomic update via Yjs |
| Mobile responsive | `@media (max-width: 640px)` → stack vertikal, drag handle hidden |
| Print | Tetap horizontal flex (`@media print` tidak override) |
| Nested column | Schema mencegah column inside column (`content: 'block+'` tapi block doesn't include columns recursively — see schema below) |

## Architecture — frontend

### File layout

```
web/src/modules/sp3/documents/editor/
  TableSizePicker.tsx           (new — grid picker component)
  layout/
    ColumnsNode.ts              (new — TipTap Node "columns")
    ColumnNode.ts               (new — TipTap Node "column")
    ColumnsNodeView.tsx         (new — React NodeView, flex layout, drag handle)
  SlashCommand.tsx              (modify — replace "Table 3×3", add 3 column items, support picker mode)
  extensions.ts                 (modify — register ColumnsNode + ColumnNode in editor + collab + published)
  index.css                     (modify — column flex/responsive + drag handle styles)
```

### TipTap node schema

```ts
// layout/ColumnsNode.ts
import { Node } from '@tiptap/core';

export const ColumnsNode = Node.create({
  name: 'columns',
  group: 'block',
  content: 'column{2,4}',        // exactly 2-4 columns; ProseMirror enforces
  defining: true,
  selectable: false,
  parseHTML() {
    return [{ tag: 'div[data-sp3-columns]' }];
  },
  renderHTML({ HTMLAttributes }) {
    return ['div', { ...HTMLAttributes, 'data-sp3-columns': '', class: 'sp3-columns' }, 0];
  },
  addCommands() {
    return {
      insertColumns: (count: 2 | 3 | 4) => ({ chain }) => {
        const columns = Array.from({ length: count }, () => ({
          type: 'column',
          content: [{ type: 'paragraph' }],
        }));
        return chain().insertContent({ type: 'columns', content: columns }).focus().run();
      },
    };
  },
});
```

```ts
// layout/ColumnNode.ts
import { Node } from '@tiptap/core';

export const ColumnNode = Node.create({
  name: 'column',
  // Block content but EXCLUDE 'columns' to prevent nesting.
  content: '(paragraph|heading|bulletList|orderedList|taskList|blockquote|codeBlock|horizontalRule|image|table|diagram|pdfEmbed)+',
  defining: true,
  selectable: false,
  attrs: {
    width: { default: null, parseHTML: (el) => {
      const v = el.getAttribute('data-width');
      return v ? Number(v) : null;
    }, renderHTML: (attrs) => attrs.width ? { 'data-width': String(attrs.width) } : {} },
  },
  parseHTML() {
    return [{ tag: 'div[data-sp3-column]' }];
  },
  renderHTML({ HTMLAttributes, node }) {
    const w = node.attrs.width as number | null;
    const style = w != null ? `flex: 0 0 ${w}%; min-width: 0;` : 'flex: 1 1 0; min-width: 0;';
    return ['div', { ...HTMLAttributes, 'data-sp3-column': '', class: 'sp3-column', style }, 0];
  },
});
```

(The explicit `content` whitelist on `column` excludes `columns` to prevent nesting. If you want to include other custom nodes later, add them to the union.)

### NodeView — drag handle interactivity

`ColumnsNodeView.tsx` uses TipTap's `NodeViewWrapper` + per-child handle. On `pointerdown` on handle:
- Capture `clientX` start, current widths of left + right column (sum)
- `pointermove`: compute delta as fraction of container width, update both columns' width attrs via `editor.commands.command(({ tr, state }) => { /* setNodeAttribute on both column nodes */ })`
- Clamp min 10% per column
- `pointerup`: release pointer capture

Width updates happen on every move (throttled to RAF) so collab peers see live drag (Yjs syncs atomic attr updates).

### TableSizePicker.tsx

Standalone React component, ~80 lines. State: hovered `{rows, cols}`. Render 8×8 grid of `<div>` cells. Mouse move tracks cell index. Click commits via `props.onPick(rows, cols)` then unmounts.

Used by SlashCommand: when user selects "Table" item, instead of running command immediately, the popup swaps content to render `<TableSizePicker onPick={(r,c) => editor.chain().focus().insertTable({rows:r, cols:c, withHeaderRow: false}).run()} onCancel={close} />`.

SlashCommand currently uses `command: (editor) => void`. To support picker mode without breaking other items, extend `SlashItem`:

```ts
interface SlashItem {
  title: string;
  keywords: string[];
  icon: LucideIcon;
  command?: (editor: Editor) => void;
  picker?: (editor: Editor, close: () => void) => ReactElement;
  separator?: boolean;
}
```

If `picker` is set, selecting the item replaces the menu content with the picker output instead of closing immediately.

### Slash command additions

In `SlashCommand.tsx` items array:

```ts
// Replace existing "Table 3×3" with:
{
  title: 'Table',
  keywords: ['table', 'tabel'],
  icon: TableIcon,
  picker: (editor, close) => (
    <TableSizePicker
      onPick={(rows, cols) => {
        editor.chain().focus().insertTable({ rows, cols, withHeaderRow: false }).run();
        close();
      }}
      onCancel={close}
    />
  ),
},

// Three new items, grouped under their own separator (after "Divider"):
{ title: '2 columns', keywords: ['column','col','layout','2col'], icon: Columns2,
  separator: true,
  command: (e) => e.chain().focus().insertColumns(2).run() },
{ title: '3 columns', keywords: ['column','col','layout','3col'], icon: Columns3,
  command: (e) => e.chain().focus().insertColumns(3).run() },
{ title: '4 columns', keywords: ['column','col','layout','4col'], icon: Columns4,
  command: (e) => e.chain().focus().insertColumns(4).run() },
```

(`Columns2`/`Columns3`/`Columns4` from `lucide-react`.)

### CSS (`web/src/index.css`)

```css
.sp3-columns {
  display: flex;
  gap: 12px;
  margin: 12px 0;
  align-items: stretch;
  position: relative;
}

.sp3-column {
  min-width: 0;
  /* width set inline via NodeView */
}

/* Empty column placeholder */
.sp3-column:has(> .ProseMirror-trailingBreak)::before {
  content: 'Ketik konten…';
  color: rgb(156 163 175);
  pointer-events: none;
}

/* Drag handle — rendered by NodeView as siblings between columns */
.sp3-column-handle {
  width: 6px;
  flex: 0 0 6px;
  background: transparent;
  cursor: col-resize;
  position: relative;
}

.sp3-column-handle:hover,
.sp3-column-handle.dragging {
  background: rgb(59 130 246 / 0.3);
}

/* Responsive: stack vertical on narrow viewport */
@media (max-width: 640px) {
  .sp3-columns {
    flex-direction: column;
  }
  .sp3-column {
    flex-basis: auto !important;
  }
  .sp3-column-handle {
    display: none;
  }
}
```

### Extensions registration

In `web/src/modules/sp3/documents/editor/extensions.ts`:

```ts
import { ColumnsNode } from './layout/ColumnsNode';
import { ColumnNode } from './layout/ColumnNode';

export const editorExtensions = [
  // ... existing ...
  ColumnsNode,
  ColumnNode,
  // ... rest ...
];

export function collabExtensions(opts) {
  return [
    // ... existing ...
    ColumnsNode,
    ColumnNode,
    // ... rest ...
  ];
}
```

(`publishedExtensions` derives from `editorExtensions` via filter, so picks up automatically.)

## Edge cases

| Kasus | Perilaku |
|---|---|
| User select content lintas kolom | ProseMirror default selection allows — copy/paste works, paste respects schema |
| Drag handle: kolom terlalu kecil | Clamp minimum 10% per kolom |
| Drag handle: neighbor terlalu kecil | Mirror — neighbor also clamp to min 10% |
| Click outside table picker grid | Hide picker, no insert |
| Backspace di kolom kosong pertama | ProseMirror default — merge with previous block. `defining: true` prevents container destroy |
| Delete seluruh content satu kolom | Kolom kosong tampilkan placeholder via CSS `::before` |
| Schema violation (mis. <2 kolom) | ProseMirror schema enforces `content: 'column{2,4}'` — operation refused atomically |
| Backward compat doc tanpa columns | Tidak ada perubahan render — nodes optional, hanya muncul kalau ada |
| User biasa read-only | NodeView renders, drag handle hidden via CSS (or render conditionally based on `editor.isEditable`) |
| Mobile <640px | Auto-stack vertikal, drag handle `display: none` |
| Print | Tetap horizontal — CSS tidak override flex di `@media print` |
| Snapshot diff vs prev approved | Existing snapshotDiff line-extractor walks all nodes — content per-column akan muncul sebagai sequential lines. Tidak ada special handling diff aware-of-columns (acceptable for v1) |
| Yjs collab — 2 user drag simultaneously | Last-write-wins per atomic attr update — minor jitter mungkin terlihat tapi tidak crash, dan state akan stabil saat keduanya release |

## Testing strategy

- **TypeScript** — `npx tsc --noEmit` clean after each commit
- **Manual smoke** sebelum merge:
  1. Slash → "Table" → hover di grid → label live update → klik cell (2,4) → tabel 2 row × 4 col tersisip tanpa header
  2. Slash → "3 columns" → 3 kolom equal width muncul
  3. Drag handle antara kolom 1-2 ke kanan → kolom 1 lebih lebar, kolom 2 menyempit
  4. Reload → width tetap (persist)
  5. Resize browser ke 500px → kolom stack vertikal
  6. Print preview → tetap horizontal
  7. Multi-tab collab: drag di tab A → tab B receive width update (Yjs)
  8. Edit content di salah satu kolom (paragraph + heading + image) → no crash, layout tetap
- **E2E (Playwright)** — `web/tests/sp3-document-layout.spec.ts`:
  - **Table picker**: open doc → slash → click "Table" → hover/click cell at (row=2, col=4) → assert `.tiptap table` has 2 rows + 4 cols
  - **3 columns insert**: slash → "3 columns" → assert 3 `[data-sp3-column]` di editor
  - **Width drag**: drag handle 100px to the right → assert kolom 1 punya `data-width` attr ≠ null, dan width-nya > 33% (lebih lebar dari equal share)
  - **Persistence**: reload → assert width attribute persists

## Migrations

Tidak ada — semua fitur frontend-only. Yjs doc state cache di Postgres tidak perlu diubah; node baru di-encode sebagai bagian dari content blob.

## Rollout — urutan commit di branch `SP3-editor-layout`

1. `TableSizePicker.tsx` standalone — render grid + label, no integration yet (visual only)
2. `SlashCommand.tsx` — extend `SlashItem` to support `picker?:` field; replace "Table 3×3" item with `picker:` mode using TableSizePicker
3. `layout/ColumnsNode.ts` + `layout/ColumnNode.ts` — schema only (no NodeView, no commands beyond `insertColumns`)
4. `layout/ColumnsNodeView.tsx` — flex layout render, NO drag handle yet
5. CSS — column gap, responsive media query, placeholder
6. Drag handle interactivity (pointer events + width attr updates + clamp + RAF throttle)
7. Slash command — add 3 column items (uses `insertColumns(n)` from step 3)
8. Register ColumnsNode + ColumnNode in `editorExtensions` AND `collabExtensions`
9. E2E spec `sp3-document-layout.spec.ts`
10. README touch — singkat tentang fitur layout baru

Selesai → fast-forward merge ke `SP3`. Estimasi ~10 commits, kecil-sedang.

## Open questions

Tidak ada saat penulisan. Catatan untuk reviewer:
- ColumnNode `content` whitelist eksplisit (paragraph, heading, list, dll) untuk mencegah nesting columns-in-columns. Kalau di masa depan ingin add custom node baru ke document (mis. "callout"), perlu update whitelist ini juga atau pakai pendekatan `content: 'block+'` dengan ProseMirror schema constraint lain.
- Drag handle render: pilih implementasi via NodeView React rendering (siblings between columns) atau via ProseMirror plugin yang inject decorations. Spec menyebut "siblings via React" untuk simplicity — plan akan pilih ini.
