import { Link, useLocation } from 'react-router-dom';
import {
  Users, Building2, KeyRound, ShieldCheck, Settings as SettingsIcon,
  History, Boxes, Activity, FileText, Layers,
} from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import { cn } from '@/lib/utils';
import type { MenuNode } from '@/api/types';

const menuIconMap: Record<string, typeof Users> = {
  'core.user': Users,
  'core.partner': Building2,
  'core.group': KeyRound,
  'core.permission': ShieldCheck,
  'core.module': Boxes,
  'core.setting': SettingsIcon,
  'core.audit': Activity,
  'core.session': History,
  'sp3.workspace': FileText,
  'sp3.template': Layers,
};

function pickMenuIcon(code: string) {
  const prefix = code.split('.').slice(0, 2).join('.');
  return menuIconMap[prefix];
}

export function Sidebar() {
  const { menus } = useAuth();
  const loc = useLocation();

  const currentApp = menus.find((m) => {
    if (!m.is_app) return false;
    const prefix = '/' + (m.code.split('.')[1] ?? '');
    return loc.pathname.startsWith(prefix);
  });
  const items = currentApp?.children ?? [];

  return (
    <aside className="w-52 bg-card border-r border-border py-4 shrink-0">
      <div className="px-5 mb-2 text-xs uppercase tracking-wider text-muted-foreground font-semibold">
        {currentApp?.label ?? '—'}
      </div>
      {items.map((m) => renderItem(m, loc.pathname))}
    </aside>
  );
}

function renderItem(m: MenuNode, currentPath: string) {
  if (m.route) {
    const active = currentPath === m.route || currentPath.startsWith(m.route + '/');
    const Icon = pickMenuIcon(m.code);
    return (
      <Link
        key={m.code}
        to={m.route}
        aria-current={active ? 'page' : undefined}
        className={cn(
          'flex items-center gap-2 px-5 py-2 text-sm transition-colors',
          active
            ? 'bg-accent text-accent-foreground font-medium border-r-2 border-primary'
            : 'text-foreground/80 hover:bg-muted',
        )}
      >
        {Icon && <Icon className="w-4 h-4 shrink-0" />}
        <span className="truncate">{m.label}</span>
      </Link>
    );
  }
  // section header
  return (
    <div
      key={m.code}
      className="px-5 mt-4 mb-1 text-xs uppercase tracking-wider text-muted-foreground font-semibold"
    >
      {m.label}
    </div>
  );
}
