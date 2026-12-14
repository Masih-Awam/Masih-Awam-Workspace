import { loginOutcome, parseUser, type LoginOutcome, type User } from "@/domain/auth";

/** The session lives in an HttpOnly cookie the backend sets, so none of these calls handle a credential token. */
export type MeResult = { kind: "user"; user: User } | { kind: "anonymous" } | { kind: "unreachable" };

const JSON_HEADERS = { "Content-Type": "application/json" };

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
