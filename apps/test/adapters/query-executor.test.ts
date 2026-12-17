import { afterEach, describe, expect, it, vi } from "vitest";
import { executeQuery } from "@/adapters/query-executor";
import type { QueryExecutionRequest } from "@/domain/run";

const qReq = (overrides: Partial<QueryExecutionRequest> = {}): QueryExecutionRequest => ({
  targetProjectId: "p1",
  targetProjectName: "App",
  engine: "postgres",
  sql: "x",
  params: [],
  readOnly: true,
  ...overrides,
});

describe("executeQuery", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("maps columns, booleans, nulls, and optional fields on success", async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        ok: true,
        columns: [
          { name: "id", type: "int" },
          { name: "active", type: "boolean" },
          { name: "flag", type: "bool" },
          { name: "note", type: "text" },
        ],
        rows: [["1", "True", "false", undefined as unknown as null]],
        rowsAffected: 1,
        truncated: true,
        durationMs: 12,
      }),
    });
    vi.stubGlobal("fetch", fetchMock);

    const res = await executeQuery(
      qReq({
        targetProjectId: "p 1",
        sql: "SELECT 1",
        schema: "public",
        readOnly: true,
        maxRows: 50,
      }),
    );

    expect(res).toEqual({
      ok: true,
      rows: [{ id: "1", active: true, flag: false, note: null }],
      count: 1,
      rowsAffected: 1,
      truncated: true,
      durationMs: 12,
    });
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/projects/p%201/query",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("handles defaults, HTTP errors, invalid JSON, and thrown errors", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: true,
        json: async () => ({ ok: true }),
      }),
    );
    expect(await executeQuery(qReq({ sql: "SELECT 1", readOnly: false }))).toEqual({
      ok: true,
      rows: [],
      count: 0,
      rowsAffected: 0,
      truncated: false,
      durationMs: 0,
    });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 400,
        json: async () => ({ ok: false, message: "bad sql" }),
      }),
    );
    expect(await executeQuery(qReq())).toEqual({ ok: false, message: "bad sql" });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 502,
        json: async () => ({ ok: false, error: "bad_gateway" }),
      }),
    );
    expect(await executeQuery(qReq())).toEqual({ ok: false, message: "bad_gateway" });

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
    expect(await executeQuery(qReq())).toEqual({ ok: false, message: "Database query failed (HTTP 500)." });

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("timeout")));
    expect(await executeQuery(qReq())).toEqual({ ok: false, message: "timeout" });

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce("nope"));
    expect(await executeQuery(qReq())).toEqual({ ok: false, message: "Database query failed." });
  });
});
