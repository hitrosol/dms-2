# SP3 Diagram Embed — Phase 2 (Excalidraw) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tambahkan Excalidraw sebagai driver kedua di framework `DiagramNode`. User pilih kind via KindPicker saat slash insert, edit via Excalidraw canvas full-card, view via static SVG.

**Architecture:** Driver baru `drivers/excalidraw.tsx` di lazy registry. Per-kind size cap (256KB Excalidraw, 64KB Mermaid) via `KIND_MAX_BYTES` map di DiagramNode.ts. KindPicker (sebelumnya dihapus di Phase 1 karena dead code) di-reintroduce driver-metadata-driven + outside-click/Esc handlers. Semua framework feature (lock, resize, align, snapshot, paste dedup) inherit.

**Tech Stack:** TypeScript, React 18, TipTap 2.27 (existing), `@excalidraw/excalidraw@^0.18` (new, lazy-loaded), Tailwind, Playwright untuk E2E.

**Spec reference:** `docs/superpowers/specs/2026-05-25-sp3-diagram-excalidraw-design.md`

**Branch target:** `SP3-diagram-excalidraw` (sub-branch dari `SP3`) → fast-forward ke `SP3`.

---

## File Structure

**New files:**
```
web/src/modules/sp3/documents/editor/diagram/
  ├── drivers/
  │     └── excalidraw.tsx        ← driver: defaultSource, View (exportToSvg), Editor (full-card)
  └── DiagramKindPicker.tsx       ← driver-metadata-driven picker
```

**Modified:**
- `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts` — add `KIND_MAX_BYTES` map + `getMaxBytesForKind` helper; plugin + insertDiagram use it.
- `web/src/modules/sp3/documents/editor/diagram/registry.ts` — uncomment excalidraw loader entry.
- `web/src/modules/sp3/documents/editor/SlashCommand.tsx` — Diagram item branches on `kinds.length`; picker has Esc + outside-click handlers.
- `web/package.json` — `@excalidraw/excalidraw` dependency.
- `README.md` — update Diagram embed section.

**New E2E specs:**
- `web/tests/sp3-document-diagram-excalidraw.spec.ts` — happy path
- `web/tests/sp3-document-diagram-kindpicker.spec.ts` — picker UX

---

## Pre-flight

- [ ] **Step 0.1: Sub-branch dari SP3**

```bash
git checkout SP3
git pull --ff-only
git checkout -b SP3-diagram-excalidraw
```

Expected: branch baru aktif, head match SP3 (`03e9848` atau lebih baru).

- [ ] **Step 0.2: Pastikan stack up**

```bash
docker compose up -d postgres collab
```

Expected: postgres + collab containers running.

- [ ] **Step 0.3: Install Excalidraw**

```bash
cd web
npm install @excalidraw/excalidraw@^0.18
```

Expected: `@excalidraw/excalidraw` di `web/package.json` dependencies, version >= 0.18.

- [ ] **Step 0.4: Verify build still clean**

```bash
cd web && npm run typecheck && npm run build
```

Expected: typecheck clean, build success. Excalidraw belum di-import di mana-mana → tree-shaken, initial bundle tidak terpengaruh.

- [ ] **Step 0.5: Commit**

```bash
git add web/package.json web/package-lock.json
git commit -m "build(sp3): add @excalidraw/excalidraw dep (lazy-loaded Phase 2 driver)"
```

---

## Task 1: Per-kind size cap helper

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts`

**Why:** Plugin `diagramSourceCap` saat ini hardcoded `DIAGRAM_MAX_SOURCE_BYTES` (64KB). Excalidraw butuh 256KB. Switch ke per-kind lookup map.

- [ ] **Step 1.1: Add KIND_MAX_BYTES + getMaxBytesForKind**

Edit `DiagramNode.ts`. Find the line `export const DIAGRAM_MAX_SOURCE_BYTES = 64 * 1024;` (line 7).

Replace with:
```ts
export const DIAGRAM_MAX_SOURCE_BYTES = 64 * 1024;

const KIND_MAX_BYTES: Record<DiagramKind, number> = {
  mermaid: 64 * 1024,
  excalidraw: 256 * 1024,
  drawio: 64 * 1024,
};

export function getMaxBytesForKind(kind: DiagramKind): number {
  return KIND_MAX_BYTES[kind] ?? DIAGRAM_MAX_SOURCE_BYTES;
}
```

- [ ] **Step 1.2: Use getMaxBytesForKind in insertDiagram**

Find the `insertDiagram` command (around line 111). In the `full` object, change:
```ts
source: clampSource(attrs.source ?? '', DIAGRAM_MAX_SOURCE_BYTES),
```
To:
```ts
source: clampSource(attrs.source ?? '', getMaxBytesForKind(attrs.kind ?? 'mermaid')),
```

- [ ] **Step 1.3: Use getMaxBytesForKind in diagramSourceCap plugin**

Find the plugin (around line 129). Inside the `descendants` callback:
```ts
const clamped = clampSource(src, DIAGRAM_MAX_SOURCE_BYTES);
```
Change to:
```ts
const kind = (node.attrs.kind as DiagramKind) ?? 'mermaid';
const clamped = clampSource(src, getMaxBytesForKind(kind));
```

- [ ] **Step 1.4: Use getMaxBytesForKind in source attr parseHTML**

Find `addAttributes().source.parseHTML` (around line 63):
```ts
parseHTML: (el) =>
  clampSource((el as HTMLElement).getAttribute('data-source') ?? '', DIAGRAM_MAX_SOURCE_BYTES),
```
Change to:
```ts
parseHTML: (el) => {
  const kind = ((el as HTMLElement).getAttribute('data-kind') ?? 'mermaid') as DiagramKind;
  return clampSource((el as HTMLElement).getAttribute('data-source') ?? '', getMaxBytesForKind(kind));
},
```

- [ ] **Step 1.5: Update MermaidEditor client-clamp to per-kind**

Open `web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx`. Find the textarea onChange (uses `DIAGRAM_MAX_SOURCE_BYTES`):
```tsx
onChange={(e) => setLocal(clampSource(e.target.value, DIAGRAM_MAX_SOURCE_BYTES))}
```

Add import at top:
```ts
import { clampSource, DIAGRAM_MAX_SOURCE_BYTES, getMaxBytesForKind } from '../DiagramNode';
```

Change to:
```tsx
onChange={(e) => setLocal(clampSource(e.target.value, getMaxBytesForKind('mermaid')))}
```

(Hardcoded `'mermaid'` here is fine — this is the Mermaid driver. Each driver knows its own kind.)

- [ ] **Step 1.6: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean.

- [ ] **Step 1.7: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts \
        web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx
git commit -m "refactor(sp3/diagram): per-kind size cap via KIND_MAX_BYTES map"
```

---

## Task 2: Excalidraw driver — defaultSource + View (exportToSvg)

**Files:**
- Create: `web/src/modules/sp3/documents/editor/diagram/drivers/excalidraw.tsx`

**Why:** View component first. Validates that driver framework accepts a new driver before the heavier Editor lands.

- [ ] **Step 2.1: Write excalidraw.tsx with View only**

Create file with:

```tsx
import { useEffect, useRef, useState } from 'react';
import { AlertTriangle } from 'lucide-react';
import type { DiagramDriver, DriverEditorProps, DriverViewProps } from '../types';

// Lazy load Excalidraw module. Cached promise so multiple Excalidraw nodes share the chunk.
let excalidrawPromise: Promise<typeof import('@excalidraw/excalidraw')> | null = null;
function getExcalidraw() {
  if (!excalidrawPromise) {
    excalidrawPromise = import('@excalidraw/excalidraw');
  }
  return excalidrawPromise;
}

interface SceneData {
  elements: readonly unknown[];
  appState: {
    viewBackgroundColor: string;
    gridSize: number | null;
  };
}

function parseSource(source: string): SceneData | { error: string } {
  const trimmed = source.trim();
  if (trimmed.length === 0) {
    return { elements: [], appState: { viewBackgroundColor: '#ffffff', gridSize: null } };
  }
  try {
    const obj = JSON.parse(trimmed);
    if (typeof obj !== 'object' || obj === null) return { error: 'Source bukan objek JSON' };
    const elements = Array.isArray(obj.elements) ? obj.elements : [];
    const appState = (obj.appState && typeof obj.appState === 'object') ? obj.appState : {};
    return {
      elements,
      appState: {
        viewBackgroundColor: typeof appState.viewBackgroundColor === 'string' ? appState.viewBackgroundColor : '#ffffff',
        gridSize: typeof appState.gridSize === 'number' ? appState.gridSize : null,
      },
    };
  } catch (e: unknown) {
    return { error: e instanceof Error ? e.message : String(e) };
  }
}

function ExcalidrawView({ source, version }: DriverViewProps) {
  void version;
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const parsed = parseSource(source);
    if ('error' in parsed) {
      setError(parsed.error);
      return;
    }
    if (parsed.elements.length === 0) {
      setError(null);
      return;
    }
    (async () => {
      try {
        const mod = await getExcalidraw();
        if (cancelled) return;
        const svg = await mod.exportToSvg({
          elements: parsed.elements as Parameters<typeof mod.exportToSvg>[0]['elements'],
          appState: {
            ...parsed.appState,
            exportBackground: true,
            exportWithDarkMode: false,
          } as Parameters<typeof mod.exportToSvg>[0]['appState'],
          files: {},
        });
        if (cancelled || !containerRef.current) return;
        // exportToSvg returns an SVGSVGElement. Force max-width + auto-height for resize fit.
        svg.setAttribute('style', 'max-width: 100%; height: auto;');
        containerRef.current.innerHTML = '';
        containerRef.current.appendChild(svg);
        setError(null);
      } catch (e: unknown) {
        if (cancelled) return;
        setError(e instanceof Error ? e.message : String(e));
      }
    })();
    return () => { cancelled = true; };
  }, [source]);

  const parsed = parseSource(source);
  if ('error' in parsed) {
    return (
      <div className="text-sm text-destructive flex items-start gap-2">
        <AlertTriangle className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          Data diagram tidak valid.
          <details className="mt-1 text-xs">
            <summary className="cursor-pointer">Detail kesalahan</summary>
            <span className="font-mono">{parsed.error}</span>
          </details>
        </div>
      </div>
    );
  }

  if (parsed.elements.length === 0) {
    return (
      <div className="text-sm text-muted-foreground italic">
        Diagram kosong. Klik Edit untuk menggambar.
      </div>
    );
  }

  if (error) {
    return (
      <div className="text-sm text-destructive flex items-start gap-2">
        <AlertTriangle className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          Diagram gagal di-render.
          <details className="mt-1 text-xs">
            <summary className="cursor-pointer">Detail kesalahan</summary>
            <span className="font-mono">{error}</span>
          </details>
        </div>
      </div>
    );
  }

  return <div ref={containerRef} className="sp3-excalidraw-svg flex justify-center" />;
}

// Editor stub for now; Task 3 implements real one.
function ExcalidrawEditorStub({ onClose }: DriverEditorProps) {
  return (
    <div className="p-4 text-sm text-muted-foreground">
      Editor Excalidraw belum diimplementasi (Task 3).
      <button type="button" className="ml-2 underline" onClick={onClose}>Tutup</button>
    </div>
  );
}

const driver: DiagramDriver = {
  kind: 'excalidraw',
  label: 'Excalidraw',
  iconName: 'Pencil',
  defaultSource: JSON.stringify({
    elements: [],
    appState: { viewBackgroundColor: '#ffffff', gridSize: null },
  }),
  validate: undefined,
  View: ExcalidrawView,
  Editor: ExcalidrawEditorStub,
  maxSourceBytes: 256 * 1024,
};

export default driver;
```

- [ ] **Step 2.2: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean. The dynamic `import('@excalidraw/excalidraw')` typechecks because the package is installed (Pre-flight Step 0.3).

- [ ] **Step 2.3: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/drivers/excalidraw.tsx
git commit -m "feat(sp3/diagram): excalidraw driver — View skeleton via exportToSvg"
```

---

## Task 3: Excalidraw driver — Editor (full-card in-place)

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/diagram/drivers/excalidraw.tsx`

**Why:** Full canvas editor mounted inside DiagramNodeView's edit-mode slot. Debounce 500ms (Excalidraw onChange fires very often during drag).

- [ ] **Step 3.1: Replace ExcalidrawEditorStub with real ExcalidrawEditor**

In `drivers/excalidraw.tsx`, REMOVE the `ExcalidrawEditorStub` function and ADD the real `ExcalidrawEditor` component before the `driver` declaration:

```tsx
import { useEffect, useRef, useState, useCallback } from 'react';
// (already have useEffect, useRef, useState from Task 2; add useCallback)
```

Then the editor component:

```tsx
interface ExcalidrawApi {
  getSceneElements(): readonly unknown[];
  getAppState(): Record<string, unknown>;
}

function ExcalidrawEditor({ source, version, onChange, onClose }: DriverEditorProps) {
  void version;
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const [ExcalidrawComponent, setExcalidrawComponent] = useState<React.ComponentType<Record<string, unknown>> | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const onChangeRef = useRef(onChange);
  const apiRef = useRef<ExcalidrawApi | null>(null);
  useEffect(() => { onChangeRef.current = onChange; }, [onChange]);

  // Lazy load Excalidraw component once.
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const mod = await getExcalidraw();
        if (cancelled) return;
        setExcalidrawComponent(() => mod.Excalidraw as React.ComponentType<Record<string, unknown>>);
      } catch (e: unknown) {
        if (cancelled) return;
        setLoadError(e instanceof Error ? e.message : String(e));
      }
    })();
    return () => { cancelled = true; };
  }, []);

  // Parse initial source once at mount.
  const initialData = useState(() => {
    const parsed = parseSource(source);
    if ('error' in parsed) {
      return { elements: [], appState: { viewBackgroundColor: '#ffffff', gridSize: null } };
    }
    return { elements: parsed.elements, appState: parsed.appState };
  })[0];

  // Build minimal serialized scene from elements + appState.
  function serializeScene(elements: readonly unknown[], appState: Record<string, unknown>): string {
    const minimal = {
      elements,
      appState: {
        viewBackgroundColor: typeof appState.viewBackgroundColor === 'string' ? appState.viewBackgroundColor : '#ffffff',
        gridSize: typeof appState.gridSize === 'number' ? appState.gridSize : null,
      },
    };
    return JSON.stringify(minimal);
  }

  // Debounced onChange: serialize scene to source attr (background flush during editing).
  const debounceTimerRef = useRef<number | null>(null);
  const handleChange = useCallback((elements: readonly unknown[], appState: Record<string, unknown>) => {
    if (debounceTimerRef.current !== null) window.clearTimeout(debounceTimerRef.current);
    debounceTimerRef.current = window.setTimeout(() => {
      onChangeRef.current(serializeScene(elements, appState));
    }, 500);
  }, []);

  // Flush pending change synchronously via API ref + close (parity with Mermaid Esc/Selesai).
  const flushAndClose = useCallback(() => {
    if (debounceTimerRef.current !== null) {
      window.clearTimeout(debounceTimerRef.current);
      debounceTimerRef.current = null;
    }
    const api = apiRef.current;
    if (api) {
      try {
        onChangeRef.current(serializeScene(api.getSceneElements(), api.getAppState()));
      } catch {
        // ignore — best-effort flush; debounced background flush already covered most state
      }
    }
    onClose();
  }, [onClose]);

  // Auto-focus wrapper + Esc to close.
  useEffect(() => {
    wrapperRef.current?.focus();
  }, []);

  if (loadError) {
    return (
      <div className="p-4 text-sm text-destructive flex items-start gap-2">
        <AlertTriangle className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          Driver Excalidraw gagal dimuat.
          <details className="mt-1 text-xs">
            <summary className="cursor-pointer">Detail kesalahan</summary>
            <span className="font-mono">{loadError}</span>
          </details>
        </div>
      </div>
    );
  }

  if (!ExcalidrawComponent) {
    return (
      <div className="p-6 text-sm text-muted-foreground">Memuat editor Excalidraw…</div>
    );
  }

  return (
    <div
      ref={wrapperRef}
      tabIndex={-1}
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.preventDefault();
          flushAndClose();
        }
      }}
      className="border border-border rounded-md overflow-hidden outline-none"
    >
      <div className="flex items-center justify-between border-b border-border px-3 py-2 bg-muted/40">
        <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
          Excalidraw diagram
        </span>
        <button
          type="button"
          onClick={flushAndClose}
          className="text-xs px-2 py-1 rounded bg-primary text-primary-foreground hover:opacity-90"
        >
          Selesai
        </button>
      </div>
      <div className="h-[500px]">
        <ExcalidrawComponent
          initialData={initialData}
          onChange={handleChange}
          excalidrawAPI={(api: ExcalidrawApi) => { apiRef.current = api; }}
        />
      </div>
    </div>
  );
}
```

- [ ] **Step 3.2: Update driver.Editor**

In the `driver` declaration at the bottom of the file, change:
```ts
Editor: ExcalidrawEditorStub,
```
To:
```ts
Editor: ExcalidrawEditor,
```

And remove the `ExcalidrawEditorStub` function entirely.

- [ ] **Step 3.3: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: typecheck clean, build success. Excalidraw chunk should appear as separate file (e.g., `excalidraw-*.js`, ~1MB).

- [ ] **Step 3.4: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/drivers/excalidraw.tsx
git commit -m "feat(sp3/diagram): excalidraw driver — Editor full-card with debounced onChange"
```

---

## Task 4: Register Excalidraw in registry

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/diagram/registry.ts`

- [ ] **Step 4.1: Uncomment excalidraw loader**

Open `web/src/modules/sp3/documents/editor/diagram/registry.ts`. Find:
```ts
excalidraw: undefined, // Phase 2
```
Change to:
```ts
excalidraw: () => import('./drivers/excalidraw'),
```

- [ ] **Step 4.2: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean. `availableKinds()` will now return `['mermaid', 'excalidraw']`.

- [ ] **Step 4.3: Manual smoke**

```bash
cd /d/DMS-2 && rm -rf internal/platform/httpserver/webdist && cp -r web/dist internal/platform/httpserver/webdist
set -a && source .env && set +a && go run ./cmd/server > server.dev.log 2>&1 &
sleep 5
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/
```

Expected: `200`.

Open browser http://localhost:8080, login admin / changeme123, open a doc, type `/diagram`. SlashCommand currently still uses the Phase 1 logic (`loadDriver(kinds[0])`) so it'll always insert Mermaid. That's expected — Task 5/6 changes SlashCommand to show picker.

For now, programmatically insert an Excalidraw diagram via DevTools console to verify driver loads:
- DevTools console:
  ```js
  // Find the editor instance (cumbersome without test hooks).
  // Skip this — Task 5 will exercise via slash command properly.
  ```

Skip the smoke insert; build success + typecheck clean confirms the driver is wired. Proceed.

Stop background server:
```bash
pkill -f "go run ./cmd/server" 2>/dev/null
```

- [ ] **Step 4.4: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/registry.ts
git commit -m "feat(sp3/diagram): register excalidraw driver in registry"
```

---

## Task 5: KindPicker (driver-metadata-driven)

**Files:**
- Create: `web/src/modules/sp3/documents/editor/diagram/DiagramKindPicker.tsx`

**Why:** Phase 2 has 2 kinds — user needs to choose. Pattern reads `driver.label`/`driver.iconName` instead of hardcoded strings (fix the concern from Phase 1 Task 6 review).

- [ ] **Step 5.1: Write DiagramKindPicker.tsx**

```tsx
import { Workflow, Pencil } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import type { DiagramKind } from './types';

const ICON_MAP: Record<string, LucideIcon> = {
  Workflow,
  Pencil,
};

export interface PickerEntry {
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

export function DiagramKindPicker({ drivers, onPick, onClose }: Props) {
  return (
    <div
      role="menu"
      className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg overflow-hidden min-w-[200px]"
    >
      {drivers.map((d) => {
        const Icon = ICON_MAP[d.iconName] ?? Workflow;
        return (
          <button
            key={d.kind}
            type="button"
            onClick={() => onPick(d.kind, d.defaultSource)}
            className="w-full flex items-center gap-2 px-3 py-2 text-sm text-left hover:bg-muted"
          >
            <Icon className="w-4 h-4 shrink-0" />
            <span>{d.label}</span>
          </button>
        );
      })}
      <button
        type="button"
        onClick={onClose}
        className="w-full text-xs text-muted-foreground px-3 py-1 text-left hover:bg-muted border-t border-border"
      >
        Batal
      </button>
    </div>
  );
}
```

- [ ] **Step 5.2: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean.

- [ ] **Step 5.3: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/DiagramKindPicker.tsx
git commit -m "feat(sp3/diagram): DiagramKindPicker — driver-metadata-driven"
```

---

## Task 6: SlashCommand picker integration

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/SlashCommand.tsx`

**Why:** Replace the Phase 1 shortcut (`loadDriver(kinds[0])`) with picker when multiple kinds available. Outside-click + Esc handlers explicit (fixes Phase 1 review concern).

- [ ] **Step 6.1: Add imports**

Open `web/src/modules/sp3/documents/editor/SlashCommand.tsx`. Add these imports near the existing ones (lines 1-11):

```ts
import { DiagramKindPicker, type PickerEntry } from './diagram/DiagramKindPicker';
import type { DiagramKind } from './diagram/types';
```

- [ ] **Step 6.2: Replace the Diagram item command**

Find the existing Diagram item (around line 35):

```ts
{ title: 'Diagram', keywords: ['mermaid', 'flowchart', 'diagram'], icon: Workflow, command: (editor) => {
  const kinds = availableKinds();
  if (kinds.length === 0) return;
  loadDriver(kinds[0])
    .then((d) => {
      editor.chain().focus().insertDiagram({ kind: d.kind, source: d.defaultSource }).run();
    })
    .catch((err) => {
      // eslint-disable-next-line no-console
      console.error('[diagram] gagal memuat driver', err);
    });
} },
```

Replace with:

```ts
{ title: 'Diagram', keywords: ['mermaid', 'flowchart', 'diagram'], icon: Workflow, command: async (editor) => {
  const kinds = availableKinds();
  if (kinds.length === 0) return;
  if (kinds.length === 1) {
    // Single-driver shortcut (Phase 1 behavior preserved if Excalidraw ever removed).
    try {
      const d = await loadDriver(kinds[0]);
      editor.chain().focus().insertDiagram({ kind: d.kind, source: d.defaultSource }).run();
    } catch (err) {
      // eslint-disable-next-line no-console
      console.error('[diagram] gagal memuat driver', err);
    }
    return;
  }
  // Multiple drivers: pre-load metadata + show picker.
  let entries: PickerEntry[];
  try {
    entries = await Promise.all(
      kinds.map((k) => loadDriver(k).then((d) => ({
        kind: d.kind, label: d.label, iconName: d.iconName, defaultSource: d.defaultSource,
      })))
    );
  } catch (err) {
    // eslint-disable-next-line no-console
    console.error('[diagram] gagal memuat driver list', err);
    return;
  }

  // Mount picker via tippy at caret position with Esc + outside-click handlers.
  const { from } = editor.state.selection;
  const coords = editor.view.coordsAtPos(from);
  let popupInstance: TippyInstance | null = null;
  let renderer: ReactRenderer | null = null;
  const close = () => {
    document.removeEventListener('mousedown', onOutside, true);
    document.removeEventListener('keydown', onEsc, true);
    popupInstance?.destroy();
    renderer?.destroy();
    popupInstance = null;
    renderer = null;
  };
  const onOutside = (e: MouseEvent) => {
    const popper = popupInstance?.popper;
    if (popper && !popper.contains(e.target as Node)) close();
  };
  const onEsc = (e: KeyboardEvent) => {
    if (e.key === 'Escape') {
      e.preventDefault();
      close();
    }
  };
  renderer = new ReactRenderer(DiagramKindPicker, {
    props: {
      drivers: entries,
      onPick: (kind: DiagramKind, source: string) => {
        editor.chain().focus().insertDiagram({ kind, source }).run();
        close();
      },
      onClose: close,
    },
    editor,
  });
  popupInstance = tippy(document.body, {
    getReferenceClientRect: () => new DOMRect(coords.left, coords.top, 0, 0),
    appendTo: () => document.body,
    content: renderer.element,
    showOnCreate: true,
    interactive: true,
    trigger: 'manual',
    placement: 'bottom-start',
  });
  // Attach handlers AFTER popup is up.
  setTimeout(() => {
    document.addEventListener('mousedown', onOutside, true);
    document.addEventListener('keydown', onEsc, true);
  }, 0);
} },
```

Notes:
- `setTimeout(..., 0)` defers handler attachment so the slash menu's own Enter keystroke doesn't immediately fire `onEsc` or `onOutside`.
- Capture-phase listeners (`true` arg) ensure we catch Escape before any other handlers swallow it.
- `tippy(document.body, ...)` — note `popupInstance` is a single `Instance` (not array), so `.destroy()` not `[0]?.destroy()`. Matches existing SlashCommand pattern at line 165.

- [ ] **Step 6.3: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean.

- [ ] **Step 6.4: Manual smoke**

Rebuild embed + restart server:
```bash
cd /d/DMS-2 && rm -rf internal/platform/httpserver/webdist && cp -r web/dist internal/platform/httpserver/webdist
set -a && source .env && set +a && go run ./cmd/server > server.dev.log 2>&1 &
sleep 5
```

Open browser, login admin. Open SP3 doc. Type `/diagram` → SlashCommand item shows → Enter or click → KindPicker popup appears with "Mermaid" + "Excalidraw" + "Batal" entries.

- Click Mermaid → mermaid diagram inserted, picker closes.
- Insert again, click Excalidraw → excalidraw diagram inserted (empty card with "Memuat diagram…" briefly, then "Diagram kosong. Klik Edit untuk menggambar.").
- Click Edit on Excalidraw card → full-card Excalidraw canvas mounts. Draw a rectangle.
- Click Selesai → close, view mode SVG renders the rectangle.
- Reload page → diagram persists.
- Test Esc: open picker via `/diagram` again, press Esc → picker closes, nothing inserted.
- Test outside-click: open picker, click on body outside picker → closes, nothing inserted.

Stop server:
```bash
pkill -f "go run ./cmd/server" 2>/dev/null
```

- [ ] **Step 6.5: Commit**

```bash
git add web/src/modules/sp3/documents/editor/SlashCommand.tsx
git commit -m "feat(sp3/diagram): slash command shows KindPicker for multi-kind; Esc + outside-click handlers"
```

---

## Task 7: E2E spec — Excalidraw happy path

**Files:**
- Create: `web/tests/sp3-document-diagram-excalidraw.spec.ts`

**Why:** Verify single-user insert + persist for the new kind.

- [ ] **Step 7.1: Write the spec**

```ts
// web/tests/sp3-document-diagram-excalidraw.spec.ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('insert excalidraw diagram via slash + KindPicker, persist across reload', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  // Wipe doc first (shared seed accumulates).
  await editor.click();
  await page.keyboard.press('Control+A');
  await page.keyboard.press('Delete');

  // Trigger slash command.
  await editor.pressSequentially('/diagram', { delay: 10 });
  await page.getByRole('button', { name: 'Diagram' }).first().click();

  // KindPicker appears with Excalidraw entry.
  const excalidrawBtn = page.getByRole('button', { name: 'Excalidraw' });
  await expect(excalidrawBtn).toBeVisible({ timeout: 5_000 });
  await excalidrawBtn.click();

  // Excalidraw diagram node inserted; initially shows empty placeholder.
  const diagramNode = page.locator('[data-kind="excalidraw"]').last();
  await expect(diagramNode).toBeVisible({ timeout: 10_000 });
  await expect(diagramNode).toContainText('Diagram kosong', { timeout: 5_000 });

  // Click Edit on the node.
  await diagramNode.hover();
  await diagramNode.getByRole('button', { name: 'Edit diagram' }).first().click();

  // Excalidraw canvas mounts (look for the .excalidraw class which the library applies).
  await expect(diagramNode.locator('.excalidraw').first()).toBeVisible({ timeout: 15_000 });

  // Skip drawing simulation (Excalidraw canvas is hard to drive deterministically via Playwright).
  // Instead: directly modify the source via the editor API by typing in the page.
  // For Phase 2 baseline, just verify that we can open + close without error.

  // Click Selesai.
  await diagramNode.getByRole('button', { name: 'Selesai' }).click();

  // Back to view mode. Empty state still shown (we didn't draw anything).
  await expect(diagramNode).toContainText('Diagram kosong', { timeout: 5_000 });

  // Reload — diagram node persists.
  await page.waitForTimeout(2_000); // Yjs persist delay
  await page.reload();
  const reloaded = page.locator('[data-kind="excalidraw"]').last();
  await expect(reloaded).toBeVisible({ timeout: 15_000 });
  await expect(reloaded).toContainText('Diagram kosong', { timeout: 5_000 });
});
```

- [ ] **Step 7.2: Run the spec**

Stack needs to be up. If not running:
```bash
cd /d/DMS-2
docker compose up -d postgres collab
rm -rf internal/platform/httpserver/webdist && cp -r web/dist internal/platform/httpserver/webdist
set -a && source .env && set +a && go run ./cmd/server > server.dev.log 2>&1 &
sleep 5
go run ./cmd/seed-e2e
```

Run:
```bash
cd /d/DMS-2/web
npx playwright test sp3-document-diagram-excalidraw --reporter=list
```

Expected: PASS.

If selectors fail, debug & adapt. Likely failure points:
- `'.excalidraw'` selector — Excalidraw library wraps its UI in `.excalidraw` div. If actual class differs, inspect DOM via `page.pause()`.
- KindPicker button name — `getByRole('button', { name: 'Excalidraw' })` should match the picker button text.

Stop server after testing:
```bash
pkill -f "go run ./cmd/server" 2>/dev/null
```

- [ ] **Step 7.3: Commit**

```bash
git add web/tests/sp3-document-diagram-excalidraw.spec.ts
git commit -m "test(web/e2e): excalidraw diagram insert via KindPicker + persist smoke"
```

---

## Task 8: E2E spec — KindPicker UX (Esc + outside-click)

**Files:**
- Create: `web/tests/sp3-document-diagram-kindpicker.spec.ts`

- [ ] **Step 8.1: Write the spec**

```ts
// web/tests/sp3-document-diagram-kindpicker.spec.ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('KindPicker: Esc closes without insert', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  await editor.click();
  await page.keyboard.press('Control+A');
  await page.keyboard.press('Delete');

  // Count existing diagram nodes (should be 0 after wipe).
  const initialCount = await page.locator('[data-kind="mermaid"], [data-kind="excalidraw"]').count();

  // Open picker.
  await editor.pressSequentially('/diagram', { delay: 10 });
  await page.getByRole('button', { name: 'Diagram' }).first().click();

  // Picker visible.
  await expect(page.getByRole('button', { name: 'Mermaid' })).toBeVisible({ timeout: 5_000 });
  await expect(page.getByRole('button', { name: 'Excalidraw' })).toBeVisible();

  // Press Esc.
  await page.keyboard.press('Escape');

  // Picker gone.
  await expect(page.getByRole('button', { name: 'Mermaid' })).toBeHidden({ timeout: 3_000 });

  // No new diagram inserted.
  const afterCount = await page.locator('[data-kind="mermaid"], [data-kind="excalidraw"]').count();
  expect(afterCount).toBe(initialCount);
});

test('KindPicker: outside click closes without insert', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  await editor.click();
  await page.keyboard.press('Control+A');
  await page.keyboard.press('Delete');

  const initialCount = await page.locator('[data-kind="mermaid"], [data-kind="excalidraw"]').count();

  // Open picker.
  await editor.pressSequentially('/diagram', { delay: 10 });
  await page.getByRole('button', { name: 'Diagram' }).first().click();
  await expect(page.getByRole('button', { name: 'Mermaid' })).toBeVisible({ timeout: 5_000 });

  // Click outside picker (top-left corner of viewport, far from any picker element).
  await page.mouse.click(5, 5);

  // Picker gone.
  await expect(page.getByRole('button', { name: 'Mermaid' })).toBeHidden({ timeout: 3_000 });

  const afterCount = await page.locator('[data-kind="mermaid"], [data-kind="excalidraw"]').count();
  expect(afterCount).toBe(initialCount);
});

test('KindPicker: clicking Mermaid inserts mermaid diagram', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  await editor.click();
  await page.keyboard.press('Control+A');
  await page.keyboard.press('Delete');

  await editor.pressSequentially('/diagram', { delay: 10 });
  await page.getByRole('button', { name: 'Diagram' }).first().click();
  await page.getByRole('button', { name: 'Mermaid' }).click();

  const mermaidNode = page.locator('[data-kind="mermaid"]').last();
  await expect(mermaidNode).toBeVisible({ timeout: 10_000 });
  await expect(mermaidNode.locator('.sp3-mermaid-svg svg')).toBeVisible({ timeout: 10_000 });
});
```

- [ ] **Step 8.2: Run the specs**

```bash
cd /d/DMS-2/web
npx playwright test sp3-document-diagram-kindpicker --reporter=list
```

Expected: 3/3 PASS.

If "outside click" test flakes (the captured-phase mousedown may race with tippy's own listeners), tune the wait or click coordinate.

- [ ] **Step 8.3: Commit**

```bash
git add web/tests/sp3-document-diagram-kindpicker.spec.ts
git commit -m "test(web/e2e): KindPicker UX — Esc, outside-click, Mermaid insert"
```

---

## Task 9: README + final verification

**Files:**
- Modify: `README.md`

- [ ] **Step 9.1: Update README diagram section**

Open `README.md`. Find the "Diagram embed (Mermaid)" section added in Phase 1. Update title + content to:

```markdown
### Diagram embed (Mermaid + Excalidraw)

- Slash command `/diagram` → KindPicker → pilih Mermaid atau Excalidraw.
- **Mermaid**: text source di-edit side-by-side dengan live preview (debounce 300ms). 64KB cap.
- **Excalidraw**: full-card canvas editor (drag-drop shapes, drawing tools). 256KB cap. View mode render static SVG via `exportToSvg`.
- Sumber disimpan sebagai TipTap node attribute (sync via Y.js).
- Edit lock per node via awareness — user lain lihat banner kuning dan tombol Edit disabled.
- Resize handle (drag pojok kanan-bawah) + alignment (left/center/right) via toolbar.
- Bundle Mermaid (~600KB) dan Excalidraw (~1MB) di-lazy-load — tidak masuk initial bundle SP3.

Driver Drawio menyusul di Phase 3 — framework `DiagramNode` sudah extensible.
```

- [ ] **Step 9.2: Final verification**

```bash
cd /d/DMS-2/web && npm run typecheck && npm run build
cd /d/DMS-2 && go build ./...
```

Expected: typecheck clean, web build success, go build success.

- [ ] **Step 9.3: Commit**

```bash
git add README.md
git commit -m "docs(sp3): update diagram embed section for Excalidraw (Phase 2)"
```

---

## Merge ke SP3

- [ ] **Step M.1: Verify SP3 up to date**

```bash
git fetch origin 2>/dev/null
git log --oneline SP3..origin/SP3 2>/dev/null
```

If commits behind, rebase: `git rebase SP3`.

- [ ] **Step M.2: Fast-forward merge**

```bash
git checkout SP3
git merge --ff-only SP3-diagram-excalidraw
```

Expected: fast-forward. Verify with `git log --oneline -10`.

- [ ] **Step M.3: Delete branch + post-merge typecheck**

```bash
git branch -d SP3-diagram-excalidraw
cd web && npm run typecheck
```

Expected: branch deleted, typecheck clean.

- [ ] **Step M.4: Update memory**

Create session log `session_2026-05-25-sp3-diagram-excalidraw.md` summarizing what shipped. Append entry to `MEMORY.md`.

---

## Risks & mitigations

| Risk | Detection | Mitigation |
|---|---|---|
| Excalidraw `Excalidraw` component default export type doesn't match `React.ComponentType<Record<string, unknown>>` cast | Step 3.3 typecheck fails | Cast via `as unknown as React.ComponentType<...>`. Excalidraw types are detailed; cast is acceptable for Phase 2 — tight typing follow-up. |
| `exportToSvg` returns SVGSVGElement; appendChild + max-width style may not be enough for proper resize | View renders too small/large at small card widths | Wrap in `<div style={maxWidth: '100%'}>`; alternatively force `svg.setAttribute('width', '100%')`. Test in Step 4.3 manual smoke. |
| Initial Excalidraw canvas mount → onChange fires immediately with same data, debounce flushes a no-op update | Y.js sync sees redundant update; not a bug but extra traffic | Acceptable; debounce 500ms already low-cost. |
| `apiRef.current` may be null if Selesai clicked before Excalidraw fully mounts | Race during initial chunk load | flushAndClose guards `if (api)`. Worst case: pending debounced flush still fires after unmount (onChangeRef is a ref — survives unmount). |
| KindPicker outside-click handler fires immediately on the mousedown that triggered the slash-menu Enter | Picker closes before user can interact | `setTimeout(..., 0)` defers handler attachment to next tick. Verify in Step 6.4 + 8.2. |
| Excalidraw onChange types incompatible with `(elements, appState) => void` signature | typecheck fails | Cast `handleChange` to `any` or use Excalidraw's exported type if available. |

---

## Estimated effort

- Pre-flight + Task 1: ~1 hour (cap helper)
- Task 2-3: ~3 hours (driver View + Editor)
- Task 4: ~30 min (registry + smoke)
- Task 5-6: ~2 hours (KindPicker + slash integration)
- Task 7-8: ~2 hours (E2E specs + debugging selectors)
- Task 9 + merge: ~30 min
- **Total: ~8-9 jam** (1 sesi kerja penuh)
