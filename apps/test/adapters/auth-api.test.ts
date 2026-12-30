// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  DeviceAuthError,
  cancelDevicePairing,
  fetchAuthStatus,
  fetchMe,
  pollDevicePairing,
  signOut,
  startDevicePairing,
} from "@/adapters/auth-api";

describe("auth-api", () => {
  const originalFetch = globalThis.fetch;

  afterEach(() => {
    globalThis.fetch = originalFetch;
    vi.restoreAllMocks();
  });

  it("fetches single built-in device pairing status cleanly", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          sso: true,
          provider: "nexus",
          issuer: "https://masihawam.com/oidc",
          configured: true,
          authMethod: "device_authorization",
          available: true,
          httpsRequired: false,
          device: { available: true, startUrl: "/api/v1/auth/device/start" },
        }),
        { status: 200 },
      ),
    );
    expect(await fetchAuthStatus()).toEqual({
      status: "ok",
      issuer: "https://masihawam.com/oidc",
      available: true,
      httpsRequired: false,
    });
  });

  it("reports HTTPS-required unavailable status with actionable message", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          sso: true,
          provider: "nexus",
          issuer: "https://masihawam.com/oidc",
          authMethod: "device_authorization",
          available: false,
          httpsRequired: true,
          message: "Sign-in requires HTTPS.",
        }),
        { status: 200 },
      ),
    );
    expect(await fetchAuthStatus()).toEqual({
      status: "ok",
      issuer: "https://masihawam.com/oidc",
      available: false,
      httpsRequired: true,
      message: "Sign-in requires HTTPS.",
    });
  });

  it("returns unreachable when auth status fails", async () => {
    globalThis.fetch = vi.fn().mockRejectedValue(new Error("offline"));
    expect(await fetchAuthStatus()).toEqual({ status: "unreachable" });
  });

  it("starts device pairing with a safe return_to and desktop flag", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          transactionId: "a".repeat(64),
          userCode: "ABCD-EFGH",
          verificationUri: "https://masihawam.com/oidc/device",
          verificationUriComplete: "https://masihawam.com/oidc/device?user_code=ABCD-EFGH",
          expiresAt: "2026-12-30T12:10:00Z",
          expiresIn: 600,
          interval: 5,
          returnTo: "/projects/p1",
          desktop: true,
        }),
        { status: 200 },
      ),
    );
    const started = await startDevicePairing("/projects/p1", true);
    expect(started).toEqual({
      transactionId: "a".repeat(64),
      userCode: "ABCD-EFGH",
      verificationUri: "https://masihawam.com/oidc/device",
      verificationUriComplete: "https://masihawam.com/oidc/device?user_code=ABCD-EFGH",
      expiresAt: "2026-12-30T12:10:00Z",
      expiresIn: 600,
      interval: 5,
      returnTo: "/projects/p1",
      desktop: true,
    });
    expect(globalThis.fetch).toHaveBeenCalledWith(
      "/api/v1/auth/device/start",
      expect.objectContaining({
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ returnTo: "/projects/p1", desktop: true }),
      }),
    );

    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          transactionId: "tx",
          userCode: "CODE",
          verificationUri: "https://masihawam.com/oidc/device",
          expiresAt: "2026-12-30T12:10:00Z",
          expiresIn: 600,
          interval: 5,
          returnTo: "/projects",
          desktop: false,
        }),
        { status: 200 },
      ),
    );
    await startDevicePairing("https://evil.example", false);
    expect(globalThis.fetch).toHaveBeenCalledWith(
      "/api/v1/auth/device/start",
      expect.objectContaining({ body: JSON.stringify({ returnTo: "/projects", desktop: false }) }),
    );
  });

  it("rejects unsafe or malformed device start payloads", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          transactionId: "tx",
          userCode: "CODE",
          verificationUri: "javascript:alert(1)",
          expiresAt: "2026-12-30T12:10:00Z",
          expiresIn: 600,
          interval: 5,
        }),
        { status: 200 },
      ),
    );
    await expect(startDevicePairing("/projects", false)).rejects.toBeInstanceOf(DeviceAuthError);
  });

  it("maps problem responses to typed device errors", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ code: "pairing_binding_invalid", detail: "wrong browser" }), { status: 403 }),
    );
    await expect(pollDevicePairing("a".repeat(64))).rejects.toMatchObject({
      code: "pairing_binding_invalid",
      status: 403,
      message: "wrong browser",
    });
  });

  it("parses bounded pending and complete poll statuses", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ status: "pending", retryAfter: 7 }), { status: 200 }));
    await expect(pollDevicePairing("a".repeat(64))).resolves.toEqual({ status: "pending", retryAfter: 7 });
    expect(globalThis.fetch).toHaveBeenCalledWith(
      "/api/v1/auth/device/status",
      expect.objectContaining({ method: "POST", body: JSON.stringify({ transactionId: "a".repeat(64) }) }),
    );

    globalThis.fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ status: "complete", returnTo: "/projects/p2" }), { status: 200 }));
    await expect(pollDevicePairing("a".repeat(64))).resolves.toEqual({ status: "complete", returnTo: "/projects/p2" });

    globalThis.fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ status: "denied", error: "access_denied" }), { status: 200 }));
    await expect(pollDevicePairing("a".repeat(64))).resolves.toEqual({ status: "denied", error: "access_denied" });

    globalThis.fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ status: "expired" }), { status: 200 }));
    await expect(pollDevicePairing("a".repeat(64))).resolves.toEqual({ status: "expired" });
  });

  it("cancels device pairing via same-origin JSON", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ status: "cancelled" }), { status: 200 }));
    await cancelDevicePairing("a".repeat(64));
    expect(globalThis.fetch).toHaveBeenCalledWith(
      "/api/v1/auth/device/cancel",
      expect.objectContaining({ method: "POST", body: JSON.stringify({ transactionId: "a".repeat(64) }) }),
    );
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

  it("signs out locally without expecting an upstream end-session redirect", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ ok: true }), { status: 200 }));
    expect(await signOut()).toEqual({ ok: true });
    expect(globalThis.fetch).toHaveBeenCalledWith(
      "/api/v1/logout",
      expect.objectContaining({ method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" }),
    );
  });
});
