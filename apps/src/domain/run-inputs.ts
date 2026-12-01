import type { ExposedServiceElement, FlowElement, Parameter, ServerActionElement, ServiceOperation, StructureElement, UiElement } from "./model";
import type { Project } from "./project";
import { defaultOf, fromJson } from "./run";

const SENSITIVE_FIELD_RE = /password|passwd|pwd|secret|token|api[_-]?key|hash|cookie|authorization|private[_-]?key|credential|passphrase/i;

export type JsonDrafts = Record<string, string>;

export function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function hasAnyNonEmptyValue(value: unknown): boolean {
  if (typeof value === "string") return value.trim().length > 0;
  if (typeof value === "number") return value !== 0;
  if (typeof value === "boolean") return value;
  if (Array.isArray(value)) return value.length > 0;
  if (isPlainObject(value)) return Object.values(value).some((entry) => hasAnyNonEmptyValue(entry));
  return false;
}

export function setNestedValue(
  root: Record<string, unknown>,
  path: readonly string[],
  value: unknown,
): Record<string, unknown> {
  if (path.length === 0) return root;
  const [head, ...rest] = path;
  if (rest.length === 0) {
    return { ...root, [head]: value };
  }
  const child = isPlainObject(root[head]) ? (root[head] as Record<string, unknown>) : {};
  return { ...root, [head]: setNestedValue(child, rest, value) };
}

export function getNestedValue(root: Record<string, unknown>, path: readonly string[]): unknown {
  let cursor: unknown = root;
  for (const segment of path) {
    if (!isPlainObject(cursor)) return undefined;
    cursor = cursor[segment];
  }
  return cursor;
}

export function mergeJsonDrafts(
  base: Record<string, unknown>,
  drafts: JsonDrafts,
  prefix: string,
): { ok: true; values: Record<string, unknown> } | { ok: false; message: string } {
  let next = base;
  for (const [key, raw] of Object.entries(drafts)) {
    if (!key.startsWith(`${prefix}:`)) continue;
    const path = key.slice(prefix.length + 1).split(".");
    const trimmed = raw.trim();
    if (trimmed === "") {
      next = setNestedValue(next, path, undefined);
      continue;
    }
    try {
      const parsed: unknown = JSON.parse(trimmed);
      next = setNestedValue(next, path, parsed);
    } catch {
      return { ok: false, message: `Invalid JSON in "${path.join(".")}".` };
    }
  }
  return { ok: true, values: next };
}

/** Whether an input field name carries a secret, credential, or token that should be masked and not remembered. */
export function isSensitiveFieldName(name: string): boolean {
  return SENSITIVE_FIELD_RE.test(name);
}

/** Resolves the Auth Middleware Server Action when a Handler operation uses protected "action" auth. */
export function resolveAuthMiddlewareAction(
  project: Project,
  handlerContext?: { service: ExposedServiceElement; operation: ServiceOperation },
): ServerActionElement | null {
  if (!handlerContext) return null;
  const { service, operation } = handlerContext;
  if (operation.allowAnonymous || service.auth.type !== "action" || !service.auth.authActionId) {
    return null;
  }
  return project.elements.find(
    (element): element is ServerActionElement => element.kind === "serverAction" && element.id === service.auth.authActionId,
  ) ?? null;
}

/** Whether running this action or handler operation requires prompting the user for test input values. */
export function needsInputPrompt(
  project: Project,
  action: FlowElement | UiElement,
  handlerContext?: { service: ExposedServiceElement; operation: ServiceOperation },
): boolean {
  if (action.inputs.length > 0) return true;
  const authAction = resolveAuthMiddlewareAction(project, handlerContext);
  return (authAction?.inputs.length ?? 0) > 0;
}

/** Builds a default plain object keyed by each input parameter's name. */
export function buildDefaultInputs(
  params: readonly Parameter[],
  structures: readonly StructureElement[],
): Record<string, unknown> {
  return Object.fromEntries(params.map((param) => [param.name, defaultOf(param, structures)]));
}

/** Normalizes raw form or JSON input values into typed runtime values matching each parameter definition. */
export function normalizeInputsForRun(
  params: readonly Parameter[],
  raw: Record<string, unknown>,
  structures: readonly StructureElement[],
): Record<string, unknown> {
  return Object.fromEntries(
    params.map((param) => [param.name, fromJson(raw[param.name], param, structures)]),
  );
}

/** Deep-merges remembered input values onto defaults, ignoring stale keys that no longer exist in defaults. */
export function mergeRememberedInputs(
  defaults: Record<string, unknown>,
  remembered?: Record<string, unknown>,
): Record<string, unknown> {
  if (!remembered) return defaults;
  const merged: Record<string, unknown> = {};
  for (const [key, defaultValue] of Object.entries(defaults)) {
    if (!(key in remembered)) {
      merged[key] = defaultValue;
      continue;
    }
    const rememberedValue = remembered[key];
    if (isPlainObject(defaultValue) && isPlainObject(rememberedValue)) {
      merged[key] = mergeRememberedInputs(defaultValue, rememberedValue);
    } else if (rememberedValue !== undefined) {
      merged[key] = rememberedValue;
    } else {
      merged[key] = defaultValue;
    }
  }
  return merged;
}

/** Recursively strips sensitive keys from plain objects before storing test inputs in memory. */
export function stripSensitiveValues(value: unknown): unknown {
  if (Array.isArray(value)) {
    return value.map((entry) => stripSensitiveValues(entry));
  }
  if (!isPlainObject(value)) {
    return value;
  }
  const cleaned: Record<string, unknown> = {};
  for (const [key, entry] of Object.entries(value)) {
    if (isSensitiveFieldName(key)) continue;
    cleaned[key] = stripSensitiveValues(entry);
  }
  return cleaned;
}
