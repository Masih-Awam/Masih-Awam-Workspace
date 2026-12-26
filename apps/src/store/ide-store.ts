import { create } from "zustand";
import {
  applySourceChangesetApi,
  generateDraftSnapshotApi,
  getSnapshotFileApi,
  getSnapshotTreeApi,
  getSourceDiffApi,
  getSourceFileApi,
  getSourceHistoryApi,
  getSourceTreeApi,
  listIdeSnapshotsApi,
  revertSourceRevisionApi,
  searchSnapshotApi,
  searchSourceFilesApi,
} from "@/adapters/ide-api";
import {
  fetchRemoteConflictTabState,
  fetchTreeAndHistory,
  INITIAL_IDE_DATA,
  type IdeDiffViewState,
  type IdeSidebarTab,
  type IdeSseStatus,
} from "./ide-store-helpers";
import {
  isTabDirty,
  type IdeFileEntry,
  type IdeRevisionMeta,
  type IdeSearchMatch,
  type IdeSnapshotSummary,
  type IdeTabState,
} from "@/domain/ide";
import type { AuthoringMode } from "@/domain/project";

export type { IdeDiffViewState, IdeSidebarTab, IdeSseStatus };

interface IdeState {
  projectId: string | null;
  mode: AuthoringMode;
  loading: boolean;
  error: string | null;

  // Low-Code snapshot state
  snapshots: IdeSnapshotSummary[];
  selectedGenerationId: string | null;
  generatingDraft: boolean;

  // High-Code canonical source state
  revision: number;
  treeDigest: string;
  history: IdeRevisionMeta[];
  saving: boolean;

  // Shared tree, tabs, search, diff
  tree: IdeFileEntry[];
  openTabs: IdeTabState[];
  activeTabPath: string | null;
  sidebarTab: IdeSidebarTab;
  searchQuery: string;
  searchResults: IdeSearchMatch[];
  searching: boolean;
  diffView: IdeDiffViewState | null;
  sseStatus: IdeSseStatus;
  bannerMessage: string | null;

  enterProject: (projectId: string, mode: AuthoringMode) => Promise<void>;
  disposeProject: () => void;
  setSidebarTab: (tab: IdeSidebarTab) => void;
  setSseStatus: (status: IdeSseStatus) => void;
  clearBanner: () => void;

  // Low-Code snapshot actions
  selectSnapshot: (generationId: string) => Promise<void>;
  generateDraftSnapshot: () => Promise<void>;

  // File & tab actions
  openFile: (filePath: string) => Promise<void>;
  closeTab: (filePath: string) => void;
  setActiveTab: (filePath: string) => void;
  updateDraft: (filePath: string, content: string) => void;

  // High-Code mutations
  saveTab: (filePath: string, message?: string) => Promise<boolean>;
  saveAllDirty: (message?: string) => Promise<boolean>;
  createFile: (filePath: string, initialContent?: string) => Promise<{ ok: boolean; message?: string }>;
  renameFile: (oldPath: string, newPath: string) => Promise<{ ok: boolean; message?: string }>;
  deleteFile: (filePath: string) => Promise<{ ok: boolean; message?: string }>;
  revertRevision: (targetRevision: number, message?: string) => Promise<{ ok: boolean; message?: string }>;

  // Conflict & diff
  resolveConflict: (filePath: string, strategy: "reload" | "keep-local") => void;
  openConflictDiff: (filePath: string) => void;
  openCustomDiff: (view: IdeDiffViewState) => void;
  openRevisionDiff: (fromRevision: number, toRevision: number, filePath?: string) => Promise<void>;
  closeDiffView: () => void;

  // Search & SSE
  runSearch: (query: string) => Promise<void>;
  handleSourceUpdated: (revision: number, changedPaths?: string[]) => Promise<void>;
  reconcileRemote: () => Promise<void>;
}

let activeController: AbortController | null = null;
const fileControllers = new Map<string, AbortController>();
let syncSeq = 0;

function cancelAllRequests() {
  activeController?.abort();
  activeController = null;
  for (const ctrl of fileControllers.values()) {
    ctrl.abort();
  }
  fileControllers.clear();
}

export const useIdeStore = create<IdeState>((set, get) => ({
  ...INITIAL_IDE_DATA,

  disposeProject: () => {
    syncSeq++;
    cancelAllRequests();
    set({ ...INITIAL_IDE_DATA });
  },

  setSidebarTab: (sidebarTab) => set({ sidebarTab }),
  setSseStatus: (sseStatus) => set({ sseStatus }),
  clearBanner: () => set({ bannerMessage: null }),

  enterProject: async (projectId, mode) => {
    syncSeq++;
    cancelAllRequests();
    activeController = new AbortController();
    const signal = activeController.signal;

    set({
      ...INITIAL_IDE_DATA,
      projectId,
      mode,
      loading: true,
    });

    if (mode === "highcode") {
      const [treeRes, histRes] = await Promise.all([
        getSourceTreeApi(projectId, signal),
        getSourceHistoryApi(projectId, signal),
      ]);
      if (signal.aborted || get().projectId !== projectId) return;
      if (!treeRes.ok) {
        set({ loading: false, error: treeRes.message });
        return;
      }
      set({
        loading: false,
        revision: treeRes.data.revision,
        treeDigest: treeRes.data.treeDigest,
        tree: treeRes.data.files ?? [],
        history: histRes.ok ? histRes.data : [],
      });
      const firstFile = treeRes.data.files?.find((f) => !f.binary)?.path ?? treeRes.data.files?.[0]?.path;
      if (firstFile) {
        void get().openFile(firstFile);
      }
      return;
    }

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

  selectSnapshot: async (generationId) => {
    const { projectId, mode } = get();
    if (!projectId || mode !== "lowcode") return;
    const ctrl = new AbortController();
    const res = await getSnapshotTreeApi(projectId, generationId, ctrl.signal);
    if (get().projectId !== projectId) return;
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
        ? await getSourceFileApi(projectId, filePath, undefined, ctrl.signal)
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
        const conflictedTab = await fetchRemoteConflictTabState(projectId, liveTab, remoteRev);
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

    const synced = await fetchTreeAndHistory(projectId);
    if (get().projectId !== projectId) return false;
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
              savedContent: tab.content,
              baseRevision: res.data.revision,
              conflict: null,
              size: new Blob([tab.content]).size,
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
          const conflictedTab = await fetchRemoteConflictTabState(projectId, d, remoteRev);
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
    const synced = await fetchTreeAndHistory(projectId);
    if (get().projectId !== projectId) return false;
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
              conflict: null,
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
    const [treeRes, histRes] = await Promise.all([
      getSourceTreeApi(projectId),
      getSourceHistoryApi(projectId),
    ]);
    set((state) => ({
      revision: res.data.revision,
      treeDigest: res.data.treeDigest,
      tree: treeRes.ok ? treeRes.data.files : state.tree,
      history: histRes.ok ? histRes.data : state.history,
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
    const [treeRes, histRes] = await Promise.all([
      getSourceTreeApi(projectId),
      getSourceHistoryApi(projectId),
    ]);
    set((state) => ({
      revision: res.data.revision,
      treeDigest: res.data.treeDigest,
      tree: treeRes.ok ? treeRes.data.files : state.tree,
      history: histRes.ok ? histRes.data : state.history,
      openTabs: state.openTabs.map((t) => (t.path === oldPath ? { ...t, path: newPath } : t)),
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
    const [treeRes, histRes] = await Promise.all([
      getSourceTreeApi(projectId),
      getSourceHistoryApi(projectId),
    ]);
    set((state) => ({
      revision: res.data.revision,
      treeDigest: res.data.treeDigest,
      tree: treeRes.ok ? treeRes.data.files : state.tree,
      history: histRes.ok ? histRes.data : state.history,
    }));
    get().closeTab(filePath);
    return { ok: true };
  },

  revertRevision: async (targetRevision, message) => {
    const { projectId, mode, revision } = get();
    if (!projectId || mode !== "highcode") return { ok: false, message: "Read-only mode" };
    const res = await revertSourceRevisionApi(projectId, targetRevision, revision, message);
    if (!res.ok) return { ok: false, message: res.message };

    const [treeRes, histRes] = await Promise.all([
      getSourceTreeApi(projectId),
      getSourceHistoryApi(projectId),
    ]);
    set((state) => ({
      revision: res.data.revision,
      treeDigest: res.data.treeDigest,
      tree: treeRes.ok ? treeRes.data.files : state.tree,
      history: histRes.ok ? histRes.data : state.history,
      bannerMessage: `Reverted to revision r${targetRevision} (now at r${res.data.revision}).`,
    }));

    // Refresh clean open tabs; flag dirty tabs with conflict
    const tabs = get().openTabs;
    for (const tab of tabs) {
      const fRes = await getSourceFileApi(projectId, tab.path);
      if (isTabDirty(tab)) {
        set((state) => ({
          openTabs: state.openTabs.map((t) =>
            t.path === tab.path
              ? {
                  ...t,
                  conflict: {
                    remoteRevision: res.data.revision,
                    remoteContent: fRes.ok ? fRes.data.content : "",
                  },
                }
              : t,
          ),
        }));
      } else if (fRes.ok) {
        set((state) => ({
          openTabs: state.openTabs.map((t) =>
            t.path === tab.path
              ? { ...t, content: fRes.data.content, savedContent: fRes.data.content, conflict: null }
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
    const res = await getSourceDiffApi(projectId, fromRevision, toRevision, filePath);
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
      fromRevision > 0 ? getSourceFileApi(projectId, targetFile, fromRevision) : Promise.resolve(null),
      getSourceFileApi(projectId, targetFile, toRevision),
    ]);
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
    if (!projectId || !trimmed) {
      set({ searchResults: [], searching: false });
      return;
    }
    set({ searching: true });
    const res =
      mode === "highcode"
        ? await searchSourceFilesApi(projectId, trimmed)
        : selectedGenerationId
          ? await searchSnapshotApi(projectId, selectedGenerationId, trimmed)
          : { ok: true as const, data: [] };

    if (get().projectId !== projectId) return;
    set({
      searching: false,
      searchResults: res.ok ? res.data : [],
    });
  },

  handleSourceUpdated: async (remoteRevision, changedPaths) => {
    const { projectId, mode, revision } = get();
    if (!projectId || mode !== "highcode" || remoteRevision <= revision) return;

    const mySeq = ++syncSeq;
    const [treeRes, histRes] = await Promise.all([
      getSourceTreeApi(projectId),
      getSourceHistoryApi(projectId),
    ]);
    if (get().projectId !== projectId || syncSeq !== mySeq) return;

    set((state) => ({
      revision: Math.max(state.revision, remoteRevision),
      treeDigest: treeRes.ok ? treeRes.data.treeDigest : state.treeDigest,
      tree: treeRes.ok ? treeRes.data.files : state.tree,
      history: histRes.ok ? histRes.data : state.history,
    }));

    const changedSet = changedPaths && changedPaths.length > 0 ? new Set(changedPaths) : null;
    const pathsToCheck = get()
      .openTabs.filter((t) => !changedSet || changedSet.has(t.path))
      .map((t) => t.path);

    for (const filePath of pathsToCheck) {
      const fRes = await getSourceFileApi(projectId, filePath);
      if (get().projectId !== projectId || syncSeq !== mySeq) return;

      // Re-read live tab state AFTER await so edits typed during the fetch are never overwritten.
      const liveTab = get().openTabs.find((t) => t.path === filePath);
      if (!liveTab) continue;

      if (!fRes.ok && fRes.status === 404) {
        if (isTabDirty(liveTab)) {
          set((state) => ({
            bannerMessage: `External update (r${remoteRevision}) deleted ${filePath}. Your unsaved edits were preserved.`,
            openTabs: state.openTabs.map((t) =>
              t.path === filePath
                ? {
                    ...t,
                    conflict: {
                      remoteRevision,
                      remoteContent: "",
                      remoteDeleted: true,
                    },
                  }
                : t,
            ),
          }));
        } else {
          set({
            bannerMessage: `File ${filePath} was deleted in r${remoteRevision}.`,
          });
          get().closeTab(filePath);
        }
        continue;
      }

      if (!fRes.ok) continue;
      const latestContent = fRes.data.content;
      if (isTabDirty(liveTab)) {
        set((state) => ({
          bannerMessage: `External update (r${remoteRevision}) modified ${filePath}. Your unsaved edits were preserved.`,
          openTabs: state.openTabs.map((t) =>
            t.path === filePath
              ? {
                  ...t,
                  conflict: {
                    remoteRevision,
                    remoteContent: latestContent,
                    remoteSha256: fRes.data.sha256,
                  },
                }
              : t,
          ),
        }));
      } else {
        set((state) => ({
          openTabs: state.openTabs.map((t) =>
            t.path === filePath
              ? {
                  ...t,
                  content: latestContent,
                  savedContent: latestContent,
                  baseRevision: fRes.data.revision ?? remoteRevision,
                  binary: fRes.data.binary,
                  truncated: fRes.data.truncated,
                  size: fRes.data.size,
                  sha256: fRes.data.sha256,
                  conflict: null,
                }
              : t,
          ),
        }));
      }
    }
  },

  reconcileRemote: async () => {
    const { projectId, mode } = get();
    if (!projectId || mode !== "highcode") return;
    const treeRes = await getSourceTreeApi(projectId);
    if (!treeRes.ok || get().projectId !== projectId) return;
    if (treeRes.data.revision > get().revision) {
      await get().handleSourceUpdated(treeRes.data.revision);
    }
  },
}));
