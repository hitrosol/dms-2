import { useNavigate, useLocation } from 'react-router-dom';
import {
  LayoutDashboard, FileText, Box, ChevronDown, Check,
  type LucideIcon,
} from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';
import type { MenuNode } from '@/api/types';

const iconMap: Record<string, LucideIcon> = {
  admin: LayoutDashboard,
  sp3: FileText,
};

function pickIcon(node: MenuNode): LucideIcon {
  const slug = node.code.split('.')[1] ?? '';
  return iconMap[slug] ?? Box;
}

function firstLeafRoute(app: MenuNode): string {
  const leaf = app.children?.find((c) => c.route);
  return leaf?.route ?? '/';
}

export function AppSwitcherDropdown() {
  const { menus } = useAuth();
  const nav = useNavigate();
  const loc = useLocation();
  const apps = menus.filter((m) => m.is_app);

  // Determine current app by URL prefix
  const currentApp = apps.find((a) => {
    const prefix = '/' + (a.code.split('.')[1] ?? '');
    return loc.pathname.startsWith(prefix);
  });
  const CurrentIcon = currentApp ? pickIcon(currentApp) : Box;

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button className="flex items-center gap-1.5 hover:bg-muted px-2 py-1 rounded-md transition-colors">
          <CurrentIcon className="w-4 h-4 text-muted-foreground" />
          <span className="text-sm font-medium">{currentApp?.label ?? 'Pilih App'}</span>
          <ChevronDown className="w-3.5 h-3.5 text-muted-foreground" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-56">
        {apps.map((a) => {
          const Icon = pickIcon(a);
          const isCurrent = currentApp?.code === a.code;
          return (
            <DropdownMenuItem
              key={a.code}
              onClick={() => nav(firstLeafRoute(a))}
              className="cursor-pointer"
            >
              <Icon className="w-4 h-4 mr-2" />
              <span className="flex-1">{a.label}</span>
              {isCurrent && <Check className="w-4 h-4 text-primary" />}
            </DropdownMenuItem>
          );
        })}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
