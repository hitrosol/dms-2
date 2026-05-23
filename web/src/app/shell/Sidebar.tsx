import { useLocation } from 'react-router-dom';
import { AdminSidebar } from './AdminSidebar';
import { Sp3Sidebar } from './Sp3Sidebar';

/**
 * Dispatches to the appropriate per-app sidebar based on URL prefix.
 *   /admin/* → AdminSidebar (flat menu of admin sub-modules)
 *   /sp3/*   → Sp3Sidebar (workspace tree with My/Shared/Favorites sections)
 *   /        → Sp3Sidebar (default landing)
 *
 * UserMenu (bottom-pinned avatar + popover) lives inside each sidebar so it
 * stays consistent regardless of which sidebar variant is active.
 */
export function Sidebar() {
  const loc = useLocation();
  if (loc.pathname.startsWith('/admin')) return <AdminSidebar />;
  return <Sp3Sidebar />;
}
