import { useMemo, useState } from "react";
import { Check, ChevronDown, GitBranch, GitPullRequest, Lock, Plus, Search } from "lucide-react";
import { InlineStatusSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import type { GitHubBranch } from "@/domain/github";

interface Props {
  currentBranch: string;
  defaultBranch: string;
  branches: GitHubBranch[];
  branchesLoading?: boolean;
  busy: boolean;
  dirtyLocal: boolean;
  onSwitchBranch: (branch: string) => Promise<void>;
  onCreateBranch: (name: string) => Promise<boolean>;
  onCreatePR: (title: string, base: string) => Promise<string | null>;
}

export function GitHubBranchBar({
  currentBranch,
  defaultBranch,
  branches,
  branchesLoading = false,
  busy,
  dirtyLocal,
  onSwitchBranch,
  onCreateBranch,
  onCreatePR,
}: Props) {
  const [branchOpen, setBranchOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [showNewBranch, setShowNewBranch] = useState(false);
  const [newBranchName, setNewBranchName] = useState("");
  const [showCreatePR, setShowCreatePR] = useState(false);
  const [prTitle, setPrTitle] = useState("");
  const [prBase, setPrBase] = useState(defaultBranch);
  const [createdPrUrl, setCreatedPrUrl] = useState<string | null>(null);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return branches;
    return branches.filter((b) => b.name.toLowerCase().includes(q));
  }, [branches, query]);

  const handleSelectBranch = async (name: string) => {
    setBranchOpen(false);
    setQuery("");
    if (name === currentBranch || dirtyLocal) return;
    await onSwitchBranch(name);
  };

  const handleCreateBranchSubmit = async () => {
    if (!newBranchName.trim()) return;
    const ok = await onCreateBranch(newBranchName.trim());
    if (ok) {
      setNewBranchName("");
      setShowNewBranch(false);
    }
  };

  const handleCreatePRSubmit = async () => {
    if (!prTitle.trim()) return;
    const url = await onCreatePR(prTitle.trim(), prBase.trim() || defaultBranch);
    if (url) {
      setCreatedPrUrl(url);
      setPrTitle("");
      setShowCreatePR(false);
    }
  };

  return (
    <div className="space-y-1.5">
      <div className="flex items-center gap-1">
        <Popover open={branchOpen} onOpenChange={setBranchOpen}>
          <PopoverTrigger asChild>
            <Button
              type="button"
              variant="outline"
              size="xs"
              disabled={busy || dirtyLocal}
              title={dirtyLocal ? "Save or discard local edits before switching branch" : "Checkout branch"}
              className="h-7 min-w-0 flex-1 justify-between gap-1.5 px-2 font-mono text-xs"
              data-testid="github-branch-switcher"
            >
              <span className="flex min-w-0 items-center gap-1.5">
                <GitBranch className="size-3 shrink-0 text-muted-foreground" />
                <span className="truncate">{currentBranch}</span>
              </span>
              <ChevronDown className="size-3 shrink-0 opacity-60" />
            </Button>
          </PopoverTrigger>
          <PopoverContent align="start" className="w-64 p-1.5">
            <div className="relative mb-1.5">
              <Search className="pointer-events-none absolute left-2 top-2 size-3.5 text-muted-foreground" />
              <Input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Filter branches..."
                className="h-7 pl-7 text-xs"
                autoFocus
              />
            </div>
            <div className="max-h-48 overflow-y-auto">
              {branchesLoading && branches.length === 0 ? (
                <div className="px-2 py-1.5">
                  <InlineStatusSkeleton label="Loading branches..." />
                </div>
              ) : filtered.length === 0 ? (
                <p className="px-2 py-2 text-center text-[11px] text-muted-foreground">No matching branches.</p>
              ) : (
                filtered.map((b) => {
                  const active = b.name === currentBranch;
                  return (
                    <button
                      key={b.name}
                      type="button"
                      onClick={() => void handleSelectBranch(b.name)}
                      className="flex w-full items-center justify-between rounded px-2 py-1 text-left text-xs hover:bg-accent"
                    >
                      <span className="flex min-w-0 items-center gap-1.5 font-mono">
                        <Check className={`size-3 shrink-0 ${active ? "opacity-100" : "opacity-0"}`} />
                        <span className="truncate">{b.name}</span>
                      </span>
                      {b.protected && <Lock className="size-3 shrink-0 text-amber-500" aria-label="Protected branch" />}
                    </button>
                  );
                })
              )}
            </div>
          </PopoverContent>
        </Popover>

        <Button
          type="button"
          size="icon-xs"
          variant={showNewBranch ? "secondary" : "ghost"}
          disabled={busy}
          onClick={() => {
            setShowNewBranch((v) => !v);
            setShowCreatePR(false);
          }}
          title="New branch"
          aria-label="New branch"
          className="h-7 w-7 shrink-0"
        >
          <Plus className="size-3.5" />
        </Button>

        <Button
          type="button"
          size="icon-xs"
          variant={showCreatePR ? "secondary" : "ghost"}
          disabled={busy}
          onClick={() => {
            setShowCreatePR((v) => !v);
            setShowNewBranch(false);
          }}
          title="Open PR"
          aria-label="Open PR"
          className="h-7 w-7 shrink-0"
        >
          <GitPullRequest className="size-3.5" />
        </Button>
      </div>

      {showNewBranch && (
        <div className="flex items-center gap-1.5 pt-0.5">
          <Input
            value={newBranchName}
            onChange={(e) => setNewBranchName(e.target.value)}
            placeholder="Branch name"
            className="h-7 font-mono text-xs"
          />
          <Button type="button" size="xs" disabled={busy || !newBranchName.trim()} onClick={() => void handleCreateBranchSubmit()}>
            Create
          </Button>
        </div>
      )}

      {showCreatePR && (
        <div className="space-y-1.5 pt-0.5">
          <Input
            value={prTitle}
            onChange={(e) => setPrTitle(e.target.value)}
            placeholder="PR title"
            className="h-7 text-xs"
          />
          <div className="flex items-center gap-1.5">
            <Input
              value={prBase}
              onChange={(e) => setPrBase(e.target.value)}
              placeholder={`Base (${defaultBranch})`}
              className="h-7 font-mono text-xs"
            />
            <Button type="button" size="xs" disabled={busy || !prTitle.trim()} onClick={() => void handleCreatePRSubmit()}>
              Open PR
            </Button>
          </div>
        </div>
      )}

      {createdPrUrl && (
        <a
          href={createdPrUrl}
          target="_blank"
          rel="noopener noreferrer"
          className="block truncate rounded border border-emerald-500/30 bg-emerald-500/10 px-2 py-1 text-[11px] text-emerald-700 underline dark:text-emerald-300"
        >
          Pull Request opened: {createdPrUrl}
        </a>
      )}
    </div>
  );
}
