import { Link, useLocation } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';
import { MenuNode } from '../../api/types';

export function Sidebar() {
  const { menus } = useAuth();
  const loc = useLocation();

  // Find the current app from the URL prefix
  const currentApp = menus.find((m) => {
    if (!m.is_app) return false;
    const prefix = '/' + (m.code.split('.')[1] ?? '');
    return loc.pathname.startsWith(prefix);
  });

  const items = currentApp?.children ?? [];

  return (
    <aside className="w-56 bg-slate-900 border-r border-white/5 py-3 text-sm">
      <div className="px-4 mb-2 text-xs uppercase tracking-wider text-white/40">
        {currentApp?.label ?? '—'}
      </div>
      {items.map((m) => renderItem(m, loc.pathname))}
    </aside>
  );
}

function renderItem(m: MenuNode, currentPath: string) {
  if (m.route) {
    const active = currentPath === m.route;
    return (
      <Link
        key={m.code}
        to={m.route}
        className={`block px-4 py-1.5 ${
          active ? 'bg-indigo-600/20 text-white border-l-2 border-indigo-500' : 'text-white/75 hover:bg-white/5'
        }`}
      >
        {m.label}
      </Link>
    );
  }
  // section header (no route)
  return (
    <div key={m.code} className="px-4 mt-3 mb-1 text-xs uppercase tracking-wider text-white/40">
      {m.label}
    </div>
  );
}
