/** Who is signed in. The browser holds no token: the backend keeps the session behind an HttpOnly cookie. */
export interface User {
  email: string;
  name: string;
}

/** Reads the backend's GET /api/v1/me payload. */
export function parseUser(value: unknown): User | null {
  if (typeof value !== "object" || value === null) return null;
  const { email, name } = value as Record<string, unknown>;
  if (typeof email !== "string" || email === "") return null;
  return { email, name: typeof name === "string" ? name : "" };
}

export type LoginOutcome = "ok" | "invalid" | "limited" | "wrongServer" | "error";

/** Maps the backend's POST /api/v1/login status to what the form should say. */
export function loginOutcome(status: number): LoginOutcome {
  if (status === 204 || status === 200) return "ok";
  if (status === 401) return "invalid";
  if (status === 429) return "limited";
  // Anything that is not the Masih Awam backend (a Vite dev server, a static host) has no /api/v1/login.
  if (status === 404 || status === 405) return "wrongServer";
  return "error";
}

export const MAX_PASSWORD_LENGTH = 1024;

export const LOGIN_MESSAGES: Record<Exclude<LoginOutcome, "ok">, string> = {
  invalid: "Incorrect email or password.",
  limited: "Too many attempts. Wait a minute and try again.",
  wrongServer:
    "This page is not served by the Masih Awam backend. Run it (cd backend && go run ./cmd/server) and open http://localhost:8787.",
  error: "Cannot reach the sign-in server. Check that the backend is running.",
};

export type CheckEmailResult =
  | { kind: "ok"; email: string; setupRequired: boolean }
  | { kind: "invalid" | "limited" | "wrongServer" | "error" };

export type SetupOutcome = "ok" | "invalid" | "conflict" | "limited" | "wrongServer" | "error";

export const CHECK_EMAIL_MESSAGES: Record<Exclude<CheckEmailResult["kind"], "ok">, string> = {
  invalid: "Enter a valid email address.",
  limited: LOGIN_MESSAGES.limited,
  wrongServer: LOGIN_MESSAGES.wrongServer,
  error: LOGIN_MESSAGES.error,
};

export const SETUP_MESSAGES: Record<Exclude<SetupOutcome, "ok">, string> = {
  invalid: "Enter a valid email, a password, and matching confirmation.",
  conflict: "An administrator account already exists. Enter your password to sign in.",
  limited: LOGIN_MESSAGES.limited,
  wrongServer: LOGIN_MESSAGES.wrongServer,
  error: LOGIN_MESSAGES.error,
};

/** Validates email syntax before submitting the email-first step. */
export function isValidEmail(raw: string): boolean {
  const trimmed = raw.trim();
  if (trimmed === "" || trimmed.length > 255 || /[\s<>]/.test(trimmed)) return false;
  const at = trimmed.indexOf("@");
  if (at <= 0 || at !== trimmed.lastIndexOf("@") || at === trimmed.length - 1) return false;
  const domain = trimmed.slice(at + 1);
  return domain.includes(".") && !domain.startsWith(".") && !domain.endsWith(".") && !domain.includes("..");
}

/** Reads POST /api/v1/auth/check-email payload. */
export function parseCheckEmailResponse(value: unknown): { email: string; setupRequired: boolean } | null {
  if (typeof value !== "object" || value === null) return null;
  const { email, setupRequired } = value as Record<string, unknown>;
  if (typeof email !== "string" || email === "" || typeof setupRequired !== "boolean") return null;
  return { email, setupRequired };
}

/** Maps POST /api/v1/auth/setup status codes to an outcome. */
export function setupOutcome(status: number): SetupOutcome {
  if (status === 204 || status === 200 || status === 201) return "ok";
  if (status === 400 || status === 422) return "invalid";
  if (status === 409) return "conflict";
  if (status === 429) return "limited";
  if (status === 404 || status === 405) return "wrongServer";
  return "error";
}

/** Validates new administrator password creation and confirmation client-side. */
export function validateNewPassword(password: string, confirmPassword: string): string | null {
  if (password === "") {
    return "Enter a password.";
  }
  if (password.length > MAX_PASSWORD_LENGTH) {
    return `Password must be at most ${MAX_PASSWORD_LENGTH} characters.`;
  }
  if (confirmPassword === "") {
    return "Confirm your password.";
  }
  if (password !== confirmPassword) {
    return "Passwords do not match.";
  }
  return null;
}
