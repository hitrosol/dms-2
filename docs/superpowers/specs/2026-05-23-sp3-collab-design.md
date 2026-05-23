# SP3 Collab — Real-time Multi-Editor + Audit-Friendly History — Design Spec

**Date**: 2026-05-23
**Branch**: `SP3-collab` (cabang dari `SP3`, sesudah `SP3-editor-polish-1` selesai di-merge)
**Scope**: Refactor model penyimpanan dokumen SP3 dari "full snapshot per save" ke "Yjs CRDT op log + named snapshots", plus enable multi-editor real-time via Hocuspocus sidecar.

## Motivation

`requirement_sp3.md` mencantumkan dua kebutuhan yang tidak bisa dipenuhi model snapshot saat ini:

- **F1 Multi-editing (collaborative)** — beberapa user edit dokumen bersamaan real-time. Selling point penting untuk client.
- **F7 Audit log per-perubahan granular** — setiap perubahan tercatat sampai level kata/section, dan harus bisa dipertahankan dalam waktu lama (Q8: dokumen kebijakan/SOP umumnya disimpan permanen untuk audit OJK).

Model existing (`sp3_document.working_content_json` + snapshot `sp3_document_revision` per save) memenuhi audit dasar tapi:
- Tidak support multi-edit (race condition saat 2 user save bersamaan)
- Granularitas audit hanya per save, bukan per perubahan
- Storage tumbuh proporsional terhadap ukuran dokumen × jumlah save

Refactor ini mengganti storage backbone dengan **Yjs CRDT operation log** (granular, multi-edit safe, audit-ready), didampingi **named snapshots** sebagai milestone yang human-readable.

## Design Direction

**Locked decisions** (dari brainstorming 2026-05-23):

- **Scope sprint**: collab + audit log + retire old revision model (paling ambisius dari 3 opsi)
- **Existing data**: wipe & start clean (dev/staging only, belum ada data produksi yang dipertahankan)
- **Deployment Hocuspocus**: tambah service di `docker-compose.yml`
- **History storage**: op log granular + named snapshots (manual save + workflow transition + future auto)
- **Persistensi**: hybrid — Hocuspocus tulis op log via Postgres role yang INSERT-only; Go tulis snapshot + metadata
- **Editor concurrency limit**: max 5 editor concurrent per dokumen (hard limit di verify endpoint); viewer unlimited
- **Visibility F4** (user-biasa hanya lihat versi approved): infrastruktur dibangun sprint ini, trigger approved snapshot menyusul di Plan 3

**Stack pilihan**:
- Yjs CRDT (de-facto standard collab)
- Hocuspocus 2.x (Node sidecar, official Yjs server)
- TipTap `@tiptap/extension-collaboration` + `collaboration-cursor`
- Go-side Yjs materialization via `wazero` + `ywasm` (Rust y-crdt compiled ke WASM, dijalankan pure-Go)

**Konsekuensi terhadap vertical-stack preference**: introducing Node sidecar (`collab/` container) — kompromi sadar yang user setujui karena alternatif pure-Go binding Yjs belum mature dan multi-edit urgent next sprint.

## Section 1 — Architecture

```
┌─────────────────┐                              ┌─────────────────┐
│ Browser         │     WebSocket (Yjs/y-ws)     │ Hocuspocus      │
│ TipTap + Yjs    │ ◄──────────────────────────► │ (Node container)│
│ y-websocket     │                              │                 │
│ provider        │                              │ - Auth via HTTP │
└────────┬────────┘                              │   to Go         │
         │                                       │ - Append Yjs    │
         │ HTTPS (REST)                          │   updates to PG │
         ▼                                       └────────┬────────┘
┌─────────────────┐                                       │
│ Go backend      │   internal HTTP (verify)              │ INSERT-only role
│ :8080           │ ◄─────────────────────────────────────┘
│                 │
│ - REST CRUD     │
│ - Snapshots     │      ┌───────────────────┐
│ - Verify auth   ├─────►│ Postgres :5432    │
│ - Named save    │      │                   │
└─────────────────┘      │ sp3_document      │ (current row + state cache)
                         │ sp3_document_     │
                         │   yjs_update      │ (op log, INSERT-only role)
                         │ sp3_document_     │
                         │   snapshot        │ (named milestones)
                         └───────────────────┘
```

### Data flow — user mengetik

1. Browser TipTap emit perubahan → Yjs CRDT update (binary).
2. y-websocket provider kirim update ke Hocuspocus via WS.
3. Hocuspocus broadcast ke semua client lain di "room" dokumen tersebut.
4. Hocuspocus INSERT update binary ke `sp3_document_yjs_update` (1 baris per update, dengan `user_id` + `ts`).
5. Berkala (debounced: setiap 50 update atau 30 detik), Hocuspocus serialize Yjs state ke `sp3_document.yjs_state_cache` + update `yjs_cache_update_id`.

### Data flow — user buka dokumen

1. FE call `GET /api/sp3/document/{id}/load` → Go return metadata + `yjs_state_cache` + delta updates setelah cache pointer.
2. FE init Y.Doc dari state itu (first paint cepat, tanpa nunggu WS).
3. FE open WS ke Hocuspocus dengan cookie session.
4. Hocuspocus `onAuthenticate` → POST `/api/_internal/collab/verify` ke Go → return `user_id`, `mode` (editor/viewer), `color`, `display_name`.
5. Hocuspocus load Yjs doc (server side) lalu sync delta ke client. User mulai edit.

### Data flow — manual snapshot / transition (Plan 3)

1. FE call `POST /api/sp3/document/{id}/snapshot` dengan label opsional, kind `'manual'`.
2. Go fetch state Yjs terkini (state cache + delta), materialize ke TipTap JSON via `wazero+ywasm`.
3. Insert ke `sp3_document_snapshot` dengan label, JSON, user_id, ts, `last_update_id` pointer ke op log.

## Section 2 — Data Model

### Tabel baru — `sp3_document_yjs_update` (op log, append-only)

```sql
CREATE TABLE sp3_document_yjs_update (
  id          BIGSERIAL PRIMARY KEY,
  document_id BIGINT      NOT NULL REFERENCES sp3_document(id) ON DELETE RESTRICT,
  user_id     BIGINT      NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  ts          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  update_data BYTEA       NOT NULL,
  byte_len    INTEGER     NOT NULL,
  client_id   BIGINT
);
CREATE INDEX idx_yjs_update_doc_ts ON sp3_document_yjs_update(document_id, ts);
CREATE INDEX idx_yjs_update_user   ON sp3_document_yjs_update(user_id, ts);
```

Append-only di-enforce di schema level via Postgres role grant (lihat Section 7).

### Tabel baru — `sp3_document_snapshot` (named milestones)

```sql
CREATE TYPE sp3_snapshot_kind AS ENUM ('manual', 'transition', 'auto');

CREATE TABLE sp3_document_snapshot (
  id              BIGSERIAL PRIMARY KEY,
  document_id     BIGINT              NOT NULL REFERENCES sp3_document(id) ON DELETE RESTRICT,
  taken_by        BIGINT              NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  taken_at        TIMESTAMPTZ         NOT NULL DEFAULT NOW(),
  kind            sp3_snapshot_kind   NOT NULL,
  label           VARCHAR(255),
  workflow_status sp3_document_status NOT NULL,
  yjs_state       BYTEA               NOT NULL,
  content_json    JSONB               NOT NULL,
  last_update_id  BIGINT REFERENCES sp3_document_yjs_update(id)
);
CREATE INDEX idx_doc_snapshot_doc_ts
  ON sp3_document_snapshot(document_id, taken_at DESC);
CREATE INDEX idx_doc_snapshot_published
  ON sp3_document_snapshot(document_id, taken_at DESC)
  WHERE workflow_status = 'approved';
```

- `content_json` = TipTap JSON readable → audit UI bisa langsung render tanpa replay op log.
- `yjs_state` = Yjs state binary → restore version (load + edit) tanpa replay full op log.
- `last_update_id` = bookmark → "op log antara snapshot N dan N+1 adalah audit detail di rentang itu".

### Modifikasi — `sp3_document`

```sql
ALTER TABLE sp3_document
  DROP COLUMN working_content_json,
  ADD COLUMN yjs_state_cache     BYTEA   NOT NULL DEFAULT '\x',
  ADD COLUMN yjs_cache_update_id BIGINT REFERENCES sp3_document_yjs_update(id),
  ADD COLUMN active_editor_count SMALLINT NOT NULL DEFAULT 0
    CHECK (active_editor_count >= 0 AND active_editor_count <= 5);
```

- `yjs_state_cache` — di-update Hocuspocus berkala, fast doc load tanpa replay.
- `active_editor_count` — counter editor mode connection (bukan viewer), dipakai Go untuk enforce 5-editor limit. CHECK constraint defense-in-depth.

### Retired — `sp3_document_revision` + enum `sp3_save_type`

```sql
DROP TABLE sp3_document_revision;
DROP TYPE  sp3_save_type;
```

Replacement mapping:
- `save_type='autosave'` → tidak ada (semua sync real-time via Yjs)
- `save_type='manual'`   → `sp3_document_snapshot(kind='manual')`
- `save_type='transition'` → `sp3_document_snapshot(kind='transition')` (Plan 3)

## Section 3 — Permissions & Auth Flow

### Matriks akses per role

| Role | Connect WS Hocuspocus? | Lihat op log? | Lihat snapshot? | Lihat working copy (live)? |
|---|---|---|---|---|
| `admin_sp3` | ✅ editor | ✅ semua | ✅ semua | ✅ |
| `drafter` | ✅ editor (kalau quota) / viewer | ✅ semua | ✅ semua | ✅ |
| `reviewer` | ✅ viewer (live) | ✅ semua | ✅ semua | ✅ |
| `approver` | ✅ viewer (live) | ✅ semua | ✅ semua | ✅ |
| `user` (user biasa) | ❌ ditolak | ❌ | ✅ hanya `workflow_status='approved'` | ❌ |

User biasa **tidak boleh** masuk realtime channel — itu adalah jalur ke working copy yang belum approved (F4 visibility rule). Mereka hanya jalan via REST ke endpoint `/published*`.

### Connection handshake

```
Browser → Hocuspocus: WS upgrade, Cookie: session=...
Hocuspocus → Go: POST /api/_internal/collab/verify
                 Headers: X-Internal-Token, Cookie
                 Body: { doc_id, client_id }
Go: validate cookie → user_id → resolve workspace role
    → decideMode(roles, currentEditorCount)
    → if mode='editor': SELECT FOR UPDATE active_editor_count; check < 5; INCR
    → return { user_id, mode, color, display_name }
Hocuspocus: if mode='viewer' → connection.readOnly = true
Hocuspocus → Browser: WS accepted
```

### Endpoint internal baru di Go

| Endpoint | Caller | Tujuan |
|---|---|---|
| `POST /api/_internal/collab/verify` | Hocuspocus | Auth + role + assign mode + atomic increment editor count |
| `POST /api/_internal/collab/release` | Hocuspocus | Decrement editor count saat disconnect |
| `POST /api/_internal/collab/heartbeat` | Hocuspocus (60s loop) | Reconcile editor count (defense terhadap Hocuspocus crash) |

Proteksi: `X-Internal-Token` (env `COLLAB_INTERNAL_TOKEN`) + IP allowlist middleware (loopback / docker internal network).

### Role → mode mapping

```go
const MaxConcurrentEditors = 5

var writeRoles      = map[string]bool{"drafter": true, "admin_sp3": true}
var liveViewerRoles = map[string]bool{"reviewer": true, "approver": true}

func decideMode(roles []string, currentEditorCount int) (mode string, allowConnect bool) {
    if hasAny(roles, writeRoles) {
        if currentEditorCount >= MaxConcurrentEditors {
            return "viewer", true                 // bumped to viewer
        }
        return "editor", true
    }
    if hasAny(roles, liveViewerRoles) {
        return "viewer", true
    }
    return "", false                              // user biasa & non-member → reject
}
```

### Failure modes

| Skenario | Mitigasi |
|---|---|
| Hocuspocus crash mid-session | Heartbeat 60s + reset count kalau heartbeat hilang >2 menit |
| Cookie expired selama session aktif | Tidak re-verify per update (sprint ini); FE prompt re-login saat next REST call gagal 401. Periodic re-verify deferred kecuali OJK spec memintanya. |
| Race 2 user ke editor ke-5 | Verify endpoint pakai `SELECT FOR UPDATE` pada `active_editor_count` dalam transaction — atomic |
| Internal token bocor | Token hanya beri akses verify/release, bukan data dokumen. Plus IP allowlist. |

## Section 4 — Backend Changes (Go)

### Struktur file di `internal/modules/sp3/document/`

| File | Status | Tujuan |
|---|---|---|
| `model.go` | modify | Drop `Revision`/`RevisionSummary`; add `Snapshot`, `SnapshotSummary`, `DocumentLoad` |
| `repository.go` | rewrite section | Hapus `UpdateContent`, `ListRevisions`, `GetRevision`. Tambah `GetYjsState`, `LoadStateWithReplay`, `CreateSnapshot`, `ListSnapshots`, `GetSnapshot`, `RestoreFromSnapshot`, `ListPublishedSnapshots`, `GetPublishedSnapshot`, `IncrementEditorCount`, `DecrementEditorCount` |
| `service.go` | modify | Hapus content branch di `Update()` (title-only sekarang). Tambah `GetForLoad`, `CreateSnapshot`, `ListSnapshots`, `RestoreFromSnapshot`, `GetPublished`, `ListPublished` |
| `handler.go` | modify | Hapus PATCH content + revision routes. Tambah snapshot + published routes |
| `collab_authz.go` | **new** | `decideMode`, `MaxConcurrentEditors`, role sets |
| `collab_handler.go` | **new** | Internal endpoints: verify, release, heartbeat; mounted di sub-router `/api/_internal/collab/*` dengan token + IP middleware |
| `yjs_codec.go` | **new** | Wrap `wazero+ywasm`: decode state, materialize ke TipTap JSON, apply update batch |

### Route map (final after refactor)

```
PUBLIC (cookie session):
  GET    /api/sp3/workspace/{wid}/document           list (unchanged)
  POST   /api/sp3/workspace/{wid}/document           create (unchanged)
  GET    /api/sp3/document/{id}                      get metadata only
  GET    /api/sp3/document/{id}/load                 metadata + yjs_state for editor init
  PATCH  /api/sp3/document/{id}                      title/metadata only (no content)
  DELETE /api/sp3/document/{id}                      archive (unchanged)
  POST   /api/sp3/document/{id}/snapshot             create named snapshot { label }
  GET    /api/sp3/document/{id}/snapshot             list snapshots
  GET    /api/sp3/document/{id}/snapshot/{sid}       fetch snapshot (with content_json)
  POST   /api/sp3/document/{id}/restore/{sid}        restore snapshot (creates new snapshot)
  GET    /api/sp3/document/{id}/published            latest approved snapshot (404 if none)
  GET    /api/sp3/document/{id}/published/history    list snapshots WHERE workflow_status='approved'
  GET    /api/sp3/document/{id}/published/{sid}      fetch one approved snapshot

INTERNAL (X-Internal-Token + IP allowlist):
  POST   /api/_internal/collab/verify
  POST   /api/_internal/collab/release
  POST   /api/_internal/collab/heartbeat

REMOVED:
  PATCH /document/{id} content branch    (Hocuspocus owns content writes)
  GET   /document/{id}/revision*         (replaced by snapshot endpoints)
```

### Yjs di Go — library choice

`github.com/y-crdt/y-crdt` (Rust) di-compile ke WASM, dijalankan via `github.com/tetratelabs/wazero` (pure-Go WASM runtime, no CGO). Dipakai hanya di critical path snapshot creation (materialize state → JSON). Not in WS path.

Fallback bila ywasm bermasalah: tambahkan endpoint internal di Hocuspocus untuk materialize, Go call via HTTP. Adds 1 hop tapi unblock.

## Section 5 — Frontend Changes

### Dependencies tambahan (`web/package.json`)

```jsonc
"yjs": "^13.6.x",
"y-protocols": "^1.0.x",
"@hocuspocus/provider": "^2.x",
"@tiptap/extension-collaboration": "^2.27.x",
"@tiptap/extension-collaboration-cursor": "^2.27.x"
```

### Struktur file di `web/src/modules/sp3/documents/`

| File | Status | Tujuan |
|---|---|---|
| `editor/extensions.ts` | modify | Inject `Collaboration` + `CollaborationCursor` saat collab mode. Disable TipTap `History` (Yjs handle undo/redo). |
| `editor/EditorChrome.tsx` | modify signifikan | Hapus controlled content path; consume Y.Doc dari hook. Hapus debounce autosave. |
| `editor/useCollabDoc.ts` | **new** | Lifecycle hook: load state from REST → init Y.Doc → open Hocuspocus provider → manage status (loading/ready/denied) + peers awareness |
| `editor/PresencePeers.tsx` | **new** | Avatar bar peer aktif (warna + nama, badge editor/viewer) |
| `editor/SaveStatusPill.tsx` | rewrite | Status: "Tersambung • N orang", "Anda viewer", "Reconnecting...", "Quota editor penuh" |
| `editor/SnapshotMenu.tsx` | **new** | "Simpan Versi" + "Riwayat" UI |
| `editor/PublishedView.tsx` | **new** | Read-only view untuk role `user` — fetch `/published`, render TipTap editable=false, tidak buka WS |
| `editor/DocumentPage.tsx` | modify | Switch component berdasarkan `mode`: editor/viewer → `EditorChrome` collab; user → `PublishedView` |
| `api/document.ts` | modify | Hapus `updateContent`; tambah `loadDocument`, `createSnapshot`, `listSnapshots`, `getSnapshot`, `restoreSnapshot`, `getPublished`, `listPublished` |

### `useCollabDoc()` sketch

```tsx
export function useCollabDoc(docId: number) {
  const [state, setState] = useState<CollabState>({ status: 'loading' });

  useEffect(() => {
    let provider: HocuspocusProvider | null = null;
    let doc: Y.Doc | null = null;
    let cancelled = false;

    (async () => {
      const { document, yjsState } = await loadDocument(docId);
      if (cancelled) return;

      doc = new Y.Doc();
      if (yjsState?.length) Y.applyUpdate(doc, base64Decode(yjsState));

      provider = new HocuspocusProvider({
        url: import.meta.env.VITE_COLLAB_WS_URL,
        name: `doc-${docId}`,
        document: doc,
      });

      provider.on('authenticated', ({ mode, user, color }) =>
        setState({ status: 'ready', mode, doc, provider, peers: provider!.awareness.getStates() }));
      provider.on('authenticationFailed', ({ reason }) =>
        setState({ status: 'denied', reason }));
      provider.awareness.on('change', () =>
        setState(s => ({ ...s, peers: provider!.awareness.getStates() })));
    })();

    return () => { cancelled = true; provider?.destroy(); doc?.destroy(); };
  }, [docId]);

  return state;
}
```

### EditorChrome — collab mode

```tsx
const { doc, provider, peers, mode } = useCollabDoc(docId);

const editor = useEditor({
  extensions: [
    ...editorExtensionsBase,                       // StarterKit with History DISABLED
    Collaboration.configure({ document: doc }),
    CollaborationCursor.configure({
      provider,
      user: { name: currentUser.name, color: assignedColor },
    }),
  ],
  editable: mode === 'editor',                     // viewer: read-only but live
}, [doc, provider, mode]);
```

- Hapus useEffect "sync external content changes" — Yjs handles itu.
- Hapus debounce autosave — semua keystroke = Yjs update.

### PublishedView untuk user-biasa

```tsx
const { data, error } = useQuery({
  queryKey: ['published', docId],
  queryFn: () => getPublishedDocument(docId),
});

if (error?.status === 404)
  return <EmptyState title="Dokumen ini belum pernah dipublikasikan" />;

return (
  <div>
    <Badge>v{data.versionNumber} • disetujui {formatDate(data.taken_at)}</Badge>
    <ReadOnlyTipTap content={data.content_json} />
  </div>
);
```

Tidak ada Yjs, tidak ada WS, tidak ada history menu.

### Vite dev config

```ts
server: {
  proxy: {
    '/api':    'http://localhost:8080',
    '/collab': { target: 'ws://localhost:1234', ws: true, changeOrigin: true },
  },
},
```

## Section 6 — Hocuspocus Service

### Struktur folder `collab/`

```
collab/
├── Dockerfile
├── package.json
├── tsconfig.json
├── src/
│   ├── server.ts            # bootstrap dengan hooks
│   ├── auth.ts              # onAuthenticate → call Go verify
│   ├── persistence.ts       # onLoadDocument + onChange → INSERT op log + refresh state cache
│   ├── editorTracking.ts    # onDisconnect → call Go release
│   └── env.ts               # config
└── README.md
```

`collab/` di repo root sejajar dengan `cmd/`, `web/`, `internal/`.

### `collab/Dockerfile`

```dockerfile
FROM node:20-alpine AS build
WORKDIR /app
COPY package.json package-lock.json* ./
RUN npm ci --omit=dev
COPY tsconfig.json ./
COPY src ./src
RUN npm install -D typescript && npx tsc

FROM node:20-alpine
WORKDIR /app
COPY --from=build /app/node_modules ./node_modules
COPY --from=build /app/dist ./dist
COPY package.json ./
ENV NODE_ENV=production
EXPOSE 1234
CMD ["node", "dist/server.js"]
```

### `collab/src/server.ts` skeleton

```ts
import { Server } from "@hocuspocus/server";
import { onAuthenticate } from "./auth";
import { onLoadDocument, onStoreDocument } from "./persistence";
import { onDisconnect } from "./editorTracking";
import { env } from "./env";

const server = Server.configure({
  port: env.PORT, address: "0.0.0.0", name: "dms-collab",
  async onAuthenticate(data)   { return onAuthenticate(data); },
  async onLoadDocument(data)   { return onLoadDocument(data); },
  async onChange(data)         { return onStoreDocument(data); },
  async onDisconnect(data)     { return onDisconnect(data); },
});

server.listen();
```

### `collab/src/persistence.ts` highlights

```ts
const pool = new Pool({ connectionString: env.PG_URL });    // role: sp3_collab_writer

export async function onLoadDocument({ context }) {
  const { rows: [docRow] } = await pool.query(
    `SELECT yjs_state_cache, yjs_cache_update_id FROM sp3_document WHERE id = $1`, [context.docId]);
  const { rows: updates } = await pool.query(
    `SELECT update_data FROM sp3_document_yjs_update
     WHERE document_id = $1 AND ($2::bigint IS NULL OR id > $2)
     ORDER BY id ASC`,
    [context.docId, docRow.yjs_cache_update_id]);

  const doc = new Y.Doc();
  if (docRow.yjs_state_cache.length) Y.applyUpdate(doc, docRow.yjs_state_cache);
  for (const u of updates) Y.applyUpdate(doc, u.update_data);
  return doc;
}

export async function onStoreDocument({ document, context, update }) {
  await pool.query(
    `INSERT INTO sp3_document_yjs_update (document_id, user_id, update_data, byte_len, client_id)
     VALUES ($1, $2, $3, $4, $5)`,
    [context.docId, context.user.id, update, update.byteLength, context.user.clientId ?? null]);
  await maybeRefreshStateCache(context.docId, document);
}
```

State cache refresh: tiap 50 update ATAU 30 detik (whichever first). Tidak transactional dengan INSERT — stale cache = sekadar replay lebih banyak update, no data loss.

### `docker-compose.yml` perubahan

```yaml
services:
  postgres:
    # existing
  collab:
    build: ./collab
    depends_on:
      postgres:
        condition: service_healthy
    environment:
      PORT: 1234
      PG_URL: postgres://sp3_collab_writer:${COLLAB_PG_PASSWORD}@postgres:5432/dms?sslmode=disable
      GO_BASE_URL: http://host.docker.internal:8080
      INTERNAL_TOKEN: ${COLLAB_INTERNAL_TOKEN}
    ports:
      - "1234:1234"
    restart: unless-stopped
```

`.env` baru:
```bash
COLLAB_PG_PASSWORD=<random hex 16>
COLLAB_INTERNAL_TOKEN=<random hex 32>
```

## Section 7 — Migration & Data Wipe

### `internal/modules/sp3/migrations/0004_collab.up.sql`

```sql
BEGIN;

-- 1. Drop old revision model
DROP TABLE IF EXISTS sp3_document_revision;
DROP TYPE  IF EXISTS sp3_save_type;

-- 2. Wipe existing documents (no production data to preserve)
TRUNCATE TABLE sp3_document RESTART IDENTITY CASCADE;

-- 3. Modify sp3_document
ALTER TABLE sp3_document
  DROP COLUMN working_content_json,
  ADD COLUMN yjs_state_cache     BYTEA   NOT NULL DEFAULT '\x',
  ADD COLUMN yjs_cache_update_id BIGINT,
  ADD COLUMN active_editor_count SMALLINT NOT NULL DEFAULT 0
    CHECK (active_editor_count >= 0 AND active_editor_count <= 5);

-- 4. Op log table
CREATE TABLE sp3_document_yjs_update (
  id          BIGSERIAL PRIMARY KEY,
  document_id BIGINT      NOT NULL REFERENCES sp3_document(id) ON DELETE RESTRICT,
  user_id     BIGINT      NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  ts          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  update_data BYTEA       NOT NULL,
  byte_len    INTEGER     NOT NULL,
  client_id   BIGINT
);
CREATE INDEX idx_yjs_update_doc_ts ON sp3_document_yjs_update(document_id, ts);
CREATE INDEX idx_yjs_update_user   ON sp3_document_yjs_update(user_id, ts);

-- 5. Forward FK for cache pointer
ALTER TABLE sp3_document
  ADD CONSTRAINT fk_yjs_cache_update
  FOREIGN KEY (yjs_cache_update_id) REFERENCES sp3_document_yjs_update(id);

-- 6. Snapshot table
CREATE TYPE sp3_snapshot_kind AS ENUM ('manual', 'transition', 'auto');

CREATE TABLE sp3_document_snapshot (
  id              BIGSERIAL PRIMARY KEY,
  document_id     BIGINT              NOT NULL REFERENCES sp3_document(id) ON DELETE RESTRICT,
  taken_by        BIGINT              NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  taken_at        TIMESTAMPTZ         NOT NULL DEFAULT NOW(),
  kind            sp3_snapshot_kind   NOT NULL,
  label           VARCHAR(255),
  workflow_status sp3_document_status NOT NULL,
  yjs_state       BYTEA               NOT NULL,
  content_json    JSONB               NOT NULL,
  last_update_id  BIGINT REFERENCES sp3_document_yjs_update(id)
);
CREATE INDEX idx_doc_snapshot_doc_ts
  ON sp3_document_snapshot(document_id, taken_at DESC);
CREATE INDEX idx_doc_snapshot_published
  ON sp3_document_snapshot(document_id, taken_at DESC)
  WHERE workflow_status = 'approved';

-- 7. Hocuspocus DB role (INSERT-only on op log)
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'sp3_collab_writer') THEN
    EXECUTE format('CREATE ROLE sp3_collab_writer LOGIN PASSWORD %L', current_setting('app.collab_password'));
  END IF;
END$$;

REVOKE ALL ON sp3_document_yjs_update FROM PUBLIC;
GRANT  INSERT, SELECT ON sp3_document_yjs_update         TO sp3_collab_writer;
GRANT  USAGE, SELECT  ON SEQUENCE sp3_document_yjs_update_id_seq TO sp3_collab_writer;

GRANT  SELECT ON sp3_document                            TO sp3_collab_writer;
GRANT  UPDATE (yjs_state_cache, yjs_cache_update_id)
       ON sp3_document                                   TO sp3_collab_writer;

COMMIT;
```

### `0004_collab.down.sql`

```sql
BEGIN;
REASSIGN OWNED BY sp3_collab_writer TO dms;
DROP OWNED BY sp3_collab_writer;
DROP ROLE IF EXISTS sp3_collab_writer;

DROP TABLE IF EXISTS sp3_document_snapshot;
DROP TYPE  IF EXISTS sp3_snapshot_kind;

ALTER TABLE sp3_document DROP CONSTRAINT IF EXISTS fk_yjs_cache_update;
DROP TABLE IF EXISTS sp3_document_yjs_update;

ALTER TABLE sp3_document
  DROP COLUMN IF EXISTS active_editor_count,
  DROP COLUMN IF EXISTS yjs_cache_update_id,
  DROP COLUMN IF EXISTS yjs_state_cache,
  ADD  COLUMN working_content_json JSONB NOT NULL DEFAULT '{}'::jsonb;

CREATE TYPE sp3_save_type AS ENUM ('autosave', 'manual', 'transition');
CREATE TABLE sp3_document_revision (
  id              BIGSERIAL PRIMARY KEY,
  document_id     BIGINT NOT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  saved_by        BIGINT NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  saved_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  save_type       sp3_save_type NOT NULL,
  content_json    JSONB NOT NULL,
  workflow_status sp3_document_status NOT NULL
);
CREATE INDEX idx_sp3_document_revision_doc
  ON sp3_document_revision(document_id, saved_at DESC);
COMMIT;
```

### Bootstrap collab password

`cmd/migrate` baca env `COLLAB_PG_PASSWORD`, set `app.collab_password` di session sebelum `migrate up`. Password sama yang dipakai container `collab` connect ke Postgres.

Workflow developer baru:
```bash
docker compose up -d postgres
echo "COLLAB_PG_PASSWORD=$(openssl rand -hex 16)" >> .env
echo "COLLAB_INTERNAL_TOKEN=$(openssl rand -hex 32)" >> .env
make migrate
docker compose up -d collab
```

### Seeder

`cmd/seed` tidak terdampak. `cmd/seed-e2e` perlu update — hapus reference `working_content_json` & `sp3_document_revision`; gunakan create document kosong + (kalau perlu) INSERT direct ke `sp3_document_snapshot` untuk test fixtures.

### Sanity check pasca-migrate

```sql
SET ROLE sp3_collab_writer;
INSERT INTO sp3_document_yjs_update (...) VALUES (...);                 -- ✅ allowed
UPDATE sp3_document_yjs_update SET update_data = '\x00' WHERE id = 1;   -- ❌ permission denied
DELETE FROM sp3_document_yjs_update WHERE id = 1;                       -- ❌ permission denied
RESET ROLE;
```

## Section 8 — Testing Strategy

### Backend unit & integration (Go)

| Test | Lokasi | Cakupan |
|---|---|---|
| `decideMode()` matrix | `collab_authz_test.go` | Tabel role × quota → mode benar |
| Verify endpoint atomicity | `..._integration_test.go` (build tag `integration`) | 6 goroutine concurrent → tepat 5 jadi editor, 1 jadi viewer (SELECT FOR UPDATE) |
| Snapshot create + restore | `service_snapshot_test.go` | Create, restore, verify state |
| Published view filter | `repository_published_test.go` | Hanya `workflow_status='approved'` muncul |
| Schema permission enforcement | `migrations_role_test.go` (integration) | Role `sp3_collab_writer` boleh INSERT, gagal UPDATE/DELETE op log + gagal write metadata |
| Yjs codec materialize | `yjs_codec_test.go` | Round-trip: known Yjs insert → materialize → expected JSON |

### Hocuspocus (vitest)

- `auth.test.ts` — mock fetch Go: 200 → authenticated; 403 → reject; 409 → reject reason `editor-quota-full`
- `persistence.test.ts` — mock pg pool: `onChange` insert call params; `onLoadDocument` apply cache + replay

### E2E (Playwright, `web/e2e/`)

| File | Skenario |
|---|---|
| `collab-realtime.spec.ts` | 2 context drafter ketik bareng → sync < 500ms; cursor B terlihat di A |
| `collab-editor-quota.spec.ts` | 6 context, user 1-5 editor, user 6 viewer dengan banner. User 1 disconnect → 6 bisa naik ke editor. |
| `collab-viewer-roles.spec.ts` | Reviewer buka → langsung viewer, lihat ketikan real-time |
| `collab-published-view.spec.ts` | User biasa buka → empty state, **tidak ada** WS connection (verify via `page.on('websocket')`) |
| `collab-snapshot.spec.ts` | Save snapshot dengan label → refresh → muncul di history → restore → konten kembali |
| `collab-permission-deny.spec.ts` | Non-member coba WS → ditolak, toast muncul |
| `collab-disconnect-recovery.spec.ts` | Container `collab` di-stop → FE "Reconnecting" → restart → reconnect, edits ter-sync |

### Test fixtures

`cmd/seed-e2e` provide: workspace dengan 6 drafter + 1 reviewer + 1 approver + 1 user-biasa; 1 dokumen `test-doc` kosong.

### CI integration

Tambah service `collab` ke `.github/workflows/*` (build & boot sebelum E2E). `make test-e2e`: `docker compose up -d postgres collab` → run Go server → run Playwright.

### Performance (manual, sprint demo)

Tidak diotomasi. Manual: 5 drafter aktif 5 menit, verifikasi op log size wajar (~50KB/menit/editor typing aktif), state cache refresh tidak lag.

## Section 9 — Out of Scope

| Item | Kapan | Alasan |
|---|---|---|
| Workflow approval engine (transition state) | Plan 3 | Sudah terpisah; status tetap `draft` di sprint ini |
| Inline comments / threads (F2/F7) | Plan 3 | Model + Yjs ext berbeda |
| Acknowledgement "sudah dibaca" (F5) | Plan 3 | Tergantung approval ada |
| Auto-numbering (F8/R7) | Plan 3 (di publish) | Field sudah ada, NULL |
| Email notification due-date (R2) | Plan 4 | Channel notif belum diputuskan |
| Analytics dashboard (F6/F16/R5) | Plan 4 | Butuh agregasi terpisah |
| OCR pipeline (R4/M2) | Plan 4 | Tidak relevan; dokumen diketik langsung |
| OJK audit UI / export | TBD setelah spec compliance jelas | Infra siap; UI dibangun saat regulator clear |
| Retention/pruning op log | Future ops | Diputuskan setelah growth nyata |
| Auto-snapshot periodik | Future | Enum `kind='auto'` sudah ada |
| Horizontal scale Hocuspocus | Future ops | Single container cukup untuk demo + early prod |
| Reverse proxy production config | Deploy berikutnya | Dev pakai Vite proxy |
| Migrasi data dari deployment dengan data real | N/A | Wipe & start clean |

### Risiko diketahui & mitigasi

| Risiko | Mitigasi sprint ini | Future |
|---|---|---|
| Op log size growth tidak terkontrol | `byte_len` accounting + state cache refresh | Retention policy + cold-storage archive |
| Single Hocuspocus = SPOF | `restart: unless-stopped` + heartbeat reconciliation | Multi-instance + Redis pubsub bila >100 doc aktif concurrent |
| `wazero + ywasm` belum widely battle-tested | Hanya dipakai di Go-side materialize, bukan critical WS path | Pantau y-crdt; fallback ke Hocuspocus HTTP materialize endpoint |
| Yjs binary update tidak human-readable | Snapshot `content_json` readable; op log untuk forensic | Audit UI yang convert op log range → diff readable (Plan 3 / OJK freeze) |
| Cookie expire mid-session tidak terdeteksi | FE prompt re-login di next REST 401 | Periodic re-verify tiap N menit (kalau OJK spec memintanya) |
