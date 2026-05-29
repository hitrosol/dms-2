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

    // SSRF guard: the document HTML may contain arbitrary <img src> (or other
    // resource) URLs. We inline trusted local images on the Go side as data:
    // URIs; everything else must NOT be fetched by this sandbox-less browser.
    // Allow only data: resources; abort any http(s)/file/etc. request.
    await page.setRequestInterception(true);
    page.on("request", (req) => {
      const url = req.url();
      if (url.startsWith("data:") || url.startsWith("about:")) {
        void req.continue();
      } else {
        void req.abort();
      }
    });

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
