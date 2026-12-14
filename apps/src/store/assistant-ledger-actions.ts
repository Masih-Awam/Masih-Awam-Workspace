import { MODEL_ROUTE } from "@/domain/assistant";
import { nextFixBatch } from "@/domain/diagnostic-batches";
import { runFixLoop } from "./assistant-fix-loop";
import { useProjectsStore } from "./projects-store";
import { discardRetainedCandidate, loadRetainedModel } from "./assistant-candidate";
import { isFinalBuild } from "./assistant-codegen-gate";
import { approvedActionsOf, approvedRoutesOf, candidateScopeOf, captureGenerationBase } from "./assistant-scope";
import { applyGeneratedScreens, buildVerificationOf, collectCodegenIssues, collectProjectIssues, collectTestStructureIssues, toPendingApproval, type AssistantState } from "./assistant-store-helpers";
import { createOperationTrace } from "./assistant-trace";
import { flushStages, noteStage } from "./assistant-trace-events";

type Set = (partial: Partial<AssistantState>) => void;
type Get = () => AssistantState;

/** Explicit user-authorized operations on a retained candidate or resuming an unfinished build. */
export function ledgerActions(set: Set, get: Get): Pick<AssistantState, "fixBlockedIssues" | "fixAllDiagnostics" | "discardStaleCandidate" | "revalidateRetained" | "resumeBuild"> {
  return {
    fixBlockedIssues: async () => {
      const issues = get().blockedIssues;
      if (issues.length === 0 || get().sending) return;
      set({ blockedIssues: [] });
      const project = useProjectsStore.getState().projects.find((p) => p.id === get().project?.id);
      await get().send("", "fix_validation", nextFixBatch(issues, project));
    },
    fixAllDiagnostics: () => runFixLoop(get, set),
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
        await captureGenerationBase(project.id);
        const retained = await loadRetainedModel(project.id, { ...candidateScopeOf(get().spec, get().activeId, project.id), adoptLegacy: true });
        if (retained.kind !== "model") {
          set({ error: retained.kind === "none" ? "No candidate is retained for this project." : retained.kind === "stale" ? retained.reason : "The retained candidate could not be read.", candidateStale: retained.kind === "stale" });
          return;
        }
        const spec = get().spec;
        const res = await applyGeneratedScreens([{ name: "Retained candidate", route: MODEL_ROUTE, html: "", model: {} }], project, null, { scope: { ...candidateScopeOf(spec, get().activeId, project.id), adoptLegacy: true, expectedCandidateId: retained.ref.id } });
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
        // Gates run in order and stop at the first that fails: later gates never run against a candidate already refused.
        let issues = collectProjectIssues(res.projectId, res.problems ?? []);
        if (issues.length === 0) issues = collectTestStructureIssues(res.projectId, approvedRoutesOf(spec), approvedActionsOf(spec));
        if (issues.length === 0) issues = await collectCodegenIssues(res.projectId, buildVerificationOf(get, set));
        noteStage(traceId, { stage: "revalidate", status: issues.length === 0 ? "ok" : "error", ...(issues.length > 0 ? { code: "verification_blocked", detail: issues[0] } : {}) });
        set(issues.length > 0 ? { blockedIssues: issues, error: `Verification blocked: ${issues.length} issue(s). First issue: ${issues[0]} [Trace: ${traceId}]` } : { error: null });
      } finally {
        set({ sending: false, activity: null });
        void flushStages(traceId);
      }
    },
    resumeBuild: async () => {
      const { activeId, sending, approvalStatus, project, spec } = get();
      if (!activeId || sending || (approvalStatus !== "idle" && approvalStatus !== "handoff_failed")) return;
      if (!project) return set({ error: "Select or create a project below, then click Resume Build to start building." });
      if (!isFinalBuild(spec)) {
        set({ approvalStatus: "starting_build", mode: "chat", error: null });
        await get().send("", "approve_handoff");
        return;
      }
      const traceId = createOperationTrace().traceId;
      set({ sending: true, error: null, blockedIssues: [], activity: "Running final build verification..." });
      try {
        let issues = collectProjectIssues(project.id, []);
        if (issues.length === 0) issues = collectTestStructureIssues(project.id, approvedRoutesOf(spec), approvedActionsOf(spec));
        if (issues.length === 0) issues = await collectCodegenIssues(project.id, buildVerificationOf(get, set));
        noteStage(traceId, { stage: "verify", status: issues.length === 0 ? "ok" : "error", ...(issues.length > 0 ? { code: "verification_blocked", detail: issues[0] } : {}) });
        set(issues.length > 0 ? { blockedIssues: issues, error: `Verification blocked: ${issues.length} issue(s). First issue: ${issues[0]} [Trace: ${traceId}]` } : { error: null });
      } finally {
        set({ sending: false, activity: null });
        void flushStages(traceId);
      }
    },
  };
}
