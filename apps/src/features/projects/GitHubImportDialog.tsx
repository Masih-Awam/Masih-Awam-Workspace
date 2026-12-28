import { useCallback, useEffect, useRef, useState } from "react";
import { ExternalLink, GitBranch, RefreshCw } from "lucide-react";
import {
  detectGitHubRepoModeApi,
  importGitHubRepositoryApi,
  listGitHubInstallationsApi,
  listGitHubRepoBranchesApi,
  listGitHubRepositoriesApi,
} from "@/adapters/github-api";
import { InlineStatusSkeleton, PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from "@/components/ui/select";
import {
  type GitHubBranch,
  type GitHubInstallation,
  type GitHubRepository,
} from "@/domain/github";
import { isDesktopMode } from "@/adapters/desktop-api";
import { GitHubDesktopAuthCard } from "@/components/GitHubDesktopAuthCard";
import { useGitHubStore } from "@/store/github-store";
import { GitHubDeviceConnectCard } from "@/components/GitHubDeviceConnectCard";
import { GitHubRepoCombobox } from "@/components/GitHubRepoCombobox";

interface Props {
  open: boolean;
  onClose: () => void;
  onImported: (projectId: string, authoringMode: "highcode" | "lowcode") => void;
}

export function GitHubImportDialog({ open, onClose, onImported }: Props) {
  const connection = useGitHubStore((s) => s.connection);
  const connectionLoading = useGitHubStore((s) => s.connectionLoading);
  const connectionError = useGitHubStore((s) => s.connectionError);
  const loadConnection = useGitHubStore((s) => s.loadConnection);

  const [installations, setInstallations] = useState<GitHubInstallation[]>([]);
  const [installationsLoading, setInstallationsLoading] = useState(false);
  const [installationsLoaded, setInstallationsLoaded] = useState(false);
  const [installationsError, setInstallationsError] = useState<string | null>(null);
  const [selectedInst, setSelectedInst] = useState("");
  const [repos, setRepos] = useState<GitHubRepository[]>([]);
  const [reposLoading, setReposLoading] = useState(false);
  const [reposError, setReposError] = useState<string | null>(null);
  const [selectedRepo, setSelectedRepo] = useState("");
  const [branches, setBranches] = useState<GitHubBranch[]>([]);
  const [branchesLoading, setBranchesLoading] = useState(false);
  const [branchesError, setBranchesError] = useState<string | null>(null);
  const [branch, setBranch] = useState("");
  const [resolvedBranchKey, setResolvedBranchKey] = useState<string | null>(null);
  const [authoringMode, setAuthoringMode] = useState<"highcode" | "lowcode" | null>(null);
  const [modeDetecting, setModeDetecting] = useState(false);
  const [modeError, setModeError] = useState<string | null>(null);
  const [resolvedModeKey, setResolvedModeKey] = useState<string | null>(null);
  const [projectName, setProjectName] = useState("");
  const [deviceConnectOpen, setDeviceConnectOpen] = useState(false);
  const [desktopAuthOpen, setDesktopAuthOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const instGenRef = useRef(0);
  const instAbortRef = useRef<AbortController | null>(null);
  const repoGenRef = useRef(0);
  const repoAbortRef = useRef<AbortController | null>(null);
  const branchGenRef = useRef(0);
  const branchAbortRef = useRef<AbortController | null>(null);
  const modeGenRef = useRef(0);
  const modeAbortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    if (!open) {
      instGenRef.current++;
      instAbortRef.current?.abort();
      repoGenRef.current++;
      repoAbortRef.current?.abort();
      branchGenRef.current++;
      branchAbortRef.current?.abort();
      modeGenRef.current++;
      modeAbortRef.current?.abort();
      return;
    }
    void loadConnection();
  }, [open, loadConnection]);

  const loadInstallations = useCallback(async () => {
    const gen = ++instGenRef.current;
    instAbortRef.current?.abort();
    const ac = new AbortController();
    instAbortRef.current = ac;
    setInstallationsLoading(true);
    setInstallationsError(null);
    setError(null);
    try {
      const list = await listGitHubInstallationsApi(ac.signal);
      if (ac.signal.aborted || gen !== instGenRef.current) return;
      setInstallations(list);
      setInstallationsLoaded(true);
      setSelectedInst((prev) => {
        if (prev && list.some((i) => String(i.id) === prev)) return prev;
        return list.length > 0 ? String(list[0].id) : "";
      });
    } catch (err) {
      if (ac.signal.aborted || gen !== instGenRef.current) return;
      setInstallationsError(err instanceof Error ? err.message : "Failed to load installations.");
    } finally {
      if (!ac.signal.aborted && gen === instGenRef.current) {
        setInstallationsLoading(false);
      }
    }
  }, []);

  const cancelInst = useCallback(() => {
    instGenRef.current++;
    instAbortRef.current?.abort();
    instAbortRef.current = null;
  }, []);

  useEffect(() => {
    if (!open || !connection?.connected) return;
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadInstallations();
    });
    return () => {
      cancelled = true;
      cancelInst();
    };
  }, [open, connection?.connected, loadInstallations, cancelInst]);

  const loadRepos = useCallback(async (instId: string) => {
    if (!instId) return;
    const gen = ++repoGenRef.current;
    repoAbortRef.current?.abort();
    const ac = new AbortController();
    repoAbortRef.current = ac;
    setReposLoading(true);
    setReposError(null);
    setRepos([]);
    setSelectedRepo("");
    setBranches([]);
    setBranchesError(null);
    setBranch("");
    setResolvedBranchKey(null);
    setAuthoringMode(null);
    setModeError(null);
    setResolvedModeKey(null);
    try {
      const list = await listGitHubRepositoriesApi(Number(instId), "", ac.signal);
      if (ac.signal.aborted || gen !== repoGenRef.current) return;
      setRepos(list);
      if (list.length > 0) {
        setSelectedRepo(list[0].fullName);
        setBranch(list[0].defaultBranch);
      }
    } catch (err) {
      if (ac.signal.aborted || gen !== repoGenRef.current) return;
      setReposError(err instanceof Error ? err.message : "Failed to load repositories.");
    } finally {
      if (!ac.signal.aborted && gen === repoGenRef.current) {
        setReposLoading(false);
      }
    }
  }, []);

  const cancelRepos = useCallback(() => {
    repoGenRef.current++;
    repoAbortRef.current?.abort();
    repoAbortRef.current = null;
  }, []);

  useEffect(() => {
    if (!open || !selectedInst) return;
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadRepos(selectedInst);
    });
    return () => {
      cancelled = true;
      cancelRepos();
    };
  }, [open, selectedInst, loadRepos, cancelRepos]);

  const loadBranches = useCallback(async (instId: string, repo: GitHubRepository) => {
    const gen = ++branchGenRef.current;
    branchAbortRef.current?.abort();
    const ac = new AbortController();
    branchAbortRef.current = ac;
    setBranchesLoading(true);
    setBranchesError(null);
    setResolvedBranchKey(null);
    try {
      const list = await listGitHubRepoBranchesApi(repo.owner, repo.name, ac.signal);
      if (ac.signal.aborted || gen !== branchGenRef.current) return;
      setBranches(list);
      setBranch((prev) => {
        if (prev && list.some((b) => b.name === prev)) return prev;
        if (list.some((b) => b.name === repo.defaultBranch)) return repo.defaultBranch;
        return list[0]?.name || repo.defaultBranch;
      });
      setResolvedBranchKey(`${instId}:${repo.fullName}`);
    } catch (err) {
      if (ac.signal.aborted || gen !== branchGenRef.current) return;
      setBranches([]);
      setResolvedBranchKey(null);
      setBranchesError(err instanceof Error ? err.message : "Failed to load branches.");
    } finally {
      if (!ac.signal.aborted && gen === branchGenRef.current) {
        setBranchesLoading(false);
      }
    }
  }, []);

  const cancelBranches = useCallback(() => {
    branchGenRef.current++;
    branchAbortRef.current?.abort();
    branchAbortRef.current = null;
  }, []);

  useEffect(() => {
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (cancelled) return;
      if (!open || !selectedInst || !selectedRepo) {
        setBranches([]);
        setBranchesError(null);
        setResolvedBranchKey(null);
        return;
      }
      const repo = repos.find((r) => r.fullName === selectedRepo);
      if (!repo) return;
      void loadBranches(selectedInst, repo);
    });
    return () => {
      cancelled = true;
      cancelBranches();
    };
  }, [open, selectedInst, selectedRepo, repos, loadBranches, cancelBranches]);

  const detectMode = useCallback(async (instId: string, repo: GitHubRepository, targetBranch: string) => {
    const gen = ++modeGenRef.current;
    modeAbortRef.current?.abort();
    const ac = new AbortController();
    modeAbortRef.current = ac;
    const modeKey = `${instId}:${repo.fullName}:${targetBranch}`;
    setModeDetecting(true);
    setModeError(null);
    setAuthoringMode(null);
    setResolvedModeKey(null);
    try {
      const detected = await detectGitHubRepoModeApi(repo.owner, repo.name, targetBranch, ac.signal);
      if (ac.signal.aborted || gen !== modeGenRef.current) return;
      setAuthoringMode(detected);
      setResolvedModeKey(modeKey);
    } catch (err) {
      if (ac.signal.aborted || gen !== modeGenRef.current) return;
      setAuthoringMode(null);
      setResolvedModeKey(null);
      setModeError(err instanceof Error ? err.message : "Failed to detect authoring mode.");
    } finally {
      if (!ac.signal.aborted && gen === modeGenRef.current) setModeDetecting(false);
    }
  }, []);

  const cancelMode = useCallback(() => {
    modeGenRef.current++;
    modeAbortRef.current?.abort();
    modeAbortRef.current = null;
  }, []);

  useEffect(() => {
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (cancelled) return;
      if (!open || !selectedInst || !selectedRepo) {
        setAuthoringMode(null);
        setModeError(null);
        setResolvedModeKey(null);
        return;
      }
      const repo = repos.find((r) => r.fullName === selectedRepo);
      if (!repo) return;
      const targetBranch = branch || repo.defaultBranch;
      void detectMode(selectedInst, repo, targetBranch);
    });
    return () => {
      cancelled = true;
      cancelMode();
    };
  }, [open, selectedInst, selectedRepo, branch, repos, detectMode, cancelMode]);

  const activeRepo = repos.find((r) => r.fullName === selectedRepo);
  const currentBranchKey = selectedInst && selectedRepo ? `${selectedInst}:${selectedRepo}` : null;
  const effectiveBranch = branch.trim() || activeRepo?.defaultBranch || "";
  const currentModeKey =
    selectedInst && selectedRepo && effectiveBranch ? `${selectedInst}:${selectedRepo}:${effectiveBranch}` : null;

  const canImport =
    !busy &&
    Boolean(selectedInst && activeRepo && effectiveBranch && authoringMode) &&
    !reposLoading &&
    !branchesLoading &&
    !modeDetecting &&
    !reposError &&
    !branchesError &&
    !modeError &&
    resolvedBranchKey === currentBranchKey &&
    resolvedModeKey === currentModeKey;

  const handleImport = async () => {
    if (!canImport || !activeRepo || !authoringMode) return;
    setBusy(true);
    setError(null);
    try {
      const res = await importGitHubRepositoryApi({
        installationId: Number(selectedInst),
        owner: activeRepo.owner,
        repo: activeRepo.name,
        branch: effectiveBranch,
        authoringMode,
        projectName: projectName.trim() || undefined,
      });
      onImported(res.project.id, authoringMode);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Import failed.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(isOpen) => { if (!isOpen) onClose(); }}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2 text-base">
            <GitBranch className="size-4 text-primary" />
            Import from GitHub
          </DialogTitle>
          <DialogDescription>
            Create a Workspace project from an authorized GitHub repository at its current branch commit.
          </DialogDescription>
        </DialogHeader>

        {error && (
          <div role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
            {error}
          </div>
        )}

        {connectionLoading && !connection ? (
          <PanelListSkeleton rows={3} label="Checking GitHub connection..." />
        ) : connectionError && !connection ? (
          <div role="alert" className="space-y-2 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive">
            <p>{connectionError}</p>
            <Button type="button" size="xs" variant="outline" onClick={() => void loadConnection(true)}>
              Retry
            </Button>
          </div>
        ) : !connection?.configured ? (
          <div className="space-y-3 py-2">
            <p className="text-xs text-muted-foreground">
              {connection?.setupUrl
                ? "Authorize the GitHub connector on Masih Awam Nexus to import repositories."
                : "The Masih Awam GitHub connector is currently unavailable."}
            </p>
            {connection?.setupUrl && (
              <Button type="button" size="sm" asChild>
                <a
                  href={
                    typeof window !== "undefined"
                      ? `${connection.setupUrl}${connection.setupUrl.includes("?") ? "&" : "?"}return_to=${encodeURIComponent(window.location.href)}`
                      : connection.setupUrl
                  }
                >
                  Open Nexus Connector
                </a>
              </Button>
            )}
          </div>
        ) : desktopAuthOpen ? (
          <GitHubDesktopAuthCard
            returnTo="/projects"
            onConnected={() => {
              setDesktopAuthOpen(false);
              void loadConnection(true);
            }}
            onCancel={() => setDesktopAuthOpen(false)}
          />
        ) : !connection.connected ? (
          deviceConnectOpen ? (
            <GitHubDeviceConnectCard
              onConnected={() => {
                setDeviceConnectOpen(false);
                void loadConnection(true);
              }}
              onCancel={() => setDeviceConnectOpen(false)}
            />
          ) : (
            <div className="space-y-3 py-2">
              <p className="text-xs text-muted-foreground">Connect your GitHub account first to browse and import repositories.</p>
              <Button
                type="button"
                size="sm"
                onClick={() => {
                  if (connection.authMode === "device") {
                    setDeviceConnectOpen(true);
                    return;
                  }
                  if (isDesktopMode()) {
                    setDesktopAuthOpen(true);
                    return;
                  }
                  window.location.assign("/api/v1/github/oauth/start?return_to=%2Fprojects");
                }}
              >
                <GitBranch className="size-3.5" /> Connect GitHub
              </Button>
            </div>
          )
        ) : installationsLoading && !installationsLoaded ? (
          <PanelListSkeleton rows={3} label="Loading GitHub installations..." />
        ) : installationsError && !installationsLoaded ? (
          <div role="alert" className="space-y-2 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive">
            <p>{installationsError}</p>
            <Button type="button" size="xs" variant="outline" onClick={() => void loadInstallations()}>
              Retry
            </Button>
          </div>
        ) : installationsLoaded && installations.length === 0 ? (
          <div className="space-y-3 rounded-lg border border-border bg-muted/20 p-4 text-xs">
            <p className="font-medium text-foreground">No GitHub repositories granted yet</p>
            <p className="leading-relaxed text-muted-foreground">
              Select which repositories Masih Awam Workspace can access on GitHub, then click Refresh.
            </p>
            <div className="flex flex-wrap items-center gap-2">
              {connection.installUrl && (
                <Button type="button" size="sm" asChild>
                  <a href={connection.installUrl} target="_blank" rel="noopener noreferrer">
                    <ExternalLink className="size-3.5" />
                    Grant Repository Access
                  </a>
                </Button>
              )}
              <Button type="button" size="sm" variant="outline" onClick={() => void loadInstallations()}>
                <RefreshCw className="size-3.5" />
                Refresh
              </Button>
            </div>
          </div>
        ) : (
          <div className="space-y-3 text-xs">
            <div className="space-y-1">
              <Label className="text-[11px]">Installation / Account</Label>
              <Select value={selectedInst} onValueChange={setSelectedInst}>
                <SelectTrigger className="h-8 w-full text-xs"><SelectValue placeholder="Select installation" /></SelectTrigger>
                <SelectContent>
                  {installations.map((i) => (
                    <SelectItem key={i.id} value={String(i.id)}>{i.account} ({i.accountType})</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className="space-y-1">
              <Label className="text-[11px]">Repository</Label>
              {reposError ? (
                <div role="alert" className="flex items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-2.5 py-1.5 text-[11px] text-destructive">
                  <span className="truncate">{reposError}</span>
                  <Button type="button" size="xs" variant="outline" onClick={() => void loadRepos(selectedInst)}>
                    Retry
                  </Button>
                </div>
              ) : (
                <GitHubRepoCombobox
                  repos={repos}
                  value={selectedRepo}
                  loading={reposLoading}
                  onChange={(v) => {
                    setSelectedRepo(v);
                    setBranches([]);
                    setBranchesError(null);
                    setResolvedBranchKey(null);
                    setAuthoringMode(null);
                    setModeError(null);
                    setResolvedModeKey(null);
                    const found = repos.find((r) => r.fullName === v);
                    setBranch(found ? found.defaultBranch : "");
                  }}
                />
              )}
            </div>

            <div className="grid grid-cols-2 gap-2">
              <div className="space-y-1">
                <Label className="text-[11px]">Branch</Label>
                {branchesError ? (
                  <div role="alert" className="flex items-center justify-between gap-1.5 rounded-md border border-destructive/30 bg-destructive/10 px-2 py-1 text-[11px] text-destructive">
                    <span className="truncate">{branchesError}</span>
                    <Button
                      type="button"
                      size="xs"
                      variant="outline"
                      onClick={() => {
                        const found = repos.find((r) => r.fullName === selectedRepo);
                        if (found && selectedInst) void loadBranches(selectedInst, found);
                      }}
                    >
                      Retry
                    </Button>
                  </div>
                ) : (
                  <Select
                    value={branch}
                    disabled={branchesLoading || branches.length === 0}
                    onValueChange={setBranch}
                  >
                    <SelectTrigger className="h-8 w-full text-xs">
                      <SelectValue placeholder={branchesLoading ? "Loading branches..." : branch || "Select branch"} />
                    </SelectTrigger>
                    <SelectContent>
                      {branches.map((b) => (
                        <SelectItem key={b.name} value={b.name}>
                          {b.name}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              </div>
              <div className="space-y-1">
                <Label className="text-[11px]">Authoring Mode</Label>
                {modeDetecting ? (
                  <InlineStatusSkeleton label="Detecting mode..." />
                ) : modeError ? (
                  <div role="alert" className="space-y-1.5 rounded-md border border-destructive/30 bg-destructive/10 p-2 text-[11px] text-destructive">
                    <div className="flex items-center justify-between gap-1.5">
                      <span className="truncate">{modeError}</span>
                      <Button
                        type="button"
                        size="xs"
                        variant="outline"
                        onClick={() => {
                          if (activeRepo && selectedInst && effectiveBranch) {
                            void detectMode(selectedInst, activeRepo, effectiveBranch);
                          }
                        }}
                      >
                        Retry
                      </Button>
                    </div>
                    <div className="flex items-center gap-1">
                      <Button
                        type="button"
                        size="xs"
                        variant="outline"
                        onClick={() => {
                          setAuthoringMode("highcode");
                          setModeError(null);
                          setResolvedModeKey(currentModeKey);
                        }}
                      >
                        Use High-Code
                      </Button>
                      <Button
                        type="button"
                        size="xs"
                        variant="outline"
                        onClick={() => {
                          setAuthoringMode("lowcode");
                          setModeError(null);
                          setResolvedModeKey(currentModeKey);
                        }}
                      >
                        Use Low-Code
                      </Button>
                    </div>
                  </div>
                ) : (
                  <div className="flex h-8 items-center justify-between rounded-md border border-border bg-muted/30 px-2.5">
                    <span className="text-xs text-foreground">
                      {authoringMode === "lowcode"
                        ? "Low-Code (Bundle)"
                        : authoringMode === "highcode"
                          ? "High-Code (Source)"
                          : "Pending"}
                    </span>
                    <Badge variant="outline" className="text-[10px] font-normal">
                      {authoringMode ? "Auto" : "Wait"}
                    </Badge>
                  </div>
                )}
              </div>
            </div>

            <div className="space-y-1">
              <Label className="text-[11px]">Workspace Project Name (Optional)</Label>
              <Input value={projectName} onChange={(e) => setProjectName(e.target.value)} placeholder="Defaults to repository name" className="h-8 text-xs" />
            </div>
          </div>
        )}

        <DialogFooter>
          <Button type="button" variant="outline" size="sm" onClick={onClose}>Cancel</Button>
          {connection?.connected && (
            <Button type="button" size="sm" disabled={!canImport} onClick={() => void handleImport()}>
              {busy && <RefreshCw className="size-3.5 animate-spin" />}
              Import Repository
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
