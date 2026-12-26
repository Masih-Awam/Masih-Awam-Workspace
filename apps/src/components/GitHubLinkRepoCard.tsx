import { useState } from "react";
import { ExternalLink, Link2 } from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import type { GitHubInstallation, GitHubRepository } from "@/domain/github";
import { GitHubRepoCombobox } from "./GitHubRepoCombobox";

interface Props {
  installUrl?: string;
  installations: GitHubInstallation[];
  installationsLoaded: boolean;
  installationsError?: string | null;
  onRetryInstallations?: () => void;
  selectedInst: string;
  onSelectInst: (id: string) => void;
  repos: GitHubRepository[];
  selectedRepo: string;
  onSelectRepo: (fullName: string) => void;
  reposLoading?: boolean;
  reposError?: string | null;
  onRetryRepos?: () => void;
  busy: boolean;
  onLinkExisting: () => Promise<void>;
  onCreateRepo: (input: { name: string; description: string; isPublic: boolean; confirmPublic: boolean }) => Promise<void>;
}

export function GitHubLinkRepoCard({
  installUrl,
  installations,
  installationsLoaded,
  installationsError,
  onRetryInstallations,
  selectedInst,
  onSelectInst,
  repos,
  selectedRepo,
  onSelectRepo,
  reposLoading = false,
  reposError,
  onRetryRepos,
  busy,
  onLinkExisting,
  onCreateRepo,
}: Props) {
  const [linkMode, setLinkMode] = useState<"existing" | "create">("existing");
  const [newRepoName, setNewRepoName] = useState("");
  const [newRepoDesc, setNewRepoDesc] = useState("");
  const [newRepoPublic, setNewRepoPublic] = useState(false);
  const [confirmPublicRepo, setConfirmPublicRepo] = useState(false);

  return (
    <div className="space-y-3 rounded-lg border border-border bg-card p-3">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-xs font-medium">
          <Link2 className="size-3.5 text-primary" /> Link GitHub Repository
        </div>
        <div className="flex gap-1">
          <Button type="button" size="xs" variant={linkMode === "existing" ? "secondary" : "ghost"} onClick={() => setLinkMode("existing")}>
            Existing
          </Button>
          <Button type="button" size="xs" variant={linkMode === "create" ? "secondary" : "ghost"} onClick={() => setLinkMode("create")}>
            Create New
          </Button>
        </div>
      </div>

      {installationsError ? (
        <div role="alert" className="space-y-2 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive">
          <p>{installationsError}</p>
          {onRetryInstallations && (
            <Button type="button" size="xs" variant="outline" onClick={onRetryInstallations}>
              Retry
            </Button>
          )}
        </div>
      ) : !installationsLoaded ? (
        <PanelListSkeleton rows={2} label="Loading GitHub installations..." />
      ) : installations.length === 0 ? (
        <div className="space-y-2 rounded-md border border-dashed border-border p-3 text-center">
          <p className="text-xs text-muted-foreground">
            Grant repository access to the Masih Awam GitHub App to link or create a repository.
          </p>
          {installUrl && (
            <Button type="button" size="sm" variant="secondary" asChild>
              <a href={installUrl} target="_blank" rel="noopener noreferrer" className="gap-1.5">
                <ExternalLink className="size-3.5" /> Grant Repository Access
              </a>
            </Button>
          )}
        </div>
      ) : (
        <>
          <div className="space-y-1">
            <Label className="text-[11px]">Installation / Account</Label>
            <Select value={selectedInst} onValueChange={onSelectInst}>
              <SelectTrigger className="h-8 text-xs">
                <SelectValue placeholder="Select account" />
              </SelectTrigger>
              <SelectContent>
                {installations.map((inst) => (
                  <SelectItem key={inst.id} value={String(inst.id)}>
                    {inst.account} ({inst.accountType})
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          {linkMode === "existing" ? (
            <div className="space-y-2">
              <div className="space-y-1">
                <Label className="text-[11px]">Repository</Label>
                {reposError ? (
                  <div role="alert" className="flex items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-2.5 py-1.5 text-[11px] text-destructive">
                    <span className="truncate">{reposError}</span>
                    {onRetryRepos && (
                      <Button type="button" size="xs" variant="outline" onClick={onRetryRepos}>
                        Retry
                      </Button>
                    )}
                  </div>
                ) : (
                  <GitHubRepoCombobox
                    repos={repos}
                    value={selectedRepo}
                    onChange={onSelectRepo}
                    loading={reposLoading}
                    placeholder="Search and select repository..."
                  />
                )}
              </div>
              <Button type="button" size="sm" className="w-full" disabled={busy || !selectedRepo} onClick={() => void onLinkExisting()}>
                Link Repository
              </Button>
            </div>
          ) : (
            <div className="space-y-2">
              <Input
                value={newRepoName}
                onChange={(e) => setNewRepoName(e.target.value)}
                placeholder="Repository name (e.g. my-app)"
                className="h-8 text-xs"
              />
              <Input
                value={newRepoDesc}
                onChange={(e) => setNewRepoDesc(e.target.value)}
                placeholder="Description (optional)"
                className="h-8 text-xs"
              />
              <div className="flex items-center gap-2">
                <Checkbox id="gh-public-repo" checked={newRepoPublic} onCheckedChange={(v) => setNewRepoPublic(Boolean(v))} />
                <Label htmlFor="gh-public-repo" className="text-[11px]">
                  Create as public repository (default: private)
                </Label>
              </div>
              {newRepoPublic && (
                <div className="flex items-center gap-2">
                  <Checkbox id="gh-confirm-public" checked={confirmPublicRepo} onCheckedChange={(v) => setConfirmPublicRepo(Boolean(v))} />
                  <Label htmlFor="gh-confirm-public" className="text-[11px] text-amber-600 dark:text-amber-400">
                    I confirm making this project publicly visible on GitHub
                  </Label>
                </div>
              )}
              <Button
                type="button"
                size="sm"
                className="w-full"
                disabled={busy || !newRepoName.trim()}
                onClick={() => void onCreateRepo({
                  name: newRepoName.trim(),
                  description: newRepoDesc.trim(),
                  isPublic: newRepoPublic,
                  confirmPublic: confirmPublicRepo,
                })}
              >
                Create & Link Repository
              </Button>
            </div>
          )}
        </>
      )}
    </div>
  );
}
