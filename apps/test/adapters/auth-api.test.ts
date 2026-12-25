// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchAuthStatus, fetchMe, signOut, startNexusLogin } from "@/adapters/auth-api";

describe("auth-api", () => {
  const originalFetch = globalThis.fetch;

  afterEach(() => {
    globalThis.fetch = originalFetch;
    vi.restoreAllMocks();
  });

  it("fetches Nexus SSO status cleanly", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ sso: true, provider: "nexus", issuer: "http://localhost:8790/oidc", loginUrl: "/api/v1/auth/login" }), { status: 200 }),
    );
    expect(await fetchAuthStatus()).toEqual({
      status: "ok",
      issuer: "http://localhost:8790/oidc",
      loginUrl: "/api/v1/auth/login",
    });
  });

  it("returns unreachable when auth status fails", async () => {
    globalThis.fetch = vi.fn().mockRejectedValue(new Error("offline"));
    expect(await fetchAuthStatus()).toEqual({ status: "unreachable" });
  });

  it("fetches /api/v1/me and handles anonymous or unreachable", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ sub: "u1", email: "a@b.c", name: "A" }), { status: 200 }),
    );
    expect(await fetchMe()).toEqual({ kind: "user", user: { sub: "u1", email: "a@b.c", name: "A" } });

    globalThis.fetch = vi.fn().mockResolvedValue(new Response(null, { status: 401 }));
    expect(await fetchMe()).toEqual({ kind: "anonymous" });

    globalThis.fetch = vi.fn().mockRejectedValue(new Error("down"));
    expect(await fetchMe()).toEqual({ kind: "unreachable" });
  });

  it("returns endSessionUrl on signOut", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ end_session_url: "http://localhost:8790/oidc/session/end" }), { status: 200 }),
    );
    expect(await signOut()).toEqual({ ok: true, endSessionUrl: "http://localhost:8790/oidc/session/end" });
  });

  it("builds safe return_to for startNexusLogin", () => {
    const assign = vi.fn();
    Object.defineProperty(window, "location", { value: { assign }, configurable: true });
    startNexusLogin("https://evil.example");
    expect(assign).toHaveBeenCalledWith("/api/v1/auth/login?return_to=%2Fprojects");
    startNexusLogin("/projects/p1");
    expect(assign).toHaveBeenCalledWith("/api/v1/auth/login?return_to=%2Fprojects%2Fp1");
  });
});
