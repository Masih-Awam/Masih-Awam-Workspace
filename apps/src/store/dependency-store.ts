import { create } from "zustand";
import {
  getDependencyAuditApi,
  getDependencyDiffApi,
  getDependencyExplainApi,
  getDependencyGraphApi,
  getDependencySummaryApi,
  startDependencyAuditApi,
} from "@/adapters/dependencies-graph-api";
import type {
  DependencyAuditRecord,
  DependencyAuditSummary,
  DependencyExplain,
  DependencyFilter,
  DependencyGraphData,
  DependencyRevisionDiff,
  DependencyScopeFilter,
  DependencySummaryResponse,
  DependencyView,
} from "@/domain/dependency-graph";

export interface DependencyState {
  projectId: string | null;
  summaryRootId: string;
  viewTouched: boolean;
  summary: DependencySummaryResponse | null;
  summaryLoading: boolean;
  summaryRefreshing: boolean;
  summaryError: string | null;

  graph: DependencySummaryResponse | null;
  graphLoading: boolean;
  graphRefreshing: boolean;
  graphError: string | null;
  graphHasMore: boolean;
  graphNextCursor: string | null;
  graphFocusNodeId: string | null;

  explain: DependencyExplain | null;
  explainNodeId: string | null;
  explainLoading: boolean;
  explainError: string | null;

  audit: DependencyAuditRecord | null;
  lastKnownAudit: DependencyAuditRecord | null;
  auditLoading: boolean;
  auditError: string | null;
  scanStarting: boolean;
  scanError: string | null;

  diff: DependencyRevisionDiff | null;
  diffLoading: boolean;
  diffError: string | null;

  rootId: string;
  query: string;
  filter: DependencyFilter;
  scopeFilter: DependencyScopeFilter;
  selectedNodeId: string | null;
  view: DependencyView;
  inspectorOpen: boolean;

  reset: () => void;
  cancelReads: () => void;
  setRootId: (rootId: string) => void;
  setQuery: (query: string) => void;
  setFilter: (filter: DependencyFilter) => void;
  setScopeFilter: (scope: DependencyScopeFilter) => void;
  setView: (view: DependencyView) => void;
  initializeView: (view: DependencyView) => void;
  selectNode: (nodeId: string | null, options?: { openInspector?: boolean }) => void;
  setInspectorOpen: (open: boolean) => void;

  loadSummary: (projectId: string, revision: number, options?: { force?: boolean }) => Promise<void>;
  loadGraph: (
    projectId: string,
    revision: number,
    options?: { force?: boolean; nodeId?: string; depth?: number; cursor?: number; append?: boolean },
  ) => Promise<void>;
  loadExplain: (projectId: string, revision: number, nodeId: string) => Promise<void>;
  loadAudit: (projectId: string, auditId: string) => Promise<void>;
  startAudit: (
    projectId: string,
    revision: number,
    rootId: string,
    coordinates?: Array<{ ecosystem: string; name: string; version: string }>,
  ) => Promise<boolean>;
  clearScanError: () => void;
  loadDiff: (projectId: string, from: number, to: number, rootId?: string) => Promise<void>;
}

const INITIAL_DATA = {
  projectId: null as string | null,
  summaryRootId: "",
  viewTouched: false,
  summary: null as DependencySummaryResponse | null,
  summaryLoading: false,
  summaryRefreshing: false,
  summaryError: null as string | null,
  graph: null as DependencySummaryResponse | null,
  graphLoading: false,
  graphRefreshing: false,
  graphError: null as string | null,
  graphHasMore: false,
  graphNextCursor: null as string | null,
  graphFocusNodeId: null as string | null,
  explain: null as DependencyExplain | null,
  explainNodeId: null as string | null,
  explainLoading: false,
  explainError: null as string | null,
  audit: null as DependencyAuditRecord | null,
  lastKnownAudit: null as DependencyAuditRecord | null,
  auditLoading: false,
  auditError: null as string | null,
  scanStarting: false,
  scanError: null as string | null,
  diff: null as DependencyRevisionDiff | null,
  diffLoading: false,
  diffError: null as string | null,
  rootId: "",
  query: "",
  filter: "all" as DependencyFilter,
  scopeFilter: "all" as DependencyScopeFilter,
  selectedNodeId: null as string | null,
  view: "graph" as DependencyView,
  inspectorOpen: true,
};

let summaryCtrl: AbortController | null = null;
let graphCtrl: AbortController | null = null;
let explainCtrl: AbortController | null = null;
let auditCtrl: AbortController | null = null;
let diffCtrl: AbortController | null = null;
let auditPollTimer: ReturnType<typeof setTimeout> | null = null;
let summarySeq = 0;
let graphSeq = 0;
let explainSeq = 0;
let auditSeq = 0;
let diffSeq = 0;

function abortAll() {
  summaryCtrl?.abort();
  graphCtrl?.abort();
  explainCtrl?.abort();
  auditCtrl?.abort();
  diffCtrl?.abort();
  summaryCtrl = graphCtrl = explainCtrl = auditCtrl = diffCtrl = null;
  if (auditPollTimer) {
    clearTimeout(auditPollTimer);
    auditPollTimer = null;
  }
  summarySeq++;
  graphSeq++;
  explainSeq++;
  auditSeq++;
  diffSeq++;
}

function mergeGraphPages(prev: DependencyGraphData, next: DependencyGraphData): DependencyGraphData {
  const nodeMap = new Map(prev.nodes.map((n) => [n.instanceId, n]));
  for (const n of next.nodes) nodeMap.set(n.instanceId, n);
  const edgeKey = (e: DependencyGraphData["edges"][number]) => `${e.fromId}|${e.toId}|${e.kind}|${e.requirement ?? ""}`;
  const edgeMap = new Map(prev.edges.map((e) => [edgeKey(e), e]));
  for (const e of next.edges) edgeMap.set(edgeKey(e), e);
  return {
    ...next,
    nodes: [...nodeMap.values()],
    edges: [...edgeMap.values()],
    coverage: {
      ...next.coverage,
      page: next.coverage.page,
      hiddenNodes: Math.max(0, (next.coverage.totalNodes || 0) - nodeMap.size),
    },
  };
}

function provisionalAudit(summary: DependencyAuditSummary): DependencyAuditRecord {
  return { ...summary, findings: [] };
}

function isTerminalAuditStatus(status: string | undefined): boolean {
  return status !== "scanning";
}

export const useDependencyStore = create<DependencyState>((set, get) => {
  const schedulePoll = (projectId: string, auditId: string, seq: number) => {
    if (auditPollTimer) clearTimeout(auditPollTimer);
    const tick = async () => {
      if (seq !== auditSeq || get().projectId !== projectId) return;
      if (typeof document !== "undefined" && document.hidden) {
        auditPollTimer = setTimeout(() => void tick(), 1200);
        return;
      }
      const ctrl = new AbortController();
      auditCtrl = ctrl;
      const res = await getDependencyAuditApi(projectId, auditId, ctrl.signal);
      if (seq !== auditSeq || get().projectId !== projectId) return;
      if (!res.ok) {
        set({ auditLoading: false, auditError: res.message });
        if (res.status === 0 && res.code === "aborted") return;
        // Transient polling error: keep last state and retry while still scanning.
        auditPollTimer = setTimeout(() => void tick(), 1500);
        return;
      }
      set((state) => ({
        audit: res.data,
        auditLoading: false,
        auditError: null,
        lastKnownAudit:
          res.data.status === "scanning" || (res.data.status === "failed" && res.data.findings.length === 0)
            ? state.lastKnownAudit
            : null,
      }));
      if (res.data.status === "scanning") {
        auditPollTimer = setTimeout(() => void tick(), 900);
      }
    };
    auditPollTimer = setTimeout(() => void tick(), 900);
  };

  return {
    ...INITIAL_DATA,

    reset: () => {
      abortAll();
      set({ ...INITIAL_DATA });
    },

    cancelReads: () => {
      summaryCtrl?.abort();
      graphCtrl?.abort();
      explainCtrl?.abort();
      diffCtrl?.abort();
      summaryCtrl = graphCtrl = explainCtrl = diffCtrl = null;
      if (auditPollTimer) {
        clearTimeout(auditPollTimer);
        auditPollTimer = null;
      }
      auditCtrl?.abort();
      auditCtrl = null;
      summarySeq++;
      graphSeq++;
      explainSeq++;
      diffSeq++;
      auditSeq++;
      set({ summaryLoading: false, summaryRefreshing: false, graphLoading: false, graphRefreshing: false, explainLoading: false, diffLoading: false, auditLoading: false });
    },

    setRootId: (rootId) => {
      if (get().rootId === rootId) return;
      graphCtrl?.abort();
      explainCtrl?.abort();
      if (auditPollTimer) clearTimeout(auditPollTimer);
      graphSeq++;
      explainSeq++;
      set({
        rootId,
        summaryRootId: "",
        graph: null,
        graphError: null,
        graphLoading: false,
        graphRefreshing: false,
        graphHasMore: false,
        graphNextCursor: null,
        graphFocusNodeId: null,
        explain: null,
        explainNodeId: null,
        explainError: null,
        explainLoading: false,
        selectedNodeId: null,
        diff: null,
        diffError: null,
      });
    },

    setQuery: (query) => set({ query }),
    setFilter: (filter) => set({ filter }),
    setScopeFilter: (scopeFilter) => set({ scopeFilter }),
    setView: (view) => set({ view, viewTouched: true }),
    initializeView: (view) => {
      if (!get().viewTouched) set({ view });
    },
    selectNode: (nodeId, options) => {
      explainSeq++;
      explainCtrl?.abort();
      explainCtrl = null;
      set((state) => ({
        selectedNodeId: nodeId,
        explain: state.selectedNodeId === nodeId ? state.explain : null,
        explainNodeId: null,
        explainError: null,
        explainLoading: false,
        inspectorOpen: options?.openInspector ?? (nodeId ? true : state.inspectorOpen),
      }));
    },
    setInspectorOpen: (open) => set({ inspectorOpen: open }),

    loadSummary: async (projectId, revision, options) => {
      const state = get();
      const rootId = state.rootId;
      if (!options?.force && state.projectId === projectId && state.summary && state.summaryRootId === rootId && state.summaryLoading === false && state.summaryRefreshing === false) {
        // Same project/root summary already present: keep it (stale handling is derived from revision mismatch).
        return;
      }
      const seq = ++summarySeq;
      summaryCtrl?.abort();
      const ctrl = new AbortController();
      summaryCtrl = ctrl;
      const isRefresh = Boolean(state.summary && state.projectId === projectId);
      const resetForSwitch: Partial<DependencyState> = state.projectId !== projectId
        ? { ...INITIAL_DATA, projectId, view: state.view }
        : {};
      set({
        ...resetForSwitch,
        projectId,
        summaryLoading: !isRefresh,
        summaryRefreshing: isRefresh,
        summaryError: null,
      });
      const res = await getDependencySummaryApi(projectId, { revision, rootId: rootId || undefined }, ctrl.signal);
      if (seq !== summarySeq || get().projectId !== projectId) return;
      if (!res.ok) {
        if (res.code === "aborted") return;
        set({ summaryLoading: false, summaryRefreshing: false, summaryError: res.message });
        return;
      }
      const nextSummary = res.data;
      let auditRecord: DependencyAuditRecord | null = null;
      const previousAudit = get().audit;
      if (nextSummary.audit?.id) {
        if (previousAudit && previousAudit.id === nextSummary.audit.id && previousAudit.findings.length > 0) {
          auditRecord = previousAudit;
        } else {
          auditRecord = provisionalAudit(nextSummary.audit);
        }
      }
      set({
        summary: nextSummary,
        summaryRootId: rootId,
        summaryLoading: false,
        summaryRefreshing: false,
        summaryError: null,
        audit: auditRecord,
        auditError: null,
        ...(nextSummary.audit && nextSummary.audit.status !== "scanning" && auditRecord && auditRecord.findings.length === 0 && auditRecord.id === nextSummary.audit.id && previousAudit?.id !== nextSummary.audit.id
          ? { auditLoading: true }
          : {}),
      });
      if (nextSummary.audit?.id) {
        void get().loadAudit(projectId, nextSummary.audit.id);
      } else {
        set({ audit: null, auditLoading: false });
      }
    },

    loadAudit: async (projectId, auditId) => {
      const seq = ++auditSeq;
      auditCtrl?.abort();
      if (auditPollTimer) clearTimeout(auditPollTimer);
      const ctrl = new AbortController();
      auditCtrl = ctrl;
      set((state) => ({
        auditLoading: true,
        auditError: null,
        audit:
          state.audit && state.audit.id === auditId
            ? state.audit
            : state.summary?.audit?.id === auditId
              ? provisionalAudit(state.summary.audit)
              : state.audit,
      }));
      const res = await getDependencyAuditApi(projectId, auditId, ctrl.signal);
      if (seq !== auditSeq || get().projectId !== projectId) return;
      if (!res.ok) {
        if (res.code === "aborted") return;
        set({ auditLoading: false, auditError: res.message });
        return;
      }
      set({ audit: res.data, auditLoading: false, auditError: null });
      if (res.data.status === "scanning") {
        schedulePoll(projectId, auditId, seq);
      }
    },

    startAudit: async (projectId, revision, rootId, coordinates) => {
      const state = get();
      const snapshot = state.audit;
      const seq = ++auditSeq;
      auditCtrl?.abort();
      if (auditPollTimer) clearTimeout(auditPollTimer);
      set({
        scanStarting: true,
        scanError: null,
        auditError: null,
        lastKnownAudit:
          snapshot && snapshot.status !== "scanning" && snapshot.findings.length > 0 && snapshot.revision === revision
            ? snapshot
            : state.lastKnownAudit,
      });
      const ctrl = new AbortController();
      auditCtrl = ctrl;
      const res = await startDependencyAuditApi(
        projectId,
        { revision, rootId: rootId || undefined, coordinates, confirm: true },
        ctrl.signal,
      );
      if (seq !== auditSeq || get().projectId !== projectId) return false;
      if (!res.ok) {
        if (res.code === "aborted") return false;
        set({ scanStarting: false, scanError: res.message, auditError: res.message });
        return false;
      }
      const record = res.data;
      set((s) => ({
        scanStarting: false,
        audit: record,
        auditError: null,
        lastKnownAudit:
          record.status === "scanning" || (record.status === "failed" && record.findings.length === 0)
            ? s.lastKnownAudit
            : null,
      }));
      if (record.status === "scanning") {
        schedulePoll(projectId, record.id, seq);
      }
      return true;
    },

    clearScanError: () => set({ scanError: null, auditError: null }),

    loadGraph: async (projectId, revision, options) => {
      const state = get();
      if (!options?.force && !options?.append && !options?.nodeId && state.graph && state.projectId === projectId && state.graph.revision === revision && !state.graphLoading) {
        return;
      }
      const seq = ++graphSeq;
      graphCtrl?.abort();
      const ctrl = new AbortController();
      graphCtrl = ctrl;
      const isRefresh = Boolean(state.graph && state.projectId === projectId && !options?.append && !options?.nodeId);
      set({
        projectId,
        graphLoading: !isRefresh && !options?.append,
        graphRefreshing: isRefresh || Boolean(options?.append),
        graphError: null,
      });
      const res = await getDependencyGraphApi(
        projectId,
        {
          revision,
          rootId: state.rootId || undefined,
          nodeId: options?.nodeId,
          depth: options?.depth,
          cursor: options?.append && options.cursor ? options.cursor : undefined,
        },
        ctrl.signal,
      );
      if (seq !== graphSeq || get().projectId !== projectId) return;
      if (!res.ok) {
        if (res.code === "aborted") return;
        set({ graphLoading: false, graphRefreshing: false, graphError: res.message });
        return;
      }
      const data = res.data;
      set((prev) => {
        const merged = options?.append && prev.graph && !options?.nodeId ? mergeGraphPages(prev.graph, data) : data;
        return {
          graph: merged,
          graphLoading: false,
          graphRefreshing: false,
          graphError: null,
          graphFocusNodeId: options?.nodeId ?? null,
          graphHasMore: Boolean(data.coverage?.hasMore || data.coverage?.truncated),
          graphNextCursor: data.coverage?.nextCursor ?? null,
          // Keep the audit summary from the fresh graph metadata when available.
          audit: prev.audit ?? (data.audit ? provisionalAudit(data.audit) : null),
        };
      });
    },

    loadExplain: async (projectId, revision, nodeId) => {
      const seq = ++explainSeq;
      explainCtrl?.abort();
      const ctrl = new AbortController();
      explainCtrl = ctrl;
      set({ explainLoading: true, explainError: null, explainNodeId: nodeId });
      const res = await getDependencyExplainApi(projectId, nodeId, revision, ctrl.signal);
      if (seq !== explainSeq || get().projectId !== projectId || get().selectedNodeId !== nodeId) return;
      if (!res.ok) {
        if (res.code === "aborted") return;
        set({ explainLoading: false, explainError: res.message, explain: null });
        return;
      }
      set({ explain: res.data, explainLoading: false, explainError: null, explainNodeId: nodeId });
    },

    loadDiff: async (projectId, from, to, rootId) => {
      const seq = ++diffSeq;
      diffCtrl?.abort();
      const ctrl = new AbortController();
      diffCtrl = ctrl;
      set({ diffLoading: true, diffError: null });
      const res = await getDependencyDiffApi(projectId, from, to, rootId || undefined, ctrl.signal);
      if (seq !== diffSeq || get().projectId !== projectId) return;
      if (!res.ok) {
        if (res.code === "aborted") return;
        set({ diffLoading: false, diffError: res.message });
        return;
      }
      set({ diff: res.data, diffLoading: false, diffError: null });
    },
  };
});

export function isAuditTerminal(status: string | undefined): boolean {
  return isTerminalAuditStatus(status);
}
