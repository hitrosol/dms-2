import * as Y from "yjs";

// TipTap uses ProseMirror under the hood. The TipTap Collaboration extension
// stores the document in a Y.XmlFragment named "default" (or "prosemirror"
// depending on TipTap version). We convert that fragment back to a structural
// JSON tree suitable for re-rendering in a read-only TipTap instance.
//
// IMPORTANT: this is a structural dump, not a schema-aware ProseMirror JSON.
// Sufficient for storage + render in PublishedView. If rendering fidelity is
// off later, swap for y-prosemirror's yXmlFragmentToProseMirrorRootNode with
// the same schema TipTap uses.

const FRAGMENT_KEY = process.env.YJS_FRAGMENT_KEY ?? "default";

export function tiptapJSONFromYjsXml(doc: Y.Doc): unknown {
  const frag = doc.getXmlFragment(FRAGMENT_KEY);
  return jsonFromXmlFragment(frag);
}

// marksFromAttributes converts a Yjs delta op's inline-format attributes
// (e.g. { bold: true, link: { href } }) into TipTap marks. This is how inline
// formatting must be recovered — NOT via XmlText.getAttributes() (node-level)
// nor XmlText.toString() (which renders formatting as literal <tag> text).
function marksFromAttributes(attrs: unknown): unknown[] {
  if (!attrs || typeof attrs !== "object") return [];
  const marks: unknown[] = [];
  for (const [k, v] of Object.entries(attrs as Record<string, unknown>)) {
    if (v === true) marks.push({ type: k });
    else if (v && typeof v === "object") marks.push({ type: k, attrs: v });
    // falsy/null formatting (a cleared mark) → skip
  }
  return marks;
}

// textNodesFromXmlText turns a Y.XmlText into one TipTap text node per delta
// run, preserving inline marks. Empty inserts are skipped (TipTap rejects
// empty text nodes).
function textNodesFromXmlText(xt: Y.XmlText): unknown[] {
  const out: unknown[] = [];
  for (const op of xt.toDelta() as { insert?: unknown; attributes?: unknown }[]) {
    if (typeof op.insert !== "string" || op.insert.length === 0) continue;
    const node: Record<string, unknown> = { type: "text", text: op.insert };
    const marks = marksFromAttributes(op.attributes);
    if (marks.length) node.marks = marks;
    out.push(node);
  }
  return out;
}

function jsonFromXmlFragment(frag: Y.XmlFragment): unknown {
  const children: unknown[] = [];
  frag.forEach((child) => {
    if (child instanceof Y.XmlElement) children.push(jsonFromXmlElement(child));
    else if (child instanceof Y.XmlText) {
      for (const n of textNodesFromXmlText(child)) children.push(n);
    }
  });
  return { type: "doc", content: children };
}

// seedYjsXmlFromTipTapJSON populates a fresh Y.Doc's XmlFragment with the
// content of a TipTap doc JSON. Inverse of tiptapJSONFromYjsXml.
// Used by the import worker to materialize OCR output into a Yjs state
// the editor will load on first open.
//
// The TipTap shape we accept: { type:"doc", content:[ <node>... ] }
// where node = { type:string, attrs?:object, content?:[node], marks?:[mark], text?:string }
// and mark = { type:string, attrs?:object }.
export function seedYjsXmlFromTipTapJSON(doc: Y.Doc, json: any): void {
  const frag = doc.getXmlFragment(FRAGMENT_KEY);
  if (frag.length > 0) return; // never overwrite live content
  const content: any[] = Array.isArray(json?.content) ? json.content : [];
  const nodes = content.map(nodeFromTipTap).filter(Boolean) as (Y.XmlElement | Y.XmlText)[];
  if (nodes.length > 0) frag.push(nodes);
}

function nodeFromTipTap(node: any): Y.XmlElement | Y.XmlText | null {
  if (!node || typeof node !== "object") return null;
  if (node.type === "text") {
    const text = typeof node.text === "string" ? node.text : "";
    if (text.length === 0) return null;
    const attrs = marksToAttrs(node.marks);
    const t = new Y.XmlText();
    t.insert(0, text, attrs);
    return t;
  }
  const el = new Y.XmlElement(String(node.type ?? "paragraph"));
  if (node.attrs && typeof node.attrs === "object") {
    for (const [k, v] of Object.entries(node.attrs)) {
      el.setAttribute(k, v as any);
    }
  }
  const children = Array.isArray(node.content) ? node.content : [];
  const yChildren = children.map(nodeFromTipTap).filter(Boolean) as (Y.XmlElement | Y.XmlText)[];
  if (yChildren.length > 0) el.push(yChildren);
  return el;
}

function marksToAttrs(marks: any): Record<string, any> | undefined {
  if (!Array.isArray(marks) || marks.length === 0) return undefined;
  const out: Record<string, any> = {};
  for (const m of marks) {
    if (!m || typeof m !== "object" || !m.type) continue;
    out[String(m.type)] = m.attrs && typeof m.attrs === "object" ? m.attrs : true;
  }
  return Object.keys(out).length > 0 ? out : undefined;
}

function jsonFromXmlElement(el: Y.XmlElement): unknown {
  const attrs: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(el.getAttributes())) attrs[k] = v;
  const content: unknown[] = [];
  el.forEach((child) => {
    if (child instanceof Y.XmlElement) content.push(jsonFromXmlElement(child));
    else if (child instanceof Y.XmlText) {
      for (const n of textNodesFromXmlText(child)) content.push(n);
    }
  });
  const out: Record<string, unknown> = { type: el.nodeName };
  if (Object.keys(attrs).length) out.attrs = attrs;
  if (content.length) out.content = content;
  return out;
}
