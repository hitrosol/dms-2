import * as Y from "yjs";

const FRAGMENT_KEY = process.env.YJS_FRAGMENT_KEY ?? "default";

export interface AuthorInfo {
  userId: number;
  username: string;
  color: string;
}

// AuthorMap is keyed by Yjs clientID (number) → who that client belonged to.
export type AuthorMap = Map<number, AuthorInfo>;

// tiptapJSONWithDiff renders the doc as TipTap JSON, marking every text run
// whose Yjs item (client, clock) sits *after* prev's state vector with a
// `diffNew` mark carrying the author's color/username. That mark is what the
// read-only TipTap instance uses to highlight per-author insertions.
export function tiptapJSONWithDiff(
  doc: Y.Doc,
  prevDoc: Y.Doc,
  authors: AuthorMap,
): unknown {
  // State vector = map<client, clock> describing "everything created up to
  // this point". An item with id (c, k) is new relative to prev iff
  // k >= prev_sv.get(c) (since prev_sv[c] = next clock not yet seen).
  const prevSV = Y.encodeStateVector(prevDoc);
  const prevMap = Y.decodeStateVector(prevSV);
  const frag = doc.getXmlFragment(FRAGMENT_KEY);
  return jsonFromXmlFragment(frag, prevMap, authors);
}

function jsonFromXmlFragment(frag: Y.XmlFragment, prevSV: Map<number, number>, authors: AuthorMap): unknown {
  const children: unknown[] = [];
  frag.forEach((child) => {
    if (child instanceof Y.XmlElement) children.push(jsonFromXmlElement(child, prevSV, authors));
    else if (child instanceof Y.XmlText) {
      children.push(...textNodesFromXmlText(child, prevSV, authors));
    }
  });
  return { type: "doc", content: children };
}

function jsonFromXmlElement(el: Y.XmlElement, prevSV: Map<number, number>, authors: AuthorMap): unknown {
  const attrs: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(el.getAttributes())) attrs[k] = v;
  const content: unknown[] = [];
  el.forEach((child) => {
    if (child instanceof Y.XmlElement) content.push(jsonFromXmlElement(child, prevSV, authors));
    else if (child instanceof Y.XmlText) {
      content.push(...textNodesFromXmlText(child, prevSV, authors));
    }
  });
  const out: Record<string, unknown> = { type: el.nodeName };
  if (Object.keys(attrs).length) out.attrs = attrs;
  if (content.length) out.content = content;
  return out;
}

// textNodesFromXmlText walks the YText's item list to produce one text node
// per contiguous run sharing the same (author, marks). Items split when a
// new clientID inserts, when marks change, or when a deleted gap appears.
//
// Uses Yjs internal fields (_start, right, content). These are not part of
// the public API but are stable across the v13 line and used by y-prosemirror.
function textNodesFromXmlText(ytext: Y.XmlText, prevSV: Map<number, number>, authors: AuthorMap): unknown[] {
  type Run = { text: string; marks: Record<string, unknown>; clientID: number; isNew: boolean };
  const runs: Run[] = [];
  const currentMarks: Record<string, unknown> = {};
  let item: any = (ytext as unknown as { _start: unknown })._start;
  while (item) {
    if (item.deleted) { item = item.right; continue; }
    const contentName = item.content?.constructor?.name as string | undefined;

    if (contentName === "ContentFormat") {
      const fmt = item.content as { key: string; value: unknown };
      if (fmt.value === null) delete currentMarks[fmt.key];
      else currentMarks[fmt.key] = fmt.value;
    } else if (contentName === "ContentString") {
      const str = item.content.str as string;
      const clientID = item.id.client as number;
      const clock = item.id.clock as number;
      const isNew = clock >= (prevSV.get(clientID) ?? 0);
      runs.push({ text: str, marks: { ...currentMarks }, clientID, isNew });
    }
    // Skip ContentEmbed / ContentType for now — rare in our TipTap docs.
    item = item.right;
  }

  return runs
    .filter((r) => r.text.length > 0)
    .map((r) => {
      const marks: unknown[] = [];
      for (const [k, v] of Object.entries(r.marks)) {
        if (v === true || (typeof v === "object" && v !== null)) {
          marks.push({ type: k, attrs: typeof v === "object" ? v : undefined });
        }
      }
      if (r.isNew) {
        const author = authors.get(r.clientID);
        marks.push({
          type: "diffNew",
          attrs: {
            userId: author?.userId ?? null,
            username: author?.username ?? null,
            color: author?.color ?? "#888",
          },
        });
      }
      const node: Record<string, unknown> = { type: "text", text: r.text };
      if (marks.length) node.marks = marks;
      return node;
    });
}
