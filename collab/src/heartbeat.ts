import { env } from "./env.js";

type Sessions = Record<string, Record<string, number>>;

// startHeartbeat posts the per-doc, per-user connection map to the Go server
// on a fixed interval. The Go side treats every payload as authoritative for
// the whole system — docs/users missing from the map have their session rows
// dropped and counters zeroed — so this also recovers leaked counts after a
// sidecar restart or a missed onDisconnect.
//
// Fires once immediately on startup, then every intervalMs.
export function startHeartbeat(server: any, intervalMs: number): NodeJS.Timeout {
  const tick = async () => {
    const sessions: Sessions = {};
    for (const [name, doc] of server.documents as Map<string, any>) {
      const m = name.match(/^doc-(\d+)$/);
      if (!m) continue;
      const docId = m[1];
      const userMap: Record<string, number> = {};
      for (const conn of doc.getConnections()) {
        if (conn.context?.user?.mode !== "editor") continue;
        const uid = String(conn.context.user.id);
        userMap[uid] = (userMap[uid] ?? 0) + 1;
      }
      if (Object.keys(userMap).length > 0) sessions[docId] = userMap;
    }
    try {
      const res = await fetch(`${env.GO_BASE_URL}/api/_internal/collab/heartbeat`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Internal-Token": env.INTERNAL_TOKEN,
        },
        body: JSON.stringify({ sessions }),
      });
      if (!res.ok) console.error(`collab heartbeat failed: ${res.status}`);
    } catch (err) {
      console.error("collab heartbeat error:", err);
    }
  };
  tick();
  return setInterval(tick, intervalMs);
}
