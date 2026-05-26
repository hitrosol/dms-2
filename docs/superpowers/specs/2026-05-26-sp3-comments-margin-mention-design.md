# SP3 — Comments redesign (Google-Docs style margin) + @mention + email

**Date:** 2026-05-26
**Branch:** `SP3-comments-mention` (from `SP3`)
**Status:** Spec — pending implementation plan

## Background

F7 (inline comments) saat ini menampilkan thread daftar di panel kanan layar — semua komentar muncul di satu list scrollable terlepas dari posisi anchor di dokumen. Pada dokumen panjang, untuk melihat komentar yang relevan dengan baris yang sedang dibaca, user harus scroll panel terpisah dari posisi dokumen. UX ini menyulitkan saat dokumen sudah substansial.

Selain itu, belum ada fasilitas memanggil rekan kerja (@mention) di dalam komentar maupun di body dokumen, sehingga koordinasi review/penyusunan harus dilakukan via channel eksternal.

## Goals

1. Komentar muncul di margin kanan dokumen, sejajar dengan baris yang dikomentari (Google-Docs style).
2. Sidebar opsional menampilkan keseluruhan komentar (open + resolved) dengan filter status dan filter "Untuk saya".
3. Mention user (workspace member) di body dokumen dan di body komentar.
4. Notifikasi email otomatis ke user yang di-mention.
5. Email infrastructure yang reusable (F15 workflow email akan reuse).

## Non-goals

- In-app badge counter di sidebar app/document list (defer ke iterasi berikutnya).
- F15 workflow email templates (terpisah, akan reuse outbox + worker).
- Email user preference UI (mute per-doc, digest, dll) — defer.
- Mention user di luar workspace.
- Optimisasi "skip email kalau user sedang aktif di doc" — defer.

## Feature decisions

| Decision | Outcome |
|---|---|
| Layout komentar default | Margin kanan, card per komentar (collapsed), absolutely positioned sejajar anchor |
| Saat sidebar dibuka | Margin card hilang (cegah duplikasi). Sidebar berisi keseluruhan list |
| Comment resolved | Tidak muncul di margin. Visual baris di dokumen **tetap sama dengan baris biasa** — tidak ada marker resolved sama sekali |
| Sidebar filter status | Dropdown `Semua / Open / Resolved` (default `Open`) |
| Sidebar filter "Untuk saya" | Pill toggle terpisah dari dropdown. Counter `Untuk saya (M)` di label |
| Definisi "Untuk saya" | Komentar di mana current user di-mention (mention-only) |
| Orphan comment (anchor dihapus) | Tidak muncul di margin. Muncul di sidebar di section khusus **"Original Content Deleted"** |
| Klik card / item sidebar | Scroll editor ke anchor + highlight teks sementara (2 detik) |
| Active card state | Expand inline (full thread + reply composer) di margin atau di sidebar. Hanya 1 active at a time |
| @mention scope | Workspace members saja |
| @mention placement | Body dokumen + body komentar (extension TipTap yang sama) |
| Side-effect mention | Filter "Untuk saya" + email otomatis |
| Email coalescing | Dalam window 60 detik, mention ke recipient yang sama digabung jadi 1 email summary |
| Body komentar | Migrasi dari `TEXT` ke `JSONB` (ProseMirror JSON) supaya bisa menampung mention chip |

## Architecture — backend

### Tabel baru

```sql
CREATE TABLE sp3_mention (
  id              BIGSERIAL PRIMARY KEY,
  document_id     BIGINT NOT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  source_type     TEXT NOT NULL CHECK (source_type IN ('comment','document')),
  source_id       BIGINT NOT NULL,
  mentioned_user  BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  mentioned_by    BIGINT REFERENCES users(id),  -- NULL diizinkan untuk source_type='document' jika sidecar tidak tahu pasti siapa yang baru menambah chip (collaborative edit)
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  revoked_at      TIMESTAMPTZ,
  seen_at         TIMESTAMPTZ,
  email_queued_at TIMESTAMPTZ,
  UNIQUE (source_type, source_id, mentioned_user)
);
CREATE INDEX ix_sp3_mention_user_doc ON sp3_mention (mentioned_user, document_id) WHERE revoked_at IS NULL;
CREATE INDEX ix_sp3_mention_doc      ON sp3_mention (document_id) WHERE revoked_at IS NULL;

CREATE TABLE sp3_email_outbox (
  id          BIGSERIAL PRIMARY KEY,
  to_user_id  BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  subject     TEXT NOT NULL,
  body_text   TEXT NOT NULL,
  body_html   TEXT,                   -- v1 boleh NULL (plain-only). Disediakan untuk template html nanti.
  payload     JSONB NOT NULL,        -- raw template params untuk debug
  kind        TEXT NOT NULL,          -- 'mention' (v1); 'workflow_*' nanti untuk F15
  coalesce_key TEXT,                  -- e.g. 'mention:user_id:doc_id' untuk dedup
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  sent_at     TIMESTAMPTZ,
  attempts    INT NOT NULL DEFAULT 0,
  last_error  TEXT
);
CREATE INDEX ix_outbox_pending      ON sp3_email_outbox (created_at) WHERE sent_at IS NULL AND attempts < 5;
CREATE INDEX ix_outbox_coalesce     ON sp3_email_outbox (coalesce_key, created_at) WHERE sent_at IS NULL;
```

### Perubahan tabel existing

`sp3_comment`:
- `body TEXT` → `body_json JSONB NOT NULL`. Migration backfill: setiap row TEXT lama dibungkus jadi
  ```json
  {"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"<old text>"}]}]}
  ```
- API GET respons selalu memberi `body_json` (JSONB) + `body_text` (server-rendered plain) untuk backwards compatibility dengan client lama yang belum di-deploy.

### Mention extraction

**Comment** — saat `createComment` / `updateComment`:
1. Parse `body_json`, traverse mencari node `type: "mention"` dengan attr `user_id`.
2. Diff dengan mention set sebelumnya (untuk update): yang baru → insert + enqueue email; yang hilang → set `revoked_at`.
3. Validasi: `user_id` harus member workspace. Tidak valid → reject 400.
4. Skip outbox kalau `mentioned_user == mentioned_by` (mention diri sendiri).

**Document body** — sidecar Hocuspocus debouncing:
1. Pakai timer **terpisah** dari auto-snapshot supaya mention propagation tidak digabung dengan snapshot. Window dedikasi `MENTION_DEBOUNCE_MS` (default `15000` = 15 detik) — jauh lebih cepat dari auto-snapshot karena email mention butuh latency rendah.
2. Tambah scanner di sidecar `onChange`: ekstrak set `user_id` dari mention node di `editor.getJSON()`, simpan di state in-memory per-document.
3. Saat timer fire: POST ke Go internal endpoint `POST /internal/sp3/document/{id}/mentions` body `{ user_ids: [...], last_editor_user_id: <int|null> }` (protected dengan `COLLAB_INTERNAL_TOKEN`, mirror pattern endpoint snapshot). `last_editor_user_id` diambil dari awareness state user yang terakhir mengirim update.
4. Go diff dengan `sp3_mention` rows untuk doc ini source_type='document' → insert baru + revoke yang hilang. `mentioned_by` di-set dari `last_editor_user_id` (boleh NULL).
5. `source_id` untuk document mention = `document_id` itu sendiri (1 doc cuma punya 1 set "active document mentions"; UNIQUE constraint mencegah duplikasi).

### Email worker

- Goroutine di `cmd/server` boot. Loop tiap 5 detik.
- Claim batch (SQL `FOR UPDATE SKIP LOCKED LIMIT 10`):
  ```sql
  SELECT id FROM sp3_email_outbox
   WHERE sent_at IS NULL AND attempts < 5
     AND created_at < now() - interval '60 seconds'  -- give coalescing window
   ORDER BY created_at LIMIT 10
   FOR UPDATE SKIP LOCKED
  ```
- Kirim via `net/smtp` (TLS bila `SMTP_TLS=true`).
- Sukses → `sent_at = now()`. Gagal → `attempts++, last_error = err`. Backoff: simple — tidak ada delay khusus, polling 5s mencukupi.
- **Dev noop**: kalau `SMTP_HOST` kosong → log "[email-noop] to=… subject=…", set `sent_at = now()`, `last_error = 'dev-noop'`.

### Email coalescing

Saat insert mention email:
- `coalesce_key = fmt.Sprintf("mention:%d:%d", mentioned_user, document_id)`
- Cari outbox row dengan `coalesce_key` sama dan `sent_at IS NULL AND created_at > now() - interval '60s'`:
  - Kalau ada → UPDATE `payload` (append mention info), update `subject` ke "X mentions in [Doc Title]"
  - Tidak ada → INSERT baru
- Worker baru kirim setelah row `created_at < now() - 60s` (window habis) — memberi ruang akumulasi.

### Konfigurasi SMTP (env)

| Env | Default | Keterangan |
|---|---|---|
| `SMTP_HOST` | (kosong) | Kosong = dev noop mode |
| `SMTP_PORT` | `587` | |
| `SMTP_USER` | (kosong) | |
| `SMTP_PASSWORD` | (kosong) | |
| `SMTP_FROM` | `noreply@dms.local` | Header From |
| `SMTP_TLS` | `true` | STARTTLS |
| `EMAIL_WORKER_INTERVAL_SEC` | `5` | Polling worker |
| `EMAIL_COALESCE_WINDOW_SEC` | `60` | Window kumpulkan mention sebelum kirim |
| `MENTION_DEBOUNCE_MS` | `15000` | Sidecar debounce sebelum POST mention diff (env diteruskan ke service `collab`) |

### API baru

| Method | Path | Body / Query | Response |
|---|---|---|---|
| GET | `/api/sp3/workspace/{wsId}/mentionable` | `?q=<prefix>` | `[{id, username, full_name}, …]` — member workspace, case-insensitive prefix match, limit 8 |
| GET | `/api/sp3/document/{id}/mentions/me` | `?seen=any\|unseen` | `[{id, comment_id, source_type, mentioned_by_username, snippet, created_at, seen_at}, …]` |
| POST | `/api/sp3/mentions/{id}/seen` | — | `{id, seen_at}` |
| POST | `/internal/sp3/document/{id}/mentions` | `{user_ids: [...]}`  + `Authorization: Bearer $COLLAB_INTERNAL_TOKEN` | `{inserted: int, revoked: int}` |

`POST /api/sp3/document/{id}/comments` dan `PATCH /api/sp3/comments/{id}` memerima/return `body_json` (ProseMirror JSON). Server validasi schema minimal (`type: "doc"`, content node yang dibolehkan: paragraph, text, hardBreak, mention).

## Architecture — frontend

### Layout DocumentPageCollab

Tiga mode tampilan (state lokal `sidebarOpen: boolean`):

```
mode A (default, sidebar tutup)        mode B (sidebar dibuka)
┌──────────────┬──────────┐            ┌──────────────┬──────────┐
│              │ Andi     │            │              │ Sidebar  │
│   Editor     │ Cek…     │            │   Editor     │ filter   │
│              ├──────────┤            │              │ All▼     │
│              │ Sari     │            │              │ For you  │
│              │ Add ref  │            │              │ ─────    │
│              │          │            │              │ Andi…    │
│              │          │            │              │ Sari…    │
│              │          │            │              │ ⚠Deleted │
└──────────────┴──────────┘            └──────────────┴──────────┘
flex-1          w-72                   flex-1          w-80
margin rail                            sidebar replaces rail
```

Margin rail tetap di-render meski tidak ada komentar (mencegah layout shift saat komentar pertama dibuat).

### Komponen baru / dihapus

```
web/src/modules/sp3/documents/comments/
  CommentMark.ts            (existing — no change)
  MentionExtension.ts       (new — TipTap Node, atomic, inclusive:false)
  MentionSuggestion.tsx     (new — Tippy popup, query workspace/mentionable)
  CommentMarginRail.tsx     (new — column kanan, cards absolutely positioned)
  CommentSidebar.tsx        (new — full list, dropdown + toggle)
  CommentCard.tsx           (new — shared shell, prop variant: 'compact'|'expanded')
  CommentComposer.tsx       (new — mini TipTap, replaces textarea + InlineCommentComposer body)
  useCommentPositions.ts    (new — DOM scan + collision resolver)
  useMentions.ts            (new — query mentions/me + mark seen)
  types.ts                  (extend dengan MentionNode + JsonBody)

  CommentsPanel.tsx         (DELETED — digantikan rail + sidebar)
  InlineCommentComposer.tsx (REFACTOR — shell tetap, isi tubuh diganti CommentComposer)
```

### Positioning rail (algoritma)

`useCommentPositions(editor, anchorIds): Map<anchorId, topPx>`:

1. Scan DOM: `editor.view.dom.querySelectorAll('span[data-comment-id]')`.
2. Untuk tiap mark: hitung `top = el.getBoundingClientRect().top - railEl.getBoundingClientRect().top`.
3. Recompute trigger: editor `onUpdate`, `ResizeObserver` di editor card, font ready event, scroll (passive listener di scroll container terdekat).
4. Debounce 50ms.
5. Collision resolver pass:
   ```ts
   sorted = anchors.sortBy(top);
   for (let i = 1; i < sorted.length; i++) {
     const prev = sorted[i-1];
     if (sorted[i].top < prev.top + prev.height + 8) {
       sorted[i].top = prev.top + prev.height + 8;
     }
   }
   ```
6. Card width fixed (272px), height auto.

Comment yang anchor-nya orphan (mark hilang dari DOM) tidak masuk Map → tidak di-render di rail (sesuai keputusan: hanya di sidebar).

### Card state

- **Collapsed** (default rail/sidebar): nama + 1-line preview body + counter reply
- **Expanded**: full thread, reply composer inline, reaction picker, action menu (edit/delete/resolve)
- Hanya 1 card expanded at a time. State `activeCommentId` di parent. Klik di luar → collapse.
- Klik card mana saja → `editor.commands.setTextSelection(anchorPos)` + `scrollIntoView()` + highlight kelas CSS `.sp3-comment-flash` selama 2 detik (animasi pulse).

### Sidebar

- Header: judul + count + tombol close
- Toolbar:
  - `<select>` status: Semua / Open / Resolved (default Open)
  - Pill toggle: `Untuk saya (M)` — disabled saat `M=0`
- Body:
  1. Threads sesuai filter (Open default), urut by `created_at DESC`
  2. Section **"Original Content Deleted"** (kalau ada comments dengan `anchor_id != null && !isAnchorAlive(anchor_id)`)
     - Collapsible, default expanded
     - Pakai `<details>`
- Klik item → scroll editor ke anchor + highlight; sidebar tetap terbuka

### Composer mini TipTap

Extensions: `Document`, `Paragraph`, `Text`, `HardBreak`, `Mention`, `Placeholder`. **Tidak** ada heading, list, image, dll — komentar tetap simple.

Shortcuts:
- `Cmd/Ctrl+Enter` → submit
- `Esc` → cancel (edit) / blur (reply)
- `Enter` → newline (HardBreak)
- `@` → trigger suggestion popup

### Mention extension

```ts
// web/src/modules/sp3/documents/comments/MentionExtension.ts
export const SP3Mention = Mention.configure({
  HTMLAttributes: { class: 'sp3-mention' },
  suggestion: {
    char: '@',
    items: async ({ query }) => {
      const wsId = getCurrentWorkspaceId();   // from route / context
      const res = await fetch(`/api/sp3/workspace/${wsId}/mentionable?q=${encodeURIComponent(query)}`);
      return res.json();
    },
    render: () => MentionSuggestionRenderer(),  // Tippy popup with arrow keys nav
  },
});
```

Render: `<span class="sp3-mention" data-mention-user-id="123">@username</span>`. Atomic, `inclusive: false`, `selectable: true`.

Re-pakai persis sama di document editor (registered di `EditorChromeCollab` extensions list) dan di comment composer.

### "Untuk saya" filter (client)

- `useMentions({ docId })` → `{ mentionsByCommentId: Set<commentId>, unseenCount }`
- Toggle `Untuk saya` on → `filter(c => mentionsByCommentId.has(c.id))`
- Card yang lolos filter on, setelah dibuka (`activeCommentId === c.id`) selama 500ms → POST `mentions/{id}/seen` untuk semua mention user di comment tsb

### Awareness sync

Tambah field Yjs awareness: `mentionsTouch: number` (mirror `commentsTouch`). Setelah POST/PATCH/DELETE mention atau comment yang mengandung mention, set field ini supaya peer invalidate query mentions/me.

## Edge cases

| Kasus | Perilaku |
|---|---|
| User di-mention lalu dikeluarkan dari workspace | Mention row tetap (audit). Suggestion popup tidak menampilkan user. "Untuk saya" filter user tsb tetap berfungsi jika dia masih punya akses doc; kalau tidak, dia tidak bisa GET mention sama sekali. |
| Mention diri sendiri | Diizinkan. Skip enqueue email (`mentioned_user == mentioned_by`). |
| Mention duplikat dalam satu body | UNIQUE constraint → 1 row. 1 email saja. |
| Edit comment menghapus mention | Mention row di-set `revoked_at = now()`. Tidak masuk "Untuk saya" lagi. |
| Mention di komentar yang akhirnya dihapus | Semua mention row terkait di-revoke. |
| Anchor hilang + comment masih ada reply | Tetap di section "Original Content Deleted", semua reply visible. |
| SMTP belum dikonfigurasi (dev) | Worker log "[email-noop]" tanpa kirim. Row di-mark `sent_at = now(), last_error = 'dev-noop'`. |
| Email gagal kirim (transient) | Retry sampai `attempts = 5`, lalu stop. Log error. |
| Cluster banyak comment di baris berdekatan | Collision resolver push down. Rail scroll bareng editor (tidak sticky). |
| Mention burst (5 mention dalam 60 detik) | Coalescing → 1 email summary. |
| User aktif viewing doc saat di-mention | v1: email tetap dikirim. Optimisasi defer. |
| Workspace member baru ditambahkan | Suggestion popup refetch otomatis tiap query (no cache, atau cache 30s). |

## Testing strategy

### Unit (Go)

- `internal/modules/sp3/comment/mention.Extract(jsonb) []UserID` — parse JSON, ekstrak unique user_ids; handle nested content, ignore non-mention nodes
- `internal/modules/sp3/email.Coalesce(recipient, kind, payload, window) → (mergedID, isNew bool)`
- `internal/modules/sp3/email.Worker.processBatch` — stub SMTP, verify success/retry path

### Unit (TS)

- `useCommentPositions` — collision resolver: feed array of {id, top, height}, expect non-overlapping output, deterministic order
- `MentionExtension` — parse from HTML, render to HTML, attribute persistence

### Integration (Go, `+build integration`)

- Create comment with 2 mentions → 2 rows di `sp3_mention`, 2 (or 1 coalesced) row di `sp3_email_outbox`
- Update comment remove 1 mention → 1 row `revoked_at` filled
- Delete comment → all mentions revoked
- Document body mention via `/internal/.../mentions` → mention row source_type='document'
- Email worker: dengan `SMTP_HOST` set ke fake server, verify outbox row marked sent + correct subject/body
- Coalescing: 3 mention ke user yang sama dalam 60s → 1 outbox row dengan payload accumulated

### E2E (Playwright)

- `comments-margin.spec.ts` — drafter login → buat comment via selection → margin card muncul; resolve → card hilang dari margin tapi muncul di sidebar filter Resolved
- `mention-comment.spec.ts` — drafter login → di composer ketik `@reviewer` → pilih dari popup → submit → reviewer login → `Untuk saya (1)` muncul → filter on → hanya comment tsb visible → klik → seen counter turun
- `mention-page.spec.ts` — drafter login → di document body ketik `@reviewer` → pilih → reload → chip masih ada → mention row tersimpan di DB

## Migrations

```
internal/modules/sp3/db/migrations/
  0008_comment_body_jsonb.up.sql        -- ALTER TABLE sp3_comment ADD body_json JSONB, backfill, drop body, rename
  0008_comment_body_jsonb.down.sql
  0009_mention_outbox.up.sql            -- create sp3_mention + sp3_email_outbox + indexes
  0009_mention_outbox.down.sql
```

## Rollout — urutan commit di branch `SP3-comments-mention`

1. Migration `0008` + `0009` (skema)
2. Email worker minimal + dev noop mode + outbox API (no consumer yet)
3. Mention API endpoints (`workspace/mentionable`, `document/{id}/mentions/me`, `mentions/{id}/seen`)
4. Comment body → JSONB API (server validation, backward-compat)
5. Server-side mention extraction di comment handler + outbox enqueue + email coalescing
6. Frontend `MentionExtension` + `MentionSuggestion` popup
7. `CommentComposer` mini TipTap (replace textarea di `InlineCommentComposer` + reply box)
8. Mention di document editor (register `MentionExtension` di `EditorChromeCollab`)
9. Sidecar emit mention event ke Go internal endpoint
10. `CommentMarginRail` + `useCommentPositions`
11. `CommentSidebar` (dropdown filter + Untuk saya toggle)
12. Hapus `CommentsPanel`, wire `DocumentPageCollab` ke layout baru
13. E2E specs (3 file)
14. README update (mention + email config sections)

Selesai → fast-forward merge ke `SP3`.

## Open questions

Tidak ada saat penulisan. Catatan untuk reviewer:
- Konfirmasi sekali lagi bahwa **filter default sidebar = Open** (bukan All) sesuai pola Gmail/GitHub inbox. Bisa di-flip saat implementasi tanpa pengaruh design.
- `MENTION_DEBOUNCE_MS = 15s` adalah trade-off latency vs. churn. Kalau user mengetik mention lalu langsung undo, dalam 15 detik tidak ada email keluar. Bisa diturunkan ke 5s atau dinaikkan ke 30s tanpa pengaruh arsitektur.
