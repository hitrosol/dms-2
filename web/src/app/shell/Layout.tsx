import { Outlet } from 'react-router-dom';
import { Sidebar } from './Sidebar';
import { Topbar } from './Topbar';

/**
 * Two-zone shell:
 *   ┌─────────────┬────────────────────────┐
 *   │   Sidebar   │  Topbar                │
 *   │ (full-      ├────────────────────────┤
 *   │  height)    │  main (overflow-auto)  │
 *   └─────────────┴────────────────────────┘
 *
 * Sidebar is its own column, containing workspace tree + UserMenu at bottom.
 * Topbar + main share the right-hand flex column. Removes the old narrow
 * AppSwitcher rail; app switching moves into the Topbar dropdown.
 */
export function Layout() {
  return (
    <div className="min-h-screen flex bg-background text-foreground">
      <Sidebar />
      <div className="flex-1 flex flex-col min-w-0">
        <Topbar />
        <main className="flex-1 overflow-auto">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
