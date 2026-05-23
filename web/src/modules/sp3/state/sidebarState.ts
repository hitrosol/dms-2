const STORAGE_KEY = 'sp3-sidebar-state-v1';

export interface PersistedSidebarState {
  sections: { my: boolean; shared: boolean; favorites: boolean };
  expandedWorkspaceIds: number[];
}

const DEFAULT: PersistedSidebarState = {
  sections: { my: true, shared: true, favorites: true },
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
