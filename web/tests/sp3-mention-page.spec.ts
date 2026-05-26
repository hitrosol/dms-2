import { expect, test } from '@playwright/test';
import { E2E_ADMIN, E2E_REVIEWER, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('mention chip persists in document body across reload', async ({ page }) => {
  const mentionHandle = E2E_REVIEWER.username;
  const probe = `page-mention-${Date.now()}`;

  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible();

  // Move cursor to end of existing content, then type a probe sentence
  await editor.click();
  await editor.press('Control+End');
  await editor.pressSequentially(` ${probe} `, { delay: 5 });

  // Trigger mention suggestion with @ + first 3 chars of reviewer username
  await editor.pressSequentially(`@${mentionHandle.slice(0, 3)}`, { delay: 20 });

  // Wait for the async suggestion popup to appear
  await page.waitForTimeout(600);

  // MentionSuggestion renders <button> elements for each matching user.
  // Pick the reviewer from the list.
  await page.getByRole('button', { name: new RegExp(mentionHandle, 'i') }).first().click();

  // Allow Yjs to sync the Mention node to the sidecar
  await page.waitForTimeout(800);

  // Mention chip should be rendered in the editor as a .sp3-mention span
  const mentionChip = page.locator('.sp3-mention').filter({ hasText: new RegExp(mentionHandle) });
  await expect(mentionChip).toBeVisible();

  // Reload the page and verify the mention chip persisted via Yjs snapshot
  await page.reload();
  await expect(page.locator('.ProseMirror[contenteditable="true"]').first()).toBeVisible();
  const mentionChipAfterReload = page.locator('.sp3-mention').filter({ hasText: new RegExp(mentionHandle) });
  await expect(mentionChipAfterReload).toBeVisible({ timeout: 6000 });
});
