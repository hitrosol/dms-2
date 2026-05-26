import { useEffect, useState } from 'react';
import type { Editor } from '@tiptap/react';
import {
  GripHorizontal, GripVertical,
  ChevronLeft, ChevronRight, ChevronUp, ChevronDown,
  ArrowUpToLine, ArrowDownToLine, ArrowLeftToLine, ArrowRightToLine,
  Trash2, Plus, Eraser,
} from 'lucide-react';
import {
  DropdownMenu, DropdownMenuTrigger, DropdownMenuContent,
  DropdownMenuItem, DropdownMenuSeparator,
} from '@/ui/dropdown-menu';
import { moveColumn, moveRow } from './tableMove';

interface Props {
  editor: Editor | null;
}

interface HandlePositions {
  column: { left: number; top: number } | null;
  row: { left: number; top: number } | null;
}

/**
 * Notion-style table handles. Persistent overlays anchored to the active
 * column's top edge (⋯ horizontal grip) and the active row's left edge
 * (⋮ vertical grip). Each handle is a DropdownMenu trigger with actions
 * scoped to its axis.
 *
 * Positions recompute on:
 *  - editor selection changes
 *  - editor content updates (table grows/shrinks via insert)
 *  - window scroll / resize
 */
export function TableHandles({ editor }: Props) {
  const [pos, setPos] = useState<HandlePositions>({ column: null, row: null });

  useEffect(() => {
    if (!editor) return;

    function recompute() {
      if (!editor) return;
      // Bail if not in a table cell.
      if (!editor.isActive('table')) {
        setPos({ column: null, row: null });
        return;
      }

      const dom = editor.view.dom as HTMLElement;
      // Find the active cell DOM by walking up from the focused selection.
      const sel = window.getSelection();
      const node = sel?.anchorNode;
      if (!node) {
        setPos({ column: null, row: null });
        return;
      }
      let el: Element | null = node.nodeType === Node.ELEMENT_NODE
        ? (node as Element)
        : node.parentElement;
      while (el && el !== dom && el.tagName !== 'TD' && el.tagName !== 'TH') {
        el = el.parentElement;
      }
      if (!el || (el.tagName !== 'TD' && el.tagName !== 'TH')) {
        setPos({ column: null, row: null });
        return;
      }
      const cell = el as HTMLTableCellElement;
      const row = cell.parentElement as HTMLTableRowElement | null;
      const table = cell.closest('table');
      if (!row || !table) {
        setPos({ column: null, row: null });
        return;
      }
      const firstRow = table.tBodies[0]?.rows[0] ?? table.rows[0];
      if (!firstRow) {
        setPos({ column: null, row: null });
        return;
      }
      // Column index = cell's index within its row.
      const colIdx = Array.from(row.cells).indexOf(cell);
      const colHeaderCell = firstRow.cells[colIdx];
      if (!colHeaderCell) {
        setPos({ column: null, row: null });
        return;
      }

      const colRect = colHeaderCell.getBoundingClientRect();
      const rowRect = row.getBoundingClientRect();

      setPos({
        column: {
          left: colRect.left + colRect.width / 2,
          top: colRect.top,
        },
        row: {
          left: rowRect.left,
          top: rowRect.top + rowRect.height / 2,
        },
      });
    }

    editor.on('selectionUpdate', recompute);
    editor.on('transaction', recompute);
    window.addEventListener('scroll', recompute, true);
    window.addEventListener('resize', recompute);
    // Initial compute (after mount)
    const raf = requestAnimationFrame(recompute);

    return () => {
      editor.off('selectionUpdate', recompute);
      editor.off('transaction', recompute);
      window.removeEventListener('scroll', recompute, true);
      window.removeEventListener('resize', recompute);
      cancelAnimationFrame(raf);
    };
  }, [editor]);

  if (!editor || (!pos.column && !pos.row)) return null;

  const triggerCls =
    'flex items-center justify-center bg-popover border border-border rounded-sm shadow-sm hover:bg-muted transition-colors cursor-pointer';

  return (
    <>
      {pos.column && (
        <DropdownMenu>
          <DropdownMenuTrigger
            className={triggerCls}
            style={{
              position: 'fixed',
              left: pos.column.left - 11, // center 22px button on column midpoint
              top: pos.column.top - 22,    // 22px above column top
              width: 22,
              height: 16,
              zIndex: 50,
            }}
            title="Aksi kolom"
            aria-label="Aksi kolom"
          >
            <GripHorizontal className="w-3 h-3" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="min-w-[180px]">
            <DropdownMenuItem onSelect={() => moveColumn(editor, 'left')}>
              <ChevronLeft className="w-3.5 h-3.5 mr-2" /> Move left
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => moveColumn(editor, 'right')}>
              <ChevronRight className="w-3.5 h-3.5 mr-2" /> Move right
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => editor.chain().focus().addColumnBefore().run()}>
              <ArrowLeftToLine className="w-3.5 h-3.5 mr-2" /> Insert left
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => editor.chain().focus().addColumnAfter().run()}>
              <ArrowRightToLine className="w-3.5 h-3.5 mr-2" /> Insert right
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => editor.chain().focus().toggleHeaderColumn().run()}>
              Toggle header column
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onSelect={() => editor.chain().focus().deleteColumn().run()}
              className="text-destructive focus:text-destructive"
            >
              <Trash2 className="w-3.5 h-3.5 mr-2" /> Delete column
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      )}

      {pos.row && (
        <DropdownMenu>
          <DropdownMenuTrigger
            className={triggerCls}
            style={{
              position: 'fixed',
              left: pos.row.left - 22,  // 22px left of row left edge
              top: pos.row.top - 8,     // center 16px button on row midpoint
              width: 16,
              height: 22,
              zIndex: 50,
            }}
            title="Aksi baris"
            aria-label="Aksi baris"
          >
            <GripVertical className="w-3 h-3" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="min-w-[180px]">
            <DropdownMenuItem onSelect={() => moveRow(editor, 'up')}>
              <ChevronUp className="w-3.5 h-3.5 mr-2" /> Move up
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => moveRow(editor, 'down')}>
              <ChevronDown className="w-3.5 h-3.5 mr-2" /> Move down
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => editor.chain().focus().addRowBefore().run()}>
              <ArrowUpToLine className="w-3.5 h-3.5 mr-2" /> Insert above
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => editor.chain().focus().addRowAfter().run()}>
              <ArrowDownToLine className="w-3.5 h-3.5 mr-2" /> Insert below
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => editor.chain().focus().toggleHeaderRow().run()}>
              Toggle header row
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => editor.chain().focus().mergeCells().run()}>
              <Plus className="w-3.5 h-3.5 mr-2" /> Merge cells
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => editor.chain().focus().splitCell().run()}>
              <Eraser className="w-3.5 h-3.5 mr-2" /> Split cell
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onSelect={() => editor.chain().focus().deleteRow().run()}
              className="text-destructive focus:text-destructive"
            >
              <Trash2 className="w-3.5 h-3.5 mr-2" /> Delete row
            </DropdownMenuItem>
            <DropdownMenuItem
              onSelect={() => editor.chain().focus().deleteTable().run()}
              className="text-destructive focus:text-destructive"
            >
              <Trash2 className="w-3.5 h-3.5 mr-2" /> Delete table
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </>
  );
}
