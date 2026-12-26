export interface GitHubUserProfile {
  id: number;
  login: string;
  name?: string;
  avatarUrl?: string;
}

export interface GitHubConnectionStatus {
  configured: boolean;
  connected: boolean;
  status: "unconfigured" | "unavailable" | "disconnected" | "connected" | "expired" | "revoked";
  authMode?: "device" | "oauth" | "broker";
  appSlug?: string;
  installUrl?: string;
  setupUrl?: string;
  user?: GitHubUserProfile;
}

export interface GitHubDeviceFlowStart {
  flowId: string;
  userCode: string;
  verificationUri: string;
  expiresIn: number;
  interval: number;
}

export interface GitHubDeviceFlowPoll {
  status: "pending" | "connected" | "expired" | "denied";
  interval?: number;
  connection?: GitHubConnectionStatus;
}

export interface GitHubInstallation {
  id: number;
  accountType: "User" | "Organization" | string;
  account: string;
  avatarUrl?: string;
  htmlUrl?: string;
  repositorySelection?: string;
}

export interface GitHubRepository {
  id: number;
  owner: string;
  ownerType?: string;
  name: string;
  fullName: string;
  description?: string;
  private: boolean;
  archived: boolean;
  defaultBranch: string;
  htmlUrl: string;
  installationId?: number;
  canPush: boolean;
  canAdmin: boolean;
}

export interface GitHubBranch {
  name: string;
  commitSha: string;
  protected: boolean;
}

export interface GitHubDiffEntry {
  path: string;
  status: "added" | "modified" | "deleted";
  binary?: boolean;
  warning?: string;
}

export interface GitHubSnapshotWarning {
  path: string;
  reason: string;
  category?: "blocked_path" | "secret" | "portability";
  severity?: "block" | "warn" | "info";
  line?: number;
  redactedSnippet?: string;
  scope?: "outgoing" | "unchanged";
}

export interface GitHubLocalCommitSummary {
  id: string;
  seq: number;
  parentLocalId?: string;
  baseRemoteSha?: string;
  message: string;
  authorName: string;
  authorLogin: string;
  fileCount: number;
  contentDigest: string;
  status: string;
  pushOpId?: string;
  pushCandidateRemoteSha?: string;
  remoteCommitSha?: string;
  remoteHtmlUrl?: string;
  lastError?: string;
  createdAt: string;
}

export interface GitHubRemoteCommitSummary {
  sha: string;
  shortSha: string;
  message: string;
  authorName: string;
  authorLogin?: string;
  avatarUrl?: string;
  timestamp: string;
  parents: string[];
  htmlUrl?: string;
  refs?: string[];
  pending?: boolean;
  localId?: string;
}

export interface GitHubRemoteCommitFile {
  path: string;
  status: string;
  additions: number;
  deletions: number;
  hasPatch?: boolean;
  binary?: boolean;
  patch?: string;
}

export interface GitHubCommitFileDiff {
  sha: string;
  path: string;
  status: string;
  additions: number;
  deletions: number;
  binary?: boolean;
  truncated?: boolean;
  diffUnavailable?: boolean;
  note?: string;
  patch?: string;
}

export interface GitHubRemoteCommitDetail {
  sha: string;
  shortSha: string;
  message: string;
  authorName: string;
  authorLogin?: string;
  timestamp: string;
  parents: string[];
  htmlUrl?: string;
  pending?: boolean;
  files: GitHubRemoteCommitFile[];
}

export interface GitHubHistoryResponse {
  branch: string;
  scope?: "branch" | "all";
  commits: GitHubRemoteCommitSummary[];
  page: number;
  perPage: number;
  hasMore: boolean;
  ancestryTruncated?: boolean;
  totalBranches?: number;
  includedBranches?: string[];
  omittedBranches?: string[];
  failedBranches?: string[];
  pinnedRefs?: Record<string, string>;
  remoteStatus?: "ok" | "empty" | "unavailable" | "denied";
  remoteUnavailable?: boolean;
  remoteError?: string;
}

export interface GitHubProjectBinding {
  projectId: string;
  githubUserId?: number;
  installationId: number;
  repoId: number;
  owner: string;
  repoName: string;
  fullName: string;
  private: boolean;
  defaultBranch: string;
  branch: string;
  lastSyncedCommitSha: string;
  lastSyncedLocalRev: number;
  lastSyncedAt?: string;
  status: string;
}

export type GitHubSyncState =
  | "unlinked"
  | "disconnected"
  | "denied"
  | "empty_remote"
  | "in_sync"
  | "outgoing"
  | "incoming"
  | "diverged"
  | "stale";

export interface GitHubProjectStatus {
  projectId: string;
  authoringMode: "lowcode" | "highcode";
  connection: GitHubConnectionStatus;
  linked: boolean;
  binding?: GitHubProjectBinding;
  syncState: GitHubSyncState;
  localRevision: number;
  localDigest: string;
  remoteHeadSha?: string;
  hasLocalChanges: boolean;
  hasRemoteChanges: boolean;
  diffs?: GitHubDiffEntry[];
  stagedDiffs?: GitHubDiffEntry[];
  unstagedDiffs?: GitHubDiffEntry[];
  pendingCommits?: GitHubLocalCommitSummary[];
  stagedContentDigest?: string;
  outgoingWarnings?: GitHubSnapshotWarning[];
  unchangedWarnings?: GitHubSnapshotWarning[];
  warnings?: GitHubSnapshotWarning[];
  publishPolicyNote: string;
  statusMessage?: string;
}

export function syncStateLabel(state: GitHubSyncState): string {
  switch (state) {
    case "unlinked":
      return "Not linked";
    case "disconnected":
      return "GitHub disconnected";
    case "denied":
      return "Access denied";
    case "empty_remote":
      return "Empty remote branch";
    case "in_sync":
      return "In sync";
    case "outgoing":
      return "Outgoing changes";
    case "incoming":
      return "Incoming updates";
    case "diverged":
      return "Diverged";
    case "stale":
      return "Stale revision";
  }
}

export function requiresDestructiveConfirm(diffs: readonly GitHubDiffEntry[] | undefined): boolean {
  return Boolean(diffs?.some((d) => d.status === "deleted"));
}

export function buildGitHubOAuthStartUrl(returnTo: string): string {
  const safe = returnTo.startsWith("/") ? returnTo : "/projects";
  return `/api/v1/github/oauth/start?return_to=${encodeURIComponent(safe)}`;
}
