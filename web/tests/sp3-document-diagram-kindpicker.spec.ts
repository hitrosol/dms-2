// web/tests/sp3-document-diagram-kindpicker.spec.ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('KindPicker: Esc closes without insert', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  await editor.click();
  await page.keyboard.press('Control+A');
  await page.keyboard.press('Delete');

  const initialCount = await page.locator('[data-kind="mermaid"], [data-kind="excalidraw"]').count();

  await editor.pressSequentially('/diagram', { delay: 10 });
  await page.getByRole('button', { name: 'Diagram' }).first().click();

  await expect(page.getByRole('button', { name: 'Mermaid' })).toBeVisible({ timeout: 5_000 });
  await expect(page.getByRole('button', { name: 'Excalidraw' })).toBeVisible();

  await page.keyboard.press('Escape');

  await expect(page.getByRole('button', { name: 'Mermaid' })).toBeHidden({ timeout: 3_000 });

  const afterCount = await page.locator('[data-kind="mermaid"], [data-kind="excalidraw"]').count();
  expect(afterCount).toBe(initialCount);
});

test('KindPicker: outside click closes without insert', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  await editor.click();
  await page.keyboard.press('Control+A');
  await page.keyboard.press('Delete');

  const initialCount = await page.locator('[data-kind="mermaid"], [data-kind="excalidraw"]').count();

  await editor.pressSequentially('/diagram', { delay: 10 });
  await page.getByRole('button', { name: 'Diagram' }).first().click();
  await expect(page.getByRole('button', { name: 'Mermaid' })).toBeVisible({ timeout: 5_000 });

  // Click far from picker (top-left corner).
  await page.mouse.click(5, 5);

  await expect(page.getByRole('button', { name: 'Mermaid' })).toBeHidden({ timeout: 3_000 });

  const afterCount = await page.locator('[data-kind="mermaid"], [data-kind="excalidraw"]').count();
  expect(afterCount).toBe(initialCount);
});

test('KindPicker: clicking Mermaid inserts mermaid diagram', async ({ page }) => {
  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/doc/${docId}`);
  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await expect(editor).toBeVisible({ timeout: 15_000 });

  await editor.click();
  await page.keyboard.press('Control+A');
  await page.keyboard.press('Delete');

  await editor.pressSequentially('/diagram', { delay: 10 });
  await page.getByRole('button', { name: 'Diagram' }).first().click();
  await page.getByRole('button', { name: 'Mermaid' }).click();

  const mermaidNode = page.locator('[data-kind="mermaid"]').last();
  await expect(mermaidNode).toBeVisible({ timeout: 10_000 });
  await expect(mermaidNode.locator('.sp3-mermaid-svg svg')).toBeVisible({ timeout: 10_000 });
});
