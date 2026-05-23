import { useNavigate } from 'react-router-dom';
import { ChevronUp, User as UserIcon, KeyRound, Settings, LogOut } from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem,
  DropdownMenuSeparator, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';

export function UserMenu() {
  const { user, menus, logout } = useAuth();
  const nav = useNavigate();
  const isAdmin = menus.some((m) => m.code === 'core' && m.is_app);

  const initials = (user?.username ?? '?').slice(0, 2).toUpperCase();
  const displayName = user?.username ?? 'Guest';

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
        <DropdownMenuItem disabled>
          <UserIcon className="w-4 h-4 mr-2" /> Profil
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => nav('/auth/change-password')}>
          <KeyRound className="w-4 h-4 mr-2" /> Ubah Password
        </DropdownMenuItem>
        {isAdmin && (
          <DropdownMenuItem onClick={() => nav('/admin/settings')}>
            <Settings className="w-4 h-4 mr-2" /> Settings
          </DropdownMenuItem>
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
