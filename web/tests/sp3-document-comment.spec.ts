import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('admin can comment on a selection, reply, and react with emoji', async ({ page }) => {
  const phrase = `comment-target-${Date.now()}`;
  const body = `qa comment body ${Date.now()}`;
  const reply = `qa reply ${Date.now()}`;

  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible();
  await editor.click();
  await editor.pressSequentially(phrase, { delay: 5 });

  // Select the phrase: Ctrl+A selects all content in the doc (reliable even
  // when the doc has prior content from other tests).
  await editor.press('Control+a');

  // BubbleMenu (Tippy.js) needs ~100 ms to appear after selection.
  await page.waitForTimeout(200);

  // BubbleToolbar renders a button with title="Tambah komentar"
  await page.getByRole('button', { name: /Tambah komentar/i }).click();

  // InlineCommentComposer: placeholder = "Tulis komentar… (Enter kirim, Shift+Enter baris baru)"
  const composer = page.locator('textarea[placeholder*="Tulis komentar"]');
  await expect(composer).toBeVisible();
  await composer.fill(body);
  // Enter submits (Shift+Enter would insert newline)
  await composer.press('Enter');

  // Open CommentsPanel via header button — aria-label="Toggle panel komentar"
  await page.getByRole('button', { name: /Toggle panel komentar/i }).click();

  // Panel is an <aside> docked on the right
  const panel = page.locator('aside').last();
  await expect(panel).toContainText(body);

  // Reply: input inside the Thread with placeholder="Balas…"
  const replyInput = panel.locator('input[placeholder="Balas…"]').first();
  await replyInput.fill(reply);
  await replyInput.press('Enter');
  await expect(panel).toContainText(reply);

  // Add 👍 reaction.
  // ReactionsRow's SmilePlus button has aria-label="Tambah reaksi" and is
  // opacity-0 until the parent .group div is hovered. Hover the CommentRow's
  // .group div (the flex row that wraps the comment text and action buttons)
  // then force-click the reaction trigger.
  const topCommentRow = panel.locator('div.group').first();
  await topCommentRow.hover();
  await topCommentRow.locator('button[aria-label="Tambah reaksi"]').first().click({ force: true });

  // Emoji picker popover opens — click the 👍 button
  await page.getByRole('button', { name: '👍' }).first().click();

  // Reaction chip appears: <button>👍 <span class="tabular-nums">1</span></button>
  // toContainText is robust to child spans.
  const chip = panel.locator('button', { hasText: '👍' }).first();
  await expect(chip).toContainText('1');
});
