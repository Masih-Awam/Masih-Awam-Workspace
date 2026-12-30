import { create } from "zustand";
import {
  applySourceChangesetApi,
  generateDraftSnapshotApi,
  getSnapshotFileApi,
  getSnapshotTreeApi,
  getSourceDiffApi,
  getSourceFileApi,
  getSourceHistoryApi,
  listIdeSnapshotsApi,
  revertSourceRevisionApi,
  searchSnapshotApi,
  searchSourceFilesApi,
} from "@/features/ide/api/ide-api";
import {
  fetchRemoteConflictTabState,
  fetchTreeAndHistory,
  INITIAL_IDE_DATA,
  type IdeDiffViewState,
  type IdeSidebarTab,
  type IdeSseStatus,
  type IdeState,
} from "./ide-store-helpers";
import { createIdeSyncController } from "./ide-sync";
import {
  isTabDirty,
  type IdeTabState,
} from "@/features/ide/domain/ide";

export type { IdeDiffViewState, IdeSidebarTab, IdeSseStatus };

let activeController: AbortController | null = null;
let historyController: AbortController | null = null;
let snapshotController: AbortController | null = null;
let diffController: AbortController | null = null;
let searchController: AbortController | null = null;
const fileControllers = new Map<string, AbortController>();
let historySeq = 0;
let snapshotSeq = 0;
let diffSeq = 0;
let searchSeq = 0;

function cancelAllRequests() {
  activeController?.abort();
  activeController = null;
  historyController?.abort();
  historyController = null;
  snapshotController?.abort();
  snapshotController = null;
  diffController?.abort();
  diffController = null;
  searchController?.abort();
  searchController = null;
  for (const ctrl of fileControllers.values()) {
    ctrl.abort();
  }
  fileControllers.clear();
}

export const useIdeStore = create<IdeState>((set, get) => {
  const sync = createIdeSyncController({ get, set });
  return {
  ...INITIAL_IDE_DATA,
  historyLoading: false,

  disposeProject: () => {
    historySeq++;
    snapshotSeq++;
    diffSeq++;
    searchSeq++;
    sync.reset();
    cancelAllRequests();
    set({ ...INITIAL_IDE_DATA, historyLoading: false });
  },

  setSidebarTab: (sidebarTab) => set({ sidebarTab }),
  setSseStatus: (sseStatus) => set({ sseStatus }),
  clearBanner: () => set({ bannerMessage: null }),

  enterProject: async (projectId, mode) => {
    historySeq++;
    snapshotSeq++;
    diffSeq++;
    searchSeq++;
    cancelAllRequests();

    if (mode === "highcode") {
      const current = get();
      const sameProject = current.projectId === projectId && current.mode === "highcode";
      if (!sameProject) {
        sync.reset();
        set({ ...INITIAL_IDE_DATA, projectId, mode, loading: true });
      } else {
        set({ loading: current.tree.length === 0, error: null });
      }
      try {
        await sync.requestInitialLoad(projectId);
      } catch (error) {
        if (get().projectId !== projectId) return;
        set({ loading: false, error: error instanceof Error ? error.message : String(error) });
      }
      return;
    }

    sync.reset();
    activeController = new AbortController();
    const signal = activeController.signal;
    set({
      ...INITIAL_IDE_DATA,
      projectId,
      mode,
      loading: true,
    });

    // Low-Code read-only snapshot inspection
    const snapRes = await listIdeSnapshotsApi(projectId, signal);
    if (signal.aborted || get().projectId !== projectId) return;
    if (!snapRes.ok) {
      set({ loading: false, error: snapRes.message });
      return;
    }
    const snapshots = snapRes.data;
    const preferred = snapshots.find((s) => s.active) ?? snapshots[0] ?? null;
    set({
      loading: false,
      snapshots,
      selectedGenerationId: preferred?.generationId ?? null,
    });
    if (preferred) {
      await get().selectSnapshot(preferred.generationId);
    }
  },

  loadHistory: async (projectId) => {
    if (!projectId || get().mode !== "highcode") return;
    historyController?.abort();
    const ctrl = new AbortController();
    historyController = ctrl;
    const seq = ++historySeq;
    set({ historyLoading: true });
    const res = await getSourceHistoryApi(projectId, ctrl.signal);
    if (ctrl.signal.aborted || seq !== historySeq || get().projectId !== projectId) return;
    set({ historyLoading: false, ...(res.ok ? { history: res.data } : {}) });
  },

  selectSnapshot: async (generationId) => {
    const { projectId, mode } = get();
    if (!projectId || mode !== "lowcode") return;
    snapshotController?.abort();
    const ctrl = new AbortController();
    snapshotController = ctrl;
    const seq = ++snapshotSeq;
    const res = await getSnapshotTreeApi(projectId, generationId, ctrl.signal);
    if (ctrl.signal.aborted || seq !== snapshotSeq || get().projectId !== projectId) return;
    if (!res.ok) {
      set({ error: res.message });
      return;
    }
    set({
      selectedGenerationId: generationId,
      tree: res.data,
      openTabs: [],
      activeTabPath: null,
      diffView: null,
      searchResults: [],
      error: null,
    });
    const first = res.data.find((f) => !f.binary)?.path ?? res.data[0]?.path;
    if (first) {
      void get().openFile(first);
    }
  },

  generateDraftSnapshot: async () => {
    const { projectId, mode } = get();
    if (!projectId || mode !== "lowcode") return;
    set({ generatingDraft: true, error: null });
    const res = await generateDraftSnapshotApi(projectId);
    if (get().projectId !== projectId) return;
    if (!res.ok) {
      set({ generatingDraft: false, error: res.message });
      return;
    }
    const listRes = await listIdeSnapshotsApi(projectId);
    set({
      generatingDraft: false,
      snapshots: listRes.ok ? listRes.data : [res.data, ...get().snapshots],
    });
    await get().selectSnapshot(res.data.generationId);
  },

  openFile: async (filePath) => {
    const { projectId, mode, selectedGenerationId, openTabs } = get();
    if (!projectId) return;
    if (mode === "lowcode" && !selectedGenerationId) return;

    const existing = openTabs.find((t) => t.path === filePath);
    if (existing && !existing.loading && !existing.error) {
      set({ activeTabPath: filePath, diffView: null });
      return;
    }

    fileControllers.get(filePath)?.abort();
    const ctrl = new AbortController();
    fileControllers.set(filePath, ctrl);

    const placeholder: IdeTabState = existing ?? {
      path: filePath,
      content: "",
      savedContent: "",
      binary: false,
      truncated: false,
      size: 0,
      loading: true,
      error: null,
      conflict: null,
    };

    set((state) => ({
      activeTabPath: filePath,
      diffView: null,
      openTabs: existing
        ? state.openTabs.map((t) => (t.path === filePath ? { ...t, loading: true, error: null } : t))
        : [...state.openTabs, placeholder],
    }));

    const res =
      mode === "highcode"
        ? await getSourceFileApi(
            projectId,
            filePath,
            get().revision > 0 ? get().revision : undefined,
            ctrl.signal,
          )
        : await getSnapshotFileApi(projectId, selectedGenerationId!, filePath, ctrl.signal);

    fileControllers.delete(filePath);
    if (ctrl.signal.aborted || get().projectId !== projectId) return;

    if (!res.ok) {
      set((state) => ({
        openTabs: state.openTabs.map((t) =>
          t.path === filePath ? { ...t, loading: false, error: res.message } : t,
        ),
      }));
      return;
    }

    set((state) => ({
      openTabs: state.openTabs.map((t) =>
        t.path === filePath
          ? {
              ...t,
              content: res.data.content,
              savedContent: res.data.content,
              baseRevision: res.data.revision ?? state.revision,
              binary: res.data.binary,
              truncated: res.data.truncated,
              size: res.data.size,
              sha256: res.data.sha256,
              loading: false,
              error: null,
              conflict: null,
            }
          : t,
      ),
    }));
  },

  closeTab: (filePath) => {
    fileControllers.get(filePath)?.abort();
    fileControllers.delete(filePath);
    set((state) => {
      const idx = state.openTabs.findIndex((t) => t.path === filePath);
      if (idx < 0) return state;
      const nextTabs = state.openTabs.filter((t) => t.path !== filePath);
      let nextActive = state.activeTabPath;
      if (state.activeTabPath === filePath) {
        nextActive = nextTabs[Math.min(idx, nextTabs.length - 1)]?.path ?? null;
      }
      return { openTabs: nextTabs, activeTabPath: nextActive };
    });
  },

  setActiveTab: (filePath) => set({ activeTabPath: filePath, diffView: null }),

  updateDraft: (filePath, content) => {
    if (get().mode !== "highcode") return;
    set((state) => ({
      openTabs: state.openTabs.map((t) => (t.path === filePath ? { ...t, content } : t)),
    }));
  },

  saveTab: async (filePath, message) => {
    const { projectId, mode, revision, openTabs } = get();
    if (!projectId || mode !== "highcode") return false;
    const tab = openTabs.find((t) => t.path === filePath);
    if (!tab || tab.binary || tab.truncated) return false;
    if (tab.conflict) {
      set({
        bannerMessage: `Resolve the conflict on ${filePath} before saving.`,
      });
      return false;
    }

    const expectedRev = tab.baseRevision ?? revision;
    set({ saving: true, bannerMessage: null });
    const res = await applySourceChangesetApi(
      projectId,
      expectedRev,
      message?.trim() || `Update ${filePath}`,
      [{ op: "upsert", path: filePath, content: tab.content }],
    );

    if (get().projectId !== projectId) return false;

    if (!res.ok) {
      if (res.status === 409) {
        const remoteRev = res.currentRevision ?? Math.max(get().revision, expectedRev);
        const liveTab = get().openTabs.find((t) => t.path === filePath);
        if (!liveTab) {
          set({ saving: false });
          return false;
        }
        const conflictedTab = await fetchRemoteConflictTabState(projectId, liveTab, remoteRev, remoteRev);
        if (get().projectId !== projectId) return false;
        set((state) => ({
          saving: false,
          revision: Math.max(state.revision, remoteRev),
          bannerMessage: `Revision conflict on ${filePath}: server is at r${remoteRev}. Your unsaved edits are preserved.`,
          openTabs: state.openTabs.map((t) => (t.path === filePath ? { ...t, conflict: conflictedTab.conflict } : t)),
        }));
        return false;
      }
      set({ saving: false, bannerMessage: res.message });
      return false;
    }

    const savedContent = tab.content;
    const synced = await fetchTreeAndHistory(projectId, get().sidebarTab === "history");
    if (get().projectId !== projectId) return false;
    const savedEntry = synced.tree?.find((entry) => entry.path === filePath);
    set((state) => ({
      saving: false,
      revision: Math.max(state.revision, res.data.revision),
      treeDigest: synced.treeDigest ?? res.data.treeDigest,
      tree: synced.tree ?? state.tree,
      history: synced.history ?? state.history,
      openTabs: state.openTabs.map((t) =>
        t.path === filePath
          ? {
              ...t,
              savedContent,
              baseRevision: res.data.revision,
              sha256: savedEntry?.sha256 ?? t.sha256,
              conflict: null,
              size: new Blob([savedContent]).size,
            }
          : t,
      ),
    }));
    return true;
  },

  saveAllDirty: async (message) => {
    const { projectId, mode, revision, openTabs } = get();
    if (!projectId || mode !== "highcode") return false;
    const dirty = openTabs.filter((t) => !t.binary && !t.truncated && isTabDirty(t));
    if (dirty.length === 0) return true;

    const conflicted = dirty.find((t) => Boolean(t.conflict));
    if (conflicted) {
      set({
        bannerMessage: `Resolve the conflict on ${conflicted.path} before saving.`,
      });
      return false;
    }

    const expectedRev = dirty.reduce(
      (min, t) => Math.min(min, t.baseRevision ?? revision),
      revision,
    );
    set({ saving: true, bannerMessage: null });
    const res = await applySourceChangesetApi(
      projectId,
      expectedRev,
      message?.trim() || `Save ${dirty.length} file(s)`,
      dirty.map((t) => ({ op: "upsert" as const, path: t.path, content: t.content })),
    );
    if (get().projectId !== projectId) return false;

    if (!res.ok) {
      if (res.status === 409) {
        const remoteRev = res.currentRevision ?? Math.max(get().revision, expectedRev);
        for (const d of dirty) {
          const liveTab = get().openTabs.find((t) => t.path === d.path) ?? d;
          const conflictedTab = await fetchRemoteConflictTabState(projectId, liveTab, remoteRev, remoteRev);
          if (get().projectId !== projectId) return false;
          set((state) => ({
            openTabs: state.openTabs.map((t) => (t.path === d.path ? { ...t, conflict: conflictedTab.conflict } : t)),
          }));
        }
        set((state) => ({
          saving: false,
          revision: Math.max(state.revision, remoteRev),
          bannerMessage: `Revision conflict: server is at r${remoteRev}. Your unsaved edits are preserved.`,
        }));
        return false;
      }
      set({ saving: false, bannerMessage: res.message });
      return false;
    }

    const dirtyMap = new Map(dirty.map((t) => [t.path, t.content]));
    const synced = await fetchTreeAndHistory(projectId, get().sidebarTab === "history");
    if (get().projectId !== projectId) return false;
    const treeEntryByPath = new Map((synced.tree ?? []).map((entry) => [entry.path, entry]));
    set((state) => ({
      saving: false,
      revision: Math.max(state.revision, res.data.revision),
      treeDigest: synced.treeDigest ?? res.data.treeDigest,
      tree: synced.tree ?? state.tree,
      history: synced.history ?? state.history,
      openTabs: state.openTabs.map((t) =>
        dirtyMap.has(t.path)
          ? {
              ...t,
              savedContent: dirtyMap.get(t.path)!,
              baseRevision: res.data.revision,
              sha256: treeEntryByPath.get(t.path)?.sha256 ?? t.sha256,
              conflict: null,
              size: new Blob([dirtyMap.get(t.path)!]).size,
            }
          : t,
      ),
    }));
    return true;
  },

  createFile: async (filePath, initialContent = "") => {
    const { projectId, mode, revision } = get();
    if (!projectId || mode !== "highcode") return { ok: false, message: "Read-only mode" };
    const res = await applySourceChangesetApi(projectId, revision, `Create ${filePath}`, [
      { op: "upsert", path: filePath, content: initialContent },
    ]);
    if (!res.ok) return { ok: false, message: res.message };
    const synced = await fetchTreeAndHistory(projectId, get().sidebarTab === "history");
    if (get().projectId !== projectId) return { ok: false, message: "Project changed." };
    set((state) => ({
      revision: res.data.revision,
      treeDigest: synced.treeDigest ?? res.data.treeDigest,
      tree: synced.tree ?? state.tree,
      history: synced.history ?? state.history,
    }));
    await get().openFile(filePath);
    return { ok: true };
  },

  renameFile: async (oldPath, newPath) => {
    const { projectId, mode, revision } = get();
    if (!projectId || mode !== "highcode") return { ok: false, message: "Read-only mode" };
    const res = await applySourceChangesetApi(projectId, revision, `Rename ${oldPath} to ${newPath}`, [
      { op: "rename", oldPath, path: newPath },
    ]);
    if (!res.ok) return { ok: false, message: res.message };
    const synced = await fetchTreeAndHistory(projectId, get().sidebarTab === "history");
    if (get().projectId !== projectId) return { ok: false, message: "Project changed." };
    const renamedEntry = synced.tree?.find((entry) => entry.path === newPath);
    set((state) => ({
      revision: res.data.revision,
      treeDigest: synced.treeDigest ?? res.data.treeDigest,
      tree: synced.tree ?? state.tree,
      history: synced.history ?? state.history,
      openTabs: state.openTabs.map((t) =>
        t.path === oldPath
          ? {
              ...t,
              path: newPath,
              baseRevision: res.data.revision,
              sha256: renamedEntry?.sha256 ?? t.sha256,
            }
          : t,
      ),
      activeTabPath: state.activeTabPath === oldPath ? newPath : state.activeTabPath,
    }));
    return { ok: true };
  },

  deleteFile: async (filePath) => {
    const { projectId, mode, revision } = get();
    if (!projectId || mode !== "highcode") return { ok: false, message: "Read-only mode" };
    const res = await applySourceChangesetApi(projectId, revision, `Delete ${filePath}`, [
      { op: "delete", path: filePath },
    ]);
    if (!res.ok) return { ok: false, message: res.message };
    const synced = await fetchTreeAndHistory(projectId, get().sidebarTab === "history");
    if (get().projectId !== projectId) return { ok: false, message: "Project changed." };
    set((state) => ({
      revision: res.data.revision,
      treeDigest: synced.treeDigest ?? res.data.treeDigest,
      tree: synced.tree ?? state.tree,
      history: synced.history ?? state.history,
    }));
    get().closeTab(filePath);
    return { ok: true };
  },

  revertRevision: async (targetRevision, message) => {
    const { projectId, mode, revision } = get();
    if (!projectId || mode !== "highcode") return { ok: false, message: "Read-only mode" };
    const res = await revertSourceRevisionApi(projectId, targetRevision, revision, message);
    if (!res.ok) return { ok: false, message: res.message };

    const synced = await fetchTreeAndHistory(projectId, get().sidebarTab === "history");
    if (get().projectId !== projectId) return { ok: false, message: "Project changed." };
    set((state) => ({
      revision: res.data.revision,
      treeDigest: synced.treeDigest ?? res.data.treeDigest,
      tree: synced.tree ?? state.tree,
      history: synced.history ?? state.history,
      bannerMessage: `Reverted to revision r${targetRevision} (now at r${res.data.revision}).`,
    }));

    // Refresh clean open tabs; flag dirty tabs with conflict
    const tabs = get().openTabs;
    for (const tab of tabs) {
      const fRes = await getSourceFileApi(projectId, tab.path, res.data.revision);
      if (get().projectId !== projectId) return { ok: false, message: "Project changed." };
      const liveTab = get().openTabs.find((t) => t.path === tab.path);
      if (!liveTab) continue;
      if (!fRes.ok && fRes.status === 404) {
        if (isTabDirty(liveTab)) {
          set((state) => ({
            openTabs: state.openTabs.map((t) =>
              t.path === tab.path
                ? {
                    ...t,
                    conflict: { remoteRevision: res.data.revision, remoteContent: "", remoteDeleted: true },
                  }
                : t,
            ),
          }));
        } else {
          get().closeTab(tab.path);
        }
        continue;
      }
      if (!fRes.ok) continue;
      const remote = fRes.data;
      if (isTabDirty(liveTab)) {
        const remoteMatchesBase =
          remote.content === liveTab.savedContent ||
          (Boolean(liveTab.sha256) && Boolean(remote.sha256) && liveTab.sha256 === remote.sha256);
        if (remote.content === liveTab.content) {
          set((state) => ({
            openTabs: state.openTabs.map((t) =>
              t.path === tab.path
                ? {
                    ...t,
                    savedContent: remote.content,
                    baseRevision: res.data.revision,
                    sha256: remote.sha256 ?? t.sha256,
                    conflict: null,
                  }
                : t,
            ),
          }));
        } else if (remoteMatchesBase) {
          set((state) => ({
            openTabs: state.openTabs.map((t) =>
              t.path === tab.path
                ? {
                    ...t,
                    baseRevision: res.data.revision,
                    sha256: remote.sha256 ?? t.sha256,
                    conflict: null,
                  }
                : t,
            ),
          }));
        } else {
          set((state) => ({
            openTabs: state.openTabs.map((t) =>
              t.path === tab.path
                ? {
                    ...t,
                    conflict: {
                      remoteRevision: res.data.revision,
                      remoteContent: remote.content,
                      remoteSha256: remote.sha256,
                    },
                  }
                : t,
            ),
          }));
        }
      } else {
        set((state) => ({
          openTabs: state.openTabs.map((t) =>
            t.path === tab.path
              ? {
                  ...t,
                  content: remote.content,
                  savedContent: remote.content,
                  baseRevision: res.data.revision,
                  sha256: remote.sha256,
                  binary: remote.binary,
                  truncated: remote.truncated,
                  size: remote.size,
                  conflict: null,
                }
              : t,
          ),
        }));
      }
    }
    return { ok: true };
  },

  resolveConflict: (filePath, strategy) => {
    set((state) => ({
      openTabs: state.openTabs.map((t) => {
        if (t.path !== filePath || !t.conflict) return t;
        if (strategy === "reload") {
          return {
            ...t,
            content: t.conflict.remoteContent,
            savedContent: t.conflict.remoteContent,
            baseRevision: t.conflict.remoteRevision,
            sha256: t.conflict.remoteSha256 ?? t.sha256,
            conflict: null,
          };
        }
        return {
          ...t,
          savedContent: t.conflict.remoteContent,
          baseRevision: t.conflict.remoteRevision,
          sha256: t.conflict.remoteDeleted ? undefined : (t.conflict.remoteSha256 ?? t.sha256),
          conflict: null,
        };
      }),
      diffView: state.diffView?.path === filePath ? null : state.diffView,
      bannerMessage: null,
    }));
  },

  openConflictDiff: (filePath) => {
    const tab = get().openTabs.find((t) => t.path === filePath);
    if (!tab || !tab.conflict) return;
    set({
      diffView: {
        title: `Conflict: ${filePath} (Remote r${tab.conflict.remoteRevision} vs Local Unsaved)`,
        path: filePath,
        original: tab.conflict.remoteContent,
        modified: tab.content,
      },
    });
  },

  openRevisionDiff: async (fromRevision, toRevision, filePath) => {
    const { projectId, mode } = get();
    if (!projectId || mode !== "highcode") return;
    diffController?.abort();
    const ctrl = new AbortController();
    diffController = ctrl;
    const seq = ++diffSeq;
    const res = await getSourceDiffApi(projectId, fromRevision, toRevision, filePath, ctrl.signal);
    if (ctrl.signal.aborted || seq !== diffSeq || get().projectId !== projectId) return;
    if (!res.ok) {
      set({ bannerMessage: res.message });
      return;
    }
    const targetFile = filePath ?? res.data.files[0]?.path;
    if (!targetFile) {
      set({ bannerMessage: `No changes between r${fromRevision} and r${toRevision}.` });
      return;
    }
    const [beforeRes, afterRes] = await Promise.all([
      fromRevision > 0 ? getSourceFileApi(projectId, targetFile, fromRevision, ctrl.signal) : Promise.resolve(null),
      getSourceFileApi(projectId, targetFile, toRevision, ctrl.signal),
    ]);
    if (ctrl.signal.aborted || seq !== diffSeq || get().projectId !== projectId) return;
    set({
      diffView: {
        title: `Diff ${targetFile}: r${fromRevision} -> r${toRevision}`,
        path: targetFile,
        original: beforeRes && beforeRes.ok ? beforeRes.data.content : "",
        modified: afterRes.ok ? afterRes.data.content : "",
        fromRevision,
        toRevision,
        serverDiff: res.data,
      },
    });
  },

  openCustomDiff: (view) => set({ diffView: view }),

  closeDiffView: () => set({ diffView: null }),

  runSearch: async (query) => {
    const { projectId, mode, selectedGenerationId } = get();
    set({ searchQuery: query });
    const trimmed = query.trim();
    searchController?.abort();
    if (!projectId || !trimmed) {
      searchSeq++;
      set({ searchResults: [], searching: false });
      return;
    }
    const ctrl = new AbortController();
    searchController = ctrl;
    const seq = ++searchSeq;
    set({ searching: true });
    const res =
      mode === "highcode"
        ? await searchSourceFilesApi(projectId, trimmed, ctrl.signal)
        : selectedGenerationId
          ? await searchSnapshotApi(projectId, selectedGenerationId, trimmed, ctrl.signal)
          : { ok: true as const, data: [] };

    if (ctrl.signal.aborted || seq !== searchSeq || get().projectId !== projectId) return;
    set({
      searching: false,
      searchResults: res.ok ? res.data : [],
    });
  },

  applyProjectHead: (head, reason) => sync.applyProjectHead(head, reason),
  applySourceBatch: (batch) => sync.applySourceBatch(batch),
  handleSourceUpdated: (remoteRevision, changedPaths) => sync.handleSourceUpdated(remoteRevision, changedPaths),
  reconcileRemote: (head, reason) => sync.reconcileRemote(head, reason),
  };
});
