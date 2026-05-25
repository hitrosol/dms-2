# SP3 Diagram Embed — Phase 3 (Drawio) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tambahkan Drawio sebagai driver ketiga (final) di framework `DiagramNode` via iframe ke `embed.diagrams.net`. Source XML disimpan, plus SVG snapshot di-cache untuk render cepat di view mode.

**Architecture:** Driver baru `drivers/drawio.tsx` di lazy registry. New `preview` attr di DiagramNode untuk cached SVG. Per-kind cap bumped (drawio 512KB). DOMPurify sanitize SVG sebelum `dangerouslySetInnerHTML`. Edit mode = blocking fullscreen modal (parity Excalidraw) wrapping iframe with postMessage protocol (load XML on init, export {xml, svg} on Save).

**Tech Stack:** TypeScript, React 18, TipTap 2.27 (existing), `dompurify@^3` + `@types/dompurify` (new, ~70KB), iframe ke embed.diagrams.net (external), Playwright untuk E2E.

**Spec reference:** `docs/superpowers/specs/2026-05-25-sp3-diagram-drawio-design.md`

**Branch target:** `SP3-diagram-drawio` (sub-branch dari `SP3`) → fast-forward ke `SP3`.

---

## File Structure

**New files:**
```
web/src/modules/sp3/documents/editor/diagram/drivers/
  └── drawio.tsx            ← NEW: View (DOMPurify+innerHTML), Editor (iframe+postMessage)
```

**Modified:**
- `web/src/modules/sp3/documents/editor/diagram/types.ts` — add `preview: string` to `DriverViewProps`.
- `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts` — add `preview` attr, bump `KIND_MAX_BYTES.drawio` to 512KB, extend `DiagramAttrs`, insertDiagram default.
- `web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx` — pass `preview` prop to `<View />`.
- `web/src/modules/sp3/documents/editor/diagram/registry.ts` — uncomment drawio loader.
- `web/src/modules/sp3/documents/editor/SlashCommand.tsx` — add "Drawio" item with Network icon.
- `web/package.json` — `dompurify`, `@types/dompurify` deps.
- `README.md` — Diagram embed section update.

**New E2E spec:**
- `web/tests/sp3-document-diagram-drawio.spec.ts`

**No backend changes.**

---

## Pre-flight

- [ ] **Step 0.1: Sub-branch dari SP3**

```bash
git checkout SP3
git pull --ff-only 2>/dev/null || true
git checkout -b SP3-diagram-drawio
```

Expected: branch baru `SP3-diagram-drawio` aktif, head match SP3 (`d5faac4` atau lebih baru).

- [ ] **Step 0.2: Pastikan stack up**

```bash
docker compose up -d postgres collab
```

Expected: containers running.

- [ ] **Step 0.3: Install DOMPurify**

```bash
cd web
npm install dompurify@^3
npm install -D @types/dompurify@^3
```

Expected: deps muncul di `web/package.json`.

- [ ] **Step 0.4: Verify build clean**

```bash
cd web && npm run typecheck && npm run build
```

Expected: typecheck clean, build success. DOMPurify belum di-import → tree-shaken, bundle unchanged.

- [ ] **Step 0.5: Commit**

```bash
cd /d/DMS-2
git add web/package.json web/package-lock.json
git commit -m "build(sp3): add dompurify dep (for drawio preview sanitization)"
```

---

## Task 1: Schema add `preview` attr + bump drawio cap + extend DriverViewProps

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/diagram/types.ts`
- Modify: `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts`

**Why:** Schema foundation for cached SVG snapshot. Drawio's View renders from `preview`, not source. Mermaid/Excalidraw ignore.

- [ ] **Step 1.1: Extend `DriverViewProps`**

Edit `web/src/modules/sp3/documents/editor/diagram/types.ts`. Find:
```ts
export interface DriverViewProps {
  source: string;
  version: number;
}
```

Replace with:
```ts
export interface DriverViewProps {
  source: string;
  version: number;
  preview: string;  // SVG snapshot for drivers that pre-render (drawio). Empty for Mermaid/Excalidraw.
}
```

- [ ] **Step 1.2: Add `preview` to `DiagramAttrs` + `addAttributes()` in DiagramNode.ts**

Edit `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts`.

Find `DiagramAttrs` interface (around line 26). After `align`, add:
```ts
preview: string;
```

Full interface should look:
```ts
export interface DiagramAttrs {
  diagramId: string | null;
  kind: DiagramKind;
  source: string;
  version: number;
  width: number | null;
  align: 'left' | 'center' | 'right';
  preview: string;
}
```

Find `addAttributes()` method. After the `align` entry, add a new entry for `preview`:
```ts
preview: {
  default: '',
  parseHTML: (el) => (el as HTMLElement).getAttribute('data-preview') ?? '',
  renderHTML: (attrs) => (attrs.preview ? { 'data-preview': String(attrs.preview) } : {}),
},
```

- [ ] **Step 1.3: Add `preview` to `insertDiagram` default**

In `addCommands().insertDiagram`, find the `full` attrs object. After `align`, add:
```ts
preview: attrs.preview ?? '',
```

- [ ] **Step 1.4: Bump drawio cap to 512KB**

Find `KIND_MAX_BYTES`:
```ts
const KIND_MAX_BYTES: Record<DiagramKind, number> = {
  mermaid: 64 * 1024,
  excalidraw: 256 * 1024,
  drawio: 64 * 1024,
};
```

Change `drawio: 64 * 1024` to `drawio: 512 * 1024`.

- [ ] **Step 1.5: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean. The DriverViewProps extension affects Mermaid + Excalidraw drivers but they destructure only `{source, version}` — adding a third prop doesn't break.

Verify by checking that mermaid.tsx + excalidraw.tsx still type-check. If TS complains anywhere about missing `preview`, that's a regression — investigate.

- [ ] **Step 1.6: Commit**

```bash
cd /d/DMS-2
git add web/src/modules/sp3/documents/editor/diagram/types.ts \
        web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts
git commit -m "feat(sp3/diagram): add preview attr + bump drawio cap to 512KB"
```

---

## Task 2: Pass `preview` from DiagramNodeView to View

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx`

- [ ] **Step 2.1: Wire `preview` prop**

Read `DiagramNodeView.tsx`. Find the line that renders the driver's View:
```tsx
<View source={source} version={version} />
```

Change to:
```tsx
<View source={source} version={version} preview={String(node.attrs.preview ?? '')} />
```

- [ ] **Step 2.2: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean.

- [ ] **Step 2.3: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx
git commit -m "feat(sp3/diagram): pass preview prop to driver View"
```

---

## Task 3: Drawio driver — defaultSource + View (DOMPurify) + Editor stub

**Files:**
- Create: `web/src/modules/sp3/documents/editor/diagram/drivers/drawio.tsx`

**Why:** Scaffold drawio driver with empty Editor stub. Validates registry wiring before tackling the iframe protocol (Task 4).

- [ ] **Step 3.1: Write drawio.tsx**

Create `web/src/modules/sp3/documents/editor/diagram/drivers/drawio.tsx` with:

```tsx
import { AlertTriangle } from 'lucide-react';
import DOMPurify from 'dompurify';
import type { DiagramDriver, DriverEditorProps, DriverViewProps } from '../types';

const DEFAULT_DRAWIO_XML =
  '<mxfile><diagram id="default" name="Page-1"><mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/></root></mxGraphModel></diagram></mxfile>';

function DrawioView({ preview }: DriverViewProps) {
  if (!preview || preview.trim().length === 0) {
    return (
      <div className="text-sm text-muted-foreground italic">
        Diagram belum di-render. Klik Edit + Save untuk regenerate.
      </div>
    );
  }
  const sanitized = DOMPurify.sanitize(preview, {
    USE_PROFILES: { svg: true, svgFilters: true },
  });
  return (
    <div
      className="sp3-drawio-svg flex justify-center"
      dangerouslySetInnerHTML={{ __html: sanitized }}
    />
  );
}

// Stub Editor; Task 4 implements iframe + postMessage protocol.
function DrawioEditorStub({ onClose }: DriverEditorProps) {
  return (
    <div className="fixed inset-0 z-50 flex flex-col bg-background p-8">
      <div className="flex items-start gap-2 text-destructive max-w-md">
        <AlertTriangle className="w-5 h-5 mt-0.5 shrink-0" />
        <div className="flex-1">
          Editor Drawio belum diimplementasi (Task 4).
          <button type="button" onClick={onClose} className="ml-2 underline">
            Tutup
          </button>
        </div>
      </div>
    </div>
  );
}

const driver: DiagramDriver = {
  kind: 'drawio',
  label: 'Drawio',
  iconName: 'Network',
  defaultSource: DEFAULT_DRAWIO_XML,
  validate: undefined,
  View: DrawioView,
  Editor: DrawioEditorStub,
  maxSourceBytes: 512 * 1024,
};

export default driver;
```

- [ ] **Step 3.2: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean. DOMPurify import resolves via installed deps.

- [ ] **Step 3.3: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/drivers/drawio.tsx
git commit -m "feat(sp3/diagram): drawio driver skeleton — View via DOMPurify + Editor stub"
```

---

## Task 4: Drawio driver — Editor (iframe + postMessage protocol)

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/diagram/drivers/drawio.tsx`

**Why:** Heart of Phase 3. Iframe to `embed.diagrams.net` with full postMessage handshake: load XML on init, export {xml, svg} on parent Save, dirty tracking, 3-button modal UX.

- [ ] **Step 4.1: Replace stub with real Editor**

Read current `drivers/drawio.tsx`. Replace the `DrawioEditorStub` function entirely with the real `DrawioEditor` component:

```tsx
import { useCallback, useEffect, useRef, useState } from 'react';
import { AlertTriangle, Save, LogOut, X, Check } from 'lucide-react';
import DOMPurify from 'dompurify';
import type { DiagramDriver, DriverEditorProps, DriverViewProps } from '../types';

// (existing DEFAULT_DRAWIO_XML constant stays)

const EMBED_URL = 'https://embed.diagrams.net/?embed=1&proto=json&spin=1&modified=unsavedChanges';
const INIT_TIMEOUT_MS = 15_000;

interface DrawioExportData {
  xml?: string;
  data?: string; // SVG inline (when format=xmlsvg, drawio returns SVG as data)
}

interface DrawioMessage {
  event?: string;
  xml?: string;
  data?: string;
}

// (DrawioView stays the same)

function DrawioEditor({ source, version, onChange, onClose }: DriverEditorProps) {
  void version;
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const iframeRef = useRef<HTMLIFrameElement | null>(null);
  const onChangeRef = useRef(onChange);
  const previewRef = useRef<string>('');           // Latest exported SVG (held until Save click commits)
  const xmlRef = useRef<string>(source);            // Latest exported XML
  const dirtyRef = useRef(false);
  const pendingExitAfterExportRef = useRef(false);  // Save & Exit: wait for export response then close
  const [iframeError, setIframeError] = useState<string | null>(null);
  const [iframeReady, setIframeReady] = useState(false);
  const [savedIndicator, setSavedIndicator] = useState(false);

  useEffect(() => { onChangeRef.current = onChange; }, [onChange]);

  // Init timeout — if no 'init' event arrives, show error.
  useEffect(() => {
    if (iframeReady) return;
    const t = window.setTimeout(() => {
      if (!iframeReady) setIframeError('Editor drawio gagal dimuat. Cek koneksi internet.');
    }, INIT_TIMEOUT_MS);
    return () => window.clearTimeout(t);
  }, [iframeReady]);

  // postMessage handler.
  useEffect(() => {
    function onMessage(e: MessageEvent) {
      // Only accept messages from drawio iframe.
      if (e.source !== iframeRef.current?.contentWindow) return;
      let msg: DrawioMessage | null = null;
      try {
        msg = typeof e.data === 'string' ? JSON.parse(e.data) as DrawioMessage : (e.data as DrawioMessage);
      } catch {
        return;
      }
      if (!msg || typeof msg !== 'object' || !msg.event) return;

      if (msg.event === 'init') {
        setIframeReady(true);
        // Send the current XML for drawio to load.
        iframeRef.current?.contentWindow?.postMessage(
          JSON.stringify({ action: 'load', xml: source }),
          '*',
        );
      } else if (msg.event === 'save' || msg.event === 'autosave') {
        // Drawio's internal save signal — user pressed Ctrl+S or autosave triggered.
        // Mark dirty; do NOT auto-persist. Parent Save button is the explicit commit.
        dirtyRef.current = true;
      } else if (msg.event === 'export') {
        // Response to our 'export' request — contains both XML and SVG.
        const xml = (msg as DrawioMessage & { xml?: string }).xml ?? '';
        const svg = msg.data ?? '';
        if (xml) xmlRef.current = xml;
        if (svg) previewRef.current = svg;
        // Commit to node attrs.
        onChangeRef.current(xml || source);
        // We need to ALSO persist the preview — but onChange signature only takes source.
        // Workaround: persist both via setNodeAttribute. See Step 4.2 for how DiagramNodeView
        // is updated to expose updateAttributes via a wider onChange contract — but since we
        // can't change the existing driver contract, we hack via a custom event mechanism.
        // SIMPLER: extend onChange to accept extra attrs (Step 4.3).
        // Until that lands: store only source, lose preview. DON'T leave this as final.
        dirtyRef.current = false;
        setSavedIndicator(true);
        window.setTimeout(() => setSavedIndicator(false), 1500);
        if (pendingExitAfterExportRef.current) {
          pendingExitAfterExportRef.current = false;
          onClose();
        }
      }
    }
    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [source]);

  // Auto-focus wrapper for Esc.
  useEffect(() => { wrapperRef.current?.focus(); }, []);

  const requestExport = useCallback(() => {
    iframeRef.current?.contentWindow?.postMessage(
      JSON.stringify({ action: 'export', format: 'xmlsvg', xml: 1 }),
      '*',
    );
  }, []);

  const handleSave = useCallback(() => {
    if (!iframeReady) return;
    pendingExitAfterExportRef.current = false;
    requestExport();
  }, [iframeReady, requestExport]);

  const handleSaveExit = useCallback(() => {
    if (!iframeReady) {
      onClose();
      return;
    }
    if (!dirtyRef.current && xmlRef.current === source) {
      // Nothing to save — close immediately.
      onClose();
      return;
    }
    pendingExitAfterExportRef.current = true;
    requestExport();
  }, [iframeReady, onClose, requestExport, source]);

  const handleClose = useCallback(() => {
    if (dirtyRef.current) {
      const proceed = window.confirm('Ada perubahan yang belum disimpan. Tutup tanpa simpan?');
      if (!proceed) return;
    }
    onClose();
  }, [onClose]);

  const handleRetry = useCallback(() => {
    setIframeError(null);
    setIframeReady(false);
    // Force iframe re-mount via key change.
    iframeRef.current?.contentWindow?.location.replace(EMBED_URL);
  }, []);

  if (iframeError) {
    return (
      <div className="fixed inset-0 z-50 flex flex-col items-center justify-center bg-background p-8">
        <div className="flex items-start gap-2 text-destructive max-w-md">
          <AlertTriangle className="w-5 h-5 mt-0.5 shrink-0" />
          <div className="flex-1">
            {iframeError}
            <div className="mt-3 flex gap-2">
              <button
                type="button"
                onClick={handleRetry}
                className="text-xs px-3 py-1.5 rounded border border-border bg-background hover:bg-muted"
              >
                Coba lagi
              </button>
              <button
                type="button"
                onClick={onClose}
                className="text-xs px-3 py-1.5 rounded border border-border bg-background hover:bg-muted"
              >
                Tutup
              </button>
            </div>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div
      ref={wrapperRef}
      tabIndex={-1}
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.preventDefault();
          handleClose();
        }
      }}
      role="dialog"
      aria-modal="true"
      className="fixed inset-0 z-50 flex flex-col bg-background outline-none"
    >
      <div className="flex items-center justify-between border-b border-border px-3 py-2 bg-muted/40 shrink-0">
        <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
          Drawio diagram
        </span>
        <div className="flex items-center gap-2">
          {savedIndicator && (
            <span className="text-xs text-green-700 flex items-center gap-1">
              <Check className="w-3.5 h-3.5" />
              Tersimpan
            </span>
          )}
          <button
            type="button"
            onClick={handleSave}
            disabled={!iframeReady}
            className="text-xs px-3 py-1.5 rounded border border-border bg-background hover:bg-muted disabled:opacity-50 flex items-center gap-1.5"
            title="Simpan tanpa keluar"
          >
            <Save className="w-3.5 h-3.5" />
            Save
          </button>
          <button
            type="button"
            onClick={handleSaveExit}
            disabled={!iframeReady}
            className="text-xs px-3 py-1.5 rounded bg-primary text-primary-foreground hover:opacity-90 disabled:opacity-50 flex items-center gap-1.5"
            title="Simpan dan tutup"
          >
            <LogOut className="w-3.5 h-3.5" />
            Save &amp; Exit
          </button>
          <button
            type="button"
            onClick={handleClose}
            className="text-xs px-3 py-1.5 rounded border border-border bg-background hover:bg-muted text-destructive flex items-center gap-1.5"
            title="Tutup tanpa menyimpan"
          >
            <X className="w-3.5 h-3.5" />
            Close
          </button>
        </div>
      </div>
      <div className="flex-1 min-h-0 relative">
        {!iframeReady && (
          <div className="absolute inset-0 flex items-center justify-center text-sm text-muted-foreground bg-background/80 z-10">
            Memuat editor drawio…
          </div>
        )}
        <iframe
          ref={iframeRef}
          src={EMBED_URL}
          title="Drawio editor"
          className="w-full h-full border-0"
          allow="clipboard-read; clipboard-write"
        />
      </div>
    </div>
  );
}

const driver: DiagramDriver = {
  kind: 'drawio',
  label: 'Drawio',
  iconName: 'Network',
  defaultSource: DEFAULT_DRAWIO_XML,
  validate: undefined,
  View: DrawioView,
  Editor: DrawioEditor,
  maxSourceBytes: 512 * 1024,
};

export default driver;
```

**IMPORTANT — preview persistence:** The above code calls `onChangeRef.current(xml)` on export, which updates `source` attr but NOT `preview` attr. The `DriverEditorProps.onChange` signature is currently `(source: string) => void`. We need to extend it so drivers can persist BOTH source + preview in one call.

That's the next step.

- [ ] **Step 4.2: Extend `DriverEditorProps.onChange` to accept extras**

Edit `web/src/modules/sp3/documents/editor/diagram/types.ts`. Find:
```ts
export interface DriverEditorProps {
  source: string;
  version: number;
  onChange: (source: string) => void;
  onClose: () => void;
}
```

Replace with:
```ts
export interface DriverEditorProps {
  source: string;
  version: number;
  onChange: (source: string, extras?: { preview?: string }) => void;
  onClose: () => void;
}
```

Edit `web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx`. Find where it passes `onChange` to the driver Editor (likely something like `onChange={(next) => { props.updateAttributes({ source: next }); ... }}`).

Change to:
```tsx
onChange={(next, extras) => {
  const update: { source: string; preview?: string } = { source: next };
  if (extras?.preview !== undefined) update.preview = extras.preview;
  props.updateAttributes(update);
  lock.acquire();
}}
```

(Adjust to match the existing surrounding code structure — particularly the `lock.acquire()` call if present.)

Existing drivers (mermaid, excalidraw) call `onChange(next)` — backward-compatible since `extras` is optional.

- [ ] **Step 4.3: Use the new onChange contract in DrawioEditor**

Go back to `drivers/drawio.tsx`. In the `'export'` event handler, change:
```ts
onChangeRef.current(xml || source);
```
To:
```ts
onChangeRef.current(xml || source, { preview: svg });
```

- [ ] **Step 4.4: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean.

- [ ] **Step 4.5: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/types.ts \
        web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx \
        web/src/modules/sp3/documents/editor/diagram/drivers/drawio.tsx
git commit -m "feat(sp3/diagram): drawio Editor — iframe + postMessage protocol + preview persistence"
```

---

## Task 5: Register Drawio in registry

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/diagram/registry.ts`

- [ ] **Step 5.1: Uncomment drawio loader**

Edit `web/src/modules/sp3/documents/editor/diagram/registry.ts`. Find:
```ts
drawio: undefined,     // Phase 3
```

Change to:
```ts
drawio: () => import('./drivers/drawio'),
```

- [ ] **Step 5.2: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean. Build output should include a drawio chunk (~5KB wrapper) + DOMPurify chunk (~70KB) separate from main bundle.

- [ ] **Step 5.3: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/registry.ts
git commit -m "feat(sp3/diagram): register drawio driver in registry"
```

---

## Task 6: SlashCommand — add Drawio item

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/SlashCommand.tsx`

- [ ] **Step 6.1: Add Drawio item**

Read `web/src/modules/sp3/documents/editor/SlashCommand.tsx`. Find the existing Excalidraw item:

```ts
{ title: 'Excalidraw', keywords: ['diagram', 'draw', 'excalidraw', 'gambar'], icon: Pencil, command: async (editor) => {
  try {
    const { default: driver } = await import('./diagram/drivers/excalidraw');
    editor.chain().focus().insertDiagram({ kind: driver.kind, source: driver.defaultSource }).run();
  } catch (err) {
    // eslint-disable-next-line no-console
    console.error('[diagram] gagal memuat driver excalidraw', err);
  }
} },
```

Add a new Drawio item right after it (no separator — same group as Mermaid + Excalidraw):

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

Add `Network` to the lucide-react imports at top of file. Currently they import `Workflow, Pencil` (and others). Extend to:

```ts
import {
  Heading1, Heading2, Heading3, List, ListOrdered, CheckSquare,
  Quote, Code, Minus, Table as TableIcon, Image as ImageIcon, Workflow, Pencil, Network, type LucideIcon,
} from 'lucide-react';
```

- [ ] **Step 6.2: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean.

- [ ] **Step 6.3: Manual smoke (controller will do rebuild + restart)**

After commit, controller will rebuild embed + restart server. User can then:
1. Type `/drawio` → "Drawio" item appears.
2. Click → drawio node inserted with "Diagram belum di-render" placeholder.
3. Click Edit → modal opens with iframe to embed.diagrams.net + 3 buttons.
4. (Manual test only) draw shapes inside iframe → click parent Save → modal stays open, "Tersimpan ✓" appears, source + preview persisted.
5. Click Save & Exit → modal closes, view mode renders preview SVG.

- [ ] **Step 6.4: Commit**

```bash
git add web/src/modules/sp3/documents/editor/SlashCommand.tsx
git commit -m "feat(sp3/diagram): slash command — add Drawio item"
```

---

## Task 7: E2E spec — Drawio insert + modal open/close + persist

**Files:**
- Create: `web/tests/sp3-document-diagram-drawio.spec.ts`

**Why:** Verify insert, modal mount, and reload persistence. Iframe content interaction is cross-origin (embed.diagrams.net) — can't drive deterministically via Playwright. Skip drawing simulation.

- [ ] **Step 7.1: Write spec**

Create `web/tests/sp3-document-diagram-drawio.spec.ts`:

```ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('insert drawio diagram via slash, edit modal opens + closes, persist', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  // Wipe doc first.
  await editor.click();
  await page.keyboard.press('Control+A');
  await page.keyboard.press('Delete');

  // Insert via flat slash menu.
  await editor.pressSequentially('/drawio', { delay: 10 });
  await page.getByRole('button', { name: 'Drawio' }).first().click();

  // Drawio diagram node inserted; shows empty placeholder.
  const diagramNode = page.locator('[data-kind="drawio"]').last();
  await expect(diagramNode).toBeVisible({ timeout: 10_000 });
  await expect(diagramNode).toContainText(/Diagram belum di-render/, { timeout: 5_000 });

  // Click Edit → fullscreen modal mounts.
  await diagramNode.hover();
  await diagramNode.getByRole('button', { name: 'Edit diagram' }).first().click();

  // Modal dialog visible with iframe + 3 buttons.
  const modal = page.locator('[role="dialog"][aria-modal="true"]');
  await expect(modal).toBeVisible({ timeout: 15_000 });
  await expect(modal.locator('iframe[src*="embed.diagrams.net"]')).toBeVisible({ timeout: 15_000 });
  await expect(modal.getByRole('button', { name: /^Save$/ })).toBeVisible();
  await expect(modal.getByRole('button', { name: /Save & Exit/ })).toBeVisible();
  await expect(modal.getByRole('button', { name: /^Close$/ })).toBeVisible();

  // Close without saving (dirty flag should be false — we never interacted with iframe).
  await modal.getByRole('button', { name: /^Close$/ }).click();
  await expect(modal).toBeHidden({ timeout: 5_000 });

  // Diagram still in doc; reload persists.
  await page.waitForTimeout(2_000);
  await page.reload();
  const reloaded = page.locator('[data-kind="drawio"]').last();
  await expect(reloaded).toBeVisible({ timeout: 15_000 });
  await expect(reloaded).toContainText(/Diagram belum di-render/, { timeout: 5_000 });
});
```

- [ ] **Step 7.2: Stack prep + run**

Before running E2E, controller will:
1. Rebuild embed (`cd web && npm run build && cp -r dist/* ../internal/platform/httpserver/webdist/`).
2. Kill stale :8080 + restart server (`set -a && source .env && set +a && go run ./cmd/server`).
3. Verify HTTP 200.

Then run:
```bash
cd /d/DMS-2/web
npx playwright test sp3-document-diagram-drawio --reporter=list
```

Expected: PASS.

If iframe load is slow (drawio first-time fetch from embed.diagrams.net), bump iframe `toBeVisible` timeout to 30_000.

- [ ] **Step 7.3: Commit**

```bash
cd /d/DMS-2
git add web/tests/sp3-document-diagram-drawio.spec.ts
git commit -m "test(web/e2e): drawio diagram insert + modal open/close + persist smoke"
```

---

## Task 8: README + final verification

**Files:**
- Modify: `README.md`

- [ ] **Step 8.1: Update README diagram section**

Open `README.md`. Find the existing "Diagram embed (Mermaid + Excalidraw)" section (from Phase 2). Replace with:

```markdown
### Diagram embed (Mermaid + Excalidraw + Drawio)

- Slash command `/diagram` → flat menu with **Mermaid**, **Excalidraw**, **Drawio** items (grouped).
- **Mermaid**: text source side-by-side editor + live preview (debounce 300ms). 64KB cap. ~600KB lazy chunk.
- **Excalidraw**: full-card canvas in blocking fullscreen modal + Save/Save&Exit/Close. 256KB cap. ~1MB lazy chunk.
- **Drawio**: iframe to `embed.diagrams.net` in blocking fullscreen modal + Save/Save&Exit/Close. 512KB cap. SVG snapshot cached for fast view mode. Drawio requires internet — editor loads from `embed.diagrams.net`; XML stays in the iframe sandbox (data tidak upload ke pihak ketiga). ~5KB driver + ~70KB DOMPurify (sanitize SVG).
- Source disimpan sebagai TipTap node attribute (sync via Y.js). Snapshot/restore inherits.
- Edit lock per node via awareness — user lain lihat banner kuning dan tombol Edit disabled.
- Resize handle (drag pojok kanan-bawah) + alignment (left/center/right) via toolbar.

Framework `DiagramNode` extensible — driver baru tinggal tambah file di `drivers/` + register di `registry.ts` + tambah icon di SlashCommand.
```

- [ ] **Step 8.2: Final verification**

```bash
cd /d/DMS-2/web && npm run typecheck && npm run build
cd /d/DMS-2 && go build ./...
```

All three must succeed.

- [ ] **Step 8.3: Commit**

```bash
cd /d/DMS-2
git add README.md
git commit -m "docs(sp3): update diagram embed section for Drawio (Phase 3)"
```

---

## Merge ke SP3

- [ ] **Step M.1: Verify SP3 head**

```bash
git fetch origin 2>/dev/null
git log --oneline SP3..origin/SP3 2>/dev/null
```

If commits behind, rebase: `git rebase SP3`.

- [ ] **Step M.2: Handle dirty webdist before checkout**

```bash
cd /d/DMS-2
git checkout HEAD -- internal/platform/httpserver/webdist/ 2>/dev/null
git clean -fd internal/platform/httpserver/webdist/ 2>/dev/null
```

(Webdist is gitignored per d5faac4 — but local build artifacts may need cleanup before switch.)

- [ ] **Step M.3: Fast-forward merge**

```bash
git checkout SP3
git merge --ff-only SP3-diagram-drawio
```

Expected: fast-forward.

- [ ] **Step M.4: Post-merge verify + branch delete**

```bash
cd web && npm run typecheck
cd /d/DMS-2
git branch -d SP3-diagram-drawio
```

Expected: typecheck clean, branch deleted.

- [ ] **Step M.5: Repopulate webdist + restart server for user**

```bash
cd /d/DMS-2/web && npm run build
cp -r dist/* ../internal/platform/httpserver/webdist/
```

(PowerShell kill stale :8080) then:
```bash
cd /d/DMS-2 && set -a && source .env && set +a && go run ./cmd/server > server.dev.log 2>&1 &
```

- [ ] **Step M.6: Update memory**

Create `session_2026-05-25-sp3-diagram-drawio.md` summarizing Phase 3. Append entry to `MEMORY.md`.

---

## Risks & mitigations

| Risk | Detection | Mitigation |
|---|---|---|
| `embed.diagrams.net` slow first load > 15s init timeout | Modal shows "gagal dimuat" banner | Bump `INIT_TIMEOUT_MS` if smoke shows it repeatedly. Drawio bundle is large (first paint can take 10s+ on slow connections). |
| Cross-origin iframe blocks postMessage | E2E times out on iframe ready | Verify drawio embed allows `*` origin via `?proto=json`. If sandboxing strict, may need explicit `data-origin` param. Test in smoke. |
| `e.source !== iframeRef.current?.contentWindow` filter rejects legit messages | Drawio events ignored | Some browsers report stale `contentWindow` references. Fall back to filtering by `e.origin === 'https://embed.diagrams.net'` if equality check too strict. |
| DOMPurify strips required SVG attributes | View mode shows broken/empty SVG | Test with realistic drawio export. May need `{ADD_TAGS: ['foreignObject', 'use'], ADD_ATTR: ['xmlns:xlink']}` config tweak. |
| Preview SVG very large (>1MB) bloats node | Y.js sync slow on big diagram saves | Phase 3 acceptable — drawio exports compact SVG by default. If problem appears, downscale via drawio's `format=xmlsvg&size=600` (param to limit dimensions). |
| Save click before iframe ready → no-op | User confused by silent failure | Save/Save&Exit buttons `disabled` until `iframeReady` (already in spec). |
| Drawio dirty event semantics inconsistent | Close warns or doesn't warn unexpectedly | `dirtyRef` strategy may need tuning during smoke. Current: any `'save'`/`'autosave'` from iframe → dirty. Cleared on parent Save. |

---

## Estimated effort

- Pre-flight + Task 1-3: ~2 jam (schema, scaffolding, View)
- Task 4: ~3 jam (iframe + postMessage protocol, dirty tracking, error handling)
- Task 5-6: ~1 jam (registry + slash)
- Task 7-8: ~2 jam (E2E + README + final verify)
- Merge: ~30 min
- **Total: ~8-9 jam** (1 sesi kerja penuh)
