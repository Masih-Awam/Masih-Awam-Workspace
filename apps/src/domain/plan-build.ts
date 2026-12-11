/**
 * Building an approved plan, screen after screen. The plan is the document the assistant delivered (`plan.json` in the
 * person's library); Nexus keeps no copy, so the plan goes back to it with every request for one screen.
 */

/** The most screens a plan has, and the most problems sent back with a repair. */
export const MAX_PLAN_SCREENS = 14;
export const MAX_ISSUES_SENT = 30;
/** Repairs of one screen after its first try, before the build stops and leaves the problems for the person. */
export const MAX_REPAIRS = 2;

/** One screen of a plan, as far as the Workspace needs to know it: the rest is the assistant's. */
export interface PlanScreenRef {
  id: string;
  name: string;
}

/** The plan as `plan.json` holds it. Only what the Workspace reads is typed; the whole object goes back to Nexus. */
export interface PlanFile {
  version: 1;
  kind: string;
  language: "id" | "en";
  request: string;
  plan: { shared: unknown[]; screens: (PlanScreenRef & Record<string, unknown>)[] };
  [key: string]: unknown;
}

/** One request to build a screen. */
export interface BuildRequest {
  plan: PlanFile;
  screen: number;
  built?: string[];
  issues?: string[];
}

const isRecord = (value: unknown): value is Record<string, unknown> => Boolean(value) && typeof value === "object" && !Array.isArray(value);

/** Reads a plan document's data; null when it is not a plan this version of the Workspace can build. */
export function parsePlanFile(text: string | undefined): PlanFile | null {
  if (!text) return null;
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    return null;
  }
  if (!isRecord(raw) || raw.version !== 1 || typeof raw.kind !== "string" || (raw.language !== "id" && raw.language !== "en")) return null;
  const plan = raw.plan;
  if (!isRecord(plan) || !Array.isArray(plan.shared) || !Array.isArray(plan.screens)) return null;
  if (plan.screens.length === 0 || plan.screens.length > MAX_PLAN_SCREENS) return null;
  for (const screen of plan.screens) {
    if (!isRecord(screen) || typeof screen.id !== "string" || typeof screen.name !== "string" || !screen.name.trim()) return null;
  }
  return raw as PlanFile;
}

/** Whether a plan is one to build here: a plan for a Frontend project. A plan for anything else stays a plan. */
export function isBuildable(plan: PlanFile): boolean {
  return plan.kind === "frontend";
}

/** The request for screen `index`, with what is built and the problems of the last try. */
export function buildRequestFor(plan: PlanFile, index: number, built: readonly string[], issues: readonly string[]): BuildRequest {
  const trimmed = issues.map((i) => i.trim().slice(0, 1_800)).filter(Boolean).slice(0, MAX_ISSUES_SENT);
  return { plan, screen: index, ...(built.length > 0 ? { built: [...built] } : {}), ...(trimmed.length > 0 ? { issues: trimmed } : {}) };
}

/** Where a plan build stands. */
export type PlanBuildStatus = "building" | "done" | "failed" | "stopped";

export interface PlanBuildState {
  status: PlanBuildStatus;
  /** The plan document being built. */
  documentId: string;
  total: number;
  /** The names of the screens built so far, in order. */
  built: string[];
  /** The screen being built (or the one that stopped the build). */
  current: string | null;
  /** The repair of the current screen, from zero for the first try. */
  repair: number;
  /** Why it stopped, when it did. */
  reason: string | null;
}

/** One line of what is happening, for the person. */
export function buildProgressLine(state: PlanBuildState): string {
  const n = state.built.length;
  switch (state.status) {
    case "building":
      return state.repair > 0 ? `Repairing screen ${n + 1} of ${state.total}: ${state.current ?? ""} (try ${state.repair + 1})` : `Building screen ${n + 1} of ${state.total}: ${state.current ?? ""}`;
    case "done":
      return `Built all ${state.total} screens.`;
    case "stopped":
      return `Stopped after ${n} of ${state.total} screens.`;
    case "failed":
      return `Stopped at screen ${n + 1} of ${state.total}${state.current ? ` (${state.current})` : ""}: ${state.reason ?? "it did not pass the checks"}`;
  }
}
