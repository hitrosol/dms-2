import { test, expect, type Page } from '@playwright/test';

/**
 * SP3 workspace happy path after shell-notion redesign:
 *   login → land on /sp3 (Landing)
 *   → click "Workspace baru" in sidebar → form
 *   → submit → redirect to /sp3/workspaces/:id (Home)
 *   → click Settings → /sp3/workspaces/:id/settings
 *   → Teams tab → create team
 *   → Members & Roles tab → verify admin_sp3 role badge
 *
 * Workspace list no longer exists as a dedicated page — sidebar IS the list.
 * Settings page hosts Members/Teams/General tabs (previously in Detail).
 */
test('sp3 workspace create + team + auto admin_sp3 role assignment', async ({ page }) => {
  const wsName = `QA Workspace ${Date.now()}`;
  const teamName = `QA Team ${Date.now()}`;

  await loginAsAdmin(page);

  // After login, land on /sp3 (the redirect from /)
  await page.goto('/');
  await expect(page).toHaveURL(/\/sp3$/);
  // Landing empty state
  await expect(page.getByRole('heading', { name: 'Pilih workspace' })).toBeVisible();

  // ── Create new workspace via sidebar "Workspace baru" CTA ───────────────
  await page.getByRole('link', { name: /Workspace baru/ }).click();
  await expect(page).toHaveURL(/\/sp3\/workspaces\/new$/);
  await expect(page.getByRole('heading', { name: 'Workspace Baru' })).toBeVisible();

  await page.fill('input[placeholder="HRD Pusat"]', wsName);
  await page.click('button[type="submit"]:has-text("Simpan")');

  // ── Should redirect to /sp3/workspaces/:id (Home page) ──────────────────
  await expect(page).toHaveURL(/\/sp3\/workspaces\/\d+$/);
  await expect(page.locator('h1', { hasText: wsName })).toBeVisible();
  // Home page has a Settings button
  await expect(page.getByRole('link', { name: /Settings/ })).toBeVisible();

  // ── Navigate to Settings ────────────────────────────────────────────────
  await page.getByRole('link', { name: /Settings/ }).click();
  await expect(page).toHaveURL(/\/sp3\/workspaces\/\d+\/settings$/);
  await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible();

  // Verify all 3 tabs present (Radix Tabs use role="tab")
  await expect(page.getByRole('tab', { name: 'Members & Roles' })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Teams' })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'General' })).toBeVisible();

  // ── Switch to Teams tab → create team ───────────────────────────────────
  await page.getByRole('tab', { name: 'Teams' }).click();
  await expect(page.getByRole('heading', { name: 'Teams' })).toBeVisible();
  await expect(page.getByText('Belum ada team')).toBeVisible();

  await page.fill('input[placeholder="Nama team baru"]', teamName);
  await page.getByRole('button', { name: 'Team', exact: true }).click();

  // Team should appear in list
  await expect(page.locator('li', { hasText: teamName })).toBeVisible();

  // ── Switch to Members & Roles tab → verify admin_sp3 role ──────────────
  await page.getByRole('tab', { name: 'Members & Roles' }).click();
  await expect(page.getByRole('heading', { name: 'Role Assignments' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Anggota Workspace' })).toBeVisible();

  // RoleBadge renders the role as text inside a Badge div
  await expect(page.getByText('admin_sp3', { exact: true }).first()).toBeVisible();
});

/**
 * Robust admin login: try both candidate passwords, rotate if must-change.
 */
async function loginAsAdmin(page: Page) {
  const candidates = ['changeme123', 'newpass123'];
  let loggedIn = false;
  let mustChange = false;
  for (const pwd of candidates) {
    const res = await page.request.post('/api/v1/auth/login', {
      data: { username: 'admin', password: pwd },
      headers: { 'Content-Type': 'application/json' },
      failOnStatusCode: false,
    });
    if (res.ok()) {
      const body = await res.json();
      const data = body.data ?? body;
      mustChange = !!data.must_change_password;
      loggedIn = true;
      break;
    }
  }
  if (!loggedIn) throw new Error('admin login failed with all candidate passwords');

  if (mustChange) {
    const rot = await page.request.post('/api/v1/auth/change-password', {
      data: { current: 'changeme123', new: 'newpass123' },
      headers: { 'Content-Type': 'application/json' },
      failOnStatusCode: false,
    });
    if (!rot.ok()) throw new Error(`change-password failed: ${rot.status()}`);
    const res = await page.request.post('/api/v1/auth/login', {
      data: { username: 'admin', password: 'newpass123' },
      headers: { 'Content-Type': 'application/json' },
      failOnStatusCode: false,
    });
    if (!res.ok()) throw new Error('post-rotation login failed');
  }
}
