import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchMe, signIn, signOut } from "../../src/adapters/auth-api";

function respond(status: number, body?: unknown) {
  return vi.fn().mockResolvedValue({
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  });
}

afterEach(() => vi.unstubAllGlobals());

describe("auth api", () => {
  it("sends the login as JSON to /api/v1/login", async () => {
    const fetchMock = respond(204);
    vi.stubGlobal("fetch", fetchMock);
    expect(await signIn("a@b.co", "pw")).toBe("ok");
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/login");
    expect(init.method).toBe("POST");
    expect(init.headers).toEqual({ "Content-Type": "application/json" });
    expect(JSON.parse(init.body as string)).toEqual({ email: "a@b.co", password: "pw" });
  });

  it("reports a refused login and a dead server differently", async () => {
    vi.stubGlobal("fetch", respond(401));
    expect(await signIn("a@b.co", "bad")).toBe("invalid");
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network")));
    expect(await signIn("a@b.co", "pw")).toBe("error");
  });

  it("reads /api/v1/me without caching it", async () => {
    const fetchMock = respond(200, { email: "a@b.co", name: "A" });
    vi.stubGlobal("fetch", fetchMock);
    expect(await fetchMe()).toEqual({ kind: "user", user: { email: "a@b.co", name: "A" } });
    expect((fetchMock.mock.calls[0] as [string, RequestInit])[1].cache).toBe("no-store");
  });

  it("tells anonymous from unreachable", async () => {
    vi.stubGlobal("fetch", respond(401));
    expect(await fetchMe()).toEqual({ kind: "anonymous" });
    vi.stubGlobal("fetch", respond(500));
    expect(await fetchMe()).toEqual({ kind: "unreachable" });
    vi.stubGlobal("fetch", respond(200, { nope: true }));
    expect(await fetchMe()).toEqual({ kind: "unreachable" });
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network")));
    expect(await fetchMe()).toEqual({ kind: "unreachable" });
  });

  it("posts the logout as JSON and reports whether the server confirmed it", async () => {
    const fetchMock = respond(204);
    vi.stubGlobal("fetch", fetchMock);
    expect(await signOut()).toBe(true);
    expect((fetchMock.mock.calls[0] as [string, RequestInit])[0]).toBe("/api/v1/logout");
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network")));
    expect(await signOut()).toBe(false);
  });
});
