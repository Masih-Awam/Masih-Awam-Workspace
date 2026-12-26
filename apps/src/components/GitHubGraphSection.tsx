import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronDown, ChevronRight, GitGraph, RefreshCw } from "lucide-react";
import { getGitHubCommitDetailApi, getGitHubHistoryApi } from "@/adapters/github-api";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type {
  GitHubBranch,
  GitHubRemoteCommitDetail,
  GitHubRemoteCommitSummary,
} from "@/domain/github";
import { GitHubCommitDetailDialog } from "./GitHubCommitDetailDialog";

interface Props {
  projectId: string;
  currentBranch: string;
  branches: GitHubBranch[];
  refreshKey: string;
}

export function GitHubGraphSection({
  projectId,
  currentBranch,
  branches,
  refreshKey,
}: Props) {
  const [expanded, setExpanded] = useState(false);
  const [branch, setBranch] = useState(currentBranch);
  const [commits, setCommits] = useState<GitHubRemoteCommitSummary[]>([]);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(false);
  const [ancestryTruncated, setAncestryTruncated] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [remoteError, setRemoteError] = useState<string | null>(null);

  const [selectedSha, setSelectedSha] = useState<string | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState<string | null>(null);
  const [detail, setDetail] = useState<GitHubRemoteCommitDetail | null>(null);

  const genRef = useRef(0);
  const abortRef = useRef<AbortController | null>(null);
  const detailGenRef = useRef(0);
  const detailAbortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    setBranch(currentBranch);
    setCommits([]);
    setPage(1);
    setHasMore(false);
  }, [currentBranch, projectId, refreshKey]);

  const loadHistory = useCallback(async (targetBranch: string, targetPage: number, append: boolean) => {
    if (!projectId || !targetBranch) return;
    const gen = ++genRef.current;
    abortRef.current?.abort();
    const ac = new AbortController();
    abortRef.current = ac;
    setLoading(true);
    setError(null);
    setRemoteError(null);
    try {
      const res = await getGitHubHistoryApi(projectId, {
        branch: targetBranch,
        page: targetPage,
        perPage: 20,
        signal: ac.signal,
      });
      if (ac.signal.aborted || gen !== genRef.current) return;
      setCommits((prev) => (append ? [...prev, ...(res.commits ?? [])] : (res.commits ?? [])));
      setPage(res.page);
      setHasMore(res.hasMore);
      setAncestryTruncated(Boolean(res.ancestryTruncated));
      if (res.remoteUnavailable && res.remoteError) {
        setRemoteError(res.remoteError);
      }
    } catch (err) {
      if (ac.signal.aborted || gen !== genRef.current) return;
      setError(err instanceof Error ? err.message : "Failed to load commit history.");
    } finally {
      if (!ac.signal.aborted && gen === genRef.current) setLoading(false);
    }
  }, [projectId]);

  useEffect(() => {
    if (!expanded) {
      genRef.current++;
      abortRef.current?.abort();
      return;
    }
    void loadHistory(branch, 1, false);
    return () => {
      genRef.current++;
      abortRef.current?.abort();
    };
  }, [expanded, branch, refreshKey, loadHistory]);

  const openCommit = useCallback(async (sha: string) => {
    setSelectedSha(sha);
    const gen = ++detailGenRef.current;
    detailAbortRef.current?.abort();
    const ac = new AbortController();
    detailAbortRef.current = ac;
    setDetailLoading(true);
    setDetailError(null);
    setDetail(null);
    try {
      const res = await getGitHubCommitDetailApi(projectId, sha, ac.signal);
      if (ac.signal.aborted || gen !== detailGenRef.current) return;
      setDetail(res);
    } catch (err) {
      if (ac.signal.aborted || gen !== detailGenRef.current) return;
      setDetailError(err instanceof Error ? err.message : "Failed to load commit details.");
    } finally {
      if (!ac.signal.aborted && gen === detailGenRef.current) setDetailLoading(false);
    }
  }, [projectId]);

  return (
    <div className="space-y-1.5 border-t border-border/60 pt-2">
      <div className="flex items-center justify-between px-0.5">
        <button
          type="button"
          onClick={() => setExpanded((v) => !v)}
          className="flex items-center gap-1 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground hover:text-foreground"
        >
          {expanded ? <ChevronDown className="size-3" /> : <ChevronRight className="size-3" />}
          <GitGraph className="size-3" />
          Source Control Graph
        </button>
        {expanded && (
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={loading}
            title="Refresh graph"
            onClick={() => void loadHistory(branch, 1, false)}
          >
            <RefreshCw className={`size-3 ${loading ? "animate-spin" : ""}`} />
          </Button>
        )}
      </div>

      {expanded && (
        <div className="space-y-2">
          {branches.length > 1 && (
            <select
              aria-label="Graph branch"
              value={branch}
              onChange={(e) => setBranch(e.target.value)}
              className="h-7 w-full rounded-md border border-input bg-background px-2 text-[11px]"
            >
              {branches.map((b) => (
                <option key={b.name} value={b.name}>
                  {b.name}
                </option>
              ))}
            </select>
          )}

          {error && commits.length === 0 ? (
            <div role="alert" className="space-y-1.5 rounded border border-destructive/40 bg-destructive/10 p-2 text-[11px] text-destructive">
              <p>{error}</p>
              <Button type="button" size="xs" variant="outline" onClick={() => void loadHistory(branch, 1, false)}>
                Retry
              </Button>
            </div>
          ) : loading && commits.length === 0 ? (
            <PanelListSkeleton rows={3} label="Loading commit graph..." />
          ) : commits.length === 0 ? (
            <p className="px-1 text-[11px] text-muted-foreground">No commits on {branch} yet.</p>
          ) : (
            <div className="max-h-56 space-y-1 overflow-y-auto pr-0.5">
              {remoteError && (
                <p role="status" className="rounded bg-amber-500/10 px-1.5 py-1 text-[10px] text-amber-700 dark:text-amber-300">
                  Remote history unavailable: {remoteError}
                </p>
              )}
              {commits.map((c, idx) => {
                const isMerge = c.parents.length > 1;
                return (
                  <button
                    key={c.sha}
                    type="button"
                    onClick={() => void openCommit(c.sha)}
                    className="flex w-full items-start gap-2 rounded px-1.5 py-1 text-left hover:bg-accent/60"
                  >
                    <svg width="14" height="28" viewBox="0 0 14 28" className="shrink-0" aria-hidden="true">
                      {idx > 0 && <line x1="7" y1="0" x2="7" y2="10" stroke="currentColor" strokeOpacity="0.35" strokeWidth="1.5" />}
                      {c.parents.length > 0 && <line x1="7" y1="14" x2="7" y2="28" stroke="currentColor" strokeOpacity="0.35" strokeWidth="1.5" />}
                      {isMerge && <path d="M7 14 C12 16, 12 24, 12 28" fill="none" stroke="currentColor" strokeOpacity="0.35" strokeWidth="1.2" />}
                      <circle cx="7" cy="12" r="3.5" fill={c.pending ? "#f59e0b" : "currentColor"} />
                    </svg>
                    <div className="min-w-0 flex-1 space-y-0.5">
                      <div className="flex items-center gap-1">
                        <span className="truncate text-[11px] font-medium text-foreground">
                          {c.message.split("\n")[0]}
                        </span>
                      </div>
                      <div className="flex flex-wrap items-center gap-1 text-[10px] text-muted-foreground">
                        <span className="font-mono">{c.shortSha}</span>
                        {c.refs?.map((r) => (
                          <Badge key={r} variant={c.pending ? "secondary" : "outline"} className="h-3.5 px-1 text-[9px]">
                            {r}
                          </Badge>
                        ))}
                        <span className="truncate">{c.authorLogin || c.authorName}</span>
                      </div>
                    </div>
                  </button>
                );
              })}
              {ancestryTruncated && (
                <p className="px-1 text-[10px] text-muted-foreground">
                  Bounded history page shown; load more to inspect older ancestry.
                </p>
              )}
              {hasMore && (
                <Button
                  type="button"
                  size="xs"
                  variant="outline"
                  className="w-full"
                  disabled={loading}
                  onClick={() => void loadHistory(branch, page + 1, true)}
                >
                  {loading ? "Loading..." : "Load more"}
                </Button>
              )}
            </div>
          )}
        </div>
      )}

      <GitHubCommitDetailDialog
        open={Boolean(selectedSha)}
        onClose={() => {
          detailGenRef.current++;
          detailAbortRef.current?.abort();
          setSelectedSha(null);
        }}
        loading={detailLoading}
        error={detailError}
        detail={detail}
        onRetry={() => {
          if (selectedSha) void openCommit(selectedSha);
        }}
      />
    </div>
  );
}
