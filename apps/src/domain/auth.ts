/** Who is signed in. The browser holds no token: the backend keeps the sealed Nexus OIDC session behind an HttpOnly cookie. */
export interface User {
  sub?: string;
  email: string;
  name: string;
  emailVerified?: boolean;
}

/** Reads the backend's GET /api/v1/me payload. */
export function parseUser(value: unknown): User | null {
  if (typeof value !== "object" || value === null) return null;
  const { sub, email, name, emailVerified } = value as Record<string, unknown>;
  if (typeof email !== "string" || email === "") return null;
  return {
    ...(typeof sub === "string" && sub !== "" ? { sub } : {}),
    email,
    name: typeof name === "string" ? name : "",
    ...(typeof emailVerified === "boolean" ? { emailVerified } : {}),
  };
}

export const AUTH_ERROR_MESSAGES: Record<string, string> = {
  oidc_unavailable: "Masih Awam Nexus SSO is temporarily unavailable. Check that Nexus is running and try again.",
  invalid_state: "Your sign-in session expired or was invalid. Please try again.",
  issuer_mismatch: "The identity provider response failed issuer verification.",
  callback_failed: "Could not complete sign-in with Masih Awam Nexus. Please try again.",
  missing_code: "Sign-in response did not include an authorization code. Please try again.",
  access_denied: "Sign-in was canceled or denied.",
};

/** Maps an ?auth_error= query parameter to a human-readable message. */
export function authErrorMessage(code: string | null | undefined): string | null {
  if (!code) return null;
  const trimmed = code.trim();
  if (!trimmed) return null;
  return AUTH_ERROR_MESSAGES[trimmed] ?? "Sign-in failed. Please try again.";
}

/** Restricts post-login redirect paths to safe same-origin app routes (blocks /login and /api/v1/auth/* loops). */
export function safeReturnTo(raw: string | null | undefined): string {
  const trimmed = (raw ?? "").trim();
  if (!trimmed || trimmed.length > 1024) return "/projects";
  if (!trimmed.startsWith("/") || trimmed.startsWith("//") || trimmed.startsWith("/\\")) return "/projects";
  const path = trimmed.split("?")[0]?.split("#")[0] ?? "";
  if (path === "/login" || path.startsWith("/api/v1/auth/")) return "/projects";
  return trimmed;
}
