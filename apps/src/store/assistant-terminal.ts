import type { AssistantCausalFailure } from "@/domain/assistant";
import type { AssistantContinuation } from "@/domain/assistant-continuation";

/**
 * Whether a terminal "done" event allows what it carries to be applied to the project.
 *
 * A failed, blocked, canceled or unknown outcome never does, even when the message holds an earlier model block that
 * looked valid: that block was not authorized by a successful turn, and the first failure must stay the visible result.
 * An explicitly authorized apply of an exact checkpoint is a separate operation, not a side effect of a failed turn.
 */
const APPLICABLE_OUTCOMES: ReadonlySet<string> = new Set(["completed", "verified_complete", "generated_unapplied", "applied_unverified", "incomplete_resumable"]);

export function terminalAllowsApply(done: { outcome?: string; failure?: AssistantCausalFailure | null }): boolean {
  if (done.failure) return false;
  return done.outcome !== undefined && APPLICABLE_OUTCOMES.has(done.outcome);
}

/**
 * Group barrier driver. The execution service generates one dependency group per operation and stops, issuing continuation
 * evidence bound to the group it acknowledged. The Workspace is the authority that validates and durably saves that group;
 * only evidence it has checked against what it actually saved authorizes the next group, once. This is continuation of the
 * approved plan, not a retry; a failed gate never reaches it.
 */
const MAX_GROUPS = 40;
const CLAIM_TTL_MS = 10 * 60 * 1000;
const state: { steps: number; active: boolean; checkpoint: { plan_id: string; completed_route_ids: string[] } | null } = { steps: 0, active: false, checkpoint: null };

const norm = (route: string): string => {
  const n = route.trim().toLowerCase();
  return n === "/" ? "/" : (n.startsWith("/") ? n : `/${n}`).replace(/\/+$/, "");
};

/** A user-started operation restarts the count and forgets any unused grant; a continuation keeps the count. */
export function beginOperation(): void {
  if (!state.active) state.steps = 0;
  state.active = false;
}

/** The checkpoint the next request must present, consumed once (a later request never reuses it). */
export function takeCheckpoint(): { plan_id: string; completed_route_ids: string[] } | undefined {
  const c = state.checkpoint;
  state.checkpoint = null;
  return c ?? undefined;
}

/** Marks a group as continued across reloads and tabs. Returns false when it was already claimed recently. */
function claimGroup(key: string): boolean {
  try {
    const storageKey = `assistant:group-claim:${key}`;
    const at = Number(localStorage.getItem(storageKey));
    if (Number.isFinite(at) && at > 0 && Date.now() - at < CLAIM_TTL_MS) return false;
    localStorage.setItem(storageKey, String(Date.now()));
  } catch {
    // No shared storage (private window): in-tab state still prevents a duplicate within this tab.
  }
  return true;
}

/**
 * Whether the group just verified authorizes the next one. Requires typed, failure-free continuation evidence, every
 * address of the acknowledged group present in what was saved, and a group that has not already been continued.
 */
export function authorizeNextGroup(done: { continuation?: AssistantContinuation; failure?: AssistantCausalFailure | null }, savedRoutes: readonly string[]): boolean {
  const c = done.continuation;
  if (done.failure || !c?.authorized || state.steps >= MAX_GROUPS || c.completedRoutes.length === 0) return false;
  const saved = new Set(savedRoutes.map(norm));
  if (!c.completedRoutes.every((route) => saved.has(norm(route)))) return false;
  if (!claimGroup(`${c.checkpoint.planId}:${[...c.checkpoint.completedRouteIds].sort().join(",")}`)) return false;
  state.steps += 1;
  state.active = true;
  state.checkpoint = { plan_id: c.checkpoint.planId, completed_route_ids: c.checkpoint.completedRouteIds };
  return true;
}
