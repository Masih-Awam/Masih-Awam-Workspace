export type EnvVisibility = "public" | "private" | "secret";

const SECRET_ENV_KEYWORDS = [
  "SECRET",
  "PASSWORD",
  "PASS",
  "TOKEN",
  "KEY",
  "PRIVATE",
  "CREDENTIAL",
  "DSN",
  "AUTH",
] as const;

export const ENV_VISIBILITY_OPTIONS: ReadonlyArray<{
  value: EnvVisibility;
  label: string;
  description: string;
}> = [
  {
    value: "public",
    label: "Public",
    description: "Safe for browser bundles and public runtime env.js.",
  },
  {
    value: "private",
    label: "Private",
    description: "Internal backend configuration; excluded from frontend bundles.",
  },
  {
    value: "secret",
    label: "Secret",
    description: "Sensitive credential; excluded from frontend and source defaults.",
  },
];

export function isSecretEnvName(name: string): boolean {
  const upper = name.trim().toUpperCase();
  if (!upper) return false;
  return SECRET_ENV_KEYWORDS.some((kw) => upper.includes(kw));
}

/**
 * Resolves environment variable visibility fail-closed across all project kinds.
 * Unclassified variables default to "secret" for secret-like names and "private" otherwise,
 * requiring explicit "public" approval before exposure in frontend bundles or public env.js.
 * Ref: OWASP Secrets Management Cheat Sheet; Vite Env Variables & Modes.
 */
export function resolveEnvVisibility(
  visibility: string | undefined,
  name: string,
  _projectKind?: string,
): EnvVisibility {
  void _projectKind;
  const normalized = visibility?.trim().toLowerCase();
  if (normalized === "public" || normalized === "private" || normalized === "secret") {
    return normalized;
  }
  if (isSecretEnvName(name)) {
    return "secret";
  }
  return "private";
}
