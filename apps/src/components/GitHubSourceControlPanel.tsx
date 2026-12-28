import { lazy, Suspense, useCallback, useEffect, useState } from "react";
import {
  AlertTriangle, ArrowDownToLine, ArrowUpFromLine, Check, ExternalLink,
  GitBranch, MoreHorizontal, RefreshCw, Shield, Unlink,
} from "lucide-react";
import {
  commitLocalGitHubApi,
  createGitHubPullRequestApi,
  createGitHubRepositoryApi,
  createProjectGitHubBranchApi,
  linkProjectGitHubApi,
  listGitHubInstallationsApi,
  listGitHubRepositoriesApi,
  listProjectGitHubBranchesApi,
  pullGitHubApi,
  pushPendingGitHubApi,
  stageGitHubPathsApi,
  switchProjectGitHubBranchApi,
  unlinkProjectGitHubApi,
  unstageGitHubPathsApi,
} from "@/adapters/github-api";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog, DialogContent, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import {
  requiresDestructiveConfirm, syncStateLabel,
  type GitHubBranch, type GitHubInstallation, type GitHubRepository,
} from "@/domain/github";
import { isDesktopMode } from "@/adapters/desktop-api";
import { GitHubDesktopAuthCard } from "./GitHubDesktopAuthCard";
import { useGitHubStore } from "@/store/github-store";
import { GitHubBranchBar } from "./GitHubBranchBar";
import { GitHubDeviceConnectCard } from "./GitHubDeviceConnectCard";
import { GitHubFileChangesSection } from "./GitHubFileChangesSection";
import { GitHubGrantsSection } from "./GitHubGrantsSection";
import { GitHubLinkRepoCard } from "./GitHubLinkRepoCard";
import { GitHubPendingCommitsSection } from "./GitHubPendingCommitsSection";

const GitHubGraphSection = lazy(() => import("./GitHubGraphSection").then((m) => ({ default: m.GitHubGraphSection })));

interface Props {
  projectId: string;
  dirtyLocal: boolean;
  variant?: "sidebar" | "drawer";
  onSynced?: () => void;
  onOpenFileDiff?: (path: string, scope?: "staged" | "working") => void;
  onResolveConflict?: (path: string) => void;
  onDiscardFile?: (path: string) => Promise<void> | void;
}

export function GitHubSourceControlPanel({
  projectId,
  dirtyLocal,
  variant = "drawer",
  onSynced,
  onOpenFileDiff,
  onResolveConflict,
  onDiscardFile,
}: Props) {
  const status = useGitHubStore((s) => s.projectStatuses[projectId]);
  const loading = useGitHubStore((s) => s.projectLoading[projectId] ?? false);
  const loadError = useGitHubStore((s) => s.projectErrors[projectId]);
  const loadProjectStatus = useGitHubStore((s) => s.loadProjectStatus);

  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const [actionNotice, setActionNotice] = useState<string | null>(null);
  const [commitMessage, setCommitMessage] = useState("");
  const [confirmDeletions, setConfirmDeletions] = useState(false);
  const [confirmSensitive, setConfirmSensitive] = useState(false);
  const [allowNonEmptyRemote, setAllowNonEmptyRemote] = useState(false);
  const [grantsOpen, setGrantsOpen] = useState(false);

  const [branches, setBranches] = useState<GitHubBranch[]>([]);
  const [branchesLoading, setBranchesLoading] = useState(false);
  const [branchesError, setBranchesError] = useState<string | null>(null);
  const [deviceConnectOpen, setDeviceConnectOpen] = useState(false);
  const [desktopAuthOpen, setDesktopAuthOpen] = useState(false);
  const [installations, setInstallations] = useState<GitHubInstallation[]>([]);
  const [installationsLoaded, setInstallationsLoaded] = useState(false);
  const [installationsError, setInstallationsError] = useState<string | null>(null);
  const [selectedInst, setSelectedInst] = useState<string>("");
  const [repos, setRepos] = useState<GitHubRepository[]>([]);
  const [reposLoading, setReposLoading] = useState(false);
  const [reposError, setReposError] = useState<string | null>(null);
  const [selectedRepo, setSelectedRepo] = useState<string>("");

  const refresh = useCallback(async () => {
    await loadProjectStatus(projectId, true);
  }, [loadProjectStatus, projectId]);

  useEffect(() => {
    void loadProjectStatus(projectId);
  }, [loadProjectStatus, projectId]);

  const loadInstallations = useCallback(async (signal?: AbortSignal) => {
    setInstallationsError(null);
    try {
      const list = await listGitHubInstallationsApi(signal);
      if (signal?.aborted) return;
      setInstallations(list);
      setInstallationsLoaded(true);
      if (list.length > 0) {
        setSelectedInst((prev) => (prev && list.some((i) => String(i.id) === prev) ? prev : String(list[0].id)));
      }
    } catch (err) {
      if (signal?.aborted) return;
      setInstallationsError(err instanceof Error ? err.message : "Failed to load installations.");
    }
  }, []);

  const loadBranches = useCallback(async (signal?: AbortSignal) => {
    setBranchesLoading(true);
    setBranchesError(null);
    try {
      const list = await listProjectGitHubBranchesApi(projectId, signal);
      if (signal?.aborted) return;
      setBranches(list);
    } catch (err) {
      if (signal?.aborted) return;
      setBranchesError(err instanceof Error ? err.message : "Failed to load branches.");
    } finally {
      if (!signal?.aborted) setBranchesLoading(false);
    }
  }, [projectId]);

  const loadRepos = useCallback(async (instId: string, signal?: AbortSignal) => {
    if (!instId) return;
    setReposLoading(true);
    setReposError(null);
    try {
      const list = await listGitHubRepositoriesApi(Number(instId), "", signal);
      if (signal?.aborted) return;
      setRepos(list);
      if (list.length > 0) {
        setSelectedRepo((prev) => (prev && list.some((r) => r.fullName === prev) ? prev : list[0].fullName));
      } else {
        setSelectedRepo("");
      }
    } catch (err) {
      if (signal?.aborted) return;
      setReposError(err instanceof Error ? err.message : "Failed to load repositories.");
    } finally {
      if (!signal?.aborted) setReposLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!status?.connection.connected) return;
    const ac = new AbortController();
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (cancelled) return;
      if (status.linked) void loadBranches(ac.signal);
      else void loadInstallations(ac.signal);
    });
    return () => { cancelled = true; ac.abort(); };
  }, [loadBranches, loadInstallations, status?.connection.connected, status?.linked]);

  useEffect(() => {
    if (!selectedInst || status?.linked) return;
    const ac = new AbortController();
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadRepos(selectedInst, ac.signal);
    });
    return () => { cancelled = true; ac.abort(); };
  }, [loadRepos, selectedInst, status?.linked]);

  const handleConnect = () => {
    const returnTo = typeof window !== "undefined" ? window.location.pathname : `/projects/${projectId}`;
    if (isDesktopMode()) {
      setDesktopAuthOpen(true);
      return;
    }
    window.location.assign(`/api/v1/github/oauth/start?return_to=${encodeURIComponent(returnTo.startsWith("/") ? returnTo : "/projects")}`);
  };

  const handleLinkExisting = async () => {
    const repo = repos.find((r) => r.fullName === selectedRepo);
    if (!repo) return;
    setBusy(true);
    setActionError(null);
    try {
      await linkProjectGitHubApi(projectId, {
        installationId: Number(selectedInst),
        owner: repo.owner,
        repo: repo.name,
        branch: repo.defaultBranch,
      });
      await refresh();
      setActionNotice(`Linked to ${repo.fullName}.`);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to link repository.");
    } finally {
      setBusy(false);
    }
  };

  const handleCreateRepo = async (input: { name: string; description: string; isPublic: boolean; confirmPublic: boolean }) => {
    if (!input.name) return;
    if (input.isPublic && !input.confirmPublic) {
      setActionError("Confirm public visibility before creating a public repository.");
      return;
    }
    const inst = installations.find((i) => String(i.id) === selectedInst);
    setBusy(true);
    setActionError(null);
    try {
      const res = await createGitHubRepositoryApi({
        projectId,
        owner: inst?.account,
        ownerType: inst?.accountType === "Organization" ? "org" : "user",
        name: input.name,
        description: input.description,
        private: !input.isPublic,
      });
      await refresh();
      setActionNotice(res.warning ?? `Created and linked ${res.repository.fullName}.`);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to create repository.");
    } finally {
      setBusy(false);
    }
  };

  const applyStatusUpdate = useCallback((nextStatus: typeof status) => {
    if (!nextStatus) return;
    useGitHubStore.setState((s) => ({
      projectStatuses: { ...s.projectStatuses, [projectId]: nextStatus },
      projectErrors: { ...s.projectErrors, [projectId]: null },
    }));
  }, [projectId]);

  const targetGuard = (st: typeof status) => ({
    expectedRepoId: st?.binding?.repoId,
    expectedBranch: st?.binding?.branch,
    expectedGitHubUserId: st?.binding?.githubUserId ?? st?.connection?.user?.id,
    expectedInstallationId: st?.binding?.installationId,
  });

  const handleStage = async (input: { paths?: string[]; stageAll?: boolean }) => {
    setBusy(true); setActionError(null); setActionNotice(null);
    try {
      const next = await stageGitHubPathsApi(projectId, {
        ...input, expectedLocalRevision: status?.localRevision, ...targetGuard(status),
      });
      applyStatusUpdate(next);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to stage changes.");
    } finally { setBusy(false); }
  };

  const handleUnstage = async (input: { paths?: string[]; stageAll?: boolean }) => {
    setBusy(true); setActionError(null); setActionNotice(null);
    try {
      const next = await unstageGitHubPathsApi(projectId, {
        ...input, expectedLocalRevision: status?.localRevision,
        expectedStagedDigest: status?.stagedContentDigest, ...targetGuard(status),
      });
      applyStatusUpdate(next);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to unstage changes.");
    } finally { setBusy(false); }
  };

  const handleCommitLocal = async (stageAllFirst = false) => {
    if (!status?.binding || !commitMessage.trim()) return;
    setBusy(true); setActionError(null); setActionNotice(null);
    try {
      let currentStatus = status;
      if (stageAllFirst) {
        currentStatus = await stageGitHubPathsApi(projectId, {
          stageAll: true, expectedLocalRevision: status.localRevision, ...targetGuard(status),
        });
        applyStatusUpdate(currentStatus);
      }
      const stagedList = currentStatus.stagedDiffs ?? [];
      if (stagedList.length === 0) {
        setActionError("Stage at least one file before committing.");
        return;
      }
      const hasDeletions = requiresDestructiveConfirm(stagedList);
      const outWarn = (currentStatus.outgoingWarnings ?? currentStatus.warnings ?? []);
      const hasBlock = outWarn.some((w) => w.severity === "block");
      if (hasBlock) {
        setActionError("Remove or unstage blocked secrets/paths before committing.");
        return;
      }
      const hasWarn = outWarn.some((w) => w.severity !== "block");
      if (hasDeletions && !confirmDeletions) {
        setActionError("Confirm staged file deletions before committing.");
        return;
      }
      if (hasWarn && !confirmSensitive) {
        setActionError("Review and acknowledge outgoing warnings before committing.");
        return;
      }
      const created = await commitLocalGitHubApi(projectId, {
        message: commitMessage.trim(),
        expectedStagedDigest: currentStatus.stagedContentDigest,
        ...targetGuard(currentStatus),
        confirmDeletions,
        confirmSensitive,
      });
      setCommitMessage("");
      setConfirmDeletions(false);
      setConfirmSensitive(false);
      await refresh();
      setActionNotice(`Committed locally (${created.id}). Ready to push.`);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Local commit failed.");
    } finally { setBusy(false); }
  };

  const handlePushPending = async () => {
    if (!status?.binding) return;
    const needsInitialNonEmptyConfirm = !status.binding.lastSyncedCommitSha && Boolean(status.remoteHeadSha);
    if (needsInitialNonEmptyConfirm && !allowNonEmptyRemote) {
      setActionError("Confirm pushing over a non-empty remote branch.");
      return;
    }
    setBusy(true); setActionError(null); setActionNotice(null);
    try {
      const pendingList = status.pendingCommits ?? [];
      const res = await pushPendingGitHubApi(projectId, {
        expectedRemoteHead: status.remoteHeadSha ?? "",
        expectEmptyRemote: !status.remoteHeadSha,
        ...targetGuard(status),
        expectedPendingTipId: pendingList.length > 0 ? pendingList[pendingList.length - 1].id : undefined,
        expectedPendingCount: pendingList.length,
        allowNonEmptyRemote,
      });
      setAllowNonEmptyRemote(false);
      await refresh();
      setActionNotice(`Pushed ${res.pushedCount} commit(s) to ${status.binding.branch} (${res.commitSha.slice(0, 7)}).`);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Push failed.");
    } finally {
      setBusy(false);
    }
  };

  const handlePull = async (resolution?: "overwrite_local") => {
    if (!status?.binding) return;
    setBusy(true);
    setActionError(null);
    setActionNotice(null);
    try {
      const res = await pullGitHubApi(projectId, {
        expectedLocalRevision: status.localRevision,
        expectedRemoteHead: status.remoteHeadSha,
        expectedRepoId: status.binding.repoId,
        expectedBranch: status.binding.branch,
        dirtyLocal,
        resolution,
      });
      await refresh();
      onSynced?.();
      setActionNotice(`Pulled ${res.commitSha.slice(0, 7)} into revision v${res.localRevision}.`);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Pull failed.");
    } finally {
      setBusy(false);
    }
  };

  const handleSwitchBranch = async (branch: string) => {
    setBusy(true);
    setActionError(null);
    try {
      await switchProjectGitHubBranchApi(projectId, branch, dirtyLocal, status?.binding?.repoId);
      await refresh();
      onSynced?.();
      setActionNotice(`Switched to branch ${branch}.`);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to switch branch.");
    } finally {
      setBusy(false);
    }
  };

  const handleCreateBranch = async (name: string) => {
    setBusy(true);
    setActionError(null);
    try {
      const br = await createProjectGitHubBranchApi(projectId, name, status?.binding?.branch, status?.binding?.repoId);
      await listProjectGitHubBranchesApi(projectId).then(setBranches).catch(() => {});
      await switchProjectGitHubBranchApi(projectId, br.name, dirtyLocal, status?.binding?.repoId);
      await refresh();
      setActionNotice(`Created and switched to branch ${br.name}.`);
      return true;
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to create branch.");
      return false;
    } finally {
      setBusy(false);
    }
  };

  const handleCreatePR = async (title: string, base: string) => {
    if (!status?.binding) return null;
    setBusy(true);
    setActionError(null);
    try {
      const pr = await createGitHubPullRequestApi(projectId, {
        title,
        head: status.binding.branch,
        base,
        expectedRepoId: status.binding.repoId,
      });
      setActionNotice(`Opened PR #${pr.number}.`);
      return pr.htmlUrl;
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to create pull request.");
      return null;
    } finally {
      setBusy(false);
    }
  };

  const handleUnlink = async () => {
    setBusy(true);
    setActionError(null);
    try {
      await unlinkProjectGitHubApi(projectId);
      await refresh();
      setActionNotice("Unlinked repository.");
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to unlink repository.");
    } finally {
      setBusy(false);
    }
  };

  if (loading && !status) {
    return (
      <div className="space-y-2.5 p-3">
        <Skeleton className="h-4 w-28" />
        <Skeleton className="h-10 w-full" />
        <Skeleton className="h-7 w-full" />
        <Skeleton className="h-14 w-full" />
        <Skeleton className="h-20 w-full" />
      </div>
    );
  }
  if (loadError && !status) {
    return (
      <div role="alert" className="space-y-2 p-3 text-xs text-destructive">
        <p>{loadError}</p>
        <Button type="button" size="xs" variant="outline" onClick={() => void refresh()}>
          Retry
        </Button>
      </div>
    );
  }
  if (!status) return null;

  const { connection, linked, binding } = status;
  const stagedDiffs = status.stagedDiffs ?? [];
  const unstagedDiffs = status.unstagedDiffs ?? [];
  const pendingCommits = status.pendingCommits ?? [];
  const outgoingWarnings = status.outgoingWarnings ?? status.warnings ?? [];
  const unchangedWarnings = status.unchangedWarnings ?? [];
  const hasBlockedSecret = outgoingWarnings.some((w) => w.severity === "block");
  const hasDeletions = requiresDestructiveConfirm(stagedDiffs);
  const needsNonEmptyConfirm = Boolean(binding && !binding.lastSyncedCommitSha && status.remoteHeadSha);
  const isSidebar = variant === "sidebar";

  return (
    <div className={isSidebar ? "flex min-h-0 flex-1 flex-col overflow-y-auto p-2.5 text-xs" : "space-y-3 text-xs"}>
      <div className="space-y-2.5">
        {isSidebar && (
          <div className="flex items-center justify-between px-0.5">
            <span className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
              Source Control
            </span>
            {linked && binding && (
              <div className="flex items-center gap-0.5">
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-xs"
                  onClick={() => void refresh()}
                  disabled={busy || loading}
                  title="Fetch & refresh"
                >
                  <RefreshCw className={`size-3.5 ${loading ? "animate-spin" : ""}`} />
                </Button>
                <Button type="button" variant="ghost" size="icon-xs" asChild title="Open on GitHub">
                  <a href={`https://github.com/${binding.fullName}`} target="_blank" rel="noopener noreferrer">
                    <ExternalLink className="size-3.5" />
                  </a>
                </Button>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button type="button" variant="ghost" size="icon-xs" title="More actions">
                      <MoreHorizontal className="size-3.5" />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end" className="w-48">
                    <DropdownMenuItem onSelect={() => setGrantsOpen(true)}>
                      <Shield className="size-3.5" /> MCP Agent Grants
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem variant="destructive" onSelect={() => void handleUnlink()}>
                      <Unlink className="size-3.5" /> Unlink Repository
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
            )}
          </div>
        )}

        {loadError && status && (
          <div role="alert" className="flex items-center justify-between gap-2 rounded border border-destructive/40 bg-destructive/10 px-2 py-1 text-[11px] text-destructive">
            <span className="truncate">{loadError}</span>
            <Button type="button" size="xs" variant="outline" onClick={() => void refresh()}>
              Retry
            </Button>
          </div>
        )}
        {actionError && (
          <div role="alert" className="rounded border border-destructive/40 bg-destructive/10 px-2 py-1 text-[11px] text-destructive">
            {actionError}
          </div>
        )}
        {actionNotice && (
          <div role="status" className="rounded border border-emerald-500/30 bg-emerald-500/10 px-2 py-1 text-[11px] text-emerald-700 dark:text-emerald-300">
            {actionNotice}
          </div>
        )}
        {dirtyLocal && (
          <div role="status" className="flex items-center gap-1.5 text-[11px] text-amber-600 dark:text-amber-400">
            <AlertTriangle className="size-3 shrink-0" />
            <span>Unsaved editor changes detected.</span>
          </div>
        )}

        {desktopAuthOpen ? <GitHubDesktopAuthCard returnTo={`/projects/${projectId}`} onConnected={() => { setDesktopAuthOpen(false); void refresh(); }} onCancel={() => setDesktopAuthOpen(false)} /> : !connection.configured ? (
          <div className="rounded-lg border border-border bg-card p-3 text-xs text-muted-foreground">
            GitHub integration is temporarily unavailable. Local editing continues normally.
          </div>
        ) : !connection.connected ? (
          deviceConnectOpen ? (
            <GitHubDeviceConnectCard
              onConnected={() => {
                setDeviceConnectOpen(false);
                void refresh();
              }}
              onCancel={() => setDeviceConnectOpen(false)}
            />
          ) : (
            <div className="flex items-center justify-between gap-2 rounded-lg border border-border bg-card p-3">
              <div className="space-y-0.5">
                <p className="text-xs font-medium">Connect GitHub</p>
                <p className="text-[11px] text-muted-foreground">Sign in with your GitHub account.</p>
              </div>
              <Button
                type="button"
                size="xs"
                onClick={connection.authMode === "device" ? () => setDeviceConnectOpen(true) : handleConnect}
              >
                <GitBranch className="size-3.5" /> Connect
              </Button>
            </div>
          )
        ) : !linked ? (
          <GitHubLinkRepoCard
            installUrl={connection.installUrl}
            installations={installations}
            installationsLoaded={installationsLoaded}
            installationsError={installationsError}
            onRetryInstallations={() => void loadInstallations()}
            selectedInst={selectedInst}
            onSelectInst={setSelectedInst}
            repos={repos}
            reposLoading={reposLoading}
            reposError={reposError}
            onRetryRepos={() => void loadRepos(selectedInst)}
            selectedRepo={selectedRepo}
            onSelectRepo={setSelectedRepo}
            busy={busy}
            onLinkExisting={handleLinkExisting}
            onCreateRepo={handleCreateRepo}
          />
        ) : binding ? (
          <div className="space-y-2">
            <div className="flex items-center justify-between gap-2 px-0.5">
              <div className="flex min-w-0 items-center gap-1.5">
                <span
                  className={`size-2 shrink-0 rounded-full ${
                    status.syncState === "in_sync"
                      ? "bg-emerald-500"
                      : status.syncState === "diverged"
                        ? "bg-destructive"
                        : "bg-amber-500"
                  }`}
                  title={syncStateLabel(status.syncState)}
                />
                <span className="truncate font-mono text-[11px] font-medium" title={binding.fullName}>
                  {binding.fullName}
                </span>
              </div>
              <span className="shrink-0 font-mono text-[10px] text-muted-foreground">
                r{status.localRevision}
                {status.remoteHeadSha ? ` · ${status.remoteHeadSha.slice(0, 7)}` : ""}
              </span>
              {!isSidebar && (
                <div className="flex shrink-0 items-center gap-0.5">
                  <Button type="button" variant="ghost" size="icon-xs" onClick={() => void refresh()} disabled={busy} title="Refresh">
                    <RefreshCw className="size-3.5" />
                  </Button>
                  <Button type="button" variant="ghost" size="icon-xs" asChild title="Open on GitHub">
                    <a href={`https://github.com/${binding.fullName}`} target="_blank" rel="noopener noreferrer">
                      <ExternalLink className="size-3.5" />
                    </a>
                  </Button>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button type="button" variant="ghost" size="icon-xs" title="More actions">
                        <MoreHorizontal className="size-3.5" />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end" className="w-48">
                      <DropdownMenuItem onSelect={() => setGrantsOpen(true)}>
                        <Shield className="size-3.5" /> MCP Agent Grants
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem variant="destructive" onSelect={() => void handleUnlink()}>
                        <Unlink className="size-3.5" /> Unlink Repository
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              )}
            </div>

            {status.statusMessage && (
              <p className="px-0.5 text-[11px] text-muted-foreground">{status.statusMessage}</p>
            )}

            {branchesError && (
              <div role="alert" className="flex items-center justify-between gap-2 rounded border border-destructive/40 bg-destructive/10 px-2 py-1 text-[11px] text-destructive">
                <span className="truncate">{branchesError}</span>
                <Button type="button" size="xs" variant="outline" onClick={() => void loadBranches()}>
                  Retry
                </Button>
              </div>
            )}
            <GitHubBranchBar
              currentBranch={binding.branch}
              defaultBranch={binding.defaultBranch}
              branches={branches}
              branchesLoading={branchesLoading}
              busy={busy}
              dirtyLocal={dirtyLocal}
              onSwitchBranch={handleSwitchBranch}
              onCreateBranch={handleCreateBranch}
              onCreatePR={handleCreatePR}
            />

            <div className="space-y-1.5">
              <Textarea
                value={commitMessage}
                onChange={(e) => setCommitMessage(e.target.value)}
                placeholder="Message"
                rows={2}
                className="min-h-12 resize-y text-xs"
              />
              <div className="flex items-center gap-1.5">
                <Button
                  type="button"
                  size="xs"
                  className="flex-1"
                  disabled={busy || !commitMessage.trim() || stagedDiffs.length === 0 || hasBlockedSecret || status.syncState === "denied"}
                  title={stagedDiffs.length === 0 ? "Stage changes first" : status.publishPolicyNote}
                  onClick={() => void handleCommitLocal(false)}
                >
                  <Check className="size-3" />
                  {stagedDiffs.length > 0 ? `Commit (${stagedDiffs.length})` : "Commit"}
                </Button>
                <Button
                  type="button"
                  size="xs"
                  variant={pendingCommits.length > 0 ? "default" : "outline"}
                  disabled={busy || pendingCommits.length === 0 || status.syncState === "denied"}
                  onClick={() => void handlePushPending()}
                >
                  <ArrowUpFromLine className="size-3" />
                  {pendingCommits.length > 0 ? `Push (${pendingCommits.length})` : "Push"}
                </Button>
                <Button
                  type="button"
                  size="xs"
                  variant="outline"
                  disabled={busy || dirtyLocal || !status.remoteHeadSha || stagedDiffs.length > 0 || pendingCommits.length > 0}
                  onClick={() => void handlePull()}
                >
                  <ArrowDownToLine className="size-3" /> Pull
                </Button>
                {status.syncState === "diverged" && (
                  <Button
                    type="button"
                    size="xs"
                    variant="destructive"
                    disabled={busy || dirtyLocal || stagedDiffs.length > 0 || pendingCommits.length > 0}
                    onClick={() => void handlePull("overwrite_local")}
                    title="Overwrite local workspace with remote branch head"
                  >
                    Force Pull
                  </Button>
                )}
              </div>
              {stagedDiffs.length === 0 && unstagedDiffs.length > 0 && (
                <Button
                  type="button"
                  size="xs"
                  variant="ghost"
                  className="h-6 w-full text-[11px] text-muted-foreground"
                  disabled={busy || !commitMessage.trim() || hasBlockedSecret || status.syncState === "denied"}
                  onClick={() => void handleCommitLocal(true)}
                >
                  Stage All ({unstagedDiffs.length}) & Commit Locally
                </Button>
              )}
            </div>

            <GitHubPendingCommitsSection pendingCommits={pendingCommits} />

            {hasDeletions && (
              <div className="flex items-center gap-2 pt-0.5">
                <Checkbox id="gh-confirm-del" checked={confirmDeletions} onCheckedChange={(v) => setConfirmDeletions(Boolean(v))} />
                <Label htmlFor="gh-confirm-del" className="text-[11px] text-destructive">
                  Confirm staged deletions
                </Label>
              </div>
            )}

            {needsNonEmptyConfirm && (
              <div className="flex items-center gap-2 pt-0.5">
                <Checkbox id="gh-confirm-nonempty" checked={allowNonEmptyRemote} onCheckedChange={(v) => setAllowNonEmptyRemote(Boolean(v))} />
                <Label htmlFor="gh-confirm-nonempty" className="text-[11px] text-amber-600 dark:text-amber-400">
                  Confirm overwrite remote
                </Label>
              </div>
            )}

            <GitHubFileChangesSection
              stagedDiffs={stagedDiffs} unstagedDiffs={unstagedDiffs}
              diverged={status.syncState === "diverged"}
              outgoingWarnings={outgoingWarnings} unchangedWarnings={unchangedWarnings}
              busy={busy} confirmSensitive={confirmSensitive}
              onConfirmSensitiveChange={setConfirmSensitive}
              onStageFile={(p) => void handleStage({ paths: [p] })}
              onUnstageFile={(p) => void handleUnstage({ paths: [p] })}
              onStageAll={() => void handleStage({ stageAll: true })}
              onUnstageAll={() => void handleUnstage({ stageAll: true })}
              onOpenFileDiff={onOpenFileDiff} onResolveConflict={onResolveConflict}
              onDiscardFile={onDiscardFile ? (p) => {
                setBusy(true); setActionError(null); setActionNotice(null);
                void Promise.resolve(onDiscardFile(p))
                  .then(() => setActionNotice(`Discarded local changes on ${p}.`))
                  .catch((err) => setActionError(err instanceof Error ? err.message : "Failed to discard file changes."))
                  .finally(() => setBusy(false));
              } : undefined}
            />

            <Suspense fallback={null}>
              <GitHubGraphSection
                projectId={projectId} currentBranch={binding.branch} branches={branches}
                refreshKey={`${binding.branch}:${status.remoteHeadSha ?? ""}:${pendingCommits.length}`}
              />
            </Suspense>
          </div>
        ) : null}
      </div>

      <Dialog open={grantsOpen} onOpenChange={setGrantsOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2 text-sm">
              <Shield className="size-4 text-primary" /> MCP Agent Write Grants
            </DialogTitle>
          </DialogHeader>
          <GitHubGrantsSection projectId={projectId} branch={binding?.branch ?? ""} localRevision={status.localRevision} />
        </DialogContent>
      </Dialog>
    </div>
  );
}
