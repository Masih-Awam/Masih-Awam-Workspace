import { useMemo, type DragEvent } from "react";
import {
  Background,
  Controls,
  ReactFlow,
  useReactFlow,
  type Edge,
  type OnConnect,
  type OnEdgesChange,
  type OnNodesChange,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { useIsDark } from "@/components/use-is-dark";
import {
  nodeTarget,
  nodesFor,
  NODE_DRAG_TYPE,
  NODE_HEIGHT,
  NODE_WIDTH,
  addNode,
  connect,
  describeNode,
  insertOnEdge,
  moveNode,
  nearestEdge,
  removeEdge,
  removeNode,
} from "@/domain/flow";
import type { NodeType, FlowElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { elementsFor } from "@/domain/sharing";
import { tabOfKind } from "@/domain/tree";
import { validateProject } from "@/domain/validate";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { FlowNodeView, type FlowCanvasNode } from "./FlowNodeView";

const NODE_TYPES = { flow: FlowNodeView };

export function FlowCanvas({ project, action }: { project: Project; action: FlowElement }) {
  const dark = useIsDark();
  const { screenToFlowPosition } = useReactFlow();
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const selectedNodeId = useStudioStore((state) => state.selectedNodeId);
  const selectNode = useStudioStore((state) => state.selectNode);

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
  // Double-clicking a node goes to what it uses: the variable, action, table, or exception behind it.
  const openTarget = (nodeId: string) => {
    const node = action.nodes.find((entry) => entry.id === nodeId);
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
        selected: node.id === selectedNodeId,
        deletable: node.type !== "start",
        data: {
          type: node.type,
          name: node.name,
          detail: describeNode(node, nameables),
          invalid: invalidNodeIds.has(node.id),
        },
      })),
    [action.nodes, nameables, selectedNodeId, invalidNodeIds],
  );

  const edges = useMemo<Edge[]>(
    () =>
      action.edges.map((edge) => ({
        id: edge.id,
        source: edge.from,
        sourceHandle: edge.port,
        target: edge.to,
      })),
    [action.edges],
  );

  const onNodesChange: OnNodesChange<FlowCanvasNode> = (changes) => {
    for (const change of changes) {
      if (change.type === "position" && change.position) {
        const { id, position } = change;
        update((current) => moveNode(current, id, position.x, position.y));
      } else if (change.type === "remove") {
        const { id } = change;
        update((current) => removeNode(current, id));
      }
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
    if (!nodesFor(action.kind).some((def) => def.type === type)) return;
    const point = screenToFlowPosition({ x: event.clientX, y: event.clientY });
    const x = point.x - NODE_WIDTH / 2;
    const y = point.y - NODE_HEIGHT / 2;
    update((current) => {
      const edgeId = nearestEdge(current, point);
      return edgeId ? insertOnEdge(current, edgeId, type, x, y) : addNode(current, type, x, y);
    });
  };

  return (
    <ReactFlow
      nodes={nodes}
      edges={edges}
      nodeTypes={NODE_TYPES}
      onNodesChange={onNodesChange}
      onEdgesChange={onEdgesChange}
      onConnect={onConnect}
      onNodeClick={(_, node) => selectNode(node.id)}
      onNodeDoubleClick={(_, node) => openTarget(node.id)}
      onPaneClick={() => selectNode(null)}
      onDragOver={(event) => event.preventDefault()}
      onDrop={onDrop}
      colorMode={dark ? "dark" : "light"}
      proOptions={{ hideAttribution: true }}
      fitView
    >
      <Background />
      <Controls showInteractive={false} />
    </ReactFlow>
  );
}
