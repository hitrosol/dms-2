import { Pool } from "pg";
import * as Y from "yjs";
import { env } from "./env.js";
import { scheduleAutoSnapshot } from "./autoSnapshot.js";
import { scheduleMentionSync } from "./mentions.js";

const pool = new Pool({ connectionString: env.PG_URL });

const cacheState = new Map<number, { updatesSinceRefresh: number; lastRefresh: number }>();

export function _resetCacheStateForTest() {
  cacheState.clear();
}

export async function onLoadDocument(data: any): Promise<Y.Doc> {
  const docId: number = data.context.docId;
  const docRow = await pool.query(
    `SELECT yjs_state_cache, yjs_cache_update_id FROM sp3_document WHERE id = $1`,
    [docId],
  );
  const cache: Buffer | null = docRow.rows[0]?.yjs_state_cache ?? null;
  const cachePtr: number | null = docRow.rows[0]?.yjs_cache_update_id ?? null;

  const updates = await pool.query(
    `SELECT id, update_data FROM sp3_document_yjs_update
     WHERE document_id = $1 AND ($2::bigint IS NULL OR id > $2)
     ORDER BY id ASC`,
    [docId, cachePtr],
  );

  const ydoc = new Y.Doc();
  if (cache && cache.length > 0) Y.applyUpdate(ydoc, new Uint8Array(cache));
  for (const row of updates.rows) {
    Y.applyUpdate(ydoc, new Uint8Array(row.update_data));
  }
  return ydoc;
}

export async function onStoreDocument(data: any): Promise<void> {
  const docId: number = data.context.docId;
  const userId: number = data.context.user.id;
  const clientId: number | null = data.context.user.clientId ?? null;
  const update: Uint8Array = data.update;

  await pool.query(
    `INSERT INTO sp3_document_yjs_update
       (document_id, user_id, update_data, byte_len, client_id)
     VALUES ($1, $2, $3, $4, $5)`,
    [docId, userId, Buffer.from(update), update.byteLength, clientId],
  );

  scheduleAutoSnapshot(docId, userId, env.AUTO_SNAPSHOT_QUIET_MS);
  scheduleMentionSync(docId, userId, data.document);

  const st = cacheState.get(docId) ?? { updatesSinceRefresh: 0, lastRefresh: Date.now() };
  st.updatesSinceRefresh++;
  const elapsedMs = Date.now() - st.lastRefresh;
  const trigger = st.updatesSinceRefresh >= env.STATE_CACHE_UPDATES_BATCH
                || elapsedMs >= env.STATE_CACHE_SECONDS_BATCH * 1000;
  if (trigger) {
    await refreshCache(docId, data.document);
    st.updatesSinceRefresh = 0;
    st.lastRefresh = Date.now();
  }
  cacheState.set(docId, st);
}

async function refreshCache(docId: number, document: Y.Doc) {
  const state = Y.encodeStateAsUpdate(document);
  const lastIDRow = await pool.query(
    `SELECT COALESCE(MAX(id), 0) AS max_id FROM sp3_document_yjs_update WHERE document_id = $1`,
    [docId],
  );
  const maxID: number = Number(lastIDRow.rows[0].max_id);
  await pool.query(
    `UPDATE sp3_document
       SET yjs_state_cache = $2, yjs_cache_update_id = NULLIF($3::bigint, 0)
     WHERE id = $1`,
    [docId, Buffer.from(state), maxID],
  );
}
