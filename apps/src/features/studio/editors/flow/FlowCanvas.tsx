import { useEffect, useMemo, useState, type DragEvent } from "react";
import {
  Background,
  MarkerType,
  ReactFlow,
  SelectionMode,
  useReactFlow,
  type OnConnect,
  type OnEdgesChange,
  type OnNodesChange,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { useIsDark } from "@/components/use-is-dark";
import { snapPoint } from "@/domain/canvas-grid";
import { CanvasControls } from "../CanvasControls";
import { useAltBypassSnap, useCtrlModifier } from "../use-alt-bypass-snap";
import {
  nodeTarget,
  nodesFor,
  NODE_DRAG_TYPE,
  NODE_WIDTH,
  connect,
  describeNode,
  edgeBends,
  isRepositoryExceptionNode,
  isRequiredEdge,
  isServiceNode,
  moveNode,
  nodeHeight,
  nearestEdge,
  owningBlock,
  portLabel,
  portsOf,
  placeNode,
  removeEdge,
  removeNode,
} from "@/domain/flow";
import type { NodeType, FlowElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { elementsFor } from "@/domain/sharing";
import { tabOfKind } from "@/domain/tree";
import { validateProject } from "@/domain/validate";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { flowBackEdgeCenters } from "@/domain/flow-layout";
import { FlowEdgeView, type FlowCanvasEdge } from "./FlowEdgeView";
import { FlowNodeView, type FlowCanvasNode } from "./FlowNodeView";
import { ServiceConfigDialog } from "./ServiceConfigDialog";

const NODE_TYPES = { flow: FlowNodeView };
const EDGE_TYPES = { flow: FlowEdgeView };

// Lines run in right angles and end in an arrowhead, as in a flowchart. Their color (black, or white in the
// dark theme) and thickness are set in index.css, which also thickens a selected line.
const EDGE_OPTIONS = {
  type: "flow",
  markerEnd: { type: MarkerType.ArrowClosed, width: 18, height: 18, color: "var(--muted-foreground)" },
} as const;

export function FlowCanvas({ project, action, layoutVersion = 0 }: { project: Project; action: FlowElement; layoutVersion?: number }) {
  const dark = useIsDark();
  const { screenToFlowPosition, fitView } = useReactFlow();
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const selectedNodeId = useStudioStore((state) => state.selectedNodeId);
  const selectNode = useStudioStore((state) => state.selectNode);
  const configuring = useStudioStore((state) => state.configuringService);
  const setConfiguring = useStudioStore((state) => state.setConfiguringService);
  // The settings belong to the service that is open, so leaving it closes them.
  useEffect(() => () => setConfiguring(false), [action.id, setConfiguring]);
  useEffect(() => {
    if (layoutVersion <= 0) return;
    const raf = requestAnimationFrame(() => void fitView({ maxZoom: 1, padding: 0.3, duration: 200 }));
    return () => cancelAnimationFrame(raf);
  }, [layoutVersion, fitView]);

  const update = (change: (a: FlowElement) => FlowElement) =>
    updateElement<FlowElement>(project.id, action.id, change);

  const invalidNodeIds = useMemo(
    () =>
      new Set(
        validateProject(project, projects)
          .filter((issue) => issue.severity === "error" && issue.elementId === action.id && issue.nodeId)
          .map((issue) => issue.nodeId),
      ),
    [project, projects, action.id],
  );

  const openElement = useStudioStore((state) => state.openElement);
  const setTab = useStudioStore((state) => state.setTab);
  const focusVariable = useStudioStore((state) => state.focusVariable);
  const gridSize = useStudioStore((state) => state.canvasGridSize);
  const bypassSnap = useAltBypassSnap();
  const canvasMode = useStudioStore((state) => state.canvasMode);
  const ctrlHeld = useCtrlModifier();
  const effectiveMode = ctrlHeld ? (canvasMode === "pan" ? "select" : "pan") : canvasMode;
  const isSelectMode = effectiveMode === "select";
  const [selectedIds, setSelectedIds] = useState<ReadonlySet<string>>(new Set());
  // Double-clicking a node goes to what it uses: the variable, action, or table behind it.
  // A service's protocol node has nothing behind it but its own settings.
  const openTarget = (nodeId: string) => {
    const node = action.nodes.find((entry) => entry.id === nodeId);
    if (node && isServiceNode(node)) {
      setConfiguring(true);
      return;
    }
    const target = node && nodeTarget(node, project.elements);
    const element = target && project.elements.find((entry) => entry.id === target.elementId);
    if (!target || !element) return;
    const tab = tabOfKind(element.kind, project.kind);
    if (tab) setTab(tab);
    openElement(target.elementId);
    focusVariable(target.focusId ?? null);
  };

  const nameables = useMemo(() => elementsFor(project, projects), [project, projects]);

  const nodes = useMemo<FlowCanvasNode[]>(
    () =>
      action.nodes.map((node) => ({
        id: node.id,
        type: "flow",
        position: { x: node.x, y: node.y },
        selected: selectedIds.size > 0 ? selectedIds.has(node.id) : node.id === selectedNodeId,
        deletable: node.type !== "start" && !isRepositoryExceptionNode(action, node.type),
        data: {
          type: node.type,
          name: node.name,
          detail: describeNode(node, nameables, action),
          invalid: invalidNodeIds.has(node.id),
          flipped: node.flipped === true,
          ports: portsOf(node).map((port) => ({ id: port, label: portLabel(node, port) })),
        },
      })),
    [action, nameables, selectedIds, selectedNodeId, invalidNodeIds],
  );

  const edges = useMemo<FlowCanvasEdge[]>(() => {
    // Lines that would lie on top of each other bend at heights of their own, and back-edges route outside loops.
    const bends = edgeBends(action);
    const backCenters = flowBackEdgeCenters(action);
    return action.edges.map((edge) => ({
      id: edge.id,
      type: "flow",
      source: edge.from,
      sourceHandle: edge.port,
      target: edge.to,
      deletable: !isRequiredEdge(action, edge),
      data: {
        ...(bends.has(edge.id) ? { stepPosition: bends.get(edge.id) } : {}),
        ...(backCenters.has(edge.id) ? { centerX: backCenters.get(edge.id) } : {}),
      },
    }));
  }, [action]);

  const onNodesChange: OnNodesChange<FlowCanvasNode> = (changes) => {
    const positionUpdates: { id: string; x: number; y: number }[] = [];
    const removedIds: string[] = [];
    const selectionAdds: string[] = [];
    const selectionRemoves: string[] = [];

    for (const change of changes) {
      if (change.type === "position" && change.position) {
        positionUpdates.push({ id: change.id, x: change.position.x, y: change.position.y });
      } else if (change.type === "remove") {
        removedIds.push(change.id);
      } else if (change.type === "select") {
        if (change.selected) selectionAdds.push(change.id);
        else selectionRemoves.push(change.id);
      }
    }

    if (positionUpdates.length > 0 || removedIds.length > 0) {
      update((current) => {
        let next = current;
        for (const pos of positionUpdates) next = moveNode(next, pos.id, pos.x, pos.y);
        for (const id of removedIds) next = removeNode(next, id);
        return next;
      });
    }

    if (selectionAdds.length > 0 || selectionRemoves.length > 0) {
      const next = new Set(selectedIds);
      for (const id of selectionRemoves) next.delete(id);
      for (const id of selectionAdds) next.add(id);
      setSelectedIds(next);
      if (next.size === 1) selectNode([...next][0]);
      else if (next.size === 0) selectNode(null);
    }
  };

  const onEdgesChange: OnEdgesChange = (changes) => {
    for (const change of changes) {
      if (change.type === "remove") {
        const { id } = change;
        update((current) => removeEdge(current, id));
      }
    }
  };

  const onConnect: OnConnect = ({ source, sourceHandle, target }) => {
    if (source && target && sourceHandle) {
      update((current) => connect(current, source, sourceHandle, target));
    }
  };

  const onDrop = (event: DragEvent) => {
    event.preventDefault();
    const type = event.dataTransfer.getData(NODE_DRAG_TYPE) as NodeType;
    // A node the toolbox does not offer for this kind of action cannot be dropped either.
    if (!nodesFor(action.kind, project.kind, !!owningBlock(action, project.elements)).some((def) => def.type === type)) return;
    const point = screenToFlowPosition({ x: event.clientX, y: event.clientY });
    const rawX = point.x - NODE_WIDTH / 2;
    const rawY = point.y - nodeHeight(type) / 2;
    const { x, y } = event.altKey ? { x: rawX, y: rawY } : snapPoint(rawX, rawY, gridSize);
    update((current) => placeNode(current, type, x, y, nearestEdge(current, point)));
  };

  return (
    <>
    <ReactFlow
      nodes={nodes}
      edges={edges}
      nodeTypes={NODE_TYPES}
      edgeTypes={EDGE_TYPES}
      onNodesChange={onNodesChange}
      onEdgesChange={onEdgesChange}
      onConnect={onConnect}
      onNodeClick={(event, node) => {
        if (!event.ctrlKey && !event.metaKey && !event.shiftKey) selectNode(node.id);
      }}
      onNodeDoubleClick={(_, node) => openTarget(node.id)}
      onPaneClick={() => selectNode(null)}
      onDragOver={(event) => event.preventDefault()}
      onDrop={onDrop}
      colorMode={dark ? "dark" : "light"}
      defaultEdgeOptions={EDGE_OPTIONS}
      snapToGrid={!bypassSnap}
      snapGrid={[gridSize, gridSize]}
      selectionKeyCode={null}
      selectionOnDrag={isSelectMode}
      panOnDrag={isSelectMode ? [1, 2] : true}
      multiSelectionKeyCode={["Control", "Meta", "Shift"]}
      selectionMode={SelectionMode.Partial}
      // Delete removes the selected node or line. Backspace is for typing, so it does nothing here.
      deleteKeyCode="Delete"
      proOptions={{ hideAttribution: true }}
      minZoom={0.3}
      fitView
      fitViewOptions={{ maxZoom: 1, padding: 0.3 }}
    >
      <Background
        gap={gridSize}
        size={gridSize >= 24 ? 1.5 : 1.2}
        color={dark ? "rgba(117, 227, 183, 0.2)" : "rgba(13, 122, 86, 0.2)"}
      />
      <CanvasControls effectiveMode={effectiveMode} />
    </ReactFlow>
    {configuring && action.kind === "externalService" && (
      <ServiceConfigDialog project={project} service={action} onClose={() => setConfiguring(false)} />
    )}
    </>
  );
}
