import { env } from "./env.js";
import * as Y from "yjs";
import { tiptapJSONFromYjsXml } from "./tiptapSerializer.js";

type Pending = { lastEditorUserId: number | null; timer: NodeJS.Timeout; doc: Y.Doc };
const pending = new Map<number, Pending>();

export function scheduleMentionSync(docId: number, lastEditorUserId: number | null, doc: Y.Doc) {
  const existing = pending.get(docId);
  if (existing) clearTimeout(existing.timer);
  const timer = setTimeout(() => fire(docId), env.MENTION_DEBOUNCE_MS);
  pending.set(docId, { lastEditorUserId, timer, doc });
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
    const json = tiptapJSONFromYjsXml(p.doc);
    const userIds = extractMentionUserIds(json);
    const res = await fetch(`${env.GO_BASE_URL}/api/_internal/collab/mentions`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Internal-Token": env.INTERNAL_TOKEN,
      },
      body: JSON.stringify({
        doc_id: docId,
        user_ids: userIds,
        last_editor_user_id: p.lastEditorUserId,
      }),
    });
    if (!res.ok) console.warn(`mention sync ${docId} failed: ${res.status}`);
  } catch (err) {
    console.warn(`mention sync ${docId} error:`, err);
  }
}

export function extractMentionUserIds(doc: unknown): number[] {
  const set = new Set<number>();
  const walk = (n: unknown) => {
    if (!n || typeof n !== "object") return;
    const node = n as { type?: string; attrs?: { user_id?: unknown }; content?: unknown[] };
    if (node.type === "mention" && node.attrs && node.attrs.user_id !== undefined) {
      const id = Number(node.attrs.user_id);
      if (Number.isFinite(id) && id > 0) set.add(id);
    }
    if (Array.isArray(node.content)) node.content.forEach(walk);
  };
  walk(doc);
  return Array.from(set);
}
