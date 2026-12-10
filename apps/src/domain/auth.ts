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

export const LOGIN_MESSAGES: Record<Exclude<LoginOutcome, "ok">, string> = {
  invalid: "Incorrect email or password.",
  limited: "Too many attempts. Wait a minute and try again.",
  wrongServer:
    "This page is not served by the Masih Awam backend. Run it (cd backend && go run ./cmd/server) and open http://localhost:8787.",
  error: "Cannot reach the sign-in server. Check that the backend is running.",
};
