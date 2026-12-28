import { useMemo, useState } from "react";
import { ArrowDown, ArrowUp, ArrowUpDown, Boxes, ShieldAlert } from "lucide-react";
import {
  filterDependencyNodes,
  findingCountForNode,
  nodeFindingSeverity,
  nodeLabel,
  severityLabel,
  sortDependencyNodes,
  type DependencyListSort,
} from "@/domain/dependency-graph";
import { cn } from "@/lib/utils";
import { useDependencyStore } from "@/store/dependency-store";
import { findingsForCurrentSnapshot } from "./helpers";

const COLUMNS: Array<{ key: DependencyListSort; label: string }> = [
  { key: "name", label: "Package" },
  { key: "version", label: "Version" },
  { key: "root", label: "Root" },
  { key: "scope", label: "Scope" },
  { key: "status", label: "Status" },
];

export function DependencyListView() {
  const summary = useDependencyStore((s) => s.summary);
  const graph = useDependencyStore((s) => s.graph);
  const rootId = useDependencyStore((s) => s.rootId);
  const query = useDependencyStore((s) => s.query);
  const filter = useDependencyStore((s) => s.filter);
  const scopeFilter = useDependencyStore((s) => s.scopeFilter);
  const selectedNodeId = useDependencyStore((s) => s.selectedNodeId);
  const selectNode = useDependencyStore((s) => s.selectNode);
  const audit = useDependencyStore((s) => s.audit);
  const lastKnownAudit = useDependencyStore((s) => s.lastKnownAudit);
  const [sortKey, setSortKey] = useState<DependencyListSort>("name");
  const [sortDir, setSortDir] = useState<"asc" | "desc">("asc");

  const data = graph ?? summary;
  const { findings } = findingsForCurrentSnapshot(summary, audit, lastKnownAudit);
  const findingNodeIds = useMemo(() => {
    const set = new Set<string>();
    for (const f of findings) for (const inst of f.instances) set.add(inst.nodeId);
    return set;
  }, [findings]);

  const nodes = useMemo(() => {
    const all = data?.nodes ?? [];
    const filtered = filterDependencyNodes(all, {
      rootId,
      query,
      filter,
      scope: scopeFilter,
      findingNodeIds,
    }).filter((n) => n.category !== "root");
    return sortDependencyNodes(filtered, sortKey, sortDir);
  }, [data?.nodes, rootId, query, filter, scopeFilter, findingNodeIds, sortKey, sortDir]);

  const toggleSort = (key: DependencyListSort) => {
    if (sortKey === key) setSortDir((d) => (d === "asc" ? "desc" : "asc"));
    else {
      setSortKey(key);
      setSortDir("asc");
    }
  };

  const rootsById = useMemo(() => new Map((summary?.roots ?? []).map((r) => [r.rootId, r])), [summary?.roots]);

  if (!data) return null;

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
      <div className="min-h-0 flex-1 overflow-auto p-2">
        {nodes.length === 0 ? (
          <p className="px-2 py-6 text-center text-xs text-muted-foreground">No matching dependencies.</p>
        ) : (
          <table data-stack className="w-full border-collapse text-left text-xs">
            <thead className="sticky top-0 z-10 bg-background">
              <tr className="border-b border-border text-[10px] uppercase tracking-wide text-muted-foreground">
                {COLUMNS.map((c) => (
                  <th key={c.key} scope="col" className="px-2 py-1.5 font-semibold" aria-sort={sortKey === c.key ? (sortDir === "asc" ? "ascending" : "descending") : "none"}>
                    <button
                      type="button"
                      onClick={() => toggleSort(c.key)}
                      className="inline-flex items-center gap-1 rounded px-0.5 py-0.5 hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                    >
                      {c.label}
                      {sortKey === c.key ? (
                        sortDir === "asc" ? <ArrowUp className="size-3" /> : <ArrowDown className="size-3" />
                      ) : (
                        <ArrowUpDown className="size-3 opacity-50" />
                      )}
                    </button>
                  </th>
                ))}
                <th scope="col" className="px-2 py-1.5 font-semibold">Relationship</th>
                <th scope="col" className="px-2 py-1.5 font-semibold">Findings</th>
              </tr>
            </thead>
            <tbody>
              {nodes.map((node) => {
                const selected = node.instanceId === selectedNodeId;
                const sev = nodeFindingSeverity(findings, node.instanceId);
                const count = findingCountForNode(findings, node.instanceId);
                const root = rootsById.get(node.rootId);
                return (
                  <tr
                    key={node.instanceId}
                    onClick={() => selectNode(node.instanceId, { openInspector: true })}
                    className={cn(
                      "cursor-pointer border-b border-border/60 align-middle transition-colors hover:bg-accent/50",
                      selected && "bg-accent",
                    )}
                  >
                    <td data-label="Package" className="max-w-[220px] px-2 py-1.5">
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          selectNode(node.instanceId, { openInspector: true });
                        }}
                        title={`${nodeLabel(node)} · ${node.rootId}`}
                        className="flex min-w-0 max-w-full items-center gap-1.5 text-left font-medium text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                      >
                        <Boxes className="size-3.5 shrink-0 text-muted-foreground" />
                        <span className="truncate">{node.name}</span>
                      </button>
                    </td>
                    <td data-label="Version" className="px-2 py-1.5 font-mono text-[11px] text-muted-foreground">
                      {node.version || node.declaredRange || "Unresolved"}
                    </td>
                    <td data-label="Root" className="max-w-[160px] truncate px-2 py-1.5 text-[11px] text-muted-foreground" title={node.rootId}>
                      {root?.manifestPath || node.rootId}
                    </td>
                    <td data-label="Scope" className="px-2 py-1.5 text-[11px] text-muted-foreground">{node.scope || "unknown"}</td>
                    <td data-label="Status" className="px-2 py-1.5 text-[11px]">
                      <span className={node.status === "resolved" ? "text-success" : "text-warning"}>
                        {node.status === "resolved" ? "Resolved" : node.status === "declared" ? "Declared" : "Unresolved"}
                      </span>
                    </td>
                    <td data-label="Relationship" className="px-2 py-1.5 text-[11px] text-muted-foreground">
                      {node.direct ? "Direct" : "Transitive"}
                    </td>
                    <td data-label="Findings" className="px-2 py-1.5 text-[11px]">
                      {sev ? (
                        <span className={cn(
                          "inline-flex items-center gap-1",
                          sev === "critical" || sev === "high" ? "text-destructive" : sev === "moderate" || sev === "low" ? "text-warning" : "text-muted-foreground",
                        )}>
                          <ShieldAlert className="size-3" /> {severityLabel(sev)}{count > 1 ? ` ×${count}` : ""}
                        </span>
                      ) : (
                        <span className="text-muted-foreground">—</span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </div>
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-1 border-t border-border px-3 py-1 text-[10px] text-muted-foreground">
        <span>{nodes.length} package instances shown</span>
        <span>{data.coverage?.totalNodes ? `Graph total ${data.coverage.totalNodes} instances` : ""}</span>
      </div>
    </div>
  );
}
