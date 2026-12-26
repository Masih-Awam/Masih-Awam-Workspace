import { useCallback, useEffect, useState } from "react";
import {
  AlertTriangle, ArrowDownToLine, ArrowUpFromLine, ExternalLink,
  GitBranch, GitPullRequest, Link2, Plus, RefreshCw, Unlink,
} from "lucide-react";
import {
  commitPushGitHubApi,
  createGitHubPullRequestApi,
  createGitHubRepositoryApi,
  createProjectGitHubBranchApi,
  linkProjectGitHubApi,
  listGitHubInstallationsApi,
  listGitHubRepositoriesApi,
  listProjectGitHubBranchesApi,
  pullGitHubApi,
  switchProjectGitHubBranchApi,
  unlinkProjectGitHubApi,
} from "@/adapters/github-api";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from "@/components/ui/select";
import {
  buildGitHubOAuthStartUrl,
  requiresDestructiveConfirm,
  syncStateLabel,
  type GitHubBranch,
  type GitHubInstallation,
  type GitHubRepository,
} from "@/domain/github";
import { useGitHubStore } from "@/store/github-store";
import { GitHubDeviceConnectCard } from "./GitHubDeviceConnectCard";
import { GitHubGrantsSection } from "./GitHubGrantsSection";

interface Props {
  projectId: string;
  dirtyLocal: boolean;
  onSynced?: () => void;
}

export function GitHubSourceControlPanel({ projectId, dirtyLocal, onSynced }: Props) {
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

  const [branches, setBranches] = useState<GitHubBranch[]>([]);
  const [newBranchName, setNewBranchName] = useState("");
  const [showNewBranch, setShowNewBranch] = useState(false);

  const [showCreatePR, setShowCreatePR] = useState(false);
  const [prTitle, setPrTitle] = useState("");
  const [prBase, setPrBase] = useState("");
  const [createdPrUrl, setCreatedPrUrl] = useState<string | null>(null);
  const [deviceConnectOpen, setDeviceConnectOpen] = useState(false);

  const [installations, setInstallations] = useState<GitHubInstallation[]>([]);
  const [installationsLoaded, setInstallationsLoaded] = useState(false);
  const [selectedInst, setSelectedInst] = useState<string>("");
  const [repos, setRepos] = useState<GitHubRepository[]>([]);
  const [selectedRepo, setSelectedRepo] = useState<string>("");
  const [linkMode, setLinkMode] = useState<"existing" | "create">("existing");
  const [newRepoName, setNewRepoName] = useState("");
  const [newRepoDesc, setNewRepoDesc] = useState("");
  const [newRepoPublic, setNewRepoPublic] = useState(false);
  const [confirmPublicRepo, setConfirmPublicRepo] = useState(false);

  const refresh = useCallback(async () => {
    await loadProjectStatus(projectId);
  }, [loadProjectStatus, projectId]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const loadInstallations = useCallback(async () => {
    try {
      const list = await listGitHubInstallationsApi();
      setInstallations(list);
      setInstallationsLoaded(true);
      if (list.length > 0 && !selectedInst) {
        setSelectedInst(String(list[0].id));
      }
    } catch {
      setInstallations([]);
      setInstallationsLoaded(true);
    }
  }, [selectedInst]);

  useEffect(() => {
    if (!status?.connection.connected) return;
    if (status.linked) {
      void listProjectGitHubBranchesApi(projectId).then(setBranches).catch(() => setBranches([]));
      return;
    }
    void loadInstallations();
  }, [loadInstallations, projectId, status?.connection.connected, status?.linked]);

  useEffect(() => {
    if (!selectedInst || status?.linked) return;
    void listGitHubRepositoriesApi(Number(selectedInst))
      .then((list) => {
        setRepos(list);
        if (list.length > 0) setSelectedRepo(list[0].fullName);
      })
      .catch(() => setRepos([]));
  }, [selectedInst, status?.linked]);

  const handleConnect = () => {
    const returnTo = typeof window !== "undefined" ? window.location.pathname : `/projects/${projectId}`;
    window.location.assign(buildGitHubOAuthStartUrl(returnTo));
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

  const handleCreateRepo = async () => {
    if (!newRepoName.trim()) return;
    if (newRepoPublic && !confirmPublicRepo) {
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
        name: newRepoName.trim(),
        description: newRepoDesc.trim(),
        private: !newRepoPublic,
      });
      await refresh();
      setActionNotice(res.warning ?? `Created and linked ${res.repository.fullName}.`);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to create repository.");
    } finally {
      setBusy(false);
    }
  };

  const handleCommitPush = async () => {
    if (!status?.binding || !commitMessage.trim()) return;
    const hasDeletions = requiresDestructiveConfirm(status.diffs);
    const hasSensitive = Boolean(status.warnings && status.warnings.length > 0);
    const needsInitialNonEmptyConfirm = !status.binding.lastSyncedCommitSha && Boolean(status.remoteHeadSha);
    if (hasDeletions && !confirmDeletions) {
      setActionError("Confirm file deletions before committing and pushing.");
      return;
    }
    if (hasSensitive && !confirmSensitive) {
      setActionError("Review and confirm sensitive content warnings before committing and pushing.");
      return;
    }
    if (needsInitialNonEmptyConfirm && !allowNonEmptyRemote) {
      setActionError("Confirm exporting over a non-empty remote branch before committing and pushing.");
      return;
    }
    setBusy(true);
    setActionError(null);
    setActionNotice(null);
    try {
      const res = await commitPushGitHubApi(projectId, {
        message: commitMessage.trim(),
        expectedLocalRevision: status.localRevision,
        expectedRemoteHead: status.remoteHeadSha ?? "",
        expectEmptyRemote: !status.remoteHeadSha,
        confirmDeletions,
        confirmSensitive,
        allowNonEmptyRemote,
      });
      setCommitMessage("");
      setConfirmDeletions(false);
      setConfirmSensitive(false);
      setAllowNonEmptyRemote(false);
      await refresh();
      onSynced?.();
      setActionNotice(
        res.reconciled
          ? `Reconciled sync state with remote (${res.commitSha.slice(0, 7)}).`
          : `Committed and pushed (${res.commitSha.slice(0, 7)}).`,
      );
    } catch (err) {
      const msg = err instanceof Error ? err.message : "Commit & Push failed.";
      setActionError(msg);
      if (msg.toLowerCase().includes("protected")) {
        setShowNewBranch(true);
      }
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
      await switchProjectGitHubBranchApi(projectId, branch, dirtyLocal);
      await refresh();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to switch branch.");
    } finally {
      setBusy(false);
    }
  };

  const handleCreateBranch = async () => {
    if (!newBranchName.trim()) return;
    setBusy(true);
    setActionError(null);
    try {
      const br = await createProjectGitHubBranchApi(projectId, newBranchName.trim());
      setNewBranchName("");
      setShowNewBranch(false);
      await refresh();
      setActionNotice(`Created and switched to branch ${br.name}.`);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to create branch.");
    } finally {
      setBusy(false);
    }
  };

  const handleCreatePR = async () => {
    if (!prTitle.trim()) return;
    setBusy(true);
    setActionError(null);
    try {
      const pr = await createGitHubPullRequestApi(projectId, {
        title: prTitle.trim(),
        head: status?.binding?.branch,
        base: prBase || status?.binding?.defaultBranch,
      });
      setCreatedPrUrl(pr.htmlUrl);
      setShowCreatePR(false);
      setPrTitle("");
      setActionNotice(`Opened Pull Request #${pr.number}.`);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to open pull request.");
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
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Failed to unlink repository.");
    } finally {
      setBusy(false);
    }
  };

  if (loading && !status) {
    return (
      <div className="flex items-center gap-2 py-6 text-xs text-muted-foreground">
        <RefreshCw className="size-3.5 animate-spin" />
        <span>Loading GitHub source control...</span>
      </div>
    );
  }

  return (
    <div className="space-y-3 text-xs">
      {(loadError || actionError) && (
        <div role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-destructive">
          {actionError ?? loadError}
        </div>
      )}
      {actionNotice && (
        <div className="rounded-md border border-primary/30 bg-primary/10 px-3 py-2 text-foreground">
          {actionNotice}
          {createdPrUrl && (
            <a href={createdPrUrl} target="_blank" rel="noopener noreferrer" className="ml-2 underline">
              View PR
            </a>
          )}
        </div>
      )}
      {dirtyLocal && (
        <div className="flex items-center gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-amber-700 dark:text-amber-300">
          <AlertTriangle className="size-3.5 shrink-0" />
          <span>Unsaved editor changes detected. Save locally before pulling or switching branches.</span>
        </div>
      )}

      {!status?.connection.configured ? (
        <div className="space-y-2 rounded-lg border border-border bg-muted/20 p-3">
          <p className="text-muted-foreground">
            {status?.connection.setupUrl
              ? "Authorize the GitHub connector on Masih Awam Nexus to enable source control."
              : "The Masih Awam GitHub connector is currently unavailable."}
          </p>
          {status?.connection.setupUrl && (
            <Button type="button" size="xs" asChild>
              <a
                href={
                  typeof window !== "undefined"
                    ? `${status.connection.setupUrl}${status.connection.setupUrl.includes("?") ? "&" : "?"}return_to=${encodeURIComponent(window.location.href)}`
                    : status.connection.setupUrl
                }
              >
                Open Nexus Connector
              </a>
            </Button>
          )}
        </div>
      ) : !status.connection.connected ? (
        deviceConnectOpen ? (
          <GitHubDeviceConnectCard
            onConnected={() => {
              setDeviceConnectOpen(false);
              void loadProjectStatus(projectId);
            }}
            onCancel={() => setDeviceConnectOpen(false)}
          />
        ) : (
          <div className="space-y-2 rounded-lg border border-border bg-muted/20 p-3">
            <p className="text-muted-foreground">Connect your GitHub account to link, push, pull, or open PRs.</p>
            <Button
              type="button"
              size="xs"
              onClick={() => {
                if (status.connection.authMode === "device") {
                  setDeviceConnectOpen(true);
                  return;
                }
                handleConnect();
              }}
            >
              <GitBranch className="size-3.5" />
              Connect GitHub
            </Button>
          </div>
        )
      ) : !status.linked ? (
        installationsLoaded && installations.length === 0 ? (
          <div className="space-y-2.5 rounded-lg border border-border bg-muted/20 p-3">
            <p className="font-medium text-foreground">No GitHub repositories granted yet</p>
            <p className="text-muted-foreground">
              Select which repositories Masih Awam Workspace can access on GitHub, then click Refresh.
            </p>
            <div className="flex flex-wrap items-center gap-2">
              {status.connection.installUrl && (
                <Button type="button" size="xs" asChild>
                  <a href={status.connection.installUrl} target="_blank" rel="noopener noreferrer">
                    <ExternalLink className="size-3.5" />
                    Grant Repository Access
                  </a>
                </Button>
              )}
              <Button type="button" size="xs" variant="outline" onClick={() => void loadInstallations()}>
                <RefreshCw className="size-3.5" />
                Refresh
              </Button>
            </div>
          </div>
        ) : (
        <div className="space-y-3 rounded-lg border border-border bg-card p-3">
          <div className="flex items-center gap-2">
            <Button type="button" size="xs" variant={linkMode === "existing" ? "default" : "outline"} onClick={() => setLinkMode("existing")}>
              <Link2 className="size-3.5" /> Connect Existing
            </Button>
            <Button type="button" size="xs" variant={linkMode === "create" ? "default" : "outline"} onClick={() => setLinkMode("create")}>
              <Plus className="size-3.5" /> Create Repository
            </Button>
          </div>

          <div className="space-y-1.5">
            <Label className="text-[11px]">GitHub Account / Organization</Label>
            <Select value={selectedInst} onValueChange={setSelectedInst}>
              <SelectTrigger className="h-8 text-xs"><SelectValue placeholder="Select account" /></SelectTrigger>
              <SelectContent>
                {installations.map((i) => (
                  <SelectItem key={i.id} value={String(i.id)}>{i.account} ({i.accountType})</SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          {linkMode === "existing" ? (
            <div className="space-y-2">
              <Label className="text-[11px]">Repository</Label>
              <Select value={selectedRepo} onValueChange={setSelectedRepo}>
                <SelectTrigger className="h-8 text-xs"><SelectValue placeholder="Select repository" /></SelectTrigger>
                <SelectContent>
                  {repos.map((r) => (
                    <SelectItem key={r.id} value={r.fullName}>{r.fullName} {r.private ? "(Private)" : "(Public)"}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Button type="button" size="xs" disabled={busy || !selectedRepo} onClick={() => void handleLinkExisting()}>
                Link Repository
              </Button>
            </div>
          ) : (
            <div className="space-y-2">
              <Input placeholder="repository-name" value={newRepoName} onChange={(e) => setNewRepoName(e.target.value)} className="h-8 text-xs" />
              <Input placeholder="Description (optional)" value={newRepoDesc} onChange={(e) => setNewRepoDesc(e.target.value)} className="h-8 text-xs" />
              <label className="flex items-center gap-2 text-[11px]">
                <Checkbox checked={newRepoPublic} onCheckedChange={(v) => { setNewRepoPublic(Boolean(v)); setConfirmPublicRepo(false); }} />
                Make repository public (defaults to private)
              </label>
              {newRepoPublic && (
                <label className="flex items-center gap-2 text-[11px] text-amber-700 dark:text-amber-300">
                  <Checkbox checked={confirmPublicRepo} onCheckedChange={(v) => setConfirmPublicRepo(Boolean(v))} />
                  Confirm this repository will be publicly visible on GitHub
                </label>
              )}
              <Button type="button" size="xs" disabled={busy || !newRepoName.trim()} onClick={() => void handleCreateRepo()}>
                Create &amp; Link Repository
              </Button>
            </div>
          )}
        </div>
        )
      ) : (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border bg-muted/20 px-3 py-2">
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span className="truncate font-mono font-semibold text-foreground">{status.binding?.fullName}</span>
                <Badge variant="secondary" className="text-[10px]">{syncStateLabel(status.syncState)}</Badge>
              </div>
              <p className="text-[11px] text-muted-foreground">
                Local rev v{status.localRevision} · Remote {status.remoteHeadSha ? status.remoteHeadSha.slice(0, 7) : "empty"}
              </p>
            </div>
            <div className="flex items-center gap-1.5">
              <Button type="button" size="xs" variant="ghost" disabled={loading || busy} onClick={() => void refresh()}>
                <RefreshCw className={`size-3.5 ${loading ? "animate-spin" : ""}`} />
              </Button>
              <Button type="button" size="xs" variant="ghost" asChild>
                <a href={`https://github.com/${status.binding?.fullName}`} target="_blank" rel="noopener noreferrer">
                  <ExternalLink className="size-3.5" />
                </a>
              </Button>
              <Button type="button" size="xs" variant="ghost" disabled={busy} onClick={() => void handleUnlink()}>
                <Unlink className="size-3.5" />
              </Button>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Select value={status.binding?.branch} onValueChange={(b) => void handleSwitchBranch(b)} disabled={busy}>
              <SelectTrigger className="h-8 w-48 text-xs"><SelectValue /></SelectTrigger>
              <SelectContent>
                {(branches.length > 0 ? branches : [{ name: status.binding?.branch ?? "main", commitSha: "", protected: false }]).map((b) => (
                  <SelectItem key={b.name} value={b.name}>{b.name}{b.protected ? " (protected)" : ""}</SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Button type="button" size="xs" variant="outline" onClick={() => setShowNewBranch((v) => !v)}>
              <GitBranch className="size-3.5" /> New Branch
            </Button>
            <Button type="button" size="xs" variant="outline" onClick={() => setShowCreatePR((v) => !v)}>
              <GitPullRequest className="size-3.5" /> Create PR
            </Button>
          </div>

          {showNewBranch && (
            <div className="flex items-center gap-2">
              <Input placeholder="feat/my-branch" value={newBranchName} onChange={(e) => setNewBranchName(e.target.value)} className="h-8 text-xs" />
              <Button type="button" size="xs" disabled={busy || !newBranchName.trim()} onClick={() => void handleCreateBranch()}>Create</Button>
            </div>
          )}

          {showCreatePR && (
            <div className="space-y-2 rounded-md border border-border bg-muted/20 p-2.5">
              <Input placeholder="Pull request title" value={prTitle} onChange={(e) => setPrTitle(e.target.value)} className="h-8 text-xs" />
              <Input placeholder={`Base branch (default: ${status.binding?.defaultBranch})`} value={prBase} onChange={(e) => setPrBase(e.target.value)} className="h-8 text-xs" />
              <Button type="button" size="xs" disabled={busy || !prTitle.trim()} onClick={() => void handleCreatePR()}>Open Pull Request</Button>
            </div>
          )}

          <div className="max-h-40 overflow-y-auto rounded-md border border-border bg-background/60 p-2">
            {!status.diffs || status.diffs.length === 0 ? (
              <p className="text-[11px] text-muted-foreground">No file differences detected.</p>
            ) : (
              <ul className="space-y-1 font-mono text-[11px]">
                {status.diffs.map((d) => (
                  <li key={d.path} className="flex items-center justify-between gap-2">
                    <span className="truncate">{d.path}</span>
                    <Badge variant="outline" className="text-[10px]">{d.status}</Badge>
                  </li>
                ))}
              </ul>
            )}
          </div>

          {requiresDestructiveConfirm(status.diffs) && (
            <label className="flex items-center gap-2 text-[11px] text-amber-700 dark:text-amber-300">
              <Checkbox checked={confirmDeletions} onCheckedChange={(v) => setConfirmDeletions(Boolean(v))} />
              Confirm pushing file deletions to GitHub
            </label>
          )}
          {Boolean(status.warnings && status.warnings.length > 0) && (
            <label className="flex items-center gap-2 text-[11px] text-amber-700 dark:text-amber-300">
              <Checkbox checked={confirmSensitive} onCheckedChange={(v) => setConfirmSensitive(Boolean(v))} />
              I reviewed the {status.warnings?.length} sensitive content warning(s) and confirm export
            </label>
          )}
          {!status.binding?.lastSyncedCommitSha && Boolean(status.remoteHeadSha) && (
            <label className="flex items-center gap-2 text-[11px] text-amber-700 dark:text-amber-300">
              <Checkbox checked={allowNonEmptyRemote} onCheckedChange={(v) => setAllowNonEmptyRemote(Boolean(v))} />
              Confirm initial push to non-empty remote branch ({status.remoteHeadSha?.slice(0, 7)})
            </label>
          )}

          <div className="space-y-2">
            <Input
              placeholder="Commit message (e.g. feat: update project)"
              value={commitMessage}
              onChange={(e) => setCommitMessage(e.target.value)}
              className="h-8 text-xs"
            />
            <div className="flex flex-wrap items-center gap-2">
              <Button type="button" size="xs" disabled={busy || !commitMessage.trim()} onClick={() => void handleCommitPush()}>
                <ArrowUpFromLine className="size-3.5" /> Commit &amp; Push
              </Button>
              <Button type="button" size="xs" variant="outline" disabled={busy || dirtyLocal} onClick={() => void handlePull()}>
                <ArrowDownToLine className="size-3.5" /> Pull
              </Button>
              {status.syncState === "diverged" && (
                <Button type="button" size="xs" variant="destructive" disabled={busy || dirtyLocal} onClick={() => void handlePull("overwrite_local")}>
                  Overwrite Local with Remote
                </Button>
              )}
            </div>
          </div>

          <GitHubGrantsSection
            projectId={projectId}
            branch={status.binding?.branch ?? "main"}
            localRevision={status.localRevision}
            remoteHeadSha={status.remoteHeadSha}
          />
          <p className="text-[11px] text-muted-foreground">{status.publishPolicyNote}</p>
        </div>
      )}
    </div>
  );
}
