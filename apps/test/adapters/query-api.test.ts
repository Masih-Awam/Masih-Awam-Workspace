import { afterEach, describe, expect, it, vi } from "vitest";
import { clearQueryHistoryApi, executeQueryApi, fetchQueryHistoryApi } from "@/adapters/query-api";

describe("query-api", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const payload = { sql: "SELECT 1", readOnly: true, maxRows: 100, confirmDestructive: false };

  it("executeQueryApi handles success, specific error codes, generic error, non-object JSON, and network failure", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          ok: true,
          columns: [],
          rows: [],
          rowsAffected: 0,
          truncated: false,
          durationMs: 1,
          commandTag: "SELECT",
        }),
      }),
    );
    const okRes = await executeQueryApi("p1", payload);
    expect(okRes.ok).toBe(true);

    // confirmation_required with reasons array and fallback
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 400,
        json: async () => ({ error: "confirmation_required", reasons: ["DROP TABLE", 123] }),
      }),
    );
    expect(await executeQueryApi("p1", payload)).toEqual({
      ok: false,
      confirmationRequired: true,
      reasons: ["DROP TABLE"],
      message: "Confirm destructive SQL execution.",
    });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 400,
        json: async () => ({ error: "confirmation_required" }),
      }),
    );
    expect(await executeQueryApi("p1", payload)).toEqual({
      ok: false,
      confirmationRequired: true,
      reasons: ["Destructive SQL statement"],
      message: "Confirm destructive SQL execution.",
    });

    for (const [code, expected] of [
      ["no_connection", "Save the project's database connection first before running queries."],
      ["not_installed", "Install the database connector first before running queries."],
      ["empty_sql", "SQL query is empty."],
    ]) {
      vi.stubGlobal(
        "fetch",
        vi.fn().mockResolvedValueOnce({
          ok: false,
          status: 400,
          json: async () => ({ error: code }),
        }),
      );
      expect(await executeQueryApi("p1", payload)).toEqual({ ok: false, message: expected });
    }

    // Non-object JSON & invalid JSON fallback
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 500,
        json: async () => "not-an-object",
      }),
    );
    expect((await executeQueryApi("p1", payload)).ok).toBe(false);

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 500,
        json: async () => {
          throw new Error("bad json");
        },
      }),
    );
    expect((await executeQueryApi("p1", payload)).ok).toBe(false);

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect((await executeQueryApi("p1", payload)).ok).toBe(false);
  });

  it("fetchQueryHistoryApi and clearQueryHistoryApi handle success, HTTP errors, and network failures", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: true,
        json: async () => [],
      }),
    );
    expect(await fetchQueryHistoryApi("p1")).toEqual({ ok: true, items: [] });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 404,
        json: async () => ({ error: "not_found" }),
      }),
    );
    expect((await fetchQueryHistoryApi("p1")).ok).toBe(false);

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 500,
        json: async () => ({ error: 123 }),
      }),
    );
    expect((await fetchQueryHistoryApi("p1")).ok).toBe(false);

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect((await fetchQueryHistoryApi("p1")).ok).toBe(false);

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: true }));
    expect(await clearQueryHistoryApi("p1")).toEqual({ ok: true });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 403,
        json: async () => ({ error: "forbidden" }),
      }),
    );
    expect((await clearQueryHistoryApi("p1")).ok).toBe(false);

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 500,
        json: async () => ({}),
      }),
    );
    expect((await clearQueryHistoryApi("p1")).ok).toBe(false);

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect((await clearQueryHistoryApi("p1")).ok).toBe(false);
  });
});
