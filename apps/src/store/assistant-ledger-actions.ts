import { discardRetainedCandidate } from "./assistant-candidate";
import type { AssistantState } from "./assistant-store-helpers";

type Set = (partial: Partial<AssistantState>) => void;
type Get = () => AssistantState;

/** The two explicit, user-authorized operations on a retained candidate: fix its diagnostics once, or discard it when stale. */
export function ledgerActions(set: Set, get: Get): Pick<AssistantState, "fixBlockedIssues" | "discardStaleCandidate"> {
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
  };
}
