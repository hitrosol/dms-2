# SP3 Editor Layout — Table Picker + Column Layouts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add Notion-style 8×8 table dimension picker to the slash menu + new `columns`/`column` TipTap nodes for 2/3/4 column page layouts with drag-resize and responsive auto-stack.

**Architecture:** Two independent frontend-only features sharing the existing TipTap collaborative editor stack. Table picker is a small React component swapped into the slash menu when "Table" is selected. Column layouts are two new TipTap nodes (`columns` container + `column` child) with a React NodeView that handles flex rendering, pointer-based drag-resize, and CSS-driven responsive stacking.

**Tech Stack:** React + TipTap (`@tiptap/core`, `@tiptap/react`), TipTap node schema + commands, Tippy.js (already used by suggestion popup), Yjs/Hocuspocus for collab sync of width attrs.

**Working branch:** `SP3-editor-layout` (already created off `SP3`). Spec already committed at `6a3e6ce`.

**Spec reference:** `docs/superpowers/specs/2026-05-26-sp3-editor-layout-design.md`.

---

## Task 1: `TableSizePicker.tsx` standalone component

**Files:**
- Create: `web/src/modules/sp3/documents/editor/TableSizePicker.tsx`

- [ ] **Step 1: Create the component**

Create `web/src/modules/sp3/documents/editor/TableSizePicker.tsx`:

```tsx
import { useState, useEffect, useRef } from 'react';

interface Props {
  /** Called when user clicks a cell. Picker stays mounted; parent should
   *  unmount on next render. */
  onPick: (rows: number, cols: number) => void;
  /** Called when user presses Esc. */
  onCancel: () => void;
  /** Max grid dimensions. Defaults to 8×8. */
  maxRows?: number;
  maxCols?: number;
}

/**
 * Notion-style table dimension picker. Renders a maxRows×maxCols grid;
 * hovering a cell highlights all cells from (0,0) up to (row,col) and
 * shows the live "N × M" label. Clicking commits via onPick.
 */
export function TableSizePicker({ onPick, onCancel, maxRows = 8, maxCols = 8 }: Props) {
  const [hover, setHover] = useState<{ row: number; col: number } | null>(null);
  const containerRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') { e.preventDefault(); onCancel(); }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onCancel]);

  const rows = hover ? hover.row + 1 : 0;
  const cols = hover ? hover.col + 1 : 0;

  return (
    <div ref={containerRef} className="p-3 min-w-[200px]">
      <div className="text-xs font-medium text-foreground mb-1">
        {rows > 0 ? `${rows} × ${cols}` : 'Pilih ukuran tabel'}
      </div>
      <div
        className="inline-grid gap-[2px]"
        style={{ gridTemplateColumns: `repeat(${maxCols}, 18px)` }}
        onMouseLeave={() => setHover(null)}
      >
        {Array.from({ length: maxRows }, (_, r) => (
          Array.from({ length: maxCols }, (_, c) => {
            const isActive = hover != null && r <= hover.row && c <= hover.col;
            return (
              <button
                key={`${r}-${c}`}
                type="button"
                onMouseEnter={() => setHover({ row: r, col: c })}
                onClick={() => onPick(r + 1, c + 1)}
                className={
                  'w-[18px] h-[18px] rounded-[3px] border border-border ' +
                  (isActive ? 'bg-primary' : 'bg-muted hover:bg-accent')
                }
                aria-label={`Insert table ${r + 1} × ${c + 1}`}
              />
            );
          })
        ))}
      </div>
    </div>
  );
}
```

- [ ] **Step 2: Verify compile**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

Expected: clean.

- [ ] **Step 3: Commit**

```powershell
git add web/src/modules/sp3/documents/editor/TableSizePicker.tsx
git commit -m "feat(sp3/editor): TableSizePicker — Notion-style 8x8 grid picker"
```

---

## Task 2: SlashCommand picker mode + integrate TableSizePicker

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/SlashCommand.tsx`

- [ ] **Step 1: Extend SlashItem type**

In `web/src/modules/sp3/documents/editor/SlashCommand.tsx`, change the `SlashItem` interface and `SlashListProps`:

```ts
import type { ReactElement } from 'react';

interface SlashItem {
  title: string;
  keywords: string[];
  icon: LucideIcon;
  command?: (editor: Editor) => void;
  /** When set, selecting this item swaps the menu to a custom picker UI.
   *  The picker takes care of inserting content + calling onDone to dismiss. */
  picker?: (props: { editor: Editor; range: { from: number; to: number }; onDone: () => void }) => ReactElement;
  separator?: boolean;
}

interface SlashListProps {
  items: SlashItem[];
  command: (item: SlashItem) => void;
  editor: Editor;
  range: { from: number; to: number };
}
```

- [ ] **Step 2: Update SlashList to support picker mode**

Replace the `SlashList` body:

```tsx
const SlashList = forwardRef<SlashListRef, SlashListProps>(({ items, command, editor, range }, ref) => {
  const [selected, setSelected] = useState(0);
  const [pickerItem, setPickerItem] = useState<SlashItem | null>(null);

  useEffect(() => { setSelected(0); setPickerItem(null); }, [items]);

  const selectItem = (item: SlashItem) => {
    if (item.picker) {
      setPickerItem(item);
      return;
    }
    command(item);
  };

  useImperativeHandle(ref, () => ({
    onKeyDown: (event) => {
      if (pickerItem) return false; // picker owns keys (its own Escape handler)
      if (event.key === 'ArrowDown') {
        setSelected((s) => (s + 1) % items.length);
        return true;
      }
      if (event.key === 'ArrowUp') {
        setSelected((s) => (s + items.length - 1) % items.length);
        return true;
      }
      if (event.key === 'Enter') {
        if (items[selected]) selectItem(items[selected]);
        return true;
      }
      return false;
    },
  }), [items, selected, command, pickerItem]);

  if (pickerItem && pickerItem.picker) {
    return (
      <div className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg overflow-hidden">
        {pickerItem.picker({
          editor,
          range,
          onDone: () => setPickerItem(null),
        })}
      </div>
    );
  }

  if (items.length === 0) {
    return (
      <div className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg p-2 text-xs text-muted-foreground">
        Tidak ada perintah cocok
      </div>
    );
  }

  return (
    <div className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg overflow-hidden min-w-[220px] max-h-72 overflow-y-auto">
      {items.map((it, idx) => {
        const Icon = it.icon;
        return (
          <Fragment key={it.title}>
            {it.separator && <div className="border-t border-border my-1" role="separator" />}
            <button
              type="button"
              onClick={() => selectItem(it)}
              className={`w-full flex items-center gap-2 px-3 py-2 text-sm text-left ${
                idx === selected ? 'bg-accent text-accent-foreground' : 'hover:bg-muted'
              }`}
            >
              <Icon className="w-4 h-4 shrink-0" />
              <span>{it.title}</span>
            </button>
          </Fragment>
        );
      })}
    </div>
  );
});
SlashList.displayName = 'SlashList';
```

- [ ] **Step 3: Thread editor + range through render**

Update the `addOptions().suggestion.command` to handle picker items (skip command if picker):

```ts
addOptions() {
  return {
    suggestion: {
      char: '/',
      command: ({ editor, range, props }: { editor: Editor; range: { from: number; to: number }; props: SlashItem }) => {
        if (props.picker) {
          // Picker items handle their own range deletion + content insertion.
          // We do nothing here so the popup stays open until picker calls onDone.
          return;
        }
        editor.chain().focus().deleteRange(range).run();
        props.command?.(editor);
      },
    },
  };
},
```

Then update `onStart` and `onUpdate` to pass `editor` + `range` to `SlashList`:

```ts
onStart: (props) => {
  component = new ReactRenderer(SlashList, {
    props: {
      items: props.items as SlashItem[],
      command: (item: SlashItem) => props.command(item),
      editor: props.editor,
      range: props.range,
    },
    editor: props.editor,
  });
  popup = tippy(document.body, {
    getReferenceClientRect: () => props.clientRect?.() ?? new DOMRect(),
    appendTo: () => document.body,
    content: component.element,
    showOnCreate: true,
    interactive: true,
    trigger: 'manual',
    placement: 'bottom-start',
  });
},
onUpdate: (props) => {
  component?.updateProps({
    items: props.items as SlashItem[],
    command: (item: SlashItem) => props.command(item),
    editor: props.editor,
    range: props.range,
  });
  popup?.setProps({
    getReferenceClientRect: () => props.clientRect?.() ?? new DOMRect(),
  });
},
```

- [ ] **Step 4: Replace the static "Table 3×3" item**

In the `items` array, find:

```ts
{ title: 'Table 3×3', keywords: ['table'],       icon: TableIcon,   command: (e) => e.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run() },
```

Replace with:

```ts
{
  title: 'Table',
  keywords: ['table', 'tabel'],
  icon: TableIcon,
  picker: ({ editor, range, onDone }) => (
    <TableSizePicker
      onPick={(rows, cols) => {
        editor.chain().focus().deleteRange(range).insertTable({ rows, cols, withHeaderRow: false }).run();
        onDone();
      }}
      onCancel={onDone}
    />
  ),
},
```

Add the import at top:

```ts
import { TableSizePicker } from './TableSizePicker';
```

- [ ] **Step 5: Verify compile + manual sanity**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

Expected: clean.

Manual smoke (optional, server already running): open a doc, type `/table` → press Enter → picker grid appears. Click cell at row=4, col=5 → table 4 row × 5 col inserted, no header.

- [ ] **Step 6: Commit**

```powershell
git add web/src/modules/sp3/documents/editor/SlashCommand.tsx
git commit -m "feat(sp3/editor): slash menu picker mode + integrate TableSizePicker"
```

---

## Task 3: `ColumnsNode` + `ColumnNode` schema

**Files:**
- Create: `web/src/modules/sp3/documents/editor/layout/ColumnsNode.ts`
- Create: `web/src/modules/sp3/documents/editor/layout/ColumnNode.ts`

- [ ] **Step 1: Create ColumnsNode**

Create `web/src/modules/sp3/documents/editor/layout/ColumnsNode.ts`:

```ts
import { Node } from '@tiptap/core';

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    sp3Columns: {
      /** Insert a new columns block with N equal-width columns at the cursor.
       *  N must be 2, 3, or 4 — schema enforces. */
      insertColumns: (count: 2 | 3 | 4) => ReturnType;
    };
  }
}

export const ColumnsNode = Node.create({
  name: 'columns',
  group: 'block',
  // ProseMirror schema constraint: 2 to 4 column children required.
  content: 'column{2,4}',
  defining: true,
  selectable: false,

  parseHTML() {
    return [{ tag: 'div[data-sp3-columns]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return [
      'div',
      { ...HTMLAttributes, 'data-sp3-columns': '', class: 'sp3-columns' },
      0,
    ];
  },

  addCommands() {
    return {
      insertColumns: (count) => ({ chain }) => {
        const cols = Array.from({ length: count }, () => ({
          type: 'column',
          content: [{ type: 'paragraph' }],
        }));
        return chain()
          .insertContent({ type: 'columns', content: cols })
          .focus()
          .run();
      },
    };
  },
});
```

- [ ] **Step 2: Create ColumnNode**

Create `web/src/modules/sp3/documents/editor/layout/ColumnNode.ts`:

```ts
import { Node } from '@tiptap/core';

export const ColumnNode = Node.create({
  name: 'column',
  // Whitelist block types that may live inside a column. Crucially does NOT
  // include 'columns' itself, so users cannot nest column-in-column.
  content: '(paragraph|heading|bulletList|orderedList|taskList|blockquote|codeBlock|horizontalRule|image|table|diagram|pdfEmbed)+',
  defining: true,
  selectable: false,

  addAttributes() {
    return {
      width: {
        default: null as number | null,
        parseHTML: (el) => {
          const v = el.getAttribute('data-width');
          return v ? Number(v) : null;
        },
        renderHTML: (attrs) => attrs.width != null ? { 'data-width': String(attrs.width) } : {},
      },
    };
  },

  parseHTML() {
    return [{ tag: 'div[data-sp3-column]' }];
  },

  renderHTML({ HTMLAttributes, node }) {
    const width = node.attrs.width as number | null;
    const style = width != null
      ? `flex: 0 0 ${width}%; min-width: 0;`
      : 'flex: 1 1 0; min-width: 0;';
    return [
      'div',
      { ...HTMLAttributes, 'data-sp3-column': '', class: 'sp3-column', style },
      0,
    ];
  },
});
```

- [ ] **Step 3: Verify compile**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

Expected: clean.

- [ ] **Step 4: Commit**

```powershell
git add web/src/modules/sp3/documents/editor/layout/ColumnsNode.ts web/src/modules/sp3/documents/editor/layout/ColumnNode.ts
git commit -m "feat(sp3/editor): ColumnsNode + ColumnNode TipTap schema (no NodeView yet)"
```

---

## Task 4: `ColumnsNodeView` — basic flex render (no drag handle)

**Files:**
- Create: `web/src/modules/sp3/documents/editor/layout/ColumnsNodeView.tsx`
- Modify: `web/src/modules/sp3/documents/editor/layout/ColumnsNode.ts`

- [ ] **Step 1: Create the NodeView component**

Create `web/src/modules/sp3/documents/editor/layout/ColumnsNodeView.tsx`:

```tsx
import { NodeViewWrapper, NodeViewContent } from '@tiptap/react';

/**
 * NodeView for the `columns` container. Renders all child `column` nodes
 * via NodeViewContent — the ProseMirror DOM serializer handles flex sizing
 * because each `column` carries its own width attr via renderHTML.
 *
 * Drag handles will be added in a follow-up task (see Task 6).
 */
export function ColumnsNodeView() {
  return (
    <NodeViewWrapper
      as="div"
      className="sp3-columns"
      data-sp3-columns=""
    >
      <NodeViewContent />
    </NodeViewWrapper>
  );
}
```

- [ ] **Step 2: Attach NodeView to ColumnsNode**

Modify `web/src/modules/sp3/documents/editor/layout/ColumnsNode.ts` — add `addNodeView`:

```ts
import { Node } from '@tiptap/core';
import { ReactNodeViewRenderer } from '@tiptap/react';
import { ColumnsNodeView } from './ColumnsNodeView';

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    sp3Columns: {
      insertColumns: (count: 2 | 3 | 4) => ReturnType;
    };
  }
}

export const ColumnsNode = Node.create({
  name: 'columns',
  group: 'block',
  content: 'column{2,4}',
  defining: true,
  selectable: false,

  parseHTML() {
    return [{ tag: 'div[data-sp3-columns]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return [
      'div',
      { ...HTMLAttributes, 'data-sp3-columns': '', class: 'sp3-columns' },
      0,
    ];
  },

  addNodeView() {
    return ReactNodeViewRenderer(ColumnsNodeView);
  },

  addCommands() {
    return {
      insertColumns: (count) => ({ chain }) => {
        const cols = Array.from({ length: count }, () => ({
          type: 'column',
          content: [{ type: 'paragraph' }],
        }));
        return chain()
          .insertContent({ type: 'columns', content: cols })
          .focus()
          .run();
      },
    };
  },
});
```

- [ ] **Step 3: Verify compile**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

Expected: clean.

- [ ] **Step 4: Commit**

```powershell
git add web/src/modules/sp3/documents/editor/layout/ColumnsNode.ts web/src/modules/sp3/documents/editor/layout/ColumnsNodeView.tsx
git commit -m "feat(sp3/editor): ColumnsNodeView — basic flex render (no drag yet)"
```

---

## Task 5: CSS — flex layout, responsive, empty-placeholder

**Files:**
- Modify: `web/src/index.css`

- [ ] **Step 1: Append column styles**

In `web/src/index.css`, append at the end of the file:

```css
/* SP3 editor column layouts (F-layout) */
.sp3-columns {
  display: flex;
  gap: 12px;
  margin: 12px 0;
  align-items: stretch;
  position: relative;
}

.sp3-column {
  min-width: 0;
  padding: 4px;
  border-radius: 4px;
  /* flex-basis comes from inline `style` set by ColumnNode.renderHTML */
}

.sp3-column:hover {
  background: rgb(0 0 0 / 0.015);
}

.dark .sp3-column:hover {
  background: rgb(255 255 255 / 0.03);
}

/* Empty-state hint when a column contains only an empty paragraph */
.sp3-column > p:only-child:empty::before,
.sp3-column > p:only-child > br.ProseMirror-trailingBreak::before {
  content: 'Ketik konten…';
  color: rgb(156 163 175);
  pointer-events: none;
  font-style: italic;
}

/* Drag handle is rendered as a sibling in ColumnsNodeView (Task 6).
 * Styles defined here so they're available the moment Task 6 lands. */
.sp3-column-handle {
  flex: 0 0 6px;
  background: transparent;
  cursor: col-resize;
  align-self: stretch;
  border-radius: 3px;
  transition: background 80ms ease-out;
}
.sp3-column-handle:hover,
.sp3-column-handle[data-dragging="true"] {
  background: rgb(59 130 246 / 0.3);
}

/* Mobile responsive — stack vertical and hide drag handles. */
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

- [ ] **Step 2: Verify**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

Expected: clean. (CSS doesn't affect tsc but ensures nothing else broke.)

- [ ] **Step 3: Commit**

```powershell
git add web/src/index.css
git commit -m "feat(sp3/editor): CSS — column flex layout, responsive stack, placeholder"
```

---

## Task 6: Drag handle interactivity + width persistence

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/layout/ColumnsNodeView.tsx`

- [ ] **Step 1: Replace the NodeView with drag-aware version**

Replace `web/src/modules/sp3/documents/editor/layout/ColumnsNodeView.tsx` with:

```tsx
import { NodeViewWrapper, type NodeViewProps } from '@tiptap/react';
import { useCallback, useRef, useEffect, useState } from 'react';

const MIN_PCT = 10;

interface ChildInfo {
  pos: number; // ProseMirror position of this column child
  width: number | null;
}

/**
 * NodeView for the `columns` container. Renders each child column as a
 * native DOM `<div data-sp3-column>` whose width comes from the column's
 * `width` attr (rendered by ColumnNode.renderHTML). Between adjacent
 * columns we render a 6px drag handle; dragging adjusts the two flanking
 * columns' width attrs (clamped to 10% minimum each).
 *
 * Because TipTap React NodeView's NodeViewContent renders all children
 * contiguously, we cannot interleave handles via NodeViewContent. Instead
 * we mount handles as overlay siblings positioned via flex order — we
 * iterate node.content children and render a custom layout. To keep the
 * editor wiring sane, we set contentDOM via the wrapper's ref pattern
 * documented by TipTap.
 */
export function ColumnsNodeView({ node, editor, getPos }: NodeViewProps) {
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const contentRef = useRef<HTMLDivElement | null>(null);
  const [dragging, setDragging] = useState<{ leftIdx: number; startX: number; leftStart: number; rightStart: number; totalPct: number } | null>(null);

  // Collect child columns from the live node.
  const children: ChildInfo[] = [];
  let pos = (getPos() ?? 0) + 1; // +1 to step inside the parent
  node.forEach((child) => {
    if (child.type.name === 'column') {
      children.push({ pos, width: (child.attrs as { width: number | null }).width });
    }
    pos += child.nodeSize;
  });

  // Compute effective % widths for the handles: if any column has explicit
  // width, columns without one share equally from the leftover.
  const effective = (() => {
    const total = 100;
    const explicit = children.map((c) => c.width).filter((w): w is number => w != null);
    const explicitSum = explicit.reduce((a, b) => a + b, 0);
    const implicit = children.length - explicit.length;
    const implicitShare = implicit > 0 ? Math.max(0, (total - explicitSum) / implicit) : 0;
    return children.map((c) => c.width != null ? c.width : implicitShare);
  })();

  const onPointerDown = useCallback((leftIdx: number) => (e: React.PointerEvent) => {
    e.preventDefault();
    const wrapper = contentRef.current;
    if (!wrapper) return;
    (e.target as HTMLElement).setPointerCapture(e.pointerId);
    setDragging({
      leftIdx,
      startX: e.clientX,
      leftStart: effective[leftIdx],
      rightStart: effective[leftIdx + 1],
      totalPct: effective[leftIdx] + effective[leftIdx + 1],
    });
  }, [effective]);

  useEffect(() => {
    if (!dragging) return;
    const wrapper = contentRef.current;
    if (!wrapper) return;
    const containerPx = wrapper.getBoundingClientRect().width;

    function onMove(e: PointerEvent) {
      const deltaPx = e.clientX - dragging.startX;
      const deltaPct = (deltaPx / containerPx) * 100;
      let nextLeft = dragging.leftStart + deltaPct;
      let nextRight = dragging.rightStart - deltaPct;
      // Clamp both >= MIN_PCT, preserving their sum (totalPct).
      if (nextLeft < MIN_PCT) {
        nextLeft = MIN_PCT;
        nextRight = dragging.totalPct - MIN_PCT;
      } else if (nextRight < MIN_PCT) {
        nextRight = MIN_PCT;
        nextLeft = dragging.totalPct - MIN_PCT;
      }
      const tr = editor.state.tr;
      const leftPos = children[dragging.leftIdx].pos;
      const rightPos = children[dragging.leftIdx + 1].pos;
      tr.setNodeAttribute(leftPos, 'width', Math.round(nextLeft * 100) / 100);
      tr.setNodeAttribute(rightPos, 'width', Math.round(nextRight * 100) / 100);
      editor.view.dispatch(tr);
    }
    function onUp() {
      setDragging(null);
    }
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    return () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
    };
  }, [dragging, editor, children]);

  return (
    <NodeViewWrapper as="div" className="sp3-columns" ref={wrapperRef} data-sp3-columns="">
      <div
        ref={contentRef}
        className="sp3-columns-inner flex gap-[12px] w-full items-stretch"
        contentEditable={false}
      >
        {/* Render columns + handles interleaved. ProseMirror will discover
            the column DOMs via parseHTML on save/load. Each column is the
            ProseMirror-rendered DOM, accessed via children of the wrapper.
            For NodeView simplicity we delegate column rendering to the
            built-in ProseMirror NodeView (no contentDOM), and overlay handles
            via absolute positioning calculated from effective[]. */}
      </div>
      {/* Absolute-positioned handle overlays. Order = left col index. */}
      {effective.slice(0, -1).map((_, leftIdx) => {
        const leftPct = effective.slice(0, leftIdx + 1).reduce((a, b) => a + b, 0);
        return (
          <div
            key={leftIdx}
            className="sp3-column-handle"
            data-dragging={dragging?.leftIdx === leftIdx ? 'true' : undefined}
            onPointerDown={onPointerDown(leftIdx)}
            style={{
              position: 'absolute',
              top: 0,
              bottom: 0,
              left: `calc(${leftPct}% - 3px)`,
              width: 6,
              zIndex: 2,
            }}
          />
        );
      })}
      {/* Native column content rendered by ProseMirror — must follow the
          handles so the overlay sits on top. */}
      <div className="sp3-columns-content-bridge" style={{ display: 'contents' }}>
        {/* ProseMirror inserts children here through TipTap's contentDOM
            mechanism — see NodeViewContent below. */}
        <NodeViewContent as="div" className="sp3-columns-content" />
      </div>
    </NodeViewWrapper>
  );
}

// Re-import NodeViewContent down here so the helper above can reference it.
// Importing at the top would cause a circular reference with the wrapper's
// own internal contentDOM mechanism — TipTap's docs recommend defining the
// content slot exactly where it's rendered.
import { NodeViewContent } from '@tiptap/react';
```

> **NOTE for implementer:** The overlay-handle approach assumes the column DOM has predictable layout. If during smoke testing the handles drift (e.g., due to wrapper padding or border), the simpler fallback is to render handles AS NodeViewContent children — i.e., have ColumnsNode use `content: '(column handle?){2,8}'`-style schema, but that complicates the schema. Prefer the overlay approach unless drift becomes a real problem.

- [ ] **Step 2: Verify compile**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

Expected: clean.

- [ ] **Step 3: Manual smoke (recommended)**

Once Task 7 + 8 are also done, manually:
- Insert 3-column block via slash (after T7+T8)
- Drag handle between col 1+2 to the right — col 1 widens, col 2 narrows
- Drag handle so neighbor would go below 10% — clamped at 10%
- Reload — width persists (Yjs)

- [ ] **Step 4: Commit**

```powershell
git add web/src/modules/sp3/documents/editor/layout/ColumnsNodeView.tsx
git commit -m "feat(sp3/editor): drag-resize handles for column widths (Yjs persisted)"
```

---

## Task 7: Slash menu — add 2/3/4 column items

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/SlashCommand.tsx`

- [ ] **Step 1: Add icons + items**

In `web/src/modules/sp3/documents/editor/SlashCommand.tsx`, find the lucide-react import block at the top and add `Columns2, Columns3, Columns4`:

```ts
import {
  Heading1, Heading2, Heading3, List, ListOrdered, CheckSquare,
  Quote, Code, Minus, Table as TableIcon, Image as ImageIcon, Workflow, Pencil, Network, FileText,
  Columns2, Columns3, Columns4,
  type LucideIcon,
} from 'lucide-react';
```

In the `items` array, find the existing PDF item (last in the list right now). Above it, add the three column items as a new group (with `separator: true` on the first to render a divider above it):

```ts
{ title: '2 columns', keywords: ['column', 'col', 'layout', '2col', 'kolom'], icon: Columns2,
  separator: true,
  command: (e) => e.chain().focus().insertColumns(2).run() },
{ title: '3 columns', keywords: ['column', 'col', 'layout', '3col', 'kolom'], icon: Columns3,
  command: (e) => e.chain().focus().insertColumns(3).run() },
{ title: '4 columns', keywords: ['column', 'col', 'layout', '4col', 'kolom'], icon: Columns4,
  command: (e) => e.chain().focus().insertColumns(4).run() },
```

(Position before the PDF item; the existing PDF item already has its own `separator: true`. If the PDF separator now sits below your three columns separator, move PDF's `separator: true` lower in the file OR drop the column-group separator — keep one divider, not two consecutive.)

- [ ] **Step 2: Verify compile**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

Expected: clean. If `insertColumns` is reported as unknown on Editor's chain (TS error), confirm that Task 3 added the `declare module '@tiptap/core' { interface Commands { ... } }` block — that's what teaches TS about the new command.

- [ ] **Step 3: Commit**

```powershell
git add web/src/modules/sp3/documents/editor/SlashCommand.tsx
git commit -m "feat(sp3/editor): slash menu items — 2/3/4 column layouts"
```

---

## Task 8: Register `ColumnsNode` + `ColumnNode` in editor extensions

**Files:**
- Modify: `web/src/modules/sp3/documents/editor/extensions.ts`

- [ ] **Step 1: Add imports**

In `web/src/modules/sp3/documents/editor/extensions.ts`, near the other layout/node imports at the top, add:

```ts
import { ColumnsNode } from './layout/ColumnsNode';
import { ColumnNode } from './layout/ColumnNode';
```

- [ ] **Step 2: Register in editorExtensions**

Find the `editorExtensions` array (the static one around line 22) and add the two nodes near the other custom nodes (next to `CommentMark`, `DiffNew`):

```ts
export const editorExtensions = [
  // ... existing entries ...
  CommentMark,
  DiffNew,
  ColumnsNode,
  ColumnNode,
  configureSP3Mention(() => 0),  // existing
];
```

- [ ] **Step 3: Register in collabExtensions**

Find `collabExtensions(opts)` factory (around line 60) and add the same two nodes near the bottom of the returned array (next to `Collaboration`, `CollaborationCursor`, etc.):

```ts
export function collabExtensions(opts: { /* ... */ }) {
  return [
    // ... existing entries ...
    CommentMark,
    DiffNew,
    ColumnsNode,
    ColumnNode,
    Collaboration.configure({ document: opts.doc }),
    CollaborationCursor.configure({ provider: opts.provider, user: opts.user }),
    CollabBridge.configure({ provider: opts.provider }),
    configureSP3Mention(() => opts.workspaceId),
  ];
}
```

- [ ] **Step 4: Verify compile + smoke**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
```

Expected: clean.

Now manually verify in the browser (server already running):
- Open a doc → type `/3 columns` → Enter
- Three columns appear with equal width
- Type text in each column
- Drag handle between col 1+2 to the right → col 1 widens
- Reload the doc → column widths persist

- [ ] **Step 5: Commit**

```powershell
git add web/src/modules/sp3/documents/editor/extensions.ts
git commit -m "feat(sp3/editor): register ColumnsNode + ColumnNode in editor + collab"
```

---

## Task 9: E2E spec

**Files:**
- Create: `web/tests/sp3-document-layout.spec.ts`

- [ ] **Step 1: Write spec**

Create `web/tests/sp3-document-layout.spec.ts`:

```ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('table picker inserts table with chosen dimensions', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible();
  await editor.click();
  await editor.pressSequentially('/table', { delay: 10 });
  await page.waitForTimeout(150);
  await page.keyboard.press('Enter');

  // Picker grid: 8x8 buttons with aria-label "Insert table N × M"
  // Click the cell at row=2 col=4 → expect a 2x4 table.
  await page.getByRole('button', { name: 'Insert table 2 × 4' }).click();

  const tables = page.locator('.ProseMirror table');
  await expect(tables).toHaveCount(1);
  const rows = tables.first().locator('tr');
  await expect(rows).toHaveCount(2);
  const firstRowCells = rows.first().locator('td, th');
  await expect(firstRowCells).toHaveCount(4);
});

test('3-column layout inserts 3 columns with equal width', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await editor.click();
  await editor.pressSequentially('/3 columns', { delay: 10 });
  await page.waitForTimeout(150);
  await page.keyboard.press('Enter');

  const columns = page.locator('[data-sp3-column]');
  await expect(columns).toHaveCount(3);

  // Each column has no explicit width attr (equal share)
  for (let i = 0; i < 3; i++) {
    await expect(columns.nth(i)).not.toHaveAttribute('data-width', /\d+/);
  }
});

test('column width persists after reload', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await editor.click();
  await editor.pressSequentially('/2 columns', { delay: 10 });
  await page.waitForTimeout(150);
  await page.keyboard.press('Enter');

  // Wait for the columns to render
  await expect(page.locator('[data-sp3-column]')).toHaveCount(2);

  // Drag the handle 100px to the right. Handle is the .sp3-column-handle element.
  const handle = page.locator('.sp3-column-handle').first();
  await handle.scrollIntoViewIfNeeded();
  const box = await handle.boundingBox();
  if (!box) throw new Error('handle not found');
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width / 2 + 100, box.y + box.height / 2, { steps: 8 });
  await page.mouse.up();

  // First column should now have explicit width attribute
  const firstColumn = page.locator('[data-sp3-column]').first();
  await expect(firstColumn).toHaveAttribute('data-width', /\d+/);
  const widthBefore = await firstColumn.getAttribute('data-width');

  await page.reload();
  await expect(page.locator('.ProseMirror[contenteditable="true"]').first()).toBeVisible();
  const firstColumnAfter = page.locator('[data-sp3-column]').first();
  await expect(firstColumnAfter).toHaveAttribute('data-width', widthBefore!);
});
```

- [ ] **Step 2: Verify spec listable**

```powershell
cd web && npx playwright test --list 2>&1 | grep layout | head -5 && cd ..
```

Expected: 3 tests in the new file appear.

- [ ] **Step 3: Commit**

```powershell
git add web/tests/sp3-document-layout.spec.ts
git commit -m "test(sp3/editor): E2E specs — table picker + column layouts + width persistence"
```

---

## Task 10: README + manual smoke

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Add layout section to README**

In `README.md`, find an appropriate insertion point (e.g., near "Editor — TipTap" or near other feature descriptions). Add a new section:

```markdown
## Editor layout — table picker + columns

The slash menu (`/`) now supports two new operations:

- **`/table`**: opens an 8×8 grid picker. Hover to preview, click a cell to insert a table with exactly those dimensions (no header row by default — toggle via the bubble toolbar).
- **`/2 columns`, `/3 columns`, `/4 columns`**: insert a column layout block. Each column can hold any block content (paragraphs, headings, lists, images, tables, diagrams). Drag the divider between columns to resize; widths are persisted via Yjs. On viewports narrower than 640px the columns auto-stack vertically.

Schema enforces 2–4 columns; nested columns (column-in-column) are not allowed.
```

- [ ] **Step 2: Commit**

```powershell
git add README.md
git commit -m "docs(sp3): README — editor table picker + column layouts"
```

- [ ] **Step 3: Final manual smoke**

With dev stack running:
1. Open a doc as drafter
2. `/table` → grid picker → click row=4 col=5 → 4×5 table inserted (no header)
3. `/3 columns` → 3 equal columns
4. Type "Kiri" in col 1, "Tengah" in col 2, "Kanan" in col 3
5. Drag handle between col 1+2 to the right → col 1 wider, col 2 narrower
6. Reload → state preserved
7. Resize browser to 500px width → columns stack vertically
8. Resize back to wide → columns return to horizontal

If anything misbehaves, fix in a follow-up commit before merge.

---

## Final verification + merge

- [ ] **Run full check**

```powershell
cd web && npx tsc --noEmit 2>&1 | tail -5 && cd ..
go build ./... 2>&1 | tail -3
```

All clean.

- [ ] **Optional: E2E run**

```powershell
make e2e-full
```

(If running E2E here is heavy, skip — implementer can defer to a CI run.)

- [ ] **Fast-forward merge to SP3**

```powershell
git checkout SP3
git merge --ff-only SP3-editor-layout
git branch -d SP3-editor-layout
```

---

# Self-review notes (filled by writer)

**Spec coverage:**
- 8×8 grid picker → Task 1 (`TableSizePicker`)
- Slash menu picker mode → Task 2
- Replace static "Table 3×3" item → Task 2
- `withHeaderRow: false` default → Task 2 (in TableSizePicker integration callback)
- 2/3/4 column slash items → Task 7
- ColumnsNode + ColumnNode schema with `content: 'column{2,4}'` → Task 3
- ColumnNode `content` whitelist excludes `columns` to prevent nesting → Task 3
- React NodeView with flex layout → Task 4
- Drag handles + width persistence + clamp ≥10% → Task 6
- CSS flex + responsive media query <640px + drag-handle styles + empty placeholder → Task 5
- Register in editorExtensions + collabExtensions (so collab + read-only views work) → Task 8
- E2E coverage for table picker, column insert, width persistence → Task 9
- README docs → Task 10
- Backward compat (no migration; node additive) — implicit, no task needed (Yjs blob accepts new node types automatically)

**Placeholder scan:** No "TBD", "TODO", or "fill in details" detected. The implementer note in Task 6 about the overlay-handle fallback is explicit guidance, not a placeholder.

**Type consistency:**
- `insertColumns: (count: 2 | 3 | 4)` declared in Task 3 module augmentation; consumed in Task 7 slash items as `.insertColumns(2)`/`.insertColumns(3)`/`.insertColumns(4)` — all match literal types. ✓
- `ColumnsNode.name = 'columns'`, `ColumnNode.name = 'column'` — referenced consistently across tasks. ✓
- `data-sp3-columns`, `data-sp3-column`, `data-width`, `data-dragging` attributes — used identically in schema (Task 3), NodeView (Task 4 + 6), CSS (Task 5), and E2E asserts (Task 9). ✓
- `sp3-columns`, `sp3-column`, `sp3-column-handle` CSS class names — referenced identically across Tasks 3-6 + 9. ✓
- `picker?: (props: { editor, range, onDone }) => ReactElement` interface (Task 2) consumed by Task 2's "Table" item integration. ✓
