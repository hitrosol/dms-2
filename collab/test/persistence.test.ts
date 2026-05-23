import { describe, it, expect, vi, beforeEach } from "vitest";
import * as Y from "yjs";

const mockQuery = vi.fn();
vi.mock("pg", () => ({
  Pool: vi.fn().mockImplementation(() => ({ query: mockQuery })),
}));

process.env.PG_URL = "postgres://test";
process.env.GO_BASE_URL = "http://test";
process.env.INTERNAL_TOKEN = "tok";

beforeEach(() => {
  mockQuery.mockReset();
});

const { onLoadDocument, onStoreDocument, _resetCacheStateForTest } = await import("../src/persistence.js");

beforeEach(() => { _resetCacheStateForTest(); });

describe("onLoadDocument", () => {
  it("applies cache + replays updates after cache pointer", async () => {
    const tmp = new Y.Doc();
    tmp.getText("body").insert(0, "Hello ");
    const cache = Y.encodeStateAsUpdate(tmp);
    const u = new Y.Doc();
    Y.applyUpdate(u, cache);
    u.getText("body").insert(6, "world");
    const upd = Y.encodeStateAsUpdate(u, Y.encodeStateVector(tmp));

    mockQuery.mockResolvedValueOnce({ rows: [{ yjs_state_cache: cache, yjs_cache_update_id: null }] });
    mockQuery.mockResolvedValueOnce({ rows: [{ id: 7, update_data: upd }] });

    const doc = await onLoadDocument({ context: { docId: 1, user: { id: 1 } } } as any);
    expect(doc.getText("body").toString()).toBe("Hello world");
  });
});

describe("onStoreDocument", () => {
  it("inserts an op log row with the update bytes", async () => {
    mockQuery.mockResolvedValue({ rows: [] });
    const doc = new Y.Doc();
    doc.getText("body").insert(0, "X");
    const upd = Y.encodeStateAsUpdate(doc);

    await onStoreDocument({
      document: doc,
      context: { docId: 5, user: { id: 42, clientId: 999 } },
      update: upd,
    } as any);

    const insertCall = mockQuery.mock.calls.find(c => String(c[0]).includes("INSERT INTO sp3_document_yjs_update"));
    expect(insertCall).toBeDefined();
    expect(insertCall![1][0]).toBe(5);
    expect(insertCall![1][1]).toBe(42);
    expect(Buffer.isBuffer(insertCall![1][2])).toBe(true);
    expect(insertCall![1][3]).toBe(upd.byteLength);
    expect(insertCall![1][4]).toBe(999);
  });
});
