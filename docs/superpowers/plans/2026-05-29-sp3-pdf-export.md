# SP3 Export Document to PDF — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add downloadable PDF export for any SP3 document (live working copy and any published snapshot), stamped with a diagonal workflow-status watermark and document metadata in header/footer.

**Architecture:** A new stateless sidecar endpoint `POST /internal/render-pdf` turns TipTap JSON + metadata into a PDF via puppeteer (headless Chromium). Go materializes the content (live via the existing Yjs codec, snapshots via stored `content_json`), inlines image assets as data URIs, calls the sidecar, streams the PDF to the browser, and writes an audit row. React adds an Export button in the document header and a per-version item in the snapshot menu.

**Tech Stack:** Go (chi), Node/TypeScript sidecar (Hocuspocus, puppeteer, mermaid), React + TanStack Query, vitest, Go integration tests, Playwright.

---

## Design references (read before starting)

- Spec: `docs/superpowers/specs/2026-05-29-sp3-pdf-export-design.md`
- Sidecar internal HTTP pattern: `collab/src/materialize.ts` (token check, `readBody`, routing).
- Sidecar env: `collab/src/env.ts`.
- TipTap node/mark schema to mirror: `web/src/modules/sp3/documents/editor/extensions.ts`.
- Diagram attrs (`kind`, `source`, `preview`, `width`, `align`): `web/src/modules/sp3/documents/editor/diagram/DiagramNode.ts`. Only **drawio** populates `preview` (a `data:image/...` URL); mermaid/excalidraw `preview` is empty.
- PDF embed attrs (`src`, `originalName`, `caption`, `height`): `web/src/modules/sp3/documents/editor/pdf/PDFNode.ts`.
- Image upload dir + serve URL (`SP3_UPLOAD_DIR` or `./data/sp3-uploads`, URL `/api/v1/sp3/image/{filename}`): `internal/modules/sp3/image/handler.go`.
- Go codec (BaseURL, Token, `Materialize`): `internal/modules/sp3/document/yjs_codec.go`.
- Service permission helpers (`requireRoles`, `readRoles`, `emitAudit`, `AuditEntry`, `EffectiveViewerKind`), content materialize (`LoadStateWithReplay` + `codec.Materialize`), snapshot access (`GetSnapshot`): `internal/modules/sp3/document/service.go`.
- Document/Snapshot models (`Title`, `Status`, `DocumentNumber *string`, `WorkspaceID`; `Snapshot.ContentJSON`, `Snapshot.WorkflowStatus`, `Snapshot.DocumentID`): `internal/modules/sp3/document/model.go`.
- Route registration: `internal/modules/sp3/module.go` (`docHandler.MountDocumentRoutes` at the `/document/{id}` group, ~line 424).
- Header buttons: `web/src/modules/sp3/documents/DocumentPageCollab.tsx` (~line 294-338).
- Snapshot menu: `web/src/modules/sp3/documents/editor/SnapshotMenu.tsx`.
- API client convention (`credentials: 'same-origin'`, cookie session): `web/src/api/sp3-document.ts`, `web/src/api/sp3-pdf.ts`.

**Watermark status → label/color mapping (used in several tasks, keep identical):**

| workflow_status | label | color (rgba) |
|---|---|---|
| `draft` | DRAFT | `rgba(120,120,120,0.18)` |
| `in_review` | IN REVIEW | `rgba(245,158,11,0.18)` |
| `pending_approval` | PENDING APPROVAL | `rgba(239,68,68,0.16)` |
| `approved` | APPROVED | `rgba(34,197,94,0.18)` |
| `archived` | ARCHIVED | `rgba(120,120,120,0.18)` |
| (anything else) | uppercased status, `_`→space | `rgba(120,120,120,0.18)` |

---

## File structure

**Sidecar (Node):**
- Create `collab/src/exportHtml.ts` — pure TipTap-JSON → HTML body string serializer.
- Create `collab/src/renderPdf.ts` — print HTML template (CSS + watermark + header/footer) + puppeteer driver (`renderPdf(contentJson, meta) → Buffer`).
- Modify `collab/src/materialize.ts` — route `POST /internal/render-pdf`.
- Create `collab/src/exportHtml.test.ts` and `collab/src/renderPdf.test.ts` (vitest).
- Modify `collab/package.json`, `collab/Dockerfile` — puppeteer + mermaid + Chromium.

**Go:**
- Modify `internal/modules/sp3/document/yjs_codec.go` — add `RenderPDF(...)`.
- Create `internal/modules/sp3/document/pdfassets.go` — inline image `src` → data URI.
- Create `internal/modules/sp3/document/pdfassets_test.go`.
- Modify `internal/modules/sp3/document/repository.go` — add `GetUsername`.
- Modify `internal/modules/sp3/document/service.go` — `ExportPDF` (live) + `ExportSnapshotPDF` + `PDFRenderer` interface field.
- Modify `internal/modules/sp3/document/handler.go` — two handlers + routes.
- Modify `internal/modules/sp3/module.go` — wire codec into service as PDF renderer (already the same `docCodec`).
- Create `internal/modules/sp3/document/export_int_test.go`.

**Web:**
- Modify `web/src/api/sp3-document.ts` — `exportDocumentPdf`, `exportSnapshotPdf` (fetch→blob→download).
- Create `web/src/modules/sp3/documents/ExportPdfButton.tsx`.
- Modify `web/src/modules/sp3/documents/DocumentPageCollab.tsx` — mount button.
- Modify `web/src/modules/sp3/documents/editor/SnapshotMenu.tsx` — per-version export item.
- Create `web/e2e/sp3-export-pdf.spec.ts`.

---

## Task 1: Sidecar dependencies + Chromium image

**Files:**
- Modify: `collab/package.json`
- Modify: `collab/Dockerfile`

- [ ] **Step 1: Add deps to `collab/package.json`**

In the `"dependencies"` object add `puppeteer-core` and `mermaid`; in `"devDependencies"` add `@types/node` already present — add `jsdom` for mermaid in tests is NOT needed (mermaid runs in the puppeteer page). Resulting `dependencies` block:

```json
  "dependencies": {
    "@hocuspocus/server": "^2.13.0",
    "mermaid": "^11.4.0",
    "pg": "^8.11.5",
    "puppeteer-core": "^23.0.0",
    "yjs": "^13.6.15",
    "y-protocols": "^1.0.6",
    "y-prosemirror": "^1.2.5"
  },
```

(We use `puppeteer-core` — Chromium is provided by the OS package in Docker, not downloaded by npm.)

- [ ] **Step 2: Install locally**

Run: `cd collab && npm install`
Expected: `package-lock.json` updated, no errors.

- [ ] **Step 3: Update `collab/Dockerfile` to install Chromium and point puppeteer at it**

Replace the whole file with:

```dockerfile
FROM node:20-alpine AS build
WORKDIR /app
COPY package.json package-lock.json* ./
RUN npm ci
COPY tsconfig.json ./
COPY src ./src
RUN npm run build

FROM node:20-alpine
WORKDIR /app
# Chromium + fonts for puppeteer-core (headless PDF render).
RUN apk add --no-cache chromium nss freetype harfbuzz ca-certificates ttf-freefont
ENV PUPPETEER_EXECUTABLE_PATH=/usr/bin/chromium-browser
COPY --from=build /app/node_modules ./node_modules
COPY --from=build /app/dist ./dist
COPY package.json ./
ENV NODE_ENV=production
EXPOSE 1234 1235
CMD ["node", "dist/server.js"]
```

- [ ] **Step 4: Commit**

```bash
git add collab/package.json collab/package-lock.json collab/Dockerfile
git commit -m "feat(sp3-export-pdf): add puppeteer-core + mermaid + chromium to sidecar"
```

---

## Task 2: Sidecar TipTap JSON → HTML serializer

**Files:**
- Create: `collab/src/exportHtml.ts`
- Test: `collab/src/exportHtml.test.ts`

- [ ] **Step 1: Write the failing test**

```ts
// collab/src/exportHtml.test.ts
import { describe, it, expect } from "vitest";
import { tiptapToHtml } from "./exportHtml.js";

describe("tiptapToHtml", () => {
  it("renders headings, paragraphs and marks", () => {
    const doc = {
      type: "doc",
      content: [
        { type: "heading", attrs: { level: 2 }, content: [{ type: "text", text: "Judul" }] },
        { type: "paragraph", content: [
          { type: "text", text: "tebal", marks: [{ type: "bold" }] },
          { type: "text", text: " biasa" },
        ] },
      ],
    };
    const html = tiptapToHtml(doc);
    expect(html).toContain("<h2>Judul</h2>");
    expect(html).toContain("<strong>tebal</strong>");
    expect(html).toContain(" biasa");
  });

  it("escapes html in text and attributes", () => {
    const doc = { type: "doc", content: [
      { type: "paragraph", content: [{ type: "text", text: "<script>x</script>" }] },
    ] };
    const html = tiptapToHtml(doc);
    expect(html).not.toContain("<script>x");
    expect(html).toContain("&lt;script&gt;");
  });

  it("renders drawio diagram preview as img, mermaid as .mermaid pre, excalidraw placeholder", () => {
    const doc = { type: "doc", content: [
      { type: "diagram", attrs: { kind: "drawio", source: "x", preview: "data:image/svg+xml;base64,AAA", align: "center", width: 300 } },
      { type: "diagram", attrs: { kind: "mermaid", source: "graph TD;A-->B;", preview: "" } },
      { type: "diagram", attrs: { kind: "excalidraw", source: "{}", preview: "" } },
    ] };
    const html = tiptapToHtml(doc);
    expect(html).toContain('<img src="data:image/svg+xml;base64,AAA"');
    expect(html).toContain('class="mermaid"');
    expect(html).toContain("graph TD;A--&gt;B;");
    expect(html).toContain("Diagram Excalidraw");
  });

  it("renders pdfEmbed as a labeled placeholder, not an iframe", () => {
    const doc = { type: "doc", content: [
      { type: "pdfEmbed", attrs: { src: "abc.pdf", originalName: "Lampiran.pdf", caption: "" } },
    ] };
    const html = tiptapToHtml(doc);
    expect(html).not.toContain("<iframe");
    expect(html).toContain("Lampiran PDF");
    expect(html).toContain("Lampiran.pdf");
  });

  it("renders tables and task lists", () => {
    const doc = { type: "doc", content: [
      { type: "table", content: [
        { type: "tableRow", content: [
          { type: "tableHeader", content: [{ type: "paragraph", content: [{ type: "text", text: "H" }] }] },
          { type: "tableCell", content: [{ type: "paragraph", content: [{ type: "text", text: "C" }] }] },
        ] },
      ] },
      { type: "taskList", content: [
        { type: "taskItem", attrs: { checked: true }, content: [{ type: "paragraph", content: [{ type: "text", text: "done" }] }] },
      ] },
    ] };
    const html = tiptapToHtml(doc);
    expect(html).toContain("<table>");
    expect(html).toContain("<th>");
    expect(html).toContain("<td>");
    expect(html).toContain('data-checked="true"');
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd collab && npx vitest run src/exportHtml.test.ts`
Expected: FAIL — `Cannot find module './exportHtml.js'`.

- [ ] **Step 3: Implement `collab/src/exportHtml.ts`**

```ts
// collab/src/exportHtml.ts
// Pure TipTap/ProseMirror-JSON → HTML body string serializer for PDF export.
// Mirrors the editor schema in web/src/modules/sp3/documents/editor/extensions.ts.
// Stateless: no DB, no network. Diagram/image assets must already be embedded
// (drawio preview data URI; images inlined to data URIs by the Go caller).
// Mermaid is emitted as <pre class="mermaid"> and rendered later inside the
// puppeteer page by mermaid.run().

type Node = {
  type?: string;
  attrs?: Record<string, any>;
  content?: Node[];
  marks?: { type: string; attrs?: Record<string, any> }[];
  text?: string;
};

function esc(s: unknown): string {
  return String(s ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

// Only these mark types affect print output; comment/diffNew/etc. are dropped.
function wrapMarks(html: string, marks: Node["marks"]): string {
  if (!marks || marks.length === 0) return html;
  let out = html;
  for (const m of marks) {
    switch (m.type) {
      case "bold": out = `<strong>${out}</strong>`; break;
      case "italic": out = `<em>${out}</em>`; break;
      case "strike": out = `<s>${out}</s>`; break;
      case "code": out = `<code>${out}</code>`; break;
      case "link": {
        const href = esc(m.attrs?.href ?? "#");
        out = `<a href="${href}">${out}</a>`;
        break;
      }
      default: break; // comment, diffNew, mention styling, etc.
    }
  }
  return out;
}

function children(node: Node): string {
  return (node.content ?? []).map(renderNode).join("");
}

function renderDiagram(node: Node): string {
  const attrs = node.attrs ?? {};
  const kind = String(attrs.kind ?? "mermaid");
  const align = ["left", "center", "right"].includes(attrs.align) ? attrs.align : "left";
  const widthStyle = attrs.width ? ` style="max-width:${Number(attrs.width)}px"` : "";
  const wrapOpen = `<div class="diagram diagram-${align}">`;
  if (kind === "drawio" && typeof attrs.preview === "string" && attrs.preview.startsWith("data:")) {
    return `${wrapOpen}<img src="${esc(attrs.preview)}"${widthStyle} alt="diagram"/></div>`;
  }
  if (kind === "excalidraw" && typeof attrs.preview === "string" && attrs.preview.startsWith("data:")) {
    return `${wrapOpen}<img src="${esc(attrs.preview)}"${widthStyle} alt="diagram"/></div>`;
  }
  if (kind === "mermaid") {
    return `${wrapOpen}<pre class="mermaid"${widthStyle}>${esc(attrs.source ?? "")}</pre></div>`;
  }
  // excalidraw without a cached preview — placeholder (iteration point).
  const label = kind === "excalidraw" ? "Diagram Excalidraw" : "Diagram";
  return `${wrapOpen}<div class="placeholder">${esc(label)} — buka di editor untuk melihat</div></div>`;
}

function renderNode(node: Node): string {
  if (!node || typeof node !== "object") return "";
  if (node.type === "text") return wrapMarks(esc(node.text), node.marks);

  switch (node.type) {
    case "doc": return children(node);
    case "paragraph": return `<p>${children(node)}</p>`;
    case "heading": {
      const lvl = Math.min(3, Math.max(1, Number(node.attrs?.level ?? 1)));
      return `<h${lvl}>${children(node)}</h${lvl}>`;
    }
    case "bulletList": return `<ul>${children(node)}</ul>`;
    case "orderedList": return `<ol>${children(node)}</ol>`;
    case "listItem": return `<li>${children(node)}</li>`;
    case "blockquote": return `<blockquote>${children(node)}</blockquote>`;
    case "codeBlock": return `<pre class="code"><code>${children(node)}</code></pre>`;
    case "horizontalRule": return `<hr/>`;
    case "hardBreak": return `<br/>`;
    case "image": {
      const src = esc(node.attrs?.src ?? "");
      const alt = esc(node.attrs?.alt ?? "");
      const w = node.attrs?.width ? ` style="max-width:${Number(node.attrs.width)}px"` : "";
      return `<img src="${src}" alt="${alt}"${w}/>`;
    }
    case "taskList": return `<ul class="task-list">${children(node)}</ul>`;
    case "taskItem": {
      const checked = node.attrs?.checked ? "true" : "false";
      const box = node.attrs?.checked ? "☑" : "☐";
      return `<li class="task-item" data-checked="${checked}"><span class="task-box">${box}</span> ${children(node)}</li>`;
    }
    case "table": return `<table><tbody>${children(node)}</tbody></table>`;
    case "tableRow": return `<tr>${children(node)}</tr>`;
    case "tableHeader": {
      const cs = node.attrs?.colspan ? ` colspan="${Number(node.attrs.colspan)}"` : "";
      const rs = node.attrs?.rowspan ? ` rowspan="${Number(node.attrs.rowspan)}"` : "";
      return `<th${cs}${rs}>${children(node)}</th>`;
    }
    case "tableCell": {
      const cs = node.attrs?.colspan ? ` colspan="${Number(node.attrs.colspan)}"` : "";
      const rs = node.attrs?.rowspan ? ` rowspan="${Number(node.attrs.rowspan)}"` : "";
      return `<td${cs}${rs}>${children(node)}</td>`;
    }
    case "columns": return `<div class="columns">${children(node)}</div>`;
    case "column": return `<div class="column">${children(node)}</div>`;
    case "diagram": return renderDiagram(node);
    case "pdfEmbed": {
      const name = esc(node.attrs?.originalName || node.attrs?.src || "dokumen.pdf");
      const cap = node.attrs?.caption ? `<div class="cap">${esc(node.attrs.caption)}</div>` : "";
      return `<div class="pdf-embed"><strong>Lampiran PDF:</strong> ${name}${cap}</div>`;
    }
    case "mention": {
      const label = node.attrs?.label ?? node.attrs?.id ?? "";
      return `<span class="mention">@${esc(label)}</span>`;
    }
    default:
      // Unknown node — render its children so text is never lost.
      return children(node);
  }
}

export function tiptapToHtml(doc: unknown): string {
  return renderNode((doc ?? {}) as Node);
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd collab && npx vitest run src/exportHtml.test.ts`
Expected: PASS (5 tests).

- [ ] **Step 5: Commit**

```bash
git add collab/src/exportHtml.ts collab/src/exportHtml.test.ts
git commit -m "feat(sp3-export-pdf): tiptap json to html serializer in sidecar"
```

---

## Task 3: Sidecar print template + puppeteer render + endpoint

**Files:**
- Create: `collab/src/renderPdf.ts`
- Modify: `collab/src/materialize.ts`
- Test: `collab/src/renderPdf.test.ts`

- [ ] **Step 1: Write the failing test**

```ts
// collab/src/renderPdf.test.ts
import { describe, it, expect } from "vitest";
import { renderPdf } from "./renderPdf.js";

describe("renderPdf", () => {
  it("produces a valid PDF buffer with a watermark status", async () => {
    const doc = { type: "doc", content: [
      { type: "heading", attrs: { level: 1 }, content: [{ type: "text", text: "Kebijakan Klaim" }] },
      { type: "paragraph", content: [{ type: "text", text: "Isi dokumen." }] },
    ] };
    const buf = await renderPdf(doc, {
      title: "Kebijakan Klaim",
      documentNumber: "POL-001",
      status: "approved",
      exporterName: "Budi",
      exportDate: "2026-05-29",
    });
    expect(Buffer.isBuffer(buf)).toBe(true);
    expect(buf.subarray(0, 5).toString("latin1")).toBe("%PDF-");
    expect(buf.length).toBeGreaterThan(1000);
  }, 60000);
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd collab && npx vitest run src/renderPdf.test.ts`
Expected: FAIL — `Cannot find module './renderPdf.js'`.

> Note: this test launches Chromium via `puppeteer-core`. On the dev machine it resolves the browser from `PUPPETEER_EXECUTABLE_PATH` if set, else from a locally-installed Chrome. If neither exists locally, this test is expected to pass only in the Docker image; document that and rely on the endpoint smoke (Task 3 Step 6) inside the container. Set `PUPPETEER_EXECUTABLE_PATH` to a local Chrome path to run it on the host.

- [ ] **Step 3: Implement `collab/src/renderPdf.ts`**

```ts
// collab/src/renderPdf.ts
// Stateless TipTap-JSON + metadata -> PDF Buffer using puppeteer-core.
// Mermaid diagrams (emitted as <pre class="mermaid">) are rendered in-page
// via mermaid.run() before page.pdf().
import { createRequire } from "node:module";
import puppeteer from "puppeteer-core";
import { tiptapToHtml } from "./exportHtml.js";

const require = createRequire(import.meta.url);

export interface PdfMeta {
  title: string;
  documentNumber: string; // "" -> render as "—"
  status: string;         // raw workflow_status
  exporterName: string;
  exportDate: string;     // preformatted display string
}

function watermark(status: string): { label: string; color: string } {
  switch (status) {
    case "draft": return { label: "DRAFT", color: "rgba(120,120,120,0.18)" };
    case "in_review": return { label: "IN REVIEW", color: "rgba(245,158,11,0.18)" };
    case "pending_approval": return { label: "PENDING APPROVAL", color: "rgba(239,68,68,0.16)" };
    case "approved": return { label: "APPROVED", color: "rgba(34,197,94,0.18)" };
    case "archived": return { label: "ARCHIVED", color: "rgba(120,120,120,0.18)" };
    default: return { label: (status || "").toUpperCase().replace(/_/g, " ") || "DOKUMEN", color: "rgba(120,120,120,0.18)" };
  }
}

function esc(s: unknown): string {
  return String(s ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

function pageHtml(bodyHtml: string, wm: { label: string; color: string }): string {
  return `<!doctype html><html><head><meta charset="utf-8"/>
<style>
  * { box-sizing: border-box; }
  body { font-family: Helvetica, Arial, sans-serif; font-size: 12px; color: #111; line-height: 1.5; }
  h1 { font-size: 22px; margin: 0 0 8px; } h2 { font-size: 17px; margin: 16px 0 6px; } h3 { font-size: 14px; margin: 12px 0 4px; }
  p { margin: 6px 0; } ul, ol { margin: 6px 0 6px 22px; }
  blockquote { border-left: 3px solid #ccc; margin: 8px 0; padding: 2px 12px; color: #444; }
  pre.code { background: #f4f4f5; padding: 10px; border-radius: 4px; overflow: hidden; white-space: pre-wrap; }
  code { background: #f4f4f5; padding: 1px 4px; border-radius: 3px; }
  hr { border: none; border-top: 1px solid #ddd; margin: 12px 0; }
  img { max-width: 100%; height: auto; }
  table { border-collapse: collapse; width: 100%; margin: 8px 0; break-inside: avoid; }
  th, td { border: 1px solid #cbd5e1; padding: 6px 8px; text-align: left; vertical-align: top; }
  th { background: #f1f5f9; font-weight: 600; }
  ul.task-list { list-style: none; margin-left: 0; padding-left: 0; }
  li.task-item { display: flex; gap: 6px; align-items: baseline; }
  .columns { display: flex; gap: 16px; } .column { flex: 1; }
  .diagram { margin: 10px 0; break-inside: avoid; } .diagram-center { text-align: center; } .diagram-right { text-align: right; }
  .diagram .placeholder, .pdf-embed { border: 1px dashed #cbd5e1; background: #f8fafc; padding: 10px 12px; border-radius: 6px; color: #475569; margin: 8px 0; }
  .pdf-embed .cap { color: #64748b; font-size: 11px; margin-top: 4px; }
  .mention { color: #2563eb; }
  .watermark { position: fixed; top: 45%; left: 0; right: 0; text-align: center;
    transform: rotate(-30deg); transform-origin: center; font-size: 84px; font-weight: 800;
    color: ${wm.color}; letter-spacing: 6px; z-index: 0; pointer-events: none; }
  .content { position: relative; z-index: 1; }
</style></head>
<body>
  <div class="watermark">${esc(wm.label)}</div>
  <div class="content">${bodyHtml}</div>
</body></html>`;
}

export async function renderPdf(contentJson: unknown, meta: PdfMeta): Promise<Buffer> {
  const wm = watermark(meta.status);
  const html = pageHtml(tiptapToHtml(contentJson), wm);

  const browser = await puppeteer.launch({
    headless: true,
    executablePath: process.env.PUPPETEER_EXECUTABLE_PATH || undefined,
    args: ["--no-sandbox", "--disable-setuid-sandbox", "--disable-dev-shm-usage"],
  });
  try {
    const page = await browser.newPage();
    await page.setContent(html, { waitUntil: "networkidle0", timeout: 30000 });

    // Render mermaid diagrams in-page if any exist.
    const hasMermaid = await page.$(".mermaid");
    if (hasMermaid) {
      await page.addScriptTag({ path: require.resolve("mermaid/dist/mermaid.min.js") });
      await page.evaluate(async () => {
        // @ts-ignore — mermaid is attached to window by the UMD bundle.
        window.mermaid.initialize({ startOnLoad: false });
        // @ts-ignore
        await window.mermaid.run({ querySelector: ".mermaid" });
      });
    }

    const docNum = meta.documentNumber && meta.documentNumber.length > 0 ? meta.documentNumber : "—";
    const headerTemplate = `<div style="font-size:8px; width:100%; padding:0 12mm; color:#666; display:flex; justify-content:space-between;">
      <span>${esc(meta.title)}</span><span>${esc(docNum)}</span></div>`;
    const footerTemplate = `<div style="font-size:8px; width:100%; padding:0 12mm; color:#666; display:flex; justify-content:space-between;">
      <span>${esc(meta.exportDate)} · ${esc(meta.exporterName)}</span>
      <span>Halaman <span class="pageNumber"></span> dari <span class="totalPages"></span></span></div>`;

    const pdf = await page.pdf({
      format: "A4",
      printBackground: true,
      displayHeaderFooter: true,
      headerTemplate,
      footerTemplate,
      margin: { top: "22mm", bottom: "20mm", left: "16mm", right: "16mm" },
    });
    return Buffer.from(pdf);
  } finally {
    await browser.close();
  }
}
```

- [ ] **Step 4: Wire the endpoint in `collab/src/materialize.ts`**

Add the import near the top (after the existing imports):

```ts
import { renderPdf, type PdfMeta } from "./renderPdf.js";
```

Add the route inside the `try` block of `startMaterializeServer`, alongside the existing routes:

```ts
      if (req.url === "/internal/render-pdf") return handleRenderPdf(req, res);
```

Add the handler function (next to `handleSeed`):

```ts
// /internal/render-pdf body shape:
//   { content_json: <TipTap doc JSON>, meta: PdfMeta }
// Returns: application/pdf bytes.
async function handleRenderPdf(req: http.IncomingMessage, res: http.ServerResponse) {
  const body = await readBody(req);
  const parsed = JSON.parse(body);
  const meta: PdfMeta = {
    title: String(parsed?.meta?.title ?? ""),
    documentNumber: String(parsed?.meta?.document_number ?? ""),
    status: String(parsed?.meta?.status ?? ""),
    exporterName: String(parsed?.meta?.exporter_name ?? ""),
    exportDate: String(parsed?.meta?.export_date ?? ""),
  };
  const pdf = await renderPdf(parsed?.content_json ?? {}, meta);
  res.setHeader("Content-Type", "application/pdf");
  res.setHeader("Content-Length", String(pdf.length));
  res.end(pdf);
}
```

- [ ] **Step 5: Run tests**

Run: `cd collab && npx vitest run src/exportHtml.test.ts` (always) and `npx vitest run src/renderPdf.test.ts` (only if a Chromium is resolvable locally — otherwise verify in Step 6).
Expected: exportHtml PASS; renderPdf PASS where Chromium is available.

- [ ] **Step 6: Container smoke for the endpoint**

```bash
docker compose build collab && docker compose up -d collab
# from the repo root, with COLLAB_INTERNAL_TOKEN loaded from .env:
curl -s -o /tmp/out.pdf -w "%{http_code} %{content_type}\n" \
  -X POST http://localhost:1235/internal/render-pdf \
  -H "X-Internal-Token: $COLLAB_INTERNAL_TOKEN" -H "Content-Type: application/json" \
  -d '{"content_json":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"hi"}]}]},"meta":{"title":"T","status":"draft","exporter_name":"A","export_date":"2026-05-29"}}'
head -c 5 /tmp/out.pdf
```
Expected: `200 application/pdf` and `%PDF-`.

- [ ] **Step 7: Commit**

```bash
git add collab/src/renderPdf.ts collab/src/renderPdf.test.ts collab/src/materialize.ts
git commit -m "feat(sp3-export-pdf): puppeteer pdf render + /internal/render-pdf endpoint"
```

---

## Task 4: Go codec — RenderPDF call

**Files:**
- Modify: `internal/modules/sp3/document/yjs_codec.go`

- [ ] **Step 1: Add the PDF render method (no separate unit test — covered by the integration test in Task 8 via a mock; this is a thin HTTP wrapper)**

Append to `yjs_codec.go`:

```go
// PDFMeta is the page-furniture metadata passed to the sidecar's
// /internal/render-pdf endpoint. JSON tags use snake_case to match the
// sidecar handler.
type PDFMeta struct {
	Title          string `json:"title"`
	DocumentNumber string `json:"document_number"`
	Status         string `json:"status"`
	ExporterName   string `json:"exporter_name"`
	ExportDate     string `json:"export_date"`
}

type renderPDFRequest struct {
	ContentJSON json.RawMessage `json:"content_json"`
	Meta        PDFMeta         `json:"meta"`
}

// RenderPDF sends already-materialized TipTap JSON plus page metadata to the
// sidecar and returns the raw PDF bytes. PDF rendering (puppeteer) can take
// several seconds, so this uses a longer timeout than the shared codec client.
func (c *HTTPYjsCodec) RenderPDF(ctx context.Context, contentJSON json.RawMessage, meta PDFMeta) ([]byte, error) {
	payload, err := json.Marshal(renderPDFRequest{ContentJSON: contentJSON, Meta: meta})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/internal/render-pdf", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.Token)

	client := c.Client
	if client == nil || client.Timeout < 45*time.Second {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("collab render-pdf: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("collab render-pdf status %d: %s", resp.StatusCode, body)
	}
	return io.ReadAll(resp.Body)
}
```

- [ ] **Step 2: Compile**

Run: `go build ./...`
Expected: builds clean.

- [ ] **Step 3: Commit**

```bash
git add internal/modules/sp3/document/yjs_codec.go
git commit -m "feat(sp3-export-pdf): codec RenderPDF call to sidecar"
```

---

## Task 5: Go image asset inliner

**Files:**
- Create: `internal/modules/sp3/document/pdfassets.go`
- Test: `internal/modules/sp3/document/pdfassets_test.go`

- [ ] **Step 1: Write the failing test**

```go
// internal/modules/sp3/document/pdfassets_test.go
package document

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInlineImageAssets(t *testing.T) {
	dir := t.TempDir()
	// 1x1 transparent PNG.
	png := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89, 0x00, 0x00, 0x00,
		0x0A, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82,
	}
	if err := os.WriteFile(filepath.Join(dir, "pic.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	in := json.RawMessage(`{"type":"doc","content":[
		{"type":"image","attrs":{"src":"/api/v1/sp3/image/pic.png","alt":"x"}},
		{"type":"image","attrs":{"src":"/api/v1/sp3/image/missing.png"}},
		{"type":"paragraph","content":[{"type":"text","text":"hi"}]}
	]}`)

	out := InlineImageAssets(in, dir)

	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("output not valid json: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, "data:image/png;base64,") {
		t.Errorf("expected existing image to be inlined as data URI, got: %s", s)
	}
	// Missing file: src left as-is (puppeteer will simply not load it).
	if !strings.Contains(s, "/api/v1/sp3/image/missing.png") {
		t.Errorf("missing image src should be preserved")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/modules/sp3/document/ -run TestInlineImageAssets`
Expected: FAIL — `InlineImageAssets` undefined.

- [ ] **Step 3: Implement `internal/modules/sp3/document/pdfassets.go`**

```go
package document

import (
	"encoding/base64"
	"encoding/json"
	"mime"
	"os"
	"path/filepath"
	"strings"
)

const imageURLPrefix = "/api/v1/sp3/image/"

// InlineImageAssets walks materialized TipTap JSON and replaces image node
// `src` values that point at the local image-serve route with base64 data
// URIs read from imageDir. This keeps the PDF sidecar fully self-contained
// (no network access to the Go server needed to fetch assets). Missing or
// unreadable files are left untouched. On any parse error the input is
// returned unchanged.
func InlineImageAssets(content json.RawMessage, imageDir string) json.RawMessage {
	var root any
	if err := json.Unmarshal(content, &root); err != nil {
		return content
	}
	walkInline(root, imageDir)
	out, err := json.Marshal(root)
	if err != nil {
		return content
	}
	return out
}

func walkInline(n any, imageDir string) {
	switch v := n.(type) {
	case map[string]any:
		if v["type"] == "image" {
			if attrs, ok := v["attrs"].(map[string]any); ok {
				if src, ok := attrs["src"].(string); ok {
					if data := inlineOne(src, imageDir); data != "" {
						attrs["src"] = data
					}
				}
			}
		}
		for _, child := range v {
			walkInline(child, imageDir)
		}
	case []any:
		for _, child := range v {
			walkInline(child, imageDir)
		}
	}
}

func inlineOne(src, imageDir string) string {
	if !strings.HasPrefix(src, imageURLPrefix) {
		return ""
	}
	name := strings.TrimPrefix(src, imageURLPrefix)
	// Defense against traversal: filename must be a pure base name.
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(imageDir, name))
	if err != nil {
		return ""
	}
	ct := mime.TypeByExtension(filepath.Ext(name))
	if ct == "" {
		ct = "application/octet-stream"
	}
	return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(b)
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/modules/sp3/document/ -run TestInlineImageAssets`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/sp3/document/pdfassets.go internal/modules/sp3/document/pdfassets_test.go
git commit -m "feat(sp3-export-pdf): inline image assets as data uris for pdf"
```

---

## Task 6: Go repository — GetUsername

**Files:**
- Modify: `internal/modules/sp3/document/repository.go`

- [ ] **Step 1: Add the method (covered by the integration test in Task 8)**

Append to `repository.go`:

```go
// GetUsername returns the core_user.username for a user id, or "" if not found.
// Used to stamp the exporter name into PDF footers.
func (r *Repository) GetUsername(ctx context.Context, userID int64) string {
	var username string
	err := r.db.QueryRow(ctx, `SELECT username FROM core_user WHERE id = $1`, userID).Scan(&username)
	if err != nil {
		return ""
	}
	return username
}
```

> Verify the field name `r.db` and the pgx `QueryRow(...).Scan(...)` style by matching an existing method in `repository.go` (e.g. the snapshot queries around line 453). Adjust if the repo uses a different DB handle name.

- [ ] **Step 2: Compile**

Run: `go build ./...`
Expected: builds clean.

- [ ] **Step 3: Commit**

```bash
git add internal/modules/sp3/document/repository.go
git commit -m "feat(sp3-export-pdf): repository GetUsername lookup"
```

---

## Task 7: Go service — ExportPDF + ExportSnapshotPDF

**Files:**
- Modify: `internal/modules/sp3/document/service.go`

- [ ] **Step 1: Add the PDF renderer interface + service plumbing**

Near the `Materializer` interface (top of `service.go`, after `AuditLogger`), add:

```go
// PDFRenderer turns materialized TipTap JSON + page metadata into PDF bytes.
// Implemented by HTTPYjsCodec.RenderPDF; nil disables export (returns error).
type PDFRenderer interface {
	RenderPDF(ctx context.Context, contentJSON json.RawMessage, meta PDFMeta) ([]byte, error)
}
```

Add a field to the `Service` struct (after `codec Materializer`):

```go
	pdf        PDFRenderer      // may be nil — export returns ErrInvalidInput when nil
	imageDir   string           // dir backing /api/v1/sp3/image, for asset inlining
```

Add a setter (after `SetSearchSync`):

```go
// SetPDFRenderer wires the PDF render backend and the image-asset directory
// used to inline images into the exported PDF. Kept out of NewService so
// existing call sites and tests don't churn.
func (s *Service) SetPDFRenderer(p PDFRenderer, imageDir string) {
	s.pdf = p
	s.imageDir = imageDir
}
```

- [ ] **Step 2: Add the export methods**

Add near the published/snapshot methods:

```go
// PDFExport is the result of an export: the PDF bytes plus a suggested
// download filename.
type PDFExport struct {
	Data     []byte
	Filename string
}

// statusLabelForFile maps a workflow status to a short filename token.
func statusLabelForFile(status string) string {
	switch status {
	case "draft":
		return "draft"
	case "in_review":
		return "review"
	case "pending_approval":
		return "pending"
	case "approved":
		return "approved"
	case "archived":
		return "archived"
	default:
		if status == "" {
			return "dokumen"
		}
		return status
	}
}

// slugify produces a filesystem-safe lowercase slug from a title.
func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "dokumen"
	}
	if len(out) > 60 {
		out = strings.Trim(out[:60], "-")
	}
	return out
}

// ExportPDF materializes the live document and renders it to PDF. Watermark
// uses the document's current workflow status. Biasa viewers are blocked
// (they must export the published version instead).
func (s *Service) ExportPDF(ctx context.Context, docID, userID int64) (*PDFExport, error) {
	if s.pdf == nil {
		return nil, fmt.Errorf("%w: pdf export not configured", ErrInvalidInput)
	}
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil {
		return nil, err
	}
	if effectiveViewerKind(rr.Roles) == "biasa" {
		return nil, ErrForbidden
	}

	chunks, _, err := s.repo.LoadStateWithReplay(ctx, docID)
	if err != nil {
		return nil, err
	}
	var content json.RawMessage = json.RawMessage(`{"type":"doc","content":[]}`)
	if len(chunks) > 0 {
		mat, err := s.codec.Materialize(ctx, docID, chunks)
		if err != nil {
			return nil, fmt.Errorf("materialize: %w", err)
		}
		content = mat.ContentJSON
	}
	content = InlineImageAssets(content, s.imageDir)

	meta := s.metaFor(ctx, doc, doc.Status, userID)
	data, err := s.pdf.RenderPDF(ctx, content, meta)
	if err != nil {
		s.emitAudit(ctx, AuditEntry{
			WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
			Action: "doc.export_pdf", TargetKind: "document", TargetID: &doc.ID,
			ErrorMessage: err.Error(),
		})
		return nil, fmt.Errorf("render pdf: %w", err)
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
		Action: "doc.export_pdf", TargetKind: "document", TargetID: &doc.ID,
		Metadata: map[string]any{"status": doc.Status},
	})
	return &PDFExport{
		Data:     data,
		Filename: slugify(doc.Title) + "_" + statusLabelForFile(doc.Status) + "_" + time.Now().Format("20060102") + ".pdf",
	}, nil
}

// ExportSnapshotPDF renders a stored snapshot (any version) to PDF using its
// already-materialized content_json. Watermark uses the snapshot's status.
func (s *Service) ExportSnapshotPDF(ctx context.Context, snapshotID, userID int64) (*PDFExport, error) {
	if s.pdf == nil {
		return nil, fmt.Errorf("%w: pdf export not configured", ErrInvalidInput)
	}
	sn, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil {
		return nil, err
	}
	doc, err := s.repo.Get(ctx, sn.DocumentID)
	if err != nil {
		return nil, err
	}
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	content := InlineImageAssets(sn.ContentJSON, s.imageDir)
	meta := s.metaFor(ctx, doc, sn.WorkflowStatus, userID)
	data, err := s.pdf.RenderPDF(ctx, content, meta)
	if err != nil {
		s.emitAudit(ctx, AuditEntry{
			WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
			Action: "doc.export_pdf", TargetKind: "snapshot", TargetID: &sn.ID,
			ErrorMessage: err.Error(),
		})
		return nil, fmt.Errorf("render pdf: %w", err)
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
		Action: "doc.export_pdf", TargetKind: "snapshot", TargetID: &sn.ID,
		Metadata: map[string]any{"status": sn.WorkflowStatus, "snapshot_id": sn.ID},
	})
	return &PDFExport{
		Data:     data,
		Filename: slugify(doc.Title) + "_" + statusLabelForFile(sn.WorkflowStatus) + "_v" + strconv.FormatInt(sn.ID, 10) + ".pdf",
	}, nil
}

// metaFor assembles PDF page metadata, resolving the exporter's username.
func (s *Service) metaFor(ctx context.Context, doc *Document, status string, exporterID int64) PDFMeta {
	docNum := ""
	if doc.DocumentNumber != nil {
		docNum = *doc.DocumentNumber
	}
	return PDFMeta{
		Title:          doc.Title,
		DocumentNumber: docNum,
		Status:         status,
		ExporterName:   s.repo.GetUsername(ctx, exporterID),
		ExportDate:     time.Now().Format("2006-01-02 15:04"),
	}
}
```

> Paste `PDFExport`, `statusLabelForFile`, `slugify`, the two `Export*` methods, and `metaFor`. The exporter username is resolved inside `metaFor` using the real request `ctx`.

- [ ] **Step 3: Ensure imports**

`service.go` must import `strconv` and `time` (both likely already imported — verify; `time` is used by `time.Now()`, `strconv` by `FormatInt`). If missing, add them to the import block.

- [ ] **Step 4: Compile**

Run: `go build ./...`
Expected: builds clean.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/sp3/document/service.go
git commit -m "feat(sp3-export-pdf): service ExportPDF + ExportSnapshotPDF with audit"
```

---

## Task 8: Go handlers + routes + integration test

**Files:**
- Modify: `internal/modules/sp3/document/handler.go`
- Modify: `internal/modules/sp3/module.go`
- Test: `internal/modules/sp3/document/export_int_test.go`

- [ ] **Step 1: Add the handlers in `handler.go`**

Add to `MountDocumentRoutes` (after the `/published/{sid}` line):

```go
	r.Get("/export.pdf", h.exportPDF)
	r.Get("/snapshot/{sid}/export.pdf", h.exportSnapshotPDF)
```

Add the handler funcs (after `getPublishedByID`):

```go
func writePDF(w http.ResponseWriter, filename string, data []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *Handler) exportPDF(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.ExportPDF(r.Context(), id, uid)
	if err != nil { mapErr(w, r, err); return }
	writePDF(w, out.Filename, out.Data)
}

func (h *Handler) exportSnapshotPDF(w http.ResponseWriter, r *http.Request) {
	sid, err := idParam(r, "sid")
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid snapshot id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	out, err := h.svc.ExportSnapshotPDF(r.Context(), sid, uid)
	if err != nil { mapErr(w, r, err); return }
	writePDF(w, out.Filename, out.Data)
}
```

> `strconv` is already imported in `handler.go`.

- [ ] **Step 2: Wire the renderer in `module.go`**

Find the `m.docSvc = document.NewService(...)` line (~128). Immediately after the existing `m.docSvc.SetSearchSync(searchSync)` line (~146), add:

```go
	// PDF export: reuse the same sidecar codec; image dir mirrors image.Handler.
	imgDir := os.Getenv("SP3_UPLOAD_DIR")
	if imgDir == "" {
		imgDir = "./data/sp3-uploads"
	}
	m.docSvc.SetPDFRenderer(docCodec, imgDir)
```

Ensure `os` is imported in `module.go` (it likely is; if not, add it).

- [ ] **Step 3: Write the integration test**

This test exercises the service end-to-end against a real DB with a **mock** PDF renderer (so no Chromium is needed), verifying permissions, output, filename, and audit emission. Model setup on the existing `service_int_test.go` / `snapshot_int_test.go` helpers in this package.

```go
//go:build integration

package document

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// mockPDF implements PDFRenderer and records the last meta it received.
type mockPDF struct {
	lastMeta PDFMeta
	out      []byte
	err      error
}

func (m *mockPDF) RenderPDF(_ context.Context, _ json.RawMessage, meta PDFMeta) ([]byte, error) {
	m.lastMeta = meta
	if m.err != nil {
		return nil, m.err
	}
	if m.out == nil {
		return []byte("%PDF-1.4 mock"), nil
	}
	return m.out, nil
}

func TestExportSnapshotPDF_Integration(t *testing.T) {
	// REUSE the package's existing integration harness to build a Service with
	// a real repo + roles. Look at TestCreateSnapshot_* in snapshot_int_test.go
	// for the exact constructor helper (e.g. newTestService(t)) and a seeded
	// workspace/document/snapshot. Replace the placeholders below with that
	// helper's returns.
	svc, ctx, seed := newTestService(t) // <- use the real helper name in this pkg
	mp := &mockPDF{}
	svc.SetPDFRenderer(mp, t.TempDir())

	// seed.snapshotID must be an approved snapshot owned by seed.drafterID's workspace.
	out, err := svc.ExportSnapshotPDF(ctx, seed.snapshotID, seed.drafterID)
	if err != nil {
		t.Fatalf("ExportSnapshotPDF: %v", err)
	}
	if !strings.HasPrefix(string(out.Data), "%PDF-") {
		t.Errorf("expected pdf bytes, got %q", out.Data[:min(8, len(out.Data))])
	}
	if !strings.HasSuffix(out.Filename, ".pdf") {
		t.Errorf("filename should end .pdf, got %s", out.Filename)
	}
	if mp.lastMeta.Status == "" {
		t.Errorf("meta status should be populated from the snapshot")
	}

	// A user with no role in the workspace is forbidden.
	if _, err := svc.ExportSnapshotPDF(ctx, seed.snapshotID, seed.outsiderID); err == nil {
		t.Errorf("expected ErrForbidden for outsider")
	}
}
```

> IMPORTANT: this package already has integration helpers — open `snapshot_int_test.go` and `service_int_test.go`, find the real constructor (e.g. how they build `*Service`, seed a workspace, drafter user, and a snapshot), and wire `newTestService`/`seed` to those. Do not invent a new harness. If a `min` helper is unavailable, inline the slice bound.

- [ ] **Step 4: Run the build + integration test**

Run: `go build ./...`
Then (DB up): `go test -tags=integration ./internal/modules/sp3/document/ -run TestExportSnapshotPDF_Integration`
Expected: PASS.

- [ ] **Step 5: Run the full package tests**

Run: `go test ./internal/modules/sp3/document/`
Expected: PASS (unit tests incl. pdfassets).

- [ ] **Step 6: Commit**

```bash
git add internal/modules/sp3/document/handler.go internal/modules/sp3/module.go internal/modules/sp3/document/export_int_test.go
git commit -m "feat(sp3-export-pdf): export endpoints, route wiring, integration test"
```

---

## Task 9: Web — API + Export button + snapshot menu item

**Files:**
- Modify: `web/src/api/sp3-document.ts`
- Create: `web/src/modules/sp3/documents/ExportPdfButton.tsx`
- Modify: `web/src/modules/sp3/documents/DocumentPageCollab.tsx`
- Modify: `web/src/modules/sp3/documents/editor/SnapshotMenu.tsx`

- [ ] **Step 1: Add API helpers in `sp3-document.ts`**

Append (these download via fetch→blob so the session cookie is sent and errors can be caught for a toast):

```ts
async function downloadPdf(url: string, fallbackName: string): Promise<void> {
  const res = await fetch(url, { credentials: 'same-origin' });
  if (!res.ok) {
    throw new Error(`Gagal membuat PDF (${res.status})`);
  }
  const blob = await res.blob();
  // Prefer the server-provided filename from Content-Disposition.
  let name = fallbackName;
  const cd = res.headers.get('Content-Disposition');
  const m = cd && /filename="([^"]+)"/.exec(cd);
  if (m) name = m[1];
  const objUrl = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = objUrl;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(objUrl);
}

export function exportDocumentPdf(docId: number): Promise<void> {
  return downloadPdf(`/api/v1/sp3/document/${docId}/export.pdf`, `dokumen-${docId}.pdf`);
}

export function exportSnapshotPdf(docId: number, snapshotId: number): Promise<void> {
  return downloadPdf(
    `/api/v1/sp3/document/${docId}/snapshot/${snapshotId}/export.pdf`,
    `dokumen-${docId}-v${snapshotId}.pdf`,
  );
}
```

- [ ] **Step 2: Create `ExportPdfButton.tsx`**

```tsx
// web/src/modules/sp3/documents/ExportPdfButton.tsx
import { useState } from 'react';
import { FileDown, Loader2 } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { toast } from 'sonner';
import { exportDocumentPdf } from '@/api/sp3-document';

export function ExportPdfButton({ docId }: { docId: number }) {
  const [busy, setBusy] = useState(false);
  async function onClick() {
    setBusy(true);
    try {
      await exportDocumentPdf(docId);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Gagal membuat PDF, coba lagi');
    } finally {
      setBusy(false);
    }
  }
  return (
    <Button variant="ghost" size="icon" onClick={onClick} disabled={busy}
      title="Export PDF" aria-label="Export PDF">
      {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <FileDown className="h-4 w-4" />}
    </Button>
  );
}
```

> Verify the toast import: check an existing component for how toasts are raised (search for `from 'sonner'` or a local `useToast`). Match the project's actual toast API; the import above assumes `sonner`. If the project uses shadcn `useToast`, swap accordingly.

- [ ] **Step 3: Mount the button in `DocumentPageCollab.tsx`**

Add the import near the other imports:

```tsx
import { ExportPdfButton } from './ExportPdfButton';
```

In the header action row, add the button right before `<SnapshotMenu ... />` (line ~320):

```tsx
          <ExportPdfButton docId={documentId} />
          <SnapshotMenu docId={documentId} canWrite={writable} />
```

- [ ] **Step 4: Add per-version export in `SnapshotMenu.tsx`**

First read the file to find how each snapshot row renders and what props/ids are available (it has `docId` and a list of snapshots with `id`). Add the import:

```tsx
import { exportSnapshotPdf } from '@/api/sp3-document';
import { FileDown } from 'lucide-react';
import { toast } from 'sonner';
```

For each snapshot row, add an export action. If rows already use a dropdown/kebab per item, add a menu item; otherwise add a small icon button. Concrete handler:

```tsx
async function handleExportSnapshot(snapshotId: number) {
  try {
    await exportSnapshotPdf(docId, snapshotId);
  } catch (e) {
    toast.error(e instanceof Error ? e.message : 'Gagal membuat PDF, coba lagi');
  }
}
```

And in the per-row UI (inside the existing row's action cluster):

```tsx
<button
  type="button"
  onClick={() => handleExportSnapshot(snap.id)}
  className="inline-flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground"
  title="Export versi ini ke PDF"
>
  <FileDown className="h-3.5 w-3.5" /> PDF
</button>
```

> Use the actual snapshot variable name from the map callback in this file (e.g. `snap`, `s`, or `item`) and place the button consistently with the existing row layout. Keep the diff minimal.

- [ ] **Step 5: Typecheck + build the frontend**

Run: `cd web && npm run build`
Expected: type-checks and builds with no errors.

- [ ] **Step 6: Commit**

```bash
git add web/src/api/sp3-document.ts web/src/modules/sp3/documents/ExportPdfButton.tsx web/src/modules/sp3/documents/DocumentPageCollab.tsx web/src/modules/sp3/documents/editor/SnapshotMenu.tsx
git commit -m "feat(sp3-export-pdf): export button + snapshot export + api"
```

---

## Task 10: E2E smoke

**Files:**
- Create: `web/e2e/sp3-export-pdf.spec.ts`

- [ ] **Step 1: Inspect an existing E2E spec for the harness**

Read one existing spec (e.g. `web/e2e/sp3-editor.spec.ts` or similar) to learn the login helper, how a seeded document is opened, and the base URL. Reuse those helpers.

- [ ] **Step 2: Write the smoke spec**

```ts
// web/e2e/sp3-export-pdf.spec.ts
import { test, expect } from '@playwright/test';
// Reuse the project's existing login + seeded-doc helpers. Replace the
// imports/usages below with the real ones from another spec in web/e2e.
import { loginAsDrafter, openSeededDocument } from './helpers'; // <- match real helper module

test('export current document to PDF', async ({ page }) => {
  await loginAsDrafter(page);
  const docId = await openSeededDocument(page); // navigates to the editor

  // Assert the endpoint returns a PDF (most robust check; avoids OS download UI).
  const res = await page.request.get(`/api/v1/sp3/document/${docId}/export.pdf`);
  expect(res.status()).toBe(200);
  expect(res.headers()['content-type']).toContain('application/pdf');
  const body = await res.body();
  expect(body.subarray(0, 5).toString('latin1')).toBe('%PDF-');

  // And the button is present in the header.
  await expect(page.getByRole('button', { name: 'Export PDF' })).toBeVisible();
});
```

> The endpoint request via `page.request` reuses the browser session cookies, so it exercises real auth. If there is no `./helpers` module, copy the login/open flow inline from an existing spec.

- [ ] **Step 3: Run the E2E (requires built+embedded frontend, DB, collab sidecar, seed)**

Run: `make e2e-full` (or `make web-embed && make dev-collab` in one terminal, then `cd web && npm run test:e2e -- sp3-export-pdf`).
Expected: the export spec passes.

- [ ] **Step 4: Commit**

```bash
git add web/e2e/sp3-export-pdf.spec.ts
git commit -m "test(sp3-export-pdf): e2e smoke for document pdf export"
```

---

## Task 11: Docs + final verification

**Files:**
- Modify: `README.md` (add a short "Export PDF" subsection under the SP3 features) — only if the README documents other F-features; match the existing format.

- [ ] **Step 1: Add a README subsection (match existing F-feature style)**

Document: endpoints (`GET /sp3/document/{id}/export.pdf`, `GET /sp3/document/{id}/snapshot/{sid}/export.pdf`), that rendering runs in the collab sidecar via puppeteer/Chromium, the status watermark, and the mermaid/excalidraw fidelity note (mermaid rendered; excalidraw needs a cached preview else placeholder).

- [ ] **Step 2: Full verification pass**

Run each and confirm:
- `cd collab && npx vitest run` → all sidecar tests pass.
- `go build ./...` → clean.
- `go test ./internal/modules/sp3/document/` → unit tests pass.
- `go test -tags=integration ./internal/modules/sp3/document/ -run TestExportSnapshotPDF_Integration` (DB up) → pass.
- `cd web && npm run build` → clean.
- Manual: `docker compose up -d postgres collab` (rebuild collab first), run the Go server, open a document, click Export PDF, confirm a PDF downloads with the correct watermark; open the snapshot menu and export a published version.

- [ ] **Step 3: Commit**

```bash
git add README.md
git commit -m "docs(sp3-export-pdf): document the PDF export feature"
```

---

## Self-review notes (addressed)

- **Spec coverage:** any-status export (Task 7, both methods) ✓; status watermark (Task 3, mapping table) ✓; live + per-published-version entry points (Tasks 7/8 endpoints, Task 9 UI) ✓; header/footer with title + doc number + page numbers + date/exporter (Task 3 templates, Task 6/7 metadata) ✓; sidecar/puppeteer mechanism (Tasks 1-3) ✓; view-tier permission + biasa-blocked-for-live (Task 7) ✓; audit (Task 7) ✓; complex nodes — images inlined (Task 5), drawio preview, mermaid rendered, excalidraw/pdf placeholder (Task 2/3) ✓; tests at all three layers (Tasks 2/3/5/8/10) ✓; new deps (Task 1) ✓.
- **Type consistency:** `PDFMeta` (Go snake_case JSON) ↔ sidecar `meta.*` snake_case keys match (Task 3 handler ↔ Task 4 struct). `RenderPDF(ctx, json.RawMessage, PDFMeta)` identical in interface (Task 7) and impl (Task 4). `PDFExport{Data, Filename}` used consistently (Tasks 7/8).
- **Known iteration points (documented, not gaps):** excalidraw without a cached preview renders a placeholder; mermaid relies on the bundled `mermaid` UMD inside the puppeteer page; `renderPdf` unit test only runs where Chromium is locally resolvable (container smoke covers the rest).
- **Executor must verify against real code (flagged inline):** the `Repository` DB-handle field name (Task 6), the package's integration-test harness/helpers (Task 8 Step 3), the toast API (`sonner` vs shadcn `useToast`) (Task 9), and the SnapshotMenu row variable + existing E2E login helpers (Tasks 9/10).
