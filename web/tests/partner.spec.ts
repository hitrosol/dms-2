import { test, expect } from "@playwright/test";

test("partner CRUD + role panel flow", async ({ page }) => {
  // ── Login ──────────────────────────────────────────────────────────────────
  await page.goto("/login");
  await page.fill('input[placeholder="Username"]', "admin");
  await page.fill('input[placeholder="Password"]', "changeme123");
  await page.click('button:has-text("Masuk")');

  // Forced change-password may appear on fresh DB
  const mustChange = page.locator('h1:has-text("Ubah Password")');
  if (await mustChange.isVisible()) {
    await page.fill('input[name="new_password"]', "newpass123");
    await page.fill('input[name="confirm_password"]', "newpass123");
    await page.click('button[type="submit"]');
    // Re-login with new password
    await page.fill('input[placeholder="Username"]', "admin");
    await page.fill('input[placeholder="Password"]', "newpass123");
    await page.click('button:has-text("Masuk")');
  }

  // ── Navigate to Partners ───────────────────────────────────────────────────
  await page.goto("/admin/partner");
  await expect(page).toHaveURL(/\/admin\/partner/);
  await expect(page.locator('h1:has-text("Partners")')).toBeVisible();

  // ── Create new Person partner ──────────────────────────────────────────────
  await page.click('text=+ Tambah');
  await expect(page).toHaveURL(/\/admin\/partner\/new/);

  // Select kind = Person
  await page.click('button:has-text("Person")');

  // Fill required fields
  await page.fill('input[name="name"]', "Test Budi");
  await page.fill('input[type="email"]', "budi@test.com");
  await page.click('button[type="submit"]');

  // Should redirect to detail page
  await expect(page).toHaveURL(/\/admin\/partner\/\d+/);
  await expect(page.locator('h1')).toContainText("Test Budi");

  // ── Role tab — empty in v2 ─────────────────────────────────────────────────
  await page.click('button:has-text("Role")');
  await expect(
    page.locator("text=Belum ada role yang terhubung dengan partner ini")
  ).toBeVisible();
});
