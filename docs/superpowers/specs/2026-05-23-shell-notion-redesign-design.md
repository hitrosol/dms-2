# Shell + Workspace UX Redesign (Notion-style) — Design Spec

**Date**: 2026-05-23
**Branch**: `SP3-shell-notion` (from `SP3`, after SP3-ui-polish merged)
**Scope**: Shell layout rework + SP3 workspace navigation. Document content area remains a placeholder (full editor is Plan 2).

## Motivation

Post-polish (2026-05-23), user requested:
1. Layout seperti Claude Code — user + settings di kiri bawah, app menu di top bar.
2. Workspace seperti Notion — sidebar dengan kategori "My / Shared / Favorites", workspace expandable ke tree dokumen, isi dokumen di kanan.

Current shell (after [[2026-05-23-ui-polish-design]]) sudah light theme + shadcn/ui, tapi sidebar adalah `/admin/*` menu flat. Workspace is accessed via `/sp3/workspaces` list page yang terpisah dari shell navigation. Notion-style berarti workspace IS the primary navigation, bukan side feature.

## Design Direction

**Notion-faithful sectioned sidebar.** 3 sections (MY / SHARED / FAVORITES) collapsible. Workspace itu sendiri expandable untuk tree dokumen. Top bar: app switcher dropdown + breadcrumb + quick actions placeholder. Bottom-left of sidebar: user avatar + popover menu.

Light theme + indigo accent + shadcn/ui — semua token + primitive dari polish branch dipertahankan. Tidak ada perubahan palette atau component library.

## Section 1 — Backend data model + endpoints

### New table

```sql
-- internal/modules/sp3/migrations/0002_workspace_favorite.up.sql
CREATE TABLE sp3_workspace_favorite (
  user_id      BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  workspace_id BIGINT NOT NULL REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  added_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (user_id, workspace_id)
);
CREATE INDEX idx_sp3_workspace_favorite_user ON sp3_workspace_favorite(user_id);
```

Down migration drops the table.

### New endpoints

| Method | Path | Body | Returns | Notes |
|---|---|---|---|---|
| `POST` | `/sp3/workspace/{id}/favorite` | — | `204` | Idempotent (no-op if already favorited) |
| `DELETE` | `/sp3/workspace/{id}/favorite` | — | `204` | Idempotent (no-op if not favorited) |

Authenticated users only (existing session middleware). No additional permission check — favorite is a personal preference and doesn't expose workspace data. Return 404 if workspace doesn't exist.

### Modified endpoints

`GET /sp3/workspace` — add `is_favorite` boolean per row. Compute via `LEFT JOIN sp3_workspace_favorite ON workspace_id = id AND user_id = current_user`.

**Not added to API**: `is_mine` / `is_shared`. Frontend derives these from `created_by == current_user.id`. Keeps API surface small.

### Auth context tweak

`GET /api/v1/menus/me` already returns menu tree. Add endpoint `GET /api/v1/auth/me` returning `{ id, username, full_name? }` — frontend AuthContext needs `user.id` to compute `is_mine`. Existing `AuthState.user` is `CurrentUser | null` — populate it via this new endpoint on app load.

Alternative: bake `user_id` into menus response. Decision: separate `/auth/me` endpoint cleaner; menus is for navigation, identity is its own concern.

## Section 2 — Frontend layout (3-zone shell)

### Structure

```
┌─────────────────────────────────────────────────────────────┐
│  Top Bar  (h-12, bg-card, border-b)                         │
│  [App ▾]  /  Workspace / Doc                [search][🔔][⌘K]│
├──────────┬──────────────────────────────────────────────────┤
│ Sidebar  │  Main content area                               │
│ (w-64,   │  (flex-1, bg-background, p-8 max-w-[1200px])    │
│  bg-card)│                                                  │
│          │                                                  │
│ ▾ MY     │  Document content / workspace home /             │
│   ▸ HR   │  empty state / placeholder editor                │
│   ▸ OP   │                                                  │
│          │                                                  │
│ ▾ SHARED │                                                  │
│   ▸ FN   │                                                  │
│          │                                                  │
│ ▾ ⭐ FAV │                                                  │
│   ▸ HR   │                                                  │
│          │                                                  │
│ + Workspace baru                                            │
│ ─────────────                                               │
│ [AD] admin ▾  ←  bottom-pinned                              │
└──────────┴──────────────────────────────────────────────────┘
```

### Components

- `web/src/app/shell/Layout.tsx` — root flex container
- `web/src/app/shell/Topbar.tsx` — modified: add `<AppSwitcherDropdown />`, keep breadcrumb, add quick action placeholders
- `web/src/app/shell/AppSwitcherDropdown.tsx` — NEW: replaces the old `AppSwitcher.tsx` (rail kiri sudah tidak ada). Renders shadcn DropdownMenu with apps from `useAuth().menus.filter(m => m.is_app)`.
- `web/src/app/shell/Sidebar.tsx` — modified: dispatch between `<Sp3Sidebar />` and `<AdminSidebar />` based on URL prefix.
- `web/src/app/shell/Sp3Sidebar.tsx` — NEW: SP3-specific sidebar with workspace sections + tree.
- `web/src/app/shell/AdminSidebar.tsx` — NEW: extract existing admin menu logic (basically what current Sidebar.tsx does).
- `web/src/app/shell/UserMenu.tsx` — NEW: bottom-left user popover.
- `web/src/app/shell/AppSwitcher.tsx` — **deleted**: rail kiri gone.

Layout removes `<AppSwitcher />` rail. New flex: `<div><Sidebar /><div flex-col><Topbar /><main /></div></div>` (sidebar full height, includes UserMenu at bottom).

### Sidebar widths

- SP3 sidebar: `w-64` (256px) — slightly wider than polish's `w-52` to accommodate nested document tree
- Admin sidebar: keep `w-52` (208px)

## Section 3 — Sp3Sidebar — workspace tree

### Section structure (state-driven)

```ts
type SectionKey = 'my' | 'shared' | 'favorites';
interface ExpandedState {
  sections: Record<SectionKey, boolean>;  // default all true
  workspaces: Set<number>;                 // workspace IDs currently expanded
}
```

State persisted to `localStorage` (key: `sp3-sidebar-state`), loaded on mount, saved on change (debounced 200ms).

### Categorization

```ts
function bucketize(workspaces: Workspace[], userId: number): {
  my: Workspace[];
  shared: Workspace[];
  favorites: Workspace[];
} {
  const my = workspaces.filter(w => w.created_by === userId);
  const shared = workspaces.filter(w => w.created_by !== userId);
  const favorites = workspaces.filter(w => w.is_favorite);
  return { my, shared, favorites };
}
```

A workspace can appear in BOTH `my` AND `favorites` (or `shared` AND `favorites`). Showing the same workspace twice is the Notion convention — Favorites is a shortcut view, not an exclusive bucket.

### Workspace row

```tsx
<div className="group flex items-center gap-1.5 px-3 py-1 hover:bg-muted/50">
  <button onClick={toggleExpand}>{expanded ? <ChevronDown /> : <ChevronRight />}</button>
  <Avatar initials={ws.name.slice(0,2)} bg="accent" />
  <Link to={`/sp3/workspaces/${ws.id}`} className="flex-1 truncate">{ws.name}</Link>
  <button className="opacity-0 group-hover:opacity-100" onClick={toggleFav}>
    <Star className={ws.is_favorite ? 'fill-warning text-warning' : 'text-muted-foreground'} />
  </button>
  <DropdownMenu>
    <DropdownMenuTrigger asChild>
      <button className="opacity-0 group-hover:opacity-100"><MoreHorizontal /></button>
    </DropdownMenuTrigger>
    <DropdownMenuContent>
      <DropdownMenuItem onClick={() => navigate(`/sp3/workspaces/${ws.id}/settings`)}>
        <Settings /> Settings
      </DropdownMenuItem>
      <DropdownMenuItem onClick={openRename}>
        <Edit /> Rename
      </DropdownMenuItem>
      <DropdownMenuSeparator />
      <DropdownMenuItem className="text-destructive" onClick={openConfirmDelete}>
        <Trash2 /> Hapus
      </DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</div>
```

Active workspace (matches `:id` URL param): background `bg-accent text-accent-foreground` + chevron auto-expanded.

### Document tree placeholder

When workspace is expanded:

```
[▾] HR  HRD Pusat
    📄 (italic, muted) Belum ada dokumen
    + Dokumen Baru     ← disabled, tooltip "Tersedia di Plan 2"
```

Will be replaced by real document tree in Plan 2. Component name: `WorkspaceDocTree.tsx` — receives `workspaceId`, currently renders 2 hardcoded rows. Future Plan 2 swaps the data source.

### Sections collapse

Each section header is clickable:

```
[▾] MY WORKSPACES         ← click toggles section
    (workspace rows...)
[▸] SHARED WITH ME        ← collapsed, body hidden
[▾] ⭐ FAVORITES
    (workspace rows...)
```

### "+ Workspace baru" CTA

Below the last section, before the section separator. Outline button, navigates to `/sp3/workspaces/new`.

## Section 4 — Topbar redesign

### Layout

```
[h-12, bg-card, border-b border-border, px-5, flex items-center justify-between]

LEFT GROUP (flex gap-3 items-center):
  <AppSwitcherDropdown>
    Trigger: <button className="flex items-center gap-1.5 hover:bg-muted px-2 py-1 rounded-md">
      <AppIcon /> <AppName> <ChevronDown className="w-3.5 h-3.5" />
    </button>
    Content: shadcn DropdownMenu with apps from useAuth().menus
  
  <Breadcrumb>
    (segments from URL, ChevronRight separators)
    Aria-current="page" on last segment
  </Breadcrumb>

RIGHT GROUP (flex gap-2 items-center):
  <Button variant=ghost size=icon disabled title="Search (placeholder)"><Search /></Button>
  <Button variant=ghost size=icon disabled title="Notifications (placeholder)"><Bell /></Button>
  <kbd className="text-xs text-muted-foreground border rounded px-1.5 py-0.5">⌘K</kbd>
```

### AppSwitcherDropdown

```tsx
<DropdownMenu>
  <DropdownMenuTrigger asChild>
    <button>...</button>
  </DropdownMenuTrigger>
  <DropdownMenuContent align="start" className="w-56">
    {apps.map(app => (
      <DropdownMenuItem onClick={() => navigate(firstLeaf(app))}>
        <Icon /> {app.label}
        {currentApp === app && <Check className="ml-auto" />}
      </DropdownMenuItem>
    ))}
  </DropdownMenuContent>
</DropdownMenu>
```

## Section 5 — UserMenu (bottom-left)

```tsx
// web/src/app/shell/UserMenu.tsx
<DropdownMenu>
  <DropdownMenuTrigger asChild>
    <button className="w-full flex items-center gap-2 px-3 py-2 hover:bg-muted/50 border-t border-border">
      <Avatar className="w-7 h-7">{initials(user.username)}</Avatar>
      <span className="flex-1 truncate text-sm font-medium">{user.username}</span>
      <ChevronUp className="w-4 h-4 text-muted-foreground" />
    </button>
  </DropdownMenuTrigger>
  <DropdownMenuContent side="top" align="start" className="w-56">
    <DropdownMenuItem disabled><User /> Profil</DropdownMenuItem>
    <DropdownMenuItem onClick={() => nav('/auth/change-password')}>
      <KeyRound /> Ubah Password
    </DropdownMenuItem>
    {isAdmin && (
      <DropdownMenuItem onClick={() => nav('/admin/settings')}>
        <Settings /> Settings
      </DropdownMenuItem>
    )}
    <DropdownMenuSeparator />
    <DropdownMenuItem onClick={logout} className="text-destructive">
      <LogOut /> Logout
    </DropdownMenuItem>
  </DropdownMenuContent>
</DropdownMenu>
```

`isAdmin` derived from `useAuth().menus.some(m => m.code === 'core' && m.is_app)`.

## Section 6 — Routing changes + new pages

### URL structure

| URL | Sidebar state | Main content |
|---|---|---|
| `/` | n/a | Redirect to `/sp3` (default landing) |
| `/sp3` | sections visible, no workspace highlighted | `<WorkspaceLanding />` — "Pilih workspace di sidebar" empty state |
| `/sp3/workspaces/new` | sections visible, no workspace highlighted | Existing `<WorkspaceNew />` form |
| `/sp3/workspaces/:id` | section + workspace auto-expanded | `<WorkspaceHome />` — empty state "Belum ada dokumen" (Plan 1) / document grid (Plan 2) |
| `/sp3/workspaces/:id/doc/:docId` | workspace + doc highlighted | Placeholder editor (Plan 2 swaps in TipTap) |
| `/sp3/workspaces/:id/settings` | workspace highlighted | `<WorkspaceSettings />` — Tabs: Members / Teams / General |
| `/admin/*` | Admin sidebar (existing menu) | Existing admin pages (Users, Partner, etc) |

### Page files

- `web/src/modules/sp3/workspaces/Landing.tsx` — NEW: `/sp3` empty state
- `web/src/modules/sp3/workspaces/Home.tsx` — NEW: workspace home, replaces old `Detail.tsx`'s Overview tab
- `web/src/modules/sp3/workspaces/Settings.tsx` — NEW: extracts Members+Teams+General tabs from old `Detail.tsx`
- `web/src/modules/sp3/workspaces/DocumentPlaceholder.tsx` — NEW: `/sp3/workspaces/:id/doc/:docId` placeholder until Plan 2
- `web/src/modules/sp3/workspaces/Detail.tsx` — **deleted**: routing replaces it
- `web/src/modules/sp3/workspaces/List.tsx` — **deleted**: sidebar replaces it
- `web/src/modules/sp3/index.tsx` — modified: new route structure
- `web/src/modules/sp3/workspaces/MemberPanel.tsx` — retained, mounted in `Settings.tsx`
- `web/src/modules/sp3/workspaces/TeamPanel.tsx` — retained, mounted in `Settings.tsx`

### WorkspaceSettings tabs

```tsx
<Tabs value={tab} onValueChange={setTab}>
  <TabsList>
    <TabsTrigger value="members">Members & Roles</TabsTrigger>
    <TabsTrigger value="teams">Teams</TabsTrigger>
    <TabsTrigger value="general">General</TabsTrigger>
  </TabsList>
  <TabsContent value="members"><MemberPanel workspaceId={wsId} /></TabsContent>
  <TabsContent value="teams"><TeamPanel workspaceId={wsId} /></TabsContent>
  <TabsContent value="general"><WorkspaceGeneralForm workspace={ws} /></TabsContent>
</Tabs>
```

`WorkspaceGeneralForm` — placeholder for editable name, slug (read-only), description, numbering_pattern. Saves via `PATCH /sp3/workspace/:id`. Implementation: lift fields from the existing Form.tsx but as edit mode.

## Section 7 — UI state + persistence

```ts
// web/src/modules/sp3/state/sidebarState.ts
const STORAGE_KEY = 'sp3-sidebar-state-v1';

interface PersistedState {
  sections: { my: boolean; shared: boolean; favorites: boolean };
  expandedWorkspaceIds: number[];
}

const DEFAULT: PersistedState = {
  sections: { my: true, shared: true, favorites: true },
  expandedWorkspaceIds: [],
};

export function loadSidebarState(): PersistedState {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return DEFAULT;
    return { ...DEFAULT, ...JSON.parse(raw) };
  } catch { return DEFAULT; }
}

export function saveSidebarState(state: PersistedState) {
  try { localStorage.setItem(STORAGE_KEY, JSON.stringify(state)); } catch {}
}
```

Used by `<Sp3Sidebar />` via `useState` + `useEffect` (debounced save). When URL changes to `/sp3/workspaces/:id`, auto-expand that workspace (set membership in `expandedWorkspaceIds`).

## Section 8 — Backend changes (consolidated)

### Files modified

```
internal/modules/sp3/migrations/0002_workspace_favorite.up.sql       (NEW)
internal/modules/sp3/migrations/0002_workspace_favorite.down.sql     (NEW)
internal/modules/sp3/workspace/repository.go                          (add Favorite/Unfavorite methods + tweak list query)
internal/modules/sp3/workspace/service.go                             (add Favorite/Unfavorite methods)
internal/modules/sp3/workspace/handler.go                             (add 2 endpoints + IsFavorite field in response)
internal/modules/sp3/workspace/model.go                               (add IsFavorite bool to Workspace struct with json:"is_favorite")
internal/modules/core/auth/handler.go                                 (add GET /auth/me endpoint)
internal/modules/core/auth/service.go                                 (no change; uses existing GetByID via session)
# Note: no permission catalog change — favorite endpoint open to any authenticated user (see Section 1).
```

### Permission

No new permission added. Favorite is a personal preference, doesn't expose workspace data. Endpoint just verifies the user is authenticated (existing session middleware) and that the workspace exists, then upserts/deletes the (user_id, workspace_id) row.

### Response shape

Extend existing `Workspace` struct (in `internal/modules/sp3/workspace/model.go`) with one field:

```go
type Workspace struct {
  // ...existing fields...
  IsFavorite bool `json:"is_favorite"`  // NEW — populated via LEFT JOIN per request
}
```

The repository's `List` query does `LEFT JOIN sp3_workspace_favorite f ON f.workspace_id = w.id AND f.user_id = $current_user_id`, projecting `f.user_id IS NOT NULL AS is_favorite`. Single-row fetches (`Get`) similarly join. The field is request-scoped (depends on caller's identity) so it cannot be cached.

## Section 9 — Non-goals & acceptance

### Non-goals (eksplisit BUKAN scope)

- ❌ Document CRUD / TipTap editor — Plan 2 territory
- ❌ Real search (Search icon is placeholder)
- ❌ Real notifications (Bell icon is placeholder)
- ❌ Command palette (`⌘K`) — hint only, no implementation
- ❌ Drag-drop reorder workspace/document
- ❌ Multiple workspace tabs / split view / multi-pane
- ❌ Mobile responsive — desktop only (≥1024px)
- ❌ Dark mode toggle
- ❌ Profil page (link in user menu is disabled)
- ❌ Rename workspace via inline edit — keep the existing form-based update via `<WorkspaceGeneralForm />` in settings
- ❌ Server-side compute of is_mine / is_shared — frontend derives from `created_by == user.id`

### Acceptance criteria

1. Shell has 3 zones: top bar (h-12), sidebar (w-64 SP3 / w-52 admin), main area.
2. SP3 sidebar shows 3 sections (MY / SHARED / FAVORITES) with persistent expand state in localStorage.
3. Workspace row hover reveals ⭐ favorite toggle and ⋯ menu (Settings/Rename/Hapus).
4. Click ⭐ → optimistic update + `POST/DELETE /sp3/workspace/:id/favorite`; workspace appears/disappears from FAVORITES section.
5. Click workspace name → navigate to `/sp3/workspaces/:id` (workspace home/empty state).
6. Click chevron → toggle expand (independent of click; doesn't navigate). Expanded state persisted.
7. Expanded workspace shows placeholder doc tree: 1 muted "Belum ada dokumen" row + 1 disabled "+ Dokumen Baru" row.
8. `/sp3/workspaces/:id/settings` page works: Members / Teams / General tabs render existing MemberPanel + TeamPanel + new WorkspaceGeneralForm.
9. Top bar app switcher dropdown swaps sidebar content between SP3 and Admin modes.
10. Bottom user menu popover (Profil disabled / Ubah Password / Settings if admin / Logout).
11. `/auth/me` endpoint returns `{ id, username }`; AuthContext populates `user.id` on app load.
12. Backend migration runs cleanly: `sp3_workspace_favorite` table created.
13. Existing E2E test (`sp3-workspace.spec.ts`) updated to new URL/selectors and PASSES.
14. typecheck + build PASS.

## Section 10 — Migration plan

Commits (suggested ordering for implementation plan):

### Backend (3 commits)

1. `feat(sp3): migration 0002 — sp3_workspace_favorite table`
2. `feat(sp3/workspace): favorite endpoints + is_favorite in list response`
3. `feat(core/auth): GET /auth/me returns current user identity`

### Frontend shell (4 commits)

4. `refactor(web/shell): remove AppSwitcher rail, restructure Layout 2-zone`
5. `feat(web/shell): AppSwitcherDropdown in Topbar + quick action placeholders`
6. `feat(web/shell): UserMenu bottom-left popover`
7. `feat(web/shell): Sidebar dispatches Sp3Sidebar vs AdminSidebar by URL`

### SP3 sidebar (2 commits)

8. `feat(web/sp3): Sp3Sidebar with sectioned workspace tree + favorite + actions`
9. `feat(web/sp3): WorkspaceDocTree placeholder (Plan 2 hook)`

### Workspace routing + pages (3 commits)

10. `refactor(web/sp3): split Detail.tsx into Landing/Home/Settings + new routes`
11. `feat(web/sp3): WorkspaceGeneralForm for settings General tab`
12. `feat(web/sp3): AuthContext fetches /auth/me on load + exposes user.id`

### Finishing (2 commits)

13. `test(sp3): update E2E for new routing (settings sub-page, sidebar-driven nav)`
14. `chore(web): remove deprecated List.tsx, AppSwitcher.tsx, Detail.tsx`

Final: smoke test full flow, merge ke SP3 (NOT to main — see [[feedback-sp3-branch-workflow]]).

## Decisions locked

- **Sidebar sections derived client-side** from `created_by == user.id` + `is_favorite` field. No backend categorization endpoint.
- **A workspace can appear in multiple sections** (e.g., a "My" workspace can also show in Favorites). Notion-faithful behavior.
- **Sidebar mode switches by URL prefix** — `/admin/*` → AdminSidebar, `/sp3/*` (and `/`) → Sp3Sidebar. AdminSidebar = existing menu logic; Sp3Sidebar = new workspace tree.
- **Settings access via ⋯ menu** in sidebar workspace row → `/sp3/workspaces/:id/settings` sub-page. Not a modal.
- **Favorite endpoint open to all authenticated users** (no permission check) — personal preference, no data exposure.
- **Document tree is placeholder in Plan 1**, will populate from real data in Plan 2.
- **No server-side is_mine/is_shared** — frontend computes from `created_by`.
