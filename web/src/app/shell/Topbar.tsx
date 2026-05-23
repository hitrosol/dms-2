import { useLocation } from 'react-router-dom';
import { ChevronRight, Search, Bell } from 'lucide-react';
import { AppSwitcherDropdown } from './AppSwitcherDropdown';
import { Button } from '@/ui/button';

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
  doc: 'Dokumen',
  new: 'Baru',
};

function labelFor(seg: string): string {
  if (segmentLabels[seg]) return segmentLabels[seg];
  if (/^\d+$/.test(seg)) return `#${seg}`;
  return seg.charAt(0).toUpperCase() + seg.slice(1);
}

export function Topbar() {
  const loc = useLocation();
  // Drop first segment if it matches an app slug (admin/sp3) — app already
  // shown by AppSwitcherDropdown; breadcrumb starts from sub-pages.
  const allSegments = loc.pathname.split('/').filter(Boolean);
  const isAppRoot = allSegments[0] === 'admin' || allSegments[0] === 'sp3';
  const segments = isAppRoot ? allSegments.slice(1) : allSegments;

  return (
    <header className="h-12 bg-card border-b border-border px-4 flex items-center justify-between shrink-0">
      <div className="flex items-center gap-3 min-w-0">
        <AppSwitcherDropdown />
        {segments.length > 0 && (
          <>
            <ChevronRight className="w-3.5 h-3.5 text-muted-foreground shrink-0" />
            <nav className="flex items-center gap-1.5 text-sm min-w-0" aria-label="Breadcrumb">
              {segments.map((seg, idx) => {
                const isLast = idx === segments.length - 1;
                return (
                  <span key={idx} className="flex items-center gap-1.5">
                    {idx > 0 && <ChevronRight className="w-3.5 h-3.5 text-muted-foreground" />}
                    <span
                      aria-current={isLast ? 'page' : undefined}
                      className={isLast ? 'text-foreground font-medium truncate' : 'text-muted-foreground truncate'}
                    >
                      {labelFor(seg)}
                    </span>
                  </span>
                );
              })}
            </nav>
          </>
        )}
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
