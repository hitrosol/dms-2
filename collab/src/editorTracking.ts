import { env } from "./env.js";

export async function onDisconnect(data: any): Promise<void> {
  const mode = data.context?.user?.mode;
  if (mode !== "editor") return;

  await fetch(`${env.GO_BASE_URL}/api/_internal/collab/release`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Internal-Token": env.INTERNAL_TOKEN,
    },
    body: JSON.stringify({
      doc_id: data.context.docId,
      user_id: data.context.user.id,
    }),
  }).catch((err) => {
    console.error("collab release failed", err);
  });
}
