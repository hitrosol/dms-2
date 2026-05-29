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

  it("neutralizes dangerous link schemes but keeps safe ones", () => {
    const doc = { type: "doc", content: [
      { type: "paragraph", content: [
        { type: "text", text: "bad", marks: [{ type: "link", attrs: { href: "javascript:alert(1)" } }] },
        { type: "text", text: "ok", marks: [{ type: "link", attrs: { href: "https://example.com" } }] },
        { type: "text", text: "rel", marks: [{ type: "link", attrs: { href: "/docs/1" } }] },
      ] },
    ] };
    const html = tiptapToHtml(doc);
    expect(html).not.toContain("javascript:");
    expect(html).toContain('href="#"');
    expect(html).toContain('href="https://example.com"');
    expect(html).toContain('href="/docs/1"');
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
