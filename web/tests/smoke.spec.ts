import { expect, test } from '@playwright/test';

/**
 * Smoke: admin can log in and reach the post-login page.
 *
 * The original assertion targeted the must-change-password screen, which only
 * appears on a freshly seeded DB. On a rotated DB (the default state in this
 * environment) login redirects to /sp3 (the SP3 Landing page) after the
 * shell-notion redesign. We try the seed password first, then fall back to the
 * rotated one — and assert the eventual landing page rather than the transient
 * force-change screen.
 */
test('admin can log in and reach the post-login app shell', async ({ page }) => {
  await page.goto('/');

  // Login form uses shadcn Input — no placeholders, so target by id/name.
  await page.fill('input[name="username"]', 'admin');
  // Try the seed password first; if it fails to advance, fall back.
  await page.fill('input[name="password"]', 'changeme123');
  await page.getByRole('button', { name: 'Masuk' }).click();

  // Wait briefly to see whether we land on must-change, the landing page, or stay on login.
  // CardTitle is an h3 in shadcn.
  const mustChange = page.locator('h3:has-text("Ubah Password")');
  const landingHeading = page.getByRole('heading', { name: 'Pilih workspace' });
  const stillOnLogin = page.getByRole('button', { name: 'Masuk' });

  // Give the SPA a moment to navigate / render.
  await page.waitForLoadState('networkidle');

  if (await stillOnLogin.isVisible().catch(() => false) && !(await mustChange.isVisible().catch(() => false))) {
    // Seed password didn't work — try rotated password.
    await page.fill('input[name="username"]', 'admin');
    await page.fill('input[name="password"]', 'newpass123');
    await page.getByRole('button', { name: 'Masuk' }).click();
    await page.waitForLoadState('networkidle');
  }

  // Acceptable terminal states: must-change-password screen OR the users list.
  if (await mustChange.isVisible().catch(() => false)) {
    await expect(mustChange).toBeVisible();
    return;
  }
  // Otherwise we expect the post-login default landing page (/sp3).
  await expect(landingHeading).toBeVisible();
});
