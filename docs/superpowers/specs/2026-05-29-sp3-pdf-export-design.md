# SP3 — Export Document to PDF (design)

Date: 2026-05-29
Branch: `SP3-export-pdf`

## Goal

Let users export any SP3 document to a real, downloadable PDF. The export
covers the document at any workflow status, stamped with a diagonal status
watermark (e.g. `DRAFT`, `APPROVED`). Both the live working document and any
published snapshot can be exported.

## Decisions (from brainstorming)

- **Versions:** any status is exportable. Watermark shows the workflow status.
- **Mechanism:** server-side, via the existing Node collab sidecar using
  puppeteer (headless Chromium). Produces a true `.pdf` served from a Go
  endpoint. Accepted trade-off: Chromium added to the sidecar image (~300MB).
- **Entry points:** a button on the live document header **and** an "Export PDF"
  item on each entry in `SnapshotMenu` (per published version).
- **Page furniture:** document title, document number (F11), page numbers,
  export date + exporter name.

## Architecture & data flow

Three layers, each with one clear responsibility:

1. **Sidecar (Node) — pure JSON→PDF renderer.** New endpoint
   `POST /internal/render-pdf`. Input: `{ content_json, meta }` where
   `content_json` is TipTap/ProseMirror JSON and `meta` carries title, document
   number, status, exporter name, export date, asset base URL. Process:
   `generateHTML(content_json, printExtensions)` → wrap in a print HTML template
   (print CSS + watermark overlay) → puppeteer `page.pdf()` with
   `headerTemplate`/`footerTemplate` → return `application/pdf` bytes. Auth via
   the existing `X-Internal-Token` header. The sidecar does **not** touch the DB.

2. **Go backend — content + metadata + auth + audit.** Two endpoints:
   - `GET /sp3/document/{id}/export.pdf` — export the live document. Go
     materializes content via the existing `yjs_codec` materialize path, gathers
     meta (title, document number, current workflow status), POSTs to the
     sidecar, streams the PDF back as a download.
   - `GET /sp3/document/{id}/snapshot/{sid}/export.pdf` — export a published
     version. Uses `snapshot.content_json` directly (no materialize needed);
     watermark = the snapshot's `workflow_status`.

   Permission reuses the existing view tier (`svc.Get` → `ErrForbidden`), so any
   user who can open the document (incl. `biasa` users for published versions)
   can export.

3. **React — entry points.** A "Export PDF" button in the document header and an
   "Export PDF" item per entry in `SnapshotMenu`. Both simply open the endpoint
   URL; the browser handles the download. Show a toast on error.

Rationale: live materialize already exists in Go; snapshots already store
`content_json`; the sidecar stays a focused, stateless JSON→PDF function. No new
service — only one new endpoint on the already-running sidecar.

## Rendering, watermark & complex nodes

**Watermark:** diagonal centered text on every page (CSS `position: fixed` +
`transform: rotate(-45deg)`, semi-transparent), text = workflow status uppercased
(`DRAFT` / `IN REVIEW` / `PENDING APPROVAL` / `APPROVED` / `ARCHIVED`). Approved =
green tint; all other statuses = grey/red tint.

**Header/footer** via puppeteer native `headerTemplate` / `footerTemplate`:
- Header: document title + document number (F11; `—` if not yet allocated).
- Footer: export date + exporter name (left), `Halaman X dari Y` (right).

**Complex nodes** — sidecar renders TipTap JSON via `generateHTML` with a
print-specific extension set:
- **Images & SVG-cached diagrams (Mermaid, Drawio)** → `<img>` pointing at the
  already-served asset, loaded by puppeteer via an absolute URL (sidecar is given
  the server base URL).
- **Excalidraw** → render its cached SVG/PNG as `<img>` if present; if no cached
  raster exists, this needs extra work — to be verified during planning.
- **PDF embed (iframe)** → cannot be embedded into the generated PDF; rendered as
  a labeled placeholder box ("Lampiran PDF: <filename>"). Merging external PDFs
  is out of scope (YAGNI).
- **Tables, column layouts, lists, headings, images** → plain print CSS, high
  fidelity.

**Page breaks:** `break-inside: avoid` for tables/diagrams/images so they are not
split across pages.

**Assets:** diagram/image assets are served by the Go server; the sidecar needs
the server base URL (env var, mirroring existing `COLLAB_*` config). Exact asset
path conventions to be confirmed during planning.

## Error handling

- Sidecar down / timeout → Go returns `502` + a clear message; UI shows a toast
  ("Gagal membuat PDF, coba lagi").
- Empty document → still produces a PDF (header/footer/watermark only).
- Puppeteer has a render timeout (~30s); an asset image that fails to load is
  skipped rather than failing the whole PDF.
- Download filename: `{title-slug}_{status}_{date}.pdf`.

## Audit (F14)

Each export writes one `sp3_audit_log` row (action e.g. `document.export_pdf`)
recording document id, snapshot id (if any), exporter, and timestamp —
consistent with the existing instrumented actions.

## Testing

- **Sidecar unit:** `POST /internal/render-pdf` with a sample TipTap JSON →
  assert output is a valid PDF (starts with `%PDF` magic bytes).
- **Go integration:** both endpoints — auth/forbidden, `Content-Type:
  application/pdf`, and an audit row is written. Sidecar mocked via httptest for
  pure-Go tests.
- **E2E (Playwright):** one smoke — open a document, click Export PDF, assert
  response 200 + `application/pdf`.

## New dependencies

- `puppeteer` in the sidecar `package.json`.
- Chromium in the sidecar Docker image (image grows ~300MB).

## Out of scope (YAGNI)

- Merging embedded/attached PDFs into the exported PDF.
- Server-side scheduled/batch export.
- Custom per-user page layouts or templates for the PDF.
