import { beforeEach, describe, expect, it, vi } from "vitest";
import type { QueryHistoryEntry } from "@/domain/sql-query";

const mocks = vi.hoisted(() => ({
  executeQueryApi: vi.fn(),
  fetchQueryHistoryApi: vi.fn(),
  clearQueryHistoryApi: vi.fn(),
}));

vi.mock("@/adapters/query-api", () => ({
  executeQueryApi: mocks.executeQueryApi,
  fetchQueryHistoryApi: mocks.fetchQueryHistoryApi,
  clearQueryHistoryApi: mocks.clearQueryHistoryApi,
}));

import { useQueryStore } from "@/store/query-store";

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

describe("useQueryStore", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useQueryStore.getState().reset();
  });

  it("handles runQuery success with history update, deduplication, and confirmationRequired/error branches", async () => {
    const h1: QueryHistoryEntry = {
      id: "h1",
      projectId: "p1",
      executedBy: "admin@masihawam.com",
      engine: "postgres",
      sql: "SELECT 1",
      readOnly: true,
      status: "ok",
      durationMs: 2,
      rowCount: 1,
      rowsAffected: 1,
      createdAt: "2026-01-01T00:00:00Z",
    };

    mocks.fetchQueryHistoryApi.mockResolvedValueOnce({ ok: true, items: [h1] });
    await useQueryStore.getState().loadHistory("p1");
    expect(useQueryStore.getState().history).toEqual([h1]);

    // Success on matching historyProjectId replaces duplicate history id
    mocks.executeQueryApi.mockResolvedValueOnce({
      ok: true,
      result: {
        ok: true,
        message: "ok",
        columns: ["a"],
        rows: [[1]],
        rowsAffected: 1,
        truncated: false,
        durationMs: 5,
        commandTag: "SELECT",
        history: h1,
      },
    });
    const r1 = await useQueryStore.getState().runQuery("t1", "p1", {
      sql: "SELECT 1",
      readOnly: true,
      maxRows: 100,
      confirmDestructive: false,
    });
    expect(r1.ok).toBe(true);
    expect(useQueryStore.getState().running.t1).toBe(false);
    expect(useQueryStore.getState().history).toHaveLength(1);

    // Success on different projectId does not touch current history
    mocks.executeQueryApi.mockResolvedValueOnce({
      ok: true,
      result: {
        ok: true,
        message: "ok",
        columns: [],
        rows: [],
        rowsAffected: 0,
        truncated: false,
        durationMs: 1,
        commandTag: "SELECT",
      },
    });
    await useQueryStore.getState().runQuery("t2", "p2", {
      sql: "SELECT 2",
      readOnly: true,
      maxRows: 100,
      confirmDestructive: false,
    });
    expect(useQueryStore.getState().history).toHaveLength(1);

    // confirmationRequired leaves previous result untouched
    mocks.executeQueryApi.mockResolvedValueOnce({
      ok: false,
      confirmationRequired: true,
      message: "confirm",
    });
    await useQueryStore.getState().runQuery("t1", "p1", {
      sql: "DROP TABLE x",
      readOnly: false,
      maxRows: 100,
      confirmDestructive: false,
    });
    expect(useQueryStore.getState().results.t1.ok).toBe(true);

    // Error without confirmationRequired stores failure result
    mocks.executeQueryApi.mockResolvedValueOnce({
      ok: false,
      confirmationRequired: false,
      message: "syntax error",
    });
    await useQueryStore.getState().runQuery("t1", "p1", {
      sql: "BAD",
      readOnly: true,
      maxRows: 100,
      confirmDestructive: false,
    });
    expect(useQueryStore.getState().results.t1.ok).toBe(false);
    expect(useQueryStore.getState().results.t1.message).toBe("syntax error");
  });

  it("handles loadHistory errors, stale sequence cancellation, and clearHistory success/error", async () => {
    const first = deferred<{ ok: true; items: QueryHistoryEntry[] }>();
    const second = deferred<{ ok: false; message: string }>();

    mocks.fetchQueryHistoryApi.mockReturnValueOnce(first.promise);
    const pFirst = useQueryStore.getState().loadHistory("p1");
    mocks.fetchQueryHistoryApi.mockReturnValueOnce(second.promise);
    const pSecond = useQueryStore.getState().loadHistory("p2");

    second.resolve({ ok: false, message: "load failed" });
    await pSecond;
    first.resolve({ ok: true, items: [] });
    await pFirst;

    expect(useQueryStore.getState().historyProjectId).toBe("p2");
    expect(useQueryStore.getState().historyError).toBe("load failed");
    expect(useQueryStore.getState().historyLoading).toBe(false);

    // clearHistory on matching projectId clears history
    mocks.clearQueryHistoryApi.mockResolvedValueOnce({ ok: true });
    expect(await useQueryStore.getState().clearHistory("p2")).toBe(true);
    expect(useQueryStore.getState().history).toEqual([]);
    expect(useQueryStore.getState().historyError).toBeNull();

    // clearHistory on non-matching projectId preserves current project state
    mocks.clearQueryHistoryApi.mockResolvedValueOnce({ ok: true });
    expect(await useQueryStore.getState().clearHistory("other")).toBe(true);

    // clearHistory failure sets historyError and returns false
    mocks.clearQueryHistoryApi.mockResolvedValueOnce({ ok: false, message: "clear failed" });
    expect(await useQueryStore.getState().clearHistory("p2")).toBe(false);
    expect(useQueryStore.getState().historyError).toBe("clear failed");
  });
});
