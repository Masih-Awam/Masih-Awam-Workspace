import {
  getSourceFileApi,
  getSourceHistoryApi,
  getSourceTreeApi,
} from "@/adapters/ide-api";
import type {
  IdeDiffResponse,
  IdeFileEntry,
  IdeRevisionMeta,
  IdeSearchMatch,
  IdeSnapshotSummary,
  IdeTabState,
} from "@/domain/ide";
import type { AuthoringMode } from "@/domain/project";

export type IdeSidebarTab = "explorer" | "search" | "source-control" | "history";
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

export async function fetchTreeAndHistory(projectId: string): Promise<{
  tree?: IdeFileEntry[];
  treeDigest?: string;
  history?: IdeRevisionMeta[];
}> {
  const [treeRes, histRes] = await Promise.all([
    getSourceTreeApi(projectId),
    getSourceHistoryApi(projectId),
  ]);
  return {
    ...(treeRes.ok ? { tree: treeRes.data.files, treeDigest: treeRes.data.treeDigest } : {}),
    ...(histRes.ok ? { history: histRes.data } : {}),
  };
}

export async function fetchRemoteConflictTabState(
  projectId: string,
  tab: IdeTabState,
  remoteRevision: number,
): Promise<IdeTabState> {
  const latestRes = await getSourceFileApi(projectId, tab.path);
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
