import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('user can rename a snapshot inline and remove the name', async ({ page }) => {
  const name = `QA Named ${Date.now()}`;

  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible();
  await editor.click();
  await editor.pressSequentially(`snapshot bait ${Date.now()}`, { delay: 5 });

  // Wait for auto-snapshot debounce (AUTO_SNAPSHOT_QUIET_MS=3000 + slack)
  await page.waitForTimeout(4_000);

  // Open History sheet — trigger has title="Riwayat versi" (lowercase v)
  await page.getByRole('button', { name: /Riwayat versi/i }).click();

  // SheetContent is a Radix Dialog portal — scope to the dialog overlay
  const dialog = page.locator('[role="dialog"]').last();
  await expect(dialog).toBeVisible();

  // The list lives in the <aside> inside the dialog
  const sheetList = dialog.locator('aside');
  await expect(sheetList).toBeVisible();

  // Wait for at least one snapshot row to appear
  const firstRow = sheetList.locator('div.group').first();
  await expect(firstRow).toBeVisible({ timeout: 10_000 });

  // Hover the first row to reveal the opacity-0 kebab button
  await firstRow.hover();

  // Click the kebab ("Aksi versi")
  await firstRow.locator('button[aria-label="Aksi versi"]').click();

  // Click "Name this version"
  await page.getByRole('menuitem', { name: /Name this version/i }).click();

  // Inline input is autofocused — type name and confirm with Enter
  await page.keyboard.type(name);
  await page.keyboard.press('Enter');

  // Wait for the mutation to settle and list to re-render
  await expect(sheetList).toContainText(name, { timeout: 8_000 });

  // Remove name via kebab — hover the same (now-labeled) first row
  const labeledRow = sheetList.locator('div.group').first();
  await labeledRow.hover();
  await labeledRow.locator('button[aria-label="Aksi versi"]').click();
  await page.getByRole('menuitem', { name: /Remove name/i }).click();

  // Name should be gone from the list
  await expect(sheetList).not.toContainText(name, { timeout: 8_000 });
});
