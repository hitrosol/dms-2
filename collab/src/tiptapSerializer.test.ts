import { describe, it, expect } from "vitest";
import * as Y from "yjs";
import { seedYjsXmlFromTipTapJSON, tiptapJSONFromYjsXml } from "./tiptapSerializer.js";

describe("tiptapSerializer inline-mark round-trip", () => {
  it("preserves bold as a mark, not literal <bold> tags", () => {
    const input = {
      type: "doc",
      content: [
        {
          type: "paragraph",
          content: [
            { type: "text", text: "Tabel Tarif", marks: [{ type: "bold" }] },
            { type: "text", text: " biasa" },
          ],
        },
      ],
    };
    const d = new Y.Doc();
    seedYjsXmlFromTipTapJSON(d, input);
    const out: any = tiptapJSONFromYjsXml(d);

    const joined = JSON.stringify(out);
    expect(joined).not.toContain("<bold>");
    expect(joined).not.toContain("</bold>");

    const runs = out.content[0].content as any[];
    const bold = runs.find((r) => r.text === "Tabel Tarif");
    expect(bold).toBeTruthy();
    expect(bold.marks).toEqual([{ type: "bold" }]);
    const plain = runs.find((r) => r.text === " biasa");
    expect(plain).toBeTruthy();
    expect(plain.marks).toBeUndefined();
  });

  it("preserves link marks with attrs", () => {
    const input = {
      type: "doc",
      content: [
        {
          type: "paragraph",
          content: [
            { type: "text", text: "situs", marks: [{ type: "link", attrs: { href: "https://example.com" } }] },
          ],
        },
      ],
    };
    const d = new Y.Doc();
    seedYjsXmlFromTipTapJSON(d, input);
    const out: any = tiptapJSONFromYjsXml(d);
    const run = out.content[0].content[0];
    expect(run.text).toBe("situs");
    expect(run.marks).toEqual([{ type: "link", attrs: { href: "https://example.com" } }]);
  });
});
