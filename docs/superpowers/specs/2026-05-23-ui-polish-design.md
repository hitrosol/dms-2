# UI Polish (Platform-Wide) — Design Spec

**Date**: 2026-05-23
**Branch**: `SP3-ui-polish` (from `SP3`)
**Scope**: Frontend only (`web/`). Tidak ada perubahan backend (lihat "Decisions Locked" — UserPicker pakai client-side filter).

## Motivation

Smoke test SP3 Plan 1 (2026-05-23) mengungkap UI yang user sebut "jelek sekali":

1. Shell pakai dark theme (`bg-slate-950 text-white`) tapi banyak page pakai utility light-theme (`text-gray-500`, `bg-gray-50`) — kontras buruk, beberapa text tidak terbaca.
2. Tailwind config kosong — tidak ada design token, tiap page styling ad-hoc.
3. Gap fungsional: `/admin/users` tidak ada form create; SP3 MemberPanel minta input User ID angka (tidak ada user picker).
4. 6 placeholder routes di core (`/admin/groups`, `/admin/permissions`, `/admin/modules`, `/admin/settings`, `/admin/audit`, `/admin/sessions`) berisi `<div>(placeholder)</div>` — bukan scope branch ini.

Backend SP3 Plan 1 sudah verified fungsional (E2E pass, API responsif). Branch ini fokus polish UI + tutup 2 gap fungsional (user create form + user picker).

## Design Direction

**Modern SaaS** (Linear / Notion vibe) — light theme dengan accent indigo, spacing lega, rounded-md, soft shadow, list bukan tabel padat. Dipilih dari 3 opsi (vs Corporate/Government dan Dark Enterprise).

**Palette accent**: Indigo (`#6366f1` = `brand-500`). Lanjutkan warna AppSwitcher dan LoginPage yang sudah ada — migrasi paling mudah.

## Section 1 — Design Tokens

Definisikan di `web/tailwind.config.js` sebagai `theme.extend`. Semua page wajib pakai token, tidak boleh hardcode warna.

### Palette

**Surface (neutral / stone)**:
- `surface-white` `#ffffff` — panel/card bg
- `surface-50` `#fafaf9` — page bg
- `surface-100` `#f5f5f4` — input bg, hover surface
- `border` `#e7e5e4` — semua border default
- `muted` `#78716c` — text muted, helper text
- `text` `#1c1917` — text default

**Brand (indigo)**:
- `brand-50` `#eef2ff` — badge bg, active sidebar
- `brand-200` `#c7d2fe`
- `brand-400` `#818cf8`
- `brand-500` `#6366f1` — primary accent (button, focus ring)
- `brand-600` `#4f46e5` — hover state
- `brand-800` `#3730a3` — text on brand-50

**Semantic state**:
- `success` `#10b981` (bg-emerald-100 + text-emerald-800 untuk badge)
- `warning` `#f59e0b` (bg-amber-100 + text-amber-800)
- `danger` `#ef4444` (bg-red-100 + text-red-800)
- `info` `#0ea5e9` (bg-sky-100 + text-sky-800)

### Typography

- Sans: `Inter` (Google Fonts) → fallback `ui-sans-serif, system-ui`
- Mono: `JetBrains Mono` → fallback `ui-monospace, monospace`
- Scale:
  - H1 page title: `text-2xl font-semibold` (24px)
  - H2 section: `text-lg font-semibold` (18px)
  - Body: `text-sm` (14px)
  - Muted/helper: `text-xs text-muted` (12px)
  - Code/slug: `font-mono text-xs`

### Spacing, radius, shadow

- Spacing: Tailwind default 4px step. Page padding `p-8`. Section gap `space-y-6`.
- Radius (pakai Tailwind defaults, tidak perlu extend):
  - `rounded-md` 6px — input, button, badge
  - `rounded-xl` 12px — card, modal (sedikit lebih bulat untuk vibe "soft modern")
- Shadow:
  - `shadow-sm` `0 1px 3px rgba(0,0,0,0.04)` — card default
  - `shadow-md` `0 4px 12px rgba(0,0,0,0.06)` — elevated card
  - `shadow-lg` `0 12px 32px rgba(0,0,0,0.10)` — modal

## Section 2 — Shell Layout

Migrasi dari dark theme ke light. File: `web/src/app/shell/Layout.tsx`, `AppSwitcher.tsx`, `Sidebar.tsx`, `Topbar.tsx`.

**AppSwitcher**:
- Lebar `w-14` (56px), `bg-white border-r border-border`, padding `py-3.5 px-2`, gap `8px`
- App tile: `w-9 h-9 rounded-lg`. Aktif: `bg-brand-500 text-white shadow-sm`. Inaktif: `bg-surface-100 text-muted hover:bg-surface-100`.

**Sidebar**:
- Lebar `w-52` (208px), `bg-white border-r border-border`, padding `py-4`
- Section header: `px-5 text-xs uppercase tracking-wider text-muted font-semibold`
- Menu item dengan icon (lucide-react) di kiri, `gap-2`, padding `px-5 py-2`
- Aktif: `bg-brand-50 text-brand-800 font-medium border-r-2 border-brand-500`
- Inaktif: `text-text/80 hover:bg-surface-100`

**Topbar**:
- Tinggi `h-12` (48px), `bg-white border-b border-border`, padding `px-5`
- Kiri: breadcrumb (mis. "Admin / Users") — pakai `useLocation` derive dari path
- Kanan: avatar + username + dropdown (logout, change password)
- Avatar: `w-7 h-7 rounded-full bg-brand-500 text-white text-xs font-semibold`

**Main area**:
- `bg-surface-50` (page bg)
- Padding `p-8`
- Konten di-wrap `<PageContainer>`

## Section 3 — Page Templates

3 template reusable di `web/src/components/templates/` (atau inline pattern):

### List Page (`Workspace`, `Users`, `Partner`)
```
<PageContainer>
  <PageHeader title subtitle action />
  <Card>
    {/* Toolbar is inline pattern, bukan komponen sendiri: */}
    <div className="px-4 py-3 border-b flex gap-2"><Input search /><Button filter /></div>
    <DataTable />   {/* atau <RowList /> — lihat di bawah */}
    <div className="px-4 py-2 border-t flex justify-between"><Pagination /></div>
  </Card>
</PageContainer>
```
**Layout pilihan dalam Card**:
- **`<DataTable>`** untuk data dengan banyak kolom (Users dengan id/username/active/must_change_password; Role Assignments dengan role/principal). Padat informasi.
- **`<RowList>`** (pattern inline, bukan komponen sendiri — list `<div>` dengan flex layout) untuk entitas visual: Workspace (avatar+name+meta+badge+arrow), Partner. Lebih lega, 1 baris per entitas.

Penggunaan:
- Workspace list, Partner list → RowList
- Users list, Members table, Role Assignments table, Teams (di-collapsed) → DataTable

### Detail Page Tabbed (`Workspace`, `Partner`)
```
<PageContainer>
  <BackLink to=parent />
  <DetailHeader avatar title meta actions={Edit, Delete} />
  <Tabs>
    <TabsList>Overview, Anggota, Teams, Settings</TabsList>
    <TabsContent>...</TabsContent>
  </Tabs>
</PageContainer>
```

### Form Page (`New Workspace`, `New User`)
```
<PageContainer>
  <BackLink to=parent />
  <PageHeader title subtitle />
  <Card max-w-xl>  {/* 576px, single column, comfortable line length */}
    <FormField label helper error required>
      <Input />
    </FormField>
    <FormActions>
      <Button variant=secondary>Batal</Button>
      <Button type=submit>Simpan</Button>
    </FormActions>
  </Card>
</PageContainer>
```

## Section 4 — Components

### shadcn/ui (generate ke `web/src/ui/`)

Install via shadcn CLI. **Tidak ada npm dep tambahan untuk components** — semua source di-copy ke repo:

- `button`, `input`, `label`, `textarea`
- `card`, `separator`, `badge`, `avatar`, `alert`
- `tabs`, `table`, `skeleton`
- `dialog`, `dropdown-menu`, `select`, `popover`, `command` (untuk combobox)
- `toast` (pakai `sonner`)
- `checkbox`, `switch`

Deps yang masuk `package.json` (transitively dari shadcn):
- `@radix-ui/react-*` (dialog, dropdown-menu, popover, select, slot, tabs, label)
- `lucide-react` (icons)
- `cmdk` (command palette)
- `sonner` (toast)
- `class-variance-authority`, `clsx`, `tailwind-merge` (style utilities)
- `tailwindcss-animate` (Tailwind plugin)

### Custom wrappers (di `web/src/components/`)

- **`PageHeader`** — `{title, subtitle?, action?}` slot. Dipakai semua page.
- **`PageContainer`** — `<div className="p-8 max-w-[1280px] mx-auto">{children}</div>`.
- **`EmptyState`** — `{icon, title, description?, cta?}`. Ganti placeholder text.
- **`DataTable<T>`** — wrap shadcn `<Table>` + toolbar (search input) + pagination footer. Props: `columns`, `data`, `onSearch?`, `pagination?`.
- **`ErrorBoundary`** — class component, tangkap render error per page.
- **`UserPicker`** — combobox: trigger `<Button variant=outline>`, popover berisi `<Command>` dengan search input + list user (avatar + username + name + id + active badge). Props: `value, onChange, excludeUserIds?`. Implementation: fetch full list via existing `GET /users` (atau pakai react-query cache yang sudah ada), filter di-memory by username substring. Lihat "Decisions Locked".
- **`ConfirmDialog`** — wrap `<Dialog>` + judul + body + tombol Batal/Konfirmasi. Variant destructive untuk delete (tombol merah).
- **`StatusBadge`** — `Badge` dengan variant `aktif | nonaktif | draft | approved | archived` — bg+text dari semantic palette. Dipakai untuk entitas yang punya field status (user.active, document.state). Workspace di mockup tidak punya status field — kalau dipakai di mockup, hapus atau ganti dengan meta lain.
- **`RoleBadge`** — `Badge` font-mono, variant per SP3 role (`drafter`, `reviewer`, `approver`, `admin_sp3`, `user`). Warna berbeda per role.

### Icons

`lucide-react` — outline 24px, tree-shakable. Standar untuk shadcn projects. Ganti emoji placeholder di sidebar dan tombol.

## Section 5 — States, Accessibility, Migration

### Loading · Empty · Error

- **Loading**: `<Skeleton>` per-section (BUKAN spinner full-page). 3-4 skeleton rows untuk list, beberapa skeleton blocks untuk detail.
- **Empty**: `<EmptyState>` dengan icon `lucide-react`, judul, deskripsi, dan CTA primary (mis. "+ Workspace Baru").
- **Error**: card dengan border `border-danger/20`, icon warning, message dari `error.message`, tombol "Coba lagi" yang trigger refetch.

### Toast (`sonner`)

- Posisi: `bottom-right`, auto-dismiss 4s.
- Success: setelah create/update/delete mutation sukses.
- Error: setelah mutation gagal — tampilkan `error.message` dari API response (sudah ada di `ApiError.body.message`).
- Mengganti semua inline alert + console.error feedback yang sekarang ada.

### Accessibility

- **Kontras**: WCAG AA. Semua kombinasi text/bg yang dipilih di token sudah lulus AA (verified via WebAIM contrast checker).
- **Keyboard nav**: Tab order natural. Focus ring `ring-2 ring-brand-500 ring-offset-2` (Radix sudah default).
- **Modal**: focus trap + Esc close (Radix Dialog handle).
- **Form**: `<Label htmlFor>` ke input. Error message ke `aria-describedby` input.
- **Status badge**: WAJIB ada text label, jangan andalkan warna saja (mis. "aktif" bukan cuma dot hijau).

### Migration plan — urutan commit dalam branch `SP3-ui-polish`

**L1 — Foundation (3-4 commits)**:
1. `chore(web): tailwind tokens + Inter/JetBrains Mono font setup`
2. `chore(web): install shadcn/ui CLI + generate primitives`
3. `feat(web/components): PageHeader, PageContainer, EmptyState, DataTable`
4. `feat(web/components): UserPicker, ConfirmDialog, StatusBadge, RoleBadge`

**L2 — Refactor pages (1 commit per area, ~6 commits)**:
5. `refactor(web/shell): light theme + breadcrumb + icon menu`
6. `refactor(web/auth): LoginPage + ChangePasswordPage to light theme`
7. `refactor(web/core/users): UsersListPage with DataTable + search`
8. `refactor(web/core/partner): list/detail/form with new templates`
9. `refactor(web/sp3/workspace): list + form + detail with new templates`
10. `refactor(web/sp3): MemberPanel + TeamPanel with new components`

**L3a — User create form (1 commit)**:
11. `feat(web/core/users): create-user dialog + wire to POST /users`

**L3b — UserPicker integration (1 commit)**:
12. `feat(web/sp3/members): UserPicker replaces User ID input` (client-side filter, no backend change)

Final: smoke test branch, kalau hijau merge ke `SP3`.

### Non-goals (eksplisit BUKAN scope branch ini)

- ❌ 6 placeholder routes core (`groups`, `permissions`, `modules`, `settings`, `audit`, `sessions`) — masuk task Phase 1 core terpisah
- ❌ Dark mode toggle — light only dulu
- ❌ Internationalization (i18n) — copy tetap Indonesian static
- ❌ Mobile responsive — desktop only (≥1024px) untuk use case internal
- ❌ Animation/transitions heavy — pakai default Radix saja
- ❌ Refactor backend API — nol perubahan backend
- ❌ Update existing E2E test — biarkan pass dengan selector text-based yang sudah ada

## Acceptance Criteria

Branch dianggap selesai jika:

1. Semua page (Login, ChangePassword, Users, Partner ×3, Workspace ×3, MemberPanel, TeamPanel) pakai light theme + komponen dari `web/src/ui/` atau `web/src/components/`.
2. Tidak ada utility class light-on-dark conflict (mis. `text-gray-500` di dalam `bg-slate-950`).
3. Tailwind tokens tertanam di `tailwind.config.js`; tidak ada hardcoded color hex atau utility class warna mentah (mis. `bg-slate-950`, `text-gray-500`) di `.tsx` files — semua via token (`bg-surface-50`, `text-muted`, `bg-brand-500`, dll).
4. `/admin/users` punya tombol "+ User Baru" yang buka modal dan create user via API.
5. SP3 MemberPanel "Tambah Anggota" pakai `<UserPicker>` dengan search, bukan input User ID angka.
6. Existing E2E test (`web/tests/e2e/sp3-workspace.spec.ts`) tetap PASS.
7. `npm run typecheck` PASS, `npm run build` PASS.
8. Manual smoke: login, navigate semua page, create workspace, add member via picker, grant role, create user via modal — tidak ada kontras buruk, tidak ada placeholder utility class yang lolos.

## Decisions Locked

- **UserPicker data source**: client-side filter. UserPicker fetch `GET /users` (existing list endpoint, no `?q=` param), filter di-memory. Aman selama user count < 100 (dev/internal). Backend `?q=` search ditunda sampai ada kebutuhan riil. Commit #12 (optional backend search) di-skip default.
- **Destructive confirmation**: pakai `<ConfirmDialog>` untuk semua delete action (workspace, team, user, partner, member, role assignment) — konsistensi visual. Tidak pakai `window.confirm()` native.
- **No backend changes**: branch ini murni frontend. Existing endpoint list/get/post yang sudah ada cukup untuk semua user story.
