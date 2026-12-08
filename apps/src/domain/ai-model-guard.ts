import type { ProjectKind } from "@/domain/types";

export interface AiModelGuardTarget {
  id: string;
  kind: ProjectKind;
}

export interface AiModelGuardResult {
  ok: boolean;
  error?: string;
}

const FORBIDDEN_KEYS = new Set(["__proto__", "constructor", "prototype"]);
const SECRET_KEY_RE =
  /(?:^|_)(?:SECRET|TOKEN|PASSWORD|PASSWD|PRIVATE_KEY|API_KEY|AUTH_KEY|SIGNING_KEY|ENCRYPTION_KEY|DATABASE_URL|DB_URL|CONNECTION_STRING|REDIS_URL|JWT_SECRET|SESSION_SECRET)(?:$|_)/i;
const CREDENTIAL_URI_RE = /\b(?:postgres(?:ql)?|mysql|mongodb(?:\+srv)?|rediss?):\/\/[^:\s]+:[^@\s]+@/i;
const MUTATING_METHODS = new Set(["POST", "PUT", "PATCH", "DELETE"]);
const ALLOWED_AUTH_TYPES = new Set(["none", "basic", "bearer", "apiKey", "cookie", "oauth2", "jwt", "action"]);

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function findPrototypePollutionKey(value: unknown, depth = 0): string | null {
  if (depth > 24 || value === null || typeof value !== "object") return null;
  if (Array.isArray(value)) {
    for (const item of value) {
      const hit = findPrototypePollutionKey(item, depth + 1);
      if (hit) return hit;
    }
    return null;
  }
  const obj = value as Record<string, unknown>;
  for (const key of Object.keys(obj)) {
    if (FORBIDDEN_KEYS.has(key)) return key;
    const hit = findPrototypePollutionKey(obj[key], depth + 1);
    if (hit) return hit;
  }
  return null;
}

function isPubliclyExposedEnv(entry: Record<string, unknown>): boolean {
  if (entry.public === true) return true;
  if (typeof entry.visibility === "string" && entry.visibility.toLowerCase() === "public") return true;
  if (typeof entry.scope === "string" && entry.scope.toLowerCase() === "public") return true;
  return false;
}

function validateEnvCollection(kind: ProjectKind, entries: unknown): string | null {
  if (entries === undefined) return null;
  if (!Array.isArray(entries)) {
    return "AI model environments must be an array.";
  }
  for (const item of entries) {
    if (!isPlainRecord(item)) {
      return "AI model environment entry must be an object.";
    }
    const name = typeof item.name === "string" ? item.name : typeof item.key === "string" ? item.key : "";
    const val = typeof item.value === "string" ? item.value : typeof item.defaultValue === "string" ? item.defaultValue : "";
    const isSecretName = SECRET_KEY_RE.test(name);
    const isSecretVal = CREDENTIAL_URI_RE.test(val);
    const markedSecret = item.secret === true || item.isSecret === true || item.visibility === "secret";
    const markedPublic = isPubliclyExposedEnv(item);

    if (markedSecret && markedPublic) {
      return `AI model env "${name || "unknown"}" cannot be both secret and public.`;
    }
    if (kind === "frontend" && (isSecretName || isSecretVal || markedSecret)) {
      return `AI model attempted to expose secret env "${name || "unknown"}" in a frontend project.`;
    }
    if (kind === "backend" && markedPublic && (isSecretName || isSecretVal)) {
      return `AI model attempted to mark secret env "${name || "unknown"}" as public.`;
    }
    // Nested variables inside an environment group (e.g. environment.variables[])
    if (item.variables !== undefined) {
      const nestedErr = validateEnvCollection(kind, item.variables);
      if (nestedErr) return nestedErr;
    }
  }
  return null;
}

function validateBackendAuthInvariants(model: Record<string, unknown>): string | null {
  const services = model.exposedServices;
  if (services === undefined) return null;
  if (!Array.isArray(services)) {
    return "AI model exposedServices must be an array.";
  }
  for (const svc of services) {
    if (!isPlainRecord(svc)) {
      return "AI model exposedService entry must be an object.";
    }
    const svcAuth = typeof svc.auth === "string" ? svc.auth : undefined;
    if (svcAuth !== undefined && !ALLOWED_AUTH_TYPES.has(svcAuth)) {
      return `AI model exposedService "${String(svc.name ?? "unknown")}" has unsupported auth "${svcAuth}".`;
    }
    const endpoints = svc.endpoints;
    if (endpoints === undefined) continue;
    if (!Array.isArray(endpoints)) {
      return "AI model exposedService endpoints must be an array.";
    }
    for (const ep of endpoints) {
      if (!isPlainRecord(ep)) {
        return "AI model endpoint entry must be an object.";
      }
      const method = typeof ep.method === "string" ? ep.method.toUpperCase() : "GET";
      const epAuth = typeof ep.auth === "string" ? ep.auth : svcAuth;
      if (epAuth !== undefined && !ALLOWED_AUTH_TYPES.has(epAuth)) {
        return `AI model endpoint "${String(ep.path ?? ep.name ?? "unknown")}" has unsupported auth "${epAuth}".`;
      }
      const hasRoles = Array.isArray(ep.roles) && ep.roles.length > 0;
      const requiresAuth = ep.requireAuth === true || hasRoles;
      if (requiresAuth && (epAuth === "none" || ep.public === true)) {
        return `AI model endpoint "${String(ep.path ?? ep.name ?? "unknown")}" disables auth while requiring roles/authentication.`;
      }
      const explicitPublicOptIn = ep.allowUnauthenticated === true || ep.publicIntent === true;
      if (MUTATING_METHODS.has(method) && epAuth === "none" && !explicitPublicOptIn) {
        return `AI model mutating endpoint "${method} ${String(ep.path ?? ep.name ?? "")}" disables auth without explicit public opt-in.`;
      }
    }
  }
  return null;
}

/**
 * Validates an AI-generated `<model>` payload before mutating Workspace project state
 * (OWASP LLM05 Improper Output Handling, #18 env classification, #20 auth invariants).
 */
export function validateAiModelBeforeApply(
  kind: ProjectKind,
  target: AiModelGuardTarget,
  model: unknown,
): AiModelGuardResult {
  if (!isPlainRecord(model)) {
    return { ok: false, error: "AI model payload must be a plain JSON object." };
  }

  const pollutedKey = findPrototypePollutionKey(model);
  if (pollutedKey) {
    return { ok: false, error: `AI model payload contains forbidden property "${pollutedKey}".` };
  }

  const modelProjectId = typeof model.projectId === "string" ? model.projectId : typeof model.id === "string" ? model.id : null;
  if (modelProjectId !== null && modelProjectId !== target.id) {
    return {
      ok: false,
      error: `AI model target project "${modelProjectId}" does not match active project "${target.id}".`,
    };
  }

  if (typeof model.kind === "string" && model.kind !== kind) {
    return {
      ok: false,
      error: `AI model kind "${model.kind}" does not match target project kind "${kind}".`,
    };
  }

  const envErr = validateEnvCollection(kind, model.environments) ?? validateEnvCollection(kind, model.envVars);
  if (envErr) {
    return { ok: false, error: envErr };
  }

  if (kind === "backend") {
    const authErr = validateBackendAuthInvariants(model);
    if (authErr) {
      return { ok: false, error: authErr };
    }
  }

  return { ok: true };
}
