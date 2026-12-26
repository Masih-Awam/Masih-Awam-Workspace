import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { RefreshCw } from "lucide-react";
import { getGitHubCommitDetailApi, getGitHubHistoryApi } from "@/adapters/github-api";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type {
  GitHubBranch,
  GitHubRemoteCommitDetail,
  GitHubRemoteCommitSummary,
} from "@/domain/github";
import { computeGitGraphLayout } from "./git-graph-layout";
import { GitHubCommitDetailDialog } from "./GitHubCommitDetailDialog";

interface Props {
  projectId: string;
  currentBranch: string;
  branches: GitHubBranch[];
  refreshKey: string;
}

const LANE_WIDTH = 14;
const GRAPH_PAD_X = 9;
const DEFAULT_ROW_HEIGHT = 40;

export function GitHubGraphBody({
  projectId,
  currentBranch,
  branches,
  refreshKey,
}: Props) {
  const [scope, setScope] = useState<"branch" | "all">("all");
  const [branch, setBranch] = useState(currentBranch);
  const [commits, setCommits] = useState<GitHubRemoteCommitSummary[]>([]);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(false);
  const [ancestryTruncated, setAncestryTruncated] = useState(false);
  const [omittedBranches, setOmittedBranches] = useState<string[]>([]);
  const [failedBranches, setFailedBranches] = useState<string[]>([]);
  const [pinnedRefs, setPinnedRefs] = useState<Record<string, string> | undefined>(undefined);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [remoteError, setRemoteError] = useState<string | null>(null);

  const [selectedSha, setSelectedSha] = useState<string | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState<string | null>(null);
  const [detail, setDetail] = useState<GitHubRemoteCommitDetail | null>(null);

  const [rowCenters, setRowCenters] = useState<number[]>([]);
  const [containerHeight, setContainerHeight] = useState(0);

  const scrollContainerRef = useRef<HTMLDivElement | null>(null);
  const rowRefs = useRef<Map<number, HTMLButtonElement>>(new Map());
  const genRef = useRef(0);
  const abortRef = useRef<AbortController | null>(null);
  const detailGenRef = useRef(0);
  const detailAbortRef = useRef<AbortController | null>(null);

  const [prevCurrentBranch, setPrevCurrentBranch] = useState(currentBranch);
  const [prevScopeKey, setPrevScopeKey] = useState(`${projectId}:${scope}:${branch}`);

  if (prevCurrentBranch !== currentBranch) {
    setPrevCurrentBranch(currentBranch);
    setBranch(currentBranch);
  }
  const scopeKey = `${projectId}:${scope}:${branch}`;
  if (prevScopeKey !== scopeKey) {
    setPrevScopeKey(scopeKey);
    setCommits([]);
    setPage(1);
    setHasMore(false);
    setOmittedBranches([]);
    setFailedBranches([]);
    setPinnedRefs(undefined);
    setSelectedSha(null);
    setDetail(null);
    setDetailError(null);
  }

  const cancelDetail = useCallback(() => {
    detailGenRef.current++;
    detailAbortRef.current?.abort();
    detailAbortRef.current = null;
  }, []);

  const cancelHistory = useCallback(() => {
    genRef.current++;
    abortRef.current?.abort();
    abortRef.current = null;
  }, []);

  useEffect(() => () => cancelDetail(), [projectId, scope, branch, cancelDetail]);

  const loadHistory = useCallback(async (
    targetBranch: string,
    targetScope: "branch" | "all",
    targetPage: number,
    append: boolean,
    refsPin?: Record<string, string>,
  ) => {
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
        scope: targetScope,
        page: targetPage,
        perPage: 20,
        pinnedRefs: append ? refsPin : undefined,
        signal: ac.signal,
      });
      if (ac.signal.aborted || gen !== genRef.current) return;
      setCommits((prev) => {
        if (!append) return res.commits ?? [];
        const seen = new Set(prev.map((c) => c.sha));
        const next = [...prev];
        for (const c of res.commits ?? []) {
          if (!seen.has(c.sha)) next.push(c);
        }
        return next;
      });
      setPage(res.page);
      setHasMore(res.hasMore);
      setAncestryTruncated(Boolean(res.ancestryTruncated));
      setOmittedBranches(res.omittedBranches ?? []);
      setFailedBranches(res.failedBranches ?? []);
      if (!append || res.pinnedRefs) {
        setPinnedRefs(res.pinnedRefs);
      }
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
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadHistory(branch, scope, 1, false);
    });
    return () => {
      cancelled = true;
      cancelHistory();
    };
  }, [branch, scope, refreshKey, loadHistory, cancelHistory]);

  const layout = useMemo(() => computeGitGraphLayout(commits), [commits]);
  const graphWidth = GRAPH_PAD_X * 2 + Math.max(0, layout.laneCount - 1) * LANE_WIDTH;

  const measureRows = useCallback(() => {
    const container = scrollContainerRef.current;
    if (!container) return;
    const centers: number[] = [];
    for (let i = 0; i < commits.length; i++) {
      const el = rowRefs.current.get(i);
      if (el) {
        centers.push(el.offsetTop + el.offsetHeight / 2);
      } else {
        centers.push(i * DEFAULT_ROW_HEIGHT + DEFAULT_ROW_HEIGHT / 2);
      }
    }
    setRowCenters(centers);
    setContainerHeight(container.scrollHeight);
  }, [commits.length]);

  useLayoutEffect(() => {
    measureRows();
    const container = scrollContainerRef.current;
    if (!container || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(() => measureRows());
    ro.observe(container);
    return () => ro.disconnect();
  }, [measureRows, commits]);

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

  const yAt = (rowIdx: number) => rowCenters[rowIdx] ?? rowIdx * DEFAULT_ROW_HEIGHT + DEFAULT_ROW_HEIGHT / 2;
  const xAt = (lane: number) => GRAPH_PAD_X + lane * LANE_WIDTH;
  const svgHeight = Math.max(containerHeight, commits.length * DEFAULT_ROW_HEIGHT);

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-1.5">
        <div className="flex items-center gap-1 rounded border border-border p-0.5 text-[10px]">
          <button
            type="button"
            onClick={() => setScope("all")}
            className={`rounded px-1.5 py-0.5 ${scope === "all" ? "bg-secondary font-medium text-foreground" : "text-muted-foreground"}`}
          >
            All branches
          </button>
          <button
            type="button"
            onClick={() => setScope("branch")}
            className={`rounded px-1.5 py-0.5 ${scope === "branch" ? "bg-secondary font-medium text-foreground" : "text-muted-foreground"}`}
          >
            Branch
          </button>
        </div>

        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={loading}
          title="Refresh graph"
          onClick={() => void loadHistory(branch, scope, 1, false)}
        >
          <RefreshCw className={`size-3 ${loading ? "animate-spin" : ""}`} />
        </Button>
      </div>

      {scope === "branch" && branches.length > 1 && (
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

      {error && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded border border-destructive/40 bg-destructive/10 p-2 text-[11px] text-destructive">
          <span className="truncate">{error}</span>
          <Button type="button" size="xs" variant="outline" onClick={() => void loadHistory(branch, scope, 1, false)}>
            Retry
          </Button>
        </div>
      )}

      {loading && commits.length === 0 ? (
        <PanelListSkeleton rows={3} label="Loading commit graph..." />
      ) : commits.length === 0 && !error ? (
        <p className="px-1 text-[11px] text-muted-foreground">No commits on {branch} yet.</p>
      ) : commits.length > 0 ? (
        <div className="space-y-1.5">
          {remoteError && (
            <div role="status" className="flex items-center justify-between gap-2 rounded bg-amber-500/10 px-1.5 py-1 text-[10px] text-amber-700 dark:text-amber-300">
              <span className="truncate">Remote history unavailable: {remoteError}</span>
              <Button type="button" size="xs" variant="outline" onClick={() => void loadHistory(branch, scope, 1, false)}>
                Retry
              </Button>
            </div>
          )}

          <div
            ref={scrollContainerRef}
            data-testid="git-graph-scroll"
            className="relative max-h-64 overflow-y-auto overflow-x-hidden rounded border border-border/50 bg-background/40"
          >
            <svg
              width={graphWidth}
              height={svgHeight}
              viewBox={`0 0 ${graphWidth} ${svgHeight}`}
              className="pointer-events-none absolute top-0 left-0"
              aria-hidden="true"
            >
              {layout.edges.map((edge, idx) => {
                const x1 = xAt(edge.fromLane);
                const y1 = yAt(edge.fromRow);
                const x2 = xAt(edge.toLane);
                const y2 = edge.kind === "truncated" ? svgHeight - 4 : yAt(edge.toRow);
                let d: string;
                if (x1 === x2) {
                  d = `M ${x1} ${y1} L ${x2} ${y2}`;
                } else {
                  const midY = (y1 + y2) / 2;
                  d = `M ${x1} ${y1} C ${x1} ${midY}, ${x2} ${midY}, ${x2} ${y2}`;
                }
                return (
                  <path
                    key={`${edge.fromSha}->${edge.toSha}-${idx}`}
                    data-from-sha={edge.fromSha}
                    data-to-sha={edge.toSha}
                    data-edge-kind={edge.kind}
                    d={d}
                    fill="none"
                    stroke={edge.color}
                    strokeWidth={1.75}
                    strokeDasharray={edge.kind === "truncated" ? "3 3" : undefined}
                    strokeLinecap="round"
                  />
                );
              })}

              {layout.rows.map((r) => {
                const cx = xAt(r.lane);
                const cy = yAt(r.row);
                return (
                  <g key={`node-${r.sha}`} data-node-sha={r.sha} data-lane={r.lane}>
                    <circle
                      cx={cx}
                      cy={cy}
                      r={4}
                      fill={r.pending ? "var(--background)" : r.color}
                      stroke={r.color}
                      strokeWidth={2}
                    />
                  </g>
                );
              })}
            </svg>

            <div className="relative" style={{ paddingLeft: graphWidth + 4 }}>
              {commits.map((c, idx) => (
                <button
                  key={c.sha}
                  ref={(el) => {
                    if (el) rowRefs.current.set(idx, el);
                    else rowRefs.current.delete(idx);
                  }}
                  type="button"
                  data-commit-sha={c.sha}
                  onClick={() => void openCommit(c.sha)}
                  className="flex min-h-10 w-full flex-col justify-center gap-0.5 border-b border-border/30 px-1.5 py-1 text-left last:border-b-0 hover:bg-accent/60"
                >
                  <span className="truncate text-[11px] font-medium text-foreground">
                    {c.message.split("\n")[0]}
                  </span>
                  <div className="flex flex-wrap items-center gap-1 text-[10px] text-muted-foreground">
                    <span className="font-mono">{c.shortSha}</span>
                    {c.refs?.map((r) => (
                      <Badge
                        key={r}
                        variant={c.pending ? "secondary" : r === "HEAD" ? "default" : "outline"}
                        className="h-3.5 px-1 text-[9px]"
                      >
                        {r}
                      </Badge>
                    ))}
                    <span className="truncate">{c.authorLogin || c.authorName}</span>
                  </div>
                </button>
              ))}
            </div>
          </div>

          {(omittedBranches.length > 0 || failedBranches.length > 0) && (
            <p className="px-1 text-[10px] text-amber-600 dark:text-amber-400">
              {omittedBranches.length > 0 ? `Omitted ${omittedBranches.length} extra branch(es). ` : ""}
              {failedBranches.length > 0 ? `Failed to load branch(es): ${failedBranches.join(", ")}.` : ""}
            </p>
          )}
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
              onClick={() => void loadHistory(branch, scope, page + 1, true, pinnedRefs)}
            >
              {loading ? "Loading..." : "Load more"}
            </Button>
          )}
        </div>
      ) : null}

      <GitHubCommitDetailDialog
        projectId={projectId}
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
