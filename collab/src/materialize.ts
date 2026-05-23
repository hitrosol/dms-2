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
      const { yjs_state } = JSON.parse(body);
      const bytes = yjs_state ? Buffer.from(yjs_state, "base64") : Buffer.alloc(0);
      const doc = new Y.Doc();
      if (bytes.length > 0) Y.applyUpdate(doc, new Uint8Array(bytes));
      const tiptap = tiptapJSONFromYjsXml(doc);
      res.setHeader("Content-Type", "application/json");
      res.end(JSON.stringify({ content_json: tiptap }));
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
