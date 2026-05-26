import type { Editor } from '@tiptap/core';
import type { Node as ProseMirrorNode } from 'prosemirror-model';
import { TableMap } from 'prosemirror-tables';

/**
 * Move-column / move-row helpers for TipTap tables. TipTap's table extension
 * doesn't include these out-of-the-box; we implement them via index-based
 * row/cell swaps using prosemirror-tables' TableMap to locate the active
 * column.
 *
 * KNOWN LIMITATION: tables with merged cells (colspan or rowspan > 1) cannot
 * be cleanly reordered by index-swap. The helpers detect this and refuse
 * (return false) so the user doesn't end up with a broken table.
 */

interface TableContext {
  table: ProseMirrorNode;
  tablePos: number; // absolute pos of the table node
  cellPosInTable: number; // pos of the active cell relative to table start
}

function findTableAtSelection(editor: Editor): TableContext | null {
  const { $from } = editor.state.selection;
  for (let d = $from.depth; d > 0; d--) {
    if ($from.node(d).type.name === 'table') {
      const table = $from.node(d);
      const tablePos = $from.before(d);
      // Find the active cell's relative position
      for (let dd = $from.depth; dd > d; dd--) {
        const n = $from.node(dd);
        if (n.type.name === 'tableCell' || n.type.name === 'tableHeader') {
          const cellAbsPos = $from.before(dd);
          // tableStart = tablePos + 1 (table node opens, then its content starts)
          return { table, tablePos, cellPosInTable: cellAbsPos - (tablePos + 1) };
        }
      }
      return null;
    }
  }
  return null;
}

function hasMergedCells(table: ProseMirrorNode): boolean {
  let merged = false;
  table.forEach((row) => {
    row.forEach((cell) => {
      const colspan = (cell.attrs as { colspan?: number }).colspan ?? 1;
      const rowspan = (cell.attrs as { rowspan?: number }).rowspan ?? 1;
      if (colspan !== 1 || rowspan !== 1) merged = true;
    });
  });
  return merged;
}

export function moveColumn(editor: Editor, direction: 'left' | 'right'): boolean {
  const ctx = findTableAtSelection(editor);
  if (!ctx) return false;
  if (hasMergedCells(ctx.table)) return false;

  const map = TableMap.get(ctx.table);
  const rect = map.findCell(ctx.cellPosInTable);
  const col = rect.left;
  const target = direction === 'left' ? col - 1 : col + 1;
  if (target < 0 || target >= map.width) return false;

  const newRows: ProseMirrorNode[] = [];
  ctx.table.forEach((row) => {
    const cells: ProseMirrorNode[] = [];
    row.forEach((cell) => cells.push(cell));
    if (cells.length !== map.width) {
      // Row has unexpected cell count — abort to avoid corruption.
      throw new Error('moveColumn: row cell count mismatch');
    }
    const tmp = cells[col];
    cells[col] = cells[target];
    cells[target] = tmp;
    newRows.push(row.type.create(row.attrs, cells, row.marks));
  });
  const newTable = ctx.table.type.create(ctx.table.attrs, newRows, ctx.table.marks);

  const tr = editor.state.tr.replaceWith(
    ctx.tablePos,
    ctx.tablePos + ctx.table.nodeSize,
    newTable,
  );
  editor.view.dispatch(tr);
  editor.view.focus();
  return true;
}

export function moveRow(editor: Editor, direction: 'up' | 'down'): boolean {
  const ctx = findTableAtSelection(editor);
  if (!ctx) return false;
  if (hasMergedCells(ctx.table)) return false;

  // Locate the active row index by walking children.
  const map = TableMap.get(ctx.table);
  const rect = map.findCell(ctx.cellPosInTable);
  const rowIdx = rect.top;
  const target = direction === 'up' ? rowIdx - 1 : rowIdx + 1;
  if (target < 0 || target >= ctx.table.childCount) return false;

  const rows: ProseMirrorNode[] = [];
  ctx.table.forEach((r) => rows.push(r));
  const tmp = rows[rowIdx];
  rows[rowIdx] = rows[target];
  rows[target] = tmp;
  const newTable = ctx.table.type.create(ctx.table.attrs, rows, ctx.table.marks);

  const tr = editor.state.tr.replaceWith(
    ctx.tablePos,
    ctx.tablePos + ctx.table.nodeSize,
    newTable,
  );
  editor.view.dispatch(tr);
  editor.view.focus();
  return true;
}
