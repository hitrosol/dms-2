import { useState } from 'react';
import { useLocation } from 'react-router-dom';
import { ChevronRight, LogOut } from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/ui/dropdown-menu';

// Map URL segments to human labels for breadcrumb
const segmentLabels: Record<string, string> = {
  admin: 'Admin',
  sp3: 'Panduan Perusahaan',
  users: 'Users',
  user: 'User',
  partner: 'Partner',
  workspaces: 'Workspace',
  groups: 'Groups',
  permissions: 'Permissions',
  modules: 'Modules',
  settings: 'Settings',
  audit: 'Audit',
  sessions: 'Sessions',
  new: 'Baru',
};

function labelFor(seg: string): string {
  if (segmentLabels[seg]) return segmentLabels[seg];
  // numeric id segment — show as #id
  if (/^\d+$/.test(seg)) return `#${seg}`;
  return seg.charAt(0).toUpperCase() + seg.slice(1);
}

export function Topbar() {
  const { user, logout } = useAuth();
  const loc = useLocation();
  const [open, setOpen] = useState(false);

  const segments = loc.pathname.split('/').filter(Boolean);

  return (
    <header className="h-12 bg-card border-b border-border px-5 flex items-center justify-between shrink-0">
      <nav className="flex items-center gap-1.5 text-sm" aria-label="Breadcrumb">
        {segments.map((seg, idx) => {
          const isLast = idx === segments.length - 1;
          return (
            <span key={idx} className="flex items-center gap-1.5">
              {idx > 0 && <ChevronRight className="w-3.5 h-3.5 text-muted-foreground" />}
              <span
                aria-current={isLast ? 'page' : undefined}
                className={
                  isLast
                    ? 'text-foreground font-medium'
                    : 'text-muted-foreground'
                }
              >
                {labelFor(seg)}
              </span>
            </span>
          );
        })}
      </nav>
      <DropdownMenu open={open} onOpenChange={setOpen}>
        <DropdownMenuTrigger asChild>
          <button className="flex items-center gap-2 text-sm hover:bg-muted px-2 py-1 rounded-md transition-colors">
            <div className="w-7 h-7 rounded-full bg-primary text-primary-foreground flex items-center justify-center text-xs font-semibold">
              {(user?.username ?? '?').slice(0, 2).toUpperCase()}
            </div>
            <span className="text-foreground">{user?.username ?? 'Guest'}</span>
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-48">
          <DropdownMenuItem onClick={() => logout()}>
            <LogOut className="w-4 h-4 mr-2" /> Logout
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </header>
  );
}
