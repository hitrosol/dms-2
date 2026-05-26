import { useNavigate, useLocation } from 'react-router-dom';
import {
  ChevronUp, User as UserIcon, LayoutDashboard, FileText, LogOut, Activity,
} from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem,
  DropdownMenuSeparator, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';

export function UserMenu() {
  const { user, menus, logout } = useAuth();
  const nav = useNavigate();
  const loc = useLocation();
  const isAdmin = menus.some((m) => m.code === 'core.admin' && m.is_app);
  const inAdminMode = loc.pathname.startsWith('/admin');

  const initials = (user?.username ?? '?').slice(0, 2).toUpperCase();
  const displayName = user?.username ?? 'Guest';

  // Context-aware app switcher: show the OTHER app as an item, so the user
  // can flip between Administration and Panduan Perusahaan from one place.
  const otherApp = inAdminMode
    ? { label: 'Panduan Perusahaan', path: '/sp3', icon: FileText }
    : { label: 'Administration', path: '/admin/users', icon: LayoutDashboard };
  const OtherIcon = otherApp.icon;

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button className="w-full flex items-center gap-2 px-3 py-2 hover:bg-muted/50 border-t border-border transition-colors">
          <div className="w-7 h-7 rounded-full bg-primary text-primary-foreground flex items-center justify-center text-xs font-semibold shrink-0">
            {initials}
          </div>
          <span className="flex-1 truncate text-sm font-medium text-foreground text-left">{displayName}</span>
          <ChevronUp className="w-4 h-4 text-muted-foreground shrink-0" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent side="top" align="start" className="w-56">
        <DropdownMenuItem onClick={() => nav('/profile')}>
          <UserIcon className="w-4 h-4 mr-2" /> Profil
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => nav('/sp3/me/audit')}>
          <Activity className="w-4 h-4 mr-2" /> Aktivitas saya
        </DropdownMenuItem>
        {isAdmin && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={() => nav(otherApp.path)}>
              <OtherIcon className="w-4 h-4 mr-2" /> {otherApp.label}
            </DropdownMenuItem>
          </>
        )}
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onClick={() => logout()}
          className="text-destructive focus:text-destructive"
        >
          <LogOut className="w-4 h-4 mr-2" /> Logout
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
