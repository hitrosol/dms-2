import { Link, useLocation } from 'react-router-dom';
import { ChevronRight, Search, Bell, PanelLeftOpen } from 'lucide-react';
import { Button } from '@/ui/button';
import { useSidebarLayout } from './SidebarLayoutContext';

// Map URL segments to human labels for breadcrumb
const segmentLabels: Record<string, string> = {
  admin: 'Administration',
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
  doc: 'Dokumen',
  new: 'Baru',
  profile: 'Profil',
  auth: 'Auth',
  'change-password': 'Ubah Password',
};

function labelFor(seg: string): string {
  if (segmentLabels[seg]) return segmentLabels[seg];
  if (/^\d+$/.test(seg)) return `#${seg}`;
  return seg.charAt(0).toUpperCase() + seg.slice(1);
}

export function Topbar() {
  const loc = useLocation();
  const segments = loc.pathname.split('/').filter(Boolean);
  const { collapsed, toggleCollapsed } = useSidebarLayout();

  return (
    <header className="h-12 bg-card border-b border-border px-4 flex items-center justify-between shrink-0">
      <div className="flex items-center gap-2 min-w-0">
        {collapsed && (
          <Button
            variant="ghost"
            size="icon"
            onClick={toggleCollapsed}
            title="Buka sidebar"
            aria-label="Buka sidebar"
          >
            <PanelLeftOpen className="w-4 h-4" />
          </Button>
        )}
        <nav className="flex items-center gap-1.5 text-sm min-w-0" aria-label="Breadcrumb">
          {segments.length === 0 ? (
            <span className="text-muted-foreground">Beranda</span>
          ) : (
            segments.map((seg, idx) => {
              const isLast = idx === segments.length - 1;
              const href = '/' + segments.slice(0, idx + 1).join('/');
              return (
                <span key={idx} className="flex items-center gap-1.5">
                  {idx > 0 && <ChevronRight className="w-3.5 h-3.5 text-muted-foreground" />}
                  {isLast ? (
                    <span
                      aria-current="page"
                      className="text-foreground font-medium truncate"
                    >
                      {labelFor(seg)}
                    </span>
                  ) : (
                    <Link
                      to={href}
                      className="text-muted-foreground hover:text-foreground hover:underline truncate"
                    >
                      {labelFor(seg)}
                    </Link>
                  )}
                </span>
              );
            })
          )}
        </nav>
      </div>
      <div className="flex items-center gap-1 shrink-0">
        <Button variant="ghost" size="icon" disabled title="Search (placeholder)">
          <Search className="w-4 h-4" />
        </Button>
        <Button variant="ghost" size="icon" disabled title="Notifications (placeholder)">
          <Bell className="w-4 h-4" />
        </Button>
        <kbd className="text-xs text-muted-foreground border border-border rounded px-1.5 py-0.5 ml-1 font-mono">⌘K</kbd>
      </div>
    </header>
  );
}
