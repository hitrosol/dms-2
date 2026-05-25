// web/tests/sp3-document-diagram-excalidraw.spec.ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('insert excalidraw diagram via slash, persist across reload', async ({ page }) => {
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

  // Trigger slash command — flat menu, click Excalidraw item directly.
  await editor.pressSequentially('/excalidraw', { delay: 10 });
  await page.getByRole('button', { name: 'Excalidraw' }).first().click();

  // Excalidraw diagram node inserted; shows empty placeholder.
  const diagramNode = page.locator('[data-kind="excalidraw"]').last();
  await expect(diagramNode).toBeVisible({ timeout: 10_000 });
  await expect(diagramNode).toContainText('Diagram kosong', { timeout: 5_000 });

  // NOTE: Clicking Edit opens the Excalidraw editor in a new browser window
  // (window.open → /sp3/diagram-edit). Driving that via Playwright requires
  // context.waitForEvent('page'); deferred to a follow-up spec. For now we
  // verify the insert + persist regression coverage only.

  // Reload — diagram node persists.
  await page.waitForTimeout(2_000); // Yjs persist delay
  await page.reload();
  const reloaded = page.locator('[data-kind="excalidraw"]').last();
  await expect(reloaded).toBeVisible({ timeout: 15_000 });
  await expect(reloaded).toContainText('Diagram kosong', { timeout: 5_000 });
});
