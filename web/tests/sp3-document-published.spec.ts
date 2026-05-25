import { expect, test } from '@playwright/test';
import { E2E_ADMIN, E2E_BIASA, fetchE2EApprovedDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('e2e_biasa lands on PublishedView (no editor) for the approved seed doc', async ({ page }) => {
  // Fetch workspace/doc IDs as admin — biasa's "user" role cannot list documents
  // via the API, so we need admin to resolve the stable fixture IDs first.
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EApprovedDocumentId(page, wsId);

  // Logout admin, then login as biasa.
  await page.request.post('/api/v1/auth/logout');
  await loginAs(page, E2E_BIASA);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

  // Wait for the isUserBiasa Card to render — title appears once docQuery settles.
  await expect(page.getByRole('heading', { name: 'E2E Approved Document' })).toBeVisible({ timeout: 10_000 });

  // PublishedView path: no editable ProseMirror
  await expect(page.locator('.ProseMirror[contenteditable="true"]')).toHaveCount(0);

  // Comments panel toggle should also be absent in published view
  await expect(page.getByRole('button', { name: /Toggle panel komentar/i })).toHaveCount(0);

  // Seed drives the doc to approved → PublishedView shows the "Versi disetujui" badge.
  await expect(page.getByText(/Versi disetujui/)).toBeVisible({ timeout: 10_000 });
});
