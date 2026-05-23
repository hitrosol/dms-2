import { Link, useLocation } from 'react-router-dom';
import {
  Users, Building2, KeyRound, ShieldCheck, Settings as SettingsIcon,
  History, Boxes, Activity, FileText, Layers,
  type LucideIcon,
} from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import { cn } from '@/lib/utils';
import { UserMenu } from './UserMenu';
import type { MenuNode } from '@/api/types';

const menuIconMap: Record<string, LucideIcon> = {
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

function pickMenuIcon(code: string): LucideIcon | undefined {
  const prefix = code.split('.').slice(0, 2).join('.');
  return menuIconMap[prefix];
}

export function AdminSidebar() {
  const { menus } = useAuth();
  const loc = useLocation();

  const currentApp = menus.find((m) => {
    if (!m.is_app) return false;
    const prefix = '/' + (m.code.split('.')[1] ?? '');
    return loc.pathname.startsWith(prefix);
  });
  const items = currentApp?.children ?? [];

  return (
    <aside className="w-52 bg-card border-r border-border flex flex-col shrink-0">
      <div className="flex-1 py-4 overflow-y-auto">
        <div className="px-5 mb-2 text-xs uppercase tracking-wider text-muted-foreground font-semibold">
          {currentApp?.label ?? '—'}
        </div>
        {items.map((m) => renderItem(m, loc.pathname))}
      </div>
      <UserMenu />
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
  return (
    <div
      key={m.code}
      className="px-5 mt-4 mb-1 text-xs uppercase tracking-wider text-muted-foreground font-semibold"
    >
      {m.label}
    </div>
  );
}
