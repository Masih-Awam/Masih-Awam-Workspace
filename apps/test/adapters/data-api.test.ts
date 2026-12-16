import { afterEach, describe, expect, it, vi } from "vitest";
import { applyTables, callData, fetchConnection, fetchDatabaseSchemas, forgetConnection, saveConnection } from "../../src/adapters/data-api";
import { defaultConnection, type DbConnection } from "../../src/domain/database";

const connection: DbConnection = { ...defaultConnection("postgres"), host: "shared-postgres", database: "shared", username: "postgres", schema: "billing" };

function answer(status: number, body?: unknown) {
  return vi.fn().mockResolvedValue({ ok: status >= 200 && status < 300, status, json: () => (body === undefined ? Promise.reject(new Error("no body")) : Promise.resolve(body)) });
}

afterEach(() => vi.unstubAllGlobals());

describe("saveConnection", () => {
  it("sends the whole connection, password included, to the project's own address", async () => {
    const fetchMock = answer(200, { engine: "postgres", database: "shared", hasPassword: true });
    vi.stubGlobal("fetch", fetchMock);
    const result = await saveConnection("shared-data", connection, "s3cret");
    expect(result).toMatchObject({ ok: true, value: { hasPassword: true } });
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/projects/shared-data/connection");
    expect(init.method).toBe("PUT");
    expect(init.headers).toEqual({ "Content-Type": "application/json" });
    expect(JSON.parse(init.body as string)).toMatchObject({ engine: "postgres", host: "shared-postgres", password: "s3cret", schema: "billing" });
  });

  it("escapes the project id", async () => {
    const fetchMock = answer(200, { engine: "postgres", database: "d", hasPassword: false });
    vi.stubGlobal("fetch", fetchMock);
    await saveConnection("../x", connection, "");
    expect((fetchMock.mock.calls[0] as [string])[0]).toBe("/api/v1/projects/..%2Fx/connection");
  });

  it("explains why it failed", async () => {
    vi.stubGlobal("fetch", answer(503, { error: "sandbox_unavailable" }));
    expect(await saveConnection("p", connection, "")).toEqual({ ok: false, problem: "sandbox", message: expect.stringMatching(/sandbox is unavailable/) });
    vi.stubGlobal("fetch", answer(401, { error: "unauthenticated" }));
    expect(await saveConnection("p", connection, "")).toMatchObject({ ok: false, problem: "session" });
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network")));
    expect(await saveConnection("p", connection, "")).toMatchObject({ ok: false, problem: "failed" });
  });
});

describe("fetchConnection", () => {
  it("reads who it points at without caching", async () => {
    const fetchMock = answer(200, { engine: "postgres", host: "shared-postgres", database: "shared", hasPassword: true });
    vi.stubGlobal("fetch", fetchMock);
    expect(await fetchConnection("p")).toMatchObject({ ok: true, value: { host: "shared-postgres" } });
    expect((fetchMock.mock.calls[0] as [string, RequestInit])[1].cache).toBe("no-store");
  });
  it("says when nothing is saved, and tolerates an answer without a body", async () => {
    vi.stubGlobal("fetch", answer(409, { error: "no_connection" }));
    expect(await fetchConnection("p")).toMatchObject({ ok: false, problem: "no-connection" });
    vi.stubGlobal("fetch", answer(500));
    expect(await fetchConnection("p")).toMatchObject({ ok: false, problem: "failed" });
  });
});

describe("callData", () => {
  it("posts the operation as JSON and parses the rows", async () => {
    const fetchMock = answer(200, { ok: true, exists: true, writable: true, total: 1, columns: [{ name: "Name", type: "text" }], rows: [["Peru"]] });
    vi.stubGlobal("fetch", fetchMock);
    const call = await callData("shared-data", { action: "list", table: "Country", limit: 50, offset: 0, search: "pe" });
    expect(call).toMatchObject({ ok: true, value: { ok: true, data: { total: 1, rows: [["Peru"]] } } });
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/projects/shared-data/data");
    expect(JSON.parse(init.body as string)).toEqual({ action: "list", table: "Country", limit: 50, offset: 0, search: "pe" });
  });
  it("never sends credentials or SQL", async () => {
    const fetchMock = answer(200, { ok: true });
    vi.stubGlobal("fetch", fetchMock);
    await callData("p", { action: "insert", table: "Country", values: { Name: "Peru" } });
    const sent = (fetchMock.mock.calls[0] as [string, RequestInit])[1].body as string;
    expect(sent).not.toMatch(/password|"connection"|"schema"|CREATE TABLE|INSERT INTO/i);
  });
  it("tells a missing connection from an uninstalled connector", async () => {
    vi.stubGlobal("fetch", answer(409, { error: "no_connection" }));
    expect(await callData("p", { action: "table", table: "T" })).toMatchObject({ ok: false, problem: "no-connection" });
    vi.stubGlobal("fetch", answer(409, { error: "not_installed" }));
    expect(await callData("p", { action: "table", table: "T" })).toMatchObject({ ok: false, problem: "not-installed" });
  });
});

describe("applyTables", () => {
  it("sends the table model with the dryRun flag and parses the plan", async () => {
    const fetchMock = answer(200, { ok: true, message: "1 table will be created.", statements: [{ table: "Country", action: "create table", sql: "CREATE TABLE ..." }] });
    vi.stubGlobal("fetch", fetchMock);
    const call = await applyTables("shared-data", [{ name: "Country", columns: [] }], true);
    expect(call).toMatchObject({ ok: true, value: { ok: true, applied: false, statements: [{ table: "Country" }] } });
    expect(JSON.parse((fetchMock.mock.calls[0] as [string, RequestInit])[1].body as string)).toEqual({ action: "apply", tables: [{ name: "Country", columns: [] }], dryRun: true });
  });
});

describe("forgetConnection", () => {
  it("asks the backend to forget, and never throws", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 204 });
    vi.stubGlobal("fetch", fetchMock);
    await forgetConnection("p1");
    expect(fetchMock.mock.calls[0]).toMatchObject(["/api/v1/projects/p1/connection", { method: "DELETE" }]);
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network")));
    await expect(forgetConnection("p1")).resolves.toBeUndefined();
  });
});

describe("fetchConnection/callData/fetchDatabaseSchemas edge branches", () => {
  it("handles network failures and fetchDatabaseSchemas success/error branches", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await fetchConnection("p1")).toMatchObject({ ok: false, problem: "failed" });

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await callData("p1", { action: "list", table: "T" })).toMatchObject({ ok: false, problem: "failed" });

    // fetchDatabaseSchemas: post error, !body.ok with custom message, !body.ok fallback, success with/without schemas array
    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await fetchDatabaseSchemas("p1")).toMatchObject({ ok: false, problem: "failed" });

    vi.stubGlobal("fetch", answer(200, { ok: false, message: "denied" }));
    expect(await fetchDatabaseSchemas("p1")).toEqual({ ok: false, problem: "failed", message: "denied" });

    vi.stubGlobal("fetch", answer(200, null));
    expect(await fetchDatabaseSchemas("p1")).toMatchObject({ ok: false, problem: "failed" });

    vi.stubGlobal("fetch", answer(200, { ok: true, schemas: ["public", 123] }));
    expect(await fetchDatabaseSchemas("p1")).toEqual({ ok: true, value: ["public"] });

    vi.stubGlobal("fetch", answer(200, { ok: true }));
    expect(await fetchDatabaseSchemas("p1")).toEqual({ ok: true, value: [] });

    // Error JSON without 'error' field, invalid connection info, and applyTables with schema + failure
    vi.stubGlobal("fetch", answer(500, {}));
    expect(await fetchConnection("p1")).toMatchObject({ ok: false, problem: "failed" });
    vi.stubGlobal("fetch", answer(200, "not-an-info-object"));
    expect(await saveConnection("p1", { engine: "sqlite", host: "", port: 0, database: "a.db", username: "", ssl: { mode: "disable", files: {}, trustServerCertificate: false, hostNameInCertificate: "", serverDn: "" } }, "")).toMatchObject({ ok: false, problem: "failed" });
    vi.stubGlobal("fetch", answer(200, "not-an-info-object"));
    expect(await fetchConnection("p1")).toMatchObject({ ok: false, problem: "failed" });

    vi.stubGlobal("fetch", answer(200, { ok: true, message: "ok", statements: [] }));
    expect((await applyTables("p1", [], false, "analytics")).ok).toBe(true);
    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect((await applyTables("p1", [], false)).ok).toBe(false);
  });
});
