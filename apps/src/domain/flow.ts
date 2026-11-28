import { createId, uniqueName } from "./ids";
import { PROTOCOLS, changeProtocol } from "./services";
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
  ExternalServiceElement,
  ServiceNodeType,
  ServiceProtocol,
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
  /** A parameter or local variable the node reads, or one it writes into (never an input). */
  | "readVariable"
  | "writeVariable"
  /** A yes or no, kept as "true" or "false". */
  | "toggle"
  /** Picked from what the nodes before it made, never typed: JSON text, or a list. */
  | "dataText"
  | "dataList"
  /** What the action or service chosen on the node takes in and gives back: a piece of data for each input, a variable for each output. */
  | "calleeInputs"
  | "calleeOutputs"
  | "assignments";

export interface FieldDef {
  key: string;
  label: string;
  kind: FieldKind;
}

interface NodeDef {
  type: NodeType;
  label: string;
  group: "Control" | "Data" | "Logic" | "Service" | "Other";
  /** Output ports, in display order. */
  ports: readonly string[];
  hasInput: boolean;
  fields: readonly FieldDef[];
  /** Whether the node can be dragged from the toolbox. */
  inPalette: boolean;
  /** The kinds of action this node may appear in. Logic and data access are kept apart. */
  layers: readonly FlowKind[];
  /** Set on the nodes that hold a service's connection settings: the protocol they stand for. */
  protocol?: ServiceProtocol;
}

const BOTH: readonly FlowKind[] = ["serverAction", "repositoryAction"];
const LOGIC_ONLY: readonly FlowKind[] = ["serverAction"];
const DATA_ONLY: readonly FlowKind[] = ["repositoryAction"];
const SERVICE_ONLY: readonly FlowKind[] = ["externalService"];
/**
 * Every kind of flow. An External Service is drawn like a Repository Action and has the same nodes, except
 * the ones that reach a table: it talks to the outside world, never to the database.
 */
const EVERY_FLOW: readonly FlowKind[] = [...BOTH, "externalService"];
const ENDS = EVERY_FLOW;
/** Everything but a Server Action: the layers that handle data, not business logic. */
const OUTSIDE_LOGIC: readonly FlowKind[] = ["repositoryAction", "externalService"];

/** One node per protocol. A service holds exactly one of them, and it carries the address, security and operations. */
const SERVICE_NODES = Object.fromEntries(
  PROTOCOLS.map((protocol): [ServiceNodeType, NodeDef] => [
    serviceNodeType(protocol.id),
    {
      type: serviceNodeType(protocol.id),
      label: protocol.label,
      group: "Service",
      ports: ["out"],
      hasInput: true,
      fields: [],
      inPalette: true,
      layers: SERVICE_ONLY,
      protocol: protocol.id,
    },
  ]),
) as Record<ServiceNodeType, NodeDef>;

function serviceNodeType(protocol: ServiceProtocol): ServiceNodeType {
  return `${protocol}Service`;
}

/** Whether a node is the one that holds a service's settings. */
export function isServiceNode(node: Pick<FlowNode, "type">): boolean {
  return NODE_DEFS[node.type].protocol !== undefined;
}

export const PORT_LABELS: Record<string, string> = {
  out: "",
  true: "True",
  false: "False",
  each: "Each",
  done: "Done",
};

export const NODE_DEFS: Record<NodeType, NodeDef> = {
  ...SERVICE_NODES,
  start: { type: "start", label: "Start", group: "Control", ports: ["out"], hasInput: false, fields: [], inPalette: false, layers: ENDS },
  end: { type: "end", label: "End", group: "Control", ports: [], hasInput: true, fields: [], inPalette: true, layers: ENDS },
  if: {
    type: "if",
    label: "If",
    group: "Control",
    ports: ["true", "false"],
    hasInput: true,
    fields: [{ key: "condition", label: "Condition", kind: "expression" }],
    inPalette: true,
    layers: EVERY_FLOW,
  },
  forEach: {
    type: "forEach",
    label: "For Each",
    group: "Control",
    ports: ["each", "done"],
    hasInput: true,
    fields: [{ key: "source", label: "Record List", kind: "dataList" }],
    inPalette: true,
    layers: EVERY_FLOW,
  },
  assign: {
    type: "assign",
    label: "Assign",
    group: "Data",
    ports: ["out"],
    hasInput: true,
    fields: [{ key: "assignments", label: "Assignments", kind: "assignments" }],
    inPalette: true,
    layers: EVERY_FLOW,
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
    // What the action takes in and gives back goes through the node, kept as "in:<id>" and "out:<id>" like a call.
    fields: [
      { key: "actionId", label: "Action", kind: "serverAction" },
      { key: "inputs", label: "Inputs", kind: "calleeInputs" },
      { key: "outputs", label: "Outputs", kind: "calleeOutputs" },
    ],
    inPalette: true,
    layers: LOGIC_ONLY,
  },
  runRepositoryAction: {
    type: "runRepositoryAction",
    label: "Run Repository Action",
    group: "Logic",
    ports: ["out"],
    hasInput: true,
    fields: [
      { key: "actionId", label: "Action", kind: "repositoryAction" },
      { key: "inputs", label: "Inputs", kind: "calleeInputs" },
      { key: "outputs", label: "Outputs", kind: "calleeOutputs" },
    ],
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
      // What the service takes in and gives back. The service's own flow turns them into the call and back, so the
      // caller only hands over structures. Kept as "in:<id>" (an expression) and "out:<id>" (a variable).
      { key: "inputs", label: "Inputs", kind: "calleeInputs" },
      { key: "outputs", label: "Outputs", kind: "calleeOutputs" },
      // A call that fails (a status of 400 or more) stops the flow, unless this is on and the flow looks at the status.
      { key: "keepGoing", label: "On failure", kind: "toggle" },
    ],
    inPalette: true,
    layers: OUTSIDE_LOGIC,
  },
  jsonSerialize: {
    type: "jsonSerialize",
    label: "JSON Serialize",
    group: "Data",
    ports: ["out"],
    hasInput: true,
    // Builds the JSON text of a structure. Its result is used as NodeName.JSON, for the Request of a call.
    fields: [{ key: "data", label: "Data", kind: "readVariable" }],
    inPalette: true,
    layers: OUTSIDE_LOGIC,
  },
  jsonDeserialize: {
    type: "jsonDeserialize",
    label: "JSON Deserialize",
    group: "Data",
    ports: ["out"],
    hasInput: true,
    // Fills a structure from JSON text, such as NodeName.Response of a call. The variable's structure says what to expect.
    fields: [
      { key: "json", label: "JSON", kind: "dataText" },
      { key: "target", label: "Result", kind: "writeVariable" },
    ],
    inPalette: true,
    layers: OUTSIDE_LOGIC,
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
    layers: EVERY_FLOW,
  },
  log: {
    type: "log",
    label: "Log Message",
    group: "Other",
    ports: ["out"],
    hasInput: true,
    // Writes a line to the log that the Debugger shows while a flow runs.
    fields: [{ key: "message", label: "Message", kind: "expression" }],
    inPalette: true,
    layers: EVERY_FLOW,
  },
  comment: {
    type: "comment",
    label: "Comment",
    group: "Other",
    ports: [],
    hasInput: false,
    fields: [{ key: "text", label: "Text", kind: "text" }],
    inPalette: true,
    layers: EVERY_FLOW,
  },
};

/** Drag-and-drop data type used when dragging a node from the toolbox. */
export const NODE_DRAG_TYPE = "application/x-mawam-node";

/** Every node is drawn centered in a column this wide, so nodes of different shapes line up under each other. */
export const NODE_WIDTH = 180;
const NODE_HEIGHT = 52;

/** How tall a node is drawn, by the flowchart symbol it is: a pill, a diamond, a cylinder, or a plain shape. */
export function nodeHeight(type: NodeType): number {
  if (type === "start" || type === "end") return 40;
  if (type === "if") return 84;
  if (type === "entityAction") return 64;
  return NODE_HEIGHT;
}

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
  // A service holds one protocol node, so it never needs a number to tell it from another.
  const unique = !(type === "start" || type === "end" || NODE_DEFS[type].protocol);
  const names = existing.filter((node) => node.type === type).map((node) => node.name);
  const name = unique ? uniqueName(label.replace(/\s+/g, ""), names) : label;
  return { id: createId(), type, name, x, y, props: {}, assignments: [] };
}

type Flow = Pick<FlowElement, "nodes" | "edges">;

/** An External Service as it is first drawn, and after it is given a protocol: Start, the protocol's node, End. */
export function newServiceFlow(protocol?: ServiceProtocol): Flow {
  const start = createFlowNode("start", 200, 40, []);
  if (!protocol) {
    const end = createFlowNode("end", 200, 220, [start]);
    return { nodes: [start, end], edges: [{ id: createId(), from: start.id, port: "out", to: end.id }] };
  }
  const service = createFlowNode(serviceNodeType(protocol), 200, 160, [start]);
  const end = createFlowNode("end", 200, 270, [start, service]);
  return {
    nodes: [start, service, end],
    edges: [
      { id: createId(), from: start.id, port: "out", to: service.id },
      { id: createId(), from: service.id, port: "out", to: end.id },
    ],
  };
}

export function newServerActionFlow(): Flow {
  const start = createFlowNode("start", 200, 40, []);
  const end = createFlowNode("end", 200, 220, [start]);
  return {
    nodes: [start, end],
    edges: [{ id: createId(), from: start.id, port: "out", to: end.id }],
  };
}

export function addNode<T extends Flow>(action: T, type: NodeType, x: number, y: number): T {
  return { ...action, nodes: [...action.nodes, createFlowNode(type, x, y, action.nodes)] };
}

/**
 * Puts a node from the toolbox into a flow. A service holds exactly one protocol node, so dropping another
 * one changes the one it has: the node stays where it is, joined as before, and the service takes the new protocol.
 */
export function placeNode<T extends FlowElement>(action: T, type: NodeType, x: number, y: number, edgeId: string | null = null): T {
  const protocol = NODE_DEFS[type].protocol;
  if (!protocol) return edgeId ? insertOnEdge(action, edgeId, type, x, y) : addNode(action, type, x, y);
  if (action.kind !== "externalService") return action;
  const service: ExternalServiceElement = action;
  const existing = service.nodes.find(isServiceNode);
  const label = NODE_DEFS[type].label;
  const placed: ExternalServiceElement = existing
    ? {
        ...service,
        nodes: service.nodes.map((node) =>
          node === existing ? { ...node, type, name: node.name === NODE_DEFS[node.type].label ? label : node.name } : node,
        ),
      }
    : edgeId
      ? insertOnEdge(service, edgeId, type, x, y)
      : addNode(service, type, x, y);
  return changeProtocol(placed, protocol) as unknown as T;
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
  return { x: 200, y: lowest + 130 };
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
      { x: from.x + NODE_WIDTH / 2, y: from.y + nodeHeight(from.type) },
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
interface NodeTarget {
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
export function describeNode(node: FlowNode, elements: readonly ModelElement[], owner?: FlowElement): string {
  const nameOf = (id: string | undefined) => elements.find((element) => element.id === id)?.name;
  if (isServiceNode(node)) {
    if (owner?.kind !== "externalService") return "";
    // The host says where it goes, and it fits on the node; the scheme is the same everywhere (always secure).
    try {
      return new URL(owner.address).host || owner.address;
    } catch {
      return owner.address;
    }
  }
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
    case "jsonSerialize": {
      const data = owner && [...owner.inputs, ...owner.outputs, ...owner.locals].find((entry) => entry.id === node.props.data);
      return data ? `${data.name} to JSON` : "";
    }
    case "jsonDeserialize": {
      const target = owner && [...owner.outputs, ...owner.locals].find((entry) => entry.id === node.props.target);
      return target ? `JSON to ${target.name}` : "";
    }
    case "log":
      return node.props.message ?? "";
    case "comment":
      return node.props.text ?? "";
    default:
      return "";
  }
}

/** The nodes that run before this one: every node that has a path of lines leading to it. */
export function upstreamIds(action: Pick<FlowElement, "edges">, nodeId: string): Set<string> {
  const found = new Set<string>();
  const queue = [nodeId];
  while (queue.length > 0) {
    const at = queue.shift() as string;
    for (const edge of action.edges) {
      if (edge.to === at && !found.has(edge.from)) {
        found.add(edge.from);
        queue.push(edge.from);
      }
    }
  }
  found.delete(nodeId);
  return found;
}

interface NodeResult {
  label: string;
  insert: string;
  /** What it holds, so a field can offer only the kind it takes. */
  type: "text" | "number" | "item";
}

/**
 * What a flow has made by the time it reaches a node: a JSON Serialize result, the response text and status of a
 * call (the protocol node in a service's own flow, the Call node where it is used), and the position in a loop.
 * The flow runs from top to bottom, so with a node given only the nodes before it count; without one, all do.
 */
export function nodeOutputs(action: Pick<FlowElement, "nodes" | "edges">, nodeId?: string): NodeResult[] {
  const before = nodeId ? upstreamIds(action, nodeId) : null;
  return action.nodes.flatMap((node): NodeResult[] => {
    if (before && !before.has(node.id)) return [];
    const result = (part: string, type: NodeResult["type"]): NodeResult => ({ label: `${node.name}.${part}`, insert: `${node.name}.${part}`, type });
    if (isServiceNode(node) || node.type === "callExternalService") return [result("Response", "text"), result("Status", "number")];
    if (node.type === "jsonSerialize") return [result("JSON", "text")];
    if (node.type === "forEach") return [result("Current", "item"), result("Index", "number")];
    return [];
  });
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
