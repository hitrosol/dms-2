import { useEffect, useRef, useState } from 'react';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { ChevronRight, Search, Bell, PanelLeftOpen } from 'lucide-react';
import { Button } from '@/ui/button';
import { Input } from '@/ui/input';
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

function TopbarSearch() {
  const nav = useNavigate();
  const loc = useLocation();
  const [params] = useSearchParams();
  // Keep the topbar input in sync with the URL when landing on /sp3/search?q=…
  const initial = loc.pathname === '/sp3/search' ? (params.get('q') ?? '') : '';
  const [q, setQ] = useState(initial);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (loc.pathname === '/sp3/search') {
      setQ(params.get('q') ?? '');
    }
  }, [loc.pathname, params]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        inputRef.current?.focus();
        inputRef.current?.select();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  const submit = (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    const term = q.trim();
    if (term.length < 2) return;
    nav(`/sp3/search?q=${encodeURIComponent(term)}`);
  };

  return (
    <form onSubmit={submit} className="relative">
      <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground pointer-events-none" />
      <Input
        ref={inputRef}
        type="search"
        value={q}
        onChange={(e) => setQ(e.target.value)}
        placeholder="Cari semua dokumen…"
        className="h-8 pl-8 pr-12 w-56 md:w-72 text-sm"
        aria-label="Cari dokumen"
      />
      <kbd className="absolute right-2 top-1/2 -translate-y-1/2 text-[10px] text-muted-foreground border border-border rounded px-1 py-0.5 font-mono pointer-events-none">
        ⌘K
      </kbd>
    </form>
  );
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
        <TopbarSearch />
        <Button variant="ghost" size="icon" disabled title="Notifications (placeholder)">
          <Bell className="w-4 h-4" />
        </Button>
      </div>
    </header>
  );
}
