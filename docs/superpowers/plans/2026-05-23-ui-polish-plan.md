# UI Polish (Platform-Wide) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Migrasi UI DMS-2 dari dark theme ad-hoc ke Modern SaaS light theme dengan indigo accent + shadcn/ui primitives, plus tutup 2 gap fungsional (user create form, user picker).

**Architecture:** Foundation-first (CSS variables tokens + shadcn primitives + custom wrappers) → page-by-page refactor → fill functional gaps. Single branch `SP3-ui-polish`, layer-by-layer commits.

**Tech Stack:** React 18 + Vite + TypeScript + Tailwind CSS 3 + shadcn/ui (Radix-based) + react-query + react-hook-form + lucide-react + sonner.

**Spec:** `docs/superpowers/specs/2026-05-23-ui-polish-design.md`

**Branch:** `SP3-ui-polish` (already active, branched from `SP3` — see [[feedback-sp3-branch-workflow]])

---

## Working environment

Sebelum mulai tiap task, pastikan jalankan dari working dir `D:/DMS-2`. PowerShell.

Saat task butuh server hidup:
- Postgres: `docker compose up -d postgres` (sekali per session)
- Backend: `$env:DATABASE_URL='postgres://dms:dms@localhost:5432/dms?sslmode=disable'; $env:PORT='8080'; $env:ENV='development'; $env:SESSION_COOKIE_SECURE='false'; $env:SESSION_IDLE_TIMEOUT_MIN='30'; $env:SESSION_ABSOLUTE_TIMEOUT_MIN='720'; go run ./cmd/server` (jalankan run_in_background)
- Vite dev: `cd web; npm run dev` (jalankan run_in_background)

Smoke test browser di `http://localhost:5173`. Admin: `admin` / `changeme123`. Kalau login 401, jalankan `$env:DATABASE_URL='postgres://dms:dms@localhost:5432/dms?sslmode=disable'; go run ./cmd/reset-admin`.

---

## File Structure Plan

### New files

```
web/components.json                          # shadcn config (created by shadcn CLI)
web/src/lib/utils.ts                         # cn() helper for class merge
web/src/ui/                                  # shadcn primitives (generated)
  button.tsx, input.tsx, label.tsx, textarea.tsx,
  card.tsx, separator.tsx, badge.tsx, avatar.tsx, alert.tsx,
  tabs.tsx, table.tsx, skeleton.tsx,
  dialog.tsx, dropdown-menu.tsx, select.tsx, popover.tsx, command.tsx,
  sonner.tsx, checkbox.tsx, switch.tsx
web/src/components/                          # custom wrappers
  PageHeader.tsx
  PageContainer.tsx
  EmptyState.tsx
  DataTable.tsx
  ErrorBoundary.tsx
  UserPicker.tsx
  ConfirmDialog.tsx
  StatusBadge.tsx
  RoleBadge.tsx
web/src/modules/core/users/CreateUserDialog.tsx  # L3a
```

### Modified files

```
Foundation:
  web/tailwind.config.js              # token mapping + animate plugin
  web/postcss.config.js               # may exist; verify in Task 1
  web/src/index.css                   # CSS variables + Tailwind base layers + fonts
  web/index.html                      # font preload
  web/package.json                    # new deps (auto from shadcn)
  web/tsconfig.json                   # path alias "@/*"
  web/tsconfig.node.json              # path alias for vite.config
  web/vite.config.ts                  # path alias resolve

Shell:
  web/src/app/shell/Layout.tsx
  web/src/app/shell/AppSwitcher.tsx
  web/src/app/shell/Sidebar.tsx
  web/src/app/shell/Topbar.tsx
  web/src/main.tsx                    # mount <Toaster />

Auth:
  web/src/app/auth/LoginPage.tsx
  web/src/app/auth/ChangePasswordPage.tsx

Core:
  web/src/modules/core/index.tsx      # mount CreateUserDialog route or modal trigger
  web/src/modules/core/users/UsersListPage.tsx
  web/src/modules/core/users/api.ts   # fix field name `partner_id` (not `person_id`)
  web/src/modules/core/partners/List.tsx
  web/src/modules/core/partners/Detail.tsx
  web/src/modules/core/partners/Form.tsx
  web/src/modules/core/partners/RolePanel.tsx

SP3:
  web/src/modules/sp3/workspaces/List.tsx
  web/src/modules/sp3/workspaces/Form.tsx
  web/src/modules/sp3/workspaces/Detail.tsx
  web/src/modules/sp3/workspaces/MemberPanel.tsx   # L3b: UserPicker
  web/src/modules/sp3/workspaces/TeamPanel.tsx     # L3b: UserPicker

Backend (1-line bugfix that unblocks frontend):
  internal/modules/core/user/model.go  # add json tags to CreateInput
```

### Decision: stone + indigo + shadcn CSS variables

Tailwind native palettes `stone-*` (neutral) dan `indigo-*` (brand) **mengandung warna persis** yang ada di spec — `#fafaf9 = stone-50`, `#e7e5e4 = stone-200`, `#6366f1 = indigo-500`, dll. Jadi kita TIDAK extend palette; kita pakai pendekatan shadcn standar:

1. CSS variables HSL di `index.css :root` (semantic names — `--background`, `--primary`, `--muted-foreground`, dll)
2. `tailwind.config.js` map variables ke utility classes via `hsl(var(--name))`
3. Component pakai semantic utility: `bg-background`, `text-foreground`, `bg-primary text-primary-foreground`, `bg-muted text-muted-foreground`, `border-border`

Keuntungan: bisa swap palette di satu tempat (CSS vars) tanpa cari-replace utility classes di semua page.

---

## Task 1: Tailwind tokens + fonts setup

**Files:**
- Modify: `web/tailwind.config.js`
- Modify: `web/src/index.css`
- Modify: `web/index.html`
- Modify: `web/postcss.config.js` (if missing, create — verify)
- Modify: `web/package.json` (add `tailwindcss-animate`)

- [ ] **Step 1: Verify postcss.config.js exists**

Run: `ls web/postcss.config.js`

If missing, create:

```js
// web/postcss.config.js
export default {
  plugins: {
    tailwindcss: {},
    autoprefixer: {},
  },
};
```

- [ ] **Step 2: Install tailwindcss-animate (needed by shadcn dialog/popover animations)**

Run: `cd web; npm install -D tailwindcss-animate`

Expected: `package.json` devDependencies gets `tailwindcss-animate`.

- [ ] **Step 3: Overwrite `web/tailwind.config.js` with shadcn-compatible token mapping**

```js
/** @type {import('tailwindcss').Config} */
export default {
  darkMode: ['class'],
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    container: {
      center: true,
      padding: '2rem',
      screens: { '2xl': '1280px' },
    },
    extend: {
      colors: {
        border: 'hsl(var(--border))',
        input: 'hsl(var(--input))',
        ring: 'hsl(var(--ring))',
        background: 'hsl(var(--background))',
        foreground: 'hsl(var(--foreground))',
        primary: {
          DEFAULT: 'hsl(var(--primary))',
          foreground: 'hsl(var(--primary-foreground))',
        },
        secondary: {
          DEFAULT: 'hsl(var(--secondary))',
          foreground: 'hsl(var(--secondary-foreground))',
        },
        destructive: {
          DEFAULT: 'hsl(var(--destructive))',
          foreground: 'hsl(var(--destructive-foreground))',
        },
        muted: {
          DEFAULT: 'hsl(var(--muted))',
          foreground: 'hsl(var(--muted-foreground))',
        },
        accent: {
          DEFAULT: 'hsl(var(--accent))',
          foreground: 'hsl(var(--accent-foreground))',
        },
        popover: {
          DEFAULT: 'hsl(var(--popover))',
          foreground: 'hsl(var(--popover-foreground))',
        },
        card: {
          DEFAULT: 'hsl(var(--card))',
          foreground: 'hsl(var(--card-foreground))',
        },
        success: {
          DEFAULT: 'hsl(var(--success))',
          foreground: 'hsl(var(--success-foreground))',
        },
        warning: {
          DEFAULT: 'hsl(var(--warning))',
          foreground: 'hsl(var(--warning-foreground))',
        },
        info: {
          DEFAULT: 'hsl(var(--info))',
          foreground: 'hsl(var(--info-foreground))',
        },
      },
      borderRadius: {
        lg: 'var(--radius)',
        md: 'calc(var(--radius) - 2px)',
        sm: 'calc(var(--radius) - 4px)',
      },
      fontFamily: {
        sans: ['Inter', 'ui-sans-serif', 'system-ui', 'sans-serif'],
        mono: ['"JetBrains Mono"', 'ui-monospace', 'monospace'],
      },
      boxShadow: {
        'sm-soft': '0 1px 3px rgba(0, 0, 0, 0.04)',
        'md-soft': '0 4px 12px rgba(0, 0, 0, 0.06)',
        'lg-soft': '0 12px 32px rgba(0, 0, 0, 0.10)',
      },
      keyframes: {
        'accordion-down': {
          from: { height: '0' },
          to: { height: 'var(--radix-accordion-content-height)' },
        },
        'accordion-up': {
          from: { height: 'var(--radix-accordion-content-height)' },
          to: { height: '0' },
        },
      },
      animation: {
        'accordion-down': 'accordion-down 0.2s ease-out',
        'accordion-up': 'accordion-up 0.2s ease-out',
      },
    },
  },
  plugins: [require('tailwindcss-animate')],
};
```

- [ ] **Step 4: Overwrite `web/src/index.css` with CSS variables + Tailwind layers**

```css
@import url('https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700&family=JetBrains+Mono:wght@400;500&display=swap');

@tailwind base;
@tailwind components;
@tailwind utilities;

@layer base {
  :root {
    --background: 60 9% 98%;          /* stone-50  #fafaf9 */
    --foreground: 24 10% 10%;         /* stone-900 #1c1917 */
    --card: 0 0% 100%;                /* white */
    --card-foreground: 24 10% 10%;
    --popover: 0 0% 100%;
    --popover-foreground: 24 10% 10%;
    --primary: 239 84% 67%;           /* indigo-500 #6366f1 */
    --primary-foreground: 0 0% 100%;
    --secondary: 60 5% 96%;           /* stone-100 #f5f5f4 */
    --secondary-foreground: 24 10% 10%;
    --muted: 60 5% 96%;
    --muted-foreground: 25 5% 45%;    /* stone-500 #78716c */
    --accent: 226 100% 96%;           /* indigo-50 #eef2ff */
    --accent-foreground: 244 56% 42%; /* indigo-800 #3730a3 */
    --destructive: 0 84% 60%;         /* red-500 #ef4444 */
    --destructive-foreground: 0 0% 100%;
    --border: 20 6% 90%;              /* stone-200 #e7e5e4 */
    --input: 20 6% 90%;
    --ring: 239 84% 67%;              /* indigo-500 — focus ring */
    --success: 160 84% 39%;           /* emerald-500 #10b981 */
    --success-foreground: 0 0% 100%;
    --warning: 38 92% 50%;            /* amber-500 #f59e0b */
    --warning-foreground: 0 0% 100%;
    --info: 199 89% 48%;              /* sky-500 #0ea5e9 */
    --info-foreground: 0 0% 100%;
    --radius: 0.75rem;                /* 12px = rounded-xl for cards */
    color-scheme: light;
  }

  * {
    @apply border-border;
  }
  html, body {
    margin: 0;
    padding: 0;
    @apply bg-background text-foreground antialiased;
    font-family: 'Inter', ui-sans-serif, system-ui, sans-serif;
  }
}
```

- [ ] **Step 5: Add font preload in `web/index.html`**

Read current `web/index.html` first:

Run: `cat web/index.html`

Then in `<head>` (before any existing `<link>` or `<script>`), add these lines after the `<meta charset>`:

```html
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
```

(Font URL itself is imported by index.css — these preconnect hints just speed the handshake.)

- [ ] **Step 6: Verify build still works**

Start vite dev (run_in_background) and check no error in `tail` output:

```powershell
cd web; npm run dev
```

Expected: "ready in Xms" line appears in output. No error about missing `tailwindcss-animate`.

If vite already running from earlier session, restart: stop the existing background and start fresh.

- [ ] **Step 7: Add typecheck script to `web/package.json`**

Edit `web/package.json` — in `scripts` section, add line:

```json
"typecheck": "tsc --noEmit"
```

Final scripts block:
```json
"scripts": {
  "dev": "vite",
  "build": "tsc && vite build",
  "preview": "vite preview",
  "test:e2e": "playwright test",
  "typecheck": "tsc --noEmit"
}
```

- [ ] **Step 8: Run typecheck to baseline**

Run: `cd web; npm run typecheck`

Expected: 0 errors (project is clean before our changes). If non-zero errors exist they pre-existed — note them in commit message but don't fix here.

- [ ] **Step 9: Commit**

```powershell
git add web/tailwind.config.js web/src/index.css web/index.html web/package.json web/package-lock.json web/postcss.config.js
git commit -m "chore(web): tailwind tokens via shadcn CSS variables + Inter/JetBrains fonts"
```

---

## Task 2: Install shadcn/ui CLI + path aliases + generate primitives

**Files:**
- Create: `web/components.json`
- Create: `web/src/lib/utils.ts`
- Create: `web/src/ui/*.tsx` (19 files)
- Modify: `web/tsconfig.json`
- Modify: `web/tsconfig.node.json`
- Modify: `web/vite.config.ts`

- [ ] **Step 1: Add path alias `@/*` to TypeScript config**

Edit `web/tsconfig.json` — add `baseUrl` and `paths` inside `compilerOptions`:

```json
{
  "compilerOptions": {
    "target": "ES2020",
    "useDefineForClassFields": true,
    "lib": ["ES2020", "DOM", "DOM.Iterable"],
    "module": "ESNext",
    "skipLibCheck": true,
    "esModuleInterop": true,
    "moduleResolution": "bundler",
    "allowImportingTsExtensions": true,
    "resolveJsonModule": true,
    "isolatedModules": true,
    "noEmit": true,
    "jsx": "react-jsx",
    "strict": true,
    "noUnusedLocals": true,
    "noUnusedParameters": true,
    "noFallthroughCasesInSwitch": true,
    "baseUrl": ".",
    "paths": {
      "@/*": ["./src/*"]
    }
  },
  "include": ["src"],
  "references": [{ "path": "./tsconfig.node.json" }]
}
```

- [ ] **Step 2: Add Vite path alias resolve**

Replace `web/vite.config.ts` with:

```ts
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import path from 'node:path';

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
  build: { outDir: 'dist' },
});
```

- [ ] **Step 3: Install shadcn CLI dependencies and `cn` helper deps**

Run: `cd web; npm install class-variance-authority clsx tailwind-merge`
Run: `cd web; npm install @radix-ui/react-slot`

(These are the minimum runtime deps for shadcn `cn` + button slot. More Radix deps will get added per primitive in Step 5.)

- [ ] **Step 4: Create `web/src/lib/utils.ts` — `cn` helper**

```ts
import { type ClassValue, clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
```

- [ ] **Step 5: Create `web/components.json` (shadcn config)**

```json
{
  "$schema": "https://ui.shadcn.com/schema.json",
  "style": "default",
  "rsc": false,
  "tsx": true,
  "tailwind": {
    "config": "tailwind.config.js",
    "css": "src/index.css",
    "baseColor": "stone",
    "cssVariables": true
  },
  "aliases": {
    "components": "@/components",
    "utils": "@/lib/utils",
    "ui": "@/ui"
  }
}
```

- [ ] **Step 6: Install shadcn primitives via CLI**

shadcn CLI generates components into `src/ui/`. Run each batch sequentially (CLI is interactive but `--yes` skips prompts).

Run from `web/`:

```powershell
cd web
npx shadcn@latest add --yes button input label textarea card separator badge avatar alert
npx shadcn@latest add --yes tabs table skeleton
npx shadcn@latest add --yes dialog dropdown-menu select popover command
npx shadcn@latest add --yes sonner checkbox switch
```

Expected: 19 `.tsx` files appear under `web/src/ui/`. Each install auto-adds its Radix dep to `package.json`.

Verify:

```powershell
ls web/src/ui/
```

Expected output (alphabetical): `alert.tsx avatar.tsx badge.tsx button.tsx card.tsx checkbox.tsx command.tsx dialog.tsx dropdown-menu.tsx input.tsx label.tsx popover.tsx select.tsx separator.tsx skeleton.tsx sonner.tsx switch.tsx table.tsx tabs.tsx textarea.tsx` (20 files because `sonner` may also bring a re-export; if 19, that's also fine — CLI version dependent).

If `cmdk` (for command) didn't auto-install: `cd web; npm install cmdk`.

- [ ] **Step 7: Mount `<Toaster />` in `web/src/main.tsx`**

Read current main.tsx first:

Run: `cat web/src/main.tsx`

Add Toaster import and mount. Typical edit — find the root render and wrap. Example expected before:

```tsx
ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <QueryClientProvider client={qc}>
      <AuthProvider>
        <BrowserRouter><App /></BrowserRouter>
      </AuthProvider>
    </QueryClientProvider>
  </React.StrictMode>,
);
```

Edit to add `<Toaster />` after BrowserRouter inside AuthProvider, AND import:

```tsx
import { Toaster } from '@/ui/sonner';
// ... existing imports
// inside render:
        <AuthProvider>
          <BrowserRouter><App /></BrowserRouter>
          <Toaster richColors position="bottom-right" />
        </AuthProvider>
```

- [ ] **Step 8: Smoke-test that primitives compile**

Run typecheck:

```powershell
cd web; npm run typecheck
```

Expected: 0 errors. If errors mention `Cannot find module 'cmdk'` or any Radix package, install the missing dep and retry.

- [ ] **Step 9: Commit**

```powershell
git add web/tsconfig.json web/vite.config.ts web/components.json web/src/lib/ web/src/ui/ web/src/main.tsx web/package.json web/package-lock.json
git commit -m "chore(web): install shadcn/ui primitives + path alias + Toaster mount"
```

---

## Task 3: Custom wrappers — PageContainer, PageHeader, EmptyState, DataTable, ErrorBoundary

**Files:**
- Create: `web/src/components/PageContainer.tsx`
- Create: `web/src/components/PageHeader.tsx`
- Create: `web/src/components/EmptyState.tsx`
- Create: `web/src/components/DataTable.tsx`
- Create: `web/src/components/ErrorBoundary.tsx`

- [ ] **Step 1: Create `web/src/components/PageContainer.tsx`**

```tsx
import { ReactNode } from 'react';
import { cn } from '@/lib/utils';

interface Props {
  children: ReactNode;
  className?: string;
}

export function PageContainer({ children, className }: Props) {
  return (
    <div className={cn('p-8 max-w-[1280px] mx-auto space-y-6', className)}>
      {children}
    </div>
  );
}
```

- [ ] **Step 2: Create `web/src/components/PageHeader.tsx`**

```tsx
import { ReactNode } from 'react';

interface Props {
  title: string;
  subtitle?: string;
  action?: ReactNode;
}

export function PageHeader({ title, subtitle, action }: Props) {
  return (
    <div className="flex items-start justify-between gap-4">
      <div className="min-w-0">
        <h1 className="text-2xl font-semibold text-foreground">{title}</h1>
        {subtitle && (
          <p className="mt-1 text-sm text-muted-foreground">{subtitle}</p>
        )}
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  );
}
```

- [ ] **Step 3: Create `web/src/components/EmptyState.tsx`**

```tsx
import { ReactNode } from 'react';
import { LucideIcon } from 'lucide-react';

interface Props {
  icon?: LucideIcon;
  title: string;
  description?: string;
  cta?: ReactNode;
}

export function EmptyState({ icon: Icon, title, description, cta }: Props) {
  return (
    <div className="flex flex-col items-center justify-center text-center py-12 px-6">
      {Icon && (
        <div className="w-12 h-12 rounded-full bg-muted flex items-center justify-center mb-4">
          <Icon className="w-6 h-6 text-muted-foreground" />
        </div>
      )}
      <h3 className="text-base font-medium text-foreground">{title}</h3>
      {description && (
        <p className="mt-1 text-sm text-muted-foreground max-w-sm">{description}</p>
      )}
      {cta && <div className="mt-4">{cta}</div>}
    </div>
  );
}
```

- [ ] **Step 4: Create `web/src/components/DataTable.tsx`**

```tsx
import { ReactNode } from 'react';
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from '@/ui/table';
import { Input } from '@/ui/input';
import { Search } from 'lucide-react';

export interface DataTableColumn<T> {
  key: string;
  header: ReactNode;
  cell: (row: T) => ReactNode;
  className?: string;
}

interface Props<T> {
  columns: DataTableColumn<T>[];
  data: T[];
  rowKey: (row: T) => string | number;
  searchValue?: string;
  onSearchChange?: (v: string) => void;
  searchPlaceholder?: string;
  empty?: ReactNode;
  footer?: ReactNode;
}

export function DataTable<T>(props: Props<T>) {
  const {
    columns, data, rowKey,
    searchValue, onSearchChange, searchPlaceholder = 'Cari...',
    empty, footer,
  } = props;
  const hasSearch = onSearchChange !== undefined;

  return (
    <div>
      {hasSearch && (
        <div className="px-4 py-3 border-b border-border flex items-center gap-2">
          <div className="relative flex-1 max-w-sm">
            <Search className="absolute left-2.5 top-2.5 w-4 h-4 text-muted-foreground" />
            <Input
              value={searchValue ?? ''}
              onChange={(e) => onSearchChange(e.target.value)}
              placeholder={searchPlaceholder}
              className="pl-8"
            />
          </div>
        </div>
      )}
      <Table>
        <TableHeader>
          <TableRow>
            {columns.map((c) => (
              <TableHead key={c.key} className={c.className}>
                {c.header}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {data.length === 0 ? (
            <TableRow>
              <TableCell colSpan={columns.length}>
                {empty ?? (
                  <div className="text-center py-6 text-muted-foreground text-sm">
                    Tidak ada data.
                  </div>
                )}
              </TableCell>
            </TableRow>
          ) : (
            data.map((row) => (
              <TableRow key={rowKey(row)}>
                {columns.map((c) => (
                  <TableCell key={c.key} className={c.className}>
                    {c.cell(row)}
                  </TableCell>
                ))}
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
      {footer && (
        <div className="px-4 py-2 border-t border-border bg-muted/30">
          {footer}
        </div>
      )}
    </div>
  );
}
```

- [ ] **Step 5: Create `web/src/components/ErrorBoundary.tsx`**

```tsx
import { Component, ErrorInfo, ReactNode } from 'react';
import { AlertTriangle } from 'lucide-react';
import { Card } from '@/ui/card';

interface Props {
  children: ReactNode;
  fallback?: ReactNode;
}
interface State {
  error: Error | null;
}

export class ErrorBoundary extends Component<Props, State> {
  state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('UI error:', error, info);
  }

  render() {
    if (this.state.error) {
      if (this.props.fallback) return this.props.fallback;
      return (
        <Card className="p-6 border-destructive/30">
          <div className="flex items-start gap-3">
            <AlertTriangle className="w-5 h-5 text-destructive shrink-0 mt-0.5" />
            <div className="flex-1">
              <h3 className="font-medium text-foreground">Terjadi kesalahan</h3>
              <p className="mt-1 text-sm text-muted-foreground">
                {this.state.error.message}
              </p>
              <button
                onClick={() => this.setState({ error: null })}
                className="mt-3 text-sm text-primary hover:underline"
              >
                Coba lagi
              </button>
            </div>
          </div>
        </Card>
      );
    }
    return this.props.children;
  }
}
```

- [ ] **Step 6: Verify typecheck**

Run: `cd web; npm run typecheck`

Expected: 0 errors.

- [ ] **Step 7: Commit**

```powershell
git add web/src/components/PageContainer.tsx web/src/components/PageHeader.tsx web/src/components/EmptyState.tsx web/src/components/DataTable.tsx web/src/components/ErrorBoundary.tsx
git commit -m "feat(web/components): PageContainer, PageHeader, EmptyState, DataTable, ErrorBoundary"
```

---

## Task 4: Custom wrappers — UserPicker, ConfirmDialog, StatusBadge, RoleBadge

**Files:**
- Create: `web/src/components/UserPicker.tsx`
- Create: `web/src/components/ConfirmDialog.tsx`
- Create: `web/src/components/StatusBadge.tsx`
- Create: `web/src/components/RoleBadge.tsx`

- [ ] **Step 1: Create `web/src/components/StatusBadge.tsx`**

```tsx
import { Badge } from '@/ui/badge';
import { cn } from '@/lib/utils';

type Status = 'aktif' | 'nonaktif' | 'draft' | 'approved' | 'archived';

const variants: Record<Status, string> = {
  aktif: 'bg-success/15 text-success border-transparent',
  nonaktif: 'bg-muted text-muted-foreground border-transparent',
  draft: 'bg-warning/15 text-warning border-transparent',
  approved: 'bg-success/15 text-success border-transparent',
  archived: 'bg-muted text-muted-foreground border-transparent',
};

const labels: Record<Status, string> = {
  aktif: 'Aktif',
  nonaktif: 'Nonaktif',
  draft: 'Draft',
  approved: 'Approved',
  archived: 'Archived',
};

interface Props {
  status: Status;
  className?: string;
}

export function StatusBadge({ status, className }: Props) {
  return (
    <Badge variant="outline" className={cn(variants[status], 'font-medium', className)}>
      {labels[status]}
    </Badge>
  );
}
```

- [ ] **Step 2: Create `web/src/components/RoleBadge.tsx`**

```tsx
import { Badge } from '@/ui/badge';
import { cn } from '@/lib/utils';

type Role = 'drafter' | 'reviewer' | 'approver' | 'admin_sp3' | 'user' | string;

const variants: Record<string, string> = {
  drafter: 'bg-info/15 text-info border-transparent',
  reviewer: 'bg-warning/15 text-warning border-transparent',
  approver: 'bg-success/15 text-success border-transparent',
  admin_sp3: 'bg-primary/15 text-primary border-transparent',
  user: 'bg-muted text-muted-foreground border-transparent',
};

interface Props {
  role: Role;
  className?: string;
}

export function RoleBadge({ role, className }: Props) {
  const variant = variants[role] ?? variants.user;
  return (
    <Badge variant="outline" className={cn(variant, 'font-mono font-medium', className)}>
      {role}
    </Badge>
  );
}
```

- [ ] **Step 3: Create `web/src/components/ConfirmDialog.tsx`**

```tsx
import { ReactNode } from 'react';
import {
  Dialog, DialogContent, DialogDescription,
  DialogFooter, DialogHeader, DialogTitle,
} from '@/ui/dialog';
import { Button } from '@/ui/button';

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: ReactNode;
  confirmLabel?: string;
  cancelLabel?: string;
  destructive?: boolean;
  loading?: boolean;
  onConfirm: () => void;
}

export function ConfirmDialog({
  open, onOpenChange, title, description,
  confirmLabel = 'Konfirmasi', cancelLabel = 'Batal',
  destructive = false, loading = false, onConfirm,
}: Props) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={loading}>
            {cancelLabel}
          </Button>
          <Button
            variant={destructive ? 'destructive' : 'default'}
            onClick={onConfirm}
            disabled={loading}
          >
            {loading ? 'Memproses...' : confirmLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
```

- [ ] **Step 4: Create `web/src/components/UserPicker.tsx`**

```tsx
import { useState, useMemo } from 'react';
import { Check, ChevronsUpDown } from 'lucide-react';
import { useUsers, type User } from '@/modules/core/users/api';
import {
  Command, CommandEmpty, CommandGroup,
  CommandInput, CommandItem, CommandList,
} from '@/ui/command';
import { Popover, PopoverContent, PopoverTrigger } from '@/ui/popover';
import { Button } from '@/ui/button';
import { Badge } from '@/ui/badge';
import { cn } from '@/lib/utils';

interface Props {
  value: number | null;
  onChange: (userId: number | null) => void;
  excludeUserIds?: number[];
  placeholder?: string;
  disabled?: boolean;
}

export function UserPicker({
  value, onChange, excludeUserIds = [],
  placeholder = 'Pilih user...', disabled = false,
}: Props) {
  const [open, setOpen] = useState(false);
  // Use existing list endpoint with large page size for client-side filter.
  // Safe for dev/internal with user count < 100. See spec "Decisions Locked".
  const { data, isLoading } = useUsers(1, 100);
  const allUsers = data?.items ?? [];

  const exclude = useMemo(() => new Set(excludeUserIds), [excludeUserIds]);
  const visible = useMemo(
    () => allUsers.filter((u) => !exclude.has(u.id)),
    [allUsers, exclude],
  );
  const selected = allUsers.find((u) => u.id === value);

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          role="combobox"
          aria-expanded={open}
          disabled={disabled || isLoading}
          className="w-full justify-between font-normal"
        >
          {selected ? (
            <span className="flex items-center gap-2">
              <UserInitial username={selected.username} />
              <span className="font-medium">{selected.username}</span>
              <span className="text-muted-foreground text-xs">#{selected.id}</span>
            </span>
          ) : (
            <span className="text-muted-foreground">
              {isLoading ? 'Memuat...' : placeholder}
            </span>
          )}
          <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-[--radix-popover-trigger-width] p-0" align="start">
        <Command>
          <CommandInput placeholder="Cari username..." />
          <CommandList>
            <CommandEmpty>Tidak ada user cocok.</CommandEmpty>
            <CommandGroup>
              {visible.map((u) => (
                <CommandItem
                  key={u.id}
                  value={`${u.username} ${u.id}`}
                  onSelect={() => {
                    onChange(u.id);
                    setOpen(false);
                  }}
                  className="flex items-center gap-2"
                >
                  <Check
                    className={cn(
                      'h-4 w-4',
                      value === u.id ? 'opacity-100' : 'opacity-0',
                    )}
                  />
                  <UserInitial username={u.username} />
                  <div className="flex-1 min-w-0">
                    <div className="text-sm font-medium truncate">{u.username}</div>
                    <div className="text-xs text-muted-foreground">ID #{u.id}</div>
                  </div>
                  {!u.active && (
                    <Badge variant="outline" className="text-xs">nonaktif</Badge>
                  )}
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}

function UserInitial({ username }: { username: string }) {
  return (
    <div className="w-6 h-6 rounded-full bg-primary text-primary-foreground flex items-center justify-center text-[10px] font-semibold">
      {username.slice(0, 2).toUpperCase()}
    </div>
  );
}

export type { User };
```

- [ ] **Step 5: Verify typecheck**

Run: `cd web; npm run typecheck`

Expected: 0 errors. If error about `useUsers` import, double-check the path — `web/src/modules/core/users/api.ts` exports it.

- [ ] **Step 6: Commit**

```powershell
git add web/src/components/StatusBadge.tsx web/src/components/RoleBadge.tsx web/src/components/ConfirmDialog.tsx web/src/components/UserPicker.tsx
git commit -m "feat(web/components): UserPicker, ConfirmDialog, StatusBadge, RoleBadge"
```

---

## Task 5: Refactor shell — Layout, AppSwitcher, Sidebar, Topbar

**Files:**
- Modify: `web/src/app/shell/Layout.tsx`
- Modify: `web/src/app/shell/AppSwitcher.tsx`
- Modify: `web/src/app/shell/Sidebar.tsx`
- Modify: `web/src/app/shell/Topbar.tsx`

- [ ] **Step 1: Refactor `web/src/app/shell/Layout.tsx`**

```tsx
import { Outlet } from 'react-router-dom';
import { AppSwitcher } from './AppSwitcher';
import { Sidebar } from './Sidebar';
import { Topbar } from './Topbar';

export function Layout() {
  return (
    <div className="min-h-screen flex bg-background text-foreground">
      <AppSwitcher />
      <Sidebar />
      <div className="flex-1 flex flex-col min-w-0">
        <Topbar />
        <main className="flex-1 overflow-auto">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
```

- [ ] **Step 2: Refactor `web/src/app/shell/AppSwitcher.tsx`**

```tsx
import { useNavigate, useLocation } from 'react-router-dom';
import { LayoutDashboard, FileText, Box } from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import { cn } from '@/lib/utils';
import type { MenuNode } from '@/api/types';

const iconMap: Record<string, typeof LayoutDashboard> = {
  admin: LayoutDashboard,
  sp3: FileText,
};

function pickIcon(node: MenuNode) {
  const slug = node.code.split('.')[1] ?? '';
  return iconMap[slug] ?? Box;
}

export function AppSwitcher() {
  const { menus } = useAuth();
  const nav = useNavigate();
  const loc = useLocation();
  const apps = menus.filter((m) => m.is_app);

  return (
    <aside className="w-14 bg-card border-r border-border flex flex-col items-center py-3 gap-2 shrink-0">
      {apps.map((a) => {
        const Icon = pickIcon(a);
        const appPrefix = '/' + (a.code.split('.')[1] ?? '');
        const active = loc.pathname.startsWith(appPrefix);
        return (
          <button
            key={a.code}
            title={a.label}
            onClick={() => {
              const firstLeaf = a.children?.find((c) => c.route);
              if (firstLeaf?.route) nav(firstLeaf.route);
            }}
            className={cn(
              'w-9 h-9 rounded-lg flex items-center justify-center transition-colors',
              active
                ? 'bg-primary text-primary-foreground shadow-sm-soft'
                : 'bg-muted text-muted-foreground hover:bg-muted/70',
            )}
          >
            <Icon className="w-4 h-4" />
          </button>
        );
      })}
    </aside>
  );
}
```

- [ ] **Step 3: Refactor `web/src/app/shell/Sidebar.tsx`**

```tsx
import { Link, useLocation } from 'react-router-dom';
import {
  Users, Building2, KeyRound, ShieldCheck, Settings as SettingsIcon,
  History, Boxes, Activity, FileText, Layers,
} from 'lucide-react';
import { useAuth } from '../auth/AuthContext';
import { cn } from '@/lib/utils';
import type { MenuNode } from '@/api/types';

const menuIconMap: Record<string, typeof Users> = {
  'core.user': Users,
  'core.partner': Building2,
  'core.group': KeyRound,
  'core.permission': ShieldCheck,
  'core.module': Boxes,
  'core.setting': SettingsIcon,
  'core.audit': Activity,
  'core.session': History,
  'sp3.workspace': FileText,
  'sp3.template': Layers,
};

function pickMenuIcon(code: string) {
  const prefix = code.split('.').slice(0, 2).join('.');
  return menuIconMap[prefix];
}

export function Sidebar() {
  const { menus } = useAuth();
  const loc = useLocation();

  const currentApp = menus.find((m) => {
    if (!m.is_app) return false;
    const prefix = '/' + (m.code.split('.')[1] ?? '');
    return loc.pathname.startsWith(prefix);
  });
  const items = currentApp?.children ?? [];

  return (
    <aside className="w-52 bg-card border-r border-border py-4 shrink-0">
      <div className="px-5 mb-2 text-xs uppercase tracking-wider text-muted-foreground font-semibold">
        {currentApp?.label ?? '—'}
      </div>
      {items.map((m) => renderItem(m, loc.pathname))}
    </aside>
  );
}

function renderItem(m: MenuNode, currentPath: string) {
  if (m.route) {
    const active = currentPath === m.route || currentPath.startsWith(m.route + '/');
    const Icon = pickMenuIcon(m.code);
    return (
      <Link
        key={m.code}
        to={m.route}
        className={cn(
          'flex items-center gap-2 px-5 py-2 text-sm transition-colors',
          active
            ? 'bg-accent text-accent-foreground font-medium border-r-2 border-primary'
            : 'text-foreground/80 hover:bg-muted',
        )}
      >
        {Icon && <Icon className="w-4 h-4 shrink-0" />}
        <span className="truncate">{m.label}</span>
      </Link>
    );
  }
  // section header
  return (
    <div
      key={m.code}
      className="px-5 mt-4 mb-1 text-xs uppercase tracking-wider text-muted-foreground font-semibold"
    >
      {m.label}
    </div>
  );
}
```

- [ ] **Step 4: Refactor `web/src/app/shell/Topbar.tsx`**

```tsx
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
```

- [ ] **Step 5: Verify typecheck**

Run: `cd web; npm run typecheck`

Expected: 0 errors.

- [ ] **Step 6: Manual smoke**

With services running (postgres + backend + vite), open `http://localhost:5173` → login. Verify:
- Shell is light theme (no dark bg)
- Sidebar shows icons next to menu labels
- Topbar shows breadcrumb on left (mis. "Admin / Users")
- User dropdown opens with logout option

- [ ] **Step 7: Commit**

```powershell
git add web/src/app/shell/
git commit -m "refactor(web/shell): light theme + breadcrumb + icon menu"
```

---

## Task 6: Refactor auth — LoginPage + ChangePasswordPage

**Files:**
- Modify: `web/src/app/auth/LoginPage.tsx`
- Modify: `web/src/app/auth/ChangePasswordPage.tsx`

- [ ] **Step 1: Refactor `web/src/app/auth/LoginPage.tsx`**

```tsx
import { FormEvent, useState } from 'react';
import { useAuth } from './AuthContext';
import { ApiError } from '@/api/types';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/ui/card';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Button } from '@/ui/button';
import { Alert, AlertDescription } from '@/ui/alert';

export function LoginPage() {
  const { login } = useAuth();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await login(username, password);
    } catch (err) {
      if (err instanceof ApiError) setError(err.body.message);
      else setError('Login gagal');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center bg-background p-4">
      <Card className="w-full max-w-sm shadow-md-soft">
        <CardHeader>
          <CardTitle className="text-2xl">Selamat Datang</CardTitle>
          <CardDescription>Masuk ke akun Anda</CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={onSubmit} className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="username">Username</Label>
              <Input
                id="username"
                name="username"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                required
                autoFocus
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="password">Password</Label>
              <Input
                id="password"
                name="password"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
              />
            </div>
            {error && (
              <Alert variant="destructive">
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            )}
            <Button type="submit" className="w-full" disabled={busy}>
              {busy ? 'Memproses...' : 'Masuk'}
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
```

**Note**: E2E test pakai `input[name="username"]` dan `button[type="submit"]` — kedua selector tetap match.

- [ ] **Step 2: Refactor `web/src/app/auth/ChangePasswordPage.tsx`**

```tsx
import { FormEvent, useState } from 'react';
import { api } from '@/api/client';
import { ApiError } from '@/api/types';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/ui/card';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Button } from '@/ui/button';
import { Alert, AlertDescription } from '@/ui/alert';

export function ChangePasswordPage() {
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    if (next.length < 10) { setError('Password minimal 10 karakter'); return; }
    if (next !== confirm) { setError('Konfirmasi tidak cocok'); return; }
    setBusy(true);
    try {
      await api<void>('/auth/change-password', {
        method: 'POST',
        body: JSON.stringify({ current, new: next }),
      });
      window.location.href = '/';
    } catch (err) {
      if (err instanceof ApiError) setError(err.body.message);
      else setError('Gagal mengubah password');
      setBusy(false);
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center bg-background p-4">
      <Card className="w-full max-w-sm shadow-md-soft">
        <CardHeader>
          <CardTitle className="text-2xl">Ubah Password</CardTitle>
          <CardDescription>Wajib ubah password sebelum melanjutkan.</CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={onSubmit} className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="current">Password saat ini</Label>
              <Input
                id="current" type="password"
                value={current} onChange={(e) => setCurrent(e.target.value)}
                required autoFocus
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="new">Password baru</Label>
              <Input
                id="new" type="password"
                value={next} onChange={(e) => setNext(e.target.value)}
                required minLength={10}
              />
              <p className="text-xs text-muted-foreground">Minimal 10 karakter.</p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="confirm">Konfirmasi password baru</Label>
              <Input
                id="confirm" type="password"
                value={confirm} onChange={(e) => setConfirm(e.target.value)}
                required
              />
            </div>
            {error && (
              <Alert variant="destructive">
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            )}
            <Button type="submit" className="w-full" disabled={busy}>
              {busy ? 'Memproses...' : 'Simpan'}
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
```

- [ ] **Step 3: Verify typecheck**

Run: `cd web; npm run typecheck`

Expected: 0 errors.

- [ ] **Step 4: Manual smoke**

Logout dari topbar dropdown → landing di LoginPage. Verify:
- Card centered di tengah halaman, background light
- Field punya label di atas
- Tombol "Masuk" full-width primary
- Login dengan kredensial salah → tampil Alert destructive

- [ ] **Step 5: Commit**

```powershell
git add web/src/app/auth/
git commit -m "refactor(web/auth): LoginPage + ChangePasswordPage to shadcn Card+Form"
```

---

## Task 7: Refactor `/admin/users` list page

**Files:**
- Modify: `web/src/modules/core/users/UsersListPage.tsx`

- [ ] **Step 1: Refactor `web/src/modules/core/users/UsersListPage.tsx`**

```tsx
import { useState, useMemo } from 'react';
import { useUsers } from './api';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Button } from '@/ui/button';
import { DataTable, type DataTableColumn } from '@/components/DataTable';
import { StatusBadge } from '@/components/StatusBadge';
import { Skeleton } from '@/ui/skeleton';
import { EmptyState } from '@/components/EmptyState';
import { UserPlus, Users as UsersIcon } from 'lucide-react';
import type { User } from './api';

export function UsersListPage() {
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');
  const { data, isLoading, error } = useUsers(page, 20);

  const filtered = useMemo(() => {
    const items = data?.items ?? [];
    if (!search.trim()) return items;
    const q = search.toLowerCase();
    return items.filter((u) => u.username.toLowerCase().includes(q));
  }, [data, search]);

  const columns: DataTableColumn<User>[] = [
    { key: 'id', header: 'ID', cell: (u) => <span className="font-mono text-xs text-muted-foreground">#{u.id}</span>, className: 'w-16' },
    { key: 'username', header: 'Username', cell: (u) => <span className="font-medium">{u.username}</span> },
    { key: 'active', header: 'Status', cell: (u) => <StatusBadge status={u.active ? 'aktif' : 'nonaktif'} /> },
    { key: 'mustChangePw', header: 'Wajib Ubah PW', cell: (u) => u.must_change_password ? 'Ya' : '—' },
  ];

  return (
    <PageContainer>
      <PageHeader
        title="Users"
        subtitle="Kelola user dan akses ke modul."
        action={
          <Button>
            <UserPlus className="w-4 h-4 mr-2" /> User Baru
          </Button>
        }
      />
      <Card>
        {isLoading ? (
          <div className="p-6 space-y-3">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="h-10 w-full" />
            ))}
          </div>
        ) : error ? (
          <div className="p-6 text-destructive text-sm">
            Gagal memuat: {String(error)}
          </div>
        ) : (data?.items ?? []).length === 0 ? (
          <EmptyState
            icon={UsersIcon}
            title="Belum ada user"
            description="Tambah user pertama untuk mulai memberi akses."
          />
        ) : (
          <DataTable
            columns={columns}
            data={filtered}
            rowKey={(u) => u.id}
            searchValue={search}
            onSearchChange={setSearch}
            searchPlaceholder="Cari username..."
            footer={
              <div className="flex justify-between items-center text-xs text-muted-foreground">
                <span>
                  Halaman {data?.meta.page} dari {data?.meta.total_pages ?? 1} · {data?.meta.total} user
                </span>
                <div className="flex gap-1">
                  <Button
                    variant="outline" size="sm"
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                    disabled={page === 1}
                  >
                    Prev
                  </Button>
                  <Button
                    variant="outline" size="sm"
                    onClick={() => setPage((p) => p + 1)}
                    disabled={page >= (data?.meta.total_pages ?? 1)}
                  >
                    Next
                  </Button>
                </div>
              </div>
            }
          />
        )}
      </Card>
    </PageContainer>
  );
}
```

**Note**: Tombol "User Baru" belum wire ke dialog di task ini — itu Task 11 (L3a). Di task ini tombol-nya cosmetic.

- [ ] **Step 2: Verify typecheck**

Run: `cd web; npm run typecheck`

Expected: 0 errors.

- [ ] **Step 3: Manual smoke**

Navigate `/admin/users` → verify:
- Page header "Users" + subtitle
- Card berisi search input + table dengan kolom ID/Username/Status/Wajib Ubah PW
- Status badge "Aktif" hijau muncul untuk admin
- Pagination footer di bawah

- [ ] **Step 4: Commit**

```powershell
git add web/src/modules/core/users/UsersListPage.tsx
git commit -m "refactor(web/core/users): UsersListPage with DataTable + StatusBadge + search"
```

---

## Task 8: Refactor Partner pages (List, Detail, Form, RolePanel)

**Files:**
- Modify: `web/src/modules/core/partners/List.tsx`
- Modify: `web/src/modules/core/partners/Detail.tsx`
- Modify: `web/src/modules/core/partners/Form.tsx`
- Modify: `web/src/modules/core/partners/RolePanel.tsx`

- [ ] **Step 1: Refactor `web/src/modules/core/partners/List.tsx`**

```tsx
import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { fetchPartners } from '@/api/partners';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Button } from '@/ui/button';
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/ui/select';
import { DataTable, type DataTableColumn } from '@/components/DataTable';
import { StatusBadge } from '@/components/StatusBadge';
import { Skeleton } from '@/ui/skeleton';
import { EmptyState } from '@/components/EmptyState';
import { Building2, Plus } from 'lucide-react';
import type { Partner } from './types';

type Kind = 'all' | 'person' | 'organization';

export function PartnerList() {
  const [kind, setKind] = useState<Kind>('all');
  const { data, isLoading } = useQuery({
    queryKey: ['partner', 'list', kind],
    queryFn: () => fetchPartners({ kind: kind === 'all' ? undefined : kind }),
  });

  const columns: DataTableColumn<Partner>[] = [
    { key: 'name', header: 'Nama', cell: (p) => (
      <Link to={`/admin/partner/${p.id}`} className="font-medium text-primary hover:underline">
        {p.name}
      </Link>
    ) },
    { key: 'kind', header: 'Tipe', cell: (p) => (
      <span className="text-sm capitalize">{p.kind}</span>
    ) },
    { key: 'email', header: 'Email', cell: (p) => (
      <span className="text-sm text-muted-foreground">{p.email || '—'}</span>
    ) },
    { key: 'active', header: 'Status', cell: (p) => (
      <StatusBadge status={p.active ? 'aktif' : 'nonaktif'} />
    ) },
  ];

  return (
    <PageContainer>
      <PageHeader
        title="Partner"
        subtitle="Daftar individu dan organisasi yang terhubung dengan sistem."
        action={
          <Button asChild>
            <Link to="/admin/partner/new"><Plus className="w-4 h-4 mr-2" /> Partner Baru</Link>
          </Button>
        }
      />
      <Card>
        <div className="px-4 py-3 border-b border-border flex items-center gap-2">
          <Select value={kind} onValueChange={(v) => setKind(v as Kind)}>
            <SelectTrigger className="w-48">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">Semua</SelectItem>
              <SelectItem value="person">Person</SelectItem>
              <SelectItem value="organization">Organization</SelectItem>
            </SelectContent>
          </Select>
        </div>
        {isLoading ? (
          <div className="p-6 space-y-3">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="h-10 w-full" />
            ))}
          </div>
        ) : (data ?? []).length === 0 ? (
          <EmptyState
            icon={Building2}
            title="Belum ada partner"
            description="Tambah partner pertama untuk mulai mengelola data."
            cta={
              <Button asChild>
                <Link to="/admin/partner/new">Partner Baru</Link>
              </Button>
            }
          />
        ) : (
          <DataTable
            columns={columns}
            data={data ?? []}
            rowKey={(p) => p.id}
          />
        )}
      </Card>
    </PageContainer>
  );
}
```

- [ ] **Step 2: Refactor `web/src/modules/core/partners/Detail.tsx`**

```tsx
import { useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { ChevronLeft } from 'lucide-react';
import { fetchPartner } from '@/api/partners';
import { PartnerRolePanel } from './RolePanel';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/ui/tabs';
import { Skeleton } from '@/ui/skeleton';
import { Badge } from '@/ui/badge';
import type { Partner } from './types';

export function PartnerDetail() {
  const { id } = useParams<{ id: string }>();
  const partnerId = Number(id);
  const [tab, setTab] = useState('identity');

  const { data: p, isLoading } = useQuery({
    queryKey: ['partner', partnerId],
    queryFn: () => fetchPartner(partnerId),
    enabled: !isNaN(partnerId),
  });

  if (isLoading) {
    return (
      <PageContainer>
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-64 w-full" />
      </PageContainer>
    );
  }
  if (!p) {
    return (
      <PageContainer>
        <p className="text-destructive">Partner tidak ditemukan.</p>
      </PageContainer>
    );
  }

  return (
    <PageContainer>
      <Link to="/admin/partner" className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
        <ChevronLeft className="w-4 h-4" /> Partner
      </Link>
      <div className="flex items-start justify-between gap-4">
        <div className="min-w-0">
          <h1 className="text-2xl font-semibold flex items-center gap-2">
            {p.name}
            <Badge variant="outline" className="capitalize">{p.kind}</Badge>
          </h1>
          {p.email && (
            <p className="mt-1 text-sm text-muted-foreground">{p.email}</p>
          )}
        </div>
      </div>
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="identity">Identitas</TabsTrigger>
          <TabsTrigger value="role">Role</TabsTrigger>
        </TabsList>
        <TabsContent value="identity">
          <Card className="p-6">
            <Identity p={p} />
          </Card>
        </TabsContent>
        <TabsContent value="role">
          <Card className="p-6">
            <PartnerRolePanel partnerId={partnerId} />
          </Card>
        </TabsContent>
      </Tabs>
    </PageContainer>
  );
}

function Identity({ p }: { p: Partner }) {
  return (
    <dl className="grid grid-cols-1 sm:grid-cols-2 gap-y-3 gap-x-6 text-sm">
      <Field label="Nama" value={p.name} />
      <Field label="Email" value={p.email} />
      <Field label="Telepon" value={p.phone} />
      <Field label="NPWP" value={p.tax_id} />
      {p.kind === 'person' && (
        <>
          <Field label="NIK" value={p.national_id} />
          <Field label="Gender" value={p.gender} />
          <Field label="Tanggal Lahir" value={p.birth_date} />
          <Field label="Tempat Lahir" value={p.birth_place} />
        </>
      )}
      {p.kind === 'organization' && (
        <>
          <Field label="Bentuk Hukum" value={p.legal_form} />
          <Field label="No. Registrasi" value={p.registration_no} />
          <Field label="Tanggal Berdiri" value={p.established_at} />
        </>
      )}
    </dl>
  );
}

function Field({ label, value }: { label: string; value?: string | null }) {
  return (
    <div>
      <dt className="text-xs text-muted-foreground font-medium uppercase tracking-wide">{label}</dt>
      <dd className="mt-0.5 text-foreground">{value || <span className="text-muted-foreground">—</span>}</dd>
    </div>
  );
}
```

- [ ] **Step 3: Refactor `web/src/modules/core/partners/Form.tsx`**

```tsx
import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { Link } from 'react-router-dom';
import { ChevronLeft } from 'lucide-react';
import { PartnerCreateSchema, type PartnerCreate, type PartnerKind } from './types';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Button } from '@/ui/button';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Textarea } from '@/ui/textarea';
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/ui/select';

export function PartnerForm({ onSubmit }: { onSubmit: (d: PartnerCreate) => Promise<void> }) {
  const [kind, setKind] = useState<PartnerKind | null>(null);
  if (!kind) {
    return (
      <PageContainer>
        <Link to="/admin/partner" className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
          <ChevronLeft className="w-4 h-4" /> Partner
        </Link>
        <PageHeader title="Partner Baru" subtitle="Pilih tipe partner terlebih dahulu." />
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 max-w-2xl">
          <Card
            className="p-6 cursor-pointer hover:border-primary hover:shadow-md-soft transition"
            onClick={() => setKind('person')}
          >
            <h3 className="font-medium">Person</h3>
            <p className="mt-1 text-sm text-muted-foreground">Individu dengan nama lengkap, NIK, gender, dsb.</p>
          </Card>
          <Card
            className="p-6 cursor-pointer hover:border-primary hover:shadow-md-soft transition"
            onClick={() => setKind('organization')}
          >
            <h3 className="font-medium">Organization</h3>
            <p className="mt-1 text-sm text-muted-foreground">Perusahaan, yayasan, koperasi, dsb.</p>
          </Card>
        </div>
      </PageContainer>
    );
  }
  return <FormFields kind={kind} onSubmit={onSubmit} onBack={() => setKind(null)} />;
}

function FormFields({
  kind, onSubmit, onBack,
}: { kind: PartnerKind; onSubmit: (d: PartnerCreate) => Promise<void>; onBack: () => void }) {
  const form = useForm<PartnerCreate>({
    resolver: zodResolver(PartnerCreateSchema),
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    defaultValues: { kind, active: true, lang: 'id', timezone: 'Asia/Jakarta' } as any,
  });
  const handleSub = form.handleSubmit(async (d) => { await onSubmit(d); });

  return (
    <PageContainer>
      <button onClick={onBack} className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
        <ChevronLeft className="w-4 h-4" /> Pilih tipe
      </button>
      <PageHeader
        title={`Partner Baru — ${kind === 'person' ? 'Person' : 'Organization'}`}
      />
      <Card className="p-6 max-w-xl">
        <form onSubmit={handleSub} className="space-y-4">
          <input type="hidden" {...form.register('kind')} value={kind} />

          <Field label="Nama" required error={form.formState.errors.name?.message}>
            <Input {...form.register('name')} />
          </Field>
          <Field label="Email" error={form.formState.errors.email?.message}>
            <Input type="email" {...form.register('email')} />
          </Field>
          <Field label="Telepon">
            <Input {...form.register('phone')} />
          </Field>
          <Field label="NPWP">
            <Input {...form.register('tax_id')} />
          </Field>
          <Field label="Catatan">
            <Textarea rows={3} {...form.register('notes')} />
          </Field>

          {kind === 'person' && (
            <fieldset className="border-t border-border pt-4 space-y-4">
              <legend className="text-xs uppercase tracking-wide text-muted-foreground font-semibold">Data Person</legend>
              <Field label="Gender">
                <Select onValueChange={(v) => form.setValue('person.gender' as never, v as never)}>
                  <SelectTrigger><SelectValue placeholder="—" /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="male">Pria</SelectItem>
                    <SelectItem value="female">Wanita</SelectItem>
                    <SelectItem value="other">Lainnya</SelectItem>
                  </SelectContent>
                </Select>
              </Field>
              <Field label="Tanggal Lahir">
                <Input type="date" {...form.register('person.birth_date')} />
              </Field>
              <Field label="Tempat Lahir">
                <Input {...form.register('person.birth_place')} />
              </Field>
              <Field label="NIK (16 digit)">
                <Input {...form.register('person.national_id')} />
              </Field>
            </fieldset>
          )}

          {kind === 'organization' && (
            <fieldset className="border-t border-border pt-4 space-y-4">
              <legend className="text-xs uppercase tracking-wide text-muted-foreground font-semibold">Data Organization</legend>
              <Field label="Bentuk Hukum">
                <Select onValueChange={(v) => form.setValue('organization.legal_form' as never, v as never)}>
                  <SelectTrigger><SelectValue placeholder="—" /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="PT">PT</SelectItem>
                    <SelectItem value="CV">CV</SelectItem>
                    <SelectItem value="Yayasan">Yayasan</SelectItem>
                    <SelectItem value="Koperasi">Koperasi</SelectItem>
                    <SelectItem value="UD">UD</SelectItem>
                  </SelectContent>
                </Select>
              </Field>
              <Field label="No. Registrasi / NIB">
                <Input {...form.register('organization.registration_no')} />
              </Field>
              <Field label="Tanggal Berdiri">
                <Input type="date" {...form.register('organization.established_at')} />
              </Field>
            </fieldset>
          )}

          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={onBack}>Batal</Button>
            <Button type="submit">Simpan</Button>
          </div>
        </form>
      </Card>
    </PageContainer>
  );
}

function Field({
  label, required, error, children,
}: { label: string; required?: boolean; error?: string; children: React.ReactNode }) {
  return (
    <div className="space-y-1.5">
      <Label>
        {label}{required && <span className="text-destructive ml-0.5">*</span>}
      </Label>
      {children}
      {error && <p className="text-xs text-destructive">{error}</p>}
    </div>
  );
}
```

- [ ] **Step 4: Refactor `web/src/modules/core/partners/RolePanel.tsx`**

```tsx
import { useQuery } from '@tanstack/react-query';
import { fetchPartnerRoles } from '@/api/partners';
import { EmptyState } from '@/components/EmptyState';
import { Skeleton } from '@/ui/skeleton';
import { Card } from '@/ui/card';
import { ShieldCheck } from 'lucide-react';
import type { AttachedRole } from './types';

export function PartnerRolePanel({ partnerId }: { partnerId: number }) {
  const { data, isLoading, error } = useQuery({
    queryKey: ['partner', partnerId, 'role'],
    queryFn: () => fetchPartnerRoles(partnerId),
  });

  if (isLoading) return <Skeleton className="h-24 w-full" />;
  if (error) return <p className="text-sm text-destructive">Gagal memuat role.</p>;

  if (!data?.roles?.length) {
    return (
      <EmptyState
        icon={ShieldCheck}
        title="Belum ada role"
        description="Partner ini belum terhubung ke role apapun."
      />
    );
  }

  return (
    <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
      {data.roles.map((r: AttachedRole) => (
        <a key={r.code} href={r.profile_url}>
          <Card className="p-4 hover:border-primary hover:shadow-sm-soft transition">
            <h3 className="font-medium">{r.label}</h3>
            <p className="mt-1 text-xs font-mono text-muted-foreground">{r.code}</p>
          </Card>
        </a>
      ))}
    </div>
  );
}
```

- [ ] **Step 5: Verify typecheck**

Run: `cd web; npm run typecheck`

Expected: 0 errors. If error tentang `form.setValue` discriminated union types, the `as never` cast handles it — leave as-is.

- [ ] **Step 6: Manual smoke**

Navigate `/admin/partner` → verify:
- List page dengan filter kind dropdown + table partner
- Klik partner → detail page dengan tabs Identitas/Role
- Klik "+ Partner Baru" → form pemilihan tipe (2 card) → pilih → form lengkap

- [ ] **Step 7: Commit**

```powershell
git add web/src/modules/core/partners/
git commit -m "refactor(web/core/partner): list/detail/form with new templates + shadcn primitives"
```

---

## Task 9: Refactor SP3 Workspace pages (List, Form, Detail)

**Files:**
- Modify: `web/src/modules/sp3/workspaces/List.tsx`
- Modify: `web/src/modules/sp3/workspaces/Form.tsx`
- Modify: `web/src/modules/sp3/workspaces/Detail.tsx`

- [ ] **Step 1: Refactor `web/src/modules/sp3/workspaces/List.tsx`**

```tsx
import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { FileText, ChevronRight, Plus } from 'lucide-react';
import { fetchWorkspaces } from '@/api/sp3-workspace';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Button } from '@/ui/button';
import { EmptyState } from '@/components/EmptyState';
import { Skeleton } from '@/ui/skeleton';

export function WorkspaceList() {
  const { data, isLoading, error } = useQuery({
    queryKey: ['sp3-workspaces'],
    queryFn: fetchWorkspaces,
  });

  return (
    <PageContainer>
      <PageHeader
        title="Workspace"
        subtitle="Kelola panduan per divisi atau topik."
        action={
          <Button asChild>
            <Link to="/sp3/workspaces/new">
              <Plus className="w-4 h-4 mr-2" /> Workspace Baru
            </Link>
          </Button>
        }
      />
      <Card>
        {isLoading ? (
          <div className="p-6 space-y-3">
            {Array.from({ length: 3 }).map((_, i) => (
              <Skeleton key={i} className="h-14 w-full" />
            ))}
          </div>
        ) : error ? (
          <div className="p-6 text-sm text-destructive">
            Gagal memuat: {(error as Error).message}
          </div>
        ) : !data || data.length === 0 ? (
          <EmptyState
            icon={FileText}
            title="Belum ada workspace"
            description="Buat workspace pertama untuk mulai mengelola panduan."
            cta={
              <Button asChild>
                <Link to="/sp3/workspaces/new">Workspace Baru</Link>
              </Button>
            }
          />
        ) : (
          <ul className="divide-y divide-border">
            {data.map((ws) => (
              <li key={ws.id}>
                <Link
                  to={`/sp3/workspaces/${ws.id}`}
                  className="flex items-center gap-3 px-5 py-4 hover:bg-muted/50 transition-colors"
                >
                  <div className="w-10 h-10 rounded-lg bg-accent text-accent-foreground flex items-center justify-center font-semibold text-sm">
                    {ws.name.slice(0, 2).toUpperCase()}
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="font-medium text-foreground truncate">{ws.name}</div>
                    <div className="text-xs text-muted-foreground font-mono mt-0.5">
                      {ws.slug}
                      {ws.description && <span className="ml-2 font-sans">· {ws.description}</span>}
                    </div>
                  </div>
                  <ChevronRight className="w-4 h-4 text-muted-foreground shrink-0" />
                </Link>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </PageContainer>
  );
}
```

- [ ] **Step 2: Refactor `web/src/modules/sp3/workspaces/Form.tsx`**

```tsx
import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from 'react-router-dom';
import { ChevronLeft } from 'lucide-react';
import { toast } from 'sonner';
import { createWorkspace } from '@/api/sp3-workspace';
import { ApiError } from '@/api/types';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Textarea } from '@/ui/textarea';
import { Button } from '@/ui/button';

export function WorkspaceNew() {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [description, setDescription] = useState('');
  const [pattern, setPattern] = useState('{TYPE}/{DEPT}/{YYYY}/{NNN}');

  const mut = useMutation({
    mutationFn: () =>
      createWorkspace({
        name, slug,
        description: description || undefined,
        numbering_pattern: pattern || undefined,
      }),
    onSuccess: (ws) => {
      qc.invalidateQueries({ queryKey: ['sp3-workspaces'] });
      toast.success(`Workspace "${ws.name}" berhasil dibuat`);
      navigate(`/sp3/workspaces/${ws.id}`);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menyimpan';
      toast.error(msg);
    },
  });

  const onNameChange = (v: string) => {
    setName(v);
    if (!slug || slug === toSlug(name)) {
      setSlug(toSlug(v));
    }
  };

  return (
    <PageContainer>
      <Link to="/sp3/workspaces" className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
        <ChevronLeft className="w-4 h-4" /> Workspace
      </Link>
      <PageHeader
        title="Workspace Baru"
        subtitle="Setiap workspace adalah satu set panduan yang dikelola tim tertentu."
      />
      <Card className="p-6 max-w-xl">
        <form
          onSubmit={(e) => { e.preventDefault(); mut.mutate(); }}
          className="space-y-4"
        >
          <div className="space-y-1.5">
            <Label htmlFor="name">Nama <span className="text-destructive">*</span></Label>
            <Input
              id="name" value={name}
              onChange={(e) => onNameChange(e.target.value)} required
              placeholder="HRD Pusat"
            />
            <p className="text-xs text-muted-foreground">Nama yang ditampilkan di list.</p>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="slug">Slug <span className="text-destructive">*</span></Label>
            <Input
              id="slug" value={slug}
              onChange={(e) => setSlug(e.target.value)} required
              pattern="^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$"
              className="font-mono"
              placeholder="hrd-pusat"
            />
            <p className="text-xs text-muted-foreground">
              Otomatis dari nama. Hanya huruf kecil, angka, dan tanda hubung.
            </p>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="description">Deskripsi</Label>
            <Textarea
              id="description" rows={3}
              value={description} onChange={(e) => setDescription(e.target.value)}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="pattern">Pola Penomoran Dokumen</Label>
            <Input
              id="pattern" value={pattern}
              onChange={(e) => setPattern(e.target.value)}
              className="font-mono"
            />
            <p className="text-xs text-muted-foreground">
              Token: <code>{'{TYPE}'}</code>, <code>{'{DEPT}'}</code>, <code>{'{YYYY}'}</code>, <code>{'{NNN}'}</code>.
            </p>
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => navigate('/sp3/workspaces')}>
              Batal
            </Button>
            <Button type="submit" disabled={mut.isPending}>
              {mut.isPending ? 'Menyimpan...' : 'Simpan'}
            </Button>
          </div>
        </form>
      </Card>
    </PageContainer>
  );
}

function toSlug(s: string): string {
  return s.toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .replace(/-{2,}/g, '-');
}
```

- [ ] **Step 3: Refactor `web/src/modules/sp3/workspaces/Detail.tsx`**

```tsx
import { useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { ChevronLeft } from 'lucide-react';
import { fetchWorkspace } from '@/api/sp3-workspace';
import { MemberPanel } from './MemberPanel';
import { TeamPanel } from './TeamPanel';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/ui/tabs';
import { Skeleton } from '@/ui/skeleton';

export function WorkspaceDetail() {
  const { id } = useParams<{ id: string }>();
  const wsId = Number(id);
  const [tab, setTab] = useState('overview');

  const { data: ws, isLoading, error } = useQuery({
    queryKey: ['sp3-workspace', wsId],
    queryFn: () => fetchWorkspace(wsId),
    enabled: !Number.isNaN(wsId),
  });

  if (isLoading) {
    return (
      <PageContainer>
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-32 w-full" />
      </PageContainer>
    );
  }
  if (error || !ws) {
    return (
      <PageContainer>
        <p className="text-sm text-destructive">Workspace tidak ditemukan.</p>
      </PageContainer>
    );
  }

  return (
    <PageContainer>
      <Link to="/sp3/workspaces" className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
        <ChevronLeft className="w-4 h-4" /> Workspace
      </Link>
      <div className="flex items-start gap-3">
        <div className="w-12 h-12 rounded-xl bg-accent text-accent-foreground flex items-center justify-center font-semibold">
          {ws.name.slice(0, 2).toUpperCase()}
        </div>
        <div className="min-w-0 flex-1">
          <h1 className="text-2xl font-semibold">{ws.name}</h1>
          <div className="mt-1 text-sm text-muted-foreground font-mono">{ws.slug}</div>
          {ws.description && (
            <p className="mt-2 text-sm text-foreground/80">{ws.description}</p>
          )}
        </div>
      </div>
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="overview">Overview</TabsTrigger>
          <TabsTrigger value="members">Members &amp; Roles</TabsTrigger>
          <TabsTrigger value="teams">Teams</TabsTrigger>
          <TabsTrigger value="settings">Settings</TabsTrigger>
        </TabsList>
        <TabsContent value="overview">
          <Card className="p-6">
            <p className="text-sm text-muted-foreground">
              Dokumen akan tampil di sini setelah modul document selesai dibangun (Plan 2).
            </p>
            <p className="mt-3 text-sm">
              Pola penomoran:{' '}
              <code className="bg-muted px-2 py-1 rounded font-mono text-xs">
                {ws.numbering_pattern}
              </code>
            </p>
          </Card>
        </TabsContent>
        <TabsContent value="members">
          <Card className="p-6">
            <MemberPanel workspaceId={wsId} />
          </Card>
        </TabsContent>
        <TabsContent value="teams">
          <Card className="p-6">
            <TeamPanel workspaceId={wsId} />
          </Card>
        </TabsContent>
        <TabsContent value="settings">
          <Card className="p-6">
            <p className="text-sm text-muted-foreground italic">Settings panel — Plan berikutnya.</p>
          </Card>
        </TabsContent>
      </Tabs>
    </PageContainer>
  );
}
```

- [ ] **Step 4: Verify typecheck**

Run: `cd web; npm run typecheck`

Expected: 0 errors.

- [ ] **Step 5: Manual smoke**

Navigate `/sp3/workspaces` → verify:
- List page dengan rows: avatar (2 huruf), nama, slug mono, chevron kanan
- Klik "+ Workspace Baru" → form dengan slug auto-derive masih bekerja
- Submit form → toast success di pojok kanan bawah, navigate ke detail
- Detail page: heading dengan avatar besar + tabs (Overview/Members & Roles/Teams/Settings)

- [ ] **Step 6: Commit**

```powershell
git add web/src/modules/sp3/workspaces/List.tsx web/src/modules/sp3/workspaces/Form.tsx web/src/modules/sp3/workspaces/Detail.tsx
git commit -m "refactor(web/sp3/workspace): list + form + detail with new templates"
```

---

## Task 10: Refactor SP3 MemberPanel + TeamPanel (no UserPicker yet)

**Note**: UserPicker integration di Task 12. Di task ini hanya re-styling pakai shadcn primitives — input User ID tetap angka.

**Files:**
- Modify: `web/src/modules/sp3/workspaces/MemberPanel.tsx`
- Modify: `web/src/modules/sp3/workspaces/TeamPanel.tsx`

- [ ] **Step 1: Refactor `web/src/modules/sp3/workspaces/MemberPanel.tsx`**

```tsx
import { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { Trash2, Plus, ShieldCheck } from 'lucide-react';
import {
  fetchMembers, addMember, removeMember,
  fetchRoleAssignments, grantRole, revokeRole,
} from '@/api/sp3-workspace';
import { fetchTeams } from '@/api/sp3-team';
import type { WorkspaceRole } from './types';
import { ApiError } from '@/api/types';
import { Input } from '@/ui/input';
import { Button } from '@/ui/button';
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/ui/select';
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from '@/ui/table';
import { RoleBadge } from '@/components/RoleBadge';
import { EmptyState } from '@/components/EmptyState';
import { ConfirmDialog } from '@/components/ConfirmDialog';

const ROLES: WorkspaceRole[] = ['drafter', 'reviewer', 'approver', 'admin_sp3', 'user'];

interface Props { workspaceId: number; }

export function MemberPanel({ workspaceId }: Props) {
  const qc = useQueryClient();

  const members = useQuery({
    queryKey: ['sp3-members', workspaceId],
    queryFn: () => fetchMembers(workspaceId),
  });
  const roles = useQuery({
    queryKey: ['sp3-roles', workspaceId],
    queryFn: () => fetchRoleAssignments(workspaceId),
  });
  const teams = useQuery({
    queryKey: ['sp3-teams', workspaceId],
    queryFn: () => fetchTeams(workspaceId),
  });

  const [newUserId, setNewUserId] = useState('');
  const [pendingRemove, setPendingRemove] = useState<number | null>(null);
  const [pendingRevoke, setPendingRevoke] = useState<number | null>(null);

  const invalidateMembers = () =>
    qc.invalidateQueries({ queryKey: ['sp3-members', workspaceId] });
  const invalidateRoles = () =>
    qc.invalidateQueries({ queryKey: ['sp3-roles', workspaceId] });

  const addMut = useMutation({
    mutationFn: (uid: number) => addMember(workspaceId, uid),
    onSuccess: () => { invalidateMembers(); setNewUserId(''); toast.success('Anggota ditambahkan'); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });
  const removeMut = useMutation({
    mutationFn: (uid: number) => removeMember(workspaceId, uid),
    onSuccess: () => { invalidateMembers(); toast.success('Anggota dihapus'); setPendingRemove(null); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });
  const grantMut = useMutation({
    mutationFn: (vars: { role: string; principalType: string; principalId: number }) =>
      grantRole(workspaceId, vars.role, vars.principalType, vars.principalId),
    onSuccess: () => { invalidateRoles(); toast.success('Role diberikan'); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });
  const revokeMut = useMutation({
    mutationFn: (id: number) => revokeRole(workspaceId, id),
    onSuccess: () => { invalidateRoles(); toast.success('Role dicabut'); setPendingRevoke(null); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });

  return (
    <div className="space-y-8">
      {/* Members section */}
      <section>
        <h2 className="text-lg font-semibold">Anggota Workspace</h2>
        <p className="text-sm text-muted-foreground mt-0.5">
          User harus jadi anggota workspace dulu sebelum bisa diberi role.
        </p>
        <div className="flex gap-2 mt-3 max-w-md">
          <Input
            type="number" value={newUserId}
            onChange={(e) => setNewUserId(e.target.value)}
            placeholder="User ID"
          />
          <Button
            onClick={() => { const n = Number(newUserId); if (n > 0) addMut.mutate(n); }}
            disabled={addMut.isPending || !newUserId}
          >
            <Plus className="w-4 h-4 mr-1" /> Anggota
          </Button>
        </div>

        <div className="mt-4 border border-border rounded-lg overflow-hidden">
          {(members.data ?? []).length === 0 ? (
            <EmptyState title="Belum ada anggota" description="Tambah user ke workspace dulu." />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-24">User ID</TableHead>
                  <TableHead>Ditambah</TableHead>
                  <TableHead className="w-20" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {(members.data ?? []).map((m) => (
                  <TableRow key={m.user_id}>
                    <TableCell className="font-mono">#{m.user_id}</TableCell>
                    <TableCell className="text-muted-foreground text-sm">
                      {new Date(m.added_at).toLocaleString()}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="ghost" size="sm"
                        onClick={() => setPendingRemove(m.user_id)}
                      >
                        <Trash2 className="w-4 h-4 text-destructive" />
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </div>
      </section>

      {/* Role assignments */}
      <section>
        <h2 className="text-lg font-semibold">Role Assignments</h2>
        <p className="text-sm text-muted-foreground mt-0.5">
          Berikan role per user atau per team.
        </p>
        <div className="mt-3 flex gap-2 items-end flex-wrap">
          <GrantRoleForm
            roles={ROLES}
            teams={teams.data ?? []}
            members={members.data ?? []}
            onGrant={(r, pt, pid) => grantMut.mutate({ role: r, principalType: pt, principalId: pid })}
            pending={grantMut.isPending}
          />
        </div>

        <div className="mt-4 border border-border rounded-lg overflow-hidden">
          {(roles.data ?? []).length === 0 ? (
            <EmptyState
              icon={ShieldCheck}
              title="Belum ada role assignment"
              description="Berikan role ke anggota atau team menggunakan form di atas."
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Role</TableHead>
                  <TableHead>Tipe</TableHead>
                  <TableHead>Principal ID</TableHead>
                  <TableHead className="w-20" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {(roles.data ?? []).map((ra) => (
                  <TableRow key={ra.id}>
                    <TableCell><RoleBadge role={ra.role} /></TableCell>
                    <TableCell className="text-sm">{ra.principal_type}</TableCell>
                    <TableCell className="font-mono text-sm">#{ra.principal_id}</TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="ghost" size="sm"
                        onClick={() => setPendingRevoke(ra.id)}
                      >
                        <Trash2 className="w-4 h-4 text-destructive" />
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </div>
      </section>

      <ConfirmDialog
        open={pendingRemove !== null}
        onOpenChange={(o) => { if (!o) setPendingRemove(null); }}
        title="Hapus anggota?"
        description={`User #${pendingRemove} akan kehilangan akses ke workspace ini.`}
        destructive
        confirmLabel="Hapus"
        loading={removeMut.isPending}
        onConfirm={() => pendingRemove !== null && removeMut.mutate(pendingRemove)}
      />

      <ConfirmDialog
        open={pendingRevoke !== null}
        onOpenChange={(o) => { if (!o) setPendingRevoke(null); }}
        title="Cabut role?"
        description="Role assignment ini akan dihapus."
        destructive
        confirmLabel="Cabut"
        loading={revokeMut.isPending}
        onConfirm={() => pendingRevoke !== null && revokeMut.mutate(pendingRevoke)}
      />
    </div>
  );
}

interface GrantFormProps {
  roles: WorkspaceRole[];
  members: { user_id: number }[];
  teams: { id: number; name: string }[];
  onGrant: (role: string, principalType: string, principalId: number) => void;
  pending: boolean;
}

function GrantRoleForm({ roles, members, teams, onGrant, pending }: GrantFormProps) {
  const [role, setRole] = useState<WorkspaceRole>('drafter');
  const [pType, setPType] = useState<'user' | 'team'>('user');
  const [pId, setPId] = useState('');

  const principalOptions = pType === 'user'
    ? members.map((m) => ({ value: String(m.user_id), label: `User #${m.user_id}` }))
    : teams.map((t) => ({ value: String(t.id), label: t.name }));

  return (
    <>
      <div className="space-y-1.5">
        <label className="text-xs font-medium text-muted-foreground">Role</label>
        <Select value={role} onValueChange={(v) => setRole(v as WorkspaceRole)}>
          <SelectTrigger className="w-40"><SelectValue /></SelectTrigger>
          <SelectContent>
            {roles.map((r) => <SelectItem key={r} value={r}>{r}</SelectItem>)}
          </SelectContent>
        </Select>
      </div>
      <div className="space-y-1.5">
        <label className="text-xs font-medium text-muted-foreground">Untuk</label>
        <Select value={pType} onValueChange={(v) => { setPType(v as 'user' | 'team'); setPId(''); }}>
          <SelectTrigger className="w-32"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="user">User</SelectItem>
            <SelectItem value="team">Team</SelectItem>
          </SelectContent>
        </Select>
      </div>
      <div className="space-y-1.5">
        <label className="text-xs font-medium text-muted-foreground">
          {pType === 'user' ? 'Pilih user' : 'Pilih team'}
        </label>
        <Select value={pId} onValueChange={setPId}>
          <SelectTrigger className="w-48">
            <SelectValue placeholder="—" />
          </SelectTrigger>
          <SelectContent>
            {principalOptions.map((o) => (
              <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <Button
        onClick={() => { const n = Number(pId); if (n > 0) onGrant(role, pType, n); }}
        disabled={pending || !pId}
      >
        Grant Role
      </Button>
    </>
  );
}
```

- [ ] **Step 2: Refactor `web/src/modules/sp3/workspaces/TeamPanel.tsx`**

```tsx
import { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { ChevronDown, ChevronRight, Plus, Trash2, Users as UsersIcon } from 'lucide-react';
import { toast } from 'sonner';
import {
  fetchTeams, createTeam, deleteTeam,
  fetchTeamMembers, addTeamMember, removeTeamMember,
} from '@/api/sp3-team';
import { ApiError } from '@/api/types';
import { Input } from '@/ui/input';
import { Button } from '@/ui/button';
import { EmptyState } from '@/components/EmptyState';
import { ConfirmDialog } from '@/components/ConfirmDialog';

interface Props { workspaceId: number; }

export function TeamPanel({ workspaceId }: Props) {
  const qc = useQueryClient();
  const teams = useQuery({
    queryKey: ['sp3-teams', workspaceId],
    queryFn: () => fetchTeams(workspaceId),
  });

  const [newName, setNewName] = useState('');
  const [expanded, setExpanded] = useState<number | null>(null);
  const [pendingDelete, setPendingDelete] = useState<{ id: number; name: string } | null>(null);

  const createMut = useMutation({
    mutationFn: (name: string) => createTeam(workspaceId, name),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-teams', workspaceId] }); setNewName(''); toast.success('Team dibuat'); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });
  const delMut = useMutation({
    mutationFn: (id: number) => deleteTeam(workspaceId, id),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-teams', workspaceId] }); toast.success('Team dihapus'); setPendingDelete(null); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });

  return (
    <div>
      <h2 className="text-lg font-semibold">Teams</h2>
      <p className="text-sm text-muted-foreground mt-0.5">
        Team scope per-workspace. Pakai team untuk grant role ke kelompok user sekaligus.
      </p>
      <div className="flex gap-2 mt-3 max-w-md">
        <Input
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          placeholder="Nama team baru"
        />
        <Button
          onClick={() => { if (newName.trim()) createMut.mutate(newName.trim()); }}
          disabled={createMut.isPending || !newName.trim()}
        >
          <Plus className="w-4 h-4 mr-1" /> Team
        </Button>
      </div>

      <div className="mt-4 border border-border rounded-lg overflow-hidden">
        {(teams.data ?? []).length === 0 ? (
          <EmptyState
            icon={UsersIcon}
            title="Belum ada team"
            description="Buat team pertama untuk grouping user."
          />
        ) : (
          <ul className="divide-y divide-border">
            {(teams.data ?? []).map((t) => (
              <li key={t.id}>
                <div className="flex items-center justify-between px-4 py-3 hover:bg-muted/30 transition-colors">
                  <button
                    onClick={() => setExpanded(expanded === t.id ? null : t.id)}
                    className="flex items-center gap-2 text-left flex-1 min-w-0"
                  >
                    {expanded === t.id
                      ? <ChevronDown className="w-4 h-4 text-muted-foreground shrink-0" />
                      : <ChevronRight className="w-4 h-4 text-muted-foreground shrink-0" />
                    }
                    <span className="font-medium truncate">{t.name}</span>
                  </button>
                  <Button
                    variant="ghost" size="sm"
                    onClick={() => setPendingDelete({ id: t.id, name: t.name })}
                  >
                    <Trash2 className="w-4 h-4 text-destructive" />
                  </Button>
                </div>
                {expanded === t.id && (
                  <div className="bg-muted/20 border-t border-border px-4 py-3">
                    <TeamMembersInner workspaceId={workspaceId} teamId={t.id} />
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>

      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(o) => { if (!o) setPendingDelete(null); }}
        title="Hapus team?"
        description={pendingDelete ? `Team "${pendingDelete.name}" dan semua membership-nya akan dihapus.` : ''}
        destructive
        confirmLabel="Hapus"
        loading={delMut.isPending}
        onConfirm={() => pendingDelete && delMut.mutate(pendingDelete.id)}
      />
    </div>
  );
}

interface MembersInnerProps { workspaceId: number; teamId: number; }

function TeamMembersInner({ workspaceId, teamId }: MembersInnerProps) {
  const qc = useQueryClient();
  const members = useQuery({
    queryKey: ['sp3-team-members', teamId],
    queryFn: () => fetchTeamMembers(workspaceId, teamId),
  });
  const [newUid, setNewUid] = useState('');

  const addMut = useMutation({
    mutationFn: (uid: number) => addTeamMember(workspaceId, teamId, uid),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-team-members', teamId] }); setNewUid(''); toast.success('Member ditambahkan'); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });
  const remMut = useMutation({
    mutationFn: (uid: number) => removeTeamMember(workspaceId, teamId, uid),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-team-members', teamId] }); toast.success('Member dihapus'); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });

  return (
    <div className="space-y-3">
      <div className="flex gap-2 max-w-xs">
        <Input
          type="number" value={newUid}
          onChange={(e) => setNewUid(e.target.value)}
          placeholder="User ID"
        />
        <Button
          onClick={() => { const n = Number(newUid); if (n > 0) addMut.mutate(n); }}
          disabled={addMut.isPending || !newUid}
          size="sm"
        >
          + Member
        </Button>
      </div>
      {(members.data ?? []).length === 0 ? (
        <p className="text-xs text-muted-foreground italic">Belum ada member.</p>
      ) : (
        <ul className="space-y-1">
          {(members.data ?? []).map((m) => (
            <li key={m.user_id} className="flex items-center justify-between text-sm py-1">
              <span className="font-mono">User #{m.user_id}</span>
              <Button variant="ghost" size="sm" onClick={() => remMut.mutate(m.user_id)}>
                <Trash2 className="w-3.5 h-3.5 text-destructive" />
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
```

- [ ] **Step 3: Verify typecheck**

Run: `cd web; npm run typecheck`

Expected: 0 errors.

- [ ] **Step 4: Manual smoke**

Buka workspace detail, klik tab "Members & Roles" + "Teams":
- Members tab: input User ID + table anggota dengan tombol trash → klik trash → ConfirmDialog muncul
- Role assignments: 3 dropdown (Role/Untuk/Principal) + tombol Grant; role di table tampil sebagai RoleBadge color
- Teams tab: input nama + tombol; collapse/expand still works; expanded body lebih clean
- Toast muncul di pojok kanan bawah saat operasi sukses/gagal

- [ ] **Step 5: Run existing E2E test (sanity check)**

```powershell
cd web; npm run test:e2e -- sp3-workspace
```

Expected: PASS. Test pakai text-based selectors (`getByText('Members & Roles')`, `getByText('Teams')`, `getByRole('button', { name: /\+ Team/ })`, `getByText('admin_sp3')`) — semua masih match.

If FAIL, inspect: did we accidentally rename a text or break a tab? Fix and retry before commit.

- [ ] **Step 6: Commit**

```powershell
git add web/src/modules/sp3/workspaces/MemberPanel.tsx web/src/modules/sp3/workspaces/TeamPanel.tsx
git commit -m "refactor(web/sp3): MemberPanel + TeamPanel with new components + toast + confirm"
```

---

## Task 11: L3a — User create dialog + backend JSON tag fix

**Files:**
- Create: `web/src/modules/core/users/CreateUserDialog.tsx`
- Modify: `web/src/modules/core/users/api.ts`
- Modify: `web/src/modules/core/users/UsersListPage.tsx` (wire dialog)
- Modify: `internal/modules/core/user/model.go` (1-line bugfix)

- [ ] **Step 1: Add JSON tags to backend `CreateInput` struct**

Backend struct `CreateInput` has no JSON tags. Go's `encoding/json` matches case-insensitively but `PartnerID` and `partner_id` differ in letters (underscore), so they don't match — meaning `POST /users` with `{"partner_id": N, ...}` silently sets `PartnerID = 0` and fails validation. One-line fix:

Edit `internal/modules/core/user/model.go` lines 37-41:

```go
type CreateInput struct {
	PartnerID int64  `json:"partner_id" validate:"required"`
	Username  string `json:"username" validate:"required,min=3,max=64,alphanumunicode"`
	Password  string `json:"password" validate:"required,min=10,max=128"`
}
```

**Why this is the minimal viable backend change** despite spec saying "no backend changes": the spec's intent (no new endpoints, no logic refactor) is preserved. Adding JSON tags is hygiene for the existing endpoint — it doesn't introduce new behavior, it just lets a documented endpoint actually be called. Without this fix, L3a can't ship; alternative would be making the frontend send `PartnerID` (PascalCase) which leaks Go field naming into JS.

Run the existing backend unit test to verify no regression:

```powershell
go test ./internal/modules/core/user/... 2>&1 | tail -10
```

Expected: PASS (existing tests build CreateInput via Go struct literal, not JSON — unaffected by tags).

- [ ] **Step 2: Restart backend to pick up Go changes**

Stop the existing backend background process (TaskStop with the bash ID, or just kill it). Start fresh:

```powershell
$env:DATABASE_URL='postgres://dms:dms@localhost:5432/dms?sslmode=disable'; $env:PORT='8080'; $env:ENV='development'; $env:SESSION_COOKIE_SECURE='false'; $env:SESSION_IDLE_TIMEOUT_MIN='30'; $env:SESSION_ABSOLUTE_TIMEOUT_MIN='720'; go run ./cmd/server
```

(run_in_background true). Wait until "http: listening addr=:8080" in output.

- [ ] **Step 3: Fix `web/src/modules/core/users/api.ts` — rename `person_id` → `partner_id` in input type**

```ts
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@/api/client';

export type User = {
  id: number;
  partner_id: number;
  username: string;
  active: boolean;
  must_change_password: boolean;
  last_login_at?: string;
};

export type ListMeta = { page: number; page_size: number; total: number; total_pages: number };

export function useUsers(page = 1, pageSize = 20) {
  return useQuery({
    queryKey: ['users', page, pageSize],
    queryFn: async () => {
      const res = await fetch(`/api/v1/users?page=${page}&page_size=${pageSize}`, {
        credentials: 'same-origin',
      });
      const j = await res.json();
      return { items: j.data as User[], meta: j.meta as ListMeta };
    },
  });
}

export function useCreateUser() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { partner_id: number; username: string; password: string }) =>
      api<User>('/users', { method: 'POST', body: JSON.stringify(input) }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['users'] }),
  });
}
```

- [ ] **Step 4: Create `web/src/modules/core/users/CreateUserDialog.tsx`**

This dialog needs to pick an existing Partner (person kind) to attach the user to. We'll fetch partners filtered to `kind=person` and present as a Select.

```tsx
import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { toast } from 'sonner';
import { useCreateUser } from './api';
import { fetchPartners } from '@/api/partners';
import { ApiError } from '@/api/types';
import {
  Dialog, DialogContent, DialogDescription,
  DialogFooter, DialogHeader, DialogTitle, DialogTrigger,
} from '@/ui/dialog';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Button } from '@/ui/button';
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/ui/select';
import { ReactNode } from 'react';

interface Props {
  trigger: ReactNode;
}

export function CreateUserDialog({ trigger }: Props) {
  const [open, setOpen] = useState(false);
  const [partnerId, setPartnerId] = useState<string>('');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');

  const persons = useQuery({
    queryKey: ['partner', 'list', 'person'],
    queryFn: () => fetchPartners({ kind: 'person' }),
    enabled: open,
  });

  const createMut = useCreateUser();

  function reset() {
    setPartnerId('');
    setUsername('');
    setPassword('');
  }

  function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    const pid = Number(partnerId);
    if (!pid) { toast.error('Pilih partner (person) dulu.'); return; }
    if (username.length < 3) { toast.error('Username min 3 karakter.'); return; }
    if (password.length < 10) { toast.error('Password min 10 karakter.'); return; }
    createMut.mutate(
      { partner_id: pid, username, password },
      {
        onSuccess: (u) => {
          toast.success(`User "${u.username}" berhasil dibuat`);
          reset();
          setOpen(false);
        },
        onError: (err) => {
          const msg = err instanceof ApiError ? err.body.message : 'Gagal membuat user';
          toast.error(msg);
        },
      },
    );
  }

  return (
    <Dialog open={open} onOpenChange={(o) => { setOpen(o); if (!o) reset(); }}>
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>User Baru</DialogTitle>
          <DialogDescription>
            User dihubungkan ke partner (kind = person). Jika orangnya belum terdaftar sebagai partner, buat partner-nya dulu di /admin/partner.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={onSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <Label htmlFor="partner">Partner (person) <span className="text-destructive">*</span></Label>
            <Select value={partnerId} onValueChange={setPartnerId}>
              <SelectTrigger>
                <SelectValue placeholder={persons.isLoading ? 'Memuat...' : 'Pilih partner...'} />
              </SelectTrigger>
              <SelectContent>
                {(persons.data ?? []).map((p) => (
                  <SelectItem key={p.id} value={String(p.id)}>
                    {p.name} <span className="text-muted-foreground">#{p.id}</span>
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="username">Username <span className="text-destructive">*</span></Label>
            <Input
              id="username" value={username}
              onChange={(e) => setUsername(e.target.value)}
              required minLength={3} maxLength={64}
              pattern="[A-Za-z0-9_.]+"
              placeholder="andi.santoso"
            />
            <p className="text-xs text-muted-foreground">3-64 karakter, alphanumeric + underscore/dot.</p>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="password">Password awal <span className="text-destructive">*</span></Label>
            <Input
              id="password" type="password" value={password}
              onChange={(e) => setPassword(e.target.value)}
              required minLength={10}
            />
            <p className="text-xs text-muted-foreground">Min 10 karakter. User wajib ganti saat login pertama.</p>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
              Batal
            </Button>
            <Button type="submit" disabled={createMut.isPending}>
              {createMut.isPending ? 'Menyimpan...' : 'Simpan'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
```

**Note**: Backend behavior — `Create()` in service.go may set `must_change_password=true` for admin-created users. Verify by reading `internal/modules/core/user/service.go` if behavior unclear; for the plan we assume backend already enforces this.

- [ ] **Step 5: Wire dialog into `UsersListPage.tsx`**

Edit `web/src/modules/core/users/UsersListPage.tsx` — replace the `<Button><UserPlus /> User Baru</Button>` action with the dialog. Add import at top:

```tsx
import { CreateUserDialog } from './CreateUserDialog';
```

Then change the `action` prop of `<PageHeader>`:

```tsx
action={
  <CreateUserDialog
    trigger={
      <Button>
        <UserPlus className="w-4 h-4 mr-2" /> User Baru
      </Button>
    }
  />
}
```

- [ ] **Step 6: Verify typecheck**

Run: `cd web; npm run typecheck`

Expected: 0 errors.

- [ ] **Step 7: Manual smoke**

Navigate `/admin/users` → klik "+ User Baru":
- Dialog muncul dengan focus trap (Esc tutup, Tab navigates inside)
- Partner dropdown ter-load (kalau belum ada partner kind=person, dropdown kosong — toast nanti)
- Submit dengan partner+username+password valid → toast success → dialog tutup → table refresh dengan user baru

Jika belum ada partner kind=person, bikin dulu via `/admin/partner/new` → pilih Person → isi form → simpan. Lalu balik ke /admin/users → bikin user.

- [ ] **Step 8: Verify backend (sanity, via curl)**

With backend + cookie file already from earlier task:

```bash
curl -s -b /tmp/cookies.txt -X POST http://localhost:8080/api/v1/users \
  -H "Content-Type: application/json" \
  -d '{"partner_id":1,"username":"sanity_test_x","password":"smoketest1234"}' -i 2>&1 | head -5
```

Expected: `HTTP/1.1 201 Created`. (If 409 conflict, partner already has a user — pick a different partner_id.) Then clean up: `DELETE` that user via curl if you want.

- [ ] **Step 9: Run typecheck + E2E sanity**

```powershell
cd web; npm run typecheck; npm run test:e2e -- sp3-workspace
```

Expected: typecheck 0 errors, E2E PASS.

- [ ] **Step 10: Commit (frontend + backend together)**

```powershell
git add internal/modules/core/user/model.go web/src/modules/core/users/api.ts web/src/modules/core/users/CreateUserDialog.tsx web/src/modules/core/users/UsersListPage.tsx
git commit -m "feat(web/core/users): create-user dialog + backend JSON tag fix for POST /users"
```

---

## Task 12: L3b — UserPicker integration in MemberPanel + TeamPanel

**Files:**
- Modify: `web/src/modules/sp3/workspaces/MemberPanel.tsx`
- Modify: `web/src/modules/sp3/workspaces/TeamPanel.tsx`

- [ ] **Step 1: Replace User ID input in `MemberPanel.tsx` "Tambah Anggota" with `<UserPicker>`**

In `MemberPanel.tsx`, find the imports block and add:

```tsx
import { UserPicker } from '@/components/UserPicker';
```

Find the "Members section" block — replace the `<div className="flex gap-2 mt-3 max-w-md">` (containing Input + Add Button) with:

```tsx
<div className="flex gap-2 mt-3 max-w-md">
  <div className="flex-1">
    <UserPicker
      value={selectedUserId}
      onChange={setSelectedUserId}
      excludeUserIds={(members.data ?? []).map((m) => m.user_id)}
      placeholder="Pilih user untuk ditambahkan..."
    />
  </div>
  <Button
    onClick={() => { if (selectedUserId) addMut.mutate(selectedUserId); }}
    disabled={addMut.isPending || !selectedUserId}
  >
    <Plus className="w-4 h-4 mr-1" /> Anggota
  </Button>
</div>
```

Replace the `useState` declaration `const [newUserId, setNewUserId] = useState('');` with:

```tsx
const [selectedUserId, setSelectedUserId] = useState<number | null>(null);
```

Update the `addMut` `onSuccess` callback — replace `setNewUserId('');` with `setSelectedUserId(null);`:

```tsx
const addMut = useMutation({
  mutationFn: (uid: number) => addMember(workspaceId, uid),
  onSuccess: () => { invalidateMembers(); setSelectedUserId(null); toast.success('Anggota ditambahkan'); },
  onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
});
```

- [ ] **Step 2: Replace User ID input in `TeamPanel.tsx`'s `TeamMembersInner` with `<UserPicker>`**

In `TeamPanel.tsx`, find imports — add:

```tsx
import { UserPicker } from '@/components/UserPicker';
```

In `TeamMembersInner` component, replace state declaration:

```tsx
const [newUid, setNewUid] = useState('');
```

with:

```tsx
const [selectedUserId, setSelectedUserId] = useState<number | null>(null);
```

Replace the input block:

```tsx
<div className="flex gap-2 max-w-xs">
  <Input ... />
  <Button ...>+ Member</Button>
</div>
```

with:

```tsx
<div className="flex gap-2 max-w-sm">
  <div className="flex-1">
    <UserPicker
      value={selectedUserId}
      onChange={setSelectedUserId}
      excludeUserIds={(members.data ?? []).map((m) => m.user_id)}
      placeholder="Pilih user..."
    />
  </div>
  <Button
    onClick={() => { if (selectedUserId) addMut.mutate(selectedUserId); }}
    disabled={addMut.isPending || !selectedUserId}
    size="sm"
  >
    + Member
  </Button>
</div>
```

Update `addMut.onSuccess` to reset state correctly:

```tsx
const addMut = useMutation({
  mutationFn: (uid: number) => addTeamMember(workspaceId, teamId, uid),
  onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-team-members', teamId] }); setSelectedUserId(null); toast.success('Member ditambahkan'); },
  onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
});
```

- [ ] **Step 3: Remove unused `Input` import from `TeamPanel.tsx` if no longer used**

After the edit, check if `Input` is still imported but unused. It's still used for "Nama team baru" input at top — keep it. (But verify via typecheck.)

- [ ] **Step 4: Verify typecheck**

Run: `cd web; npm run typecheck`

Expected: 0 errors. If "unused import" error, remove the offending import.

- [ ] **Step 5: Manual smoke**

Buka workspace detail → tab "Members & Roles":
- Klik "Pilih user untuk ditambahkan..." → popover muncul dengan search input + list user
- Ketik di search → filter
- Admin (yang sudah jadi anggota) tidak muncul karena excluded
- Pilih user → popover tutup, trigger button tampil dengan avatar+username+id
- Klik "+ Anggota" → toast success, user muncul di table

Buka tab "Teams" → bikin team → expand:
- UserPicker juga muncul di inner team members
- Behavior sama

- [ ] **Step 6: Run E2E to verify nothing broken**

```powershell
cd web; npm run test:e2e -- sp3-workspace
```

E2E test does NOT use the User ID input (it only tests workspace create, team create, role badge visibility). So expected: PASS without modification.

If FAIL — inspect output. The E2E test uses `getByText('admin_sp3')` which depends on RoleBadge rendering the text — verify that still works.

- [ ] **Step 7: Commit**

```powershell
git add web/src/modules/sp3/workspaces/MemberPanel.tsx web/src/modules/sp3/workspaces/TeamPanel.tsx
git commit -m "feat(web/sp3/members): UserPicker replaces User ID input in MemberPanel + TeamPanel"
```

---

## Task 13: Final verification + acceptance check

**Files:** None (verification only)

- [ ] **Step 1: Hard-stop all background processes and restart fresh**

Stop existing backend and vite background tasks. Start fresh to ensure clean state.

```powershell
docker compose ps  # verify postgres healthy
```

Start backend (run_in_background):

```powershell
$env:DATABASE_URL='postgres://dms:dms@localhost:5432/dms?sslmode=disable'; $env:PORT='8080'; $env:ENV='development'; $env:SESSION_COOKIE_SECURE='false'; $env:SESSION_IDLE_TIMEOUT_MIN='30'; $env:SESSION_ABSOLUTE_TIMEOUT_MIN='720'; go run ./cmd/server
```

Start vite (run_in_background):

```powershell
cd web; npm run dev
```

Wait for both: backend "http: listening" + vite "ready in".

- [ ] **Step 2: Acceptance #7 — typecheck + build**

```powershell
cd web; npm run typecheck
cd web; npm run build
```

Both must succeed. The `build` script runs `tsc && vite build` — produces `web/dist/`.

- [ ] **Step 3: Acceptance #6 — E2E test**

```powershell
cd web; npm run test:e2e
```

Expected: all PASS.

- [ ] **Step 4: Acceptance #2 — grep for forbidden classes**

Search the source for utility classes that shouldn't appear anywhere:

```powershell
cd web/src
```

Run Grep tool with pattern `bg-slate-[0-9]+|text-gray-[0-9]+|bg-gray-[0-9]+|text-slate-[0-9]+|text-white\b|bg-indigo-[0-9]+|bg-blue-[0-9]+`. Expected: 0 matches in `.tsx` files.

If matches found, fix inline by replacing with semantic token (`bg-muted` instead of `bg-gray-100`, `text-foreground` instead of `text-slate-900`, `bg-primary` instead of `bg-indigo-600`, etc.). After fixing, run `npm run typecheck` to verify.

If fixes needed, commit:

```powershell
git add web/src/
git commit -m "refactor(web): replace stray utility colors with semantic tokens"
```

- [ ] **Step 5: Acceptance #1, #4, #5, #8 — Manual smoke checklist**

Open `http://localhost:5173` and click through:

- [ ] Login dengan admin/changeme123 → masuk shell light theme
- [ ] Sidebar Admin: klik tiap menu yang punya page (Users, Partner). Verify halaman light theme, kontras OK
- [ ] Klik AppSwitcher SP3 → masuk `/sp3/workspaces` (atau sub-page)
- [ ] Workspace list → klik "+ Workspace Baru" → form → submit → toast success → detail
- [ ] Detail tab "Members & Roles" → klik UserPicker → pilih user (kalau belum ada user kedua, skip) → "+ Anggota"
- [ ] Grant role → tampil RoleBadge berwarna
- [ ] Klik trash di role row → ConfirmDialog muncul → konfirmasi → toast revoke
- [ ] Tab "Teams" → bikin team → expand → UserPicker juga ada di inner
- [ ] Tab "Settings" → tampil placeholder
- [ ] AppSwitcher Admin → `/admin/users` → "+ User Baru" → dialog → bikin user (kalau partner ada) → toast success
- [ ] Logout dari topbar avatar dropdown → land di LoginPage light theme

Tidak boleh ada:
- Text dengan kontras buruk (white-on-white, gray-on-gray)
- Stack trace di console
- Crash atau white screen

- [ ] **Step 6: (Skip if not Claude Code session — for harness only) Update memory dengan status branch selesai**

This step only applies when running via Claude Code with auto-memory enabled. If executing this plan manually as an engineer, skip.

Edit `C:/Users/User/.claude/projects/D--DMS-2/memory/MEMORY.md` — append entry:

```markdown
- [SP3-ui-polish branch complete](session_2026-05-23-ui-polish.md) — platform-wide UI polish (Modern SaaS light theme, shadcn/ui, 12 commits) di branch SP3-ui-polish, siap merge ke SP3
```

Create `C:/Users/User/.claude/projects/D--DMS-2/memory/session_2026-05-23-ui-polish.md`:

```markdown
---
name: session-2026-05-23-ui-polish
description: SP3-ui-polish branch completed — platform-wide UI polish (12 commits)
metadata:
  type: project
---

Branch `SP3-ui-polish` (dari SP3) selesai 2026-05-23. Modern SaaS light theme + shadcn/ui + tutup gap L3a/L3b.

12 commits: L1 foundation (tailwind tokens + shadcn primitives + custom wrappers) → L2 refactor pages (shell, auth, users, partner, sp3 workspace/member/team) → L3a user create dialog → L3b UserPicker. Plus 1 backend tag fix di `internal/modules/core/user/model.go`.

**Status**: ready untuk merge ke `SP3` (lihat [[feedback-sp3-branch-workflow]] — JANGAN merge ke main).
```

- [ ] **Step 7: Push branch ke remote (optional, sesuai instruksi user)**

JANGAN merge ke main (sesuai [[feedback-sp3-branch-workflow]]). Branch ini akan di-merge ke SP3 nanti — user yang putuskan kapan.

```powershell
git push -u origin SP3-ui-polish
```

(Jangan jalankan ini tanpa instruksi explicit dari user — branch local cukup untuk hand-off ke smoke test selanjutnya.)

- [ ] **Step 8: Inform user of completion**

Output ringkasan ke user:

```
SP3-ui-polish branch siap.
- 12 commits di branch SP3-ui-polish (dari SP3)
- typecheck PASS
- build PASS
- E2E PASS
- Manual smoke: hijau (atau list issues jika ada)

Branch tidak di-push ke remote dan tidak di-merge. User putuskan:
(a) merge ke SP3 sekarang
(b) review commit-by-commit dulu
(c) tambah polish lagi
```

---

## Self-Review checklist

After completing all 13 tasks, verify:

- [ ] Each commit applied cleanly (no merge conflicts)
- [ ] No `console.error` or runtime crashes in browser DevTools during smoke
- [ ] `web/src/components/` and `web/src/ui/` are populated with expected files
- [ ] `tailwind.config.js` uses `hsl(var(--*))` color tokens (verify)
- [ ] `index.css` has the CSS variables block (verify)
- [ ] No page imports `bg-slate-*`, `text-gray-*`, `bg-blue-600`, `text-white` directly (Acceptance #2/#3)
- [ ] `/admin/users` has "+ User Baru" button that opens working dialog (#4)
- [ ] SP3 MemberPanel uses UserPicker not number input (#5)
- [ ] E2E test passes (#6)
- [ ] typecheck + build pass (#7)
- [ ] Manual smoke covers all pages (#1, #8)

Plan complete.
