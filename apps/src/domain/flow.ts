import { createId, uniqueName } from "./ids";
import { retype } from "./types";
import type {
  Assignment,
  FlowNode,
  FlowKind,
  ModelElement,
  NodeType,
  Parameter,
  ParameterGroup,
  ParameterOwner,
  FlowElement,
  TypeRef,
} from "./model";

type FieldKind =
  | "expression"
  | "text"
  | "serverAction"
  | "repositoryAction"
  | "externalService"
  | "externalOperation"
  | "entity"
  | "entityAction"
  | "exception"
  | "assignments";

export interface FieldDef {
  key: string;
  label: string;
  kind: FieldKind;
}

export interface NodeDef {
  type: NodeType;
  label: string;
  group: "Control" | "Data" | "Logic" | "Other";
  /** Output ports, in display order. */
  ports: readonly string[];
  hasInput: boolean;
  fields: readonly FieldDef[];
  /** Whether the node can be dragged from the toolbox. */
  inPalette: boolean;
  /** The kinds of action this node may appear in. Logic and data access are kept apart. */
  layers: readonly FlowKind[];
}

const BOTH: readonly FlowKind[] = ["serverAction", "repositoryAction"];
const LOGIC_ONLY: readonly FlowKind[] = ["serverAction"];
const DATA_ONLY: readonly FlowKind[] = ["repositoryAction"];

export const PORT_LABELS: Record<string, string> = {
  out: "",
  true: "True",
  false: "False",
  each: "Each",
  done: "Done",
};

export const NODE_DEFS: Record<NodeType, NodeDef> = {
  start: { type: "start", label: "Start", group: "Control", ports: ["out"], hasInput: false, fields: [], inPalette: false, layers: BOTH },
  end: { type: "end", label: "End", group: "Control", ports: [], hasInput: true, fields: [], inPalette: true, layers: BOTH },
  if: {
    type: "if",
    label: "If",
    group: "Control",
    ports: ["true", "false"],
    hasInput: true,
    fields: [{ key: "condition", label: "Condition", kind: "expression" }],
    inPalette: true,
    layers: BOTH,
  },
  forEach: {
    type: "forEach",
    label: "For Each",
    group: "Control",
    ports: ["each", "done"],
    hasInput: true,
    fields: [{ key: "source", label: "Record List", kind: "expression" }],
    inPalette: true,
    layers: BOTH,
  },
  assign: {
    type: "assign",
    label: "Assign",
    group: "Data",
    ports: ["out"],
    hasInput: true,
    fields: [{ key: "assignments", label: "Assignments", kind: "assignments" }],
    inPalette: true,
    layers: BOTH,
  },
  entityAction: {
    type: "entityAction",
    label: "Table Action",
    group: "Data",
    ports: ["out"],
    hasInput: true,
    fields: [
      { key: "entityId", label: "Table", kind: "entity" },
      { key: "action", label: "Action", kind: "entityAction" },
      { key: "filter", label: "Record filter", kind: "expression" },
      { key: "values", label: "Values to set", kind: "expression" },
    ],
    inPalette: true,
    layers: DATA_ONLY,
  },
  runServerAction: {
    type: "runServerAction",
    label: "Run Server Action",
    group: "Logic",
    ports: ["out"],
    hasInput: true,
    fields: [{ key: "actionId", label: "Action", kind: "serverAction" }],
    inPalette: true,
    layers: LOGIC_ONLY,
  },
  runRepositoryAction: {
    type: "runRepositoryAction",
    label: "Run Repository Action",
    group: "Logic",
    ports: ["out"],
    hasInput: true,
    fields: [{ key: "actionId", label: "Action", kind: "repositoryAction" }],
    inPalette: true,
    layers: LOGIC_ONLY,
  },
  callExternalService: {
    type: "callExternalService",
    label: "Call External Service",
    group: "Data",
    ports: ["out"],
    hasInput: true,
    fields: [
      { key: "serviceId", label: "Service", kind: "externalService" },
      { key: "operationId", label: "Operation", kind: "externalOperation" },
    ],
    inPalette: true,
    layers: DATA_ONLY,
  },
  raiseException: {
    type: "raiseException",
    label: "Raise Exception",
    group: "Control",
    ports: [],
    hasInput: true,
    fields: [
      { key: "exceptionId", label: "Exception", kind: "exception" },
      { key: "message", label: "Message", kind: "expression" },
    ],
    inPalette: true,
    layers: BOTH,
  },
  comment: {
    type: "comment",
    label: "Comment",
    group: "Other",
    ports: [],
    hasInput: false,
    fields: [{ key: "text", label: "Text", kind: "text" }],
    inPalette: true,
    layers: BOTH,
  },
};

/** Drag-and-drop data type used when dragging a node from the toolbox. */
export const NODE_DRAG_TYPE = "application/x-mawam-node";

export const NODE_WIDTH = 180;
export const NODE_HEIGHT = 44;

export interface Point {
  x: number;
  y: number;
}

function createFlowNode(
  type: NodeType,
  x: number,
  y: number,
  existing: readonly FlowNode[],
): FlowNode {
  const label = NODE_DEFS[type].label;
  const unique = type === "start" || type === "end" ? false : true;
  const names = existing.filter((node) => node.type === type).map((node) => node.name);
  const name = unique ? uniqueName(label.replace(/\s+/g, ""), names) : label;
  return { id: createId(), type, name, x, y, props: {}, assignments: [] };
}

type Flow = Pick<FlowElement, "nodes" | "edges">;

export function newServerActionFlow(): Flow {
  const start = createFlowNode("start", 200, 40, []);
  const end = createFlowNode("end", 200, 200, [start]);
  return {
    nodes: [start, end],
    edges: [{ id: createId(), from: start.id, port: "out", to: end.id }],
  };
}

export function addNode<T extends Flow>(action: T, type: NodeType, x: number, y: number): T {
  return { ...action, nodes: [...action.nodes, createFlowNode(type, x, y, action.nodes)] };
}

export function insertOnEdge<T extends Flow>(
  action: T,
  edgeId: string,
  type: NodeType,
  x: number,
  y: number,
): T {
  const edge = action.edges.find((entry) => entry.id === edgeId);
  if (!edge) return addNode(action, type, x, y);
  const node = createFlowNode(type, x, y, action.nodes);
  const edges = action.edges.filter((entry) => entry.id !== edgeId);
  edges.push({ id: createId(), from: edge.from, port: edge.port, to: node.id });
  const firstPort = NODE_DEFS[type].ports[0];
  if (firstPort) edges.push({ id: createId(), from: node.id, port: firstPort, to: edge.to });
  return { ...action, nodes: [...action.nodes, node], edges };
}

export function connect<T extends Flow>(action: T, from: string, port: string, to: string): T {
  if (from === to) return action;
  const source = action.nodes.find((node) => node.id === from);
  const target = action.nodes.find((node) => node.id === to);
  if (!source || !target) return action;
  if (!NODE_DEFS[source.type].ports.includes(port) || !NODE_DEFS[target.type].hasInput) return action;
  const edges = action.edges.filter((edge) => !(edge.from === from && edge.port === port));
  edges.push({ id: createId(), from, port, to });
  return { ...action, edges };
}

export function removeEdge<T extends Flow>(action: T, edgeId: string): T {
  return { ...action, edges: action.edges.filter((edge) => edge.id !== edgeId) };
}

export function removeNode<T extends Flow>(action: T, nodeId: string): T {
  const node = action.nodes.find((entry) => entry.id === nodeId);
  if (!node || node.type === "start") return action;
  return {
    ...action,
    nodes: action.nodes.filter((entry) => entry.id !== nodeId),
    edges: action.edges.filter((edge) => edge.from !== nodeId && edge.to !== nodeId),
  };
}

export function moveNode<T extends Flow>(action: T, nodeId: string, x: number, y: number): T {
  return {
    ...action,
    nodes: action.nodes.map((node) => (node.id === nodeId ? { ...node, x, y } : node)),
  };
}

export interface NodePatch {
  name?: string;
  props?: Record<string, string>;
  assignments?: Assignment[];
}

export function patchNode<T extends Flow>(action: T, nodeId: string, patch: NodePatch): T {
  return {
    ...action,
    nodes: action.nodes.map((node) =>
      node.id === nodeId
        ? {
            ...node,
            name: patch.name ?? node.name,
            props: patch.props ? { ...node.props, ...patch.props } : node.props,
            assignments: patch.assignments ?? node.assignments,
          }
        : node,
    ),
  };
}

export function nextPosition(action: Flow): Point {
  const lowest = Math.max(...action.nodes.map((node) => node.y));
  return { x: 200, y: lowest + 100 };
}

function distanceToSegment(point: Point, a: Point, b: Point): number {
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  const lengthSquared = dx * dx + dy * dy;
  const t =
    lengthSquared === 0
      ? 0
      : Math.max(0, Math.min(1, ((point.x - a.x) * dx + (point.y - a.y) * dy) / lengthSquared));
  return Math.hypot(point.x - (a.x + t * dx), point.y - (a.y + t * dy));
}

/** The edge closest to a dropped point (flow coordinates), if one is near enough. */
export function nearestEdge(action: Flow, point: Point, maxDistance = 40): string | null {
  let best: { id: string; distance: number } | null = null;
  for (const edge of action.edges) {
    const from = action.nodes.find((node) => node.id === edge.from);
    const to = action.nodes.find((node) => node.id === edge.to);
    if (!from || !to) continue;
    const distance = distanceToSegment(
      point,
      { x: from.x + NODE_WIDTH / 2, y: from.y + NODE_HEIGHT },
      { x: to.x + NODE_WIDTH / 2, y: to.y },
    );
    if (distance <= maxDistance && (!best || distance < best.distance)) {
      best = { id: edge.id, distance };
    }
  }
  return best?.id ?? null;
}

export function reachableNodeIds(action: Flow): Set<string> {
  const reached = new Set<string>();
  const queue = action.nodes.filter((node) => node.type === "start").map((node) => node.id);
  while (queue.length > 0) {
    const id = queue.shift() as string;
    if (reached.has(id)) continue;
    reached.add(id);
    for (const edge of action.edges) if (edge.from === id) queue.push(edge.to);
  }
  return reached;
}

export function createParameter(existing: readonly Parameter[], base: string): Parameter {
  return {
    id: createId(),
    name: uniqueName(
      base,
      existing.map((parameter) => parameter.name),
    ),
    dataType: "text",
  };
}

const GROUP_BASE: Record<ParameterGroup, string> = { inputs: "Input", outputs: "Output", locals: "Local" };

export function addParameter<T extends ParameterOwner>(action: T, group: ParameterGroup): T {
  const parameter = createParameter(action[group], GROUP_BASE[group]);
  // Inputs, outputs and local variables are all structures, so a new one starts as one, to be chosen.
  return { ...action, [group]: [...action[group], { ...parameter, dataType: "structure" as const }] };
}

export function patchParameter<T extends ParameterOwner>(
  action: T,
  group: ParameterGroup,
  parameterId: string,
  patch: Partial<Pick<Parameter, "name">>,
): T {
  return { ...action, [group]: action[group].map((parameter) => (parameter.id === parameterId ? { ...parameter, ...patch } : parameter)) };
}

/** Gives a parameter another type, dropping what belonged to the old one. */
export function retypeParameter<T extends ParameterOwner>(action: T, group: ParameterGroup, parameterId: string, type: TypeRef & { item?: TypeRef }): T {
  return { ...action, [group]: action[group].map((parameter) => (parameter.id === parameterId ? retype(parameter, type) : parameter)) };
}

export function removeParameter<T extends ParameterOwner>(
  action: T,
  group: ParameterGroup,
  parameterId: string,
): T {
  return { ...action, [group]: action[group].filter((parameter) => parameter.id !== parameterId) };
}

export function addAssignment(node: FlowNode): Assignment[] {
  return [...node.assignments, { id: createId(), variableId: "", value: "" }];
}

/** What an Assign node may write to: the action's outputs and locals, and the project's Server Variables. */
export function assignableTargets(action: FlowElement, elements: readonly ModelElement[]): { id: string; name: string }[] {
  return [
    ...[...action.outputs, ...action.locals].map(({ id, name }) => ({ id, name })),
    ...elements.filter((element) => element.kind === "serverVariable").map(({ id, name }) => ({ id, name: `${name} (server variable)` })),
  ];
}

/** Where a node leads when it is opened: the thing it uses. A variable is found by its id, so renaming it never breaks the link. */
export interface NodeTarget {
  /** The element to open. For variables this is the list that holds them. */
  elementId: string;
  /** The variable to highlight in that list. */
  focusId?: string;
}

export function nodeTarget(node: FlowNode, elements: readonly ModelElement[]): NodeTarget | null {
  const exists = (id: string | undefined) => (id && elements.some((element) => element.id === id) ? id : undefined);
  switch (node.type) {
    case "assign": {
      const used = node.assignments.map((a) => elements.find((element) => element.id === a.variableId && element.kind === "serverVariable")).find(Boolean);
      const list = used && elements.find((element) => element.kind === "serverVariable");
      return used && list ? { elementId: list.id, focusId: used.id } : null;
    }
    case "runServerAction":
    case "runRepositoryAction": {
      const id = exists(node.props.actionId);
      return id ? { elementId: id } : null;
    }
    case "entityAction": {
      const id = exists(node.props.entityId);
      return id ? { elementId: id } : null;
    }
    case "callExternalService": {
      const id = exists(node.props.serviceId);
      return id ? { elementId: id } : null;
    }
    case "raiseException": {
      const id = exists(node.props.exceptionId);
      return id ? { elementId: id } : null;
    }
    default:
      return null;
  }
}

/** A short summary shown under a node's name on the canvas. */
export function describeNode(node: FlowNode, elements: readonly ModelElement[]): string {
  const nameOf = (id: string | undefined) => elements.find((element) => element.id === id)?.name;
  switch (node.type) {
    case "if":
      return node.props.condition ?? "";
    case "forEach":
      return node.props.source ?? "";
    case "assign":
      return node.assignments.length === 0 ? "" : `${node.assignments.length} assignment(s)`;
    case "entityAction": {
      const entity = nameOf(node.props.entityId);
      if (!entity || !node.props.action) return "";
      const filter = node.props.filter ? ` · ${node.props.filter}` : "";
      const values = node.props.values ? ` · ${node.props.values}` : "";
      return `${entity}.${node.props.action}${filter}${values}`;
    }
    case "runServerAction":
    case "runRepositoryAction":
      return nameOf(node.props.actionId) ?? "";
    case "callExternalService": {
      const service = elements.find((element) => element.id === node.props.serviceId);
      const operation = service && "operations" in service ? service.operations.find((entry) => entry.id === node.props.operationId) : undefined;
      return service && operation ? `${service.name}.${operation.name}` : (service?.name ?? "");
    }
    case "raiseException":
      return nameOf(node.props.exceptionId) ?? "";
    case "comment":
      return node.props.text ?? "";
    default:
      return "";
  }
}

/** The nodes the toolbox offers for a kind of action. */
export function nodesFor(kind: FlowKind): NodeDef[] {
  return Object.values(NODE_DEFS).filter((def) => def.inPalette && def.layers.includes(kind));
}

/** Server Action id to the Server Actions it runs. Logic may call logic, but never in a circle. */
export function serverActionCalls(elements: readonly ModelElement[]): Map<string, string[]> {
  const calls = new Map<string, string[]>();
  for (const element of elements) {
    if (element.kind !== "serverAction") continue;
    calls.set(
      element.id,
      element.nodes.flatMap((node) => (node.type === "runServerAction" && node.props.actionId ? [node.props.actionId] : [])),
    );
  }
  return calls;
}

/** Whether `from` ends up running `target`, directly or through other Server Actions. */
export function callsReach(calls: ReadonlyMap<string, readonly string[]>, from: string, target: string): boolean {
  const seen = new Set<string>();
  const stack = [from];
  while (stack.length > 0) {
    const id = stack.pop() as string;
    if (id === target) return true;
    if (seen.has(id)) continue;
    seen.add(id);
    stack.push(...(calls.get(id) ?? []));
  }
  return false;
}
