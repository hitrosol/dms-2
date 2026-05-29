import { expect, test, type Browser, type Page } from '@playwright/test';
import {
  E2E_ADMIN,
  E2E_APPROVER,
  E2E_BIASA,
  E2E_REVIEWER,
  fetchE2EApprovedDocumentId,
  fetchE2EWorkspaceId,
  loginAs,
} from './helpers/auth';

// Both tests mutate / depend on the seeded doc's workflow state. Run serially
// and inside one describe so beforeAll resolves IDs once.
test.describe.configure({ mode: 'serial' });

test.describe('SP3 workflow state machine', () => {
  let wsId: number;
  let docId: number;

  test.beforeAll(async ({ browser }) => {
    const ctx = await browser.newContext();
    const page = await ctx.newPage();
    await loginAs(page, E2E_ADMIN);
    wsId = await fetchE2EWorkspaceId(page);
    docId = await fetchE2EApprovedDocumentId(page, wsId);
    await ctx.close();
  });

  async function openDocAs(browser: Browser, creds: { username: string; password: string }) {
    const ctx = await browser.newContext();
    const page = await ctx.newPage();
    await loginAs(page, creds);
    await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
    return { ctx, page };
  }

  // Click a transition trigger button, confirm the dialog, then wait for the
  // header badge to flip in-place. Dialog confirm button shares the trigger
  // label (TransitionDialog re-uses transition.label).
  async function confirmAndAwait(
    page: Page,
    triggerName: RegExp,
    expectedStatusLabel: 'Draft' | 'Review' | 'Persetujuan' | 'Disetujui' | 'Diarsipkan',
  ) {
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible({ timeout: 5_000 });
    await dialog.getByRole('button', { name: triggerName }).click();
    await expect(dialog).toBeHidden({ timeout: 10_000 });
    await expect(page.getByText(expectedStatusLabel, { exact: true }).first()).toBeVisible({
      timeout: 10_000,
    });
  }

  // Primary forward transitions (Kirim ke Review / Setujui Review / Setujui Final)
  // render as a header button.
  async function performTransition(
    page: Page,
    triggerName: RegExp,
    expectedStatusLabel: 'Draft' | 'Review' | 'Persetujuan' | 'Disetujui' | 'Diarsipkan',
  ) {
    await page.getByRole('button', { name: triggerName }).first().click();
    await confirmAndAwait(page, triggerName, expectedStatusLabel);
  }

  // Secondary transitions (Revisi / Arsipkan / Kembalikan ke …) live in the
  // page-level "Aksi lain" kebab menu, not as header buttons.
  async function performKebabTransition(
    page: Page,
    triggerName: RegExp,
    expectedStatusLabel: 'Draft' | 'Review' | 'Persetujuan' | 'Disetujui' | 'Diarsipkan',
  ) {
    await page.getByRole('button', { name: 'Aksi lain' }).click();
    await page.getByRole('menuitem', { name: triggerName }).click();
    await confirmAndAwait(page, triggerName, expectedStatusLabel);
    // The kebab keeps itself open across the dialog (onSelect preventDefault),
    // so dismiss it before the next interaction can reach the header buttons.
    await page.keyboard.press('Escape');
  }

  test('full cycle: approved → revisi → review → persetujuan → disetujui', async ({ browser }) => {
    // ----- Drafter / Admin opens the approved seed doc -----
    const { ctx: ctxAdmin, page: pageAdmin } = await openDocAs(browser, E2E_ADMIN);
    await expect(pageAdmin.getByText('Disetujui').first()).toBeVisible({ timeout: 15_000 });
    // Lock banner asserts approved state from the workflow component itself.
    await expect(pageAdmin.getByText(/Versi terbaru ini sudah dipublish/)).toBeVisible();

    // approved → draft (Revisi Siklus Baru) — a secondary edge, in the kebab.
    await performKebabTransition(pageAdmin, /^Revisi/, 'Draft');
    // draft → in_review (Kirim ke Review). This is the primary button.
    await performTransition(pageAdmin, /Kirim ke Review/, 'Review');
    await ctxAdmin.close();

    // ----- Reviewer approves review -----
    const { ctx: ctxRev, page: pageRev } = await openDocAs(browser, E2E_REVIEWER);
    await expect(pageRev.getByText('Review').first()).toBeVisible({ timeout: 15_000 });
    await performTransition(pageRev, /Setujui Review/, 'Persetujuan');
    await ctxRev.close();

    // ----- Approver final-approves -----
    const { ctx: ctxApp, page: pageApp } = await openDocAs(browser, E2E_APPROVER);
    await expect(pageApp.getByText('Persetujuan').first()).toBeVisible({ timeout: 15_000 });
    await performTransition(pageApp, /Setujui Final/, 'Disetujui');
    await ctxApp.close();
  });

  test('biasa user: published-only view, no transition buttons, /transitions empty or 403', async ({
    browser,
  }) => {
    const ctx = await browser.newContext();
    const page = await ctx.newPage();
    await loginAs(page, E2E_BIASA);

    // Doc list — visibility gate F10 lets biasa see the approved doc.
    await page.goto(`/sp3/workspaces/${wsId}`);
    await expect(page.getByText('E2E Approved Document').first()).toBeVisible({ timeout: 10_000 });

    // PublishedView path on direct doc open: no editor, no workflow buttons.
    await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
    await expect(page.getByRole('heading', { name: 'E2E Approved Document' })).toBeVisible({
      timeout: 10_000,
    });
    await expect(page.locator('.ProseMirror[contenteditable="true"]')).toHaveCount(0);
    await expect(
      page.getByRole('button', {
        name: /Kirim ke Review|Setujui Review|Setujui Final|Revisi|Arsipkan|Buka Kembali/,
      }),
    ).toHaveCount(0);

    // /transitions API: 200 with empty list, or 403/404 — all acceptable.
    const res = await page.request.get(`/api/v1/sp3/document/${docId}/transitions`);
    if (res.ok()) {
      const body = await res.json();
      expect(body.data?.available ?? []).toEqual([]);
    } else {
      expect([401, 403, 404]).toContain(res.status());
    }

    await ctx.close();
  });
});
