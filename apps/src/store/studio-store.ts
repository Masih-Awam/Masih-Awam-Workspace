import { create } from "zustand";
import type { StudioTab } from "@/domain/tree";

export type BottomTab = "truechange" | "debugger" | "publish";

interface StudioState {
  projectId: string | null;
  tab: StudioTab | null;
  openIds: string[];
  activeId: string | null;
  selectedId: string | null;
  /** Node selected inside the active Server Action. */
  selectedNodeId: string | null;
  history: string[];
  cursor: number;
  bottomTab: BottomTab;
  bottomOpen: boolean;
  enter: (projectId: string, initialTab: StudioTab) => void;
  setTab: (tab: StudioTab) => void;
  openElement: (elementId: string) => void;
  closeElement: (elementId: string) => void;
  activate: (elementId: string) => void;
  select: (elementId: string | null) => void;
  selectNode: (nodeId: string | null) => void;
  back: () => void;
  forward: () => void;
  showBottom: (tab: BottomTab) => void;
  toggleBottom: () => void;
  setBottomOpen: (open: boolean) => void;
}

export const useStudioStore = create<StudioState>()((set) => ({
  projectId: null,
  tab: null,
  openIds: [],
  activeId: null,
  selectedId: null,
  selectedNodeId: null,
  history: [],
  cursor: -1,
  bottomTab: "truechange",
  bottomOpen: true,
  enter: (projectId, initialTab) =>
    set({
      projectId,
      tab: initialTab,
      openIds: [],
      activeId: null,
      selectedId: null,
      selectedNodeId: null,
      history: [],
      cursor: -1,
    }),
  setTab: (tab) => set({ tab }),
  openElement: (elementId) =>
    set((state) => {
      const history = [...state.history.slice(0, state.cursor + 1), elementId];
      return {
        openIds: state.openIds.includes(elementId) ? state.openIds : [...state.openIds, elementId],
        activeId: elementId,
        selectedId: elementId,
        selectedNodeId: null,
        history,
        cursor: history.length - 1,
      };
    }),
  closeElement: (elementId) =>
    set((state) => {
      const openIds = state.openIds.filter((id) => id !== elementId);
      const history = state.history.filter((id) => id !== elementId);
      const activeId =
        state.activeId === elementId ? (openIds[openIds.length - 1] ?? null) : state.activeId;
      return {
        openIds,
        history,
        cursor: history.length - 1,
        activeId,
        selectedId: state.selectedId === elementId ? activeId : state.selectedId,
        selectedNodeId: null,
      };
    }),
  activate: (elementId) => set({ activeId: elementId, selectedId: elementId, selectedNodeId: null }),
  select: (elementId) => set({ selectedId: elementId, selectedNodeId: null }),
  selectNode: (selectedNodeId) => set({ selectedNodeId }),
  back: () =>
    set((state) => {
      if (state.cursor <= 0) return state;
      const cursor = state.cursor - 1;
      const id = state.history[cursor];
      return { cursor, activeId: id, selectedId: id, selectedNodeId: null };
    }),
  forward: () =>
    set((state) => {
      if (state.cursor >= state.history.length - 1) return state;
      const cursor = state.cursor + 1;
      const id = state.history[cursor];
      return { cursor, activeId: id, selectedId: id, selectedNodeId: null };
    }),
  showBottom: (bottomTab) => set({ bottomTab, bottomOpen: true }),
  toggleBottom: () => set((state) => ({ bottomOpen: !state.bottomOpen })),
  setBottomOpen: (bottomOpen) => set({ bottomOpen }),
}));
