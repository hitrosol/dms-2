import * as http from "node:http";
import * as Y from "yjs";
import { env } from "./env.js";
import { tiptapJSONFromYjsXml, seedYjsXmlFromTipTapJSON } from "./tiptapSerializer.js";
import { tiptapJSONWithDiff, type AuthorMap } from "./diff.js";
import { renderPdf, type PdfMeta } from "./renderPdf.js";

// Listens on an internal-only HTTP port (separate from Hocuspocus WS port).
// Called by Go's HTTPYjsCodec to convert Yjs state → TipTap JSON.
export function startMaterializeServer(port: number) {
  http.createServer(async (req, res) => {
    if (req.method !== "POST") { res.statusCode = 404; res.end(); return; }
    if (req.headers["x-internal-token"] !== env.INTERNAL_TOKEN) {
      res.statusCode = 403; res.end("forbidden"); return;
    }
    try {
      if (req.url === "/internal/materialize") return handleMaterialize(req, res);
      if (req.url === "/internal/diff") return handleDiff(req, res);
      if (req.url === "/internal/seed") return handleSeed(req, res);
      if (req.url === "/internal/render-pdf") return handleRenderPdf(req, res);
      res.statusCode = 404; res.end();
    } catch (err: any) {
      console.error("materialize server error", err);
      res.statusCode = 500; res.end(String(err?.message ?? err));
    }
  }).listen(port, "0.0.0.0", () => {
    console.log(`materialize endpoint listening on :${port}`);
  });
}

async function handleMaterialize(req: http.IncomingMessage, res: http.ServerResponse) {
  const body = await readBody(req);
  const parsed = JSON.parse(body);
  const doc = new Y.Doc();
  const chunks: string[] = Array.isArray(parsed.chunks) ? parsed.chunks : [];
  for (const b64 of chunks) {
    if (!b64) continue;
    const bytes = Buffer.from(b64, "base64");
    if (bytes.length > 0) Y.applyUpdate(doc, new Uint8Array(bytes));
  }
  if (parsed.yjs_state && chunks.length === 0) {
    const bytes = Buffer.from(parsed.yjs_state, "base64");
    if (bytes.length > 0) Y.applyUpdate(doc, new Uint8Array(bytes));
  }
  const tiptap = tiptapJSONFromYjsXml(doc);
  const merged = Buffer.from(Y.encodeStateAsUpdate(doc)).toString("base64");
  res.setHeader("Content-Type", "application/json");
  res.end(JSON.stringify({ content_json: tiptap, merged_state: merged }));
}

// /internal/diff body shape:
//   { chunks:       ["<base64>", ...],   // current snapshot state (single chunk OK)
//     prev_chunks:  ["<base64>", ...],   // previous snapshot state, empty array if first
//     authors:      { "<clientID>": { user_id, username, color } } }
//
// Response: { content_json } — same TipTap shape as /materialize but text
// runs inserted after prev's state vector carry an extra `diffNew` mark.
async function handleDiff(req: http.IncomingMessage, res: http.ServerResponse) {
  const body = await readBody(req);
  const parsed = JSON.parse(body);

  const cur = new Y.Doc();
  for (const b64 of (parsed.chunks ?? []) as string[]) {
    if (!b64) continue;
    const bytes = Buffer.from(b64, "base64");
    if (bytes.length > 0) Y.applyUpdate(cur, new Uint8Array(bytes));
  }
  const prev = new Y.Doc();
  for (const b64 of (parsed.prev_chunks ?? []) as string[]) {
    if (!b64) continue;
    const bytes = Buffer.from(b64, "base64");
    if (bytes.length > 0) Y.applyUpdate(prev, new Uint8Array(bytes));
  }

  const authors: AuthorMap = new Map();
  const rawAuthors = (parsed.authors ?? {}) as Record<string, { user_id: number; username: string; color: string }>;
  for (const [k, v] of Object.entries(rawAuthors)) {
    authors.set(Number(k), { userId: v.user_id, username: v.username, color: v.color });
  }

  const tiptap = tiptapJSONWithDiff(cur, prev, authors);
  res.setHeader("Content-Type", "application/json");
  res.end(JSON.stringify({ content_json: tiptap }));
}

// /internal/seed body shape:
//   { content_json: <TipTap doc JSON> }
// Returns: { update: "<base64 Yjs update>" } — a single encodeStateAsUpdate
// of a fresh Y.Doc seeded from the given TipTap content. Caller (Go import
// worker) appends this to sp3_document_yjs_update so the editor loads it
// on first open.
async function handleSeed(req: http.IncomingMessage, res: http.ServerResponse) {
  const body = await readBody(req);
  const parsed = JSON.parse(body);
  const doc = new Y.Doc();
  seedYjsXmlFromTipTapJSON(doc, parsed.content_json ?? {});
  const update = Buffer.from(Y.encodeStateAsUpdate(doc)).toString("base64");
  res.setHeader("Content-Type", "application/json");
  res.end(JSON.stringify({ update }));
}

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

function readBody(req: http.IncomingMessage): Promise<string> {
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = [];
    req.on("data", (c) => chunks.push(c));
    req.on("end", () => resolve(Buffer.concat(chunks).toString("utf8")));
    req.on("error", reject);
  });
}
