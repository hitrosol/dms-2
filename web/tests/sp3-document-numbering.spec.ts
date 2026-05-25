import { expect, test, type Page } from '@playwright/test';
import {
  E2E_ADMIN,
  E2E_APPROVER,
  E2E_REVIEWER,
  fetchE2EWorkspaceId,
  loginAs,
} from './helpers/auth';

test.describe.configure({ mode: 'serial' });

test.describe('SP3 document auto-numbering (F11)', () => {
  let wsId: number;

  test.beforeAll(async ({ browser }) => {
    const ctx = await browser.newContext();
    const page = await ctx.newPage();
    await loginAs(page, E2E_ADMIN);
    wsId = await fetchE2EWorkspaceId(page);
    await ctx.close();
  });

  async function apiCreateSOP(page: Page, title: string): Promise<number> {
    const res = await page.request.post(
      `/api/v1/sp3/workspace/${wsId}/document`,
      { data: { title, type: 'sop' } },
    );
    if (!res.ok()) throw new Error(`create doc ${res.status()}: ${await res.text()}`);
    return (await res.json()).data.id;
  }

  async function apiTransition(page: Page, docId: number, to: string) {
    const res = await page.request.post(
      `/api/v1/sp3/document/${docId}/transition`,
      { data: { to } },
    );
    if (!res.ok()) throw new Error(`transition→${to} ${res.status()}: ${await res.text()}`);
  }

  test('Approve assigns SOP/YYYY/NNN number, visible in header', async ({ browser }) => {
    // Drafter creates + submits to review.
    const ctxAdmin = await browser.newContext();
    const pageAdmin = await ctxAdmin.newPage();
    await loginAs(pageAdmin, E2E_ADMIN);
    const title = `Numbering Test ${Date.now()}`;
    const docId = await apiCreateSOP(pageAdmin, title);
    await apiTransition(pageAdmin, docId, 'in_review');
    await ctxAdmin.close();

    // Reviewer advances to pending_approval.
    const ctxRev = await browser.newContext();
    const pageRev = await ctxRev.newPage();
    await loginAs(pageRev, E2E_REVIEWER);
    await apiTransition(pageRev, docId, 'pending_approval');
    await ctxRev.close();

    // Approver opens the doc + clicks Setujui Final in the UI, then verifies
    // the rendered document_number appears in the eyebrow line. Pre-approve
    // the doc should read "belum bernomor"; post-approve it must match the
    // SOP/{YYYY}/{NNN} pattern of the e2e workspace (no dept_code set).
    const ctxApp = await browser.newContext();
    const pageApp = await ctxApp.newPage();
    await loginAs(pageApp, E2E_APPROVER);
    await pageApp.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

    await expect(pageApp.getByText('belum bernomor')).toBeVisible({ timeout: 15_000 });

    await pageApp.getByRole('button', { name: /Setujui Final/ }).first().click();
    const dialog = pageApp.getByRole('dialog');
    await expect(dialog).toBeVisible({ timeout: 5_000 });
    await dialog.getByRole('button', { name: /Setujui Final/ }).click();
    await expect(dialog).toBeHidden({ timeout: 10_000 });

    // The header eyebrow shows the rendered number. Regex matches the
    // workspace default pattern with no dept_code → "SOP/<4-digit-year>/<seq>".
    const year = new Date().getFullYear();
    const numberLocator = pageApp
      .locator(`text=/^SOP\\/${year}\\/\\d+$/`)
      .first();
    await expect(numberLocator).toBeVisible({ timeout: 15_000 });
    await expect(pageApp.getByText('belum bernomor')).toHaveCount(0);

    await ctxApp.close();
  });

  test('pattern preview + warning surface in workspace settings', async ({ browser }) => {
    const ctx = await browser.newContext();
    const page = await ctx.newPage();
    await loginAs(page, E2E_ADMIN);
    await page.goto(`/sp3/workspaces/${wsId}/settings`);

    // Settings page opens on Members tab; switch to General to reach the
    // numbering pattern form.
    await page.getByRole('tab', { name: 'General' }).click();
    const patternInput = page.locator('#pattern');
    await expect(patternInput).toBeVisible({ timeout: 10_000 });

    // Preview shows the current pattern rendered with a fake counter of 1.
    // Substring assertion is loose so the test survives counter increments
    // from other specs (the warning shows numbering_used=true once any doc
    // has been approved-numbered in the workspace).
    const year = new Date().getFullYear();
    await expect(page.getByText('Contoh:')).toBeVisible();

    // Switch to a recognizably-different pattern and verify the preview
    // updates synchronously.
    await patternInput.fill('{TYPE}-{YYYY}-{NNNN}');
    await expect(page.getByText(`SOP-${year}-0001`)).toBeVisible({ timeout: 5_000 });

    // Warning appears because the previous test approved a doc → numbering_used=true.
    await expect(
      page.getByText(/Workspace ini sudah punya dokumen bernomor/),
    ).toBeVisible();

    // Empty pattern → validation error + disabled Simpan.
    await patternInput.fill('   ');
    await expect(page.getByText(/Pola tidak boleh kosong/)).toBeVisible();
    await expect(page.getByRole('button', { name: /Simpan/ })).toBeDisabled();

    await ctx.close();
  });
});
