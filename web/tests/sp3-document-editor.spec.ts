import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('typing into a doc persists across reload (Yjs save + load)', async ({ page }) => {
  const marker = `qa-persist-${Date.now()}`;

  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  // Route confirmed: /sp3/workspaces/:wid/doc/:did
  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

  // Wait for the Card that wraps the live editor (flex-1 min-w-0 p-6).
  // The SnapshotPreview also renders a .ProseMirror but it is read-only and
  // lives in a separate dialog. The main editable ProseMirror is the only one
  // visible on the page until a snapshot dialog is opened, so .first() is safe
  // here — but we also assert contenteditable=true to be explicit.
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  await editor.click();
  await editor.pressSequentially(marker, { delay: 5 });

  // Yjs onStoreDocument fires synchronously per change inside Hocuspocus; the
  // op-log INSERT completes within the WS message cycle. 3s is generous slack
  // for the broadcast → onStoreDocument → DB write chain.
  await page.waitForTimeout(3_000);

  await page.reload();

  // After reload Hocuspocus re-hydrates the editor from the op log — wait for
  // the editable ProseMirror to appear again before asserting content.
  const editorAfterReload = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editorAfterReload).toBeVisible({ timeout: 15_000 });
  await expect(editorAfterReload).toContainText(marker, { timeout: 10_000 });
});
