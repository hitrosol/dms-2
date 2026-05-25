import { expect, test, type BrowserContext, type Page } from '@playwright/test';
import {
  E2E_ADMIN,
  fetchE2EDocumentId,
  fetchE2EWorkspaceId,
  loginAs,
} from './helpers/auth';

// Multi-user lock smoke for Phase 1 SP3 diagram embed:
//   1. Two independent browser contexts open the same shared E2E document.
//   2. Context A wipes the editor and inserts a fresh mermaid diagram via slash.
//   3. Context B observes the same diagram appear (Yjs sync).
//   4. Context A clicks Edit → awareness broadcasts the lock.
//   5. Context B sees the "Sedang diedit oleh" banner and Edit button is disabled.
//   6. Context A clicks Selesai → lock releases → context B banner gone + Edit re-enabled.
//
// We use the admin account in BOTH contexts. The lock is keyed by Yjs awareness
// clientID (per-tab, not per-user), so two distinct browser contexts behave as
// two distinct peers regardless of login. The seeded e2e_biasa user only has
// the read-only "user" role and lands on PublishedView (no editor / no collab
// provider), so it cannot participate as a co-editor.
test('diagram lock: peer sees banner + Edit disabled when other user is editing', async ({ browser }) => {
  const ctxA: BrowserContext = await browser.newContext();
  const ctxB: BrowserContext = await browser.newContext();
  const pageA: Page = await ctxA.newPage();
  const pageB: Page = await ctxB.newPage();

  await loginAs(pageA, E2E_ADMIN);
  await loginAs(pageB, E2E_ADMIN);

  const wsId = await fetchE2EWorkspaceId(pageA);
  const docId = await fetchE2EDocumentId(pageA, wsId);

  await pageA.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  await pageB.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

  const editorA = pageA.locator('.ProseMirror[contenteditable="true"]').first();
  const editorB = pageB.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editorA).toBeVisible({ timeout: 15_000 });
  await expect(editorB).toBeVisible({ timeout: 15_000 });

  // Admin wipes doc + inserts diagram via slash. The seeded E2E document is
  // shared across suites so prior nodes may exist; wipe first.
  await editorA.click();
  await pageA.keyboard.press('Control+A');
  await pageA.keyboard.press('Delete');
  await pageA.waitForTimeout(200);

  await editorA.pressSequentially('/mermaid', { delay: 10 });
  await pageA.getByRole('button', { name: 'Mermaid' }).first().click();

  const diagramA = pageA.locator('[data-kind="mermaid"]').last();
  await expect(diagramA).toBeVisible({ timeout: 10_000 });
  await expect(diagramA.locator('.sp3-mermaid-svg svg')).toBeVisible({ timeout: 10_000 });

  // Wait for Yjs sync to peer.
  const diagramB = pageB.locator('[data-kind="mermaid"]').last();
  await expect(diagramB).toBeVisible({ timeout: 10_000 });
  await expect(diagramB.locator('.sp3-mermaid-svg svg')).toBeVisible({ timeout: 10_000 });

  // Admin clicks Edit → awareness lock broadcast.
  await diagramA.hover();
  await diagramA.getByRole('button', { name: 'Edit diagram' }).first().click();

  // Biasa sees lock banner within a few seconds. Awareness updates are sub-100ms
  // typically; throttle in Task 8 allows the first acquire to fire immediately.
  await expect(pageB.getByText(/Sedang diedit oleh/)).toBeVisible({ timeout: 5_000 });

  // Edit button on biasa side is disabled while the lock is held.
  await diagramB.hover();
  const editBtnB = diagramB.getByRole('button', { name: 'Edit diagram' }).first();
  await expect(editBtnB).toBeDisabled();

  // Admin releases via Selesai (scoped to the diagram node so we do not pick up
  // any literal "Selesai" text inside the default flowchart SVG label).
  await diagramA.getByRole('button', { name: 'Selesai' }).click();

  // Banner gone on biasa, Edit button re-enabled.
  await expect(pageB.getByText(/Sedang diedit oleh/)).toBeHidden({ timeout: 5_000 });
  await diagramB.hover();
  await expect(editBtnB).toBeEnabled();

  await ctxA.close();
  await ctxB.close();
});
