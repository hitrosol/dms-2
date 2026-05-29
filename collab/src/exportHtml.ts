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
        const raw = String(m.attrs?.href ?? "");
        // Allow only http(s)/mailto/relative; neutralize javascript:, data:, etc.
        const safe = /^(https?:|mailto:|\/|#|\.)/i.test(raw.trim()) ? raw : "#";
        out = `<a href="${esc(safe)}">${out}</a>`;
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
