import { test, expect } from "@playwright/test";

/**
 * SP3 workspace happy path:
 *   login → list page → create workspace → detail tabs → create team → verify role assignment
 *
 * Mirrors the login flow from partner.spec.ts (handles forced password change
 * on fresh DB). Selectors use role/text where possible to stay stable against
 * styling churn.
 */
test("sp3 workspace create + team + auto admin_sp3 role assignment", async ({ page }) => {
  // Unique name per run so the test is idempotent against an already-seeded DB.
  const wsName = `QA Workspace ${Date.now()}`;
  const teamName = `QA Team ${Date.now()}`;

  // ── Login (handle both initial-seed and post-rotation passwords) ───────────
  await loginAsAdmin(page);

  // ── Navigate to Workspace list ─────────────────────────────────────────────
  await page.goto("/sp3/workspaces");
  await expect(page).toHaveURL(/\/sp3\/workspaces$/);
  // The h1 reads "Workspace" exactly; use a tag-scoped locator to avoid
  // matching the "+ Workspace Baru" link.
  await expect(page.locator('h1', { hasText: /^Workspace$/ })).toBeVisible();

  // ── Create new workspace ───────────────────────────────────────────────────
  await page.click('text=+ Workspace Baru');
  await expect(page).toHaveURL(/\/sp3\/workspaces\/new$/);
  await expect(page.getByRole("heading", { name: "Workspace Baru" })).toBeVisible();

  await page.fill('input[placeholder="HRD Workspace"]', wsName);
  // Slug auto-derives; submit form
  await page.click('button[type="submit"]:has-text("Simpan")');

  // Should redirect to /sp3/workspaces/:id
  await expect(page).toHaveURL(/\/sp3\/workspaces\/\d+$/);
  await expect(page.locator("h1", { hasText: wsName })).toBeVisible();

  // ── Verify tabs are present ────────────────────────────────────────────────
  await expect(page.getByRole("button", { name: "Members & Roles" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Teams" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Overview" })).toBeVisible();

  // ── Switch to Teams tab → create team ──────────────────────────────────────
  await page.getByRole("button", { name: "Teams" }).click();
  await expect(page.getByRole("heading", { name: "Teams" })).toBeVisible();
  await expect(page.locator("text=Belum ada team.")).toBeVisible();

  await page.fill('input[placeholder="Nama team baru"]', teamName);
  await page.click('button:has-text("+ Team")');

  // Team should appear in list
  await expect(page.locator("li", { hasText: teamName })).toBeVisible();

  // ── Switch to Members & Roles tab ──────────────────────────────────────────
  await page.getByRole("button", { name: "Members & Roles" }).click();
  await expect(page.getByRole("heading", { name: "Role Assignments" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Anggota Workspace" })).toBeVisible();

  // ── Verify creator auto-granted admin_sp3 ──────────────────────────────────
  // The Role Assignments table renders the role inside a <span> badge.
  // There may be multiple admin_sp3 badges if test ran before, so just check at least one.
  await expect(page.locator("span", { hasText: /^admin_sp3$/ }).first()).toBeVisible();
});

/**
 * Robust admin login that handles:
 *   1. Fresh seed: changeme123 → must-change → newpass123
 *   2. Already-rotated DB: only newpass123 works
 * Uses POST /api/auth/login directly via page.request to avoid the brittleness
 * of racing against React rerenders on the login form.
 */
async function loginAsAdmin(page: import("@playwright/test").Page) {
  // Try POST /api/auth/login with both candidate passwords using the page's
  // session (so the cookie is bound to the browser context).
  const candidates = ["changeme123", "newpass123"];
  let loggedIn = false;
  let mustChange = false;
  for (const pwd of candidates) {
    const res = await page.request.post("/api/v1/auth/login", {
      data: { username: "admin", password: pwd },
      headers: { "Content-Type": "application/json" },
      failOnStatusCode: false,
    });
    if (res.ok()) {
      const body = await res.json();
      // API responses are wrapped as { data: {...} }
      const data = body.data ?? body;
      mustChange = !!data.must_change_password;
      loggedIn = true;
      break;
    }
  }
  if (!loggedIn) throw new Error("admin login failed with all candidate passwords");

  if (mustChange) {
    // Rotate via API directly — cleaner than driving the UI.
    const rot = await page.request.post("/api/v1/auth/change-password", {
      data: { current: "changeme123", new: "newpass123" },
      headers: { "Content-Type": "application/json" },
      failOnStatusCode: false,
    });
    if (!rot.ok()) throw new Error(`change-password failed: ${rot.status()}`);
    // Server revokes session; re-login with new password.
    const res = await page.request.post("/api/v1/auth/login", {
      data: { username: "admin", password: "newpass123" },
      headers: { "Content-Type": "application/json" },
      failOnStatusCode: false,
    });
    if (!res.ok()) throw new Error("post-rotation login failed");
  }
}
