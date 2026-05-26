import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('margin card appears next to anchor; resolves out of rail; visible in sidebar resolved filter', async ({ page }) => {
  const bodyText = `margin-body-${Date.now()}`;

  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible();
  await editor.click();
  await editor.pressSequentially(`margin-target-${Date.now()}`, { delay: 5 });

  // Select all content to get a selection bubble toolbar
  await editor.press('Control+a');
  // BubbleMenu (Tippy.js) needs ~200 ms to appear after selection
  await page.waitForTimeout(200);

  // Bubble toolbar button has title="Tambah komentar"
  await page.locator('button[title="Tambah komentar"]').click();

  // InlineCommentComposer renders a CommentComposer (mini TipTap).
  // The composer's contenteditable div is the last ProseMirror on the page
  // (the first is the main document editor).
  const composer = page.locator('.ProseMirror[contenteditable="true"]').last();
  await expect(composer).toBeVisible({ timeout: 3000 });
  await composer.click();
  await composer.pressSequentially(bodyText, { delay: 5 });

  // Submit via "Kirim" button in the CommentComposer footer
  await page.getByRole('button', { name: 'Kirim' }).click();

  // Margin rail card should appear alongside the anchor
  const marginCard = page.locator('[data-testid="comment-margin-card"]').filter({ hasText: bodyText });
  await expect(marginCard).toBeVisible({ timeout: 5000 });

  // Click to expand the card, then resolve via "Selesai"
  await marginCard.click();
  await page.getByRole('button', { name: 'Selesai' }).first().click();

  // After resolving, the rail hides resolved comments — card should be gone from margin
  await expect(page.locator('[data-testid="comment-margin-card"]').filter({ hasText: bodyText })).toHaveCount(0, { timeout: 3000 });

  // Open sidebar via header toggle button (aria-label="Toggle panel komentar")
  await page.getByRole('button', { name: /Toggle panel komentar/i }).click();

  // Switch status filter to "resolved"
  await page.locator('select').selectOption('resolved');

  // The resolved comment should appear in the sidebar
  await expect(page.locator('[data-testid="comment-sidebar-item"]').filter({ hasText: bodyText })).toBeVisible({ timeout: 3000 });
});
