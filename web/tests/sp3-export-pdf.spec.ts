import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('export current document to PDF', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  // Endpoint returns a real PDF (reuses the logged-in session cookies).
  const res = await page.request.get(`/api/v1/sp3/document/${docId}/export.pdf`);
  expect(res.status()).toBe(200);
  expect(res.headers()['content-type']).toContain('application/pdf');
  const body = await res.body();
  expect(body.subarray(0, 5).toString('latin1')).toBe('%PDF-');

  // The Export PDF button is present in the document header.
  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  await expect(page.getByRole('button', { name: 'Export PDF' })).toBeVisible();
});
