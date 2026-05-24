import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('admin creates a SOP, sees it in the workspace list, archives it', async ({ page }) => {
  const docTitle = `QA SOP ${Date.now()}`;

  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);

  await page.goto(`/sp3/workspaces/${wsId}`);
  await page.waitForLoadState('networkidle');

  // Click "Dokumen Baru" button (rendered in Home.tsx header + DocumentList empty state)
  await page.getByRole('button', { name: /Dokumen Baru/i }).first().click();

  // Dialog opens with heading "Dokumen Baru"
  await expect(page.getByRole('heading', { name: 'Dokumen Baru' })).toBeVisible();

  // Default type is already SOP — just fill title and submit
  await page.fill('input[placeholder*="SOP Penerimaan"]', docTitle);
  await page.getByRole('button', { name: 'Buat' }).click();

  // Redirected to editor route /sp3/workspaces/:id/doc/:docId
  await page.waitForURL(/\/sp3\/workspaces\/\d+\/doc\/\d+$/, { timeout: 15_000 });

  // h1 inside the editor page shows the document title
  await expect(page.locator('h1', { hasText: docTitle })).toBeVisible({ timeout: 10_000 });

  // Back to workspace, verify doc appears in list
  await page.goto(`/sp3/workspaces/${wsId}`);
  await page.waitForLoadState('networkidle');
  await expect(page.locator('h3', { hasText: docTitle }).first()).toBeVisible();

  // Click the document card to open it
  await page.locator('h3', { hasText: docTitle }).first().click();
  await page.waitForURL(/\/sp3\/workspaces\/\d+\/doc\/\d+$/, { timeout: 15_000 });

  // Open the MoreHorizontal kebab menu
  await page.getByRole('button').filter({ has: page.locator('svg') }).filter({ hasText: '' }).last().click();
  // fallback: click the DropdownMenuTrigger button containing MoreHorizontal icon
  // (The button has no accessible name — use aria-expanded attribute as a hook)
  await page.getByRole('menuitem', { name: /Arsipkan/i }).click();

  // ConfirmDialog appears with confirmLabel="Arsipkan"
  await page.getByRole('button', { name: 'Arsipkan' }).click();

  // After archive, navigates back to workspace home
  await page.waitForURL(/\/sp3\/workspaces\/\d+$/, { timeout: 10_000 });
  // Archived doc is no longer visible in the default (non-archived) list
  await expect(page.locator('h3', { hasText: docTitle })).not.toBeVisible({ timeout: 5_000 });
});
