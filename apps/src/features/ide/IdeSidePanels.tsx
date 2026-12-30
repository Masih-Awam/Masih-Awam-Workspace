import { useState } from "react";
import { GitCompare, History, Loader2, RotateCcw, Search, Sparkles } from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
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
import type { IdeRevisionMeta, IdeSearchMatch, IdeSnapshotSummary } from "@/features/ide/domain/ide";
import type { AuthoringMode } from "@/domain/project";
import { cn } from "@/lib/utils";

interface IdeSearchPanelProps {
  query: string;
  results: IdeSearchMatch[];
  searching: boolean;
  onSearch: (q: string) => void;
  onSelectMatch: (path: string, line: number) => void;
}

export function IdeSearchPanel({
  query,
  results,
  searching,
  onSearch,
  onSelectMatch,
}: IdeSearchPanelProps) {
  const [draft, setDraft] = useState(query);

  return (
    <div className="flex h-full min-h-0 flex-col">
      <form
        className="flex items-center gap-1.5 border-b border-border p-2"
        onSubmit={(e) => {
          e.preventDefault();
          onSearch(draft);
        }}
      >
        <div className="relative flex-1">
          <Search className="absolute top-2 left-2 size-3.5 text-muted-foreground" />
          <Input
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            placeholder="Search in project..."
            aria-label="Search in project"
            className="h-7 pl-7 text-xs"
          />
        </div>
        <Button type="submit" size="xs" variant="secondary" disabled={searching}>
          {searching ? <Loader2 className="size-3 animate-spin" /> : "Find"}
        </Button>
      </form>
      <div className="flex-1 overflow-y-auto p-1.5">
        {searching && results.length === 0 ? (
          <PanelListSkeleton rows={4} label="Searching project..." />
        ) : results.length === 0 ? (
          <p className="px-2 py-4 text-center text-xs text-muted-foreground">
            {query ? "No matches found." : "Enter text and press Enter to search."}
          </p>
        ) : (
          <div className="space-y-1">
            {results.map((m, idx) => (
              <button
                key={`${m.path}:${m.line}:${idx}`}
                type="button"
                onClick={() => onSelectMatch(m.path, m.line)}
                className="w-full rounded px-2 py-1.5 text-left text-xs hover:bg-accent/60"
              >
                <div className="flex items-center justify-between gap-2 font-mono text-[11px] text-foreground">
                  <span className="truncate">{m.path}</span>
                  <span className="shrink-0 text-muted-foreground">:{m.line}</span>
                </div>
                <p className="mt-0.5 truncate font-mono text-[11px] text-muted-foreground">{m.preview}</p>
              </button>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

interface IdeHistoryPanelProps {
  mode: AuthoringMode;
  loading?: boolean;
  snapshots: IdeSnapshotSummary[];
  selectedGenerationId: string | null;
  generatingDraft: boolean;
  onSelectSnapshot: (genId: string) => void;
  onGenerateDraft: () => void;
  revision: number;
  history: IdeRevisionMeta[];
  onOpenDiff: (fromRev: number, toRev: number) => void;
  onRevert: (targetRev: number) => Promise<{ ok: boolean; message?: string }>;
}

export function IdeHistoryPanel({
  mode,
  loading = false,
  snapshots,
  selectedGenerationId,
  generatingDraft,
  onSelectSnapshot,
  onGenerateDraft,
  revision,
  history,
  onOpenDiff,
  onRevert,
}: IdeHistoryPanelProps) {
  const [revertTarget, setRevertTarget] = useState<number | null>(null);
  const [reverting, setReverting] = useState(false);
  const [revertError, setRevertError] = useState<string | null>(null);

  if (mode === "lowcode") {
    return (
      <div className="flex h-full min-h-0 flex-col">
        <div className="border-b border-border p-2">
          <Button
            type="button"
            size="xs"
            variant="outline"
            disabled={generatingDraft}
            onClick={onGenerateDraft}
            className="w-full gap-1.5"
          >
            {generatingDraft ? <Loader2 className="size-3.5 animate-spin" /> : <Sparkles className="size-3.5" />}
            Generate Draft Snapshot
          </Button>
        </div>
        <div className="flex-1 space-y-1.5 overflow-y-auto p-2">
          {loading && snapshots.length === 0 ? (
            <PanelListSkeleton rows={4} label="Loading snapshots..." />
          ) : snapshots.length === 0 ? (
            <p className="px-2 py-4 text-center text-xs text-muted-foreground">
              No generated snapshots yet. Generate a draft snapshot or run 1-Click Publish.
            </p>
          ) : (
            snapshots.map((snap) => {
              const selected = snap.generationId === selectedGenerationId;
              return (
                <button
                  key={snap.generationId}
                  type="button"
                  onClick={() => onSelectSnapshot(snap.generationId)}
                  className={cn(
                    "w-full rounded-md border p-2 text-left text-xs transition-colors",
                    selected ? "border-ring bg-accent/60" : "border-border hover:bg-accent/40",
                  )}
                >
                  <div className="flex flex-wrap items-center gap-1">
                    <Badge variant={snap.active ? "default" : "secondary"} className="text-[10px]">
                      {snap.kind}
                    </Badge>
                    {snap.stale && <Badge variant="destructive" className="text-[10px]">stale</Badge>}
                    <span className="ml-auto font-mono text-[10px] text-muted-foreground">{snap.fileCount} files</span>
                  </div>
                  <p className="mt-1 truncate font-mono text-[11px] text-foreground">{snap.generationId}</p>
                  <p className="mt-0.5 text-[10px] text-muted-foreground">
                    {new Date(snap.generatedAt).toLocaleString()}
                  </p>
                </button>
              );
            })
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-center justify-between border-b border-border px-2.5 py-2 text-xs text-muted-foreground">
        <span className="flex items-center gap-1.5 font-medium text-foreground">
          <History className="size-3.5" /> Revisions
        </span>
        <span className="font-mono">Head r{revision}</span>
      </div>
      <div className="flex-1 space-y-1.5 overflow-y-auto p-2">
        {loading && history.length === 0 ? (
          <PanelListSkeleton rows={4} label="Loading revision history..." />
        ) : history.length === 0 ? (
          <p className="px-2 py-4 text-center text-xs text-muted-foreground">No revisions yet.</p>
        ) : (
          history.map((rev) => (
            <div key={rev.revision} className="rounded-md border border-border p-2 text-xs">
              <div className="flex items-center gap-1.5">
                <Badge variant={rev.revision === revision ? "default" : "secondary"} className="font-mono text-[10px]">
                  r{rev.revision}
                </Badge>
                {rev.source && (
                  <Badge variant="outline" className="text-[10px]">
                    {rev.source}
                  </Badge>
                )}
                <span className="ml-auto text-[10px] text-muted-foreground">
                  {new Date(rev.committedAt).toLocaleTimeString()}
                </span>
              </div>
              <p className="mt-1 font-medium text-foreground">{rev.message}</p>
              <div className="mt-2 flex items-center gap-1.5">
                {rev.revision > 1 && (
                  <Button
                    type="button"
                    size="xs"
                    variant="outline"
                    onClick={() => onOpenDiff(rev.revision - 1, rev.revision)}
                    className="h-6 gap-1 px-2 text-[11px]"
                  >
                    <GitCompare className="size-3" /> Diff
                  </Button>
                )}
                {rev.revision !== revision && (
                  <Button
                    type="button"
                    size="xs"
                    variant="ghost"
                    onClick={() => {
                      setRevertError(null);
                      setRevertTarget(rev.revision);
                    }}
                    className="h-6 gap-1 px-2 text-[11px]"
                  >
                    <RotateCcw className="size-3" /> Revert
                  </Button>
                )}
              </div>
            </div>
          ))
        )}
      </div>

      <Dialog open={revertTarget !== null} onOpenChange={(open) => !open && setRevertTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Revert to Revision r{revertTarget}</DialogTitle>
            <DialogDescription>
              This restores the canonical source tree to revision r{revertTarget} by creating a new revision.
            </DialogDescription>
          </DialogHeader>
          {revertError && <p className="text-xs text-destructive">{revertError}</p>}
          <DialogFooter>
            <Button variant="outline" onClick={() => setRevertTarget(null)}>Cancel</Button>
            <Button
              disabled={reverting}
              onClick={async () => {
                if (revertTarget === null) return;
                setReverting(true);
                setRevertError(null);
                const res = await onRevert(revertTarget);
                setReverting(false);
                if (!res.ok) {
                  setRevertError(res.message ?? "Revert failed.");
                  return;
                }
                setRevertTarget(null);
              }}
            >
              Confirm Revert
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
