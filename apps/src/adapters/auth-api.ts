import {
  parseUser,
  safeReturnTo,
  type DevicePairingStart,
  type DevicePairingStatus,
  type User,
} from "@/domain/auth";

/** The session lives in an HttpOnly cookie the backend sets, so none of these calls handle a credential token. */
export type MeResult = { kind: "user"; user: User } | { kind: "anonymous" } | { kind: "unreachable" };

const JSON_HEADERS = { "Content-Type": "application/json" };

export type AuthStatusResult =
  | {
      status: "ok";
      issuer: string;
      available: boolean;
      httpsRequired: boolean;
      message?: string;
    }
  | { status: "unreachable" };

/** Reports the single built-in Nexus device pairing availability without secrets. */
export async function fetchAuthStatus(): Promise<AuthStatusResult> {
  try {
    const response = await fetch("/api/v1/auth/status", { cache: "no-store" });
    if (!response.ok) return { status: "unreachable" };
    const body = (await response.json()) as {
      sso?: unknown;
      issuer?: unknown;
      available?: unknown;
      httpsRequired?: unknown;
      message?: unknown;
      authMethod?: unknown;
    };
    if (body?.sso !== true || typeof body.issuer !== "string" || !body.issuer) {
      return { status: "unreachable" };
    }
    const available = body.available === true && body.authMethod === "device_authorization";
    return {
      status: "ok",
      issuer: body.issuer,
      available,
      httpsRequired: body.httpsRequired === true,
      ...(typeof body.message === "string" && body.message ? { message: body.message } : {}),
    };
  } catch {
    return { status: "unreachable" };
  }
}

export class DeviceAuthError extends Error {
  readonly code: string;
  readonly status: number;

  constructor(code: string, message: string, status = 0) {
    super(message);
    this.name = "DeviceAuthError";
    this.code = code;
    this.status = status;
  }
}

async function postJson<T>(path: string, body: unknown, signal?: AbortSignal): Promise<T> {
  let response: Response;
  try {
    response = await fetch(path, {
      method: "POST",
      credentials: "same-origin",
      cache: "no-store",
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
      signal,
    });
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") throw error;
    throw new DeviceAuthError("oidc_unavailable", "Workspace is unreachable. Please try again.");
  }
  let parsed: Record<string, unknown> = {};
  try {
    const text = await response.text();
    if (text) parsed = JSON.parse(text) as Record<string, unknown>;
  } catch {
    parsed = {};
  }
  if (!response.ok) {
    const code =
      (typeof parsed.code === "string" && parsed.code) ||
      (typeof parsed.error === "string" && parsed.error) ||
      `http_${response.status}`;
    const detail =
      (typeof parsed.detail === "string" && parsed.detail) ||
      (typeof parsed.message === "string" && parsed.message) ||
      "Sign-in request failed. Please try again.";
    throw new DeviceAuthError(code, detail, response.status);
  }
  return parsed as T;
}

function validVerificationUri(raw: unknown): string | null {
  if (typeof raw !== "string" || !raw || raw.length > 2048) return null;
  try {
    const url = new URL(raw);
    if (url.protocol !== "https:" && url.protocol !== "http:") return null;
    if (!url.host || url.username || url.password || url.hash) return null;
    return url.href;
  } catch {
    return null;
  }
}

/** Requests a short-lived device pairing from the backend. No secret is accepted in the browser. */
export async function startDevicePairing(
  returnTo: string,
  desktop: boolean,
  signal?: AbortSignal,
): Promise<DevicePairingStart> {
  const safeTarget = safeReturnTo(returnTo);
  const raw = await postJson<Record<string, unknown>>(
    "/api/v1/auth/device/start",
    { returnTo: safeTarget, desktop },
    signal,
  );
  const verificationUri = validVerificationUri(raw.verificationUri);
  if (
    typeof raw.transactionId !== "string" ||
    !raw.transactionId ||
    typeof raw.userCode !== "string" ||
    !raw.userCode ||
    !verificationUri ||
    typeof raw.expiresAt !== "string" ||
    !raw.expiresAt ||
    typeof raw.expiresIn !== "number" ||
    !Number.isFinite(raw.expiresIn) ||
    raw.expiresIn <= 0
  ) {
    throw new DeviceAuthError("provider_response_invalid", "Sign-in could not be started.");
  }
  const expiresAtMs = Date.parse(raw.expiresAt);
  if (!Number.isFinite(expiresAtMs)) {
    throw new DeviceAuthError("provider_response_invalid", "Sign-in could not be started.");
  }
  const complete = validVerificationUri(raw.verificationUriComplete);
  return {
    transactionId: raw.transactionId,
    userCode: raw.userCode,
    verificationUri,
    ...(complete ? { verificationUriComplete: complete } : {}),
    expiresAt: raw.expiresAt,
    expiresIn: Math.floor(raw.expiresIn),
    interval:
      typeof raw.interval === "number" && Number.isFinite(raw.interval) && raw.interval >= 1
        ? Math.floor(raw.interval)
        : 5,
    returnTo: safeReturnTo(typeof raw.returnTo === "string" ? raw.returnTo : safeTarget),
    desktop: raw.desktop === true,
  };
}

/** Polls one browser-bound pairing transaction. The backend enforces upstream poll intervals. */
export async function pollDevicePairing(transactionId: string, signal?: AbortSignal): Promise<DevicePairingStatus> {
  const raw = await postJson<Record<string, unknown>>(
    "/api/v1/auth/device/status",
    { transactionId },
    signal,
  );
  switch (raw.status) {
    case "pending": {
      const retryAfter =
        typeof raw.retryAfter === "number" && Number.isFinite(raw.retryAfter) && raw.retryAfter >= 1
          ? Math.floor(raw.retryAfter)
          : 5;
      return { status: "pending", retryAfter };
    }
    case "complete": {
      return {
        status: "complete",
        ...(typeof raw.returnTo === "string" && raw.returnTo ? { returnTo: safeReturnTo(raw.returnTo) } : {}),
      };
    }
    case "denied":
      return {
        status: "denied",
        ...(typeof raw.error === "string" && raw.error ? { error: raw.error } : {}),
      };
    case "expired":
      return { status: "expired" };
    case "cancelled":
      return { status: "expired" };
    case "error":
      return {
        status: "error",
        ...(typeof raw.error === "string" && raw.error ? { error: raw.error } : {}),
      };
    default:
      throw new DeviceAuthError("provider_response_invalid", "Unexpected sign-in status response.");
  }
}

/** Cancels an in-progress pairing transaction for this browser. */
export async function cancelDevicePairing(transactionId: string, signal?: AbortSignal): Promise<void> {
  await postJson<Record<string, unknown>>(
    "/api/v1/auth/device/cancel",
    { transactionId },
    signal,
  );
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
}

/** Ends the local Workspace session; no upstream end-session redirect is required. */
export async function signOut(): Promise<SignOutResult> {
  try {
    const response = await fetch("/api/v1/logout", { method: "POST", headers: JSON_HEADERS, body: "{}" });
    return { ok: response.ok };
  } catch {
    return { ok: false };
  }
}
