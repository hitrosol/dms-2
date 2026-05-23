// Storage key bumped to v2 when sidebar sections changed from
// {my, shared, favorites} → {favorites, workspace, shared, private}.
// Old v1 entries are ignored (no migration; defaults all-expanded).
const STORAGE_KEY = 'sp3-sidebar-state-v2';

export interface PersistedSidebarState {
  sections: {
    favorites: boolean;
    workspace: boolean;
    shared: boolean;
    private: boolean;
  };
  expandedWorkspaceIds: number[];
}

const DEFAULT: PersistedSidebarState = {
  sections: { favorites: true, workspace: true, shared: true, private: true },
  expandedWorkspaceIds: [],
};

export function loadSidebarState(): PersistedSidebarState {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return DEFAULT;
    const parsed = JSON.parse(raw) as Partial<PersistedSidebarState>;
    return {
      sections: { ...DEFAULT.sections, ...(parsed.sections ?? {}) },
      expandedWorkspaceIds: parsed.expandedWorkspaceIds ?? [],
    };
  } catch {
    return DEFAULT;
  }
}

export function saveSidebarState(state: PersistedSidebarState) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
  } catch {
    // localStorage unavailable; non-fatal
  }
}
