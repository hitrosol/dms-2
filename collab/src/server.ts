import { Server } from "@hocuspocus/server";
import { onAuthenticate } from "./auth.js";
import { onLoadDocument, onStoreDocument } from "./persistence.js";
import { onDisconnect } from "./editorTracking.js";
import { startMaterializeServer } from "./materialize.js";
import { startHeartbeat } from "./heartbeat.js";
import { env } from "./env.js";

const server = Server.configure({
  port: env.PORT,
  address: "0.0.0.0",
  name: "dms-collab",
  async onAuthenticate(data: any)   { return onAuthenticate(data); },
  async onLoadDocument(data: any)   { return onLoadDocument(data); },
  async onChange(data: any)         { return onStoreDocument(data); },
  async onDisconnect(data: any)     { return onDisconnect(data); },
});

server.listen();
console.log(`Hocuspocus WS listening on :${env.PORT}`);

// Separate port for the internal HTTP materialize endpoint.
startMaterializeServer(env.PORT + 1);

// Periodic reconcile so leaked editor counts (sidecar restart, missed
// onDisconnect) self-heal within HEARTBEAT_INTERVAL_MS.
startHeartbeat(server, env.HEARTBEAT_INTERVAL_MS);
