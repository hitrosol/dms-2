# SP3 Diagram Embed — Phase 1 (Mermaid) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tambahkan generic `DiagramNode` framework + Mermaid driver pertama ke SP3 document editor, lengkap dengan inline side-by-side edit UX, per-user awareness lock, dan rendering di PublishedView.

**Architecture:** Satu TipTap custom node `diagram` (atom, draggable) dengan attrs `{ diagramId, kind, source, version }`. NodeView React me-resolve driver per `kind` lewat lazy registry (Phase 1 hanya `mermaid`). Lock via field `editingDiagramId` di `HocuspocusProvider.awareness` existing. Tidak ada perubahan backend — source persists lewat ProseMirror JSON + Y.js sync existing.

**Tech Stack:** TypeScript, React 18, TipTap 2.27 (custom Node + ReactNodeViewRenderer), Yjs + Hocuspocus (existing), mermaid 11 (new dep, lazy-loaded), Tailwind + shadcn primitives, Playwright untuk E2E.

**Spec reference:** `docs/superpowers/specs/2026-05-25-sp3-diagram-embed-design.md`

**Branch target:** `SP3-diagram-mermaid` (sub-branch dari `SP3`) → merge ke `SP3` saat selesai.

---

## File Structure (Phase 1)

```
web/src/modules/sp3/documents/editor/diagram/
  ├── types.ts                ← DiagramDriver interface + shared types
  ├── registry.ts             ← Map<kind, () => Promise<{default: DiagramDriver}>>
  ├── DiagramNode.ts          ← TipTap Node extension
  ├── DiagramNodeView.tsx     ← React NodeView (view/edit mode + lock awareness)
  ├── DiagramKindPicker.tsx   ← Submenu pilih kind (Phase 1: 1 entry)
  ├── DiagramLockBanner.tsx   ← Banner "Sedang diedit oleh …"
  ├── useDiagramLock.ts       ← Hook: read/write editingDiagramId di awareness
  └── drivers/
        └── mermaid.tsx       ← Driver Mermaid (View + Editor + validate)
```

**Modified files:**
- `web/src/modules/sp3/documents/editor/extensions.ts` — daftarkan `DiagramNode` di `editorExtensions` + `collabExtensions` (publishedExtensions sudah filter dari editorExtensions, auto inherit).
- `web/src/modules/sp3/documents/editor/SlashCommand.tsx` — tambah item "Diagram".
- `web/package.json` — tambah `mermaid` dependency.

**New E2E specs:**
- `web/tests/sp3-document-diagram-mermaid.spec.ts` — single-user happy path
- `web/tests/sp3-document-diagram-lock.spec.ts` — multi-user lock

---

## Pre-flight

- [ ] **Step 0.1: Create dan checkout sub-branch dari SP3**

```bash
git checkout SP3
git pull --ff-only
git checkout -b SP3-diagram-mermaid
```

Expected: branch baru `SP3-diagram-mermaid` aktif, head sama dengan SP3.

- [ ] **Step 0.2: Pastikan SP3 stack jalan**

```bash
docker compose up -d postgres collab
go run ./cmd/migrate up
go run ./cmd/seed-e2e
```

Expected: Postgres + collab sidecar up, migrations sudah pada head, seed e2e idempotent sukses.

- [ ] **Step 0.3: Install mermaid (lazy-loaded, tidak masuk initial bundle)**

```bash
cd web
npm install mermaid@^11
```

Expected: `mermaid` muncul di `web/package.json` dependencies. Versi >= 11.

- [ ] **Step 0.4: Verifikasi build masih hijau**

```bash
cd web && npm run typecheck && npm run build
```

Expected: `tsc --noEmit` clean, `vite build` sukses. Bundle awal `index-*.js` ukurannya kurang lebih sama dengan sebelum install (mermaid belum di-import di mana-mana, tree-shaken).

- [ ] **Step 0.5: Commit**

```bash
git add web/package.json web/package-lock.json
git commit -m "build(sp3): add mermaid dep (lazy-loaded for diagram embed)"
```

---

## Task 1: Driver framework — types & registry

**Files:**
- Create: `web/src/modules/sp3/documents/editor/diagram/types.ts`
- Create: `web/src/modules/sp3/documents/editor/diagram/registry.ts`

**Why:** Establish contract semua driver harus implement. Registry = single source of truth untuk daftar diagram kind tersedia. Tasks lain konsumsi interface ini.

- [ ] **Step 1.1: Write types.ts**

```ts
// web/src/modules/sp3/documents/editor/diagram/types.ts
import type { ComponentType } from 'react';

export type DiagramKind = 'mermaid' | 'excalidraw' | 'drawio';

export interface DriverViewProps {
  source: string;
  version: number;
}

export interface DriverEditorProps {
  source: string;
  version: number;
  onChange: (source: string) => void;
  onClose: () => void;
}

export type ValidateResult = { ok: true } | { ok: false; error: string };

export interface DiagramDriver {
  kind: DiagramKind;
  label: string;
  iconName: string;                            // lucide-react icon name; resolve di KindPicker
  defaultSource: string;
  validate?(source: string): ValidateResult;   // optional; kalau absen anggap selalu ok
  View: ComponentType<DriverViewProps>;
  Editor: ComponentType<DriverEditorProps>;
  maxSourceBytes?: number;                     // override default 64KB di-enforce node
}
```

- [ ] **Step 1.2: Write registry.ts**

```ts
// web/src/modules/sp3/documents/editor/diagram/registry.ts
import type { DiagramDriver, DiagramKind } from './types';

type DriverLoader = () => Promise<{ default: DiagramDriver }>;

const loaders: Record<DiagramKind, DriverLoader | undefined> = {
  mermaid: () => import('./drivers/mermaid'),
  excalidraw: undefined, // Phase 2
  drawio: undefined,     // Phase 3
};

const cache = new Map<DiagramKind, DiagramDriver>();

export function availableKinds(): DiagramKind[] {
  return (Object.keys(loaders) as DiagramKind[]).filter((k) => loaders[k] !== undefined);
}

export async function loadDriver(kind: DiagramKind): Promise<DiagramDriver> {
  const cached = cache.get(kind);
  if (cached) return cached;
  const loader = loaders[kind];
  if (!loader) throw new Error(`Diagram kind belum didukung: ${kind}`);
  const mod = await loader();
  cache.set(kind, mod.default);
  return mod.default;
}
```

- [ ] **Step 1.3: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean. (drivers/mermaid belum ada → TS akan complain di `import('./drivers/mermaid')`. Itu **expected** untuk step ini karena `import()` di Vite lazy → typecheck-nya runtime resolution; namun TS strict bisa complain di compile time. Kalau gagal, lanjut Step 1.4 untuk stub drivers/mermaid sebelum commit.)

- [ ] **Step 1.4: Stub `drivers/mermaid.tsx` minimal untuk typecheck**

```tsx
// web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx
import type { DiagramDriver } from '../types';

const driver: DiagramDriver = {
  kind: 'mermaid',
  label: 'Mermaid',
  iconName: 'Workflow',
  defaultSource: 'flowchart TD\n  A[Mulai] --> B[Selesai]\n',
  validate: () => ({ ok: true }),
  View: () => null,
  Editor: () => null,
};

export default driver;
```

- [ ] **Step 1.5: Re-run typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean.

- [ ] **Step 1.6: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/
git commit -m "feat(sp3/diagram): driver framework — types, registry, mermaid stub"
```

---

## Task 2: Mermaid driver — defaultSource + validate

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx`

**Why:** Driver logic dulu (no UI), supaya error handling testable secara konsep dan View/Editor di Task 5 fokus ke rendering.

- [ ] **Step 2.1: Implement validate lewat mermaid.parse (async dynamic import inside)**

Mermaid 11 expose `mermaid.parse(text)` yang return Promise. Kalau valid resolve ke `{ diagramType }`, kalau invalid reject dengan Error berisi pesan.

Update `web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx`:

```tsx
// web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx
import type { DiagramDriver, ValidateResult } from '../types';

let mermaidPromise: Promise<typeof import('mermaid').default> | null = null;
function getMermaid() {
  if (!mermaidPromise) {
    mermaidPromise = import('mermaid').then((m) => {
      m.default.initialize({ startOnLoad: false, securityLevel: 'strict', theme: 'default' });
      return m.default;
    });
  }
  return mermaidPromise;
}

async function validate(source: string): Promise<ValidateResult> {
  const trimmed = source.trim();
  if (trimmed.length === 0) return { ok: true }; // empty allowed; renderer shows placeholder
  try {
    const m = await getMermaid();
    await m.parse(trimmed);
    return { ok: true };
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : String(e);
    return { ok: false, error: msg };
  }
}

const driver: DiagramDriver = {
  kind: 'mermaid',
  label: 'Mermaid',
  iconName: 'Workflow',
  defaultSource: 'flowchart TD\n  A[Mulai] --> B[Selesai]\n',
  // validate is exposed via wrapper that resolves Promise synchronously inside async editor;
  // DiagramDriver.validate signature is sync, so we expose a different name and call it
  // explicitly from the Editor component.
  validate: undefined,
  View: () => null,
  Editor: () => null,
};

// Named export for the async validator used by the Editor component.
export const validateMermaid = validate;

export default driver;
```

Catatan: `DiagramDriver.validate` interface kita sync (`(source: string) => ValidateResult`). Mermaid parse async, jadi kita expose **named export** `validateMermaid` yang async, dan tinggalkan `driver.validate = undefined`. Editor Mermaid panggil `validateMermaid` langsung. Driver lain (Excalidraw/Drawio) yang sync bisa pakai `driver.validate`.

- [ ] **Step 2.2: Typecheck**

```bash
cd web && npm run typecheck
```

Expected: clean.

- [ ] **Step 2.3: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx
git commit -m "feat(sp3/diagram): mermaid driver — defaultSource + async validateMermaid"
```

---

## Task 3: DiagramNode TipTap extension

**Files:**
- Create: `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts`
- Modify: `web/src/modules/sp3/documents/editor/extensions.ts`

**Why:** Schema dasar. Setelah ini diagram node bisa di-insert (programmatically), persist via Y.js, dan survive snapshot — meski NodeView UI belum ada (renderHTML fallback DOM).

- [ ] **Step 3.1: Write DiagramNode.ts**

```ts
// web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts
import { Node, mergeAttributes } from '@tiptap/core';

const MAX_SOURCE_BYTES = 64 * 1024;

function genId(): string {
  // RFC4122 v4-ish; cukup random untuk identitas node lokal.
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (crypto.getRandomValues(new Uint8Array(1))[0] & 0x0f) | 0;
    const v = c === 'x' ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

function clampSource(source: string, max: number): string {
  // String.length adalah UTF-16 code units; gunakan TextEncoder untuk byte count akurat.
  const enc = new TextEncoder();
  if (enc.encode(source).length <= max) return source;
  // Truncate aman: pakai TextDecoder dengan fatal false dan slice byte.
  const buf = enc.encode(source).slice(0, max);
  return new TextDecoder('utf-8', { fatal: false }).decode(buf);
}

export interface DiagramAttrs {
  diagramId: string | null;
  kind: 'mermaid' | 'excalidraw' | 'drawio';
  source: string;
  version: number;
}

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    diagram: {
      insertDiagram: (attrs: Partial<DiagramAttrs>) => ReturnType;
    };
  }
}

export const DiagramNode = Node.create({
  name: 'diagram',
  group: 'block',
  atom: true,
  draggable: true,
  selectable: true,

  addAttributes() {
    return {
      diagramId: {
        default: null,
        parseHTML: (el) => (el as HTMLElement).getAttribute('data-diagram-id'),
        renderHTML: (attrs) => ({ 'data-diagram-id': attrs.diagramId }),
      },
      kind: {
        default: 'mermaid',
        parseHTML: (el) => (el as HTMLElement).getAttribute('data-kind') ?? 'mermaid',
        renderHTML: (attrs) => ({ 'data-kind': attrs.kind }),
      },
      source: {
        default: '',
        parseHTML: (el) => (el as HTMLElement).getAttribute('data-source') ?? '',
        renderHTML: (attrs) => {
          const max = MAX_SOURCE_BYTES;
          return { 'data-source': clampSource(String(attrs.source ?? ''), max) };
        },
      },
      version: {
        default: 1,
        parseHTML: (el) => Number((el as HTMLElement).getAttribute('data-version') ?? '1'),
        renderHTML: (attrs) => ({ 'data-version': String(attrs.version ?? 1) }),
      },
    };
  },

  parseHTML() {
    return [{ tag: 'div[data-diagram-id]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return ['div', mergeAttributes(HTMLAttributes, { class: 'sp3-diagram-placeholder' })];
  },

  addCommands() {
    return {
      insertDiagram:
        (attrs) =>
        ({ chain }) => {
          const full: DiagramAttrs = {
            diagramId: attrs.diagramId ?? genId(),
            kind: attrs.kind ?? 'mermaid',
            source: clampSource(attrs.source ?? '', MAX_SOURCE_BYTES),
            version: attrs.version ?? 1,
          };
          return chain().insertContent({ type: this.name, attrs: full }).run();
        },
    };
  },
});

export const DIAGRAM_MAX_SOURCE_BYTES = MAX_SOURCE_BYTES;
```

- [ ] **Step 3.2: Register di extensions.ts**

Modify `web/src/modules/sp3/documents/editor/extensions.ts` — tambah import + push ke kedua array (editorExtensions array literal + collabExtensions returned array). Catatan: `publishedExtensions` di-derive dari `editorExtensions.filter(...)`, jadi otomatis ikut tetap include `DiagramNode` (DiagramNode bukan 'comment').

```ts
// di bagian atas, dekat import lain:
import { DiagramNode } from './diagram/DiagramNode';
```

Tambah `DiagramNode,` ke array `editorExtensions` (sebelum `CommentMark`):

```ts
export const editorExtensions = [
  StarterKit.configure({ heading: { levels: [1, 2, 3] } }),
  Link.configure({ /* ... */ }),
  ResizableImage.configure({ /* ... */ }),
  TaskList,
  TaskItem.configure({ nested: true }),
  Table.configure({ resizable: true }),
  TableRow,
  TableCell,
  TableHeader,
  Placeholder.configure({ /* ... */ }),
  SlashCommand,
  DiagramNode,        // NEW
  CommentMark,
  DiffNew,
];
```

Dan di dalam `collabExtensions()` return array, tambah `DiagramNode,` di posisi yang sama (sebelum CommentMark):

```ts
return [
  StarterKit.configure({ heading: { levels: [1, 2, 3] }, history: false }),
  // ... (same as editorExtensions but with Collaboration extensions at end)
  SlashCommand,
  DiagramNode,        // NEW
  CommentMark,
  DiffNew,
  Collaboration.configure({ document: opts.doc }),
  CollaborationCursor.configure({ provider: opts.provider, user: opts.user }),
];
```

- [ ] **Step 3.3: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean. Bundle siap.

- [ ] **Step 3.4: Manual smoke — insert via console**

Run dev server (`cd web && npm run dev` dan `go run ./cmd/server` di terminal terpisah). Login admin, buka dokumen SP3. Buka DevTools console, jalankan:

```js
// Cari editor instance lewat ReactDOM internal — atau lewat window hook kalau ada.
// Lebih simpel: skip console insert, lanjut ke Task 4 yang nambah UI insertion.
```

Skip step ini kalau sulit — Task 6 akan tes insert via slash command.

- [ ] **Step 3.5: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts \
        web/src/modules/sp3/documents/editor/extensions.ts
git commit -m "feat(sp3/diagram): DiagramNode tiptap extension + registered in schema"
```

---

## Task 4: DiagramNodeView — view mode skeleton

**Files:**
- Create: `web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx`
- Modify: `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts` (wire ReactNodeViewRenderer)

**Why:** Tampil card di document dengan tombol Edit/Hapus. Edit belum berfungsi, tapi DOM sudah ada untuk slot driver.View.

- [ ] **Step 4.1: Write DiagramNodeView.tsx (view mode only, placeholder)**

```tsx
// web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx
import { NodeViewWrapper, type NodeViewProps } from '@tiptap/react';
import { useEffect, useState } from 'react';
import { Edit2, Trash2, Copy, Workflow } from 'lucide-react';
import { loadDriver } from './registry';
import type { DiagramDriver, DiagramKind } from './types';

type Mode = 'view' | 'edit';

export function DiagramNodeView(props: NodeViewProps) {
  const { node, editor, deleteNode } = props;
  const kind = (node.attrs.kind ?? 'mermaid') as DiagramKind;
  const source = String(node.attrs.source ?? '');
  const version = Number(node.attrs.version ?? 1);

  const [mode, setMode] = useState<Mode>('view');
  const [driver, setDriver] = useState<DiagramDriver | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    loadDriver(kind)
      .then((d) => { if (!cancelled) setDriver(d); })
      .catch((e: unknown) => {
        if (!cancelled) setLoadError(e instanceof Error ? e.message : String(e));
      });
    return () => { cancelled = true; };
  }, [kind]);

  const editable = editor.isEditable;

  if (loadError) {
    return (
      <NodeViewWrapper className="my-4 border border-destructive/40 rounded-md p-3 text-sm">
        <div className="flex items-center gap-2 text-destructive">
          <Workflow className="w-4 h-4" />
          <span>Driver diagram gagal dimuat: {loadError}</span>
        </div>
      </NodeViewWrapper>
    );
  }

  if (!driver) {
    return (
      <NodeViewWrapper className="my-4 border border-border rounded-md p-6 text-sm text-muted-foreground">
        Memuat diagram…
      </NodeViewWrapper>
    );
  }

  const View = driver.View;

  async function copySource() {
    try { await navigator.clipboard.writeText(source); } catch { /* noop */ }
  }

  return (
    <NodeViewWrapper
      className="my-4 border border-border rounded-md group relative"
      data-diagram-id={node.attrs.diagramId}
      data-kind={kind}
    >
      {editable && (
        <div className="absolute top-2 right-2 hidden group-hover:flex gap-1 bg-popover border border-border rounded shadow-sm p-1 z-10">
          <button
            type="button"
            onClick={() => setMode('edit')}
            className="p-1 hover:bg-muted rounded"
            title="Edit"
            aria-label="Edit diagram"
          >
            <Edit2 className="w-3.5 h-3.5" />
          </button>
          <button
            type="button"
            onClick={copySource}
            className="p-1 hover:bg-muted rounded"
            title="Salin kode"
            aria-label="Salin kode diagram"
          >
            <Copy className="w-3.5 h-3.5" />
          </button>
          <button
            type="button"
            onClick={() => deleteNode()}
            className="p-1 hover:bg-muted rounded text-destructive"
            title="Hapus"
            aria-label="Hapus diagram"
          >
            <Trash2 className="w-3.5 h-3.5" />
          </button>
        </div>
      )}

      {mode === 'view' && (
        <div className="p-4">
          <View source={source} version={version} />
        </div>
      )}

      {mode === 'edit' && (
        <div className="p-4 text-sm text-muted-foreground">
          Editor diagram belum diimplementasi (Task 7).
          <button
            type="button"
            className="ml-2 underline"
            onClick={() => setMode('view')}
          >
            Tutup
          </button>
        </div>
      )}
    </NodeViewWrapper>
  );
}
```

- [ ] **Step 4.2: Wire NodeView di DiagramNode.ts**

Modify `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts`:

Tambah import di atas:
```ts
import { ReactNodeViewRenderer } from '@tiptap/react';
import { DiagramNodeView } from './DiagramNodeView';
```

Tambah method `addNodeView()` di config Node:
```ts
addNodeView() {
  return ReactNodeViewRenderer(DiagramNodeView);
},
```

(Letakkan setelah `addAttributes()` dan sebelum `parseHTML()`).

- [ ] **Step 4.3: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean.

- [ ] **Step 4.4: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx \
        web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts
git commit -m "feat(sp3/diagram): DiagramNodeView skeleton — view mode + toolbar"
```

---

## Task 5: Mermaid driver — View component (actual SVG render)

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx`

**Why:** Sekarang kalau ada node mermaid, beneran render SVG. Diperlukan sebelum slash command insert (Task 6) supaya user lihat hasil.

- [ ] **Step 5.1: Implement MermaidView component**

Update `web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx` — ganti `View` dari `() => null` ke implementasi nyata. Tambah komponen di file yang sama:

```tsx
// web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx
import { useEffect, useRef, useState } from 'react';
import type { DiagramDriver, DriverViewProps, ValidateResult } from '../types';

let mermaidPromise: Promise<typeof import('mermaid').default> | null = null;
function getMermaid() {
  if (!mermaidPromise) {
    mermaidPromise = import('mermaid').then((m) => {
      m.default.initialize({ startOnLoad: false, securityLevel: 'strict', theme: 'default' });
      return m.default;
    });
  }
  return mermaidPromise;
}

async function validate(source: string): Promise<ValidateResult> {
  const trimmed = source.trim();
  if (trimmed.length === 0) return { ok: true };
  try {
    const m = await getMermaid();
    await m.parse(trimmed);
    return { ok: true };
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : String(e);
    return { ok: false, error: msg };
  }
}

function MermaidView({ source, version }: DriverViewProps) {
  void version;
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [error, setError] = useState<string | null>(null);
  const idRef = useRef<string>(
    `mmd-${Math.random().toString(36).slice(2, 10)}`,
  );

  useEffect(() => {
    let cancelled = false;
    const trimmed = source.trim();
    if (trimmed.length === 0) {
      if (containerRef.current) containerRef.current.innerHTML = '';
      setError(null);
      return;
    }
    (async () => {
      try {
        const m = await getMermaid();
        const { svg } = await m.render(idRef.current, trimmed);
        if (cancelled || !containerRef.current) return;
        containerRef.current.innerHTML = svg;
        setError(null);
      } catch (e: unknown) {
        if (cancelled) return;
        setError(e instanceof Error ? e.message : String(e));
        if (containerRef.current) containerRef.current.innerHTML = '';
      }
    })();
    return () => { cancelled = true; };
  }, [source]);

  if (source.trim().length === 0) {
    return (
      <div className="text-sm text-muted-foreground italic">
        Diagram kosong. Klik Edit untuk menambah kode Mermaid.
      </div>
    );
  }

  if (error) {
    return (
      <div className="text-sm text-destructive">
        ⚠️ Diagram tidak valid: <span className="font-mono">{error}</span>
      </div>
    );
  }

  return <div ref={containerRef} className="sp3-mermaid-svg flex justify-center" />;
}

const driver: DiagramDriver = {
  kind: 'mermaid',
  label: 'Mermaid',
  iconName: 'Workflow',
  defaultSource: 'flowchart TD\n  A[Mulai] --> B[Selesai]\n',
  validate: undefined,
  View: MermaidView,
  Editor: () => null, // wired di Task 7
};

export const validateMermaid = validate;
export default driver;
```

- [ ] **Step 5.2: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean. Saat build, Vite akan emit chunk terpisah untuk `mermaid` (~500KB gzip lebih ringan).

- [ ] **Step 5.3: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx
git commit -m "feat(sp3/diagram): mermaid driver View — render SVG via mermaid.render"
```

---

## Task 6: Slash command "Diagram" + KindPicker

**Files:**
- Create: `web/src/modules/sp3/documents/editor/diagram/DiagramKindPicker.tsx`
- Modify: `web/src/modules/sp3/documents/editor/SlashCommand.tsx`

**Why:** User bisa insert diagram. Phase 1 langsung pilih Mermaid (1 entry), tapi infrastruktur picker ready untuk Phase 2/3.

- [ ] **Step 6.1: Write DiagramKindPicker.tsx**

```tsx
// web/src/modules/sp3/documents/editor/diagram/DiagramKindPicker.tsx
import { Workflow } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { availableKinds, loadDriver } from './registry';
import type { DiagramKind } from './types';

const ICON_MAP: Record<string, LucideIcon> = {
  Workflow,
};

interface Props {
  onPick: (kind: DiagramKind, defaultSource: string) => void;
  onClose: () => void;
}

export function DiagramKindPicker({ onPick, onClose }: Props) {
  const kinds = availableKinds();

  async function pick(kind: DiagramKind) {
    try {
      const driver = await loadDriver(kind);
      onPick(kind, driver.defaultSource);
    } catch {
      // gagal load driver — biarkan picker terbuka, user bisa coba lagi
    }
  }

  return (
    <div className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg overflow-hidden min-w-[200px]">
      {kinds.map((k) => {
        // We resolve label/icon by loading driver metadata. To avoid awaiting per item,
        // hardcode known metadata here for Phase 1. Phase 2/3 extend ICON_MAP + label table.
        const label = k === 'mermaid' ? 'Mermaid' : k;
        const iconName = k === 'mermaid' ? 'Workflow' : 'Workflow';
        const Icon = ICON_MAP[iconName] ?? Workflow;
        return (
          <button
            key={k}
            type="button"
            onClick={() => pick(k)}
            className="w-full flex items-center gap-2 px-3 py-2 text-sm text-left hover:bg-muted"
          >
            <Icon className="w-4 h-4 shrink-0" />
            <span>{label}</span>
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

- [ ] **Step 6.2: Wire Diagram item di SlashCommand**

Modify `web/src/modules/sp3/documents/editor/SlashCommand.tsx`.

Tambah import di atas:
```ts
import { Workflow } from 'lucide-react';
import tippy from 'tippy.js';
import { DiagramKindPicker } from './diagram/DiagramKindPicker';
import { availableKinds, loadDriver } from './diagram/registry';
import type { DiagramKind } from './diagram/types';
import { ReactRenderer } from '@tiptap/react';
```

(`tippy`, `ReactRenderer` mungkin sudah ada — pakai yang ada.)

Tambah item ke array `items` (setelah `Image`):

```ts
  { title: 'Diagram', keywords: ['mermaid', 'flowchart', 'diagram'], icon: Workflow, command: (editor) => {
    const kinds = availableKinds();
    if (kinds.length === 1) {
      // Phase 1 shortcut: hanya Mermaid → langsung insert tanpa picker.
      loadDriver(kinds[0]).then((d) => {
        editor.chain().focus().insertDiagram({ kind: d.kind, source: d.defaultSource }).run();
      });
      return;
    }
    // Phase 2/3: tampilkan picker via tippy popup di posisi caret.
    const { from } = editor.state.selection;
    const coords = editor.view.coordsAtPos(from);
    let popup: ReturnType<typeof tippy> | null = null;
    let renderer: ReactRenderer | null = null;
    const close = () => { popup?.[0]?.destroy(); renderer?.destroy(); };
    renderer = new ReactRenderer(DiagramKindPicker, {
      props: {
        onPick: (kind: DiagramKind, source: string) => {
          editor.chain().focus().insertDiagram({ kind, source }).run();
          close();
        },
        onClose: close,
      },
      editor,
    });
    popup = tippy('body', {
      getReferenceClientRect: () => new DOMRect(coords.left, coords.top, 0, 0),
      appendTo: () => document.body,
      content: renderer.element,
      showOnCreate: true,
      interactive: true,
      trigger: 'manual',
      placement: 'bottom-start',
    });
  } },
```

- [ ] **Step 6.3: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean.

- [ ] **Step 6.4: Manual smoke**

```bash
cd web && npm run dev
# di terminal lain:
go run ./cmd/server
```

Login admin (`admin` / `changeme123`), buka dokumen SP3. Ketik `/` → cari "Diagram" → Enter. Diagram node muncul dengan flowchart default Mermaid ter-render SVG. Hover → toolbar Edit/Salin/Hapus muncul. Reload page → diagram persist.

Expected: ✅ semua di atas. Jika SVG tidak render, cek console untuk error mermaid; pastikan `validateMermaid` parse default source clean.

- [ ] **Step 6.5: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/DiagramKindPicker.tsx \
        web/src/modules/sp3/documents/editor/SlashCommand.tsx
git commit -m "feat(sp3/diagram): slash command + kind picker — insert mermaid diagram"
```

---

## Task 7: Edit mode — Mermaid Editor (side-by-side + debounce)

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx` (implement Editor)
- Modify: `web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx` (wire Editor + pass props)

**Why:** Inti UX Phase 1.

- [ ] **Step 7.1: Implement MermaidEditor di drivers/mermaid.tsx**

Tambah komponen `MermaidEditor` (di file yang sama) dan set `driver.Editor = MermaidEditor`:

```tsx
import { useEffect, useRef, useState } from 'react';
import type { DiagramDriver, DriverEditorProps, DriverViewProps, ValidateResult } from '../types';

// ... getMermaid + validate sama seperti sebelumnya ...

function MermaidEditor({ source, version, onChange, onClose }: DriverEditorProps) {
  void version;
  const [local, setLocal] = useState(source);
  const [error, setError] = useState<string | null>(null);
  const previewRef = useRef<HTMLDivElement | null>(null);
  const idRef = useRef<string>(`mmd-edit-${Math.random().toString(36).slice(2, 10)}`);

  // Debounce 300ms: push ke parent + re-render preview.
  useEffect(() => {
    const t = setTimeout(async () => {
      onChange(local);
      const trimmed = local.trim();
      if (trimmed.length === 0) {
        if (previewRef.current) previewRef.current.innerHTML = '';
        setError(null);
        return;
      }
      try {
        const m = await getMermaid();
        await m.parse(trimmed);
        const { svg } = await m.render(idRef.current, trimmed);
        if (previewRef.current) previewRef.current.innerHTML = svg;
        setError(null);
      } catch (e: unknown) {
        setError(e instanceof Error ? e.message : String(e));
        if (previewRef.current) previewRef.current.innerHTML = '';
      }
    }, 300);
    return () => clearTimeout(t);
  }, [local, onChange]);

  // Esc → close
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        e.preventDefault();
        onClose();
      }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  return (
    <div className="border border-border rounded-md overflow-hidden">
      <div className="flex items-center justify-between border-b border-border px-3 py-2 bg-muted/40">
        <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
          Mermaid diagram
        </span>
        <button
          type="button"
          onClick={onClose}
          className="text-xs px-2 py-1 rounded bg-primary text-primary-foreground hover:opacity-90"
        >
          Selesai
        </button>
      </div>
      <div className="grid grid-cols-1 md:grid-cols-2 gap-0">
        <div className="border-r border-border">
          <textarea
            value={local}
            onChange={(e) => setLocal(e.target.value)}
            spellCheck={false}
            className="w-full h-72 p-3 font-mono text-xs bg-background outline-none resize-none"
            placeholder="flowchart TD&#10;  A --> B"
          />
        </div>
        <div className="p-3 min-h-72 overflow-auto bg-muted/10">
          {error ? (
            <div className="text-xs text-destructive whitespace-pre-wrap">
              ⚠️ Sintaks Mermaid tidak valid{'\n'}{error}
            </div>
          ) : local.trim().length === 0 ? (
            <div className="text-xs text-muted-foreground italic">
              Tulis kode Mermaid di kiri…
            </div>
          ) : (
            <div ref={previewRef} className="sp3-mermaid-svg flex justify-center" />
          )}
        </div>
      </div>
    </div>
  );
}

// ... MermaidView tetap ...

const driver: DiagramDriver = {
  kind: 'mermaid',
  label: 'Mermaid',
  iconName: 'Workflow',
  defaultSource: 'flowchart TD\n  A[Mulai] --> B[Selesai]\n',
  validate: undefined,
  View: MermaidView,
  Editor: MermaidEditor, // CHANGED
};
```

- [ ] **Step 7.2: Wire Editor di DiagramNodeView.tsx**

Modify `DiagramNodeView.tsx` — bagian `{mode === 'edit' && ...}` ganti placeholder dengan driver.Editor:

```tsx
{mode === 'edit' && (
  <driver.Editor
    source={source}
    version={version}
    onChange={(next) => {
      props.updateAttributes({ source: next });
    }}
    onClose={() => setMode('view')}
  />
)}
```

`props.updateAttributes` adalah helper standar dari `NodeViewProps` — TipTap akan apply transaction, sync via Y.js otomatis.

- [ ] **Step 7.3: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean.

- [ ] **Step 7.4: Manual smoke — edit flow**

Dev server jalan, login admin, buka doc, insert diagram. Hover → klik Edit. Side-by-side muncul: textarea kiri, preview kanan. Ketik tambahan node (`  B --> C[Akhir]`). Tunggu 300ms — preview update. Tekan Esc → kembali ke view mode dengan diagram baru ter-render. Reload page → state persist.

Expected: ✅ semua. Coba juga syntax error (ketik `foo --bar`): banner merah muncul, textarea tetap editable.

- [ ] **Step 7.5: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/drivers/mermaid.tsx \
        web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx
git commit -m "feat(sp3/diagram): mermaid editor — side-by-side textarea + live preview"
```

---

## Task 8: Awareness lock + LockBanner

**Files:**
- Create: `web/src/modules/sp3/documents/editor/diagram/useDiagramLock.ts`
- Create: `web/src/modules/sp3/documents/editor/diagram/DiagramLockBanner.tsx`
- Modify: `web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx`

**Why:** Cegah 2 user edit diagram yang sama (data loss). Field `editingDiagramId` di awareness state existing.

- [ ] **Step 8.1: Write useDiagramLock hook**

```ts
// web/src/modules/sp3/documents/editor/diagram/useDiagramLock.ts
import { useEffect, useRef, useState } from 'react';
import type { HocuspocusProvider } from '@hocuspocus/provider';

const FIELD = 'editingDiagramId';

export interface PeerLock {
  clientId: number;
  userName: string;
  userColor?: string;
}

export interface DiagramLockState {
  lockedByOther: PeerLock | null;     // ada peer lain yang sedang edit node ini
  myLockActive: boolean;              // saya yang lagi lock node ini
  acquire: () => void;
  release: () => void;
}

export function useDiagramLock(
  provider: HocuspocusProvider | null | undefined,
  diagramId: string | null,
): DiagramLockState {
  const [lockedByOther, setLockedByOther] = useState<PeerLock | null>(null);
  const [myLockActive, setMyLockActive] = useState(false);
  const idleTimerRef = useRef<number | null>(null);

  useEffect(() => {
    if (!provider || !diagramId) return;
    const awareness = provider.awareness;
    if (!awareness) return;

    function recompute() {
      if (!awareness) return;
      let other: PeerLock | null = null;
      awareness.getStates().forEach((state, clientId) => {
        if (clientId === awareness.clientID) return;
        const s = state as Record<string, unknown>;
        if (s[FIELD] === diagramId) {
          const user = (s.user as { name?: string; color?: string } | undefined) ?? {};
          other = { clientId, userName: user.name ?? 'Pengguna lain', userColor: user.color };
        }
      });
      setLockedByOther(other);
    }

    recompute();
    awareness.on('change', recompute);
    return () => { awareness.off('change', recompute); };
  }, [provider, diagramId]);

  function clearIdleTimer() {
    if (idleTimerRef.current !== null) {
      window.clearTimeout(idleTimerRef.current);
      idleTimerRef.current = null;
    }
  }

  function release() {
    clearIdleTimer();
    const awareness = provider?.awareness;
    if (awareness) awareness.setLocalStateField(FIELD, null);
    setMyLockActive(false);
  }

  function acquire() {
    if (!provider || !diagramId) return;
    const awareness = provider.awareness;
    if (!awareness) return;
    awareness.setLocalStateField(FIELD, diagramId);
    setMyLockActive(true);
    // 30s idle release (re-armed on every call). Caller bisa panggil acquire() lagi
    // setiap user mengetik untuk reset timer.
    clearIdleTimer();
    idleTimerRef.current = window.setTimeout(() => release(), 30_000);
  }

  // Cleanup saat unmount / diagramId berubah.
  useEffect(() => {
    return () => { release(); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [provider, diagramId]);

  return { lockedByOther, myLockActive, acquire, release };
}
```

- [ ] **Step 8.2: Write DiagramLockBanner.tsx**

```tsx
// web/src/modules/sp3/documents/editor/diagram/DiagramLockBanner.tsx
import { Lock } from 'lucide-react';

interface Props {
  userName: string;
  userColor?: string;
}

export function DiagramLockBanner({ userName, userColor }: Props) {
  return (
    <div
      className="flex items-center gap-2 text-xs px-3 py-1.5 border-b border-border bg-yellow-50 text-yellow-900"
      role="status"
    >
      <Lock className="w-3.5 h-3.5" />
      <span
        className="inline-block w-2 h-2 rounded-full"
        style={{ background: userColor ?? '#999' }}
      />
      <span>Sedang diedit oleh {userName}</span>
    </div>
  );
}
```

- [ ] **Step 8.3: Pakai lock di DiagramNodeView.tsx**

Modify `DiagramNodeView.tsx` — perlu akses ke `HocuspocusProvider`. Provider dipasok lewat React context atau editor.storage. Cara paling clean: simpan provider di TipTap `editor.storage.collab.provider` saat collabExtensions mount, lalu DiagramNodeView baca dari `editor.storage`.

Lihat dulu file `EditorChromeCollab.tsx` untuk pastikan provider sudah accessible — kalau belum, baseline plan: tambah storage shim di `collabExtensions`.

Implementasi minimal: ekstensi inert `CollabBridge` yang simpan provider di storage.

(a) Buat file kecil:

```ts
// web/src/modules/sp3/documents/editor/diagram/collabBridge.ts
import { Extension } from '@tiptap/core';
import type { HocuspocusProvider } from '@hocuspocus/provider';

export const CollabBridge = Extension.create<{ provider: HocuspocusProvider | null }>({
  name: 'collabBridge',
  addOptions() {
    return { provider: null };
  },
  addStorage() {
    return { provider: this.options.provider };
  },
});
```

(b) Modify `extensions.ts` — di dalam `collabExtensions()` tambah:

```ts
import { CollabBridge } from './diagram/collabBridge';
// ...
return [
  // ... existing ...
  CollabBridge.configure({ provider: opts.provider }),
];
```

(c) Modify `DiagramNodeView.tsx` — pakai lock:

Tambah import:
```tsx
import { useDiagramLock } from './useDiagramLock';
import { DiagramLockBanner } from './DiagramLockBanner';
import type { HocuspocusProvider } from '@hocuspocus/provider';
```

Di komponen, sebelum `return`:

```tsx
const provider =
  (editor.storage.collabBridge?.provider as HocuspocusProvider | null | undefined) ?? null;
const lock = useDiagramLock(provider, node.attrs.diagramId as string | null);

function enterEdit() {
  if (lock.lockedByOther) return;
  lock.acquire();
  setMode('edit');
}

function exitEdit() {
  lock.release();
  setMode('view');
}
```

Tombol Edit di toolbar ganti `onClick={() => setMode('edit')}` jadi `onClick={enterEdit}`; disabled saat `lock.lockedByOther`:

```tsx
<button
  type="button"
  onClick={enterEdit}
  disabled={!!lock.lockedByOther}
  className={`p-1 rounded ${lock.lockedByOther ? 'opacity-40 cursor-not-allowed' : 'hover:bg-muted'}`}
  title={lock.lockedByOther ? `Sedang diedit oleh ${lock.lockedByOther.userName}` : 'Edit'}
  aria-label="Edit diagram"
>
  <Edit2 className="w-3.5 h-3.5" />
</button>
```

Editor onClose ganti panggil `exitEdit` bukan `setMode('view')`:

```tsx
{mode === 'edit' && (
  <driver.Editor
    source={source}
    version={version}
    onChange={(next) => {
      props.updateAttributes({ source: next });
      lock.acquire(); // re-arm 30s idle timer setiap perubahan
    }}
    onClose={exitEdit}
  />
)}
```

Render banner di atas card kalau ada lock peer (di view mode):

```tsx
return (
  <NodeViewWrapper ...>
    {lock.lockedByOther && mode === 'view' && (
      <DiagramLockBanner
        userName={lock.lockedByOther.userName}
        userColor={lock.lockedByOther.userColor}
      />
    )}
    {/* ... toolbar + view/edit ... */}
  </NodeViewWrapper>
);
```

- [ ] **Step 8.4: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean.

- [ ] **Step 8.5: Manual smoke — 2-window lock**

Dev server jalan. Buka 2 jendela browser (window A & B, bisa pakai incognito + normal). Login user beda di kedua jendela (admin di A, biasa user di B yang punya akses workspace sama — pastikan biasa user adalah editor; cek seed). Buka document yang sama di kedua jendela.

Di window A: insert diagram (kalau belum ada) → klik Edit. Di window B: dalam ~1 detik, banner kuning "Sedang diedit oleh …" muncul di node tersebut, tombol Edit disabled. Di window A: klik Selesai. Di window B: banner hilang, tombol Edit enabled lagi.

Expected: ✅ semua.

- [ ] **Step 8.6: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/useDiagramLock.ts \
        web/src/modules/sp3/documents/editor/diagram/DiagramLockBanner.tsx \
        web/src/modules/sp3/documents/editor/diagram/collabBridge.ts \
        web/src/modules/sp3/documents/editor/extensions.ts \
        web/src/modules/sp3/documents/editor/diagram/DiagramNodeView.tsx
git commit -m "feat(sp3/diagram): per-user awareness lock + LockBanner"
```

---

## Task 9: Copy-paste UUID regenerate

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts`

**Why:** User paste diagram dari doc A ke doc B → kalau diagramId sama, lock dari editor A bisa muncul palsu di B. Regenerate ID kalau detect duplicate di doc tujuan.

- [ ] **Step 9.1: Tambah filter di insertDiagram + pasteHandler**

Update `DiagramNode.ts` — tambah ProseMirror plugin yang scan diagram nodes setelah transaction, kalau ada 2 node dengan `diagramId` sama → regenerate yang kedua.

```ts
// di bagian atas DiagramNode.ts tambah:
import { Plugin, PluginKey } from '@tiptap/pm/state';

// di bagian addProseMirrorPlugins() — tambah ke konfigurasi Node:
addProseMirrorPlugins() {
  return [
    new Plugin({
      key: new PluginKey('diagramIdUniq'),
      appendTransaction: (transactions, _oldState, newState) => {
        if (!transactions.some((t) => t.docChanged)) return null;
        const seen = new Set<string>();
        const tr = newState.tr;
        let changed = false;
        newState.doc.descendants((node, pos) => {
          if (node.type.name !== 'diagram') return true;
          const id = node.attrs.diagramId as string | null;
          if (!id || seen.has(id)) {
            const newId = genId();
            tr.setNodeMarkup(pos, undefined, { ...node.attrs, diagramId: newId });
            seen.add(newId);
            changed = true;
          } else {
            seen.add(id);
          }
          return true;
        });
        return changed ? tr : null;
      },
    }),
  ];
},
```

(Letakkan `addProseMirrorPlugins()` setelah `addCommands()` dan sebelum penutup `});` Node.create.)

- [ ] **Step 9.2: Typecheck + build**

```bash
cd web && npm run typecheck && npm run build
```

Expected: clean.

- [ ] **Step 9.3: Manual smoke**

Insert diagram di doc A. Select node (klik margin kiri), Ctrl+C, pindah ke doc B, Ctrl+V. Inspect DOM: kedua node punya `data-diagram-id` berbeda. Test edge: duplicate dalam doc yang sama (paste 2x di posisi berbeda) — ID juga harus beda.

- [ ] **Step 9.4: Commit**

```bash
git add web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts
git commit -m "feat(sp3/diagram): regenerate diagramId on paste duplicate"
```

---

## Task 10: E2E spec — Mermaid happy path

**Files:**
- Create: `web/tests/sp3-document-diagram-mermaid.spec.ts`

- [ ] **Step 10.1: Write spec**

```ts
// web/tests/sp3-document-diagram-mermaid.spec.ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('insert mermaid diagram via slash, edit, persist across reload', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  // Pindah ke baris baru lalu trigger slash command
  await editor.click();
  await page.keyboard.press('End');
  await page.keyboard.press('Enter');
  await editor.pressSequentially('/diagram', { delay: 10 });

  // Slash menu muncul dengan item "Diagram"; Enter → insert (Phase 1: 1 kind, langsung insert)
  await page.getByRole('button', { name: 'Diagram' }).first().click();

  // Node muncul; SVG render dari default Mermaid source.
  const diagramNode = page.locator('[data-kind="mermaid"]').first();
  await expect(diagramNode).toBeVisible({ timeout: 10_000 });
  await expect(diagramNode.locator('svg')).toBeVisible({ timeout: 10_000 });

  // Hover toolbar → klik Edit
  await diagramNode.hover();
  await page.getByRole('button', { name: 'Edit diagram' }).first().click();

  // Textarea editor muncul; ketik tambahan node
  const textarea = page.locator('textarea').filter({ hasText: 'flowchart' }).first();
  await expect(textarea).toBeVisible();
  await textarea.click();
  await page.keyboard.press('End');
  await page.keyboard.press('Enter');
  await page.keyboard.type('  B --> C[E2E]');

  // Wait debounce + render
  await page.waitForTimeout(800);

  // Selesai
  await page.getByRole('button', { name: 'Selesai' }).click();

  // Kembali view mode, SVG masih ada
  await expect(diagramNode.locator('svg')).toBeVisible({ timeout: 5_000 });

  // Reload → diagram persist + isi update tersimpan via Y.js
  await page.waitForTimeout(2_000); // beri waktu Yjs onStoreDocument
  await page.reload();

  const reloaded = page.locator('[data-kind="mermaid"]').first();
  await expect(reloaded).toBeVisible({ timeout: 15_000 });
  await expect(reloaded.locator('svg')).toBeVisible({ timeout: 10_000 });
  // Source persisted: text node "E2E" ikut ke-render di SVG
  await expect(reloaded.locator('svg')).toContainText('E2E', { timeout: 5_000 });
});
```

- [ ] **Step 10.2: Run spec**

Pastikan stack jalan: postgres, collab, server, web build embedded ATAU dev server.

```bash
make web-embed && go run ./cmd/server &
# (di terminal terpisah)
cd web && npx playwright test sp3-document-diagram-mermaid
```

Expected: PASS. Kalau gagal di selektor, sesuaikan (lihat memori 6 untuk pelajaran Playwright tippy/bubble menu — slash command pakai tippy, tunggu `waitForTimeout(200)` setelah type kalau perlu).

- [ ] **Step 10.3: Commit**

```bash
git add web/tests/sp3-document-diagram-mermaid.spec.ts
git commit -m "test(web/e2e): mermaid diagram insert+edit+persist smoke"
```

---

## Task 11: E2E spec — multi-user lock

**Files:**
- Create: `web/tests/sp3-document-diagram-lock.spec.ts`

- [ ] **Step 11.1: Write spec**

```ts
// web/tests/sp3-document-diagram-lock.spec.ts
import { expect, test, type BrowserContext, type Page } from '@playwright/test';
import {
  E2E_ADMIN,
  E2E_BIASA,
  fetchE2EDocumentId,
  fetchE2EWorkspaceId,
  loginAs,
} from './helpers/auth';

test('diagram lock: peer sees banner + Edit disabled when other user is editing', async ({ browser }) => {
  const ctxA: BrowserContext = await browser.newContext();
  const ctxB: BrowserContext = await browser.newContext();
  const pageA: Page = await ctxA.newPage();
  const pageB: Page = await ctxB.newPage();

  await loginAs(pageA, E2E_ADMIN);
  await loginAs(pageB, E2E_BIASA); // biasa user yang punya akses editor ke workspace e2e (cek seed-e2e)

  const wsId = await fetchE2EWorkspaceId(pageA);
  const docId = await fetchE2EDocumentId(pageA, wsId);

  await pageA.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  await pageB.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

  const editorA = pageA.locator('.ProseMirror[contenteditable="true"]').first();
  const editorB = pageB.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editorA).toBeVisible({ timeout: 15_000 });
  await expect(editorB).toBeVisible({ timeout: 15_000 });

  // User A insert diagram via slash
  await editorA.click();
  await pageA.keyboard.press('End');
  await pageA.keyboard.press('Enter');
  await editorA.pressSequentially('/diagram', { delay: 10 });
  await pageA.getByRole('button', { name: 'Diagram' }).first().click();

  const diagramA = pageA.locator('[data-kind="mermaid"]').first();
  await expect(diagramA.locator('svg')).toBeVisible({ timeout: 10_000 });

  // Wait Yjs sync ke pageB
  const diagramB = pageB.locator('[data-kind="mermaid"]').first();
  await expect(diagramB).toBeVisible({ timeout: 10_000 });

  // User A klik Edit
  await diagramA.hover();
  await pageA.getByRole('button', { name: 'Edit diagram' }).first().click();

  // User B harus lihat banner lock dalam beberapa detik
  await expect(pageB.getByText(/Sedang diedit oleh/)).toBeVisible({ timeout: 5_000 });

  // Tombol Edit di pageB disabled
  await diagramB.hover();
  const editBtnB = pageB.getByRole('button', { name: 'Edit diagram' }).first();
  await expect(editBtnB).toBeDisabled();

  // User A Selesai
  await pageA.getByRole('button', { name: 'Selesai' }).click();

  // Banner di pageB hilang, tombol Edit enabled
  await expect(pageB.getByText(/Sedang diedit oleh/)).toBeHidden({ timeout: 5_000 });
  await diagramB.hover();
  await expect(editBtnB).toBeEnabled();

  await ctxA.close();
  await ctxB.close();
});
```

Catatan: kalau `E2E_BIASA` belum di-export di `tests/helpers/auth.ts`, cek file tersebut. Memory bilang seed-e2e sudah provision biasa user — pastikan helper export-nya tersedia. Kalau belum, plan ini cukup tambah konstanta `E2E_BIASA` di helpers (tidak perlu nambah seed).

- [ ] **Step 11.2: Verifikasi E2E_BIASA tersedia**

```bash
grep -n "E2E_BIASA" web/tests/helpers/auth.ts
```

Kalau tidak ada, tambah di file tersebut:
```ts
export const E2E_BIASA = { username: 'biasa', password: 'changeme123' };
```
(Sesuaikan dengan kredensial seed-e2e biasa user — cek `cmd/seed-e2e/main.go`.)

- [ ] **Step 11.3: Run spec**

```bash
cd web && npx playwright test sp3-document-diagram-lock
```

Expected: PASS. Awareness change broadcast lewat WebSocket — kalau timing flaky, tambahkan `waitForTimeout(500)` setelah klik Edit user A.

- [ ] **Step 11.4: Commit**

```bash
git add web/tests/sp3-document-diagram-lock.spec.ts web/tests/helpers/auth.ts
git commit -m "test(web/e2e): mermaid diagram lock — peer banner + disabled Edit"
```

---

## Task 12: Smoke checklist + README update

**Files:**
- Modify: `README.md` (atau `docs/sp3/README.md` kalau ada)
- Optional: update memory dengan session log

- [ ] **Step 12.1: Cek README SP3**

```bash
ls docs/sp3/ 2>/dev/null; ls README.md
```

- [ ] **Step 12.2: Tambah section "Diagram embed" di README utama / docs/sp3 README**

Patch ringkas — letakkan setelah section "Komentar" (atau di Features list):

```markdown
### Diagram embed (Mermaid)

- Slash command `/diagram` → insert Mermaid diagram.
- Sumber Mermaid disimpan sebagai TipTap node attribute (sync via Y.js).
- Edit inline (side-by-side textarea + preview live, debounce 300ms). Esc atau "Selesai" untuk tutup.
- Single-editor lock per node via awareness — user lain lihat banner kuning dan tombol Edit disabled.
- Limit source: 64KB per diagram.
- Mermaid bundle (~500KB) di-lazy-load, tidak masuk initial bundle SP3.

Driver lain (Excalidraw, Drawio) menyusul di Phase 2/3 — framework `DiagramNode` sudah extensible.
```

- [ ] **Step 12.3: Smoke checklist manual sebelum merge**

Manual run-through, centang di issue/branch description:

- [ ] Insert diagram via slash, ketik, lihat preview, Selesai, reload → state persist
- [ ] Open di tab kedua, edit di tab pertama, cek lock banner
- [ ] Restore snapshot dokumen yang berisi diagram → diagram balik ke state lama
- [ ] Buka PublishedView (user biasa, doc published) → diagram render read-only, tidak ada tombol Edit
- [ ] Network throttle "Slow 3G" + buka doc berisi diagram → driver chunk load (lambat tapi sukses)

- [ ] **Step 12.4: Commit README**

```bash
git add README.md  # atau docs/sp3/README.md sesuai lokasi
git commit -m "docs(sp3): diagram embed (mermaid) section in README"
```

- [ ] **Step 12.5: Final verifikasi pra-merge**

```bash
cd web && npm run typecheck && npm run build
cd .. && go build ./...
cd web && npx playwright test sp3-document-diagram
```

Expected: typecheck clean, build sukses, 2 spec diagram lulus.

---

## Merge ke SP3

- [ ] **Step M.1: Pastikan SP3 belum advance**

```bash
git fetch origin
git log --oneline SP3..origin/SP3 2>/dev/null || true
```

Kalau ada commit baru di remote SP3, rebase: `git rebase SP3`.

- [ ] **Step M.2: Fast-forward merge**

```bash
git checkout SP3
git merge --ff-only SP3-diagram-mermaid
```

Expected: fast-forward. Jika tidak ff-only-able, lakukan rebase di branch kerja dulu.

- [ ] **Step M.3: Delete branch + update memory**

```bash
git branch -d SP3-diagram-mermaid
```

Update memory `MEMORY.md` + buat file session log baru kalau perlu (`session_2026-05-25-sp3-diagram-mermaid.md`).

---

## Risks & mitigations selama implementasi

| Risk | Detection | Mitigation |
|---|---|---|
| Vite chunk untuk mermaid tidak ter-split (bundle besar di initial) | `npm run build` → cek output, chunk `mermaid-*.js` harus terpisah | Pastikan import dinamis `import('mermaid')` saja, **jangan** `import mermaid from 'mermaid'` di top-level |
| Awareness change tidak fire ke peer | E2E lock spec hang | Cek `useCollabDoc` → `provider.awareness.on('change', ...)` sudah daftar; jika perlu re-emit setelah `setLocalStateField` |
| TipTap parseHTML gagal saat restore snapshot | Snapshot restore tidak menampilkan diagram | Test manual restore; cek `parseHTML` tag selector cocok dengan output `renderHTML` |
| ProseMirror plugin `appendTransaction` infinite loop | Browser hang saat insert/paste | Pastikan `tr.setNodeMarkup` hanya dipanggil saat `id berubah` (sudah handled di guard `changed` flag) |
| 30s idle timer release saat user lagi mikir | User A "kekeluar" tanpa sadar, User B grab lock | Re-arm timer di `onChange` (sudah dilakukan via `lock.acquire()` di handler) |

---

## Estimated effort

- Pre-flight + Task 1-3: ~2 jam (framework, schema, registration)
- Task 4-7: ~4 jam (UI, edit mode, live preview)
- Task 8-9: ~3 jam (lock + paste handler)
- Task 10-12: ~2 jam (E2E + docs)
- **Total: ~11 jam** terdistribusi (1-2 sesi kerja).
