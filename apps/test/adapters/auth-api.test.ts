import { afterEach, describe, expect, it, vi } from "vitest";
import { checkEmail, fetchAuthStatus, fetchMe, setupAdmin, signIn, signOut } from "../../src/adapters/auth-api";

function respond(status: number, body?: unknown) {
  return vi.fn().mockResolvedValue({
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  });
}

afterEach(() => vi.unstubAllGlobals());

describe("auth api", () => {
  it("reads /api/v1/auth/status without caching and reports unreachable on error", async () => {
    const fetchMock = respond(200, { setupRequired: true });
    vi.stubGlobal("fetch", fetchMock);
    expect(await fetchAuthStatus()).toEqual({ status: "ok", setupRequired: true });
    expect((fetchMock.mock.calls[0] as [string, RequestInit])[0]).toBe("/api/v1/auth/status");
    expect((fetchMock.mock.calls[0] as [string, RequestInit])[1].cache).toBe("no-store");

    vi.stubGlobal("fetch", respond(500));
    expect(await fetchAuthStatus()).toEqual({ status: "unreachable" });
    vi.stubGlobal("fetch", respond(200, { malformed: true }));
    expect(await fetchAuthStatus()).toEqual({ status: "unreachable" });
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network")));
    expect(await fetchAuthStatus()).toEqual({ status: "unreachable" });
  });

  it("checks whether initial setup is needed via /api/v1/auth/check-email", async () => {
    const fetchMock = respond(200, { email: "owner@example.com", setupRequired: true });
    vi.stubGlobal("fetch", fetchMock);
    expect(await checkEmail("owner@example.com")).toEqual({
      kind: "ok",
      email: "owner@example.com",
      setupRequired: true,
    });
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/auth/check-email");
    expect(init.method).toBe("POST");
    expect(JSON.parse(init.body as string)).toEqual({ email: "owner@example.com" });

    vi.stubGlobal("fetch", respond(422));
    expect(await checkEmail("bad")).toEqual({ kind: "invalid" });
    vi.stubGlobal("fetch", respond(429));
    expect(await checkEmail("a@b.co")).toEqual({ kind: "limited" });
    vi.stubGlobal("fetch", respond(404));
    expect(await checkEmail("a@b.co")).toEqual({ kind: "wrongServer" });
    vi.stubGlobal("fetch", respond(500));
    expect(await checkEmail("a@b.co")).toEqual({ kind: "error" });
    vi.stubGlobal("fetch", respond(200, { malformed: true }));
    expect(await checkEmail("a@b.co")).toEqual({ kind: "error" });
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network")));
    expect(await checkEmail("a@b.co")).toEqual({ kind: "error" });
  });

  it("submits initial setup to /api/v1/auth/setup and surfaces validation detail", async () => {
    const fetchMock = respond(204);
    vi.stubGlobal("fetch", fetchMock);
    expect(await setupAdmin("owner@example.com", "StrongPassw0rd!", "StrongPassw0rd!")).toEqual({ outcome: "ok" });
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/auth/setup");
    expect(init.method).toBe("POST");
    expect(JSON.parse(init.body as string)).toEqual({
      email: "owner@example.com",
      password: "StrongPassw0rd!",
      confirmPassword: "StrongPassw0rd!",
    });

    vi.stubGlobal("fetch", respond(422, { detail: "Passwords do not match." }));
    expect(await setupAdmin("owner@example.com", "StrongPassw0rd!", "Other")).toEqual({
      outcome: "invalid",
      detail: "Passwords do not match.",
    });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, status: 422, json: () => Promise.reject(new Error("bad json")) }));
    expect(await setupAdmin("owner@example.com", "x", "x")).toEqual({ outcome: "invalid" });
    vi.stubGlobal("fetch", respond(409));
    expect(await setupAdmin("owner@example.com", "StrongPassw0rd!", "StrongPassw0rd!")).toEqual({ outcome: "conflict" });
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network")));
    expect(await setupAdmin("owner@example.com", "StrongPassw0rd!", "StrongPassw0rd!")).toEqual({ outcome: "error" });
  });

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
