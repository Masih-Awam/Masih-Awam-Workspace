import { buildGitHubOAuthStartUrl } from "@/domain/github";
import { safeReturnTo } from "@/domain/auth";

interface WailsDesktopBridge {
  openExternal?: (url: string) => void;
}

declare global {
  interface Window {
    __mawamDesktop?: WailsDesktopBridge;
    _wails?: { environment?: { OS?: string }; invoke?: (message: string) => void };
    webkit?: { messageHandlers?: { external?: { postMessage: (message: string) => void } } };
    chrome?: { webview?: { postMessage: (message: string) => void } };
  }
}

let cachedDesktopMode: boolean | null = null;

/** True only inside the native Wails desktop WebView (never a surrounding browser tab). */
export function isDesktopMode(): boolean {
  if (cachedDesktopMode === true) return true;
  if (typeof window === "undefined") return false;
  const params = new URLSearchParams(window.location.search);
  if (params.get("mawam_desktop") === "1") {
    cachedDesktopMode = true;
    return true;
  }
  if (window.name === "mawam-desktop") {
    cachedDesktopMode = true;
    return true;
  }
  const wails = window._wails;
  if (wails?.environment?.OS || typeof wails?.invoke === "function") {
    cachedDesktopMode = true;
    return true;
  }
  if (cachedDesktopMode === null) cachedDesktopMode = false;
  return cachedDesktopMode;
}

/** Reads and removes the one-time desktop launch query marker. */
export function consumeDesktopLaunchMarker(): void {
  if (typeof window === "undefined") return;
  const url = new URL(window.location.href);
  if (url.searchParams.get("mawam_desktop") !== "1") return;
  cachedDesktopMode = true;
  url.searchParams.delete("mawam_desktop");
  window.history.replaceState(window.history.state, "", `${url.pathname}${url.search}${url.hash}`);
}

/** Waits for the native main-frame bridge injected after the WebView finishes loading. */
export async function waitForDesktopBridge(timeoutMs = 2500): Promise<boolean> {
  if (!isDesktopMode()) return false;
  if (window.__mawamDesktop && typeof window.__mawamDesktop.openExternal === "function") return true;
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    await new Promise((resolve) => setTimeout(resolve, 50));
    if (window.__mawamDesktop && typeof window.__mawamDesktop.openExternal === "function") return true;
  }
  return false;
}

/**
 * Wails queues ExecJS until its runtime reports ready. We intentionally do not
 * load the generic Wails runtime module, so the trusted SPA sends the reserved
 * main-frame ready signal itself to flush the narrow desktop bridge we queued.
 */
export function signalWailsRuntimeReady(): void {
  if (!isDesktopMode()) return;
  const message = "wails:runtime:ready";
  try {
    window.webkit?.messageHandlers?.external?.postMessage(message);
  } catch {
    // ignore unavailable platform bridge
  }
  try {
    window.chrome?.webview?.postMessage(message);
  } catch {
    // ignore unavailable platform bridge
  }
}

export function validateExternalUrl(raw: string): string | null {
  try {
    const url = new URL(raw);
    if (url.protocol !== "http:" && url.protocol !== "https:") return null;
    if (!url.host || url.username || url.password) return null;
    if (raw.length > 2048) return null;
    return url.href;
  } catch {
    return null;
  }
}

/** Opens an allowed HTTP(S) URL in the system browser on desktop, or a browser tab on web. */
export function openExternalUrl(raw: string): boolean {
  const url = validateExternalUrl(raw);
  if (!url) return false;
  if (isDesktopMode()) {
    const bridge = window.__mawamDesktop;
    if (!bridge || typeof bridge.openExternal !== "function") return false;
    bridge.openExternal(url);
    return true;
  }
  window.open(url, "_blank", "noopener,noreferrer");
  return true;
}

/** Opens a same-origin Studio destination in the window, or an external HTTP(S) URL in the system browser. */
export function openAppDestination(raw: string): boolean {
  try {
    const url = new URL(raw, window.location.href);
    if (url.origin === window.location.origin) {
      if (isDesktopMode()) {
        window.location.assign(`${url.pathname}${url.search}${url.hash}`);
        return true;
      }
      window.open(url.href, "_blank", "noopener,noreferrer");
      return true;
    }
    return openExternalUrl(url.href);
  } catch {
    return false;
  }
}

export interface DesktopLoginStart {
  transactionId: string;
  browserUrl: string;
}

export type DesktopLoginStatus = "pending" | "complete" | "error" | "cancelled" | "expired";

async function postJson<T>(path: string, body: unknown, signal?: AbortSignal): Promise<T> {
  const res = await fetch(path, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    signal,
  });
  const text = await res.text();
  let parsed: Record<string, unknown> = {};
  if (text) {
    try {
      parsed = JSON.parse(text) as Record<string, unknown>;
    } catch {
      parsed = {};
    }
  }
  if (!res.ok) {
    const detail =
      (typeof parsed.detail === "string" && parsed.detail) ||
      (typeof parsed.message === "string" && parsed.message) ||
      `Request failed (${res.status})`;
    throw new Error(detail);
  }
  return parsed as T;
}

export async function startDesktopLogin(returnTo: string, signal?: AbortSignal): Promise<DesktopLoginStart> {
  const safeReturn = safeReturnTo(returnTo);
  const result = await postJson<{ transactionId?: unknown; browserUrl?: unknown }>(
    "/api/v1/auth/desktop/start",
    { returnTo: safeReturn },
    signal,
  );
  if (typeof result.transactionId !== "string" || typeof result.browserUrl !== "string") {
    throw new Error("Desktop sign-in could not be started.");
  }
  await waitForDesktopBridge();
  if (!openExternalUrl(result.browserUrl)) {
    await cancelDesktopLogin(result.transactionId).catch(() => {});
    throw new Error("Could not open the system browser for sign-in.");
  }
  return { transactionId: result.transactionId, browserUrl: result.browserUrl };
}

export async function pollDesktopLogin(transactionId: string, signal?: AbortSignal): Promise<{ status: DesktopLoginStatus; error?: string }> {
  return postJson<{ status: DesktopLoginStatus; error?: string }>(
    "/api/v1/auth/desktop/status",
    { transactionId },
    signal,
  );
}

export async function cancelDesktopLogin(transactionId: string): Promise<void> {
  await postJson("/api/v1/auth/desktop/cancel", { transactionId });
}

export interface DesktopGitHubStart {
  handoffId: string;
  browserUrl: string;
}

export type DesktopGitHubStatus = "pending" | "complete" | "error" | "cancelled" | "expired";

export async function startDesktopGitHubAuth(returnTo: string, signal?: AbortSignal): Promise<DesktopGitHubStart> {
  const result = await postJson<{ handoffId?: unknown; browserUrl?: unknown }>(
    "/api/v1/github/desktop/start",
    { returnTo: safeReturnTo(returnTo) },
    signal,
  );
  if (typeof result.handoffId !== "string" || typeof result.browserUrl !== "string") {
    throw new Error("GitHub authorization could not be started.");
  }
  await waitForDesktopBridge();
  if (!openExternalUrl(result.browserUrl)) {
    await cancelDesktopGitHubAuth(result.handoffId).catch(() => {});
    throw new Error("Could not open the system browser for GitHub authorization.");
  }
  return { handoffId: result.handoffId, browserUrl: result.browserUrl };
}

export async function pollDesktopGitHubAuth(handoffId: string, signal?: AbortSignal): Promise<{ status: DesktopGitHubStatus; error?: string }> {
  return postJson<{ status: DesktopGitHubStatus; error?: string }>(
    "/api/v1/github/desktop/status",
    { handoffId },
    signal,
  );
}

export async function cancelDesktopGitHubAuth(handoffId: string): Promise<void> {
  await postJson("/api/v1/github/desktop/cancel", { handoffId });
}

/** Starts GitHub App OAuth: web navigates in-tab, desktop opens the system browser handoff. */
export async function beginGitHubOAuth(returnTo: string): Promise<DesktopGitHubStart | null> {
  if (!isDesktopMode()) {
    window.location.assign(buildGitHubOAuthStartUrl(returnTo));
    return null;
  }
  return startDesktopGitHubAuth(returnTo);
}

/** Installs click/submit/popup guards so external links and popups in desktop stay on the first-party origin or system browser. */
export function installDesktopGuards(): void {
  if (typeof window === "undefined" || !isDesktopMode()) return;
  document.addEventListener(
    "click",
    (event) => {
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      const target = event.target instanceof Element ? event.target : event.target instanceof Node ? event.target.parentElement : null;
      const anchor = target?.closest("a[href]");
      if (!(anchor instanceof HTMLAnchorElement)) return;
      const href = anchor.getAttribute("href");
      if (!href || href.startsWith("#") || href.toLowerCase().startsWith("javascript:")) return;
      if (anchor.hasAttribute("download") && (href.startsWith("blob:") || href.startsWith("data:"))) return;
      let url: URL;
      try {
        url = new URL(href, window.location.href);
      } catch {
        event.preventDefault();
        return;
      }
      if (url.origin === window.location.origin) {
        if (anchor.target && anchor.target.toLowerCase() === "_blank") {
          event.preventDefault();
          window.location.assign(`${url.pathname}${url.search}${url.hash}`);
        }
        return;
      }
      event.preventDefault();
      if (url.protocol === "http:" || url.protocol === "https:") openExternalUrl(url.href);
    },
    true,
  );
  document.addEventListener(
    "submit",
    (event) => {
      const form = event.target;
      if (!(form instanceof HTMLFormElement)) return;
      const action = form.getAttribute("action");
      if (!action) return;
      try {
        const url = new URL(action, window.location.href);
        if (url.origin !== window.location.origin) event.preventDefault();
      } catch {
        event.preventDefault();
      }
    },
    true,
  );
  window.open = ((raw?: string | URL) => {
    if (!raw) return null;
    try {
      const url = new URL(String(raw), window.location.href);
      if (url.origin === window.location.origin) {
        window.location.assign(`${url.pathname}${url.search}${url.hash}`);
        return null;
      }
      if (url.protocol === "http:" || url.protocol === "https:") openExternalUrl(url.href);
    } catch {
      // Invalid URL: drop the popup.
    }
    return null;
  }) as typeof window.open;
}
