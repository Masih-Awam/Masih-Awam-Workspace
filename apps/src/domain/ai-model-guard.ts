import type { ModelElement } from "@/domain/model";
import type { Project, ProjectKind } from "@/domain/project";

export interface AiModelGuardTarget {
  id: string;
  kind: ProjectKind;
  existingProject?: Project;
}

export interface AiModelGuardResult {
  ok: boolean;
  error?: string;
  requiresApproval?: boolean;
  securityDiff?: string[];
  candidateHash?: string;
}

/** Computes a deterministic synchronous hash of a staged candidate payload for approval binding. */
export function computeCandidateHash(payload: unknown): string {
  const raw = JSON.stringify(payload) ?? "";
  let h1 = 0x811c9dc5;
  let h2 = 0x9e3779b9;
  for (let i = 0; i < raw.length; i += 1) {
    const ch = raw.charCodeAt(i);
    h1 ^= ch;
    h1 = Math.imul(h1, 0x01000193);
    h2 ^= ch + ((i + 1) & 0xff);
    h2 = Math.imul(h2, 0x85ebca6b);
  }
  return `${(h1 >>> 0).toString(16).padStart(8, "0")}${(h2 >>> 0).toString(16).padStart(8, "0")}`;
}

/** Validates a staged UI/UX candidate before mutating store state. */
export function validateUiuxCandidate(
  screens: readonly { name?: string; route?: string; html?: string }[],
  uiuxShell?: string | null,
): AiModelGuardResult {
  if (screens.length === 0 && !uiuxShell?.trim()) {
    return { ok: false, error: "UI/UX candidate contains no screens or shell markup." };
  }
  for (const s of screens) {
    if (!s.route?.trim() && !s.name?.trim()) {
      return { ok: false, error: "UI/UX screen candidate is missing a name or route." };
    }
  }
  return {
    ok: true,
    requiresApproval: false,
    securityDiff: [],
    candidateHash: computeCandidateHash({ screens, uiuxShell: uiuxShell ?? null }),
  };
}

/**
 * Compares compiled candidate elements against the existing project to detect
 * security-sensitive changes (weakened auth, newly anonymous operations, modified auth
 * serverAction bodies, or newly public siteProperties).
 */
export function detectCompiledSecurityDiff(
  existing: Project | undefined,
  compiledElements: readonly ModelElement[],
): string[] {
  const diffs: string[] = [];
  const prevAuthActionIds = new Set<string>();
  const prevServices = new Map<string, { authType: string; authActionId: string; anonOps: Set<string> }>();
  const prevServerActions = new Map<string, string>();
  const prevSiteProps = new Map<string, string>();

  if (existing) {
    for (const el of existing.elements) {
      if (el.kind === "exposedService") {
        if (el.auth?.authActionId) prevAuthActionIds.add(el.auth.authActionId);
        const anon = new Set<string>();
        for (const op of el.operations ?? []) {
          if (op.allowAnonymous) anon.add(`${op.httpMethod}:${op.route}`);
        }
        prevServices.set(el.name.toLowerCase(), {
          authType: el.auth?.type ?? "none",
          authActionId: el.auth?.authActionId ?? "",
          anonOps: anon,
        });
      } else if (el.kind === "serverAction") {
        prevServerActions.set(el.name.toLowerCase(), JSON.stringify({ nodes: el.nodes, edges: el.edges }));
      } else if (el.kind === "siteProperty") {
        prevSiteProps.set(el.name.toLowerCase(), el.visibility ?? "");
      }
    }
  }

  for (const el of compiledElements) {
    if (el.kind === "exposedService") {
      if (el.auth?.authActionId) prevAuthActionIds.add(el.auth.authActionId);
      const prev = prevServices.get(el.name.toLowerCase());
      const nextAuth = el.auth?.type ?? "none";
      const nextAuthActionId = el.auth?.authActionId ?? "";
      if (prev && prev.authType !== "none" && nextAuth === "none") {
        diffs.push(`Compiled service "${el.name}" weakens auth from "${prev.authType}" to "none".`);
      }
      if (prev && prev.authActionId && prev.authActionId !== nextAuthActionId) {
        diffs.push(`Compiled service "${el.name}" changed authActionId from "${prev.authActionId}" to "${nextAuthActionId || "none"}".`);
      }
      for (const op of el.operations ?? []) {
        if (!op.allowAnonymous) continue;
        const key = `${op.httpMethod}:${op.route}`;
        if (!prev || !prev.anonOps.has(key)) {
          diffs.push(`Compiled service "${el.name}" exposes anonymous operation ${key}.`);
        }
      }
    } else if (el.kind === "serverAction") {
      const prevBody = prevServerActions.get(el.name.toLowerCase());
      const nextBody = JSON.stringify({ nodes: el.nodes, edges: el.edges });
      if (prevBody !== undefined && prevBody !== nextBody && (prevAuthActionIds.has(el.id) || /auth|bearer|jwt|role/i.test(el.name))) {
        diffs.push(`Authorization serverAction "${el.name}" body was modified.`);
      }
    } else if (el.kind === "siteProperty" && el.visibility === "public") {
      const prevVis = prevSiteProps.get(el.name.toLowerCase());
      if (prevVis !== "public") {
        diffs.push(`Site property "${el.name}" visibility set to "public".`);
      }
    }
  }
  return [...new Set(diffs)];
}

const FORBIDDEN_KEYS = new Set(["__proto__", "constructor", "prototype"]);
const SECRET_KEY_RE =
  /(?:^|_)(?:SECRET|TOKEN|PASSWORD|PASSWD|PRIVATE_KEY|API_KEY|AUTH_KEY|SIGNING_KEY|ENCRYPTION_KEY|DATABASE_URL|DB_URL|CONNECTION_STRING|REDIS_URL|JWT_SECRET|SESSION_SECRET)(?:$|_)/i;
const CREDENTIAL_URI_RE = /\b(?:postgres(?:ql)?|mysql|mongodb(?:\+srv)?|rediss?):\/\/[^:\s]+:[^@\s]+@/i;
const HTTP_METHODS = new Set(["GET", "POST", "PUT", "PATCH", "DELETE"]);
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
    if (item.variables !== undefined) {
      const nestedErr = validateEnvCollection(kind, item.variables);
      if (nestedErr) return nestedErr;
    }
  }
  return null;
}

function normalizeActionKey(name: string): string {
  return name.trim().toLowerCase().replace(/[^a-z0-9]+/g, "");
}

function collectKnownServerActions(model: Record<string, unknown>, existingProject?: Project): Set<string> {
  const names = new Set<string>();
  if (existingProject) {
    for (const el of existingProject.elements) {
      if (el.kind === "serverAction" && typeof el.name === "string" && el.name.trim()) {
        names.add(normalizeActionKey(el.name));
        names.add(el.id);
      }
    }
  }
  if (Array.isArray(model.serverActions)) {
    for (const sa of model.serverActions) {
      if (isPlainRecord(sa) && typeof sa.name === "string" && sa.name.trim()) {
        names.add(normalizeActionKey(sa.name));
      }
    }
  }
  return names;
}

/**
 * Validates `exposedServices` against the actual `BackendExposedServiceSpec` schema:
 * - `svc.auth` must be an object `{ type, keyName?, secretEnv?, authAction? }` (not a string).
 * - `svc.operations` must be an array of `BackendOperationSpec` (`name`, `method`, `route`, `action`, `allowAnonymous?`).
 * - Enforces #20 fail-closed invariant: every non-anonymous operation requires a non-`none` auth
 *   configuration with a valid `authAction` resolving to a declared/existing server action.
 */
function validateBackendAuthInvariants(model: Record<string, unknown>, existingProject?: Project): string | null {
  const services = model.exposedServices;
  if (services === undefined) return null;
  if (!Array.isArray(services)) {
    return "AI model exposedServices must be an array.";
  }
  const knownActions = collectKnownServerActions(model, existingProject);

  for (const svc of services) {
    if (!isPlainRecord(svc)) {
      return "AI model exposedService entry must be an object.";
    }
    const svcName = typeof svc.name === "string" && svc.name.trim() ? svc.name.trim() : "unknown";
    if (svc.endpoints !== undefined) {
      return `AI model exposedService "${svcName}" uses unsupported field "endpoints"; use "operations".`;
    }
    if (svc.auth !== undefined && !isPlainRecord(svc.auth)) {
      return `AI model exposedService "${svcName}" auth must be an object { type, ... }.`;
    }

    let authType = "none";
    let authAction = "";
    if (isPlainRecord(svc.auth)) {
      if (typeof svc.auth.type !== "string" || !ALLOWED_AUTH_TYPES.has(svc.auth.type)) {
        return `AI model exposedService "${svcName}" has unsupported auth.type "${String(svc.auth.type ?? "")}".`;
      }
      authType = svc.auth.type;
      authAction = typeof svc.auth.authAction === "string" ? svc.auth.authAction.trim() : "";
      if (authType !== "none") {
        if (!authAction) {
          return `AI model exposedService "${svcName}" declares auth.type "${authType}" without auth.authAction.`;
        }
        if (knownActions.size > 0 && !knownActions.has(normalizeActionKey(authAction)) && !knownActions.has(authAction)) {
          return `AI model exposedService "${svcName}" references missing authAction "${authAction}".`;
        }
      }
    }

    if (!Array.isArray(svc.operations)) {
      return `AI model exposedService "${svcName}" operations must be an array.`;
    }
    for (const op of svc.operations) {
      if (!isPlainRecord(op)) {
        return `AI model operation entry in "${svcName}" must be an object.`;
      }
      const opLabel = typeof op.name === "string" && op.name.trim() ? op.name.trim() : typeof op.route === "string" ? op.route : "unknown";
      const method = typeof op.method === "string" ? op.method.toUpperCase() : "";
      if (!HTTP_METHODS.has(method)) {
        return `AI model operation "${opLabel}" in "${svcName}" has invalid HTTP method "${String(op.method ?? "")}".`;
      }
      const allowAnonymous = op.allowAnonymous === true;
      if (!allowAnonymous && (authType === "none" || !authAction)) {
        return `AI model operation "${method} ${opLabel}" in "${svcName}" lacks valid authAction and does not explicitly opt in with allowAnonymous: true.`;
      }
      const opAction = typeof op.action === "string" ? op.action.trim() : "";
      if (opAction && knownActions.size > 0 && !knownActions.has(normalizeActionKey(opAction)) && !knownActions.has(opAction)) {
        return `AI model operation "${opLabel}" in "${svcName}" references missing action "${opAction}".`;
      }
    }
  }
  return null;
}

function detectSecurityDiff(kind: ProjectKind, model: Record<string, unknown>, existing?: Project): string[] {
  const diffs: string[] = [];
  if (kind === "backend" && Array.isArray(model.exposedServices)) {
    const existingServices = new Map<string, { authType: string; anonymousOps: Set<string> }>();
    if (existing) {
      for (const el of existing.elements) {
        if (el.kind === "exposedService") {
          const anon = new Set<string>();
          for (const op of el.operations ?? []) {
            if (op.allowAnonymous) anon.add(`${op.httpMethod}:${op.route}`);
          }
          existingServices.set(normalizeActionKey(el.name), {
            authType: el.auth?.type ?? "none",
            anonymousOps: anon,
          });
        }
      }
    }
    for (const svc of model.exposedServices) {
      if (!isPlainRecord(svc) || typeof svc.name !== "string") continue;
      const prev = existingServices.get(normalizeActionKey(svc.name));
      const nextAuthType = isPlainRecord(svc.auth) && typeof svc.auth.type === "string" ? svc.auth.type : "none";
      if (prev && prev.authType !== "none" && nextAuthType === "none") {
        diffs.push(`Service "${svc.name}" weakens auth from "${prev.authType}" to "none".`);
      }
      if (Array.isArray(svc.operations)) {
        for (const op of svc.operations) {
          if (!isPlainRecord(op) || op.allowAnonymous !== true) continue;
          const key = `${String(op.method ?? "").toUpperCase()}:${String(op.route ?? "")}`;
          if (!prev || !prev.anonymousOps.has(key)) {
            diffs.push(`Service "${svc.name}" exposes anonymous operation ${key}.`);
          }
        }
      }
    }
  }

  const envSources = [model.environments, model.envVars];
  for (const coll of envSources) {
    if (!Array.isArray(coll)) continue;
    for (const item of coll) {
      if (isPlainRecord(item) && isPubliclyExposedEnv(item)) {
        const name = typeof item.name === "string" ? item.name : typeof item.key === "string" ? item.key : "unknown";
        diffs.push(`Environment variable "${name}" is marked public.`);
      }
    }
  }
  return diffs;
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
    const authErr = validateBackendAuthInvariants(model, target.existingProject);
    if (authErr) {
      return { ok: false, error: authErr };
    }
  }

  const securityDiff = detectSecurityDiff(kind, model, target.existingProject);
  return {
    ok: true,
    requiresApproval: securityDiff.length > 0,
    securityDiff,
    candidateHash: computeCandidateHash({ kind, targetId: target.id, model }),
  };
}
