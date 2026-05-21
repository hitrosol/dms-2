import { expect, test } from '@playwright/test';

test('admin can log in and is forced to change password', async ({ page }) => {
  await page.goto('/');
  await page.fill('input[placeholder="Username"]', 'admin');
  await page.fill('input[placeholder="Password"]', 'changeme123');
  await page.click('button:has-text("Masuk")');

  // Must-change-password flow expected on first login
  await expect(page.locator('h1:has-text("Ubah Password")')).toBeVisible();
});
