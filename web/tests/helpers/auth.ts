import { type Page } from '@playwright/test';

export const E2E_ADMIN = { username: 'e2e_admin', password: 'e2epass123' };
export const E2E_BIASA = { username: 'e2e_biasa', password: 'e2epass123' };
export const E2E_REVIEWER = { username: 'e2e_reviewer', password: 'e2epass123' };
export const E2E_APPROVER = { username: 'e2e_approver', password: 'e2epass123' };

export const E2E_WORKSPACE_SLUG = 'e2e-workspace';
export const E2E_DOCUMENT_TITLE = 'E2E Document';
export const E2E_APPROVED_DOCUMENT_TITLE = 'E2E Approved Document';

/** Submit the login form and wait until we land on the post-login shell. */
export async function loginAs(page: Page, creds: { username: string; password: string }): Promise<void> {
  await page.goto('/');
  await page.fill('input[name="username"]', creds.username);
  await page.fill('input[name="password"]', creds.password);
  await page.getByRole('button', { name: 'Masuk' }).click();
  // Either the SP3 landing or a workspace home — both indicate auth succeeded.
  await page.waitForURL(/\/sp3(\/|$)/, { timeout: 10_000 });
}

/** Resolve the seeded workspace ID via the SP3 workspace list endpoint.
 *  Must be called AFTER loginAs so the session cookie is set. */
export async function fetchE2EWorkspaceId(page: Page): Promise<number> {
  const res = await page.request.get('/api/v1/sp3/workspace');
  if (!res.ok()) throw new Error(`workspace list ${res.status()}: ${await res.text()}`);
  const json = await res.json();
  const list = (json.data ?? []) as Array<{ id: number; slug: string }>;
  const ws = list.find((w) => w.slug === E2E_WORKSPACE_SLUG);
  if (!ws) throw new Error(`workspace "${E2E_WORKSPACE_SLUG}" not found — run "go run ./cmd/seed-e2e" first`);
  return ws.id;
}

/** Resolve a seeded document's ID by title via the workspace-scoped list. */
async function fetchE2EDocumentIdByTitle(
  page: Page,
  workspaceId: number,
  title: string,
): Promise<number> {
  const res = await page.request.get(`/api/v1/sp3/workspace/${workspaceId}/document`);
  if (!res.ok()) throw new Error(`document list ${res.status()}: ${await res.text()}`);
  const json = await res.json();
  const list = (json.data ?? []) as Array<{ id: number; title: string }>;
  const doc = list.find((d) => d.title === title);
  if (!doc) throw new Error(`document "${title}" not found — run "go run ./cmd/seed-e2e" first`);
  return doc.id;
}

/** Resolve the seeded editable draft document ID (used by editor/comment/diagram/snapshot specs). */
export async function fetchE2EDocumentId(page: Page, workspaceId: number): Promise<number> {
  return fetchE2EDocumentIdByTitle(page, workspaceId, E2E_DOCUMENT_TITLE);
}

/** Resolve the seeded approved document ID (used by workflow + published specs). */
export async function fetchE2EApprovedDocumentId(page: Page, workspaceId: number): Promise<number> {
  return fetchE2EDocumentIdByTitle(page, workspaceId, E2E_APPROVED_DOCUMENT_TITLE);
}
