import { expressionProblem } from "./expression";

/** A name made of the characters a header or cookie name may have (a token, RFC 9110 and RFC 6265). */
export const TOKEN_NAME = /^[A-Za-z0-9!#$%&'*+.^_`|~-]+$/;

export const SAME_SITE = ["Lax", "Strict", "None"] as const;
export type SameSite = (typeof SAME_SITE)[number];

/** A cookie an HTTP Response sets. The name and attributes are fixed; the value is an expression, worked out when it runs. */
export interface ResponseCookie {
  name: string;
  value: string;
  /** Kept from scripts in the browser. On unless there is a reason, since it is what protects a session. */
  httpOnly: boolean;
  /** Sent only over HTTPS. The reverse proxy ends TLS, so the browser still sees HTTPS. */
  secure: boolean;
  sameSite: SameSite;
  path: string;
  /** Empty means the host that set it, which is the safer choice. */
  domain: string;
  /** Seconds it lasts. Empty means it ends with the browser session. */
  maxAge: string;
}

/** A new cookie with the safe choices already made: HttpOnly, Secure, SameSite=Lax, and for the whole site. */
export function newCookie(): ResponseCookie {
  return { name: "", value: "", httpOnly: true, secure: true, sameSite: "Lax", path: "/", domain: "", maxAge: "" };
}

/** The cookies saved on an HTTP Response node, or null when what is saved is not a list of cookies. */
export function readCookies(value: string | undefined): ResponseCookie[] | null {
  if (!value) return [];
  try {
    const entries: unknown = JSON.parse(value);
    if (!Array.isArray(entries)) return null;
    const cookies: ResponseCookie[] = [];
    for (const entry of entries as Record<string, unknown>[]) {
      if (entry === null || typeof entry !== "object") return null;
      const text = (key: string) => (typeof entry[key] === "string" ? (entry[key] as string) : null);
      const flag = (key: string, otherwise: boolean) => (typeof entry[key] === "boolean" ? (entry[key] as boolean) : otherwise);
      const sameSite = SAME_SITE.find((option) => option === entry.sameSite);
      const [name, cookieValue, path, domain, maxAge] = ["name", "value", "path", "domain", "maxAge"].map(text);
      if (name === null || cookieValue === null || path === null || domain === null || maxAge === null || !sameSite) return null;
      cookies.push({ name, value: cookieValue, httpOnly: flag("httpOnly", true), secure: flag("secure", true), sameSite, path, domain, maxAge });
    }
    return cookies;
  } catch {
    return null;
  }
}

/** What is wrong with the cookies an HTTP Response sets. */
export function cookieProblems(cookies: readonly ResponseCookie[]): string[] {
  const problems: string[] = [];
  const seen = new Set<string>();
  for (const cookie of cookies) {
    const name = cookie.name.trim();
    const where = name ? `Cookie "${name}"` : "A cookie";
    if (!TOKEN_NAME.test(name)) problems.push(`${where} needs a name without spaces, quotes, ";", "=" or ",".`);
    else if (seen.has(name)) problems.push(`${where} is set twice.`);
    seen.add(name);
    if (!cookie.value.trim()) problems.push(`${where} needs a value: an expression, such as a token the flow made.`);
    else {
      const bad = expressionProblem(cookie.value);
      if (bad) problems.push(`${where} has a value that does not read right: ${bad}`);
    }
    if (cookie.sameSite === "None" && !cookie.secure) problems.push(`${where} is SameSite=None, which browsers only accept on a Secure cookie.`);
    if (name.startsWith("__Host-") && (!cookie.secure || cookie.path !== "/" || cookie.domain.trim() !== "")) {
      problems.push(`${where} starts with __Host-, so it must be Secure, have the path "/", and have no domain.`);
    } else if (name.startsWith("__Secure-") && !cookie.secure) problems.push(`${where} starts with __Secure-, so it must be Secure.`);
    if (!/^\/[^\s;,]*$/.test(cookie.path)) problems.push(`${where} needs a path that starts with "/", such as "/".`);
    if (cookie.domain.trim() !== "" && !/^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$/.test(cookie.domain.trim())) problems.push(`${where} needs a domain such as example.com, or none.`);
    if (cookie.maxAge.trim() !== "" && !/^\d+$/.test(cookie.maxAge.trim())) problems.push(`${where} needs its lifetime as a whole number of seconds, or none.`);
  }
  return problems;
}

/** The Set-Cookie header for a cookie, once its value is worked out. The value is encoded, so it can hold anything. */
export function setCookieHeader(cookie: ResponseCookie, value: string): string {
  return [
    `${cookie.name.trim()}=${encodeURIComponent(value)}`,
    `Path=${cookie.path}`,
    ...(cookie.domain.trim() ? [`Domain=${cookie.domain.trim()}`] : []),
    ...(cookie.maxAge.trim() ? [`Max-Age=${cookie.maxAge.trim()}`] : []),
    ...(cookie.secure ? ["Secure"] : []),
    ...(cookie.httpOnly ? ["HttpOnly"] : []),
    `SameSite=${cookie.sameSite}`,
  ].join("; ");
}
