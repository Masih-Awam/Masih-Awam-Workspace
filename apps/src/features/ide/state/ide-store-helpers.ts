import {
  getSourceFileApi,
  getSourceHistoryApi,
  getSourceTreeApi,
} from "@/features/ide/api/ide-api";
import type {
  IdeDiffResponse,
  IdeFileEntry,
  IdeRevisionMeta,
  IdeSearchMatch,
  IdeSnapshotSummary,
  IdeTabState,
} from "@/features/ide/domain/ide";
import type { AuthoringMode } from "@/domain/project";
import type { ProjectSyncHead, SourceSyncBatch, SyncApplyResult } from "@/domain/sync";

export type IdeSidebarTab = "explorer" | "search" | "source-control" | "history" | "dependencies";
export type IdeSseStatus = "disconnected" | "connected" | "error";

export interface IdeDiffViewState {
  title: string;
  path: string;
  original: string;
  modified: string;
  fromRevision?: number;
  toRevision?: number;
  serverDiff?: IdeDiffResponse;
}

export interface IdeState {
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
  historyLoading: boolean;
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
  loadHistory: (projectId: string) => Promise<void>;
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

  // Search & sync
  runSearch: (query: string) => Promise<void>;
  applyProjectHead: (head: ProjectSyncHead | null, reason?: string) => Promise<SyncApplyResult>;
  applySourceBatch: (batch: SourceSyncBatch) => Promise<SyncApplyResult>;
  handleSourceUpdated: (revision: number, changedPaths?: string[]) => Promise<SyncApplyResult>;
  reconcileRemote: (head?: ProjectSyncHead | null, reason?: string) => Promise<SyncApplyResult>;
}

export const INITIAL_IDE_DATA = {
  projectId: null as string | null,
  mode: "lowcode" as AuthoringMode,
  loading: false,
  error: null as string | null,
  snapshots: [] as IdeSnapshotSummary[],
  selectedGenerationId: null as string | null,
  generatingDraft: false,
  revision: 0,
  treeDigest: "",
  history: [] as IdeRevisionMeta[],
  saving: false,
  tree: [] as IdeFileEntry[],
  openTabs: [] as IdeTabState[],
  activeTabPath: null as string | null,
  sidebarTab: "explorer" as IdeSidebarTab,
  searchQuery: "",
  searchResults: [] as IdeSearchMatch[],
  searching: false,
  diffView: null as IdeDiffViewState | null,
  sseStatus: "disconnected" as IdeSseStatus,
  bannerMessage: null as string | null,
};

export async function fetchTreeAndHistory(
  projectId: string,
  includeHistory = true,
): Promise<{
  tree?: IdeFileEntry[];
  treeDigest?: string;
  revision?: number;
  history?: IdeRevisionMeta[];
}> {
  const [treeRes, histRes] = await Promise.all([
    getSourceTreeApi(projectId),
    includeHistory ? getSourceHistoryApi(projectId) : Promise.resolve(null),
  ]);
  return {
    ...(treeRes.ok
      ? { tree: treeRes.data.files, treeDigest: treeRes.data.treeDigest, revision: treeRes.data.revision }
      : {}),
    ...(histRes && histRes.ok ? { history: histRes.data } : {}),
  };
}

export async function fetchRemoteConflictTabState(
  projectId: string,
  tab: IdeTabState,
  remoteRevision: number,
  revision?: number,
): Promise<IdeTabState> {
  const latestRes = await getSourceFileApi(projectId, tab.path, revision, undefined);
  const deletedRemotely = !latestRes.ok && latestRes.status === 404;
  return {
    ...tab,
    conflict: {
      remoteRevision,
      remoteContent: latestRes.ok ? latestRes.data.content : (deletedRemotely ? "" : tab.savedContent),
      remoteSha256: latestRes.ok ? latestRes.data.sha256 : undefined,
      remoteDeleted: deletedRemotely,
    },
  };
}
