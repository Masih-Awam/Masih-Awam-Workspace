import type { AssistantCausalFailure } from "@/domain/assistant";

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
 * Group barrier driver. Nexus generates one dependency group per operation and stops; the Workspace is the authority that
 * validates and durably checkpoints it. Only a group that passed every gate here authorizes the next one, which is
 * continuation of the approved plan (not a retry). A failed gate never reaches this: it stops and waits for an explicit action.
 */
const MAX_GROUPS = 40;
const groupContinuation = { steps: 0, active: false };

/** A user-started operation restarts the count; a continuation keeps it. */
export function beginOperation(): void {
  if (!groupContinuation.active) groupContinuation.steps = 0;
  groupContinuation.active = false;
}

/** Whether a verified group may authorize the next one. The count is bounded by the contract's route limit. */
export function authorizeNextGroup(done: { outcome?: string; failure?: AssistantCausalFailure | null }): boolean {
  if (done.failure || done.outcome !== "incomplete_resumable" || groupContinuation.steps >= MAX_GROUPS) return false;
  groupContinuation.steps += 1;
  groupContinuation.active = true;
  return true;
}
