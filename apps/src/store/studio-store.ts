import { create } from "zustand";
import type { StudioTab } from "@/domain/tree";
import { createId } from "@/domain/ids";
import type { DraftRow } from "@/domain/pending";

export type BottomTab = "truechange" | "debugger" | "publish";
const DATA_TAB_PREFIX = "data:";
export const dataTabId = (elementId: string) => `${DATA_TAB_PREFIX}${elementId}`;
export const elementIdForTab = (tabId: string) => tabId.startsWith(DATA_TAB_PREFIX) ? tabId.slice(DATA_TAB_PREFIX.length) : tabId;
export const isDataTab = (tabId: string) => tabId.startsWith(DATA_TAB_PREFIX);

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
  dataDrafts: Record<string, DraftRow[]>;
  /** The Data rows as they were when last saved, so unsaved ones can be told apart and discarded. */
  savedDataDrafts: Record<string, DraftRow[]>;
  /** Keeps the current rows of these tables. */
  saveDataDrafts: (entityIds: readonly string[]) => void;
  /** Puts the rows of these tables back to the last saved ones. */
  discardDataDrafts: (entityIds: readonly string[]) => void;
  addDataDraft: (entityId: string) => void;
  updateDataDraft: (entityId: string, rowId: string, columnId: string, value: string) => void;
  removeDataDraft: (entityId: string, rowId: string) => void;
  enter: (projectId: string, initialTab: StudioTab) => void;
  setTab: (tab: StudioTab) => void;
  openElement: (elementId: string) => void;
  openData: (elementId: string) => void;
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
  dataDrafts: {},
  savedDataDrafts: {},
  saveDataDrafts: (entityIds) =>
    set((state) => ({
      savedDataDrafts: { ...state.savedDataDrafts, ...Object.fromEntries(entityIds.map((id) => [id, state.dataDrafts[id] ?? []])) },
    })),
  discardDataDrafts: (entityIds) =>
    set((state) => ({
      dataDrafts: { ...state.dataDrafts, ...Object.fromEntries(entityIds.map((id) => [id, state.savedDataDrafts[id] ?? []])) },
    })),
  addDataDraft: (entityId) => set((state) => ({ dataDrafts: { ...state.dataDrafts, [entityId]: [...(state.dataDrafts[entityId] ?? []), { id: createId(), values: {} }] } })),
  updateDataDraft: (entityId, rowId, columnId, value) => set((state) => ({ dataDrafts: { ...state.dataDrafts, [entityId]: (state.dataDrafts[entityId] ?? []).map((row) => row.id === rowId ? { ...row, values: { ...row.values, [columnId]: value } } : row) } })),
  removeDataDraft: (entityId, rowId) => set((state) => ({ dataDrafts: { ...state.dataDrafts, [entityId]: (state.dataDrafts[entityId] ?? []).filter((row) => row.id !== rowId) } })),
  enter: (projectId, initialTab) =>
    set({
      projectId,
      tab: initialTab,
      openIds: [],
      activeId: null,
      selectedId: null,
      selectedNodeId: null,
      dataDrafts: {},
      savedDataDrafts: {},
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
  openData: (elementId) => set((state) => {
    const tabId = dataTabId(elementId);
    const history = [...state.history.slice(0, state.cursor + 1), tabId];
    return { openIds: state.openIds.includes(tabId) ? state.openIds : [...state.openIds, tabId], activeId: tabId, selectedId: elementId, selectedNodeId: null, history, cursor: history.length - 1 };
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
        selectedId: state.selectedId === elementIdForTab(elementId) ? (activeId ? elementIdForTab(activeId) : null) : state.selectedId,
        selectedNodeId: null,
      };
    }),
  activate: (elementId) => set({ activeId: elementId, selectedId: elementIdForTab(elementId), selectedNodeId: null }),
  select: (elementId) => set({ selectedId: elementId, selectedNodeId: null }),
  selectNode: (selectedNodeId) => set({ selectedNodeId }),
  back: () =>
    set((state) => {
      if (state.cursor <= 0) return state;
      const cursor = state.cursor - 1;
      const id = state.history[cursor];
      return { cursor, activeId: id, selectedId: elementIdForTab(id), selectedNodeId: null };
    }),
  forward: () =>
    set((state) => {
      if (state.cursor >= state.history.length - 1) return state;
      const cursor = state.cursor + 1;
      const id = state.history[cursor];
      return { cursor, activeId: id, selectedId: elementIdForTab(id), selectedNodeId: null };
    }),
  showBottom: (bottomTab) => set({ bottomTab, bottomOpen: true }),
  toggleBottom: () => set((state) => ({ bottomOpen: !state.bottomOpen })),
  setBottomOpen: (bottomOpen) => set({ bottomOpen }),
}));
