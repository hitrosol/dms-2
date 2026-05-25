# SP3 — Diagram Embed Phase 2 (Excalidraw) Design

**Date:** 2026-05-25
**Branch target:** `SP3-diagram-excalidraw` → merge ke `SP3`
**Status:** Approved, ready for implementation plan
**Parent spec:** `docs/superpowers/specs/2026-05-25-sp3-diagram-embed-design.md` (Phase 1 + framework)

## Goal

Tambahkan Excalidraw sebagai driver kedua di framework `DiagramNode`. User bisa pilih Mermaid atau Excalidraw saat insert via slash command, lalu draw via Excalidraw canvas interaktif. Semua fitur framework (lock, resize, align, snapshot, published view) inherit otomatis.

## Non-goals (Phase 2)

- Image embed di Excalidraw (`files` field di scene) — tunggu Phase 2 platform `attachment` module.
- Excalidraw libraries (community shape libraries) — defer.
- Zoom/pan di view mode — pakai static SVG, no interactivity.
- Real-time multi-user editing dalam canvas (CRDT inside Excalidraw) — lock per-node Phase 1 sudah cukup.
- Drawio — Phase 3, spec terpisah.
- Custom Excalidraw appState persistence (selected tool, zoom, scroll position) — restore fresh per session.

## Background

Phase 1 (Mermaid) sudah merged ke SP3. Framework `DiagramNode` siap menerima driver baru tanpa modify core:
- `DiagramDriver` interface stabil (kind, label, iconName, defaultSource, View, Editor, validate?, maxSourceBytes?)
- `registry.ts` lazy loader pattern — Phase 2 = uncomment `excalidraw: () => import('./drivers/excalidraw')`
- `DiagramNodeView` agnostic terhadap kind: lock, resize, align, toolbar semua bekerja by-attrs
- ProseMirror plugin `diagramSourceCap` + paste dedup berlaku ke semua kind

Yang harus berubah:
- Plugin `diagramSourceCap` hardcoded `DIAGRAM_MAX_SOURCE_BYTES` (64KB). Phase 2 perlu per-kind cap (Excalidraw 256KB).
- `KindPicker` di Phase 1 di-delete karena dead code (1 kind). Phase 2 reintroduce — kali ini correctly driven by `driver.label`/`driver.iconName` (bukan hardcoded strings).
- SlashCommand `command` handler: Phase 1 = shortcut langsung insert kalau 1 kind. Phase 2 = always show picker (>1 kind tersedia).

## Architecture

### Files

```
web/src/modules/sp3/documents/editor/diagram/
  ├── drivers/
  │     ├── mermaid.tsx        (existing, unchanged)
  │     └── excalidraw.tsx     ← NEW
  ├── registry.ts              ← uncomment excalidraw loader
  ├── DiagramKindPicker.tsx    ← REINTRODUCE (driver-metadata-driven)
  └── DiagramNode.ts           ← per-kind size cap helper
```

**Modified:**
- `web/src/modules/sp3/documents/editor/SlashCommand.tsx` — Diagram item always shows picker.
- `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts` — `getMaxBytesForKind(kind)` helper + plugin uses it + insertDiagram uses it.
- `web/package.json` — `@excalidraw/excalidraw@^0.18` dependency.

**New E2E specs:**
- `web/tests/sp3-document-diagram-excalidraw.spec.ts` — single-user happy path
- `web/tests/sp3-document-diagram-kindpicker.spec.ts` — picker UX (Esc, outside-click)

**No backend changes.**

### Driver shape (Excalidraw)

```ts
const driver: DiagramDriver = {
  kind: 'excalidraw',
  label: 'Excalidraw',
  iconName: 'Pencil',
  defaultSource: JSON.stringify({
    elements: [],
    appState: { viewBackgroundColor: '#ffffff', gridSize: null },
  }),
  validate: undefined,        // JSON parse sync at Editor open
  View: ExcalidrawView,
  Editor: ExcalidrawEditor,
  maxSourceBytes: 256 * 1024, // 4× Mermaid default
};
```

### Source format (serialized to `source` attr string)

```ts
{
  elements: ExcalidrawElement[],
  appState: {
    viewBackgroundColor: string,
    gridSize: number | null,
  }
  // files: SKIPPED in Phase 2 — no image embed
}
```

`JSON.stringify` for write, `JSON.parse` for read. Other appState fields (zoom, scrollX, tool selection) NOT persisted — restored fresh per session.

### Per-kind size cap

In `DiagramNode.ts`, add helper:
```ts
const KIND_MAX_BYTES: Record<DiagramKind, number> = {
  mermaid: 64 * 1024,
  excalidraw: 256 * 1024,
  drawio: 64 * 1024,           // placeholder; Phase 3 may override
};

export function getMaxBytesForKind(kind: DiagramKind): number {
  return KIND_MAX_BYTES[kind] ?? DIAGRAM_MAX_SOURCE_BYTES;
}
```

`diagramSourceCap` plugin reads `node.attrs.kind` and uses `getMaxBytesForKind(kind)` instead of hardcoded constant. `insertDiagram` command same change. MermaidEditor's textarea client-clamp can also switch to per-kind.

Why hardcoded map (not driver.maxSourceBytes lookup): plugin runs sync inside ProseMirror, driver registry is async. Map is the single source of truth; if a driver wants different cap, update the map alongside adding the driver.

## UX

### Edit mode — full-card in-place

- Click Edit → card expands; toolbar bar at top with "Excalidraw diagram" label + Selesai button.
- Below toolbar: `<Excalidraw>` component mounted, height fixed `h-[500px]`, full card width.
- Excalidraw native UI (toolbar, library, properties panel) appears inside the canvas region — user draws/edits via standard Excalidraw interactions.
- onChange (debounced 500ms): build minimal scene object, JSON.stringify, push to `updateAttributes({ source })`.
- Selesai/Esc → flush local pending change + close.
- Esc listener scoped to editor wrapper (same pattern as MermaidEditor — `tabIndex={-1}` + onKeyDown).
- `lock.acquire()` re-armed on each persisted edit (re-uses Phase 1 lock).

### View mode — static SVG

- `loadDriver('excalidraw')` → ExcalidrawView renders.
- Parse `source` (JSON) → elements + appState.
- Lazy import Excalidraw, call `exportToSvg({ elements, appState, files: {} })`.
- `containerRef.innerHTML = svg.outerHTML` (same cancelled-flag pattern as MermaidView).
- Empty placeholder (`"Diagram kosong. Klik Edit untuk menggambar."`) when `elements.length === 0`.
- Parse error → AlertTriangle "Data diagram tidak valid" (corrupted JSON from sync glitch — rare).

### Published view

Inherits framework: `DiagramNode` already in `publishedExtensions`. ExcalidrawView renders same way. No toolbar (editable=false from PublishedView). No lock subscription (no CollabBridge in publishedExtensions).

### Snapshot / restore

Same as Phase 1 Mermaid — source attr is in ProseMirror JSON, restored automatically. JSON.parse-able means it works.

### Resize / align

Inherit framework. Width attr applied to outer card div; SVG inside scales via `max-width: 100%; height: auto` (need to verify exportToSvg output already has this — if not, wrap in `<div style="max-width: 100%">` and override SVG width attr).

### Lock

Inherits `useDiagramLock` — `editingDiagramId` keyed by `node.attrs.diagramId`. Peer Edit click while another user edits → DiagramLockBanner appears + Edit disabled. Identical UX to Mermaid.

## KindPicker reintroduction

`DiagramKindPicker.tsx`:

```tsx
import { Workflow, Pencil } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';

const ICON_MAP: Record<string, LucideIcon> = {
  Workflow,
  Pencil,
};

interface PickerEntry {
  kind: DiagramKind;
  label: string;
  iconName: string;
  defaultSource: string;
}

interface Props {
  drivers: PickerEntry[];
  onPick: (kind: DiagramKind, defaultSource: string) => void;
  onClose: () => void;
}
```

Renders buttons mapped from `drivers` prop (no hardcoded labels). Caller (SlashCommand) supplies the array.

### SlashCommand integration

```ts
{ title: 'Diagram', keywords: [...], icon: Workflow, command: async (editor) => {
  const kinds = availableKinds();
  if (kinds.length === 0) return;
  if (kinds.length === 1) {
    // shortcut still: single driver, no picker needed
    const d = await loadDriver(kinds[0]);
    editor.chain().focus().insertDiagram({ kind: d.kind, source: d.defaultSource }).run();
    return;
  }
  const drivers = await Promise.all(
    kinds.map((k) => loadDriver(k).then((d) => ({
      kind: d.kind, label: d.label, iconName: d.iconName, defaultSource: d.defaultSource,
    })))
  );
  // Mount picker via tippy popup at caret position.
  // Esc handler + outside-click handler (document.mousedown scoped to popup mount)
  // — both call onClose, prevent the tippy leak the Phase 1 review flagged.
}}
```

### Outside-click + Esc leak fix (Task 6 review concern)

```ts
const close = () => { popup?.destroy(); renderer?.destroy(); document.removeEventListener('mousedown', onOutside); document.removeEventListener('keydown', onEsc); };
const onOutside = (e: MouseEvent) => {
  if (popup?.popper && !popup.popper.contains(e.target as Node)) close();
};
const onEsc = (e: KeyboardEvent) => { if (e.key === 'Escape') close(); };
document.addEventListener('mousedown', onOutside);
document.addEventListener('keydown', onEsc);
```

## Error handling

| Scenario | Behavior |
|---|---|
| Driver chunk fetch fails | DiagramNodeView already handles via `loadError` state → fallback card |
| Source JSON malformed (corrupted by sync glitch) | ExcalidrawView catches `JSON.parse` throw → AlertTriangle "Data diagram tidak valid" |
| Excalidraw component throws on render | Caught in error boundary, banner shown, source preserved |
| onChange flush exceeds 256KB cap | Driver-side: log warning, drop the update (don't persist the over-cap state). Plugin re-clamps anyway as safety net. |
| User typing during chunk fetch | Edit button disabled until driver loaded (existing pattern: `!driver` early-returns to "Memuat diagram…" card) |

## Testing strategy

### Backend
None.

### Frontend unit / component
Skip (no Vitest infra; consistent with Phase 1 decision).

### E2E (Playwright)

**`web/tests/sp3-document-diagram-excalidraw.spec.ts`** — happy path
- Wipe doc, slash `/diagram` → KindPicker shows 2 entries → click Excalidraw
- Card opens in edit mode with Excalidraw canvas visible (assertion: `[data-kind="excalidraw"] .excalidraw` or similar — selector confirmed during impl)
- Optional: programmatically inject element via Excalidraw API; OR skip drawing simulation and just verify default empty state persists
- Click Selesai → view mode, SVG container visible (even if empty, container present)
- Reload → diagram persist

**`web/tests/sp3-document-diagram-kindpicker.spec.ts`** — picker UX
- Slash `/diagram` → picker visible with both options
- Press Esc → picker hidden, no insert
- Click outside picker → picker hidden, no insert
- Click Mermaid → mermaid diagram inserted, picker closed

### Manual smoke pre-merge
- Insert Excalidraw, draw 3-4 shapes, Selesai, reload → state persisted
- Resize handle drag → SVG view scales proportionally
- Align left/center/right → card positions correctly
- Multi-tab (2 admin tabs): user A edit Excalidraw → user B banner + Edit disabled
- PublishedView (user biasa): Excalidraw renders read-only as SVG, no toolbar
- Snapshot restore: revert to snapshot with Excalidraw → state matches
- Mix Mermaid + Excalidraw in same doc → both render correctly

## Risks

| Risk | Mitigation |
|---|---|
| Excalidraw bundle ~1MB initial fetch | Lazy loaded; shared across N Excalidraw nodes; cached after first fetch |
| onChange high frequency during shape drag | 500ms debounce (3-5× less than typing pace, matches Excalidraw use) |
| `appState` minimal subset loses session state (zoom, scroll) | Acceptable Phase 2 limitation; document |
| `exportToSvg` output may not scale with container width | Test in impl; wrap SVG with max-width:100% if needed |
| Map-based size cap vs driver-property maxSourceBytes drift | Single source of truth: KIND_MAX_BYTES map. Driver.maxSourceBytes hint kept for documentation but plugin reads map directly. |
| KindPicker resurrection brings back leak concerns | Outside-click + Esc handlers explicit (fix Task 6 review concern) |

## Forward compat for Phase 3 (Drawio)

- Add `drawio: () => import('./drivers/drawio')` in registry
- Add `drawio` entry in KIND_MAX_BYTES (likely 256KB+ for XML payloads)
- Add `Drawio` icon to ICON_MAP
- DrawioView: render iframe to `embed.diagrams.net` with postMessage XML load (CSP `frame-src` needed)
- DrawioEditor: iframe in edit mode, listen for save postMessage
- All framework features (lock, resize, align, snapshot, paste dedup) inherit automatically

## Open questions

None — all axes resolved in brainstorming.

## References

- Phase 1 spec: `docs/superpowers/specs/2026-05-25-sp3-diagram-embed-design.md`
- Phase 1 plan: `docs/superpowers/plans/2026-05-25-sp3-diagram-mermaid-plan.md`
- Phase 1 session log: memory `[[session-2026-05-25-sp3-diagram-mermaid]]`
- Excalidraw API: https://docs.excalidraw.com/docs/@excalidraw/excalidraw/api
- Excalidraw exportToSvg: https://docs.excalidraw.com/docs/@excalidraw/excalidraw/api/utils/export
