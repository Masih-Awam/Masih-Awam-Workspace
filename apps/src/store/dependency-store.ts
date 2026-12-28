import { create } from "zustand";
import {
  createDependencyAuditConsentApi,
  getDependencyAuditApi,
  getDependencyAuditPreviewApi,
  getDependencyExplainApi,
  getDependencySummaryApi,
  startDependencyAuditApi,
} from "@/adapters/dependencies-graph-api";
import {
  auditMatchesSummary,
  isAuditExpired,
  type DependencyAuditPreview,
  type DependencyAuditRecord,
  type DependencyAuditScopeApproval,
  type DependencyAuditSummary,
  type DependencyExplain,
  type DependencyFilter,
  type DependencyScopeFilter,
  type DependencyRoot,
  type DependencySummaryResponse,
} from "@/domain/dependency-graph";

export type DependencyLoadOutcome = "applied" | "skipped" | "error";

export interface DependencyState {
  projectId: string | null;
  summaryRootId: string | null;
  summary: DependencySummaryResponse | null;
  rootsCatalog: DependencyRoot[];
  summaryLoading: boolean;
  summaryRefreshing: boolean;
  summaryError: string | null;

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
  auditPreview: DependencyAuditPreview | null;
  auditPreviewPage: number;
  auditPreviewLoading: boolean;
  auditPreviewError: string | null;
  lastApprovedScope: (DependencyAuditScopeApproval & { revision: number; rootId: string }) | null;

  rootId: string;
  query: string;
  filter: DependencyFilter;
  scopeFilter: DependencyScopeFilter;
  selectedNodeId: string | null;

  reset: () => void;
  cancelReads: () => void;
  setRootId: (rootId: string) => void;
  setQuery: (query: string) => void;
  setFilter: (filter: DependencyFilter) => void;
  setScopeFilter: (scope: DependencyScopeFilter) => void;
  selectNode: (nodeId: string | null) => void;

  loadSummary: (projectId: string, revision: number, options?: { force?: boolean }) => Promise<DependencyLoadOutcome>;
  loadExplain: (projectId: string, revision: number, nodeId: string) => Promise<void>;
  loadAudit: (projectId: string, auditId: string) => Promise<DependencyLoadOutcome>;
  loadAuditPreview: (projectId: string, revision: number, rootId: string, page?: number) => Promise<void>;
  startAudit: (
    projectId: string,
    revision: number,
    rootId: string,
    approval?: DependencyAuditScopeApproval,
  ) => Promise<boolean>;
  clearScanError: () => void;
}

const INITIAL_DATA = {
  projectId: null as string | null,
  summaryRootId: null as string | null,
  summary: null as DependencySummaryResponse | null,
  rootsCatalog: [] as DependencyRoot[],
  summaryLoading: false,
  summaryRefreshing: false,
  summaryError: null as string | null,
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
  auditPreview: null as DependencyAuditPreview | null,
  auditPreviewPage: 1,
  auditPreviewLoading: false,
  auditPreviewError: null as string | null,
  lastApprovedScope: null as (DependencyAuditScopeApproval & { revision: number; rootId: string }) | null,
  rootId: "",
  query: "",
  filter: "all" as DependencyFilter,
  scopeFilter: "all" as DependencyScopeFilter,
  selectedNodeId: null as string | null,
};

const AUDIT_POLL_INTERVAL_MS = 900;
const MAX_AUDIT_POLL_ATTEMPTS = 200;

let summaryCtrl: AbortController | null = null;
let explainCtrl: AbortController | null = null;
let auditCtrl: AbortController | null = null;
let previewCtrl: AbortController | null = null;
let auditPollTimer: ReturnType<typeof setTimeout> | null = null;
let auditPollCleanup: (() => void) | null = null;
let summarySeq = 0;
let explainSeq = 0;
let auditSeq = 0;
let previewSeq = 0;
let summaryInFlight: { key: string; promise: Promise<DependencyLoadOutcome> } | null = null;

interface PendingScanStart {
  seq: number;
  projectId: string;
  revision: number;
  rootId: string;
}

let pendingScanStart: PendingScanStart | null = null;

function pendingScanMatches(projectId: string, revision: number, rootId: string): boolean {
  return Boolean(
    pendingScanStart &&
      pendingScanStart.projectId === projectId &&
      pendingScanStart.revision === revision &&
      pendingScanStart.rootId === rootId,
  );
}

function clearPendingScan(seq?: number): boolean {
  if (seq !== undefined && pendingScanStart?.seq !== seq) return false;
  pendingScanStart = null;
  return true;
}

function clearAuditPollTimer(): void {
  if (auditPollTimer !== null) {
    clearTimeout(auditPollTimer);
    auditPollTimer = null;
  }
}

function clearAuditPoll(): void {
  clearAuditPollTimer();
  if (auditPollCleanup) {
    auditPollCleanup();
    auditPollCleanup = null;
  }
}

function abortAll(): void {
  summaryCtrl?.abort();
  explainCtrl?.abort();
  auditCtrl?.abort();
  previewCtrl?.abort();
  summaryCtrl = explainCtrl = auditCtrl = previewCtrl = null;
  clearAuditPoll();
  clearPendingScan();
  summaryInFlight = null;
  summarySeq++;
  explainSeq++;
  auditSeq++;
  previewSeq++;
}

function provisionalAudit(summary: DependencyAuditSummary): DependencyAuditRecord {
  return { ...summary, findings: [] };
}

function normalizeAuditRecord(record: DependencyAuditRecord): DependencyAuditRecord {
  return {
    ...record,
    findings: Array.isArray(record.findings) ? record.findings : [],
    exclusions: Array.isArray(record.exclusions) ? record.exclusions : [],
  };
}

function retainLastKnown(previous: DependencyAuditRecord | null, record: DependencyAuditRecord): DependencyAuditRecord | null {
  return record.status === "scanning" || (record.status === "failed" && record.findings.length === 0)
    ? previous
    : null;
}

function auditInCurrentScope(
  record: DependencyAuditRecord | DependencyAuditSummary | null | undefined,
  summary: DependencySummaryResponse | null | undefined,
  rootId: string,
): boolean {
  if (!record) return false;
  return Boolean(summary && auditMatchesSummary(record, summary, rootId));
}

function retainIfInScope(
  record: DependencyAuditRecord | null,
  summary: DependencySummaryResponse | null | undefined,
  rootId: string,
): DependencyAuditRecord | null {
  if (!record) return null;
  if (!summary) return record;
  return auditMatchesSummary(record, summary, rootId) ? record : null;
}

export const useDependencyStore = create<DependencyState>((set, get) => {
  const schedulePoll = (projectId: string, auditId: string, seq: number): void => {
    clearAuditPoll();
    if (seq !== auditSeq || get().projectId !== projectId) return;

    let attempts = 0;
    let inFlight = false;
    let stopped = false;

    const stop = (): void => {
      stopped = true;
      clearAuditPoll();
    };

    const arm = (): void => {
      clearAuditPollTimer();
      if (stopped || seq !== auditSeq || get().projectId !== projectId) return;
      if (typeof document !== "undefined" && document.hidden) return;
      auditPollTimer = setTimeout(() => {
        auditPollTimer = null;
        void tick();
      }, AUDIT_POLL_INTERVAL_MS);
    };

    const tick = async (): Promise<void> => {
      if (stopped || inFlight || seq !== auditSeq || get().projectId !== projectId) return;
      if (typeof document !== "undefined" && document.hidden) return;
      if (attempts >= MAX_AUDIT_POLL_ATTEMPTS) {
        stop();
        set({
          auditLoading: false,
          auditError: "Timed out waiting for scan status. Refresh dependencies to check again.",
        });
        return;
      }
      attempts += 1;
      inFlight = true;
      const ctrl = new AbortController();
      auditCtrl = ctrl;
      let retry = false;
      try {
        const res = await getDependencyAuditApi(projectId, auditId, ctrl.signal);
        if (stopped || seq !== auditSeq || get().projectId !== projectId) return;
        if (!res.ok) {
          if (res.code === "aborted") {
            stop();
            set({ auditLoading: false });
            return;
          }
          set({ auditLoading: false, auditError: res.message });
          retry = attempts < MAX_AUDIT_POLL_ATTEMPTS;
        } else {
          const record = normalizeAuditRecord(res.data);
          const current = get();
          if (current.summary && !auditInCurrentScope(record, current.summary, current.rootId)) {
            stop();
            set((state) => ({
              audit: null,
              auditLoading: false,
              auditError: "Audit record does not match the current dependency scope.",
              lastKnownAudit: retainIfInScope(state.lastKnownAudit, state.summary, state.rootId),
            }));
            return;
          }
          set((state) => ({
            audit: record,
            auditLoading: false,
            auditError: null,
            lastKnownAudit: retainLastKnown(retainIfInScope(state.lastKnownAudit, state.summary, state.rootId), record),
          }));
          if (record.status === "scanning") {
            if (attempts >= MAX_AUDIT_POLL_ATTEMPTS) {
              stop();
              set({ auditError: "Timed out waiting for scan status. Refresh dependencies to check again." });
              return;
            }
            retry = true;
          }
        }
      } finally {
        inFlight = false;
        if (auditCtrl === ctrl) auditCtrl = null;
      }
      if (retry && !stopped) arm();
      else if (!retry) stop();
    };

    const onVisibility = (): void => {
      if (typeof document === "undefined") return;
      if (document.hidden) {
        clearAuditPollTimer();
      } else if (!stopped && !inFlight && seq === auditSeq && get().projectId === projectId) {
        clearAuditPollTimer();
        void tick();
      }
    };

    if (typeof document !== "undefined") {
      document.addEventListener("visibilitychange", onVisibility);
      auditPollCleanup = () => document.removeEventListener("visibilitychange", onVisibility);
    }
    arm();
  };

  return {
    ...INITIAL_DATA,

    reset: () => {
      abortAll();
      set({ ...INITIAL_DATA });
    },

    cancelReads: () => {
      summaryCtrl?.abort();
      explainCtrl?.abort();
      auditCtrl?.abort();
      previewCtrl?.abort();
      summaryCtrl = explainCtrl = auditCtrl = previewCtrl = null;
      summaryInFlight = null;
      clearAuditPoll();
      clearPendingScan();
      summarySeq++;
      explainSeq++;
      auditSeq++;
      previewSeq++;
      set({
        summaryLoading: false,
        summaryRefreshing: false,
        explainLoading: false,
        auditLoading: false,
        auditPreviewLoading: false,
        scanStarting: false,
      });
    },

    setRootId: (rootId) => {
      if (get().rootId === rootId) return;
      explainCtrl?.abort();
      explainCtrl = null;
      explainSeq++;
      summaryCtrl?.abort();
      summaryCtrl = null;
      summaryInFlight = null;
      summarySeq++;
      auditCtrl?.abort();
      auditCtrl = null;
      auditSeq++;
      clearAuditPoll();
      clearPendingScan();
      set({
        rootId,
        summaryRootId: null as string | null,
        explain: null,
        explainNodeId: null,
        explainError: null,
        explainLoading: false,
        selectedNodeId: null,
        audit: null,
        lastKnownAudit: null,
        auditLoading: false,
        auditError: null,
        scanStarting: false,
        scanError: null,
        auditPreview: null,
        auditPreviewPage: 1,
        auditPreviewLoading: false,
        auditPreviewError: null,
        lastApprovedScope: null,
      });
    },

    setQuery: (query) => set({ query }),
    setFilter: (filter) => set({ filter }),
    setScopeFilter: (scopeFilter) => set({ scopeFilter }),

    selectNode: (nodeId) => {
      explainSeq++;
      explainCtrl?.abort();
      explainCtrl = null;
      set((state) => ({
        selectedNodeId: nodeId,
        explain: state.selectedNodeId === nodeId ? state.explain : null,
        explainNodeId: null,
        explainError: null,
        explainLoading: false,
      }));
    },

    loadSummary: (projectId, revision, options) => {
      const initial = get();
      const scopeRoot = initial.projectId === projectId ? initial.rootId : "";
      const key = `${projectId}|${scopeRoot}|${revision}`;
      if (summaryInFlight?.key === key) return summaryInFlight.promise;

      const run = async (): Promise<DependencyLoadOutcome> => {
        const state = get();
        const rootId = state.rootId;
        const cachedAudit = state.audit ?? state.summary?.audit;
        const cachedAuditExpired = Boolean(cachedAudit && isAuditExpired(cachedAudit, Date.now()));
        if (
          !options?.force &&
          !cachedAuditExpired &&
          state.projectId === projectId &&
          state.summary &&
          state.summary.revision === revision &&
          state.summaryRootId === rootId &&
          !state.summaryError &&
          state.summaryLoading === false &&
          state.summaryRefreshing === false
        ) {
          return "skipped";
        }

        const projectSwitched = state.projectId !== projectId;
        const effectiveRootId = projectSwitched ? "" : rootId;
        if (projectSwitched) {
          abortAll();
          set({ ...INITIAL_DATA, projectId, summaryLoading: true });
        } else {
          const isRefresh = Boolean(state.summary);
          set({
            projectId,
            summaryLoading: !isRefresh,
            summaryRefreshing: isRefresh,
            summaryError: null,
          });
        }

        const seq = ++summarySeq;
        summaryCtrl?.abort();
        const ctrl = new AbortController();
        summaryCtrl = ctrl;

        const res = await getDependencySummaryApi(
          projectId,
          { revision, rootId: effectiveRootId || undefined },
          ctrl.signal,
        );
        if (seq !== summarySeq || get().projectId !== projectId || get().rootId !== effectiveRootId) return "skipped";
        if (!res.ok) {
          if (res.code === "aborted") return "skipped";
          set({ summaryLoading: false, summaryRefreshing: false, summaryError: res.message });
          return "error";
        }

        const nextSummary = res.data;
        const previousAudit = get().audit;
        const summaryAudit = nextSummary.audit;
        const acceptedSummaryAudit =
          summaryAudit?.id && auditMatchesSummary(summaryAudit, nextSummary, effectiveRootId)
            ? summaryAudit
            : null;
        const pending = pendingScanStart;
        const pendingSameScope = Boolean(
          pending &&
            pending.projectId === projectId &&
            pending.revision === nextSummary.revision &&
            pending.rootId === effectiveRootId,
        );
        const pendingScopeChanged = Boolean(pending && !pendingSameScope);
        if (pendingScopeChanged) clearPendingScan();
        const pendingAcceptedBySummary =
          Boolean(pending && pendingSameScope) && acceptedSummaryAudit?.status === "scanning";
        if (pendingAcceptedBySummary) clearPendingScan();
        const keepPendingStart = Boolean(pending && pendingSameScope) && !pendingAcceptedBySummary;
        const clearStarting = pendingScopeChanged || pendingAcceptedBySummary;
        const reusable =
          acceptedSummaryAudit && previousAudit &&
          previousAudit.id === acceptedSummaryAudit.id &&
          auditMatchesSummary(previousAudit, nextSummary, effectiveRootId)
            ? previousAudit
            : null;
        const auditRecord = acceptedSummaryAudit ? reusable ?? provisionalAudit(acceptedSummaryAudit) : null;
        if (keepPendingStart) {
          // A read-only refresh while an explicit consent/start POST is pending must not abort it
          // or discard the pending state; the server-start event will reconcile via a scanning audit.
          set((state) => ({
            summary: nextSummary,
            rootsCatalog:
              effectiveRootId === ""
                ? nextSummary.roots
                : state.rootsCatalog.length > 0
                  ? state.rootsCatalog
                  : nextSummary.roots,
            summaryRootId: effectiveRootId,
            summaryLoading: false,
            summaryRefreshing: false,
            summaryError: null,
            lastKnownAudit: retainIfInScope(state.lastKnownAudit, nextSummary, effectiveRootId),
          }));
          return "applied";
        }
        set((state) => ({
          summary: nextSummary,
          rootsCatalog:
            effectiveRootId === ""
              ? nextSummary.roots
              : state.rootsCatalog.length > 0
                ? state.rootsCatalog
                : nextSummary.roots,
          summaryRootId: effectiveRootId,
          summaryLoading: false,
          summaryRefreshing: false,
          summaryError: null,
          audit: auditRecord,
          auditError: null,
          auditLoading: Boolean(acceptedSummaryAudit?.id),
          scanStarting: clearStarting ? false : state.scanStarting,
          lastKnownAudit: retainIfInScope(state.lastKnownAudit, nextSummary, effectiveRootId),
        }));
        if (acceptedSummaryAudit?.id) {
          const auditOutcome = await get().loadAudit(projectId, acceptedSummaryAudit.id);
          if (auditOutcome === "error") return "error";
          if (auditOutcome === "skipped") return "skipped";
          return "applied";
        }
        auditSeq++;
        auditCtrl?.abort();
        auditCtrl = null;
        clearAuditPoll();
        set({ audit: null, auditLoading: false });
        return "applied";
      };

      const promise = run();
      summaryInFlight = { key, promise };
      void promise.finally(() => {
        if (summaryInFlight?.promise === promise) summaryInFlight = null;
      });
      return promise;
    },

    loadAudit: async (projectId, auditId) => {
      const seq = ++auditSeq;
      auditCtrl?.abort();
      clearAuditPoll();
      const ctrl = new AbortController();
      auditCtrl = ctrl;
      set((state) => {
        const sameProject = state.projectId === projectId;
        const inScope = (record: DependencyAuditRecord | DependencyAuditSummary | null | undefined) =>
          !state.summary || auditInCurrentScope(record, state.summary, state.rootId);
        const existing = sameProject && state.audit?.id === auditId && inScope(state.audit) ? state.audit : null;
        const summaryAudit = state.summary?.audit;
        const provisional =
          sameProject && summaryAudit?.id === auditId && inScope(summaryAudit)
            ? provisionalAudit(summaryAudit)
            : null;
        return {
          auditLoading: true,
          auditError: null,
          audit: existing ?? provisional,
        };
      });
      const res = await getDependencyAuditApi(projectId, auditId, ctrl.signal);
      if (seq !== auditSeq || get().projectId !== projectId) return "skipped";
      if (!res.ok) {
        if (res.code === "aborted") {
          set({ auditLoading: false });
          return "skipped";
        }
        set({ auditLoading: false, auditError: res.message });
        return "error";
      }
      const record = normalizeAuditRecord(res.data);
      const current = get();
      if (current.summary && !auditInCurrentScope(record, current.summary, current.rootId)) {
        set((state) => ({
          audit: null,
          auditLoading: false,
          auditError: "Audit record does not match the current dependency scope.",
          lastKnownAudit: retainIfInScope(state.lastKnownAudit, state.summary, state.rootId),
        }));
        return "error";
      }
      const reconcilePending =
        record.status === "scanning" &&
        pendingScanMatches(projectId, record.revision, (record.rootId ?? "").trim());
      if (reconcilePending) clearPendingScan();
      set((state) => ({
        audit: record,
        auditLoading: false,
        auditError: null,
        scanStarting: reconcilePending ? false : state.scanStarting,
        lastKnownAudit: retainLastKnown(retainIfInScope(state.lastKnownAudit, state.summary, state.rootId), record),
      }));
      if (record.status === "scanning") {
        schedulePoll(projectId, auditId, seq);
      }
      return "applied";
    },

    loadAuditPreview: async (projectId, revision, rootId, page = 1) => {
      const seq = ++previewSeq;
      previewCtrl?.abort();
      const ctrl = new AbortController();
      previewCtrl = ctrl;
      const existing = get().auditPreview;
      const sameScope = existing && existing.revision === revision && (existing.rootId ?? "") === rootId;
      set({
        auditPreview: sameScope ? existing : null,
        auditPreviewLoading: true,
        auditPreviewError: null,
        auditPreviewPage: page,
      });
      const res = await getDependencyAuditPreviewApi(projectId, { revision, rootId: rootId || undefined, page }, ctrl.signal);
      if (seq !== previewSeq || get().projectId !== projectId) return;
      if (!res.ok) {
        if (res.code === "aborted") return;
        set({ auditPreviewLoading: false, auditPreviewError: res.message });
        return;
      }
      set({ auditPreview: res.data, auditPreviewPage: res.data.page, auditPreviewLoading: false, auditPreviewError: null });
    },

    startAudit: async (projectId, revision, rootId, approval) => {
      const state = get();
      const snapshot = state.audit;
      const approved =
        approval ??
        (state.lastApprovedScope &&
        (!state.projectId || state.projectId === projectId) &&
        state.lastApprovedScope.revision === revision &&
        state.lastApprovedScope.rootId === rootId
          ? state.lastApprovedScope
          : null);
      if (!approved) {
        set({ scanError: "Review the disclosure preview and approve the exact coordinate scope before scanning." });
        return false;
      }
      const seq = ++auditSeq;
      auditCtrl?.abort();
      clearAuditPoll();
      pendingScanStart = { seq, projectId, revision, rootId };
      const scopeMatches = (record: DependencyAuditRecord | null | undefined): boolean =>
        Boolean(record && (!state.summary || auditInCurrentScope(record, state.summary, rootId)));
      const isCurrent = (): boolean =>
        seq === auditSeq && get().projectId === projectId && get().rootId === rootId;
      const releasePending = (): void => {
        if (clearPendingScan(seq) && get().scanStarting) set({ scanStarting: false });
      };
      set({
        scanStarting: true,
        scanError: null,
        auditError: null,
        lastKnownAudit:
          snapshot &&
          snapshot.status !== "scanning" &&
          snapshot.findings.length > 0 &&
          snapshot.revision === revision &&
          (snapshot.projectId ?? projectId) === projectId &&
          scopeMatches(snapshot)
            ? snapshot
            : retainIfInScope(state.lastKnownAudit, state.summary, rootId),
      });
      const ctrl = new AbortController();
      auditCtrl = ctrl;
      const consentRes = await createDependencyAuditConsentApi(
        projectId,
        {
          revision,
          rootId: rootId || undefined,
          scope: approved.scope,
          eligibleCount: approved.eligibleCount,
          scopeDigest: approved.scopeDigest,
        },
        ctrl.signal,
      );
      if (!isCurrent()) {
        releasePending();
        return false;
      }
      if (!consentRes.ok) {
        if (consentRes.code === "aborted") {
          releasePending();
          return false;
        }
        clearPendingScan(seq);
        set({ scanStarting: false, scanError: consentRes.message, auditError: consentRes.message });
        return false;
      }
      const res = await startDependencyAuditApi(
        projectId,
        { consentId: consentRes.data.id, revision, rootId: rootId || undefined, confirm: true },
        ctrl.signal,
      );
      if (!isCurrent()) {
        releasePending();
        return false;
      }
      if (!res.ok) {
        if (res.code === "aborted") {
          releasePending();
          return false;
        }
        clearPendingScan(seq);
        set({ scanStarting: false, scanError: res.message, auditError: res.message });
        return false;
      }
      clearPendingScan(seq);
      if (auditCtrl === ctrl) auditCtrl = null;
      const record = normalizeAuditRecord(res.data);
      set((s) => ({
        scanStarting: false,
        audit: record,
        auditError: null,
        lastApprovedScope: { ...approved, revision, rootId },
        lastKnownAudit: retainLastKnown(s.lastKnownAudit, record),
      }));
      if (record.status === "scanning") {
        schedulePoll(projectId, record.id, seq);
      }
      return true;
    },

    clearScanError: () => set({ scanError: null, auditError: null }),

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
  };
});
