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

/** The work a candidate belongs to. A candidate is only ever merged into the same conversation, approval and contract. */
export interface CandidateScope {
  conversationId?: string | null;
  /** Set only by the explicit, user-authorized revalidation: a candidate that predates lineage may be adopted by that action alone. */
  adoptLegacy?: boolean;
  /** The exact retained candidate the caller loaded; staging refuses when the ledger now holds another one. */
  expectedCandidateId?: string;
  /** The server revision the candidate was generated against (captured before generation). */
  baseRevision?: string;
  operationId?: string;
  approvalRevision?: number;
  contractDigest?: string;
  catalogVersion?: string;
  taskId?: string;
}

/** The exact candidate that was merged, so only it is resolved after the commit. */
export interface CandidateRef {
  id: string;
  digest: string;
}

/** Why a retained candidate belongs to other work than `scope`, or null when it is the same work. */
export function scopeMismatch(record: api.RetainedCandidate, scope: CandidateScope | undefined): string | null {
  if (!scope) return null;
  const differs = (kept: string | number | undefined, now: string | number | null | undefined) => kept !== undefined && kept !== "" && kept !== 0 && now !== undefined && now !== null && kept !== now;
  if (differs(record.conversation_id, scope.conversationId)) return "another conversation";
  if (differs(record.approval_revision, scope.approvalRevision)) return "another approval revision";
  if (differs(record.contract_digest, scope.contractDigest)) return "another approved contract";
  // A legacy candidate without lineage is not silently adopted by work that has lineage.
  if (!record.conversation_id && !record.contract_digest && (scope.conversationId || scope.contractDigest) && !scope.adoptLegacy) return "no recorded lineage (it predates identity binding)";
  if (differs(record.catalog_version, scope.catalogVersion)) return "another catalog version";
  return null;
}

/** Retains a rejected candidate with its first-cause diagnostics. Returns an error message, or null when retained. */
export async function retainRejectedCandidate(
  projectId: string,
  model: ModelSpec,
  diagnostics: string[],
  traceId?: string,
  scope?: CandidateScope,
  expectedBaseRevision?: string,
): Promise<string | null> {
  try {
    await api.putCandidate(projectId, {
      status: "rejected",
      payload: JSON.stringify(model),
      diagnostics: diagnostics.slice(0, 50),
      ...(traceId ? { trace_id: traceId } : {}),
      ...(expectedBaseRevision ? { expected_base_revision: expectedBaseRevision } : {}),
      ...(scope?.conversationId ? { conversation_id: scope.conversationId } : {}),
      ...(scope?.operationId ? { operation_id: scope.operationId } : {}),
      ...(scope?.approvalRevision ? { approval_revision: scope.approvalRevision } : {}),
      ...(scope?.contractDigest ? { contract_digest: scope.contractDigest } : {}),
      ...(scope?.catalogVersion ? { catalog_version: scope.catalogVersion } : {}),
      ...(scope?.taskId ? { task_id: scope.taskId } : {}),
    });
    return null;
  } catch (err) {
    return `the rejected candidate could not be retained (${messageOf(err)})`;
  }
}

export type RetainedModel =
  | { kind: "none" }
  | { kind: "model"; model: ModelSpec; ref: CandidateRef }
  | { kind: "unrelated"; reason: string }
  | { kind: "stale"; reason: string }
  | { kind: "unavailable"; reason: string };

/** Loads the retained candidate to merge a scoped fix into. A stale or unreadable ledger stops execution. */
export async function loadRetainedModel(projectId: string, scope?: CandidateScope): Promise<RetainedModel> {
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
  const other = scopeMismatch(record, scope);
  if (other) return { kind: "unrelated", reason: `The retained candidate belongs to ${other}; it is never merged into this work. Discard it explicitly to continue.` };
  try {
    return { kind: "model", model: JSON.parse(record.payload) as ModelSpec, ref: { id: record.id, digest: record.digest } };
  } catch {
    return { kind: "unavailable", reason: "The retained candidate payload is not valid JSON." };
  }
}

/** Resolves exactly the candidate that was merged, after the commit is confirmed. A different, newer candidate is never deleted. */
export async function discardExactCandidate(projectId: string, ref: CandidateRef): Promise<string | null> {
  try {
    await api.deleteCandidate(projectId, ref.id, ref.digest);
    return null;
  } catch (err) {
    return `the committed candidate could not be resolved (${messageOf(err)})`;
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

/** The server's revision of the saved project, to quote when retaining a candidate. A failure stops: it is never guessed. */
export async function serverRevisionOf(projectId: string): Promise<{ revision: string } | { error: string }> {
  try {
    return { revision: await api.getProjectRevision(projectId) };
  } catch (err) {
    return { error: `The saved project's revision could not be read: ${messageOf(err)}` };
  }
}
