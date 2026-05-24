import * as http from "node:http";
import * as Y from "yjs";
import { env } from "./env.js";
import { tiptapJSONFromYjsXml } from "./tiptapSerializer.js";

// Listens on an internal-only HTTP port (separate from Hocuspocus WS port).
// Called by Go's HTTPYjsCodec to convert Yjs state → TipTap JSON.
export function startMaterializeServer(port: number) {
  http.createServer(async (req, res) => {
    if (req.method !== "POST" || req.url !== "/internal/materialize") {
      res.statusCode = 404; res.end(); return;
    }
    if (req.headers["x-internal-token"] !== env.INTERNAL_TOKEN) {
      res.statusCode = 403; res.end("forbidden"); return;
    }
    try {
      const body = await readBody(req);
      const parsed = JSON.parse(body);
      const doc = new Y.Doc();
      // Preferred: chunks[] = each Yjs update binary, base64. They must be
      // applied sequentially via Y.applyUpdate — Yjs updates are NOT byte-
      // concatenable.
      const chunks: string[] = Array.isArray(parsed.chunks) ? parsed.chunks : [];
      for (const b64 of chunks) {
        if (!b64) continue;
        const bytes = Buffer.from(b64, "base64");
        if (bytes.length > 0) Y.applyUpdate(doc, new Uint8Array(bytes));
      }
      // Backward-compat: legacy single-blob yjs_state (only valid when caller
      // truly has a single merged update; do NOT pass raw cache+oplog concat).
      if (parsed.yjs_state && chunks.length === 0) {
        const bytes = Buffer.from(parsed.yjs_state, "base64");
        if (bytes.length > 0) Y.applyUpdate(doc, new Uint8Array(bytes));
      }
      const tiptap = tiptapJSONFromYjsXml(doc);
      const merged = Buffer.from(Y.encodeStateAsUpdate(doc)).toString("base64");
      res.setHeader("Content-Type", "application/json");
      res.end(JSON.stringify({ content_json: tiptap, merged_state: merged }));
    } catch (err: any) {
      console.error("materialize error", err);
      res.statusCode = 500; res.end(String(err?.message ?? err));
    }
  }).listen(port, "0.0.0.0", () => {
    console.log(`materialize endpoint listening on :${port}`);
  });
}

function readBody(req: http.IncomingMessage): Promise<string> {
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = [];
    req.on("data", (c) => chunks.push(c));
    req.on("end", () => resolve(Buffer.concat(chunks).toString("utf8")));
    req.on("error", reject);
  });
}
