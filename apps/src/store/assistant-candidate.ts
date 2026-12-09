import * as api from "@/adapters/assistant-candidates-api";
import type { ModelSpec } from "@/domain/frontend-model-types";

/**
 * Durable retention of the exact generated model that did not become part of a saved project.
 *
 * The server stores it bound to its own revision of the project, so it survives reload and restart.
 * Nothing here is silent: every failure is returned to the caller, because not knowing whether a retained
 * candidate exists is a reason to stop, not to continue as if there were none.
 */

const messageOf = (err: unknown): string => (err instanceof Error ? err.message : String(err));

/** Retains a rejected candidate with its first-cause diagnostics. Returns an error message, or null when retained. */
export async function retainRejectedCandidate(
  projectId: string,
  model: ModelSpec,
  diagnostics: string[],
  traceId?: string,
): Promise<string | null> {
  try {
    await api.putCandidate(projectId, {
      status: "rejected",
      payload: JSON.stringify(model),
      diagnostics: diagnostics.slice(0, 50),
      ...(traceId ? { trace_id: traceId } : {}),
    });
    return null;
  } catch (err) {
    return `the rejected candidate could not be retained (${messageOf(err)})`;
  }
}

export type RetainedModel =
  | { kind: "none" }
  | { kind: "model"; model: ModelSpec }
  | { kind: "stale"; reason: string }
  | { kind: "unavailable"; reason: string };

/** Loads the retained candidate to merge a scoped fix into. A stale or unreadable ledger stops execution. */
export async function loadRetainedModel(projectId: string): Promise<RetainedModel> {
  let record: api.RetainedCandidate | null;
  try {
    record = await api.getCandidate(projectId);
  } catch (err) {
    return { kind: "unavailable", reason: `The retained candidate could not be read: ${messageOf(err)}` };
  }
  if (!record) return { kind: "none" };
  if (record.stale) {
    return {
      kind: "stale",
      reason:
        "The retained candidate is stale: the saved project changed after it was staged. " +
        "Discard it explicitly to continue; it is never replayed against a different revision.",
    };
  }
  try {
    return { kind: "model", model: JSON.parse(record.payload) as ModelSpec };
  } catch {
    return { kind: "unavailable", reason: "The retained candidate payload is not valid JSON." };
  }
}

/** Discards the retained candidate: only after a confirmed durable commit or an explicit, authorized discard. */
export async function discardRetainedCandidate(projectId: string): Promise<string | null> {
  try {
    const record = await api.getCandidate(projectId);
    if (record) await api.deleteCandidate(projectId, record.id);
    return null;
  } catch (err) {
    return `the retained candidate could not be discarded (${messageOf(err)})`;
  }
}

/**
 * What the Studio should offer after a reload, restored from the durable ledger: the diagnostics that block a retained
 * candidate (for an explicit single fix), or the fact that it is stale (for an explicit discard). A read failure only
 * means those buttons are not offered; every path that applies a candidate still reads the ledger and fails closed.
 */
export async function restoreLedgerState(projectId: string): Promise<{ blockedIssues: string[]; candidateStale: boolean }> {
  try {
    const record = await api.getCandidate(projectId);
    if (!record) return { blockedIssues: [], candidateStale: false };
    if (record.stale) return { blockedIssues: [], candidateStale: true };
    return { blockedIssues: record.status === "rejected" ? record.diagnostics.slice(0, 30) : [], candidateStale: false };
  } catch (err) {
    console.error(`[assistant] could not restore the candidate ledger state: ${messageOf(err)}`);
    return { blockedIssues: [], candidateStale: false };
  }
}
