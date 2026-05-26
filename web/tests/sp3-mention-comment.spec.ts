import { expect, test } from '@playwright/test';
import { E2E_ADMIN, E2E_REVIEWER, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('mention in comment notifies recipient via Untuk saya filter', async ({ browser }) => {
  const mentionHandle = E2E_REVIEWER.username;

  // ── Admin: create a comment that mentions the reviewer ──────────────────────
  const adminCtx = await browser.newContext();
  const adminPage = await adminCtx.newPage();
  await loginAs(adminPage, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(adminPage);
  const docId = await fetchE2EDocumentId(adminPage, wsId);

  await adminPage.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = adminPage.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible();
  await editor.click();
  await editor.pressSequentially(`mention-anchor-${Date.now()}`, { delay: 5 });
  await editor.press('Control+a');
  await adminPage.waitForTimeout(200);

  // Open inline comment composer
  await adminPage.locator('button[title="Tambah komentar"]').click();

  // Mini TipTap composer — last ProseMirror on page
  const composer = adminPage.locator('.ProseMirror[contenteditable="true"]').last();
  await expect(composer).toBeVisible({ timeout: 3000 });
  await composer.click();

  // Type @ + first 3 chars of reviewer username to trigger mention suggestion
  await composer.pressSequentially(`@${mentionHandle.slice(0, 3)}`, { delay: 20 });

  // Wait for the async suggestion dropdown to load
  await adminPage.waitForTimeout(600);

  // Pick the reviewer from the suggestion list.
  // MentionSuggestion renders <button> elements for each user.
  await adminPage.getByRole('button', { name: new RegExp(mentionHandle, 'i') }).first().click();

  // Add trailing text and submit
  await composer.pressSequentially(' tolong cek ya', { delay: 5 });
  await adminPage.getByRole('button', { name: 'Kirim' }).click();

  // Give the backend time to persist the comment and enqueue the mention
  await adminPage.waitForTimeout(1000);
  await adminCtx.close();

  // ── Reviewer: opens same doc and checks "Untuk saya" filter ────────────────
  const reviewerCtx = await browser.newContext();
  const reviewerPage = await reviewerCtx.newPage();
  await loginAs(reviewerPage, E2E_REVIEWER);
  await reviewerPage.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

  // Open the comment sidebar via the toggle button
  await reviewerPage.getByRole('button', { name: /Toggle panel komentar/i }).click();

  // "Untuk saya (n)" button should be enabled and show a non-zero count.
  // The button text is "Untuk saya ({count})" where count >= 1.
  const forMeBtn = reviewerPage.locator('button', { hasText: /Untuk saya \(\d+\)/ });
  await expect(forMeBtn).toBeVisible({ timeout: 5000 });
  await expect(forMeBtn).not.toBeDisabled();

  await reviewerCtx.close();
});
