import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchConnectors, installConnector, skipConnector } from "../../src/adapters/connectors-api";

function answer(status: number, body?: unknown) {
  return vi.fn().mockResolvedValue({ ok: status >= 200 && status < 300, status, json: () => Promise.resolve(body) });
}

const item = { engine: "postgres", name: "PostgreSQL", driver: "pgx", bundled: "5.13.0", installed: "5.13.0", update: false, skipped: false };

afterEach(() => vi.unstubAllGlobals());

describe("connectors api", () => {
  it("lists the connectors without caching", async () => {
    const fetchMock = answer(200, [item]);
    vi.stubGlobal("fetch", fetchMock);
    expect(await fetchConnectors()).toEqual({ ok: true, items: [item] });
    expect(fetchMock.mock.calls[0]).toEqual(["/api/v1/connectors", { cache: "no-store" }]);
  });

  it("explains why the list failed", async () => {
    vi.stubGlobal("fetch", answer(503));
    expect(await fetchConnectors()).toEqual({ ok: false, message: expect.stringMatching(/sandbox is not running/) });
    vi.stubGlobal("fetch", answer(401));
    expect(await fetchConnectors()).toEqual({ ok: false, message: expect.stringMatching(/Sign in/) });
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network")));
    expect(await fetchConnectors()).toEqual({ ok: false, message: expect.stringMatching(/backend/) });
  });

  it("installs and skips with a JSON POST to the engine's own address", async () => {
    const fetchMock = answer(200, item);
    vi.stubGlobal("fetch", fetchMock);
    expect(await installConnector("postgres")).toEqual({ ok: true, item });
    expect(await skipConnector("postgres")).toEqual({ ok: true, item });
    const [install, skip] = fetchMock.mock.calls as [string, RequestInit][];
    expect(install[0]).toBe("/api/v1/connectors/postgres/install");
    expect(skip[0]).toBe("/api/v1/connectors/postgres/skip");
    for (const [, init] of [install, skip]) {
      expect(init.method).toBe("POST");
      expect(init.headers).toEqual({ "Content-Type": "application/json" });
    }
  });

  it("escapes the engine in the address", async () => {
    const fetchMock = answer(200, item);
    vi.stubGlobal("fetch", fetchMock);
    await installConnector("../../x");
    expect((fetchMock.mock.calls[0] as [string])[0]).toBe("/api/v1/connectors/..%2F..%2Fx/install");
  });

  it("never reports success for a refusal or a malformed answer", async () => {
    vi.stubGlobal("fetch", answer(409));
    expect((await skipConnector("postgres")).ok).toBe(false);
    vi.stubGlobal("fetch", answer(200, { nope: true }));
    expect((await installConnector("postgres")).ok).toBe(false);
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network")));
    expect((await installConnector("postgres")).ok).toBe(false);
  });
});
