import { useEffect, useMemo, useRef } from "react";
import {
  Background,
  Controls,
  MarkerType,
  ReactFlow,
  ReactFlowProvider,
  useReactFlow,
  type Edge,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { RefreshCw } from "lucide-react";
import { useIsDark } from "@/components/use-is-dark";
import { Button } from "@/components/ui/button";
import {
  filterDependencyNodes,
  layoutDependencyGraph,
  nodeFindingSeverity,
  type DependencyEdge,
  type DependencyNode,
} from "@/domain/dependency-graph";
import { cn } from "@/lib/utils";
import { useDependencyStore } from "@/store/dependency-store";
import { DependencyNodeView, type DependencyFlowNode } from "./DependencyNodeView";
import { findingsForCurrentSnapshot } from "./helpers";

const NODE_TYPES = { dependency: DependencyNodeView };

function DependencyGraphCanvas() {
  const dark = useIsDark();
  const { fitView } = useReactFlow();
  const summary = useDependencyStore((s) => s.summary);
  const graph = useDependencyStore((s) => s.graph);
  const explain = useDependencyStore((s) => s.explain);
  const selectedNodeId = useDependencyStore((s) => s.selectedNodeId);
  const query = useDependencyStore((s) => s.query);
  const filter = useDependencyStore((s) => s.filter);
  const scopeFilter = useDependencyStore((s) => s.scopeFilter);
  const rootId = useDependencyStore((s) => s.rootId);
  const audit = useDependencyStore((s) => s.audit);
  const lastKnownAudit = useDependencyStore((s) => s.lastKnownAudit);
  const projectId = useDependencyStore((s) => s.projectId);
  const loadGraph = useDependencyStore((s) => s.loadGraph);
  const selectNode = useDependencyStore((s) => s.selectNode);
  const graphLoading = useDependencyStore((s) => s.graphLoading);
  const graphRefreshing = useDependencyStore((s) => s.graphRefreshing);
  const graphHasMore = useDependencyStore((s) => s.graphHasMore);
  const graphNextCursor = useDependencyStore((s) => s.graphNextCursor);
  const graphFocusNodeId = useDependencyStore((s) => s.graphFocusNodeId);

  const data = graph ?? summary;
  const { findings, isLastKnown } = findingsForCurrentSnapshot(summary, audit, lastKnownAudit);

  const { includedNodes, includedEdges, pathPairs, highlightIds, primaryPath } = useMemo(() => {
    const allNodes = data?.nodes ?? [];
    const allEdges = data?.edges ?? [];
    const findingNodeIds = new Set<string>();
    for (const f of findings) for (const inst of f.instances) findingNodeIds.add(inst.nodeId);
    const explainMatches = Boolean(explain && explain.nodeId === selectedNodeId);
    const preserve = new Set<string>();
    if (explainMatches) {
      for (const p of explain!.paths) p.nodeIds.forEach((id) => preserve.add(id));
      for (const p of explain!.impact) p.nodeIds.forEach((id) => preserve.add(id));
      if (selectedNodeId) preserve.add(selectedNodeId);
    }
    const filtered = filterDependencyNodes(allNodes, {
      rootId,
      query,
      filter,
      scope: scopeFilter,
      findingNodeIds,
      preserveNodeIds: filter === "findings" || filter !== "all" ? preserve : undefined,
    });
    const rootNodes = allNodes.filter((n) => n.category === "root");
    const includeMap = new Map<string, DependencyNode>();
    for (const n of filtered) includeMap.set(n.instanceId, n);
    for (const n of rootNodes) includeMap.set(n.instanceId, n);
    for (const id of preserve) {
      if (filter === "findings" || filter !== "all") {
        const found = allNodes.find((n) => n.instanceId === id);
        if (found) includeMap.set(found.instanceId, found);
      }
    }
    if (selectedNodeId && !includeMap.has(selectedNodeId) && filter === "all") {
      const found = allNodes.find((n) => n.instanceId === selectedNodeId);
      if (found) includeMap.set(found.instanceId, found);
    }
    const nodes = [...includeMap.values()];
    const idSet = new Set(nodes.map((n) => n.instanceId));
    const edges = allEdges.filter((e) => idSet.has(e.fromId) && idSet.has(e.toId));
    const pairs = new Set<string>();
    const highlighted = new Set<string>();
    let firstPath: string[] = [];
    if (explainMatches) {
      if (selectedNodeId) highlighted.add(selectedNodeId);
      for (const p of explain!.paths) {
        if (firstPath.length === 0) firstPath = p.nodeIds;
        p.nodeIds.forEach((id) => highlighted.add(id));
        for (let i = 0; i + 1 < p.nodeIds.length; i++) pairs.add(`${p.nodeIds[i]}->${p.nodeIds[i + 1]}`);
      }
      for (const p of explain!.impact) {
        p.nodeIds.forEach((id) => highlighted.add(id));
        for (let i = 0; i + 1 < p.nodeIds.length; i++) pairs.add(`${p.nodeIds[i]}->${p.nodeIds[i + 1]}`);
      }
      for (const child of explain!.children) {
        highlighted.add(child.instanceId);
        pairs.add(`${selectedNodeId}->${child.instanceId}`);
      }
      for (const parent of explain!.parents) {
        highlighted.add(parent.instanceId);
        pairs.add(`${parent.instanceId}->${selectedNodeId}`);
      }
    }
    return {
      includedNodes: nodes,
      includedEdges: edges,
      pathPairs: pairs,
      highlightIds: highlighted,
      primaryPath: firstPath,
    };
  }, [data?.nodes, data?.edges, findings, rootId, query, filter, scopeFilter, explain, selectedNodeId]);

  const layout = useMemo(
    () => layoutDependencyGraph(includedNodes, includedEdges),
    [includedNodes, includedEdges],
  );

  const flowNodes = useMemo<DependencyFlowNode[]>(() => {
    const dimActive = Boolean(explain && explain.nodeId === selectedNodeId && (explain.paths.length > 0 || explain.impact.length > 0 || explain.parents.length > 0 || explain.children.length > 0));
    return layout.nodes.map((p) => {
      const severity = nodeFindingSeverity(findings, p.node.instanceId);
      return {
        id: p.id,
        type: "dependency" as const,
        position: { x: p.x, y: p.y },
        data: {
          node: p.node,
          inCycle: p.inCycle,
          severity,
          dimmed: dimActive && !highlightIds.has(p.id),
          highlighted: highlightIds.has(p.id) && p.id !== selectedNodeId,
        },
        selected: p.id === selectedNodeId,
        draggable: false,
        connectable: false,
        deletable: false,
        selectable: true,
        style: { width: 184 },
        ariaLabel: `${p.node.name} ${p.node.version || "unresolved"}`,
      };
    });
  }, [layout.nodes, findings, explain, selectedNodeId, highlightIds]);

  const flowEdges = useMemo<Edge[]>(() => {
    const dimActive = Boolean(explain && explain.nodeId === selectedNodeId && pathPairs.size > 0);
    const nodeById = new Map(includedNodes.map((n) => [n.instanceId, n]));
    return includedEdges.map((e, idx) => {
      const key = `${e.fromId}->${e.toId}`;
      const highlighted = pathPairs.has(key);
      const dashed = ((e.kind === "optional" || e.kind === "peer") || Boolean(e.conditions)) && Boolean(e.evidence);
      const dim = dimActive && !highlighted;
      const stroke = highlighted ? "var(--ring)" : "var(--muted-foreground)";
      const fromName = nodeById.get(e.fromId)?.name ?? e.fromId;
      const toName = nodeById.get(e.toId)?.name ?? e.toId;
      return {
        id: `${e.fromId}->${e.toId}:${e.kind}:${idx}`,
        source: e.fromId,
        target: e.toId,
        type: "default",
        animated: false,
        selectable: false,
        focusable: false,
        deletable: false,
        ariaLabel: `${fromName} depends on ${toName} (${e.kind}${e.requirement ? `, ${e.requirement}` : ""})`,
        style: {
          stroke,
          strokeWidth: highlighted ? 2.25 : 1.5,
          strokeDasharray: dashed ? "5 4" : undefined,
          opacity: dim ? 0.22 : 1,
        },
        markerEnd: {
          type: MarkerType.ArrowClosed,
          width: 16,
          height: 16,
          color: stroke,
        },
      };
    });
  }, [includedEdges, includedNodes, pathPairs, explain, selectedNodeId]);

  const layoutSignature = useMemo(
    () => layout.nodes.map((p) => `${p.id}:${p.x}:${p.y}`).join("|"),
    [layout.nodes],
  );
  const previousLayoutRef = useRef("");
  useEffect(() => {
    if (!layoutSignature || previousLayoutRef.current === layoutSignature) return;
    previousLayoutRef.current = layoutSignature;
    const raf = requestAnimationFrame(() => void fitView({ padding: 0.2, maxZoom: 1, duration: 180 }));
    return () => cancelAnimationFrame(raf);
  }, [layoutSignature, fitView]);

  const totalCount = data?.coverage.totalNodes || data?.nodes.length || 0;
  const shownCount = includedNodes.length;
  const hiddenCount = Math.max(0, totalCount - (data?.nodes.length ?? 0));

  const expandOneHop = () => {
    if (!summary || !selectedNodeId) return;
    void loadGraph(projectId || summary.projectId, summary.revision, { nodeId: selectedNodeId, depth: 2, force: true });
  };
  const showFullGraph = () => {
    if (!summary) return;
    void loadGraph(projectId || summary.projectId, summary.revision, { force: true });
  };
  const loadMore = () => {
    if (!summary) return;
    const cursor = Number(graphNextCursor || (data?.coverage.page ?? 1) + 1);
    void loadGraph(projectId || summary.projectId, summary.revision, { cursor, append: true });
  };

  return (
    <div className="relative min-h-0 min-w-0 flex-1 bg-background">
      <ReactFlow
        nodes={flowNodes}
        edges={flowEdges}
        nodeTypes={NODE_TYPES}
        onNodeClick={(_event, node) => selectNode(node.id, { openInspector: true })}
        onPaneClick={() => selectNode(null)}
        nodesDraggable={false}
        nodesConnectable={false}
        nodesFocusable={true}
        edgesFocusable={false}
        elementsSelectable={true}
        deleteKeyCode={null}
        multiSelectionKeyCode={null}
        selectNodesOnDrag={false}
        panOnDrag={true}
        zoomOnDoubleClick={false}
        colorMode={dark ? "dark" : "light"}
        defaultEdgeOptions={{ type: "default" }}
        proOptions={{ hideAttribution: true }}
        minZoom={0.2}
        maxZoom={1.6}
        fitView
        fitViewOptions={{ maxZoom: 1, padding: 0.2 }}
        aria-label="Dependency graph canvas"
      >
        <Background
          gap={24}
          size={1.2}
          color={dark ? "rgba(117, 227, 183, 0.2)" : "rgba(13, 122, 86, 0.2)"}
        />
        <Controls showInteractive={false} position="bottom-left" />
      </ReactFlow>

      <div className="pointer-events-none absolute top-2 left-2 z-10 flex max-w-[calc(100%-1rem)] flex-wrap items-center gap-1.5 rounded-md border border-border bg-card/95 px-2 py-1 text-[10px] text-muted-foreground shadow-xs">
        <span className="pointer-events-auto">
          Showing {shownCount} of {totalCount} nodes
          {hiddenCount > 0 ? ` · ${hiddenCount} not loaded` : ""}
          {isLastKnown ? " · last known findings" : ""}
        </span>
        {graphRefreshing ? (
          <span className="inline-flex items-center gap-1 text-warning">
            <RefreshCw className="size-3 animate-spin" /> Refreshing...
          </span>
        ) : null}
        {graphFocusNodeId ? (
          <Button type="button" size="xs" variant="outline" className="pointer-events-auto h-5 px-1.5 text-[10px]" onClick={showFullGraph}>
            Show full graph
          </Button>
        ) : selectedNodeId ? (
          <Button type="button" size="xs" variant="outline" className="pointer-events-auto h-5 px-1.5 text-[10px]" onClick={expandOneHop}>
            Expand one hop
          </Button>
        ) : null}
        {graphHasMore || data?.coverage.hasMore ? (
          <Button type="button" size="xs" variant="outline" className="pointer-events-auto h-5 px-1.5 text-[10px]" disabled={graphRefreshing} onClick={loadMore}>
            Load more
          </Button>
        ) : null}
      </div>

      {primaryPath.length > 1 ? (
        <div className="pointer-events-none absolute top-11 right-2 left-2 z-10 rounded-md border border-border bg-card/95 px-2 py-1 text-[10px] text-muted-foreground shadow-xs sm:top-2 sm:left-auto sm:max-w-[46%]">
          <span className="font-medium text-foreground">Selected path</span>{" "}
          <span className="break-words">
            {primaryPath.map((id) => includedNodes.find((n) => n.instanceId === id)?.name ?? id).join(" → ")}
          </span>
        </div>
      ) : null}

      <div className="pointer-events-none absolute bottom-3 left-14 z-10 hidden flex-wrap items-center gap-2 rounded-md border border-border bg-card/95 px-2 py-1 text-[10px] text-muted-foreground shadow-xs sm:flex">
        <span className="inline-flex items-center gap-1">
          <span className="inline-block h-px w-5 bg-muted-foreground" /> Required
        </span>
        <span className="inline-flex items-center gap-1">
          <span className="inline-block w-5 border-t border-dashed border-muted-foreground" /> Optional / conditional / peer (with evidence)
        </span>
        {layout.cycles.length > 0 ? (
          <span title={layout.cycles.map((c) => c.join(" ↔ ")).join("; ")}>
            Cycles: {layout.cycles.length}
          </span>
        ) : null}
      </div>

      {graphLoading ? (
        <div className="pointer-events-none absolute inset-0 z-20 flex items-center justify-center bg-background/40">
          <span className="rounded-md border border-border bg-card px-3 py-1.5 text-xs text-muted-foreground shadow-xs" role="status">
            Loading dependencies...
          </span>
        </div>
      ) : null}

      {includedNodes.length === 0 ? (
        <div className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center p-6 text-center text-xs text-muted-foreground">
          <span className={cn("rounded-md border border-border bg-card px-3 py-2")}>No matching dependencies in this graph filter.</span>
        </div>
      ) : null}
    </div>
  );
}

export function DependencyGraphView() {
  return (
    <ReactFlowProvider>
      <DependencyGraphCanvas />
    </ReactFlowProvider>
  );
}

export type { DependencyEdge };
