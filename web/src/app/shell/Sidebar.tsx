import { useCallback, useEffect, useRef } from 'react';
import { useLocation } from 'react-router-dom';
import { PanelLeftClose } from 'lucide-react';
import { AdminSidebar } from './AdminSidebar';
import { Sp3Sidebar } from './Sp3Sidebar';
import { SIDEBAR_MIN, SIDEBAR_MAX, useSidebarLayout } from './SidebarLayoutContext';

/**
 * Dispatches to the appropriate per-app sidebar based on URL prefix, and
 * wraps it in a width-controlled column with a drag handle on the right
 * edge. Width persists in localStorage; auto-collapses on narrow viewport.
 */
export function Sidebar() {
  const loc = useLocation();
  const { width, setWidth, collapsed, toggleCollapsed } = useSidebarLayout();
  const draggingRef = useRef(false);

  const onPointerDown = useCallback(
    (e: React.PointerEvent<HTMLDivElement>) => {
      e.preventDefault();
      draggingRef.current = true;
      (e.target as HTMLElement).setPointerCapture(e.pointerId);
    },
    [],
  );

  const onPointerMove = useCallback(
    (e: React.PointerEvent<HTMLDivElement>) => {
      if (!draggingRef.current) return;
      // The sidebar starts at x=0, so cursor x == new width.
      setWidth(e.clientX);
    },
    [setWidth],
  );

  const onPointerUp = useCallback(
    (e: React.PointerEvent<HTMLDivElement>) => {
      if (!draggingRef.current) return;
      draggingRef.current = false;
      try { (e.target as HTMLElement).releasePointerCapture(e.pointerId); } catch { /* ignore */ }
    },
    [],
  );

  // While dragging, set the cursor on body so it persists when the mouse
  // momentarily leaves the handle.
  useEffect(() => {
    const onMove = () => {
      if (draggingRef.current) document.body.style.cursor = 'col-resize';
      else document.body.style.cursor = '';
    };
    document.addEventListener('mousemove', onMove);
    return () => {
      document.removeEventListener('mousemove', onMove);
      document.body.style.cursor = '';
    };
  }, []);

  if (collapsed) return null;

  const content = loc.pathname.startsWith('/admin') ? <AdminSidebar /> : <Sp3Sidebar />;

  return (
    <div
      className="relative shrink-0 group/sidebar"
      style={{ width: `${width}px` }}
      aria-label="Sidebar"
    >
      {content}
      <button
        type="button"
        onClick={toggleCollapsed}
        title="Sembunyikan sidebar"
        aria-label="Sembunyikan sidebar"
        className="absolute top-2 right-2 z-20 inline-flex items-center justify-center h-7 w-7 rounded-md text-muted-foreground hover:text-foreground hover:bg-accent opacity-0 group-hover/sidebar:opacity-100 focus-visible:opacity-100 transition-opacity"
      >
        <PanelLeftClose className="h-4 w-4" />
      </button>
      <div
        role="separator"
        aria-orientation="vertical"
        aria-valuenow={width}
        aria-valuemin={SIDEBAR_MIN}
        aria-valuemax={SIDEBAR_MAX}
        title="Drag untuk mengubah lebar sidebar"
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerUp}
        onPointerCancel={onPointerUp}
        className="absolute top-0 right-0 h-full w-1 cursor-col-resize bg-transparent hover:bg-primary/40 active:bg-primary/60 transition-colors z-10"
      />
    </div>
  );
}
