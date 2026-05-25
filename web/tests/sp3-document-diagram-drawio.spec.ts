import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('insert drawio diagram via slash, edit modal opens + closes, persist', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  // Wipe doc first.
  await editor.click();
  await page.keyboard.press('Control+A');
  await page.keyboard.press('Delete');

  // Insert via flat slash menu.
  await editor.pressSequentially('/drawio', { delay: 10 });
  await page.getByRole('button', { name: 'Drawio' }).first().click();

  // Drawio diagram node inserted; shows empty placeholder.
  const diagramNode = page.locator('[data-kind="drawio"]').last();
  await expect(diagramNode).toBeVisible({ timeout: 10_000 });
  await expect(diagramNode).toContainText(/Diagram belum di-render/, { timeout: 5_000 });

  // Click Edit → fullscreen modal mounts.
  await diagramNode.hover();
  await diagramNode.getByRole('button', { name: 'Edit diagram' }).first().click();

  // Modal dialog visible with iframe + 3 buttons.
  const modal = page.locator('[role="dialog"][aria-modal="true"]');
  await expect(modal).toBeVisible({ timeout: 15_000 });
  await expect(modal.locator('iframe[src*="embed.diagrams.net"]')).toBeVisible({ timeout: 15_000 });
  await expect(modal.getByRole('button', { name: /^Save$/ })).toBeVisible();
  await expect(modal.getByRole('button', { name: /Save & Exit/ })).toBeVisible();
  await expect(modal.getByRole('button', { name: /^Close$/ })).toBeVisible();

  // Close without saving (dirty flag false — we never interacted with iframe content).
  await modal.getByRole('button', { name: /^Close$/ }).click();
  await expect(modal).toBeHidden({ timeout: 5_000 });

  // Diagram still in doc; reload persists.
  await page.waitForTimeout(2_000);
  await page.reload();
  const reloaded = page.locator('[data-kind="drawio"]').last();
  await expect(reloaded).toBeVisible({ timeout: 15_000 });
  await expect(reloaded).toContainText(/Diagram belum di-render/, { timeout: 5_000 });
});
