import { useCallback, useEffect, useState } from "react";
import { ExternalLink, GitBranch, RefreshCw } from "lucide-react";
import {
  detectGitHubRepoModeApi,
  importGitHubRepositoryApi,
  listGitHubInstallationsApi,
  listGitHubRepoBranchesApi,
  listGitHubRepositoriesApi,
} from "@/adapters/github-api";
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
  buildGitHubOAuthStartUrl,
  type GitHubBranch,
  type GitHubInstallation,
  type GitHubRepository,
} from "@/domain/github";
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
  const loadConnection = useGitHubStore((s) => s.loadConnection);

  const [installations, setInstallations] = useState<GitHubInstallation[]>([]);
  const [installationsLoaded, setInstallationsLoaded] = useState(false);
  const [selectedInst, setSelectedInst] = useState("");
  const [repos, setRepos] = useState<GitHubRepository[]>([]);
  const [reposLoading, setReposLoading] = useState(false);
  const [selectedRepo, setSelectedRepo] = useState("");
  const [branches, setBranches] = useState<GitHubBranch[]>([]);
  const [branchesLoading, setBranchesLoading] = useState(false);
  const [branch, setBranch] = useState("");
  const [authoringMode, setAuthoringMode] = useState<"highcode" | "lowcode">("highcode");
  const [modeDetecting, setModeDetecting] = useState(false);
  const [projectName, setProjectName] = useState("");
  const [deviceConnectOpen, setDeviceConnectOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    void loadConnection();
  }, [open, loadConnection]);

  const loadInstallations = useCallback(async () => {
    setError(null);
    try {
      const list = await listGitHubInstallationsApi();
      setInstallations(list);
      setInstallationsLoaded(true);
      if (list.length > 0 && !selectedInst) setSelectedInst(String(list[0].id));
    } catch (err) {
      setInstallationsLoaded(true);
      setError(err instanceof Error ? err.message : "Failed to load installations.");
    }
  }, [selectedInst]);

  useEffect(() => {
    if (!open || !connection?.connected) return;
    void loadInstallations();
  }, [open, connection?.connected, loadInstallations]);

  useEffect(() => {
    if (!open || !selectedInst) return;
    setReposLoading(true);
    void listGitHubRepositoriesApi(Number(selectedInst), "")
      .then((list) => {
        setRepos(list);
        if (list.length > 0) {
          setSelectedRepo((prev) => {
            if (prev && list.some((r) => r.fullName === prev)) return prev;
            setBranch(list[0].defaultBranch);
            return list[0].fullName;
          });
        }
      })
      .catch((err) => setError(err instanceof Error ? err.message : "Failed to load repositories."))
      .finally(() => setReposLoading(false));
  }, [open, selectedInst]);

  useEffect(() => {
    if (!open || !selectedRepo) {
      setBranches([]);
      return;
    }
    const repo = repos.find((r) => r.fullName === selectedRepo);
    if (!repo) return;
    let active = true;
    setBranchesLoading(true);
    void listGitHubRepoBranchesApi(repo.owner, repo.name)
      .then((list) => {
        if (!active) return;
        setBranches(list);
        setBranch((prev) => {
          if (prev && list.some((b) => b.name === prev)) return prev;
          if (list.some((b) => b.name === repo.defaultBranch)) return repo.defaultBranch;
          return list[0]?.name || repo.defaultBranch;
        });
      })
      .catch(() => {
        if (!active) return;
        setBranches([]);
      })
      .finally(() => {
        if (active) setBranchesLoading(false);
      });
    return () => {
      active = false;
    };
  }, [open, selectedRepo, repos]);

  useEffect(() => {
    if (!open || !selectedRepo) return;
    const repo = repos.find((r) => r.fullName === selectedRepo);
    if (!repo) return;
    let active = true;
    setModeDetecting(true);
    void detectGitHubRepoModeApi(repo.owner, repo.name, branch || repo.defaultBranch)
      .then((detected) => {
        if (active) setAuthoringMode(detected);
      })
      .catch(() => {
        if (active) setAuthoringMode("highcode");
      })
      .finally(() => {
        if (active) setModeDetecting(false);
      });
    return () => {
      active = false;
    };
  }, [open, selectedRepo, branch, repos]);

  const handleImport = async () => {
    const repo = repos.find((r) => r.fullName === selectedRepo);
    if (!repo) return;
    setBusy(true);
    setError(null);
    try {
      const res = await importGitHubRepositoryApi({
        installationId: Number(selectedInst),
        owner: repo.owner,
        repo: repo.name,
        branch: branch.trim() || repo.defaultBranch,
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

        {!connection?.configured ? (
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
        ) : !connection.connected ? (
          deviceConnectOpen ? (
            <GitHubDeviceConnectCard
              onConnected={() => {
                setDeviceConnectOpen(false);
                void loadConnection();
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
                  window.location.assign(buildGitHubOAuthStartUrl("/projects"));
                }}
              >
                <GitBranch className="size-3.5" /> Connect GitHub
              </Button>
            </div>
          )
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
              <GitHubRepoCombobox
                repos={repos}
                value={selectedRepo}
                loading={reposLoading}
                onChange={(v) => {
                  setSelectedRepo(v);
                  const found = repos.find((r) => r.fullName === v);
                  if (found) setBranch(found.defaultBranch);
                }}
              />
            </div>

            <div className="grid grid-cols-2 gap-2">
              <div className="space-y-1">
                <Label className="text-[11px]">Branch</Label>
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
              </div>
              <div className="space-y-1">
                <Label className="text-[11px]">Authoring Mode</Label>
                <div className="flex h-8 items-center justify-between rounded-md border border-border bg-muted/30 px-2.5">
                  <span className="text-xs text-foreground">
                    {modeDetecting ? "Detecting..." : authoringMode === "lowcode" ? "Low-Code (Bundle)" : "High-Code (Source)"}
                  </span>
                  <Badge variant="outline" className="text-[10px] font-normal">
                    {modeDetecting ? "..." : "Auto"}
                  </Badge>
                </div>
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
            <Button type="button" size="sm" disabled={busy || !selectedRepo} onClick={() => void handleImport()}>
              {busy && <RefreshCw className="size-3.5 animate-spin" />}
              Import Repository
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
