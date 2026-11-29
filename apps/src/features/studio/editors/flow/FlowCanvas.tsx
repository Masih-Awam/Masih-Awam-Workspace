import { useEffect, useMemo, type DragEvent } from "react";
import {
  Background,
  Controls,
  MarkerType,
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
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { FlowNodeView, type FlowCanvasNode } from "./FlowNodeView";
import { ServiceConfigDialog } from "./ServiceConfigDialog";

const NODE_TYPES = { flow: FlowNodeView };

// Lines run in right angles and end in an arrowhead, as in a flowchart. Their color (black, or white in the
// dark theme) and thickness are set in index.css, which also thickens a selected line.
const EDGE_OPTIONS = {
  type: "smoothstep",
  markerEnd: { type: MarkerType.ArrowClosed, width: 18, height: 18, color: "var(--foreground)" },
} as const;

export function FlowCanvas({ project, action }: { project: Project; action: FlowElement }) {
  const dark = useIsDark();
  const { screenToFlowPosition } = useReactFlow();
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const selectedNodeId = useStudioStore((state) => state.selectedNodeId);
  const selectNode = useStudioStore((state) => state.selectNode);
  const configuring = useStudioStore((state) => state.configuringService);
  const setConfiguring = useStudioStore((state) => state.setConfiguringService);
  // The settings belong to the service that is open, so leaving it closes them.
  useEffect(() => () => setConfiguring(false), [action.id, setConfiguring]);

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
        selected: node.id === selectedNodeId,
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
    [action, nameables, selectedNodeId, invalidNodeIds],
  );

  const edges = useMemo<Edge[]>(() => {
    // Lines that would lie on top of each other bend at heights of their own.
    const bends = edgeBends(action);
    return action.edges.map((edge) => ({
      id: edge.id,
      type: "smoothstep",
      source: edge.from,
      sourceHandle: edge.port,
      target: edge.to,
      deletable: !isRequiredEdge(action, edge),
      ...(bends.has(edge.id) ? { pathOptions: { stepPosition: bends.get(edge.id) } } : {}),
    }));
  }, [action]);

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
    if (!nodesFor(action.kind, project.kind, !!owningBlock(action, project.elements)).some((def) => def.type === type)) return;
    const point = screenToFlowPosition({ x: event.clientX, y: event.clientY });
    const x = point.x - NODE_WIDTH / 2;
    const y = point.y - nodeHeight(type) / 2;
    update((current) => placeNode(current, type, x, y, nearestEdge(current, point)));
  };

  return (
    <>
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
      defaultEdgeOptions={EDGE_OPTIONS}
      // Delete removes the selected node or line. Backspace is for typing, so it does nothing here.
      deleteKeyCode="Delete"
      proOptions={{ hideAttribution: true }}
      minZoom={0.3}
      fitView
      fitViewOptions={{ maxZoom: 1, padding: 0.3 }}
    >
      <Background gap={20} size={1.2} />
      <Controls showInteractive={false} />
    </ReactFlow>
    {configuring && action.kind === "externalService" && (
      <ServiceConfigDialog project={project} service={action} onClose={() => setConfiguring(false)} />
    )}
    </>
  );
}
