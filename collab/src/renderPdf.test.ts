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
