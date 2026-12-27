import type {
  GitHubBranch,
  GitHubCommitFileDiff,
  GitHubConnectionStatus,
  GitHubDeviceFlowPoll,
  GitHubDeviceFlowStart,
  GitHubHistoryResponse,
  GitHubInstallation,
  GitHubLocalCommitSummary,
  GitHubProjectBinding,
  GitHubProjectStatus,
  GitHubRemoteCommitDetail,
  GitHubRepository,
  GitHubSnapshotWarning,
} from "@/domain/github";

export class GitHubApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(message: string, status: number, code = "github_error") {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function parseJsonOrThrow<T>(res: Response): Promise<T> {
  const text = await res.text();
  let body: Record<string, unknown> = {};
  if (text) {
    try {
      body = JSON.parse(text) as Record<string, unknown>;
    } catch {
      body = {};
    }
  }
  if (!res.ok) {
    const detail =
      (typeof body.detail === "string" && body.detail) ||
      (typeof body.message === "string" && body.message) ||
      `Request failed (${res.status})`;
    const code = (typeof body.code === "string" && body.code) || "github_error";
    throw new GitHubApiError(detail, res.status, code);
  }
  return body as T;
}

export async function getGitHubStatusApi(signal?: AbortSignal): Promise<GitHubConnectionStatus> {
  const res = await fetch("/api/v1/github/status", { credentials: "same-origin", signal });
  return parseJsonOrThrow<GitHubConnectionStatus>(res);
}

export async function startGitHubDeviceFlowApi(): Promise<GitHubDeviceFlowStart> {
  const res = await fetch("/api/v1/github/device/start", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  return parseJsonOrThrow<GitHubDeviceFlowStart>(res);
}

export async function pollGitHubDeviceFlowApi(flowId: string): Promise<GitHubDeviceFlowPoll> {
  const res = await fetch("/api/v1/github/device/poll", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ flowId }),
  });
  return parseJsonOrThrow<GitHubDeviceFlowPoll>(res);
}

export async function disconnectGitHubApi(): Promise<void> {
  const res = await fetch("/api/v1/github/disconnect", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  await parseJsonOrThrow<{ disconnected: boolean }>(res);
}

export async function listGitHubInstallationsApi(signal?: AbortSignal): Promise<GitHubInstallation[]> {
  const res = await fetch("/api/v1/github/installations", { credentials: "same-origin", signal });
  const data = await parseJsonOrThrow<{ installations: GitHubInstallation[] }>(res);
  return data.installations ?? [];
}

export async function listGitHubRepositoriesApi(
  installationId: number,
  query = "",
  signal?: AbortSignal,
): Promise<GitHubRepository[]> {
  const params = new URLSearchParams({ installationId: String(installationId) });
  if (query.trim()) params.set("q", query.trim());
  const res = await fetch(`/api/v1/github/repositories?${params.toString()}`, {
    credentials: "same-origin",
    signal,
  });
  const data = await parseJsonOrThrow<{ repositories: GitHubRepository[] }>(res);
  return data.repositories ?? [];
}

export async function listGitHubRepoBranchesApi(
  owner: string,
  repo: string,
  signal?: AbortSignal,
): Promise<GitHubBranch[]> {
  const params = new URLSearchParams({ owner, repo });
  const res = await fetch(`/api/v1/github/repositories/branches?${params.toString()}`, {
    credentials: "same-origin",
    signal,
  });
  const data = await parseJsonOrThrow<{ branches: GitHubBranch[] }>(res);
  return data.branches ?? [];
}

export async function detectGitHubRepoModeApi(
  owner: string,
  repo: string,
  branch: string,
  signal?: AbortSignal,
): Promise<"lowcode" | "highcode"> {
  const params = new URLSearchParams({ owner, repo });
  if (branch.trim()) params.set("branch", branch.trim());
  const res = await fetch(`/api/v1/github/repositories/detect-mode?${params.toString()}`, {
    credentials: "same-origin",
    signal,
  });
  const data = await parseJsonOrThrow<{ authoringMode: "lowcode" | "highcode" }>(res);
  return data.authoringMode === "lowcode" ? "lowcode" : "highcode";
}

export async function createGitHubRepositoryApi(input: {
  projectId?: string;
  owner?: string;
  ownerType?: "user" | "org";
  name: string;
  description?: string;
  private: boolean;
  branch?: string;
}): Promise<{ repository: GitHubRepository; linked: boolean; warning?: string }> {
  const res = await fetch("/api/v1/github/repositories", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  return parseJsonOrThrow(res);
}

export async function importGitHubRepositoryApi(input: {
  installationId: number;
  owner: string;
  repo: string;
  branch?: string;
  authoringMode: "highcode" | "lowcode";
  projectName?: string;
}): Promise<{
  project: { id: string; name: string; authoringMode: string };
  commitSha: string;
  warnings?: GitHubSnapshotWarning[];
  unsupported?: GitHubSnapshotWarning[];
}> {
  const res = await fetch("/api/v1/github/import", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  return parseJsonOrThrow(res);
}

export async function getProjectGitHubStatusApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<GitHubProjectStatus> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github`, {
    credentials: "same-origin",
    signal,
  });
  return parseJsonOrThrow<GitHubProjectStatus>(res);
}

export async function linkProjectGitHubApi(
  projectId: string,
  input: { installationId: number; owner: string; repo: string; branch?: string; linkIntent?: "sync" | "export" | "import" },
): Promise<GitHubProjectBinding> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/link`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  return parseJsonOrThrow<GitHubProjectBinding>(res);
}

export async function unlinkProjectGitHubApi(projectId: string): Promise<void> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/unlink`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  await parseJsonOrThrow(res);
}

export async function listProjectGitHubBranchesApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<GitHubBranch[]> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/branches`, {
    credentials: "same-origin",
    signal,
  });
  const data = await parseJsonOrThrow<{ branches: GitHubBranch[] }>(res);
  return data.branches ?? [];
}

export async function createProjectGitHubBranchApi(
  projectId: string,
  branch: string,
  fromBranch?: string,
  expectedRepoId?: number,
): Promise<GitHubBranch> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/branches`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ branch, fromBranch, expectedRepoId }),
  });
  return parseJsonOrThrow<GitHubBranch>(res);
}

export async function switchProjectGitHubBranchApi(
  projectId: string,
  branch: string,
  dirtyLocal: boolean,
  expectedRepoId?: number,
): Promise<GitHubProjectBinding> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/branch`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ branch, dirtyLocal, expectedRepoId }),
  });
  return parseJsonOrThrow<GitHubProjectBinding>(res);
}

export interface GitHubFileDiff {
  path: string;
  status: "added" | "modified" | "deleted" | "unchanged";
  binary?: boolean;
  localContent: string;
  remoteContent: string;
  remoteHeadSha?: string;
  localRevision: number;
  branch?: string;
  repoId?: number;
  originalLabel?: string;
  modifiedLabel?: string;
}

export async function getProjectGitHubFileDiffApi(
  projectId: string,
  path: string,
  opts?: { expectedRemoteHead?: string; expectedLocalRevision?: number; scope?: "remote" | "staged" | "working"; signal?: AbortSignal },
): Promise<GitHubFileDiff> {
  const params = new URLSearchParams({ path });
  if (opts?.expectedRemoteHead) params.set("expectedRemoteHead", opts.expectedRemoteHead);
  if (opts?.expectedLocalRevision && opts.expectedLocalRevision > 0) {
    params.set("expectedLocalRevision", String(opts.expectedLocalRevision));
  }
  if (opts?.scope) params.set("scope", opts.scope);
  const res = await fetch(
    `/api/v1/projects/${encodeURIComponent(projectId)}/github/file-diff?${params.toString()}`,
    { credentials: "same-origin", signal: opts?.signal },
  );
  return parseJsonOrThrow<GitHubFileDiff>(res);
}

export async function commitPushGitHubApi(
  projectId: string,
  input: {
    message: string;
    expectedLocalRevision: number;
    expectedRemoteHead: string;
    expectEmptyRemote?: boolean;
    expectedRepoId?: number;
    expectedBranch?: string;
    confirmDeletions?: boolean;
    confirmSensitive?: boolean;
    allowNonEmptyRemote?: boolean;
    includeGenerated?: boolean;
    paths?: string[];
  },
): Promise<{ commitSha: string; htmlUrl?: string; localRevision: number; reconciled?: boolean }> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/commit-push`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  return parseJsonOrThrow(res);
}

export async function pullGitHubApi(
  projectId: string,
  input: {
    expectedLocalRevision: number;
    expectedRemoteHead?: string;
    expectedRepoId?: number;
    expectedBranch?: string;
    dirtyLocal: boolean;
    resolution?: "overwrite_local";
  },
): Promise<{ commitSha: string; localRevision: number }> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/pull`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  return parseJsonOrThrow(res);
}

export async function createGitHubPullRequestApi(
  projectId: string,
  input: { title: string; body?: string; head?: string; base?: string; expectedRepoId?: number },
): Promise<{ number: number; title: string; htmlUrl: string }> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/pull-requests`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  return parseJsonOrThrow(res);
}

export type GitHubGrantOperation =
  | "commit_push"
  | "pull"
  | "create_branch"
  | "create_pr"
  | "ensure_dev_branch"
  | "issue_create"
  | "issue_comment"
  | "issue_update"
  | "issue_close"
  | "issue_reopen"
  | "issue_comment_edit";

export interface GitHubGrantRecord {
  id: string;
  actorId: string;
  credentialId: string;
  projectId: string;
  repoId: number;
  branch: string;
  operation: string;
  issueNumber?: number;
  expectedLocalRevision?: number;
  expectedRemoteHead?: string;
  expectEmptyRemote?: boolean;
  issuedAt: string;
  expiresAt: string;
  consumedAt?: string;
  revokedAt?: string;
}

export interface McpCredentialOption {
  credentialId: string;
  label: string;
  scope: string;
}

export async function listProjectGitHubGrantsApi(projectId: string): Promise<{
  grants: GitHubGrantRecord[];
  credentials: McpCredentialOption[];
}> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/grants`, {
    credentials: "same-origin",
  });
  return parseJsonOrThrow(res);
}

export async function issueProjectGitHubGrantApi(
  projectId: string,
  input: {
    credentialId: string;
    operation: GitHubGrantOperation;
    branch?: string;
    issueNumber?: number;
    expectedLocalRevision?: number;
    expectedRemoteHead?: string;
    expectEmptyRemote?: boolean;
  },
): Promise<GitHubGrantRecord> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/grants`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  return parseJsonOrThrow(res);
}

export async function revokeProjectGitHubGrantApi(projectId: string, grantId: string): Promise<void> {
  const res = await fetch(
    `/api/v1/projects/${encodeURIComponent(projectId)}/github/grants/${encodeURIComponent(grantId)}/revoke`,
    {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    },
  );
  await parseJsonOrThrow(res);
}

export async function stageGitHubPathsApi(
  projectId: string,
  input: {
    paths?: string[];
    stageAll?: boolean;
    expectedLocalRevision?: number;
    expectedRepoId?: number;
    expectedBranch?: string;
    expectedGitHubUserId?: number;
    expectedInstallationId?: number;
  },
): Promise<GitHubProjectStatus> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/stage`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  return parseJsonOrThrow<GitHubProjectStatus>(res);
}

export async function unstageGitHubPathsApi(
  projectId: string,
  input: {
    paths?: string[];
    stageAll?: boolean;
    expectedLocalRevision?: number;
    expectedRepoId?: number;
    expectedBranch?: string;
    expectedStagedDigest?: string;
    expectedGitHubUserId?: number;
    expectedInstallationId?: number;
  },
): Promise<GitHubProjectStatus> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/unstage`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  return parseJsonOrThrow<GitHubProjectStatus>(res);
}

export async function commitLocalGitHubApi(
  projectId: string,
  input: {
    message: string;
    expectedStagedDigest?: string;
    expectedRepoId?: number;
    expectedBranch?: string;
    expectedGitHubUserId?: number;
    expectedInstallationId?: number;
    confirmDeletions?: boolean;
    confirmSensitive?: boolean;
  },
): Promise<GitHubLocalCommitSummary> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/commit`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  return parseJsonOrThrow<GitHubLocalCommitSummary>(res);
}

export async function pushPendingGitHubApi(
  projectId: string,
  input: {
    expectedRemoteHead: string;
    expectEmptyRemote?: boolean;
    expectedRepoId?: number;
    expectedBranch?: string;
    expectedPendingTipId?: string;
    expectedPendingCount?: number;
    expectedGitHubUserId?: number;
    expectedInstallationId?: number;
    allowNonEmptyRemote?: boolean;
  },
): Promise<{ pushedCount: number; commitSha: string; htmlUrl?: string }> {
  const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/github/push`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  return parseJsonOrThrow(res);
}

export async function getGitHubHistoryApi(
  projectId: string,
  opts?: {
    branch?: string;
    scope?: "branch" | "all";
    page?: number;
    perPage?: number;
    pinnedRefs?: Record<string, string>;
    signal?: AbortSignal;
  },
): Promise<GitHubHistoryResponse> {
  const params = new URLSearchParams();
  if (opts?.branch) params.set("branch", opts.branch);
  if (opts?.scope) params.set("scope", opts.scope);
  if (opts?.page) params.set("page", String(opts.page));
  if (opts?.perPage) params.set("per_page", String(opts.perPage));
  if (opts?.pinnedRefs) {
    const entries = Object.entries(opts.pinnedRefs).filter(([b, sha]) => b && sha);
    if (entries.length > 0) {
      params.set("refs", entries.map(([b, sha]) => `${b}:${sha}`).join(","));
    }
  }
  const qs = params.toString();
  const res = await fetch(
    `/api/v1/projects/${encodeURIComponent(projectId)}/github/history${qs ? `?${qs}` : ""}`,
    { credentials: "same-origin", signal: opts?.signal },
  );
  return parseJsonOrThrow<GitHubHistoryResponse>(res);
}

export async function getGitHubCommitDetailApi(
  projectId: string,
  sha: string,
  signal?: AbortSignal,
): Promise<GitHubRemoteCommitDetail> {
  const res = await fetch(
    `/api/v1/projects/${encodeURIComponent(projectId)}/github/commits/${encodeURIComponent(sha)}`,
    { credentials: "same-origin", signal },
  );
  return parseJsonOrThrow<GitHubRemoteCommitDetail>(res);
}

export async function getGitHubCommitFileDiffApi(
  projectId: string,
  sha: string,
  path: string,
  signal?: AbortSignal,
): Promise<GitHubCommitFileDiff> {
  const params = new URLSearchParams({ path });
  const res = await fetch(
    `/api/v1/projects/${encodeURIComponent(projectId)}/github/commits/${encodeURIComponent(sha)}/file-diff?${params.toString()}`,
    { credentials: "same-origin", signal },
  );
  return parseJsonOrThrow<GitHubCommitFileDiff>(res);
}
