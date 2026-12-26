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
}

export interface GitHubProjectBinding {
  projectId: string;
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
