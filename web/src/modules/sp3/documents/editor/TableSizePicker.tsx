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
