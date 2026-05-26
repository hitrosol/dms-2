import { useState, useEffect, useRef } from 'react';

interface Props {
  /** Called when user clicks a cell. Picker stays mounted; parent should
   *  unmount on next render. */
  onPick: (rows: number, cols: number) => void;
  /** Called when user presses Esc. */
  onCancel: () => void;
  /** Initial grid dimensions. Grid auto-expands as cursor approaches edge,
   *  shrinks back when cursor moves toward origin. Cap at hardMax. */
  initialRows?: number;
  initialCols?: number;
  hardMax?: number;
}

const CELL = 18;
const GAP = 2;

/**
 * Notion-style table dimension picker. Grid grows (one buffer cell beyond
 * hover) and shrinks back toward initialRows × initialCols. Outer container
 * tracks the grid size — popup widens/narrows along with it.
 *
 * Mouse position is resolved via container-level mousemove using coordinate
 * math, so fast cursor moves don't get stuck on cells that haven't re-rendered
 * yet. The SlashCommand-side Tippy popup is configured with preventOverflow +
 * flip disabled so the popup stays anchored even as its width changes.
 */
export function TableSizePicker({ onPick, onCancel, initialRows = 6, initialCols = 6, hardMax = 20 }: Props) {
  const [hover, setHover] = useState<{ row: number; col: number } | null>(null);
  const gridRef = useRef<HTMLDivElement | null>(null);

  // Grow + shrink. One buffer cell beyond hover; bounded by initial × hardMax.
  const maxRows = hover
    ? Math.min(Math.max(initialRows, hover.row + 2), hardMax)
    : initialRows;
  const maxCols = hover
    ? Math.min(Math.max(initialCols, hover.col + 2), hardMax)
    : initialCols;

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') { e.preventDefault(); onCancel(); }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onCancel]);

  function pickFromEvent(e: React.MouseEvent): { row: number; col: number } | null {
    const el = gridRef.current;
    if (!el) return null;
    const rect = el.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const y = e.clientY - rect.top;
    if (x < 0 || y < 0) return null;
    const col = Math.floor(x / (CELL + GAP));
    const row = Math.floor(y / (CELL + GAP));
    if (col < 0 || row < 0 || col >= hardMax || row >= hardMax) return null;
    return { row, col };
  }

  const onMouseMove = (e: React.MouseEvent) => {
    const next = pickFromEvent(e);
    if (!next) return;
    if (!hover || next.row !== hover.row || next.col !== hover.col) {
      setHover(next);
    }
  };

  const onClick = (e: React.MouseEvent) => {
    const cell = pickFromEvent(e);
    if (cell) onPick(cell.row + 1, cell.col + 1);
  };

  const labelRows = hover ? hover.row + 1 : 0;
  const labelCols = hover ? hover.col + 1 : 0;

  return (
    <div className="p-2 inline-block">
      <div className="text-xs font-medium text-foreground mb-1">
        {labelRows > 0 ? `${labelRows} × ${labelCols}` : 'Pilih ukuran tabel'}
      </div>
      <div
        ref={gridRef}
        className="inline-grid"
        style={{
          gridTemplateColumns: `repeat(${maxCols}, ${CELL}px)`,
          gridAutoRows: `${CELL}px`,
          gap: `${GAP}px`,
        }}
        onMouseMove={onMouseMove}
        onMouseLeave={() => setHover(null)}
        onClick={onClick}
      >
        {Array.from({ length: maxRows * maxCols }, (_, i) => {
          const r = Math.floor(i / maxCols);
          const c = i % maxCols;
          const isActive = hover != null && r <= hover.row && c <= hover.col;
          return (
            <div
              key={i}
              className={
                'border transition-colors pointer-events-none ' +
                (isActive
                  ? 'bg-blue-500 border-blue-600 dark:bg-blue-600 dark:border-blue-500'
                  : 'bg-slate-100 border-slate-300 dark:bg-slate-800 dark:border-slate-600')
              }
              aria-hidden
            />
          );
        })}
      </div>
    </div>
  );
}
