import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { GitFork, Plus, ShieldAlert, ShieldCheck, Trash2 } from "lucide-react";
import {
  DependencyPackageRow,
  DependencyPanelHeader,
  DependencyRelationshipSection,
  DependencySearchInput,
  DependencySegmentedFilters,
  DependencySummaryCard,
  DependencyVulnerabilityCard,
} from "@/components/DependencyPresentation";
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
      <DependencyPanelHeader
        icon={<GitFork className="size-3.5 text-primary" />}
        title="Dependencies"
        onRefresh={() => void loadGraph()}
        refreshing={loading}
        onClose={onClose}
      />

      <div className="flex flex-col gap-2.5 border-b border-border p-3">
        <DependencySummaryCard
          icon={
            report ? (
              report.ok && !report.error && vulnTotal === 0 ? (
                <ShieldCheck className="size-3.5 shrink-0" />
              ) : (
                <ShieldAlert className="size-3.5 shrink-0" />
              )
            ) : undefined
          }
          label={
            report
              ? vulnTotal > 0
                ? `${vulnTotal} vulnerabilit${vulnTotal === 1 ? "y" : "ies"}`
                : report.ok && !report.error
                  ? "No known vulnerabilities"
                  : report.error
                    ? "Scan failed"
                    : "Not scanned"
              : loading
                ? "Loading..."
                : "Unavailable"
          }
          tone={
            report
              ? vulnTotal > 0
                ? "destructive"
                : report.ok && !report.error
                  ? "success"
                  : report.error
                    ? "warning"
                    : "muted"
              : "muted"
          }
          metaLeft={report ? `${report.directCount} direct` : undefined}
          metaRight={report ? `${report.totalPackages} package${report.totalPackages === 1 ? "" : "s"}` : undefined}
        />

        <DependencySearchInput
          value={query}
          onChange={setQuery}
          placeholder="Search packages"
          ariaLabel="Search packages"
        />

        <DependencySegmentedFilters<FilterMode>
          ariaLabel="Filter dependencies"
          options={[
            { value: "all", label: "All" },
            { value: "direct", label: "Direct" },
            {
              value: "vulns",
              label: (
                <>
                  Findings <span className="tabular-nums opacity-70">{vulnTotal}</span>
                </>
              ),
              ariaLabel: `Findings (${vulnTotal})`,
            },
          ]}
          value={filter}
          onChange={setFilter}
        />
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
            <div className="p-4 text-center text-xs text-muted-foreground">No matching dependencies</div>
          )}
          {filteredNodes.map((node) => {
            const isOpen = !!expanded[node.name];
            const nodeVulns = node.vulnerabilities ?? [];
            const deps = node.dependencies ?? [];
            const rev = node.dependents ?? [];
            return (
              <DependencyPackageRow
                key={node.name}
                name={node.name}
                title={`${node.name}@${node.version}`}
                expanded={isOpen}
                onToggle={() => setExpanded((prev) => ({ ...prev, [node.name]: !prev[node.name] }))}
                meta={<span>{node.direct ? "Direct" : "Transitive"}</span>}
                trailing={
                  <>
                    {nodeVulns.length > 0 && (
                      <Badge variant="destructive" className="h-4 px-1 text-[9px]">
                        {nodeVulns.length} vuln
                      </Badge>
                    )}
                    <span className="font-mono text-[10px] text-muted-foreground tabular-nums">{node.version}</span>
                  </>
                }
              >
                {nodeVulns.map((v, idx) => (
                  <DependencyVulnerabilityCard
                    key={`${v.package}-${idx}`}
                    severity={v.severity ? v.severity.charAt(0).toUpperCase() + v.severity.slice(1) : undefined}
                    title={v.title || v.package}
                    metadata={v.fixAvailable ? `Fix: ${v.fixAvailable}` : undefined}
                  />
                ))}
                <DependencyRelationshipSection
                  label="Uses"
                  items={deps.map((d) => ({
                    key: d,
                    label: d,
                    onClick: () => jumpToPackage(d),
                  }))}
                  emptyText="Leaf package (no sub-dependencies)"
                />
                <DependencyRelationshipSection
                  label="Used by"
                  items={rev.map((r) => ({
                    key: r,
                    label: r,
                    onClick: () => jumpToPackage(r),
                  }))}
                  emptyText="Root project dependency"
                />
              </DependencyPackageRow>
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
