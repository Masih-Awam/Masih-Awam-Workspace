import { useCallback, useEffect, useMemo, useState, type DragEvent } from "react";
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
import {
  NODE_DRAG_TYPE,
  connect,
  describeNode,
  moveNode,
  nearestEdge,
  nodeTarget,
  nodesFor,
  placeNode,
  portLabel,
  portsOf,
  removeEdge,
  removeNode,
} from "@/domain/flow";
import type { NodeType, WorkflowElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { elementsFor } from "@/domain/sharing";
import { tabOfKind } from "@/domain/tree";
import { validateProject } from "@/domain/validate";
import {
  WORKFLOW_CARD_HEIGHT,
  WORKFLOW_CARD_WIDTH,
  appendWorkflowStep,
  computeWorkflowEdgeRoutes,
  type WorkflowDirection,
} from "@/domain/workflows";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { CanvasControls } from "../CanvasControls";
import { useAltBypassSnap, useCtrlModifier } from "../use-alt-bypass-snap";
import { WorkflowEdgeView, type WorkflowCanvasEdge } from "./WorkflowEdgeView";
import { WorkflowNodeView, type WorkflowCanvasNode } from "./WorkflowNodeView";

const NODE_TYPES = { workflow: WorkflowNodeView };
const EDGE_TYPES = { workflow: WorkflowEdgeView };

const EDGE_OPTIONS = {
  type: "workflow",
  markerEnd: { type: MarkerType.ArrowClosed, width: 16, height: 16, color: "var(--muted-foreground)" },
} as const;

export function WorkflowCanvas({
  project,
  workflow,
  direction,
  layoutVersion = 0,
}: {
  project: Project;
  workflow: WorkflowElement;
  direction: WorkflowDirection;
  layoutVersion?: number;
}) {
  const dark = useIsDark();
  const { screenToFlowPosition, fitView } = useReactFlow();
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const selectedNodeId = useStudioStore((state) => state.selectedNodeId);
  const selectNode = useStudioStore((state) => state.selectNode);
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

  useEffect(() => {
    if (layoutVersion <= 0) return;
    const raf = requestAnimationFrame(() => void fitView({ maxZoom: 1, padding: 0.25, duration: 200 }));
    return () => cancelAnimationFrame(raf);
  }, [layoutVersion, fitView]);

  const update = useCallback(
    (change: (current: WorkflowElement) => WorkflowElement) =>
      updateElement<WorkflowElement>(project.id, workflow.id, change),
    [updateElement, project.id, workflow.id],
  );

  const handleQuickAdd = useCallback(
    (fromNodeId: string, port: string, nextType: NodeType) => {
      let createdId = "";
      update((current) => {
        const res = appendWorkflowStep(current, fromNodeId, port, nextType, direction, gridSize);
        createdId = res.nodeId;
        return res.workflow;
      });
      if (createdId) selectNode(createdId);
    },
    [update, direction, gridSize, selectNode],
  );

  const invalidNodeIds = useMemo(
    () =>
      new Set(
        validateProject(project, projects)
          .filter((issue) => issue.severity === "error" && issue.elementId === workflow.id && issue.nodeId)
          .map((issue) => issue.nodeId),
      ),
    [project, projects, workflow.id],
  );

  const openTarget = (nodeId: string) => {
    const node = workflow.nodes.find((entry) => entry.id === nodeId);
    const target = node && nodeTarget(node, project.elements);
    const element = target && project.elements.find((entry) => entry.id === target.elementId);
    if (!target || !element) return;
    const tab = tabOfKind(element.kind, project.kind);
    if (tab) setTab(tab);
    openElement(target.elementId);
    focusVariable(target.focusId ?? null);
  };

  const nameables = useMemo(() => elementsFor(project, projects), [project, projects]);

  const nodes = useMemo<WorkflowCanvasNode[]>(() => {
    const roleMap = new Map(
      project.elements.filter((entry) => entry.kind === "role").map((entry) => [entry.id, entry.name]),
    );
    const connectedPorts = new Set(workflow.edges.map((edge) => `${edge.from}:${edge.port}`));
    const inputNames = workflow.inputs.map((param) => param.name);

    return workflow.nodes.map((node) => ({
      id: node.id,
      type: "workflow",
      position: { x: node.x, y: node.y },
      selected: selectedIds.size > 0 ? selectedIds.has(node.id) : node.id === selectedNodeId,
      deletable: node.type !== "start",
      data: {
        type: node.type,
        name: node.name,
        detail: describeNode(node, nameables, workflow),
        props: node.props,
        invalid: invalidNodeIds.has(node.id),
        direction,
        ports: portsOf(node).map((port) => ({
          id: port,
          label: portLabel(node, port),
          connected: connectedPorts.has(`${node.id}:${port}`),
        })),
        roleName: node.props.roleId ? roleMap.get(node.props.roleId) : undefined,
        inputNames: node.type === "start" ? inputNames : undefined,
        onQuickAdd: handleQuickAdd,
      },
    }));
  }, [
    workflow,
    project.elements,
    nameables,
    selectedIds,
    selectedNodeId,
    invalidNodeIds,
    direction,
    handleQuickAdd,
  ]);

  const edges = useMemo<WorkflowCanvasEdge[]>(() => {
    const routes = computeWorkflowEdgeRoutes(workflow, direction);
    return workflow.edges.map((edge) => {
      const route = routes.get(edge.id);
      return {
        id: edge.id,
        type: "workflow",
        source: edge.from,
        sourceHandle: edge.port,
        target: edge.to,
        data: {
          port: edge.port,
          stepPosition: route?.stepPosition,
          centerX: route?.centerX,
          centerY: route?.centerY,
          points: route?.points,
        },
      };
    });
  }, [workflow, direction]);

  const onNodesChange: OnNodesChange<WorkflowCanvasNode> = (changes) => {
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
        update((current) => removeEdge(current, change.id));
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
    if (!nodesFor("workflow", project.kind, false).some((def) => def.type === type)) return;
    const point = screenToFlowPosition({ x: event.clientX, y: event.clientY });
    const rawX = point.x - WORKFLOW_CARD_WIDTH / 2;
    const rawY = point.y - WORKFLOW_CARD_HEIGHT / 2;
    const { x, y } = event.altKey ? { x: rawX, y: rawY } : snapPoint(rawX, rawY, gridSize);
    update((current) => placeNode(current, type, x, y, nearestEdge(current, point)));
  };

  return (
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
      deleteKeyCode="Delete"
      proOptions={{ hideAttribution: true }}
      minZoom={0.25}
      fitView
      fitViewOptions={{ maxZoom: 1, padding: 0.25 }}
    >
      <Background
        gap={gridSize}
        size={gridSize >= 24 ? 1.5 : 1.2}
        color={dark ? "rgba(117, 227, 183, 0.2)" : "rgba(13, 122, 86, 0.2)"}
      />
      <CanvasControls effectiveMode={effectiveMode} />
    </ReactFlow>
  );
}
