import { parseUser, type User } from "@/domain/auth";

/** The session lives in an HttpOnly cookie the backend sets, so none of these calls handle a credential token. */
export type MeResult = { kind: "user"; user: User } | { kind: "anonymous" } | { kind: "unreachable" };

const JSON_HEADERS = { "Content-Type": "application/json" };

export type AuthStatusResult =
  | { status: "ok"; issuer: string; loginUrl: string }
  | { status: "unreachable" };

/** Reports the configured Masih Awam Nexus OIDC SSO status. */
export async function fetchAuthStatus(): Promise<AuthStatusResult> {
  try {
    const response = await fetch("/api/v1/auth/status", { cache: "no-store" });
    if (!response.ok) return { status: "unreachable" };
    const body = (await response.json()) as { sso?: unknown; issuer?: unknown; loginUrl?: unknown };
    if (body?.sso !== true || typeof body.issuer !== "string") return { status: "unreachable" };
    return {
      status: "ok",
      issuer: body.issuer,
      loginUrl: typeof body.loginUrl === "string" && body.loginUrl ? body.loginUrl : "/api/v1/auth/login",
    };
  } catch {
    return { status: "unreachable" };
  }
}

/** Redirects the browser to the backend BFF OIDC login endpoint backed by Masih Awam Nexus. */
export function startNexusLogin(returnTo = "/projects"): void {
  const safeTarget = returnTo.startsWith("/") && !returnTo.startsWith("//") ? returnTo : "/projects";
  window.location.assign(`/api/v1/auth/login?return_to=${encodeURIComponent(safeTarget)}`);
}

/** Asks the backend who the cookie belongs to. */
export async function fetchMe(): Promise<MeResult> {
  try {
    const response = await fetch("/api/v1/me", { cache: "no-store" });
    if (response.status === 401) return { kind: "anonymous" };
    if (!response.ok) return { kind: "unreachable" };
    const user = parseUser(await response.json());
    return user ? { kind: "user", user } : { kind: "unreachable" };
  } catch {
    return { kind: "unreachable" };
  }
}

export interface SignOutResult {
  ok: boolean;
  endSessionUrl?: string;
}

/** Ends the session on the server, clears the cookie, and returns the Nexus RP-Initiated Logout URL if available. */
export async function signOut(): Promise<SignOutResult> {
  try {
    const response = await fetch("/api/v1/logout", { method: "POST", headers: JSON_HEADERS, body: "{}" });
    if (!response.ok) return { ok: false };
    try {
      const body = (await response.json()) as { end_session_url?: unknown };
      if (typeof body?.end_session_url === "string" && body.end_session_url) {
        return { ok: true, endSessionUrl: body.end_session_url };
      }
    } catch {
      // Allow 204/empty body responses cleanly.
    }
    return { ok: true };
  } catch {
    return { ok: false };
  }
}
