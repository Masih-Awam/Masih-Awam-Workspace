// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";

async function loadFreshModule() {
  vi.resetModules();
  return import("@/adapters/desktop-api");
}

describe("desktop-api", () => {
  const originalFetch = globalThis.fetch;

  afterEach(() => {
    globalThis.fetch = originalFetch;
    window.name = "";
    window.history.replaceState({}, "", "/");
    delete window.__mawamDesktop;
    delete window._wails;
    vi.restoreAllMocks();
  });

  it("detects desktop mode from launch query/window name and strips the marker", async () => {
    window.history.replaceState({}, "", "/?mawam_desktop=1");
    const api = await loadFreshModule();
    expect(api.isDesktopMode()).toBe(true);
    api.consumeDesktopLaunchMarker();
    expect(window.location.search).toBe("");
    expect(api.isDesktopMode()).toBe(true);
  });

  it("detects Wails window name and injected environment", async () => {
    window.name = "mawam-desktop";
    let api = await loadFreshModule();
    expect(api.isDesktopMode()).toBe(true);
    window.name = "";
    window._wails = { environment: { OS: "linux" } };
    api = await loadFreshModule();
    expect(api.isDesktopMode()).toBe(true);
  });

  it("validates allowed external HTTP(S) URLs and opens them only through the narrow desktop bridge", async () => {
    window.history.replaceState({}, "", "/?mawam_desktop=1");
    const api = await loadFreshModule();
    const openExternal = vi.fn();
    window.__mawamDesktop = { openExternal };
    expect(api.validateExternalUrl("https://masihawam.com/oidc")).toBe("https://masihawam.com/oidc");
    expect(api.validateExternalUrl("javascript:alert(1)")).toBeNull();
    expect(api.validateExternalUrl("file:///etc/passwd")).toBeNull();
    expect(api.validateExternalUrl("https://user:pass@example.com")).toBeNull();
    expect(api.openExternalUrl("javascript:alert(1)")).toBe(false);
    expect(openExternal).not.toHaveBeenCalled();
    expect(api.openExternalUrl("https://github.com/Masih-Awam/Masih-Awam-Workspace")).toBe(true);
    expect(openExternal).toHaveBeenCalledWith("https://github.com/Masih-Awam/Masih-Awam-Workspace");
  });

  it("starts desktop login via same-origin JSON and waits for the native bridge", async () => {
    window.history.replaceState({}, "", "/?mawam_desktop=1");
    const api = await loadFreshModule();
    const openExternal = vi.fn();
    window.__mawamDesktop = { openExternal };
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ transactionId: "a".repeat(64), browserUrl: "http://localhost:8787/api/v1/auth/desktop/authorize?tx=" + "a".repeat(64) }), { status: 200 }),
    );
    const started = await api.startDesktopLogin("/projects/p1");
    expect(started.transactionId).toHaveLength(64);
    expect(globalThis.fetch).toHaveBeenCalledWith(
      "/api/v1/auth/desktop/start",
      expect.objectContaining({ method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" } }),
    );
    expect(openExternal).toHaveBeenCalledWith(started.browserUrl);

    globalThis.fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ status: "pending" }), { status: 200 }));
    await expect(api.pollDesktopLogin(started.transactionId)).resolves.toEqual({ status: "pending" });
    globalThis.fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ status: "cancelled" }), { status: 200 }));
    await api.cancelDesktopLogin(started.transactionId);
    expect(globalThis.fetch).toHaveBeenCalledWith(
      "/api/v1/auth/desktop/cancel",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("keeps web GitHub OAuth in-tab", async () => {
    const api = await loadFreshModule();
    const assign = vi.fn();
    const originalLocation = window.location;
    Object.defineProperty(window, "location", {
      value: { href: "http://localhost:8787/projects", origin: "http://localhost:8787", search: "", assign },
      configurable: true,
    });
    try {
      await expect(api.beginGitHubOAuth("/projects")).resolves.toBeNull();
      expect(assign).toHaveBeenCalledWith("/api/v1/github/oauth/start?return_to=%2Fprojects");
    } finally {
      Object.defineProperty(window, "location", { value: originalLocation, configurable: true });
    }
  });

  it("routes desktop GitHub OAuth through the system browser handoff", async () => {
    window.history.replaceState({}, "", "/?mawam_desktop=1");
    const api = await loadFreshModule();
    const openExternal = vi.fn();
    window.__mawamDesktop = { openExternal };
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ handoffId: "b".repeat(64), browserUrl: "http://localhost:8787/api/v1/github/desktop/authorize?handoff=" + "b".repeat(64) }), { status: 200 }),
    );
    const started = await api.beginGitHubOAuth("/projects");
    expect(started?.handoffId).toHaveLength(64);
    expect(openExternal).toHaveBeenCalledWith(started?.browserUrl);
  });
});
