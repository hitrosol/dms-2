import { env } from "./env.js";

// Per-doc debounce so a snapshot fires only after the editor has been quiet
// for the configured window. Each new change resets the timer.
type Pending = { userId: number; timer: NodeJS.Timeout };
const pending = new Map<number, Pending>();

export function scheduleAutoSnapshot(docId: number, userId: number, quietMs: number) {
  const existing = pending.get(docId);
  if (existing) clearTimeout(existing.timer);
  const timer = setTimeout(() => fire(docId), quietMs);
  pending.set(docId, { userId, timer });
}

export function _clearPendingForTest() {
  for (const p of pending.values()) clearTimeout(p.timer);
  pending.clear();
}

async function fire(docId: number) {
  const p = pending.get(docId);
  if (!p) return;
  pending.delete(docId);
  try {
    const res = await fetch(`${env.GO_BASE_URL}/api/_internal/collab/auto-snapshot`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Internal-Token": env.INTERNAL_TOKEN,
      },
      body: JSON.stringify({ doc_id: docId, user_id: p.userId }),
    });
    if (!res.ok) console.error(`auto-snapshot ${docId} failed: ${res.status}`);
  } catch (err) {
    console.error(`auto-snapshot ${docId} error:`, err);
  }
}
