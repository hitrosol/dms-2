// web/tests/sp3-document-diagram-excalidraw.spec.ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('insert excalidraw diagram via slash + KindPicker, persist across reload', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  // Wipe doc first (shared seed accumulates).
  await editor.click();
  await page.keyboard.press('Control+A');
  await page.keyboard.press('Delete');

  // Trigger slash command.
  await editor.pressSequentially('/diagram', { delay: 10 });
  await page.getByRole('button', { name: 'Diagram' }).first().click();

  // KindPicker appears with Excalidraw entry.
  const excalidrawBtn = page.getByRole('button', { name: 'Excalidraw' });
  await expect(excalidrawBtn).toBeVisible({ timeout: 5_000 });
  await excalidrawBtn.click();

  // Excalidraw diagram node inserted; initially shows empty placeholder.
  const diagramNode = page.locator('[data-kind="excalidraw"]').last();
  await expect(diagramNode).toBeVisible({ timeout: 10_000 });
  await expect(diagramNode).toContainText('Diagram kosong', { timeout: 5_000 });

  // Click Edit on the node.
  await diagramNode.hover();
  await diagramNode.getByRole('button', { name: 'Edit diagram' }).first().click();

  // Excalidraw canvas mounts (look for the .excalidraw class which the library applies).
  await expect(diagramNode.locator('.excalidraw').first()).toBeVisible({ timeout: 15_000 });

  // Skip drawing simulation (Excalidraw canvas is hard to drive deterministically via Playwright).
  // Instead just verify open + close roundtrip without error.

  // Click Selesai.
  await diagramNode.getByRole('button', { name: 'Selesai' }).click();

  // Back to view mode. Empty state still shown (we didn't draw anything).
  await expect(diagramNode).toContainText('Diagram kosong', { timeout: 5_000 });

  // Reload — diagram node persists.
  await page.waitForTimeout(2_000); // Yjs persist delay
  await page.reload();
  const reloaded = page.locator('[data-kind="excalidraw"]').last();
  await expect(reloaded).toBeVisible({ timeout: 15_000 });
  await expect(reloaded).toContainText('Diagram kosong', { timeout: 5_000 });
});
