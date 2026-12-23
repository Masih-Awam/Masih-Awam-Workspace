import {
  loginOutcome,
  parseCheckEmailResponse,
  parseUser,
  setupOutcome,
  type CheckEmailResult,
  type LoginOutcome,
  type SetupOutcome,
  type User,
} from "@/domain/auth";

/** The session lives in an HttpOnly cookie the backend sets, so none of these calls handle a credential token. */
export type MeResult = { kind: "user"; user: User } | { kind: "anonymous" } | { kind: "unreachable" };

export interface SetupResult {
  outcome: SetupOutcome;
  detail?: string;
}

const JSON_HEADERS = { "Content-Type": "application/json" };

export type AuthStatusResult =
  | { status: "ok"; setupRequired: boolean }
  | { status: "unreachable" };

/** Reports whether the server still requires initial administrator setup (0 users in DB). */
export async function fetchAuthStatus(): Promise<AuthStatusResult> {
  try {
    const response = await fetch("/api/v1/auth/status", { cache: "no-store" });
    if (!response.ok) return { status: "unreachable" };
    const body = (await response.json()) as { setupRequired?: unknown };
    if (typeof body?.setupRequired !== "boolean") return { status: "unreachable" };
    return { status: "ok", setupRequired: body.setupRequired };
  } catch {
    return { status: "unreachable" };
  }
}

/** Checks whether the server still requires initial password creation before sign-in. */
export async function checkEmail(email: string): Promise<CheckEmailResult> {
  try {
    const response = await fetch("/api/v1/auth/check-email", {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify({ email }),
    });
    if (response.status === 400 || response.status === 422) return { kind: "invalid" };
    if (response.status === 429) return { kind: "limited" };
    if (response.status === 404 || response.status === 405) return { kind: "wrongServer" };
    if (!response.ok) return { kind: "error" };
    const parsed = parseCheckEmailResponse(await response.json());
    return parsed ? { kind: "ok", ...parsed } : { kind: "error" };
  } catch {
    return { kind: "error" };
  }
}

/** Creates the initial administrator account with user-chosen email and password. Sets the session cookie. */
export async function setupAdmin(email: string, password: string, confirmPassword: string): Promise<SetupResult> {
  try {
    const response = await fetch("/api/v1/auth/setup", {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify({ email, password, confirmPassword }),
    });
    const outcome = setupOutcome(response.status);
    if (outcome === "invalid") {
      try {
        const problem = (await response.json()) as { detail?: unknown };
        if (typeof problem?.detail === "string" && problem.detail.trim() !== "") {
          return { outcome, detail: problem.detail };
        }
      } catch {
        // Ignore body parse failures and fall back to default message.
      }
    }
    return { outcome };
  } catch {
    return { outcome: "error" };
  }
}

/** Checks the password. On success the backend has set the session cookie. */
export async function signIn(email: string, password: string): Promise<LoginOutcome> {
  try {
    const response = await fetch("/api/v1/login", {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify({ email, password }),
    });
    return loginOutcome(response.status);
  } catch {
    return "error";
  }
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

/** Ends the session on the server and clears the cookie. Resolves to whether the server confirmed it. */
export async function signOut(): Promise<boolean> {
  try {
    const response = await fetch("/api/v1/logout", { method: "POST", headers: JSON_HEADERS, body: "{}" });
    return response.ok;
  } catch {
    return false;
  }
}

export type ChangePasswordResult = { ok: true } | { ok: false; message: string };

/** Verifies currentPassword, updates the password hash, and rotates the active session cookie. */
export async function changePassword(
  currentPassword: string,
  newPassword: string,
  confirmPassword: string,
): Promise<ChangePasswordResult> {
  try {
    const response = await fetch("/api/v1/auth/change-password", {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify({ currentPassword, newPassword, confirmPassword }),
    });
    if (response.ok) return { ok: true };
    if (response.status === 429) {
      return { ok: false, message: "Too many attempts. Please wait a moment and try again." };
    }
    try {
      const problem = (await response.json()) as { detail?: unknown };
      if (typeof problem?.detail === "string" && problem.detail.trim() !== "") {
        return { ok: false, message: problem.detail };
      }
    } catch {
      // Ignore parse errors and fall back to status-based messages.
    }
    if (response.status === 401) {
      return { ok: false, message: "Current password is incorrect or your session expired." };
    }
    return { ok: false, message: "Could not update password. Please try again." };
  } catch {
    return { ok: false, message: "Cannot reach the server. Please try again." };
  }
}
