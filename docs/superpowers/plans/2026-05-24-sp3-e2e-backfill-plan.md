# SP3 E2E Backfill (Smoke Tier) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add five Playwright smoke specs covering document CRUD, editor persistence, snapshot rename, comments + reactions, and user-biasa published view, backed by an extended `seed-e2e` fixture set.

**Architecture:** Tests target the built-in Go server on `:8080` (per existing `playwright.config.ts`). `cmd/seed-e2e` is extended to provision a stable workspace + document + secondary `e2e_biasa` user. Specs assume the seed has been run; they resolve fixture IDs via API after login (no env-var passing).

**Tech Stack:** Playwright (already installed), Go (`pgxpool` direct SQL inserts in seed), shadcn UI primitives, TipTap, Yjs/Hocuspocus.

**Branch:** create sub-branch `SP3-e2e-smoke` from current `SP3` head.

---

## File Structure

| Path | Purpose |
|---|---|
| `cmd/seed-e2e/main.go` | Extend: + e2e_biasa user, + workspace, + role assignments, + document |
| `web/tests/helpers/auth.ts` | Login helper, E2E user constants, fixture ID lookups |
| `web/tests/sp3-document-crud.spec.ts` | Spec 1 — create doc, list, archive |
| `web/tests/sp3-document-editor.spec.ts` | Spec 2 — type, refresh, persist |
| `web/tests/sp3-document-snapshot.spec.ts` | Spec 3 — auto-snapshot, rename, remove name |
| `web/tests/sp3-document-comment.spec.ts` | Spec 4 — anchor, reply, reaction |
| `web/tests/sp3-document-published.spec.ts` | Spec 5 — user-biasa published path |
| `Makefile` | Add `seed-e2e` + `e2e-full` targets |
| `README.md` | One-line E2E run instructions |

---

### Task 1: Extend seed-e2e — biasa user + workspace + role + document

**Files:**
- Modify: `cmd/seed-e2e/main.go`

- [ ] **Step 1: Read the existing file structure**

Run `head -30 D:/DMS-2/cmd/seed-e2e/main.go` to see current imports and constants. Don't read the whole file yet — just orient.

- [ ] **Step 2: Add new constants for e2e_biasa**

Below the existing `const (...)` block in `main.go`, add new constants. Final block looks like:

```go
const (
	e2eUsername = "e2e_admin"
	e2ePassword = "e2epass123"
	e2eName     = "E2E Admin"
	e2eEmail    = "e2e_admin@dms.local"

	biasaUsername = "e2e_biasa"
	biasaPassword = "e2epass123"
	biasaName     = "E2E Biasa"
	biasaEmail    = "e2e_biasa@dms.local"

	wsName = "E2E Workspace"
	wsSlug = "e2e-workspace"

	docTitle = "E2E Document"
	docType  = "sop"
)
```

- [ ] **Step 3: Refactor the existing e2e_admin block into a helper**

The existing `main()` body has 60+ lines of "create or refresh user + assign superadmin" logic for e2e_admin. Extract that into a helper so the same logic can run for e2e_biasa without superadmin.

Add this helper function (place it below `main` in the file):

```go
// ensureUser creates or refreshes a user by username. addToSuperadmin=true
// only when bootstrapping the e2e_admin (regular E2E users stay platform-only).
// Returns the user ID.
func ensureUser(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger,
	userRepo *user.Repository, partnerRepo *partner.Repository, groupRepo *group.Repository,
	username, password, name, email string, addToSuperadmin bool,
) (int64, error) {
	hash, err := crypto.HashPassword(password)
	if err != nil { return 0, fmt.Errorf("hash pwd: %w", err) }

	existing, err := userRepo.GetByUsername(ctx, username)
	if err == nil && existing != nil {
		if err := userRepo.UpdatePasswordHash(ctx, existing.ID, hash, false); err != nil {
			return 0, fmt.Errorf("refresh password: %w", err)
		}
		if _, err := pool.Exec(ctx,
			`UPDATE core_user SET failed_attempts=0, locked_until=NULL, active=TRUE WHERE id=$1`,
			existing.ID); err != nil {
			return 0, fmt.Errorf("unlock user: %w", err)
		}
		logger.Info("seed-e2e: refreshed", "username", username, "user_id", existing.ID)
		return existing.ID, nil
	}
	if err != nil && !errors.Is(err, user.ErrNotFound) {
		return 0, fmt.Errorf("lookup user: %w", err)
	}

	emailLocal := email
	p, err := partnerRepo.Create(ctx, partner.CreateInput{
		Kind: partner.KindPerson, Name: name, Email: &emailLocal,
	})
	if err != nil { return 0, fmt.Errorf("create partner: %w", err) }

	u, err := userRepo.Create(ctx, p.ID, username, hash)
	if err != nil { return 0, fmt.Errorf("create user: %w", err) }
	if err := userRepo.UpdatePasswordHash(ctx, u.ID, hash, false); err != nil {
		return 0, fmt.Errorf("clear must_change: %w", err)
	}

	if addToSuperadmin {
		super, err := groupRepo.GetByCode(ctx, "core.superadmin")
		if err != nil { return 0, fmt.Errorf("get superadmin: %w", err) }
		if err := groupRepo.AssignUser(ctx, u.ID, super.ID, u.ID); err != nil {
			return 0, fmt.Errorf("assign group: %w", err)
		}
	}
	logger.Info("seed-e2e: created", "username", username, "user_id", u.ID)
	return u.ID, nil
}
```

Add `"log/slog"` and `"github.com/jackc/pgx/v5/pgxpool"` to the import block. Note: `slog.Logger` exists in stdlib `log/slog`.

- [ ] **Step 4: Rewrite main() to use the helper + provision SP3 fixtures**

Replace the existing `main()` body with:

```go
func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	logger := log.New(cfg.Env)
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("db connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	userRepo := user.NewRepository(pool)
	partnerRepo := partner.NewRepository(pool)
	groupRepo := group.NewRepository(pool)

	adminID, err := ensureUser(ctx, pool, logger, userRepo, partnerRepo, groupRepo,
		e2eUsername, e2ePassword, e2eName, e2eEmail, true)
	if err != nil { logger.Error("seed admin", "err", err); os.Exit(1) }

	biasaID, err := ensureUser(ctx, pool, logger, userRepo, partnerRepo, groupRepo,
		biasaUsername, biasaPassword, biasaName, biasaEmail, false)
	if err != nil { logger.Error("seed biasa", "err", err); os.Exit(1) }

	wsID, err := ensureWorkspace(ctx, pool, adminID)
	if err != nil { logger.Error("seed workspace", "err", err); os.Exit(1) }
	logger.Info("seed-e2e: workspace", "slug", wsSlug, "id", wsID)

	if err := ensureRole(ctx, pool, wsID, adminID, "admin_sp3"); err != nil {
		logger.Error("assign admin_sp3", "err", err); os.Exit(1)
	}
	if err := ensureRole(ctx, pool, wsID, biasaID, "user"); err != nil {
		logger.Error("assign user role", "err", err); os.Exit(1)
	}

	docID, err := ensureDocument(ctx, pool, wsID, adminID)
	if err != nil { logger.Error("seed document", "err", err); os.Exit(1) }
	logger.Info("seed-e2e: document", "title", docTitle, "id", docID)
}

// ensureWorkspace inserts the E2E Workspace if absent. Idempotent on slug.
func ensureWorkspace(ctx context.Context, pool *pgxpool.Pool, createdBy int64) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO sp3_workspace (name, slug, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, wsName, wsSlug, createdBy).Scan(&id)
	if err != nil { return 0, fmt.Errorf("workspace upsert: %w", err) }
	return id, nil
}

// ensureRole upserts a workspace-scoped role assignment. principal_type='user'.
func ensureRole(ctx context.Context, pool *pgxpool.Pool, wsID, userID int64, role string) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_role_assignment (workspace_id, principal_type, principal_id, role)
		VALUES ($1, 'user', $2, $3)
		ON CONFLICT DO NOTHING`, wsID, userID, role)
	if err != nil { return fmt.Errorf("role upsert: %w", err) }
	return nil
}

// ensureDocument inserts the E2E Document if absent (by workspace_id + title).
// Empty content; tests fill it in via UI.
func ensureDocument(ctx context.Context, pool *pgxpool.Pool, wsID, createdBy int64) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO sp3_document (workspace_id, title, type, created_by, updated_by)
			SELECT $1, $2, $3, $4, $4
			WHERE NOT EXISTS (
				SELECT 1 FROM sp3_document WHERE workspace_id = $1 AND title = $2
			)
			RETURNING id
		)
		SELECT id FROM ins
		UNION ALL
		SELECT id FROM sp3_document WHERE workspace_id = $1 AND title = $2
		LIMIT 1`, wsID, docTitle, docType, createdBy).Scan(&id)
	if err != nil { return 0, fmt.Errorf("document upsert: %w", err) }
	return id, nil
}
```

- [ ] **Step 5: Build to confirm**

Run: `cd D:/DMS-2 && go build ./cmd/seed-e2e/...`
Expected: silent success.

If `slog.Logger` import isn't recognized, change the helper signature to take `interface{}` or use the existing `log.New` returned type. Likely the import `"log/slog"` is what you need.

- [ ] **Step 6: Run seed-e2e**

Run:
```
cd D:/DMS-2 && set -a && source .env 2>/dev/null; set +a && go run ./cmd/seed-e2e
```
Expected: log lines for refreshed/created admin, biasa, workspace, document. Exit 0.

- [ ] **Step 7: Verify rows in DB**

Run:
```
docker exec dms-2-postgres-1 psql -U dms -d dms -c "
SELECT u.username FROM core_user u WHERE u.username IN ('e2e_admin', 'e2e_biasa');
SELECT name, slug FROM sp3_workspace WHERE slug = 'e2e-workspace';
SELECT title, type FROM sp3_document WHERE title = 'E2E Document';
SELECT r.role, u.username FROM sp3_workspace_role_assignment r
JOIN core_user u ON u.id = r.principal_id
JOIN sp3_workspace w ON w.id = r.workspace_id
WHERE w.slug = 'e2e-workspace';"
```
Expected: 2 users, 1 workspace, 1 document, 2 role rows (admin_sp3 + user).

- [ ] **Step 8: Commit**

```
git -C D:/DMS-2 add cmd/seed-e2e/main.go
git -C D:/DMS-2 commit -m "feat(seed-e2e): provision SP3 workspace + document + biasa user"
```

---

### Task 2: Auth helper + fixture lookups

**Files:**
- Create: `web/tests/helpers/auth.ts`

- [ ] **Step 1: Write the helper file**

```ts
import { type Page } from '@playwright/test';

export const E2E_ADMIN = { username: 'e2e_admin', password: 'e2epass123' };
export const E2E_BIASA = { username: 'e2e_biasa', password: 'e2epass123' };

export const E2E_WORKSPACE_SLUG = 'e2e-workspace';
export const E2E_DOCUMENT_TITLE = 'E2E Document';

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

/** Resolve the seeded document ID via the workspace-scoped document list. */
export async function fetchE2EDocumentId(page: Page, workspaceId: number): Promise<number> {
  const res = await page.request.get(`/api/v1/sp3/workspace/${workspaceId}/document`);
  if (!res.ok()) throw new Error(`document list ${res.status()}: ${await res.text()}`);
  const json = await res.json();
  const list = (json.data ?? []) as Array<{ id: number; title: string }>;
  const doc = list.find((d) => d.title === E2E_DOCUMENT_TITLE);
  if (!doc) throw new Error(`document "${E2E_DOCUMENT_TITLE}" not found — run "go run ./cmd/seed-e2e" first`);
  return doc.id;
}
```

- [ ] **Step 2: Type check**

Run: `cd D:/DMS-2/web && npx tsc --noEmit`
Expected: silent exit 0.

- [ ] **Step 3: Commit**

```
git -C D:/DMS-2 add web/tests/helpers/auth.ts
git -C D:/DMS-2 commit -m "test(web/e2e): auth helper + fixture lookups"
```

---

### Task 3: Spec — document CRUD

**Files:**
- Create: `web/tests/sp3-document-crud.spec.ts`

- [ ] **Step 1: Write the spec**

```ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('admin creates a SOP, sees it in the workspace list, archives it', async ({ page }) => {
  const docTitle = `QA SOP ${Date.now()}`;

  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);

  // Open the workspace
  await page.goto(`/sp3/workspaces/${wsId}`);
  await page.waitForLoadState('networkidle');

  // Click the new document CTA (adapt selector if your UI differs)
  await page.getByRole('link', { name: /Dokumen baru|New document/i }).click();
  await page.waitForURL(/\/sp3\/workspaces\/\d+\/document\/new$/);

  await page.fill('input[name="title"]', docTitle);
  // Type select — adapt if your UI uses a different control
  await page.getByRole('combobox').click();
  await page.getByRole('option', { name: 'SOP' }).click();
  await page.getByRole('button', { name: /Simpan|Save/ }).click();

  // Landed on doc page
  await page.waitForURL(/\/sp3\/workspaces\/\d+\/document\/\d+$/);
  await expect(page.locator('h1', { hasText: docTitle })).toBeVisible();

  // Back to workspace and confirm it's in the list
  await page.goto(`/sp3/workspaces/${wsId}`);
  await expect(page.getByText(docTitle)).toBeVisible();

  // Archive: open doc → kebab → Arsipkan → confirm
  await page.getByText(docTitle).click();
  await page.waitForURL(/\/sp3\/workspaces\/\d+\/document\/\d+$/);
  await page.getByRole('button', { name: /MoreHorizontal|aksi/i }).first().click();
  await page.getByRole('menuitem', { name: /Arsipkan|Archive/i }).click();
  await page.getByRole('button', { name: /Arsipkan|Archive/ }).click();

  await page.waitForURL(/\/sp3\/workspaces\/\d+$/);
  await expect(page.getByText(docTitle)).not.toBeVisible();
});
```

- [ ] **Step 2: Type check**

Run: `cd D:/DMS-2/web && npx tsc --noEmit`
Expected: silent exit 0.

- [ ] **Step 3: Run only this spec (server must be running with embedded build)**

Stop any background Go server first. Then:
```
cd D:/DMS-2 && make web-embed
cd D:/DMS-2 && set -a && source .env 2>/dev/null; set +a && export COLLAB_MATERIALIZE_URL=http://localhost:1235 && go run ./cmd/server &
sleep 3
cd D:/DMS-2/web && npx playwright test sp3-document-crud.spec.ts
```
Expected: PASS within ~20s.

If selectors don't match the actual UI (e.g. CTA label different), inspect the rendered HTML and adapt the spec inline. Common gotchas:
- "Dokumen baru" may be inside a button, not a link.
- Doc type combobox may use a custom shadcn Select.
- Archive button label may be `Trash2` icon-only.

- [ ] **Step 4: Commit**

```
git -C D:/DMS-2 add web/tests/sp3-document-crud.spec.ts
git -C D:/DMS-2 commit -m "test(web/e2e): document CRUD smoke"
```

---

### Task 4: Spec — editor type + persist

**Files:**
- Create: `web/tests/sp3-document-editor.spec.ts`

- [ ] **Step 1: Write the spec**

```ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('typing into a doc persists across reload (Yjs save + load)', async ({ page }) => {
  const marker = `qa-persist-${Date.now()}`;

  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/document/${docId}`);

  // Wait for the editor to be ready + editable
  const editor = page.locator('.ProseMirror').first();
  await expect(editor).toBeVisible();
  await expect(editor).toHaveAttribute('contenteditable', 'true');

  // Click into editor and type our marker
  await editor.click();
  await editor.pressSequentially(marker, { delay: 5 });

  // Yjs onStoreDocument fires on each change; the op-log row is inserted
  // synchronously inside Hocuspocus. 2s is generous slack.
  await page.waitForTimeout(2_000);

  // Reload and confirm the marker is still there
  await page.reload();
  await expect(page.locator('.ProseMirror').first()).toContainText(marker, { timeout: 10_000 });
});
```

- [ ] **Step 2: Run + iterate**

```
cd D:/DMS-2/web && npx playwright test sp3-document-editor.spec.ts
```
Expected: PASS within ~15s.

If the marker isn't visible after reload, increase the post-typing wait to 3-5s. The Hocuspocus sidecar must be up — `docker ps | grep dms-2-collab` should show it running.

- [ ] **Step 3: Commit**

```
git -C D:/DMS-2 add web/tests/sp3-document-editor.spec.ts
git -C D:/DMS-2 commit -m "test(web/e2e): editor type + persist smoke"
```

---

### Task 5: Spec — snapshot rename (auto-snapshot via lowered debounce)

**Files:**
- Create: `web/tests/sp3-document-snapshot.spec.ts`

The simplest reliable trigger for a fresh snapshot is to lower `AUTO_SNAPSHOT_QUIET_MS` to 3000 in the collab container env BEFORE running this spec, then wait that long after typing. Alternatively call the internal endpoint with the shared token — but the env var path lives entirely in tooling.

We'll use the env-var path: assume the dev compose set `AUTO_SNAPSHOT_QUIET_MS=3000` for this run. The spec waits 4s post-edit.

- [ ] **Step 1: Write the spec**

```ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('user can rename a snapshot inline and remove the name', async ({ page }) => {
  const name = `QA Named ${Date.now()}`;

  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/document/${docId}`);
  const editor = page.locator('.ProseMirror').first();
  await expect(editor).toBeVisible();
  await editor.click();
  await editor.pressSequentially('snapshot bait', { delay: 5 });

  // Wait for auto-snapshot debounce. Compose env should set
  // AUTO_SNAPSHOT_QUIET_MS=3000 for the e2e run.
  await page.waitForTimeout(4_000);

  // Open History sheet
  await page.getByRole('button', { name: /Riwayat versi/i }).click();
  // The newest snapshot is auto-selected; its row is in the right rail.
  const list = page.locator('aside').last();
  await expect(list.locator('button').first()).toBeVisible();

  // Kebab → Name this version
  await list.locator('button').first().hover();
  await list.locator('button[aria-label="Aksi versi"]').first().click();
  await page.getByRole('menuitem', { name: /Name this version/i }).click();

  // Inline input replaces the timestamp line
  await page.keyboard.type(name);
  await page.keyboard.press('Enter');

  await expect(list).toContainText(name);

  // Now remove the name via kebab
  await list.locator('button[aria-label="Aksi versi"]').first().click();
  await page.getByRole('menuitem', { name: /Remove name/i }).click();

  await expect(list).not.toContainText(name);
});
```

- [ ] **Step 2: Override compose env BEFORE running**

```
cd D:/DMS-2
AUTO_SNAPSHOT_QUIET_MS=3000 docker compose up -d collab --force-recreate
sleep 3
```
This makes auto-snapshot fire 3s after the last edit instead of 5 min, giving the spec a fresh row to rename.

- [ ] **Step 3: Run + iterate**

```
cd D:/DMS-2/web && npx playwright test sp3-document-snapshot.spec.ts
```
Expected: PASS within ~25s.

If the kebab opacity transition makes the click flaky, replace the `hover` with `page.locator('button').first().focus()` or extend the wait.

- [ ] **Step 4: Restore default debounce**

```
cd D:/DMS-2 && docker compose up -d collab --force-recreate
```

- [ ] **Step 5: Commit**

```
git -C D:/DMS-2 add web/tests/sp3-document-snapshot.spec.ts
git -C D:/DMS-2 commit -m "test(web/e2e): snapshot inline rename smoke"
```

---

### Task 6: Spec — comment thread + reply + reaction

**Files:**
- Create: `web/tests/sp3-document-comment.spec.ts`

- [ ] **Step 1: Write the spec**

```ts
import { expect, test } from '@playwright/test';
import { E2E_ADMIN, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('admin can comment on a selection, reply, and react with emoji', async ({ page }) => {
  const phrase = `comment-target-${Date.now()}`;
  const body = `qa comment body ${Date.now()}`;
  const reply = `qa reply ${Date.now()}`;

  await loginAs(page, E2E_ADMIN);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/document/${docId}`);
  const editor = page.locator('.ProseMirror').first();
  await expect(editor).toBeVisible();
  await editor.click();
  await editor.pressSequentially(phrase, { delay: 5 });

  // Select the phrase we just typed (whole line). Triple-click selects para.
  await editor.click({ clickCount: 3 });

  // BubbleToolbar appears — click Komentar button (MessageSquarePlus icon, last in the row)
  await page.getByRole('button', { name: /Tambah komentar/i }).click();

  // Inline composer popover opens with a focused textarea
  const composer = page.locator('textarea[placeholder*="Tulis komentar"]');
  await expect(composer).toBeVisible();
  await composer.fill(body);
  await composer.press('Enter');

  // Toggle CommentsPanel — header MessageSquare button
  await page.getByRole('button', { name: /panel komentar/i }).click();

  // Panel shows our thread
  const panel = page.locator('aside').last();
  await expect(panel).toContainText(body);

  // Reply
  const replyInput = panel.locator('input[placeholder="Balas…"]');
  await replyInput.fill(reply);
  await replyInput.press('Enter');
  await expect(panel).toContainText(reply);

  // Add 👍 reaction — the SmilePlus button is hidden until hover; force-click it.
  await panel.locator('button[aria-label="Tambah reaksi"]').first().click({ force: true });
  await page.getByRole('button', { name: '👍' }).first().click();

  // Reaction chip with count=1 appears
  const chip = panel.locator('button', { hasText: '👍' }).first();
  await expect(chip).toContainText('1');
});
```

- [ ] **Step 2: Run + iterate**

```
cd D:/DMS-2/web && npx playwright test sp3-document-comment.spec.ts
```
Expected: PASS within ~25s.

Likely flake points:
- Triple-click selection vs the typed phrase. If the editor pre-fills empty `<p>`, triple-click may select the wrong line. Workaround: select via keyboard — `editor.press('Control+a')` after focus.
- BubbleToolbar / popover timing: Tippy animates in ~100ms; Playwright auto-waits.
- The `force-click` on SmilePlus is intentional — the button is opacity-0 until parent group hovered; the underlying element is still in the DOM.

- [ ] **Step 3: Commit**

```
git -C D:/DMS-2 add web/tests/sp3-document-comment.spec.ts
git -C D:/DMS-2 commit -m "test(web/e2e): comment thread + reply + reaction smoke"
```

---

### Task 7: Spec — user-biasa published view

**Files:**
- Create: `web/tests/sp3-document-published.spec.ts`

- [ ] **Step 1: Write the spec**

The E2E Document has no approved snapshot, so PublishedView shows its empty state. We verify:
- The biasa user CAN reach the doc URL (allowedView based on `roles.length > 0`).
- The editor (`.ProseMirror`) is NOT mounted in editable mode — PublishedView path renders a static read-only view.

```ts
import { expect, test } from '@playwright/test';
import { E2E_BIASA, fetchE2EDocumentId, fetchE2EWorkspaceId, loginAs } from './helpers/auth';

test('e2e_biasa lands on PublishedView (no editor) for a doc with no approved version', async ({ page }) => {
  await loginAs(page, E2E_BIASA);
  const wsId = await fetchE2EWorkspaceId(page);
  const docId = await fetchE2EDocumentId(page, wsId);

  await page.goto(`/sp3/workspaces/${wsId}/document/${docId}`);
  await page.waitForLoadState('networkidle');

  // Editor (live collab) should NOT be present in editable mode.
  const editable = page.locator('.ProseMirror[contenteditable="true"]');
  await expect(editable).toHaveCount(0);

  // The doc title is visible (admin's view header) and the body shows the
  // user-biasa fallback. Exact message depends on PublishedView's empty state;
  // assert the page rendered something with the doc title at minimum.
  await expect(page.getByText('E2E Document')).toBeVisible();

  // Also: comment trigger and snapshot history should NOT be present.
  await expect(page.getByRole('button', { name: /Komentar|panel komentar/i })).toHaveCount(0);
});
```

- [ ] **Step 2: Run + iterate**

```
cd D:/DMS-2/web && npx playwright test sp3-document-published.spec.ts
```
Expected: PASS within ~15s.

If the assertions don't match what PublishedView actually shows, open the page manually in a browser as e2e_biasa and update the assertions to match the real text. The "no comment button visible" check is critical — that's the regression guard.

- [ ] **Step 3: Commit**

```
git -C D:/DMS-2 add web/tests/sp3-document-published.spec.ts
git -C D:/DMS-2 commit -m "test(web/e2e): user-biasa PublishedView smoke"
```

---

### Task 8: Makefile target + README note

**Files:**
- Modify: `Makefile`
- Modify: `README.md`

- [ ] **Step 1: Inspect existing Makefile for the e2e target**

Run: `cat D:/DMS-2/Makefile | grep -A 3 "^e2e:"`
Expected: the current `e2e:` target that runs `cd web && npm run test:e2e`.

- [ ] **Step 2: Add seed-e2e + e2e-full targets**

In `Makefile`, after the existing `e2e:` target, add:

```makefile
seed-e2e:
	go run ./cmd/seed-e2e

# Full E2E loop. Brings up DB + collab sidecar, builds + embeds the frontend,
# seeds fixtures, runs Go server, kicks off Playwright, then cleans up.
# Reduces the auto-snapshot debounce so the snapshot spec sees a fresh row.
e2e-full: db-up collab-up web-embed seed-e2e
	@echo ">> starting Go server (background)"
	@AUTO_SNAPSHOT_QUIET_MS=3000 docker compose up -d collab --force-recreate
	@sleep 3
	@(set -a && . ./.env && set +a && \
	  COLLAB_MATERIALIZE_URL=http://localhost:1235 \
	  go run ./cmd/server) & \
	  echo $$! > /tmp/dms2-e2e-server.pid
	@sleep 4
	@cd web && npm run test:e2e ; ret=$$? ; \
	  kill `cat /tmp/dms2-e2e-server.pid` 2>/dev/null ; \
	  rm -f /tmp/dms2-e2e-server.pid ; \
	  docker compose up -d collab --force-recreate ; \
	  exit $$ret
```

(Use tabs, not spaces, for Makefile indentation.)

- [ ] **Step 3: Add a README line**

In `README.md`, in the Tests section, replace the line about `npm run test:e2e` with:

```markdown
```powershell
go test ./...                       # unit tests
go test -tags=integration ./...     # integration tests (requires Docker)
make seed-e2e                       # provision E2E fixtures (idempotent)
make e2e-full                       # full E2E loop (db + collab + build + test)
```
```

- [ ] **Step 4: Commit**

```
git -C D:/DMS-2 add Makefile README.md
git -C D:/DMS-2 commit -m "build: e2e-full make target + README note"
```

---

### Task 9: Full e2e-full run + flake fixes

**Files:** none, but expect to revisit specs

- [ ] **Step 1: Restart collab with lower debounce**

```
cd D:/DMS-2 && AUTO_SNAPSHOT_QUIET_MS=3000 docker compose up -d collab --force-recreate && sleep 3
```

- [ ] **Step 2: Run the whole suite**

```
cd D:/DMS-2/web && npx playwright test
```
Expected: 5 new specs + 3 existing specs all PASS (or skip the legacy/unrelated ones gracefully).

- [ ] **Step 3: Fix flakies**

For each failure: inspect the trace, identify root cause, adjust timing/selectors INLINE in the affected spec. Commit each fix with a tight message like:
```
test(web/e2e/<name>): wait for X before clicking Y
```

Don't change app code to satisfy a flaky test — the regression guard's value is honesty about what's stable.

- [ ] **Step 4: Restore collab to default debounce**

```
cd D:/DMS-2 && docker compose up -d collab --force-recreate
```

- [ ] **Step 5: Final commit (if any flake fixes pending)**

If a step amended a spec without commit, commit now per the template above.

---

### Task 10: Merge branch back to SP3

- [ ] **Step 1: Confirm branch state**

```
git -C D:/DMS-2 log --oneline SP3..SP3-e2e-smoke | wc -l
```
Expected: 9-12 commits.

- [ ] **Step 2: Fast-forward into SP3**

```
git -C D:/DMS-2 checkout SP3
git -C D:/DMS-2 merge --ff-only SP3-e2e-smoke
```

- [ ] **Step 3: (Optional) delete the merged branch**

```
git -C D:/DMS-2 branch -d SP3-e2e-smoke
```

---

## Self-Review Notes

**Spec coverage check** (against `docs/superpowers/specs/2026-05-24-sp3-e2e-backfill-design.md`):

- §1 context → covered by overall plan
- §3.1 CRUD → Task 3
- §3.2 Editor → Task 4
- §3.3 Snapshot → Task 5
- §3.4 Comment → Task 6
- §3.5 Published → Task 7
- §4 Fixtures (e2e_biasa, workspace, role, document) → Task 1
- §5 Helpers (loginAs + fixture lookups) → Task 2
- §6 Run target (Makefile + README) → Task 8
- §7 Stability concerns (timing waits) → addressed in spec code in Tasks 3-7
- §9 Estimation matches task count

**Placeholder scan:** the snapshot spec relies on `AUTO_SNAPSHOT_QUIET_MS=3000` being set in compose env before run; Task 5 step 2 + Task 8 e2e-full target both export it. No TODOs.

**Type consistency:** `loginAs(page, creds)` signature stable across all specs (Tasks 3-7). `fetchE2EWorkspaceId` and `fetchE2EDocumentId` consistent. SQL column names match Task 1's seed:
- `sp3_workspace.slug` (Task 1 step 4) ↔ helper uses `slug` (Task 2)
- `sp3_workspace_role_assignment(workspace_id, principal_type, principal_id, role)` (Task 1) — matches what the doc visibility flow expects

**Selector caveat:** specs use Indonesian text labels (`Dokumen baru`, `Tambah komentar`). These match the current UI in this codebase. If a future PR translates the UI to English, the specs need to follow.
