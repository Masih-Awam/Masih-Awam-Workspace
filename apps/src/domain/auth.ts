/** Who is signed in. The browser holds no token: the backend keeps the sealed Nexus session behind an HttpOnly cookie. */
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

export interface DevicePairingStart {
  transactionId: string;
  userCode: string;
  verificationUri: string;
  verificationUriComplete?: string;
  expiresAt: string;
  expiresIn: number;
  interval: number;
  returnTo: string;
  desktop: boolean;
}

export type DevicePairingStatus =
  | { status: "pending"; retryAfter: number }
  | { status: "complete"; returnTo?: string }
  | { status: "denied"; error?: string }
  | { status: "expired" }
  | { status: "error"; error?: string };

export const AUTH_ERROR_MESSAGES: Record<string, string> = {
  oidc_unavailable: "Sign-in is temporarily unavailable. Please try again.",
  https_required: "Sign-in requires HTTPS. Configure Workspace with an HTTPS public origin and try again.",
  invalid_state: "Your sign-in session expired. Please try again.",
  issuer_mismatch: "Could not verify the sign-in response. Please try again.",
  callback_failed: "Could not complete sign-in. Please try again.",
  missing_code: "Sign-in could not be completed. Please try again.",
  access_denied: "Sign-in was canceled or denied.",
  pairing_binding_invalid: "This sign-in request no longer belongs to this browser. Start sign-in again.",
  retired_flow: "The previous sign-in link is retired. Start sign-in again from this page.",
  device_limit: "Too many pending sign-in requests. Wait a moment and try again.",
  device_start_in_progress: "A sign-in request is already starting in this browser. Wait a moment and try again.",
  pairing_canceled: "Sign-in was canceled or replaced. Start sign-in again.",
  device_browser_init_required: "Sign-in browser session initialized. Please try the sign-in button again.",
  identity_verification_failed: "Could not verify your Masih Awam account. Please try again.",
  provider_unavailable: "Masih Awam Nexus is temporarily unavailable. Please try again.",
  provider_response_invalid: "Masih Awam Nexus returned an unexpected response. Please try again.",
  browser_open_failed: "Could not open your browser. Use the Continue to Masih Awam button.",
  session_failed: "Could not finish sign-in. Please try again.",
};

/** Maps an error code or ?auth_error= query parameter to a human-readable message. */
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
