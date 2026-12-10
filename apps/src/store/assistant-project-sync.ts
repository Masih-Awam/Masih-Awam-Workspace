import { useProjectsStore } from "./projects-store";
import {
  controller,
  saveActiveConversationId,
  saveActiveProject,
  setController,
  setUserStopped,
  type AssistantState,
  type SelectedProject,
} from "./assistant-store-helpers";

type Set = (partial: Partial<AssistantState>) => void;
type Get = () => AssistantState;

function resetConversationFields(project: SelectedProject | null): Partial<AssistantState> {
  return {
    project,
    activeId: null,
    mode: "chat",
    referenceProjects: [],
    messages: [],
    draft: null,
    activity: null,
    activitySteps: [],
    thinking: "",
    sending: false,
    approvalStatus: "idle",
    error: null,
    imageIssue: null,
    spec: null,
    lastFailedInput: null,
    blockedIssues: [],
    candidateStale: false,
    pendingApproval: null,
  };
}

/** Keeps assistant project binding synchronized with the active Studio route and project deletion. */
export function projectSyncActions(
  set: Set,
  get: Get,
): Pick<AssistantState, "setProject" | "toggleReferenceProject" | "syncRouteProject" | "clearDeletedProject"> {
  return {
    setProject: (project) => {
      if (get().activeId !== null && get().project !== null) return;
      saveActiveProject(project);
      set((s) => ({
        project,
        referenceProjects: project ? s.referenceProjects.filter((r) => r.id !== project.id) : s.referenceProjects,
      }));
    },

    toggleReferenceProject: (ref) => {
      const boundId = get().project?.id;
      if (boundId && ref.id === boundId) return;
      set((s) => {
        const exists = s.referenceProjects.some((r) => r.id === ref.id);
        return {
          referenceProjects: exists
            ? s.referenceProjects.filter((r) => r.id !== ref.id)
            : [...s.referenceProjects, ref].slice(0, 5),
        };
      });
    },

    syncRouteProject: (next) => {
      const current = get().project;
      if (next === null) {
        if (current === null && get().activeId === null && get().messages.length === 0) return;
        setUserStopped(false);
        controller?.abort();
        setController(null);
        saveActiveProject(null);
        saveActiveConversationId(null);
        set(resetConversationFields(null));
        return;
      }

      if (current?.id === next.id) {
        if (current.name !== next.name || current.kind !== next.kind) {
          saveActiveProject(next);
          set({ project: next });
        }
        return;
      }

      setUserStopped(false);
      controller?.abort();
      setController(null);
      saveActiveProject(next);
      saveActiveConversationId(null);
      set(resetConversationFields(next));
    },

    clearDeletedProject: (projectId) => {
      const state = get();
      if (state.project?.id === projectId) {
        state.syncRouteProject(null);
        return;
      }
      if (state.referenceProjects.some((r) => r.id === projectId)) {
        set({ referenceProjects: state.referenceProjects.filter((r) => r.id !== projectId) });
      }
    },
  };
}

/** Clears deleted projects from assistant state automatically when removed from projects store. */
export function subscribeProjectDeletions(getAssistantState: () => Pick<AssistantState, "clearDeletedProject">): void {
  useProjectsStore.subscribe((state, prev) => {
    if (prev.projects.length === 0) return;
    const currentIds = new Set(state.projects.map((p) => p.id));
    for (const old of prev.projects) {
      if (!currentIds.has(old.id)) {
        getAssistantState().clearDeletedProject(old.id);
      }
    }
  });
}
