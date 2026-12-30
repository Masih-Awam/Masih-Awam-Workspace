import {
  getSourceFileApi,
  getSourceHistoryApi,
  getSourceTreeApi,
} from "@/features/ide/api/ide-api";
import {
  isTabDirty,
  type IdeFileContent,
  type IdeRevisionMeta,
  type IdeTabState,
} from "@/features/ide/domain/ide";
import type { ProjectSyncHead, SourceSyncBatch, SyncApplyResult } from "@/domain/sync";
import type { IdeState } from "./ide-store-helpers";

interface SyncRequest {
  projectId: string;
  head?: ProjectSyncHead | null;
  revision?: number;
  treeDigest?: string;
  changedPaths?: string[];
  broad: boolean;
  force: boolean;
  reason: string;
  openFirstFile?: boolean;
  setLoading?: boolean;
}

interface Waiter {
  resolve: (result: SyncApplyResult) => void;
  reject: (error: Error) => void;
}

interface QueuedBatch {
  req: SyncRequest;
  waiters: Waiter[];
}

type FileOutcome =
  | { ok: true; data: IdeFileContent }
  | { ok: false; deleted: boolean; message: string };

export interface IdeSyncDeps {
  get: () => IdeState;
  set: (partial: Partial<IdeState> | ((state: IdeState) => Partial<IdeState>)) => void;
}

export interface IdeSyncController {
  applyProjectHead: (head: ProjectSyncHead | null, reason?: string) => Promise<SyncApplyResult>;
  applySourceBatch: (batch: SourceSyncBatch) => Promise<SyncApplyResult>;
  handleSourceUpdated: (revision: number, changedPaths?: string[]) => Promise<SyncApplyResult>;
  reconcileRemote: (head?: ProjectSyncHead | null, reason?: string) => Promise<SyncApplyResult>;
  requestInitialLoad: (projectId: string) => Promise<SyncApplyResult>;
  reset: () => void;
}

function mergeRequest(target: SyncRequest, next: SyncRequest): void {
  target.projectId = next.projectId;
  if (next.head !== undefined) {
    if (!target.head || (next.head && next.head.revision >= target.head.revision)) target.head = next.head;
  }
  if (next.revision !== undefined) {
    target.revision = Math.max(target.revision ?? 0, next.revision);
  }
  if (next.treeDigest) target.treeDigest = next.treeDigest;
  target.broad = target.broad || next.broad;
  target.force = target.force || next.force;
  target.reason = next.reason || target.reason;
  target.openFirstFile = Boolean(target.openFirstFile || next.openFirstFile);
  target.setLoading = Boolean(target.setLoading || next.setLoading);
  if (next.changedPaths) {
    target.changedPaths = [...new Set([...(target.changedPaths ?? []), ...next.changedPaths])];
  }
}

export function createIdeSyncController(deps: IdeSyncDeps): IdeSyncController {
  const { get, set } = deps;
  let generation = 0;
  let running = false;
  let pending: QueuedBatch | null = null;
  let activeWaiters: Waiter[] | null = null;
  let inFlightAbort: AbortController | null = null;
  let retryTimer: ReturnType<typeof setTimeout> | null = null;
  let retryAttempt = 0;
  let retryOpenFirstFile = false;
  let syncFailed = false;

  const clearRetry = () => {
    if (retryTimer) clearTimeout(retryTimer);
    retryTimer = null;
  };

  const scheduleRetry = (projectId: string) => {
    if (retryTimer || retryAttempt >= 4) return;
    const attempt = retryAttempt;
    retryAttempt += 1;
    const delay = Math.min(8000, 1000 * 2 ** attempt);
    retryTimer = setTimeout(() => {
      retryTimer = null;
      const state = get();
      if (state.projectId !== projectId || state.mode !== "highcode") return;
      void enqueue({
        projectId,
        head: null,
        broad: true,
        force: true,
        reason: "retry",
        openFirstFile: retryOpenFirstFile,
      }).catch(() => {});
    }, delay);
  };

  const enqueue = (request: SyncRequest): Promise<SyncApplyResult> =>
    new Promise<SyncApplyResult>((resolve, reject) => {
      if (pending) {
        mergeRequest(pending.req, request);
        pending.waiters.push({ resolve, reject });
      } else {
        pending = { req: { ...request }, waiters: [{ resolve, reject }] };
      }
      if (!running) void pump();
    });

  const applySnapshot = (req: SyncRequest): Promise<SyncApplyResult> => {
    const token = generation;
    const controller = new AbortController();
    inFlightAbort = controller;
    const signal = controller.signal;
    const sameProject = () => {
      if (signal.aborted || token !== generation) return false;
      const state = get();
      return state.mode === "highcode" && state.projectId === req.projectId;
    };
    const run = async (): Promise<SyncApplyResult> => {
      try {
        const initial = get();
        if (initial.mode !== "highcode" || initial.projectId !== req.projectId) return "skipped";
        const targetRevision = req.head?.revision ?? req.revision;
        const targetDigest = req.head?.treeDigest ?? req.treeDigest;
        const sameRevision = targetRevision !== undefined && targetRevision <= initial.revision;
        const sameDigest = !targetDigest || targetDigest === initial.treeDigest;
        const hasLoaded = initial.revision > 0 || initial.tree.length > 0 || initial.treeDigest !== "";
        if (!req.force && !syncFailed && sameRevision && sameDigest && hasLoaded) {
          if (req.setLoading) set({ loading: false });
          return initial.openTabs.some((tab) => Boolean(tab.conflict)) ? "conflict" : "synced";
        }

        const treeRes = await getSourceTreeApi(req.projectId, signal);
        if (!sameProject()) return "skipped";
        if (!treeRes.ok) throw new Error(treeRes.message || "Unable to load project files.");
        const snapshotRevision = treeRes.data.revision;
        const snapshotDigest = treeRes.data.treeDigest;
        if (req.head && req.head.revision === snapshotRevision && req.head.treeDigest && snapshotDigest !== req.head.treeDigest) {
          throw new Error("Project tree does not match the authoritative head.");
        }
        if (targetRevision !== undefined && snapshotRevision < targetRevision) {
          throw new Error(`Project tree is still at r${snapshotRevision}; expected r${targetRevision}.`);
        }

        const treeFiles = treeRes.data.files ?? [];
        const treeMap = new Map(treeFiles.map((entry) => [entry.path, entry]));
        const live = get();
        const changedSet = new Set(req.changedPaths ?? []);
        const broad = req.broad || !req.changedPaths || req.changedPaths.length === 0;
        const affected = new Set<string>();
        for (const tab of live.openTabs) {
          const entry = treeMap.get(tab.path);
          if (!entry) {
            affected.add(tab.path);
          } else if (broad || changedSet.has(tab.path)) {
            affected.add(tab.path);
          } else if (entry.sha256 && tab.sha256 && entry.sha256 !== tab.sha256) {
            affected.add(tab.path);
          }
        }

        const fileResults = new Map<string, FileOutcome>();
        const fetches: Array<Promise<void>> = [];
        for (const path of affected) {
          if (!treeMap.has(path)) {
            fileResults.set(path, { ok: false, deleted: true, message: "File was deleted." });
            continue;
          }
          fetches.push(
            getSourceFileApi(req.projectId, path, snapshotRevision, signal).then((result) => {
              if (result.ok) {
                fileResults.set(path, { ok: true, data: result.data });
              } else if (result.status === 404) {
                fileResults.set(path, { ok: false, deleted: true, message: result.message });
              } else {
                fileResults.set(path, { ok: false, deleted: false, message: result.message });
              }
            }),
          );
        }
        const includeHistory = live.sidebarTab === "history";
        let historyPromise: ReturnType<typeof getSourceHistoryApi> | null = null;
        if (includeHistory) historyPromise = getSourceHistoryApi(req.projectId, signal);

        await Promise.all(fetches);
        if (!sameProject()) return "skipped";
        const historyRes = historyPromise ? await historyPromise : null;
        if (!sameProject()) return "skipped";
        if (historyRes && !historyRes.ok) {
          throw new Error(historyRes.message || "Unable to load source history.");
        }
        for (const outcome of fileResults.values()) {
          if (!outcome.ok && !outcome.deleted) {
            throw new Error(outcome.message || "Unable to load file content.");
          }
        }

        const current = get();
        if (current.projectId !== req.projectId || token !== generation) return "skipped";
        if (current.revision > snapshotRevision) return "skipped";

        let conflictMessage: string | null = null;
        let deletedMessage: string | null = null;
        const removed = new Set<string>();
        const nextTabs: IdeTabState[] = [];
        for (const tab of current.openTabs) {
          const result = fileResults.get(tab.path);
          if (!result) {
            if (!broad && treeMap.has(tab.path)) {
              nextTabs.push({ ...tab, baseRevision: snapshotRevision });
            } else {
              nextTabs.push(tab);
            }
            continue;
          }
          if (!result.ok && result.deleted) {
            if (isTabDirty(tab)) {
              conflictMessage = `External update (r${snapshotRevision}) deleted ${tab.path}. Your unsaved edits were preserved.`;
              nextTabs.push({
                ...tab,
                conflict: { remoteRevision: snapshotRevision, remoteContent: "", remoteDeleted: true },
              });
            } else {
              removed.add(tab.path);
              deletedMessage = `File ${tab.path} was deleted in r${snapshotRevision}.`;
            }
            continue;
          }
          if (!result.ok) {
            nextTabs.push(tab);
            continue;
          }
          const remote = result.data;
          const dirty = isTabDirty(tab);
          if (dirty) {
            const remoteMatchesBase =
              (Boolean(tab.sha256) && Boolean(remote.sha256) && tab.sha256 === remote.sha256) ||
              remote.content === tab.savedContent;
            const remoteMatchesLocal = remote.content === tab.content;
            if (remoteMatchesLocal) {
              nextTabs.push({
                ...tab,
                savedContent: remote.content,
                baseRevision: snapshotRevision,
                binary: remote.binary,
                truncated: remote.truncated,
                size: remote.size,
                sha256: remote.sha256 ?? tab.sha256,
                conflict: null,
              });
            } else if (remoteMatchesBase) {
              nextTabs.push({
                ...tab,
                baseRevision: snapshotRevision,
                binary: remote.binary,
                truncated: remote.truncated,
                size: remote.size,
                sha256: remote.sha256 ?? tab.sha256,
                conflict: null,
              });
            } else {
              conflictMessage = `External update (r${snapshotRevision}) modified ${tab.path}. Your unsaved edits were preserved.`;
              nextTabs.push({
                ...tab,
                conflict: {
                  remoteRevision: snapshotRevision,
                  remoteContent: remote.content,
                  remoteSha256: remote.sha256,
                },
              });
            }
            continue;
          }
          nextTabs.push({
            ...tab,
            content: remote.content,
            savedContent: remote.content,
            baseRevision: snapshotRevision,
            binary: remote.binary,
            truncated: remote.truncated,
            size: remote.size,
            sha256: remote.sha256,
            loading: false,
            error: null,
            conflict: null,
          });
        }

        let nextActive = current.activeTabPath;
        if (nextActive && removed.has(nextActive)) {
          const order = current.openTabs.map((tab) => tab.path);
          const index = Math.max(0, order.indexOf(nextActive));
          const remaining = nextTabs.map((tab) => tab.path);
          nextActive = remaining[Math.min(index, remaining.length - 1)] ?? null;
        }

        const snapshotChanged = current.revision !== snapshotRevision || current.treeDigest !== snapshotDigest;
        const query = current.searchQuery.trim();
        const refreshSearch = snapshotChanged && query.length > 0;
        const banner = conflictMessage ?? deletedMessage;
        const history: IdeRevisionMeta[] =
          historyRes && historyRes.ok ? historyRes.data : current.history;
        set({
          loading: false,
          error: null,
          revision: Math.max(current.revision, snapshotRevision),
          treeDigest: snapshotDigest,
          tree: treeFiles,
          openTabs: nextTabs,
          activeTabPath: nextActive,
          history,
          ...(banner ? { bannerMessage: banner } : {}),
          ...(refreshSearch && current.sidebarTab !== "search" ? { searchResults: [] } : {}),
        });

        if (refreshSearch && current.sidebarTab === "search") {
          void get().runSearch(current.searchQuery);
        }
        if (req.openFirstFile && nextTabs.length === 0) {
          const first = treeFiles.find((entry) => !entry.binary)?.path ?? treeFiles[0]?.path;
          if (first) void get().openFile(first);
        }
        syncFailed = false;
        retryAttempt = 0;
        retryOpenFirstFile = false;
        clearRetry();
        return nextTabs.some((tab) => Boolean(tab.conflict)) ? "conflict" : "synced";
      } catch (error) {
        if (signal.aborted || token !== generation || get().projectId !== req.projectId) {
          return "skipped";
        }
        const message = error instanceof Error ? error.message : String(error);
        syncFailed = true;
        retryOpenFirstFile = Boolean(req.openFirstFile);
        if (req.setLoading) set({ loading: false, error: message });
        scheduleRetry(req.projectId);
        throw error instanceof Error ? error : new Error(message);
      } finally {
        if (inFlightAbort === controller) inFlightAbort = null;
      }
    };
    return run();
  };

  const pump = async (): Promise<void> => {
    if (running) return;
    running = true;
    try {
      while (pending) {
        const batch = pending;
        pending = null;
        activeWaiters = batch.waiters;
        try {
          const result = await applySnapshot(batch.req);
          for (const waiter of batch.waiters) waiter.resolve(result);
        } catch (error) {
          const failure = error instanceof Error ? error : new Error(String(error));
          for (const waiter of batch.waiters) waiter.reject(failure);
        } finally {
          if (activeWaiters === batch.waiters) activeWaiters = null;
        }
      }
    } finally {
      running = false;
    }
  };

  const reset = (): void => {
    generation += 1;
    inFlightAbort?.abort();
    inFlightAbort = null;
    clearRetry();
    retryAttempt = 0;
    retryOpenFirstFile = false;
    syncFailed = false;
    if (pending) {
      for (const waiter of pending.waiters) waiter.resolve("skipped");
      pending = null;
    }
    if (activeWaiters) {
      for (const waiter of activeWaiters) waiter.resolve("skipped");
      activeWaiters = null;
    }
  };

  return {
    applyProjectHead: (head, reason = "reconcile") => {
      const projectId = get().projectId;
      if (!projectId || get().mode !== "highcode") return Promise.resolve("skipped");
      return enqueue({
        projectId,
        head,
        broad: true,
        force: reason !== "safety",
        reason,
      });
    },
    applySourceBatch: (batch) => {
      const projectId = get().projectId;
      if (!projectId || get().mode !== "highcode" || batch.projectId !== projectId) {
        return Promise.resolve("skipped");
      }
      return enqueue({
        projectId,
        revision: batch.revision,
        treeDigest: batch.treeDigest,
        changedPaths: batch.changedPaths,
        broad: batch.broad || !batch.changedPaths || batch.changedPaths.length === 0,
        force: false,
        reason: "source",
      });
    },
    handleSourceUpdated: (revision, changedPaths) => {
      const projectId = get().projectId;
      if (!projectId || get().mode !== "highcode") return Promise.resolve("skipped");
      return enqueue({
        projectId,
        revision,
        changedPaths,
        broad: !changedPaths || changedPaths.length === 0,
        force: false,
        reason: "source",
      });
    },
    reconcileRemote: (head, reason = "manual") => {
      const projectId = get().projectId;
      if (!projectId || get().mode !== "highcode") return Promise.resolve("skipped");
      return enqueue({
        projectId,
        head: head ?? null,
        broad: true,
        force: true,
        reason,
      });
    },
    requestInitialLoad: (projectId) =>
      enqueue({
        projectId,
        head: null,
        broad: true,
        force: true,
        reason: "enter",
        openFirstFile: true,
        setLoading: true,
      }),
    reset,
  };
}
