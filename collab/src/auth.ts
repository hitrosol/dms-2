import { env } from "./env.js";

interface AuthData {
  documentName: string;
  requestHeaders: Record<string, string | undefined>;
  requestParameters: URLSearchParams;
  connection: { readOnly: boolean };
}

interface VerifyResponse {
  user_id: number;
  mode: "editor" | "viewer";
  display_name: string;
  color: string;
}

function parseDocId(name: string): number {
  const m = name.match(/^doc-(\d+)$/);
  if (!m) throw new Error(`invalid-doc-name: ${name}`);
  return Number(m[1]);
}

export async function onAuthenticate(data: AuthData) {
  const docId = parseDocId(data.documentName);
  const cookie = data.requestHeaders["cookie"] ?? "";
  const clientId = Number(data.requestParameters.get("clientId") ?? 0);

  const res = await fetch(`${env.GO_BASE_URL}/api/_internal/collab/verify`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Internal-Token": env.INTERNAL_TOKEN,
    },
    body: JSON.stringify({ doc_id: docId, cookie, client_id: clientId }),
  });

  if (res.status === 401) throw new Error("session-expired");
  if (res.status === 403) throw new Error("no-permission");
  if (res.status === 409) throw new Error("editor-quota-full");
  if (!res.ok) throw new Error(`verify-failed-${res.status}`);

  const body = (await res.json()) as VerifyResponse;
  if (body.mode === "viewer") data.connection.readOnly = true;

  return {
    docId,
    user: {
      id: body.user_id,
      name: body.display_name,
      color: body.color,
      mode: body.mode,
      clientId,
    },
  };
}
