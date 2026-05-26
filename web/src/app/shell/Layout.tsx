import { Outlet } from 'react-router-dom';
import { Sidebar } from './Sidebar';
import { Topbar } from './Topbar';
import { SidebarLayoutProvider } from './SidebarLayoutContext';

/**
 * Two-zone shell:
 *   ┌─────────────┬────────────────────────┐
 *   │   Sidebar   │  Topbar                │
 *   │ (resizable, ├────────────────────────┤
 *   │  collapses) │  main (overflow-auto)  │
 *   └─────────────┴────────────────────────┘
 *
 * SidebarLayoutProvider exposes width + collapsed state so Topbar can
 * render a hamburger when the sidebar auto-collapses on narrow viewports.
 */
export function Layout() {
  return (
    <SidebarLayoutProvider>
      <div className="h-screen flex bg-background text-foreground overflow-hidden">
        <Sidebar />
        <div className="flex-1 flex flex-col min-w-0">
          <Topbar />
          <main className="flex-1 overflow-auto">
            <Outlet />
          </main>
        </div>
      </div>
    </SidebarLayoutProvider>
  );
}
