// web/tests/sp3-document-diagram-excalidraw.spec.ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('insert excalidraw diagram via slash, edit modal opens + closes, persist', async ({ page }) => {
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
  await editor.pressSequentially('/excalidraw', { delay: 10 });
  await page.getByRole('button', { name: 'Excalidraw' }).first().click();

  const diagramNode = page.locator('[data-kind="excalidraw"]').last();
  await expect(diagramNode).toBeVisible({ timeout: 10_000 });
  await expect(diagramNode).toContainText('Diagram kosong', { timeout: 5_000 });

  // Open Edit → fullscreen modal mounts.
  await diagramNode.hover();
  await diagramNode.getByRole('button', { name: 'Edit diagram' }).first().click();

  // Modal dialog visible with Save / Save & Exit / Close buttons.
  const modal = page.locator('[role="dialog"][aria-modal="true"]');
  await expect(modal).toBeVisible({ timeout: 15_000 });
  await expect(modal.getByRole('button', { name: /^Save$/ })).toBeVisible();
  await expect(modal.getByRole('button', { name: /Save & Exit/ })).toBeVisible();
  await expect(modal.getByRole('button', { name: /^Close$/ })).toBeVisible();

  // Wait for Excalidraw canvas to mount.
  await expect(modal.locator('.excalidraw').first()).toBeVisible({ timeout: 15_000 });

  // Auto-accept any dirty-warn confirm dialog (Excalidraw may mutate appState on mount).
  page.on('dialog', (dialog) => { void dialog.accept(); });

  // Close — modal should disappear.
  await modal.getByRole('button', { name: /^Close$/ }).click();
  await expect(modal).toBeHidden({ timeout: 5_000 });

  // Diagram still in doc; reload persists.
  await page.waitForTimeout(2_000);
  await page.reload();
  const reloaded = page.locator('[data-kind="excalidraw"]').last();
  await expect(reloaded).toBeVisible({ timeout: 15_000 });
  await expect(reloaded).toContainText('Diagram kosong', { timeout: 5_000 });
});
