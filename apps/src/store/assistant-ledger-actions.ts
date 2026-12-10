import { MODEL_ROUTE } from "@/domain/assistant";
import { discardRetainedCandidate, loadRetainedModel } from "./assistant-candidate";
import { approvedActionsOf, approvedRoutesOf, candidateScopeOf } from "./assistant-scope";
import { applyGeneratedScreens, collectCodegenIssues, collectProjectIssues, collectTestAndCoverageIssues, toPendingApproval, type AssistantState } from "./assistant-store-helpers";
import { createOperationTrace } from "./assistant-trace";
import { flushStages, noteStage } from "./assistant-trace-events";

type Set = (partial: Partial<AssistantState>) => void;
type Get = () => AssistantState;

/** The two explicit, user-authorized operations on a retained candidate: fix its diagnostics once, or discard it when stale. */
export function ledgerActions(set: Set, get: Get): Pick<AssistantState, "fixBlockedIssues" | "discardStaleCandidate" | "revalidateRetained"> {
  return {
    fixBlockedIssues: async () => {
      const issues = get().blockedIssues;
      if (issues.length === 0 || get().sending) return;
      set({ blockedIssues: [] });
      await get().send("", "fix_validation", issues);
    },
    discardStaleCandidate: async () => {
      const projectId = get().project?.id;
      if (!projectId || !get().candidateStale || get().sending) return;
      const failure = await discardRetainedCandidate(projectId);
      if (failure) {
        set({ error: `Failed to discard the stale candidate: ${failure}` });
        return;
      }
      set({ candidateStale: false, error: null });
    },
    // Explicit and deterministic: the retained candidate goes through the same compiler, validator, tests, coverage and
    // build gates as a model reply, with no model call. If every gate passes it is committed; otherwise its diagnostics are refreshed.
    revalidateRetained: async () => {
      const project = get().project;
      if (!project || get().sending) return;
      const traceId = createOperationTrace().traceId;
      set({ sending: true, error: null, blockedIssues: [], activity: "Revalidating the retained candidate (no model call)..." });
      try {
        const retained = await loadRetainedModel(project.id);
        if (retained.kind !== "model") {
          set({ error: retained.kind === "none" ? "No candidate is retained for this project." : retained.kind === "stale" ? retained.reason : "The retained candidate could not be read.", candidateStale: retained.kind === "stale" });
          return;
        }
        const spec = get().spec;
        const res = await applyGeneratedScreens([{ name: "Retained candidate", route: MODEL_ROUTE, html: "", model: {} }], project, null, { scope: candidateScopeOf(spec, get().activeId) });
        if (res.requiresApproval && res.candidateHash) {
          set({ pendingApproval: toPendingApproval([], project, null, res), error: null });
          return;
        }
        if (!res.projectId) {
          const problems = res.problems ?? [];
          noteStage(traceId, { stage: "revalidate", status: "error", code: "candidate_rejected", detail: res.error ?? problems[0] ?? "rejected" });
          set({ blockedIssues: problems, candidateStale: res.staleCandidate === true, error: `Revalidation blocked: ${res.error ?? problems[0] ?? "the candidate was rejected"}` });
          return;
        }
        const issues = [...collectProjectIssues(res.projectId, res.problems ?? []), ...(await collectTestAndCoverageIssues(res.projectId, approvedRoutesOf(spec), approvedActionsOf(spec))), ...(await collectCodegenIssues(res.projectId))];
        noteStage(traceId, { stage: "revalidate", status: issues.length === 0 ? "ok" : "error", ...(issues.length > 0 ? { code: "verification_blocked", detail: issues[0] } : {}) });
        set(issues.length > 0 ? { blockedIssues: issues, error: `Verification blocked: ${issues.length} issue(s). First issue: ${issues[0]}` } : { error: null });
      } finally {
        set({ sending: false, activity: null });
        void flushStages(traceId);
      }
    },
  };
}
