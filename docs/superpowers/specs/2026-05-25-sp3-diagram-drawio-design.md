# SP3 — Diagram Embed Phase 3 (Drawio) Design

**Date:** 2026-05-25
**Branch target:** `SP3-diagram-drawio` → merge ke `SP3`
**Status:** Approved, ready for implementation plan
**Parent specs:**
- `docs/superpowers/specs/2026-05-25-sp3-diagram-embed-design.md` (Phase 1 framework)
- `docs/superpowers/specs/2026-05-25-sp3-diagram-excalidraw-design.md` (Phase 2 pattern)

## Goal

Tambahkan Drawio sebagai driver ketiga (final) di framework `DiagramNode`. Drawio editor di-embed via iframe ke `embed.diagrams.net`. Source XML disimpan, plus SVG snapshot di-cache untuk render cepat di view mode. Semua framework features (lock, resize, align, snapshot) inherit otomatis.

## Non-goals (Phase 3)

- Self-host drawio webapp — depends on internet to `embed.diagrams.net`. Self-host (~30MB) ditunda; bisa di-evaluate kalau offline use case muncul.
- Interactive drawio in view mode (zoom/pan) — static SVG snapshot saja. Live drawio re-mount mahal per-view.
- Real-time multi-user collab dalam drawio canvas — out of scope; per-node lock (Phase 1) sudah cukup.
- Drawio library import (shape libraries community) — pakai default drawio shapes.
- Image embed dalam drawio diagram — defer ke attachment module (Phase 2 platform).

## Background

Phase 1 (Mermaid) + Phase 2 (Excalidraw) sudah merged. Framework `DiagramNode` siap menerima driver baru:
- `DiagramDriver` interface stabil (kind, label, iconName, defaultSource, View, Editor, validate?, maxSourceBytes?)
- `registry.ts` lazy loader — Phase 3 = uncomment `drawio: () => import('./drivers/drawio')`
- `DiagramNodeView` kind-agnostic — lock, resize, align, toolbar inherit
- `KIND_MAX_BYTES` per-kind cap — Phase 3 bumps drawio to 512KB
- Flat slash menu — Phase 3 tambah 1 entry "Drawio"

Yang BARU di Phase 3 (vs Phase 2):
- Schema attr baru: `preview: string` — SVG snapshot dari drawio, di-render di view mode. Mermaid/Excalidraw tidak pakai (their View render dari source).
- Iframe protocol: drawio embed mode via postMessage JSON.
- DOMPurify dependency: sanitize SVG preview sebelum render via `dangerouslySetInnerHTML`.

## Architecture

### Files

**New:**
```
web/src/modules/sp3/documents/editor/diagram/
  └── drivers/
        └── drawio.tsx        ← NEW: View (DOMPurify(preview) + innerHTML), Editor (iframe + postMessage protocol)
```

**Modified:**
- `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts` — add `preview: string` attr (default `''`), bump `KIND_MAX_BYTES.drawio` to 512KB.
- `web/src/modules/sp3/documents/editor/diagram/registry.ts` — uncomment drawio loader.
- `web/src/modules/sp3/documents/editor/SlashCommand.tsx` — add "Drawio" item after Excalidraw.
- `web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx` — minor: types update if needed for `preview` attr (likely no change — drivers ignore unknown attrs).
- `web/src/modules/sp3/documents/editor/diagram/drivers/excalidraw.tsx` — same.
- `web/package.json` — add `dompurify` + `@types/dompurify`.
- `README.md` — update Diagram embed section.

**New E2E spec:**
- `web/tests/sp3-document-diagram-drawio.spec.ts`

**No backend changes.**

### Schema add

```ts
// DiagramAttrs extension
export interface DiagramAttrs {
  diagramId: string | null;
  kind: DiagramKind;
  source: string;       // drawio XML for drawio; Mermaid syntax for mermaid; Excalidraw JSON for excalidraw
  version: number;
  width: number | null;
  align: 'left' | 'center' | 'right';
  preview: string;      // NEW: SVG snapshot. Drawio uses this. Others ignore.
}
```

In `addAttributes()`, add:
```ts
preview: {
  default: '',
  parseHTML: (el) => (el as HTMLElement).getAttribute('data-preview') ?? '',
  renderHTML: (attrs) => (attrs.preview ? { 'data-preview': String(attrs.preview) } : {}),
},
```

`KIND_MAX_BYTES.drawio` → `512 * 1024`. Plugin clamps `source` to 512KB for drawio nodes (`preview` not clamped — auto-generated, trusted size).

### Driver shape (Drawio)

```ts
const driver: DiagramDriver = {
  kind: 'drawio',
  label: 'Drawio',
  iconName: 'Network',                  // Lucide network icon
  defaultSource: '<mxfile><diagram><mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/></root></mxGraphModel></diagram></mxfile>',
  validate: undefined,
  View: DrawioView,                     // DOMPurify(node.attrs.preview) → innerHTML
  Editor: DrawioEditor,                 // Blocking modal + iframe + postMessage protocol
  maxSourceBytes: 512 * 1024,
};
```

Note: driver-side `View` reads `preview` attr (not source) — special case. To keep driver interface clean, we pass full node access. Currently `DriverViewProps` is `{source, version}`. Need to extend OR pass `preview` separately.

**Interface extension:**
```ts
// types.ts
export interface DriverViewProps {
  source: string;
  version: number;
  preview: string;     // NEW: SVG snapshot for drivers that pre-render (drawio). Empty string for Mermaid/Excalidraw.
}
```

DiagramNodeView passes `preview={String(node.attrs.preview ?? '')}` to driver.View.

Mermaid/Excalidraw View components ignore `preview` (existing code doesn't touch it).

### Iframe protocol (drawio embed)

URL: `https://embed.diagrams.net/?embed=1&proto=json&spin=1&modified=unsavedChanges`

Messages:

| Direction | Event | Payload | Notes |
|---|---|---|---|
| iframe → parent | `{event: 'init'}` | — | Iframe ready. Send load. |
| parent → iframe | `{action: 'load', xml: <source>}` | XML string | Load existing diagram. |
| iframe → parent | `{event: 'save', xml}` | XML | User pressed Ctrl+S inside iframe. Treat as dirty signal (NOT auto-persist). |
| iframe → parent | `{event: 'autosave', xml}` | XML | Periodic autosave from drawio. Treat as dirty signal. |
| parent → iframe | `{action: 'export', format: 'xmlsvg', xml: 1}` | — | Request export. Triggered by parent "Save" button. |
| iframe → parent | `{event: 'export', data: '<svg ...>', xml: '<mxfile>...'}` | SVG + XML | Response. Persist `{source: xml, preview: svg}` to node attrs. |
| parent → iframe | `{action: 'exit'}` | — | Tell iframe to clean up. Then destroy iframe. |

Reference: https://www.drawio.com/doc/faq/embed-mode

## UX

### Edit mode — blocking fullscreen modal

Parity dengan Excalidraw — `fixed inset-0 z-50 bg-background role="dialog" aria-modal="true"`. 3 buttons pojok kanan-atas:

| Button | Behavior |
|---|---|
| **Save** | Send `{action: 'export', format: 'xmlsvg', xml: 1}` ke iframe. On `'export'` response, update node attrs `{source: xml, preview: svg}` via `props.updateAttributes`. Show "Tersimpan ✓" indicator 1.5s. Reset dirty flag. Modal stays open. |
| **Save & Exit** | Same as Save + `onClose` after persist. Wait for `'export'` response before closing to avoid losing data. |
| **Close** | Check dirty flag. Kalau dirty → `window.confirm('Ada perubahan yang belum disimpan. Tutup tanpa simpan?')`. Proceed → `onClose`. Cancel → stay. |

Esc handler scoped wrapper, routes to Close (same dirty warn).

**Dirty tracking:** parent maintains `dirtyRef = useRef(false)`. Set true on any iframe message yang event-nya `'save'` or `'autosave'` (drawio's internal events, not parent-explicit). Cleared on parent Save click (after successful export response).

### View mode

`DrawioView` renders:
```tsx
function DrawioView({ preview }: DriverViewProps) {
  if (!preview || preview.trim().length === 0) {
    return (
      <div className="text-sm text-muted-foreground italic">
        Diagram belum di-render. Klik Edit + Save untuk regenerate.
      </div>
    );
  }
  const sanitized = DOMPurify.sanitize(preview, { USE_PROFILES: { svg: true, svgFilters: true } });
  return <div className="sp3-drawio-svg flex justify-center" dangerouslySetInnerHTML={{ __html: sanitized }} />;
}
```

Same approach across edit + published views (DiagramNodeView passes editable flag; View component itself doesn't change behavior).

### PublishedView (user biasa)

Inherit framework: DiagramNode in `publishedExtensions`. DrawioView renders cached SVG read-only. No toolbar (editable=false from PublishedView).

### Snapshot / restore

Source + preview both in ProseMirror JSON → restored via Y.js auto. No special handling.

### Resize / align / lock

Inherit framework (DiagramNodeView, useDiagramLock, width/align attrs).

## Slash command integration

`SlashCommand.tsx` — add after Excalidraw item (same group, no extra separator since already grouped):

```ts
{ title: 'Drawio', keywords: ['diagram', 'drawio', 'diagrams.net', 'mxgraph'], icon: Network, command: async (editor) => {
  try {
    const { default: driver } = await import('./diagram/drivers/drawio');
    editor.chain().focus().insertDiagram({ kind: driver.kind, source: driver.defaultSource }).run();
  } catch (err) {
    // eslint-disable-next-line no-console
    console.error('[diagram] gagal memuat driver drawio', err);
  }
} },
```

Add `Network` to lucide imports.

## Error handling

| Scenario | Behavior |
|---|---|
| `embed.diagrams.net` unreachable (offline / firewall) | Iframe load timeout (10s). Modal shows banner "Editor drawio gagal dimuat. Cek koneksi internet" + tombol Close + Retry. Source preserved. |
| Init handshake never fires | Same banner above. User clicks Retry → re-mount iframe. |
| Save export missing SVG field | Console warn "Preview gagal diregenerasi". Source XML tetap di-save. View mode tampil placeholder kalau preview kosong. |
| Source XML corrupt | Drawio iframe shows its own error UI. User clicks Close + kontak admin. Acceptable Phase 3. |
| Preview SVG corrupt or contains script | DOMPurify sanitize, strips scripts. Render safe SVG. |
| Source > 512KB | `diagramSourceCap` plugin clamps to 512KB. Drawio re-loads truncated XML → likely render error. User sees broken diagram in iframe. Documented limitation. |
| Browser blocks third-party iframe (privacy mode) | Same as offline — "gagal dimuat" banner. |

## Testing

### Backend
None.

### Frontend unit
Skip (Vitest belum ada).

### E2E (Playwright)

`web/tests/sp3-document-diagram-drawio.spec.ts`:

```ts
test('insert drawio diagram via slash, edit modal opens + closes, persist', async ({ page }) => {
  // ... login + workspace + doc setup
  await editor.pressSequentially('/drawio', { delay: 10 });
  await page.getByRole('button', { name: 'Drawio' }).first().click();

  const diagramNode = page.locator('[data-kind="drawio"]').last();
  await expect(diagramNode).toBeVisible();
  await expect(diagramNode).toContainText('Diagram belum di-render');

  // Open Edit → fullscreen modal mounts with iframe.
  await diagramNode.hover();
  await diagramNode.getByRole('button', { name: 'Edit diagram' }).first().click();
  const modal = page.locator('[role="dialog"][aria-modal="true"]');
  await expect(modal).toBeVisible();
  await expect(modal.locator('iframe[src*="embed.diagrams.net"]')).toBeVisible({ timeout: 15_000 });
  await expect(modal.getByRole('button', { name: /^Save$/ })).toBeVisible();
  await expect(modal.getByRole('button', { name: /Save & Exit/ })).toBeVisible();
  await expect(modal.getByRole('button', { name: /^Close$/ })).toBeVisible();

  // Close without saving (no dirty since we never interacted with iframe content).
  await modal.getByRole('button', { name: /^Close$/ }).click();
  await expect(modal).toBeHidden({ timeout: 5_000 });

  // Reload — node persists with empty preview placeholder.
  await page.waitForTimeout(2_000);
  await page.reload();
  await expect(page.locator('[data-kind="drawio"]').last()).toBeVisible();
});
```

Skip iframe content interaction (cross-origin to embed.diagrams.net, Playwright can't drive deterministically).

### Manual smoke pre-merge

- Insert drawio + edit + draw 2-3 shapes inside drawio iframe + click parent Save → "Tersimpan ✓" → close + reload → preview SVG render di view mode.
- Save & Exit → modal close + view mode SVG visible immediately.
- Re-edit existing diagram → iframe load existing XML, shapes appear.
- Multi-tab lock: user A edit drawio → user B banner + Edit disabled.
- Offline simulation: throttle network "Offline" → click Edit → "gagal dimuat" banner.
- PublishedView (user biasa): drawio diagram render read-only SVG, no Edit toolbar.
- Snapshot restore.

## Risks

| Risk | Mitigation |
|---|---|
| Internet required for editing | Documented Phase 3 limitation. README note. Future self-host option. |
| Data privacy: XML in embed.diagrams.net iframe | Iframe sandboxed by browser, no auto-upload. Same trust as loading any third-party JS lib. README disclosure. |
| Drawio iframe protocol breaking change | Stable since 2018; JGraph maintains. Low risk. Pin a known-good drawio version via URL param if needed (`?ui=atlas&version=21`). |
| DOMPurify dep size | ~70KB — acceptable for sanitize-on-render. |
| Preview SVG inflates node | 512KB cap on source. Preview implicit cap from drawio export. Realistic diagrams <100KB SVG. |
| `dangerouslySetInnerHTML` XSS surface | DOMPurify mandatory. Configure with `{USE_PROFILES: {svg: true, svgFilters: true}}` for SVG-aware sanitization. |
| Iframe focus management | Drawio handles its own focus internally. Parent modal Esc handler captures Esc on wrapper, may compete with iframe's Esc. Test in smoke — likely OK since iframe is focus-trapped via cross-origin. |

## Forward compat — framework completion

After Phase 3, all 3 drivers shipped:
- Mermaid: text-source + side-by-side editor + live preview render
- Excalidraw: canvas component + fullscreen modal + SVG export via lib
- Drawio: iframe embed + cached SVG snapshot for view

DiagramNode framework proven across:
- Sync source render (Mermaid)
- Sync source via library export (Excalidraw)
- Async source render via cached snapshot (Drawio)

Future ideas (out of scope):
- Self-host drawio for offline mode
- Real-time multi-user CRDT inside drawio canvas (drawio embed has experimental collab)
- Shared SVG export pipeline / preview cache eviction

## Open questions

None — all axes resolved in brainstorming.

## References

- Drawio embed docs: https://www.drawio.com/doc/faq/embed-mode
- Drawio postMessage API: https://www.drawio.com/doc/faq/embed-mode
- DOMPurify: https://github.com/cure53/DOMPurify
- Phase 1 spec: `docs/superpowers/specs/2026-05-25-sp3-diagram-embed-design.md`
- Phase 2 spec: `docs/superpowers/specs/2026-05-25-sp3-diagram-excalidraw-design.md`
- Session logs: memory `[[session-2026-05-25-sp3-diagram-mermaid]]`, `[[session-2026-05-25-sp3-diagram-excalidraw]]`
