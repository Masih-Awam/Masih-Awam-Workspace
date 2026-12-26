import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronDown, ChevronRight, ExternalLink, FileCode2, GitCommitHorizontal } from "lucide-react";
import { getGitHubCommitFileDiffApi } from "@/adapters/github-api";
import { InlineStatusSkeleton, PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import type { GitHubCommitFileDiff, GitHubRemoteCommitDetail } from "@/domain/github";

interface Props {
  projectId: string;
  open: boolean;
  onClose: () => void;
  loading: boolean;
  error: string | null;
  detail: GitHubRemoteCommitDetail | null;
  onRetry: () => void;
}

export function GitHubCommitDetailDialog({
  projectId,
  open,
  onClose,
  loading,
  error,
  detail,
  onRetry,
}: Props) {
  const [expandedFile, setExpandedFile] = useState<string | null>(null);
  const [fileDiffs, setFileDiffs] = useState<Record<string, GitHubCommitFileDiff>>({});
  const [fileLoading, setFileLoading] = useState<string | null>(null);
  const [fileErrors, setFileErrors] = useState<Record<string, string>>({});
  const fileAbortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    setExpandedFile(null);
    setFileDiffs({});
    setFileLoading(null);
    setFileErrors({});
    fileAbortRef.current?.abort();
  }, [detail?.sha, open]);

  const toggleFileDiff = useCallback(async (filePath: string) => {
    if (!detail) return;
    if (expandedFile === filePath) {
      setExpandedFile(null);
      return;
    }
    setExpandedFile(filePath);
    if (fileDiffs[filePath]) return;

    fileAbortRef.current?.abort();
    const ac = new AbortController();
    fileAbortRef.current = ac;
    setFileLoading(filePath);
    setFileErrors((prev) => {
      const next = { ...prev };
      delete next[filePath];
      return next;
    });
    try {
      const diff = await getGitHubCommitFileDiffApi(projectId, detail.sha, filePath, ac.signal);
      if (ac.signal.aborted) return;
      setFileDiffs((prev) => ({ ...prev, [filePath]: diff }));
    } catch (err) {
      if (ac.signal.aborted) return;
      setFileErrors((prev) => ({
        ...prev,
        [filePath]: err instanceof Error ? err.message : "Failed to load file diff.",
      }));
    } finally {
      if (!ac.signal.aborted) setFileLoading(null);
    }
  }, [detail, expandedFile, fileDiffs, projectId]);

  return (
    <Dialog open={open} onOpenChange={(isOpen) => { if (!isOpen) onClose(); }}>
      <DialogContent className="max-h-[85vh] overflow-y-auto overflow-x-hidden sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2 text-sm">
            <GitCommitHorizontal className="size-4 text-primary" />
            <span>{detail ? detail.shortSha : "Commit Details"}</span>
            {detail?.pending && <Badge variant="secondary" className="text-[10px]">Local Pending</Badge>}
          </DialogTitle>
          <DialogDescription className="text-xs">
            Read-only commit inspection. Click a file to load its diff on demand.
          </DialogDescription>
        </DialogHeader>

        {loading ? (
          <PanelListSkeleton rows={4} label="Loading commit details..." />
        ) : error ? (
          <div role="alert" className="space-y-2 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive">
            <p>{error}</p>
            <Button type="button" size="xs" variant="outline" onClick={onRetry}>
              Retry
            </Button>
          </div>
        ) : detail ? (
          <div className="min-w-0 space-y-3 text-xs">
            <div className="min-w-0 space-y-1 rounded-md border border-border bg-muted/20 p-2.5">
              <p className="font-medium text-foreground whitespace-pre-wrap break-words">{detail.message}</p>
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-muted-foreground">
                <span>{detail.authorName || detail.authorLogin || "Unknown"}</span>
                <span>{detail.timestamp}</span>
                {detail.parents.length > 0 && (
                  <span className="font-mono">Parents: {detail.parents.map((p) => p.slice(0, 7)).join(", ")}</span>
                )}
                {detail.htmlUrl && (
                  <a
                    href={detail.htmlUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex items-center gap-1 text-primary hover:underline"
                  >
                    <ExternalLink className="size-3" /> Open on GitHub
                  </a>
                )}
              </div>
            </div>

            <div className="min-w-0 space-y-2">
              <p className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
                Changed Files ({detail.files.length})
              </p>
              {detail.files.length === 0 ? (
                <p className="text-[11px] text-muted-foreground">No file changes recorded.</p>
              ) : (
                <div className="min-w-0 space-y-1.5">
                  {detail.files.map((f) => {
                    const isOpen = expandedFile === f.path;
                    const loaded = fileDiffs[f.path];
                    const err = fileErrors[f.path];
                    return (
                      <div key={f.path} className="min-w-0 overflow-hidden rounded-md border border-border bg-card">
                        <button
                          type="button"
                          onClick={() => void toggleFileDiff(f.path)}
                          className="flex w-full items-center justify-between gap-2 px-2.5 py-1.5 text-left hover:bg-accent/50"
                        >
                          <span className="flex min-w-0 items-center gap-1.5 font-mono text-[11px]">
                            {isOpen ? <ChevronDown className="size-3.5 shrink-0" /> : <ChevronRight className="size-3.5 shrink-0" />}
                            <FileCode2 className="size-3.5 shrink-0 text-muted-foreground" />
                            <span className="truncate">{f.path}</span>
                          </span>
                          <div className="flex shrink-0 items-center gap-1.5 font-mono text-[10px]">
                            <Badge variant="outline" className="text-[10px]">{f.status}</Badge>
                            {(f.additions > 0 || f.deletions > 0) && (
                              <span className="text-muted-foreground">+{f.additions} / -{f.deletions}</span>
                            )}
                          </div>
                        </button>
                        {isOpen && (
                          <div className="border-t border-border/60 p-2">
                            {fileLoading === f.path ? (
                              <InlineStatusSkeleton label="Loading file diff..." />
                            ) : err ? (
                              <div role="alert" className="flex items-center justify-between gap-2 text-[11px] text-destructive">
                                <span>{err}</span>
                                <Button type="button" size="xs" variant="outline" onClick={() => void toggleFileDiff(f.path)}>
                                  Retry
                                </Button>
                              </div>
                            ) : loaded?.binary ? (
                              <p className="text-[11px] text-muted-foreground">Binary file diff not shown.</p>
                            ) : loaded?.diffUnavailable ? (
                              <p className="text-[11px] text-amber-600 dark:text-amber-400">
                                {loaded.note || "Exact parent diff is unavailable for this revision."}
                              </p>
                            ) : loaded?.patch ? (
                              <div className="min-w-0 space-y-1">
                                <div className="max-h-56 overflow-y-auto overflow-x-hidden rounded bg-muted/20 py-1 font-mono text-[10px] leading-relaxed">
                                  {loaded.patch.split("\n").map((line, idx) => {
                                    const isAdded = line.startsWith("+") && !line.startsWith("+++");
                                    const isDeleted = line.startsWith("-") && !line.startsWith("---");
                                    const isHunk = line.startsWith("@@");
                                    const lineClass = isAdded
                                      ? "bg-emerald-500/12 text-emerald-700 dark:text-emerald-300"
                                      : isDeleted
                                        ? "bg-destructive/12 text-destructive dark:text-red-300"
                                        : isHunk
                                          ? "bg-muted/60 text-sky-700 dark:text-sky-300"
                                          : "text-muted-foreground";
                                    return (
                                      <div key={idx} className={`whitespace-pre-wrap break-words [overflow-wrap:anywhere] px-1.5 ${lineClass}`}>
                                        {line || "\u00A0"}
                                      </div>
                                    );
                                  })}
                                </div>
                                {loaded.truncated && (
                                  <p className="text-[10px] text-amber-600 dark:text-amber-400">
                                    Diff truncated for bounded display.
                                  </p>
                                )}
                                {loaded.note && (
                                  <p className="text-[10px] text-muted-foreground">{loaded.note}</p>
                                )}
                              </div>
                            ) : (
                              <p className="text-[11px] text-muted-foreground">No textual patch available.</p>
                            )}
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}
