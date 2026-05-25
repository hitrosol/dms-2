import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

// Smoke test for Phase 1 SP3 diagram embed (Mermaid driver):
//   1. Insert via slash command → default flowchart appears as SVG.
//   2. Enter edit mode via hover toolbar → modify source.
//   3. Click "Selesai" → returns to view mode, SVG re-renders.
//   4. Reload → Yjs persists doc; new content survives.
test('insert mermaid diagram via slash, edit, persist across reload', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);

  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  // The seeded E2E document is shared across all suites and accumulates Yjs
  // state across runs (other tests append markers; previous failed runs of
  // this spec may have left orphan diagram nodes). Wipe the editor first so
  // the diagram we insert is the *only* [data-kind="mermaid"] on the page.
  await editor.click();
  await page.keyboard.press('Control+A');
  await page.keyboard.press('Delete');
  // Give Yjs a tick to apply the deletion before issuing the slash command.
  await page.waitForTimeout(200);

  // Trigger slash command on the now-empty line.
  await editor.pressSequentially('/diagram', { delay: 10 });

  // Slash menu (tippy popup portaled to body) shows the "Diagram" item.
  // In Phase 1 there is no kind picker — clicking inserts a Mermaid node directly
  // using the driver's defaultSource.
  await page.getByRole('button', { name: 'Diagram' }).first().click();

  // Diagram node appears with data-kind=mermaid; SVG renders from default source.
  // After wipe, there should be exactly one mermaid node — but use .last() to
  // be tolerant if Yjs replays a stale snapshot during re-hydration.
  const diagramNode = page.locator('[data-kind="mermaid"]').last();
  await expect(diagramNode).toBeVisible({ timeout: 10_000 });
  const diagramSvg = diagramNode.locator('.sp3-mermaid-svg svg');
  await expect(diagramSvg).toBeVisible({ timeout: 10_000 });

  // Hover to reveal the toolbar (also shown when node is selected), then Edit.
  await diagramNode.hover();
  await page.getByRole('button', { name: 'Edit diagram' }).first().click();

  // Mermaid editor mounts a single <textarea> scoped to the node. Append a
  // new line so the persisted source contains a distinctive E2E marker.
  const textarea = diagramNode.locator('textarea').first();
  await expect(textarea).toBeVisible();
  await textarea.click();
  await page.keyboard.press('Control+End');
  await page.keyboard.press('Enter');
  await page.keyboard.type('  B --> C[E2EMARK]');

  // Editor debounces source push @ 300ms; wait beyond that.
  await page.waitForTimeout(800);

  // Click "Selesai" inside the editor header (scoped to the diagram node so we
  // do not pick up the literal "Selesai" text that lives inside the default
  // flowchart SVG label).
  await diagramNode.getByRole('button', { name: 'Selesai' }).click();

  // Back to view mode; SVG re-renders with the appended node.
  const viewSvg = diagramNode.locator('.sp3-mermaid-svg svg');
  await expect(viewSvg).toBeVisible({ timeout: 5_000 });
  await expect(viewSvg).toContainText('E2EMARK', { timeout: 5_000 });

  // Yjs onStoreDocument fires synchronously per change inside Hocuspocus; 2s
  // slack for broadcast → DB write before reload.
  await page.waitForTimeout(2_000);
  await page.reload();

  const reloaded = page.locator('[data-kind="mermaid"]').last();
  await expect(reloaded).toBeVisible({ timeout: 15_000 });
  const reloadedSvg = reloaded.locator('.sp3-mermaid-svg svg');
  await expect(reloadedSvg).toBeVisible({ timeout: 10_000 });
  await expect(reloadedSvg).toContainText('E2EMARK', { timeout: 5_000 });
});
