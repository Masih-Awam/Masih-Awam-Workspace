import { create } from "zustand";
import { DEFAULT_CANVAS_GRID_SIZE, type CanvasGridSize } from "@/domain/canvas-grid";
import type { StudioTab } from "@/domain/tree";
import type { ParameterGroup, TestLayer, Viewport } from "@/domain/model";
import type { TraceReport } from "@/domain/profiler";
import type { RunLine } from "@/domain/run";
import type { TestSuiteResult } from "@/domain/test-runner";

export type BottomTab = "truechange" | "debugger" | "tests" | "publish" | "migrations";
export type CanvasMode = "pan" | "select";
/** The one pane shown at a time on a phone. */
export type MobilePane = "elements" | "editor" | "properties" | "toolbox" | "output";

export interface PendingRunRequest {
  projectId: string;
  actionId: string;
  operationId?: string;
  handlerContext?: { serviceId: string; operationId: string };
}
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
  /** The parameter selected under an action in the tree, shown in Properties. */
  selectedParameter: { elementId: string; group: ParameterGroup; parameterId: string } | null;
  selectParameter: (elementId: string, group: ParameterGroup, parameterId: string) => void;
  /** A variable to scroll to and highlight in its list, set when a node leads to it. */
  focusedVariableId: string | null;
  focusVariable: (id: string | null) => void;
  mobilePane: MobilePane;
  setMobilePane: (pane: MobilePane) => void;
  treePanel: "elements" | "widgets";
  setTreePanel: (panel: "elements" | "widgets") => void;
  viewport: Viewport;
  setViewport: (viewport: Viewport) => void;
  canvasGridSize: CanvasGridSize;
  setCanvasGridSize: (size: CanvasGridSize) => void;
  canvasMode: CanvasMode;
  setCanvasMode: (mode: CanvasMode) => void;
  toggleCanvasMode: () => void;
  enter: (projectId: string, initialTab: StudioTab) => void;
  setTab: (tab: StudioTab) => void;
  diagramScope: string | null;
  setDiagramScope: (scope: string | null) => void;
  diagramNodeSizes: Record<string, { width: number; height: number }>;
  setDiagramNodeSize: (id: string, size: { width: number; height: number }) => void;
  openSchemaDiagram: (diagramId: string, scope: string) => void;
  openElement: (elementId: string) => void;
  openData: (elementId: string) => void;
  closeElement: (elementId: string) => void;
  activate: (elementId: string) => void;
  select: (elementId: string | null) => void;
  selectNode: (nodeId: string | null) => void;
  /** Whether the settings of the open External Service's protocol node are showing. */
  configuringService: boolean;
  setConfiguringService: (open: boolean) => void;
  back: () => void;
  forward: () => void;
  /** What the last run of a flow wrote, shown in the Debugger. */
  debugLines: RunLine[];
  debugTrace: TraceReport | null;
  debugRunning: boolean;
  debugRoleId: string | null;
  setDebugRole: (roleId: string | null) => void;
  /** What a run is called, such as "TryRestfulApi", while it is the last one. */
  debugTitle: string;
  startDebug: (title: string) => void;
  pushDebugLine: (line: RunLine) => void;
  setDebugTrace: (trace: TraceReport | null) => void;
  finishDebug: () => void;
  clearDebug: () => void;
  pendingRun: PendingRunRequest | null;
  lastRunRequest: PendingRunRequest | null;
  /** In-memory only (never persisted); stores non-sensitive test inputs by `${projectId}:${elementId}`. */
  debugInputMemory: Record<string, Record<string, unknown>>;
  openRunDialog: (req: PendingRunRequest) => void;
  closeRunDialog: () => void;
  setLastRunRequest: (req: PendingRunRequest | null) => void;
  rememberDebugInputs: (key: string, values: Record<string, unknown>) => void;
  sideSubTab: Record<TestLayer, "elements" | "tests">;
  setSideSubTab: (layer: TestLayer, subTab: "elements" | "tests") => void;
  testResults: Record<string, TestSuiteResult>;
  runningTestIds: string[];
  testRunError: { code: string; message: string } | null;
  setTestSuiteResult: (suiteId: string, result: TestSuiteResult) => void;
  setTestRunning: (suiteId: string, running: boolean) => void;
  setTestRunError: (err: { code: string; message: string } | null) => void;
  clearTestResults: () => void;
  showBottom: (tab: BottomTab) => void;
  toggleBottom: () => void;
  setBottomOpen: (open: boolean) => void;
}

export const useStudioStore = create<StudioState>()((set) => ({
  projectId: null,
  tab: null,
  diagramScope: null,
  diagramNodeSizes: {},
  openIds: [],
  activeId: null,
  selectedId: null,
  selectedNodeId: null,
  history: [],
  cursor: -1,
  bottomTab: "truechange",
  bottomOpen: true,
  selectedParameter: null,
  selectParameter: (elementId, group, parameterId) => set({ selectedId: elementId, selectedNodeId: null, selectedParameter: { elementId, group, parameterId } }),
  focusedVariableId: null,
  focusVariable: (focusedVariableId) => set({ focusedVariableId }),
  mobilePane: "elements",
  setMobilePane: (mobilePane) => set({ mobilePane }),
  treePanel: "elements",
  setTreePanel: (treePanel) => set({ treePanel }),
  viewport: "desktop",
  canvasGridSize: DEFAULT_CANVAS_GRID_SIZE,
  setCanvasGridSize: (canvasGridSize) => set({ canvasGridSize }),
  canvasMode: "pan",
  setCanvasMode: (canvasMode) => set({ canvasMode }),
  toggleCanvasMode: () => set((state) => ({ canvasMode: state.canvasMode === "pan" ? "select" : "pan" })),
  setViewport: (viewport) => set({ viewport }),
  enter: (projectId, initialTab) =>
    set({
      projectId,
      tab: initialTab,
      diagramScope: null,
      diagramNodeSizes: {},
      openIds: [],
      activeId: null,
      selectedId: null,
      selectedNodeId: null,
      mobilePane: "elements",
      treePanel: "elements",
      viewport: "desktop",
      debugRoleId: null,
      pendingRun: null,
      lastRunRequest: null,
      debugInputMemory: {},
      sideSubTab: { interface: "elements", handlers: "elements", logic: "elements", repository: "elements" },
      testResults: {},
      runningTestIds: [],
      testRunError: null,
      history: [],
      cursor: -1,
    }),
  setTab: (tab) => set({ tab }),
  setDiagramScope: (diagramScope) => set({ diagramScope }),
  setDiagramNodeSize: (id, size) =>
    set((state) => {
      const existing = state.diagramNodeSizes[id];
      if (existing && existing.width === size.width && existing.height === size.height) {
        return state;
      }
      return { diagramNodeSizes: { ...state.diagramNodeSizes, [id]: size } };
    }),
  openSchemaDiagram: (diagramId, scope) =>
    set((state) => {
      const history = [...state.history.slice(0, state.cursor + 1), diagramId];
      return {
        diagramScope: scope,
        openIds: state.openIds.includes(diagramId) ? state.openIds : [...state.openIds, diagramId],
        activeId: diagramId,
        selectedId: diagramId,
        selectedNodeId: null,
        mobilePane: "editor" as const,
        selectedParameter: null,
        history,
        cursor: history.length - 1,
      };
    }),
  openElement: (elementId) =>
    set((state) => {
      const history = [...state.history.slice(0, state.cursor + 1), elementId];
      return {
        openIds: state.openIds.includes(elementId) ? state.openIds : [...state.openIds, elementId],
        activeId: elementId,
        selectedId: elementId,
        selectedNodeId: null,
        // On a phone, opening an element from the tree shows it.
        mobilePane: "editor" as const,
        selectedParameter: null,
        history,
        cursor: history.length - 1,
      };
    }),
  openData: (elementId) => set((state) => {
    const tabId = dataTabId(elementId);
    const history = [...state.history.slice(0, state.cursor + 1), tabId];
    return { openIds: state.openIds.includes(tabId) ? state.openIds : [...state.openIds, tabId], activeId: tabId, selectedId: elementId, selectedNodeId: null, mobilePane: "editor" as const, history, cursor: history.length - 1 };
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
  select: (elementId) => set({ selectedId: elementId, selectedNodeId: null, selectedParameter: null }),
  selectNode: (selectedNodeId) => set({ selectedNodeId, selectedParameter: null }),
  configuringService: false,
  setConfiguringService: (configuringService) => set({ configuringService }),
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
  debugLines: [],
  debugTrace: null,
  debugRunning: false,
  debugRoleId: null,
  setDebugRole: (debugRoleId) => set({ debugRoleId }),
  debugTitle: "",
  startDebug: (debugTitle) => set({ debugTitle, debugLines: [], debugTrace: null, debugRunning: true, bottomTab: "debugger", bottomOpen: true }),
  pushDebugLine: (line) => set((state) => ({ debugLines: [...state.debugLines, line] })),
  setDebugTrace: (debugTrace) => set({ debugTrace }),
  finishDebug: () => set({ debugRunning: false }),
  clearDebug: () => set({ debugLines: [], debugTrace: null, debugTitle: "" }),
  pendingRun: null,
  lastRunRequest: null,
  debugInputMemory: {},
  openRunDialog: (pendingRun) => set({ pendingRun }),
  closeRunDialog: () => set({ pendingRun: null }),
  setLastRunRequest: (lastRunRequest) => set({ lastRunRequest }),
  rememberDebugInputs: (key, values) =>
    set((state) => ({
      debugInputMemory: { ...state.debugInputMemory, [key]: values },
    })),
  sideSubTab: { interface: "elements", handlers: "elements", logic: "elements", repository: "elements" },
  setSideSubTab: (layer, subTab) =>
    set((state) => ({
      sideSubTab: { ...state.sideSubTab, [layer]: subTab },
    })),
  testResults: {},
  runningTestIds: [],
  testRunError: null,
  setTestSuiteResult: (suiteId, result) =>
    set((state) => ({
      testResults: { ...state.testResults, [suiteId]: result },
    })),
  setTestRunning: (suiteId, running) =>
    set((state) => ({
      runningTestIds: running
        ? state.runningTestIds.includes(suiteId)
          ? state.runningTestIds
          : [...state.runningTestIds, suiteId]
        : state.runningTestIds.filter((id) => id !== suiteId),
    })),
  setTestRunError: (testRunError) => set({ testRunError }),
  clearTestResults: () => set({ testResults: {}, testRunError: null }),
  showBottom: (bottomTab) => set({ bottomTab, bottomOpen: true }),
  toggleBottom: () => set((state) => ({ bottomOpen: !state.bottomOpen })),
  setBottomOpen: (bottomOpen) => set({ bottomOpen }),
}));
