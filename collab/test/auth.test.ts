import { describe, it, expect, vi, beforeEach } from "vitest";

// Set required env vars before importing any module that calls env.ts at module level.
process.env.GO_BASE_URL = "http://test";
process.env.INTERNAL_TOKEN = "tok";
process.env.PG_URL = "postgres://test";       // env module requires this even though auth doesn't use it

beforeEach(() => {
  vi.stubGlobal("fetch", vi.fn());
});

// Import after env stubs so the env module loads cleanly.
const { onAuthenticate } = await import("../src/auth.js");

describe("onAuthenticate", () => {
  it("returns user context on 200 with editor mode", async () => {
    (global.fetch as any).mockResolvedValue({
      ok: true, status: 200,
      json: async () => ({ user_id: 1, mode: "editor", display_name: "Alice", color: "#abc" }),
    });
    const conn: any = { readOnly: false };
    const res = await onAuthenticate({
      documentName: "doc-42",
      requestHeaders: { cookie: "session=xxx" },
      requestParameters: new URLSearchParams("clientId=99"),
      connection: conn,
    } as any);
    expect(res).toMatchObject({ docId: 42, user: { id: 1, mode: "editor" } });
    expect(conn.readOnly).toBe(false);
  });

  it("marks connection read-only when mode is viewer", async () => {
    (global.fetch as any).mockResolvedValue({
      ok: true, status: 200,
      json: async () => ({ user_id: 2, mode: "viewer", display_name: "Bob", color: "#def" }),
    });
    const conn: any = { readOnly: false };
    await onAuthenticate({
      documentName: "doc-42",
      requestHeaders: { cookie: "session=xxx" },
      requestParameters: new URLSearchParams(""),
      connection: conn,
    } as any);
    expect(conn.readOnly).toBe(true);
  });

  it("throws editor-quota-full on 409", async () => {
    (global.fetch as any).mockResolvedValue({ ok: false, status: 409, json: async () => ({}) });
    await expect(onAuthenticate({
      documentName: "doc-42",
      requestHeaders: { cookie: "session=xxx" },
      requestParameters: new URLSearchParams(""),
      connection: { readOnly: false } as any,
    } as any)).rejects.toThrow(/editor-quota-full/);
  });

  it("throws no-permission on 403", async () => {
    (global.fetch as any).mockResolvedValue({ ok: false, status: 403, json: async () => ({}) });
    await expect(onAuthenticate({
      documentName: "doc-42",
      requestHeaders: { cookie: "session=xxx" },
      requestParameters: new URLSearchParams(""),
      connection: { readOnly: false } as any,
    } as any)).rejects.toThrow(/no-permission/);
  });
});
