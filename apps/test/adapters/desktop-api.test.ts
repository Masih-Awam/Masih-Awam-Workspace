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
    expect(api.validateExternalUrl("https://masihawam.com/oidc/device")).toBe("https://masihawam.com/oidc/device");
    expect(api.validateExternalUrl("javascript:alert(1)")).toBeNull();
    expect(api.validateExternalUrl("file:///etc/passwd")).toBeNull();
    expect(api.validateExternalUrl("https://user:pass@example.com")).toBeNull();
    expect(api.openExternalUrl("javascript:alert(1)")).toBe(false);
    expect(openExternal).not.toHaveBeenCalled();
    expect(api.openExternalUrl("https://masihawam.com/oidc/device")).toBe(true);
    expect(openExternal).toHaveBeenCalledWith("https://masihawam.com/oidc/device");
  });

  it("waits for the native desktop bridge to expose the narrow opener", async () => {
    window.history.replaceState({}, "", "/?mawam_desktop=1");
    const api = await loadFreshModule();
    expect(await api.waitForDesktopBridge(5)).toBe(false);
    window.__mawamDesktop = { openExternal: vi.fn() };
    expect(await api.waitForDesktopBridge(50)).toBe(true);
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

  it("does not expose legacy desktop authorization-code login helpers", async () => {
    const api = await loadFreshModule();
    expect("startDesktopLogin" in api).toBe(false);
    expect("pollDesktopLogin" in api).toBe(false);
    expect("cancelDesktopLogin" in api).toBe(false);
  });
});
