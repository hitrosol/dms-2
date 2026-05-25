import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react';

const STORAGE_KEY = 'sp3-shell-sidebar-v1';

export const SIDEBAR_MIN = 200;
export const SIDEBAR_MAX = 480;
export const SIDEBAR_DEFAULT = 256;
// Below this viewport the sidebar collapses automatically; user can still
// re-open it via the topbar hamburger.
export const COLLAPSE_BREAKPOINT = 768;

interface Persisted {
  width: number;
  collapsed: boolean;
}

function loadPersisted(): Persisted {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return { width: SIDEBAR_DEFAULT, collapsed: false };
    const parsed = JSON.parse(raw) as Partial<Persisted>;
    return {
      width: clamp(parsed.width ?? SIDEBAR_DEFAULT, SIDEBAR_MIN, SIDEBAR_MAX),
      collapsed: !!parsed.collapsed,
    };
  } catch {
    return { width: SIDEBAR_DEFAULT, collapsed: false };
  }
}

function clamp(n: number, lo: number, hi: number) {
  return Math.max(lo, Math.min(hi, n));
}

interface Ctx {
  width: number;
  setWidth: (n: number) => void;
  collapsed: boolean;
  setCollapsed: (b: boolean) => void;
  toggleCollapsed: () => void;
}

const SidebarLayoutContext = createContext<Ctx | null>(null);

export function SidebarLayoutProvider({ children }: { children: ReactNode }) {
  const [persisted, setPersisted] = useState<Persisted>(() => loadPersisted());

  // Auto-collapse on narrow viewport. We only *force* collapse when the
  // viewport is narrow; on wide viewport we leave the user's choice alone so
  // that manual collapse (toggle button) persists.
  useEffect(() => {
    const onResize = () => {
      const narrow = window.innerWidth < COLLAPSE_BREAKPOINT;
      if (narrow) {
        setPersisted((p) => (p.collapsed ? p : { ...p, collapsed: true }));
      }
    };
    onResize();
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);

  useEffect(() => {
    const t = setTimeout(() => {
      try { localStorage.setItem(STORAGE_KEY, JSON.stringify(persisted)); } catch { /* ignore */ }
    }, 150);
    return () => clearTimeout(t);
  }, [persisted]);

  const setWidth = useCallback((n: number) => {
    setPersisted((p) => ({ ...p, width: clamp(n, SIDEBAR_MIN, SIDEBAR_MAX) }));
  }, []);
  const setCollapsed = useCallback((b: boolean) => {
    setPersisted((p) => ({ ...p, collapsed: b }));
  }, []);
  const toggleCollapsed = useCallback(() => {
    setPersisted((p) => ({ ...p, collapsed: !p.collapsed }));
  }, []);

  return (
    <SidebarLayoutContext.Provider
      value={{ width: persisted.width, setWidth, collapsed: persisted.collapsed, setCollapsed, toggleCollapsed }}
    >
      {children}
    </SidebarLayoutContext.Provider>
  );
}

export function useSidebarLayout(): Ctx {
  const v = useContext(SidebarLayoutContext);
  if (!v) throw new Error('useSidebarLayout must be used inside SidebarLayoutProvider');
  return v;
}
