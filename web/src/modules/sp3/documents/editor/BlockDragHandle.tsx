import { useEffect, useRef, useState } from 'react';
import type { Editor } from '@tiptap/react';
import { GripVertical } from 'lucide-react';

interface BlockInfo {
  el: HTMLElement;
  top: number;
  left: number;
}

/**
 * Notion-style block drag handle. A small ⋮⋮ grip appears at the left of the
 * currently-hovered top-level block (paragraph, heading, list, image, table,
 * columns, etc.). Drag it to move the block up or down in the document.
 *
 * Mouse position resolves to the nearest top-level child of editor.view.dom
 * via DOM hit-testing. On drop, we compute the target ProseMirror position
 * via posAtCoords and perform a single transaction: delete source, insert at
 * (adjusted) target.
 */
export function BlockDragHandle({ editor }: { editor: Editor | null }) {
  const [block, setBlock] = useState<BlockInfo | null>(null);
  const draggingRef = useRef(false);
  const gripRef = useRef<HTMLButtonElement | null>(null);
  const clearTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    if (!editor) return;
    const dom = editor.view.dom as HTMLElement;

    function findTopLevelBlock(x: number, y: number): HTMLElement | null {
      const els = document.elementsFromPoint(x, y);
      for (const el of els) {
        if (!(el instanceof HTMLElement)) continue;
        if (el === dom) return null;
        let candidate: HTMLElement | null = el;
        while (candidate && candidate.parentElement !== dom) {
          candidate = candidate.parentElement;
        }
        if (candidate && candidate !== dom) return candidate;
      }
      return null;
    }

    function pointInRect(x: number, y: number, r: DOMRect, padLeft = 0): boolean {
      return x >= r.left - padLeft && x <= r.right && y >= r.top && y <= r.bottom;
    }

    function onMouseMove(e: MouseEvent) {
      if (draggingRef.current) return;

      const x = e.clientX;
      const y = e.clientY;

      // 1. Cursor over the grip → keep current block, cancel pending clear.
      if (gripRef.current) {
        const gr = gripRef.current.getBoundingClientRect();
        if (pointInRect(x, y, gr)) {
          if (clearTimerRef.current) {
            clearTimeout(clearTimerRef.current);
            clearTimerRef.current = null;
          }
          return;
        }
      }

      // 2. Cursor over editor (or in the 30px gutter to its left where the
      //    grip lives) → recompute block under cursor, cancel pending clear.
      const editorRect = dom.getBoundingClientRect();
      if (pointInRect(x, y, editorRect, 30 /* include grip gutter */)) {
        if (clearTimerRef.current) {
          clearTimeout(clearTimerRef.current);
          clearTimerRef.current = null;
        }
        // Only re-query block when cursor is actually inside the editor area
        // (not the gutter) — gutter keeps the existing block alive.
        if (pointInRect(x, y, editorRect)) {
          const el = findTopLevelBlock(x, y);
          if (el) {
            const rect = el.getBoundingClientRect();
            setBlock((prev) =>
              prev && prev.el === el && prev.top === rect.top && prev.left === rect.left
                ? prev
                : { el, top: rect.top, left: rect.left },
            );
          }
        }
        return;
      }

      // 3. Cursor outside both zones → schedule a delayed clear so a brief
      //    excursion doesn't immediately drop the handle.
      if (!clearTimerRef.current) {
        clearTimerRef.current = setTimeout(() => {
          clearTimerRef.current = null;
          if (!draggingRef.current) setBlock(null);
        }, 300);
      }
    }

    document.addEventListener('mousemove', onMouseMove);
    return () => {
      document.removeEventListener('mousemove', onMouseMove);
      if (clearTimerRef.current) clearTimeout(clearTimerRef.current);
    };
  }, [editor]);

  // Drag + drop handling. Use document-level *capture* listeners so our
  // handler runs before ProseMirror's built-in drag handler (which would
  // otherwise consume or reject our custom-MIME drag).
  useEffect(() => {
    if (!editor) return;

    function isOurDrag(e: DragEvent): boolean {
      const types = e.dataTransfer?.types ?? [];
      for (const t of types) {
        if (t.toLowerCase() === 'text/sp3-block-pos') return true;
      }
      return false;
    }

    function onDragOver(e: DragEvent) {
      if (!isOurDrag(e)) return;
      e.preventDefault();
      e.stopPropagation();
      if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
    }

    function onDrop(e: DragEvent) {
      const fromStr = e.dataTransfer?.getData('text/sp3-block-pos');
      if (!fromStr) return;
      e.preventDefault();
      e.stopPropagation();
      const fromPos = Number(fromStr);
      moveBlock(fromPos, e.clientX, e.clientY);
      draggingRef.current = false;
      setBlock(null);
    }

    function moveBlock(fromPos: number, dropX: number, dropY: number) {
      if (!editor) return;
      const view = editor.view;
      const state = view.state;
      const $from = state.doc.resolve(fromPos);
      // Top-level block is at depth 1 (doc → block).
      if ($from.depth < 1) return;
      const blockStart = $from.before(1);
      const blockNode = state.doc.nodeAt(blockStart);
      if (!blockNode) return;
      const blockEnd = blockStart + blockNode.nodeSize;

      // Drop coords often land in the left gutter (where the grip sits) —
      // clamp X into the editor's horizontal content range so posAtCoords
      // finds a block.
      const editorRect = view.dom.getBoundingClientRect();
      const clampedX = Math.max(editorRect.left + 20, Math.min(dropX, editorRect.right - 20));
      const dropPosObj = view.posAtCoords({ left: clampedX, top: dropY });
      if (!dropPosObj) return;
      let target = dropPosObj.pos;
      // Snap target to a block boundary: find the resolved doc position's
      // top-level block start/end.
      const $target = state.doc.resolve(target);
      if ($target.depth < 1) return;
      const targetBlockStart = $target.before(1);
      const targetBlockEnd = targetBlockStart + $target.node(1).nodeSize;
      // Choose start or end of target block based on which half the cursor is in.
      const midY = (() => {
        const dropNode = view.nodeDOM($target.before(1));
        if (dropNode instanceof HTMLElement) {
          const r = dropNode.getBoundingClientRect();
          return r.top + r.height / 2;
        }
        return dropY;
      })();
      target = dropY < midY ? targetBlockStart : targetBlockEnd;

      // Dropping inside the source range itself: no-op.
      if (target >= blockStart && target <= blockEnd) return;

      // Use TipTap's commands API — Yjs collab plugin needs separate atomic
      // operations to register the move correctly. setTimeout(0) flushes the
      // delete before the insert so y-prosemirror sees two distinct edits.
      const nodeJSON = blockNode.toJSON();
      const adjustedTarget = target > blockEnd ? target - (blockEnd - blockStart) : target;

      editor.commands.deleteRange({ from: blockStart, to: blockEnd });
      setTimeout(() => {
        editor.commands.insertContentAt(adjustedTarget, nodeJSON);
      }, 0);
    }

    document.addEventListener('dragover', onDragOver, true);
    document.addEventListener('drop', onDrop, true);
    return () => {
      document.removeEventListener('dragover', onDragOver, true);
      document.removeEventListener('drop', onDrop, true);
    };
  }, [editor]);

  if (!editor || !block) return null;

  function onDragStart(e: React.DragEvent) {
    if (!block || !editor) return;
    const view = editor.view;
    let pos: number | null = null;
    try {
      pos = view.posAtDOM(block.el, 0);
    } catch {
      pos = null;
    }
    if (pos == null) {
      e.preventDefault();
      return;
    }
    draggingRef.current = true;
    e.dataTransfer.setData('text/sp3-block-pos', String(pos));
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setDragImage(block.el, 10, 10);
  }

  function onDragEnd() {
    draggingRef.current = false;
    setBlock(null);
  }

  return (
    <button
      type="button"
      ref={gripRef}
      draggable
      onDragStart={onDragStart}
      onDragEnd={onDragEnd}
      style={{
        position: 'fixed',
        left: block.left - 24,
        top: block.top + 2,
        width: 18,
        height: 22,
        zIndex: 40,
      }}
      className="bg-popover border border-border rounded-sm shadow-sm flex items-center justify-center cursor-grab hover:bg-muted active:cursor-grabbing transition-colors"
      title="Drag untuk pindah block"
      aria-label="Drag untuk pindah block"
    >
      <GripVertical className="w-3 h-3 text-muted-foreground" />
    </button>
  );
}
