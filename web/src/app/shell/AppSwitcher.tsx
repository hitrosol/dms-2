import { useNavigate, useLocation } from 'react-router-dom';
import { LayoutDashboard, FileText, Box } from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import { cn } from '@/lib/utils';
import type { MenuNode } from '@/api/types';

const iconMap: Record<string, typeof LayoutDashboard> = {
  admin: LayoutDashboard,
  sp3: FileText,
};

function pickIcon(node: MenuNode) {
  const slug = node.code.split('.')[1] ?? '';
  return iconMap[slug] ?? Box;
}

export function AppSwitcher() {
  const { menus } = useAuth();
  const nav = useNavigate();
  const loc = useLocation();
  const apps = menus.filter((m) => m.is_app);

  return (
    <aside className="w-14 bg-card border-r border-border flex flex-col items-center py-3 gap-2 shrink-0">
      {apps.map((a) => {
        const Icon = pickIcon(a);
        const appPrefix = '/' + (a.code.split('.')[1] ?? '');
        const active = loc.pathname.startsWith(appPrefix);
        return (
          <button
            key={a.code}
            title={a.label}
            onClick={() => {
              const firstLeaf = a.children?.find((c) => c.route);
              if (firstLeaf?.route) nav(firstLeaf.route);
            }}
            className={cn(
              'w-9 h-9 rounded-lg flex items-center justify-center transition-colors',
              active
                ? 'bg-primary text-primary-foreground shadow-sm-soft'
                : 'bg-muted text-muted-foreground hover:bg-muted/70',
            )}
          >
            <Icon className="w-4 h-4" />
          </button>
        );
      })}
    </aside>
  );
}
