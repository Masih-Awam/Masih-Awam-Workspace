import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ChevronDown, ChevronRight, GitFork, Plus, RefreshCw, ShieldAlert, ShieldCheck, Trash2, X } from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import type { Project } from "@/domain/project";

interface DepVuln {
  package: string;
  severity: string;
  title?: string;
  range?: string;
  isDirect: boolean;
  via?: string[];
  fixAvailable?: string;
}

interface DepNode {
  name: string;
  version: string;
  direct: boolean;
  dev?: boolean;
  dependencies?: string[];
  dependents?: string[];
  vulnerabilities?: DepVuln[];
}

interface DepAuditReport {
  ok: boolean;
  auditedAt: string;
  totalPackages: number;
  directCount: number;
  summary: { info: number; low: number; moderate: number; high: number; critical: number; total: number };
  vulnerabilities: DepVuln[];
  graph: DepNode[];
  overrides?: Record<string, string>;
  error?: string;
}

type FilterMode = "all" | "direct" | "vulns";

/** Displays the project's npm dependency graph (lib A -> lib B), audit status, and overrides editor. */
export function DependencyGraphPanel({ project, onClose }: { project: Project; onClose?: () => void }) {
  const [report, setReport] = useState<DepAuditReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<FilterMode>("all");
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const [ovPkg, setOvPkg] = useState("");
  const [ovVer, setOvVer] = useState("");
  const [savingOv, setSavingOv] = useState(false);
  const [showOvForm, setShowOvForm] = useState(false);
  const genRef = useRef(0);
  const abortRef = useRef<AbortController | null>(null);

  const loadGraph = useCallback(async () => {
    const gen = ++genRef.current;
    abortRef.current?.abort();
    const ac = new AbortController();
    abortRef.current = ac;
    setLoading(true);
    setError(null);
    try {
      const res = await fetch(`/api/v1/projects/${encodeURIComponent(project.id)}/dependencies`, {
        cache: "no-store",
        signal: ac.signal,
      });
      if (!res.ok) {
        const body = (await res.json().catch(() => ({}))) as { detail?: string; message?: string };
        throw new Error(body.detail || body.message || `HTTP ${res.status}`);
      }
      const data = (await res.json()) as DepAuditReport;
      if (!ac.signal.aborted && gen === genRef.current) {
        setReport(data);
        setError(null);
      }
    } catch (e) {
      if (!ac.signal.aborted && gen === genRef.current) {
        setError(e instanceof Error ? e.message : "Failed to load dependency graph.");
      }
    } finally {
      if (!ac.signal.aborted && gen === genRef.current) {
        setLoading(false);
      }
    }
  }, [project.id]);

  const cancelGraph = useCallback(() => {
    genRef.current++;
    abortRef.current?.abort();
    abortRef.current = null;
  }, []);

  useEffect(() => {
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadGraph();
    });
    return () => {
      cancelled = true;
      cancelGraph();
    };
  }, [loadGraph, cancelGraph]);

  const saveOverrides = async (nextOverrides: Record<string, string>) => {
    setSavingOv(true);
    try {
      const res = await fetch(`/api/v1/projects/${encodeURIComponent(project.id)}/dependencies/overrides`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ overrides: nextOverrides }),
      });
      if (res.ok) {
        setReport((await res.json()) as DepAuditReport);
      }
    } finally {
      setSavingOv(false);
    }
  };

  const handleAddOverride = async (e: React.FormEvent) => {
    e.preventDefault();
    const pkg = ovPkg.trim();
    const ver = ovVer.trim();
    if (!pkg || !ver) return;
    await saveOverrides({ ...(report?.overrides ?? {}), [pkg]: ver });
    setOvPkg("");
    setOvVer("");
    setShowOvForm(false);
  };

  const handleRemoveOverride = async (pkg: string) => {
    const next = { ...(report?.overrides ?? {}) };
    delete next[pkg];
    await saveOverrides(next);
  };

  const jumpToPackage = (pkgName: string) => {
    setFilter("all");
    setQuery(pkgName);
    setExpanded((prev) => ({ ...prev, [pkgName]: true }));
  };

  const filteredNodes = useMemo(() => {
    const list = report?.graph ?? [];
    const q = query.trim().toLowerCase();
    return list.filter((n) => {
      if (filter === "direct" && !n.direct) return false;
      if (filter === "vulns" && (!n.vulnerabilities || n.vulnerabilities.length === 0)) return false;
      if (q && !n.name.toLowerCase().includes(q)) return false;
      return true;
    });
  }, [report?.graph, filter, query]);

  const vulnTotal = report?.summary.total ?? 0;

  return (
    <aside aria-label="Dependency Graph" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card text-card-foreground">
      <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-3">
        <div className="flex items-center gap-2">
          <GitFork className="size-3.5 text-primary" />
          <span className="text-xs font-semibold">Dependency Graph</span>
        </div>
        <div className="flex items-center gap-1">
          <button
            type="button"
            aria-label="Refresh dependency graph"
            onClick={() => void loadGraph()}
            disabled={loading}
            className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground disabled:opacity-50"
          >
            <RefreshCw className={`size-3.5 ${loading ? "animate-spin" : ""}`} />
          </button>
          {onClose && (
            <button
              type="button"
              aria-label="Close dependency drawer"
              onClick={onClose}
              className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <X className="size-3.5" />
            </button>
          )}
        </div>
      </div>

      <div className="flex flex-col gap-2.5 border-b border-border p-3">
        <div className="flex flex-col gap-1.5 rounded-lg border border-border/80 bg-muted/25 px-2.5 py-2">
          <div className="flex items-center justify-between gap-2">
            {report ? (
              vulnTotal > 0 ? (
                <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-xs font-semibold text-destructive">
                  <ShieldAlert className="size-3.5 shrink-0" />
                  {vulnTotal} Vulnerabilities
                </span>
              ) : report.ok && !report.error ? (
                <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-xs font-semibold text-success">
                  <ShieldCheck className="size-3.5 shrink-0" />No known vulnerabilities
                </span>
              ) : (
                <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-xs font-semibold text-warning">
                  <ShieldAlert className="size-3.5 shrink-0" />
                  {report.error ? "Scan failed" : "Not scanned"}
                </span>
              )
            ) : (
              <span className="text-xs text-muted-foreground">{loading ? "Loading dependencies..." : "Unavailable"}</span>
            )}
          </div>
          {report && (
            <div className="flex items-center justify-between text-[11px] text-muted-foreground tabular-nums">
              <span className="whitespace-nowrap">{report.directCount} direct</span>
              <span className="whitespace-nowrap">{report.totalPackages} total pkgs</span>
            </div>
          )}
        </div>

        <Input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Search library (e.g. react, vite)..."
          className="h-7 text-xs"
        />

        <div className="grid grid-cols-3 gap-1 rounded-md bg-muted/40 p-0.5">
          {(["all", "direct", "vulns"] as const).map((tab) => (
            <button
              key={tab}
              type="button"
              onClick={() => setFilter(tab)}
              className={`rounded px-2 py-1 text-[11px] font-medium capitalize transition-colors ${
                filter === tab ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground"
              }`}
            >
              {tab === "vulns" ? `Findings (${vulnTotal})` : tab}
            </button>
          ))}
        </div>
      </div>

      <ScrollArea className="min-h-0 flex-1">
        <div className="flex flex-col divide-y divide-border/60 p-2">
          {report?.error && (
            <div role="alert" className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 p-2.5 text-xs text-destructive">
              <span>{report.error}</span>
              {!report.ok && vulnTotal === 0 ? (
                <Button type="button" size="xs" variant="ghost" onClick={() => void loadGraph()}>Retry</Button>
              ) : null}
            </div>
          )}
          {error && (
            <div role="alert" className="flex items-center justify-between gap-2 rounded-md bg-destructive/10 p-2.5 text-xs text-destructive">
              <span>{error}</span>
              <Button type="button" size="xs" variant="ghost" onClick={() => void loadGraph()}>
                Retry
              </Button>
            </div>
          )}
          {loading && !report && <PanelListSkeleton rows={5} label="Loading dependencies..." />}
          {!loading && !error && filteredNodes.length === 0 && (
            <div className="p-4 text-center text-xs text-muted-foreground">No matching dependencies found.</div>
          )}
          {filteredNodes.map((node) => {
            const isOpen = !!expanded[node.name];
            const nodeVulns = node.vulnerabilities ?? [];
            const deps = node.dependencies ?? [];
            const rev = node.dependents ?? [];
            return (
              <div key={node.name} className="py-1.5">
                <button
                  type="button"
                  title={`${node.name}@${node.version}`}
                  onClick={() => setExpanded((prev) => ({ ...prev, [node.name]: !prev[node.name] }))}
                  className="flex w-full items-center justify-between gap-2 rounded px-1.5 py-1 text-left hover:bg-accent/50"
                >
                  <div className="flex min-w-0 items-center gap-1.5">
                    {isOpen ? <ChevronDown className="size-3 shrink-0 text-muted-foreground" /> : <ChevronRight className="size-3 shrink-0 text-muted-foreground" />}
                    <span className="truncate font-mono text-[11px] font-medium">{node.name}</span>
                    {node.direct && <Badge variant="outline" className="h-4 px-1 text-[9px]">direct</Badge>}
                  </div>
                  <div className="flex shrink-0 items-center gap-1.5">
                    {nodeVulns.length > 0 && (
                      <Badge variant="destructive" className="h-4 px-1 text-[9px]">{nodeVulns.length} vuln</Badge>
                    )}
                    <span className="font-mono text-[10px] text-muted-foreground tabular-nums">{node.version}</span>
                  </div>
                </button>

                {isOpen && (
                  <div className="mt-1.5 ml-4 flex flex-col gap-2 border-l border-border pl-2.5 text-[11px]">
                    {nodeVulns.map((v, idx) => (
                      <div key={`${v.package}-${idx}`} className="rounded border border-destructive/30 bg-destructive/10 p-1.5 text-[10px]">
                        <div className="font-semibold text-destructive">[{v.severity}] {v.title || v.package}</div>
                        {v.fixAvailable && <div className="mt-0.5 text-muted-foreground">Fix: {v.fixAvailable}</div>}
                      </div>
                    ))}
                    <div>
                      <div className="mb-1 text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
                        Uses ({deps.length})
                      </div>
                      {deps.length === 0 ? (
                        <span className="text-[10px] text-muted-foreground">Leaf package (no sub-dependencies)</span>
                      ) : (
                        <div className="flex flex-wrap gap-1">
                          {deps.map((d) => (
                            <button
                              key={d}
                              type="button"
                              onClick={() => jumpToPackage(d)}
                              className="rounded border border-border bg-muted/40 px-1.5 py-0.5 font-mono text-[10px] hover:border-primary"
                            >
                              {d}
                            </button>
                          ))}
                        </div>
                      )}
                    </div>
                    <div>
                      <div className="mb-1 text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
                        Used by ({rev.length})
                      </div>
                      {rev.length === 0 ? (
                        <span className="text-[10px] text-muted-foreground">Root project dependency</span>
                      ) : (
                        <div className="flex flex-wrap gap-1">
                          {rev.map((r) => (
                            <button
                              key={r}
                              type="button"
                              onClick={() => jumpToPackage(r)}
                              className="rounded border border-border bg-muted/40 px-1.5 py-0.5 font-mono text-[10px] hover:border-primary"
                            >
                              {r}
                            </button>
                          ))}
                        </div>
                      )}
                    </div>
                  </div>
                )}
              </div>
            );
          })}
        </div>
      </ScrollArea>

      <div className="flex flex-col gap-2 border-t border-border bg-muted/15 p-3">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-1.5">
            <span className="text-[11px] font-semibold text-foreground">Overrides</span>
            {report?.overrides && Object.keys(report.overrides).length > 0 && (
              <Badge variant="secondary" className="h-4 px-1.5 text-[10px] tabular-nums">
                {Object.keys(report.overrides).length}
              </Badge>
            )}
          </div>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => setShowOvForm((prev) => !prev)}
            className="h-6 gap-1 px-2 text-[11px]"
          >
            {showOvForm ? (
              "Cancel"
            ) : (
              <>
                <Plus className="size-3" />
                Add
              </>
            )}
          </Button>
        </div>

        {report?.overrides && Object.keys(report.overrides).length > 0 && (
          <div className="flex flex-col gap-1">
            {Object.entries(report.overrides).map(([k, v]) => (
              <div
                key={k}
                className="flex items-center justify-between gap-2 rounded border border-border bg-card px-2 py-1 font-mono text-[11px]"
              >
                <span className="truncate">
                  {k}@{v}
                </span>
                <button
                  type="button"
                  aria-label={`Remove override ${k}`}
                  onClick={() => void handleRemoveOverride(k)}
                  className="shrink-0 text-muted-foreground hover:text-destructive"
                >
                  <Trash2 className="size-3" />
                </button>
              </div>
            ))}
          </div>
        )}

        {showOvForm && (
          <form onSubmit={(e) => void handleAddOverride(e)} className="flex flex-col gap-1.5 pt-0.5">
            <Input
              value={ovPkg}
              onChange={(e) => setOvPkg(e.target.value)}
              placeholder="Package name (e.g. cookie)"
              className="h-7 text-xs font-mono"
            />
            <div className="flex items-center gap-1.5">
              <Input
                value={ovVer}
                onChange={(e) => setOvVer(e.target.value)}
                placeholder="Version (e.g. ^1.0.2)"
                className="h-7 min-w-0 flex-1 text-xs font-mono"
              />
              <Button type="submit" size="sm" variant="default" disabled={savingOv} className="h-7 shrink-0 px-3 text-xs">
                Pin
              </Button>
            </div>
          </form>
        )}
      </div>
    </aside>
  );
}
