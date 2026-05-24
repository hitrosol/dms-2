import { env } from "./env.js";

// startHeartbeat posts the current per-document editor count to the Go server
// on a fixed interval. The Go side treats every payload as authoritative for
// the whole system — docs missing from the map are zeroed — so this also
// recovers leaked counts after a sidecar restart.
//
// Fires once immediately on startup, then every intervalMs.
export function startHeartbeat(server: any, intervalMs: number): NodeJS.Timeout {
  const tick = async () => {
    const counts: Record<string, number> = {};
    for (const [name, doc] of server.documents as Map<string, any>) {
      const m = name.match(/^doc-(\d+)$/);
      if (!m) continue;
      let editors = 0;
      for (const conn of doc.getConnections()) {
        if (conn.context?.user?.mode === "editor") editors++;
      }
      counts[m[1]] = editors;
    }
    try {
      const res = await fetch(`${env.GO_BASE_URL}/api/_internal/collab/heartbeat`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Internal-Token": env.INTERNAL_TOKEN,
        },
        body: JSON.stringify({ counts }),
      });
      if (!res.ok) console.error(`collab heartbeat failed: ${res.status}`);
    } catch (err) {
      console.error("collab heartbeat error:", err);
    }
  };
  tick();
  return setInterval(tick, intervalMs);
}
