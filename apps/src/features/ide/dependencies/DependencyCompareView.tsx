import { useEffect, useMemo, useRef, useState } from "react";
import { ArrowRight, GitCompare } from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import type { IdeRevisionMeta } from "@/domain/ide";
import type { DependencyDiffNode } from "@/domain/dependency-graph";
import { cn } from "@/lib/utils";
import { useDependencyStore } from "@/store/dependency-store";

interface Props {
  history: IdeRevisionMeta[];
  historyLoading?: boolean;
  onLoadHistory: () => void;
  onOpenRevisionDiff: (from: number, to: number) => void;
}

function diffNodeLabel(item: DependencyDiffNode): string {
  if (item.fromVersion && item.toVersion && item.fromVersion !== item.toVersion) {
    return `${item.name} ${item.fromVersion} → ${item.toVersion}`;
  }
  const version = item.toVersion || item.fromVersion;
  return version ? `${item.name}@${version}` : item.name;
}

export function DependencyCompareView({ history, historyLoading, onLoadHistory, onOpenRevisionDiff }: Props) {
  const summary = useDependencyStore((s) => s.summary);
  const graph = useDependencyStore((s) => s.graph);
  const projectId = useDependencyStore((s) => s.projectId);
  const rootId = useDependencyStore((s) => s.rootId);
  const diff = useDependencyStore((s) => s.diff);
  const diffLoading = useDependencyStore((s) => s.diffLoading);
  const diffError = useDependencyStore((s) => s.diffError);
  const loadDiff = useDependencyStore((s) => s.loadDiff);
  const selectNode = useDependencyStore((s) => s.selectNode);
  const setView = useDependencyStore((s) => s.setView);
  const [from, setFrom] = useState<number | null>(null);
  const [to, setTo] = useState<number | null>(null);

  const loadHistoryRef = useRef(onLoadHistory);
  useEffect(() => {
    loadHistoryRef.current = onLoadHistory;
  });
  useEffect(() => {
    if (history.length === 0) loadHistoryRef.current();
  }, [history.length]);

  const revisions = useMemo(
    () => [...history].sort((a, b) => b.revision - a.revision),
    [history],
  );
  const selectedTo = useMemo(() => {
    if (to !== null && revisions.some((r) => r.revision === to)) return to;
    const current = summary?.revision ?? revisions[0]?.revision ?? null;
    if (current !== null && revisions.some((r) => r.revision === current)) return current;
    return revisions[0]?.revision ?? null;
  }, [to, revisions, summary?.revision]);
  const selectedFrom = useMemo(() => {
    if (from !== null && revisions.some((r) => r.revision === from)) return from;
    if (selectedTo === null) return null;
    const older = revisions.find((r) => r.revision < selectedTo);
    if (older) return older.revision;
    return revisions.length > 1 ? revisions[revisions.length - 1].revision : selectedTo;
  }, [from, revisions, selectedTo]);

  const runCompare = (fromRev: number | null, toRev: number | null) => {
    if (!fromRev || !toRev || !summary) return;
    void loadDiff(projectId || summary.projectId, fromRev, toRev, rootId || undefined);
  };

  useEffect(() => {
    if (selectedFrom && selectedTo && summary) {
      void loadDiff(projectId || summary.projectId, selectedFrom, selectedTo, rootId || undefined);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedFrom, selectedTo, rootId, summary?.projectId]);

  const data = graph ?? summary;
  const nodeIds = useMemo(() => new Set((data?.nodes ?? []).map((n) => n.instanceId)), [data?.nodes]);

  const openNode = (instanceId?: string) => {
    if (!instanceId || !nodeIds.has(instanceId)) return;
    selectNode(instanceId, { openInspector: true });
    setView("graph");
  };

  const sections: Array<{ key: "added" | "removed" | "changed" | "unknown"; label: string; tone: string }> = [
    { key: "added", label: "Added", tone: "text-success" },
    { key: "removed", label: "Removed", tone: "text-destructive" },
    { key: "changed", label: "Changed", tone: "text-warning" },
    { key: "unknown", label: "Unknown", tone: "text-muted-foreground" },
  ];

  if (!summary) return null;

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
      <div className="flex shrink-0 flex-wrap items-end gap-2 border-b border-border p-3 text-xs">
        <div className="flex min-w-28 flex-1 flex-col gap-1">
          <label htmlFor="dependency-compare-from" className="text-[10px] font-medium text-muted-foreground">From</label>
          <Select value={selectedFrom ? String(selectedFrom) : undefined} onValueChange={(v) => setFrom(Number(v))}>
            <SelectTrigger id="dependency-compare-from" aria-label="From revision" className="h-7 w-full text-xs">
              <SelectValue placeholder="Select revision" />
            </SelectTrigger>
            <SelectContent>
              {revisions.map((r) => (
                <SelectItem key={r.revision} value={String(r.revision)}>
                  r{r.revision} · {r.message}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="flex min-w-28 flex-1 flex-col gap-1">
          <label htmlFor="dependency-compare-to" className="text-[10px] font-medium text-muted-foreground">To</label>
          <Select value={selectedTo ? String(selectedTo) : undefined} onValueChange={(v) => setTo(Number(v))}>
            <SelectTrigger id="dependency-compare-to" aria-label="To revision" className="h-7 w-full text-xs">
              <SelectValue placeholder="Select revision" />
            </SelectTrigger>
            <SelectContent>
              {revisions.map((r) => (
                <SelectItem key={r.revision} value={String(r.revision)}>
                  r{r.revision} · {r.message}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <Button
          type="button"
          size="sm"
          variant="secondary"
          className="h-7 gap-1.5 text-xs"
          disabled={!selectedFrom || !selectedTo || diffLoading}
          onClick={() => runCompare(selectedFrom, selectedTo)}
        >
          <GitCompare className="size-3.5" /> Compare revisions
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7 text-xs"
          disabled={!selectedFrom || !selectedTo}
          onClick={() => selectedFrom && selectedTo && onOpenRevisionDiff(selectedFrom, selectedTo)}
        >
          Open manifest diff
        </Button>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto p-3">
        {historyLoading && revisions.length === 0 ? (
          <PanelListSkeleton rows={4} label="Loading revision history..." />
        ) : revisions.length === 0 ? (
          <p className="py-6 text-center text-xs text-muted-foreground">No committed revisions are available to compare.</p>
        ) : diffLoading && !diff ? (
          <PanelListSkeleton rows={5} label="Comparing dependency revisions..." />
        ) : diffError ? (
          <div role="alert" className="flex flex-wrap items-center justify-between gap-2 rounded border border-destructive/30 bg-destructive/10 p-2.5 text-xs text-destructive">
            <span>Could not compare revisions: {diffError}</span>
            <Button type="button" size="xs" variant="outline" onClick={() => runCompare(selectedFrom, selectedTo)}>Retry</Button>
          </div>
        ) : !diff ? (
          <p className="py-6 text-center text-xs text-muted-foreground">Select From and To revisions and compare.</p>
        ) : (
          <div className="space-y-3">
            <div className="flex flex-wrap items-center gap-1.5 text-[11px] text-muted-foreground">
              <Badge variant="outline" className="font-mono text-[10px]">r{diff.fromRevision}</Badge>
              <ArrowRight className="size-3" />
              <Badge variant="outline" className="font-mono text-[10px]">r{diff.toRevision}</Badge>
              <span>· From {diff.fromCompleteness} to {diff.toCompleteness}</span>
              {diff.fromCompleteness !== "resolved" || diff.toCompleteness !== "resolved" ? (
                <span className="text-warning">· one or both revisions are incomplete; unmatched entries are reported as Unknown</span>
              ) : null}
              {diffLoading ? <span className="text-muted-foreground">· updating...</span> : null}
            </div>

            <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
              {sections.map((sec) => (
                <div key={sec.key} className="rounded-md border border-border bg-card px-2.5 py-2">
                  <div className="text-[10px] uppercase tracking-wide text-muted-foreground">{sec.label}</div>
                  <div className={cn("text-sm font-semibold tabular-nums", sec.tone)}>{diff[sec.key].length}</div>
                </div>
              ))}
            </div>

            <div className="space-y-3">
              {sections.map((sec) => {
                const items = diff[sec.key];
                if (items.length === 0) return null;
                return (
                  <section key={sec.key} aria-label={`${sec.label} dependencies`}>
                    <h3 className="mb-1 text-[11px] font-semibold text-foreground">{sec.label} ({items.length})</h3>
                    <div className="divide-y divide-border/60 rounded-md border border-border">
                      {items.map((item, idx) => {
                        const instanceId = item.toInstanceId || item.fromInstanceId;
                        const clickable = Boolean(instanceId && nodeIds.has(instanceId));
                        return (
                          <button
                            key={`${item.key}:${item.fromVersion ?? ""}:${item.toVersion ?? ""}:${idx}`}
                            type="button"
                            disabled={!clickable}
                            onClick={() => openNode(instanceId)}
                            className={cn(
                              "flex w-full flex-wrap items-center justify-between gap-1.5 px-2 py-1.5 text-left text-xs transition-colors",
                              clickable ? "hover:bg-accent/50" : "cursor-default",
                            )}
                          >
                            <span className="min-w-0 truncate font-mono text-[11px] text-foreground">{diffNodeLabel(item)}</span>
                            <span className="flex flex-wrap items-center gap-1.5 text-[10px] text-muted-foreground">
                              <span>{item.ecosystem}</span>
                              <span className="truncate" title={item.rootId}>{item.rootId}</span>
                              {item.fromRange && item.fromRange !== item.toRange ? (
                                <span className="font-mono">{item.fromRange} → {item.toRange || "—"}</span>
                              ) : null}
                              {item.fromStatus !== item.toStatus ? (
                                <span className="text-warning">{item.fromStatus || "—"} → {item.toStatus || "—"}</span>
                              ) : null}
                            </span>
                          </button>
                        );
                      })}
                    </div>
                  </section>
                );
              })}
              {diff.added.length + diff.removed.length + diff.changed.length + diff.unknown.length === 0 ? (
                <p className="rounded border border-border p-3 text-center text-xs text-muted-foreground">
                  No dependency changes between r{diff.fromRevision} and r{diff.toRevision}.
                </p>
              ) : null}
            </div>

            {diff.edgesAdded.length > 0 || diff.edgesRemoved.length > 0 ? (
              <details className="rounded-md border border-border p-2 text-[11px] text-muted-foreground">
                <summary className="cursor-pointer text-foreground">
                  Edge changes: +{diff.edgesAdded.length} added, -{diff.edgesRemoved.length} removed
                </summary>
                <div className="mt-1.5 space-y-0.5 font-mono text-[10px]">
                  {diff.edgesAdded.slice(0, 20).map((e, i) => (
                    <div key={`ea-${i}`} className="truncate text-success">+ {e.fromKey} → {e.toKey} ({e.kind}{e.requirement ? ` ${e.requirement}` : ""})</div>
                  ))}
                  {diff.edgesRemoved.slice(0, 20).map((e, i) => (
                    <div key={`er-${i}`} className="truncate text-destructive">- {e.fromKey} → {e.toKey} ({e.kind}{e.requirement ? ` ${e.requirement}` : ""})</div>
                  ))}
                </div>
              </details>
            ) : null}

            <section aria-label="Advisory comparison" className="rounded-md border border-border p-2.5 text-xs">
              <h3 className="text-[11px] font-semibold">Advisory changes</h3>
              {diff.advisoryChange?.comparable ? (
                <div className="mt-1 space-y-1 text-[11px]">
                  <p className="text-muted-foreground">
                    Compared only from completed scans with comparable coverage.
                    {diff.advisoryChange.note ? ` ${diff.advisoryChange.note}` : ""}
                  </p>
                  {diff.advisoryChange.introduced && diff.advisoryChange.introduced.length > 0 ? (
                    <p><span className="font-medium text-destructive">Introduced:</span> <span className="font-mono text-[10px]">{diff.advisoryChange.introduced.join(", ")}</span></p>
                  ) : null}
                  {diff.advisoryChange.removed && diff.advisoryChange.removed.length > 0 ? (
                    <p><span className="font-medium text-warning">Removed (not proof of fix if scan time differs):</span> <span className="font-mono text-[10px]">{diff.advisoryChange.removed.join(", ")}</span></p>
                  ) : null}
                  {diff.advisoryChange.unchanged && diff.advisoryChange.unchanged.length > 0 ? (
                    <p><span className="font-medium">Unchanged:</span> <span className="font-mono text-[10px]">{diff.advisoryChange.unchanged.join(", ")}</span></p>
                  ) : null}
                  {!diff.advisoryChange.introduced?.length && !diff.advisoryChange.removed?.length && !diff.advisoryChange.unchanged?.length ? (
                    <p className="text-muted-foreground">No advisory differences in the compared completed scans.</p>
                  ) : null}
                </div>
              ) : (
                <p className="mt-1 text-[11px] leading-snug text-muted-foreground">
                  {diff.advisoryNote || "Advisory comparison is unavailable because comparable completed scan coverage does not exist for both revisions."}
                </p>
              )}
            </section>
          </div>
        )}
      </div>
    </div>
  );
}
