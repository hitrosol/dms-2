import { expect, test } from '@playwright/test';

/**
 * Smoke: e2e_admin can log in and reach the post-login app shell (/sp3 landing).
 *
 * Uses the dedicated `e2e_admin` user (seeded via `go run ./cmd/seed-e2e`) with
 * a stable password and must_change_password=false, so this test never rotates
 * a human user's credentials.
 */
test('admin can log in and reach the post-login app shell', async ({ page }) => {
  await page.goto('/');

  await page.fill('input[name="username"]', 'e2e_admin');
  await page.fill('input[name="password"]', 'e2epass123');
  await page.getByRole('button', { name: 'Masuk' }).click();

  await expect(page.getByRole('heading', { name: 'Pilih workspace' })).toBeVisible();
});
