import { createId, uniqueName } from "./ids";
import { changeProtocol } from "./services";
import { retype } from "./types";
import { waitModeOf } from "./workflows";
import type {
  Assignment, ExternalServiceElement, FlowElement, FlowNode,
  NodeType, Parameter, ParameterGroup, ParameterOwner, ServiceProtocol, TypeRef,
} from "./model";
import {
  NODE_DEFS, NODE_HEIGHT, NODE_WIDTH, PORT_LABELS, isServiceNode, serviceNodeType,
} from "./flow-nodes";

export * from "./flow-nodes";
export * from "./flow-analysis";

/** How tall a node is drawn, by the flowchart symbol it is: a pill, a diamond, a cylinder, or a plain shape. */
export function nodeHeight(type: NodeType): number {
  if (type === "start" || type === "end") return 40;
  if (type === "if" || type === "checkRole" || type === "switch") return 84;
  if (type === "entityAction") return 64;
  return NODE_HEIGHT;
}

/** How wide a node is drawn: a pill to start or end, a hexagon for a loop or a service, a plain shape for the rest. */
export function nodeWidth(type: NodeType): number {
  if (type === "start" || type === "end") return 124;
  if (type === "forEach" || NODE_DEFS[type].protocol) return 208;
  return 168;
}

export interface Point {
  x: number;
  y: number;
}

/** One case of a Switch: the condition that sends the flow down its own exit. */
export interface SwitchCase {
  id: string;
  condition: string;
}

/** The cases saved on a Switch, in order. What is saved wrongly reads as none. */
export function readCases(props: Readonly<Record<string, string>>): SwitchCase[] {
  try {
    const parsed: unknown = JSON.parse(props.cases ?? "[]");
    return Array.isArray(parsed) ? parsed.filter((entry): entry is SwitchCase => entry !== null && typeof entry === "object" && typeof entry.id === "string" && typeof entry.condition === "string") : [];
  } catch {
    return [];
  }
}

export const casePort = (id: string): string => `case:${id}`;

/** A node's exits from left to right. A Switch has one for each case, and Otherwise. A flipped node has them the other way round. */
export function portsOf(node: Pick<FlowNode, "type" | "flipped" | "props">): readonly string[] {
  let ports: readonly string[];
  if (node.type === "switch") {
    ports = [...readCases(node.props).map((entry) => casePort(entry.id)), "otherwise"];
  } else if (node.type === "wait") {
    ports = waitModeOf(node.props) === "event" ? ["received", "timeout"] : ["out"];
  } else if (node.type === "humanApproval") {
    ports = node.props.useTimeout === "true" ? ["approved", "rejected", "timeout"] : ["approved", "rejected"];
  } else {
    ports = NODE_DEFS[node.type].ports;
  }
  return node.flipped ? [...ports].reverse() : ports;
}

/** What an exit is called on the canvas: its fixed name, or for a case of a Switch, its condition. */
export function portLabel(node: Pick<FlowNode, "type" | "props">, port: string): string {
  if (!port.startsWith("case:")) return PORT_LABELS[port] ?? "";
  return readCases(node.props).find((entry) => casePort(entry.id) === port)?.condition.trim() || "Case";
}

/** Sets the cases of a Switch. The line of a case that is gone goes with it. */
export function setCases<T extends Flow>(action: T, nodeId: string, cases: SwitchCase[]): T {
  const kept = new Set(cases.map((entry) => casePort(entry.id)));
  return {
    ...patchNode(action, nodeId, { props: { cases: JSON.stringify(cases) } }),
    edges: action.edges.filter((edge) => edge.from !== nodeId || !edge.port.startsWith("case:") || kept.has(edge.port)),
  };
}

/** Whether a node has more than one exit, so that it can be flipped. */
export const canFlip = (node: Pick<FlowNode, "type" | "props">): boolean => portsOf({ ...node, flipped: false }).length > 1;

/** Swaps the sides of a node's exits, such as the True and False of an If. What each leads to is unchanged. */
export function flipNode<T extends Flow>(action: T, nodeId: string): T {
  return { ...action, nodes: action.nodes.map((node) => (node.id === nodeId && canFlip(node) ? { ...node, flipped: !node.flipped } : node)) };
}

/** Where a line leaves a node: the bottom, at the exit's place among the others. */
function exitPoint(node: FlowNode, port: string): Point {
  const ports = portsOf(node);
  const width = nodeWidth(node.type);
  const at = (Math.max(ports.indexOf(port), 0) + 1) / (ports.length + 1);
  return { x: node.x + NODE_WIDTH / 2 - width / 2 + at * width, y: node.y + nodeHeight(node.type) };
}

/** The room between two lines that run side by side, and between a bend and the node it leaves or enters. */
const LANE_GAP = 14;
const BEND_MARGIN = 18;

/**
 * Lines run in right angles, and one that goes down and across bends halfway. Two that would bend at the same
 * height over the same stretch lie on top of each other, so each gets a height of its own. Gives the place of the
 * bend (0 at the node it leaves, 1 at the one it enters) for each line that has to move off the middle.
 * A straight line, one that goes back up, and one with no room to spare are left as they are.
 */
export function edgeBends(action: Flow): Map<string, number> {
  interface Run { id: string; fromId: string; toId: string; startX: number; endX: number; left: number; right: number; middle: number; from: number; to: number }
  const runs: Run[] = [];
  for (const edge of action.edges) {
    const source = action.nodes.find((node) => node.id === edge.from);
    const target = action.nodes.find((node) => node.id === edge.to);
    if (!source || !target) continue;
    const start = exitPoint(source, edge.port);
    const end = { x: target.x + NODE_WIDTH / 2, y: target.y };
    if (start.x === end.x || end.y - start.y <= 2 * BEND_MARGIN) continue;
    runs.push({ id: edge.id, fromId: edge.from, toId: edge.to, startX: start.x, endX: end.x, left: Math.min(start.x, end.x), right: Math.max(start.x, end.x), middle: (start.y + end.y) / 2, from: start.y, to: end.y });
  }
  const nodeRects = action.nodes.map((n) => ({
    id: n.id,
    left: n.x - 4,
    right: n.x + NODE_WIDTH + 4,
    top: n.y - 4,
    bottom: n.y + nodeHeight(n.type) + 4,
  }));
  const verticalEdges: { fromId: string; toId: string; x: number; top: number; bottom: number }[] = [];
  for (const edge of action.edges) {
    const source = action.nodes.find((node) => node.id === edge.from);
    const target = action.nodes.find((node) => node.id === edge.to);
    if (!source || !target) continue;
    const start = exitPoint(source, edge.port);
    const end = { x: target.x + NODE_WIDTH / 2, y: target.y };
    if (Math.abs(start.x - end.x) < 1 && end.y > start.y) {
      verticalEdges.push({ fromId: edge.from, toId: edge.to, x: start.x, top: start.y, bottom: end.y });
    }
  }
  runs.sort((a, b) => a.to - b.to || (a.to - a.from) - (b.to - b.from) || (a.right - a.left) - (b.right - b.left) || a.left - b.left);
  const placed: { fromId: string; toId: string; left: number; right: number; y: number; startX: number; from: number; endX: number; to: number }[] = [];
  const bends = new Map<string, number>();
  for (const run of runs) {
    const free = (y: number) =>
      y >= run.from + BEND_MARGIN &&
      y <= run.to - BEND_MARGIN &&
      !placed.some((other) => {
        if (other.left < run.right && run.left < other.right && Math.abs(other.y - y) < LANE_GAP) return true;
        const diffFrom = other.fromId !== run.fromId;
        const diffTo = other.toId !== run.toId;
        const runCrossesOther =
          (diffFrom && other.startX > run.left && other.startX < run.right && y >= other.from && y <= other.y) ||
          (diffTo && other.endX > run.left && other.endX < run.right && y >= other.y && y <= other.to);
        const otherCrossesRun =
          (diffFrom && run.startX > other.left && run.startX < other.right && other.y >= run.from && other.y <= y) ||
          (diffTo && run.endX > other.left && run.endX < other.right && other.y >= y && other.y <= run.to);
        return runCrossesOther || otherCrossesRun;
      }) &&
      !nodeRects.some((n) => n.id !== run.fromId && n.id !== run.toId && n.left < run.right && run.left < n.right && y >= n.top && y <= n.bottom) &&
      !verticalEdges.some((v) => v.fromId !== run.fromId && v.toId !== run.toId && v.x > run.left && v.x < run.right && y >= v.top && y <= v.bottom);
    let y: number | undefined;
    // Try the middle first, then a step down, a step up, and so on.
    for (let step = 0; step <= 12 && y === undefined; step += 1) {
      y = [run.middle + step * LANE_GAP, run.middle - step * LANE_GAP].find(free);
    }
    // Fallback for multi-row downward jumps whose middle is blocked by intermediate nodes: bend right above the target.
    if (y === undefined && run.to - run.from > 160) {
      for (let step = 0; step <= 12 && y === undefined; step += 1) {
        const candidate = run.to - BEND_MARGIN - step * LANE_GAP;
        if (free(candidate)) y = candidate;
      }
    }
    if (y === undefined) {
      placed.push({ fromId: run.fromId, toId: run.toId, left: run.left, right: run.right, y: run.middle, startX: run.startX, from: run.from, endX: run.endX, to: run.to });
      continue;
    }
    placed.push({ fromId: run.fromId, toId: run.toId, left: run.left, right: run.right, y, startX: run.startX, from: run.from, endX: run.endX, to: run.to });
    if (y !== run.middle) bends.set(run.id, (y - run.from) / (run.to - run.from));
  }
  return bends;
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
type EditableFlow = Flow & Partial<Pick<FlowElement, "kind">>;
type FlowEdge = Flow["edges"][number];

const isExceptionNode = (type: NodeType) => type === "exceptionHandler" || type === "raiseException";
export const isRepositoryExceptionNode = (flow: Pick<EditableFlow, "kind">, type: NodeType) =>
  (flow.kind === "repositoryAction" || flow.kind === "externalService") && isExceptionNode(type);

export const isRequiredEdge = (flow: Flow, edge: FlowEdge) =>
  flow.nodes.some((node) => node.id === edge.from && node.type === "exceptionHandler");

/**
 * Keeps one automatic exception path: an Exception Handler on its own, with nothing leading into it, that goes
 * straight to the Raise Exception. Any other node may lead to that Raise Exception. An older flow that led into
 * the handler, or had more than one of either, is mended to this.
 */
export function withDefaultExceptionHandler<T extends EditableFlow>(action: T): T {
  // Logic, on the server or in the browser, has no automatic exception path: only the layers that call out do.
  if (action.kind === "serverAction" || action.kind === "clientAction" || action.kind === "workflow") return action;
  const handlers = action.nodes.filter((node) => node.type === "exceptionHandler");
  const raises = action.nodes.filter((node) => node.type === "raiseException");
  const handler = handlers[0] ?? createFlowNode("exceptionHandler", Math.max(200, ...action.nodes.map((node) => node.x)) + 280, 40, action.nodes);
  const outgoing = action.edges.filter((edge) => edge.from === handler.id);
  const existingLink = outgoing.find((edge) => edge.port === "out" && raises.some((node) => node.id === edge.to));
  const raise = raises.find((node) => node.id === existingLink?.to) ?? raises[0] ??
    createFlowNode("raiseException", handler.x, handler.y + 120, action.nodes);
  if (handlers.length === 1 && raises.length === 1 && existingLink && outgoing.length === 1
    && !action.edges.some((edge) => edge.to === handler.id || edge.from === raise.id)
    && Object.keys(handler.props).length === 0 && Object.keys(raise.props).length === 0) return action;
  const exceptionIds = new Set([...handlers, ...raises].map((node) => node.id));
  const link = existingLink ?? { id: createId(), from: handler.id, port: "out", to: raise.id };
  return {
    ...action,
    nodes: [...action.nodes.filter((node) => !exceptionIds.has(node.id)), { ...handler, props: {} }, { ...raise, props: {} }],
    edges: [
      // What led into a handler, or into a spare Raise Exception, now leads to the one Raise Exception.
      ...action.edges.filter((edge) => !exceptionIds.has(edge.from)).map((edge) => (exceptionIds.has(edge.to) ? { ...edge, to: raise.id } : edge)),
      link,
    ],
  };
}

/** An External Service with its default success path and automatic exception path. */
export function newServiceFlow(protocol?: ServiceProtocol): Flow {
  const flow = newServerActionFlow();
  if (!protocol) return withDefaultExceptionHandler(flow);
  const [start, end] = flow.nodes;
  const service = createFlowNode(serviceNodeType(protocol), 200, 160, [start]);
  return withDefaultExceptionHandler({
    nodes: [start, service, { ...end, y: 270 }],
    edges: [
      { id: createId(), from: start.id, port: "out", to: service.id },
      { id: createId(), from: service.id, port: "out", to: end.id },
    ],
  });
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
  const def = NODE_DEFS[type];
  if (def.inPalette === false || !def.layers.includes(action.kind)) return action;
  if (isRepositoryExceptionNode(action, type)) {
    const repaired = withDefaultExceptionHandler(action);
    const node = repaired.nodes.find((entry) => entry.type === type);
    return node ? moveNode(repaired, node.id, x, y) : repaired;
  }
  const protocol = def.protocol;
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
  if (isRequiredEdge(action, edge)) return action;
  const node = createFlowNode(type, x, y, action.nodes);
  const edges = action.edges.filter((entry) => entry.id !== edgeId);
  edges.push({ id: createId(), from: edge.from, port: edge.port, to: node.id });
  const firstPort = NODE_DEFS[type].ports[0];
  if (firstPort) edges.push({ id: createId(), from: node.id, port: firstPort, to: edge.to });
  return { ...action, nodes: [...action.nodes, node], edges };
}

export function connect<T extends EditableFlow>(action: T, from: string, port: string, to: string): T {
  if (from === to) return action;
  const source = action.nodes.find((node) => node.id === from);
  const target = action.nodes.find((node) => node.id === to);
  if (!source || !target) return action;
  if (!portsOf(source).includes(port) || !NODE_DEFS[target.type].hasInput) return action;
  if (source.type === "exceptionHandler") return action;
  const edges = action.edges.filter((edge) => !(edge.from === from && edge.port === port));
  edges.push({ id: createId(), from, port, to });
  return { ...action, edges };
}

export function removeEdge<T extends Flow>(action: T, edgeId: string): T {
  const edge = action.edges.find((entry) => entry.id === edgeId);
  if (!edge || isRequiredEdge(action, edge)) return action;
  return { ...action, edges: action.edges.filter((entry) => entry.id !== edgeId) };
}

export function removeNode<T extends EditableFlow>(action: T, nodeId: string): T {
  const node = action.nodes.find((entry) => entry.id === nodeId);
  if (!node || node.type === "start" || isRepositoryExceptionNode(action, node.type)) return action;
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
  const nodes = action.nodes.map((node) =>
    node.id === nodeId
      ? {
          ...node,
          name: patch.name ?? node.name,
          props: patch.props ? { ...node.props, ...patch.props } : node.props,
          assignments: patch.assignments ?? node.assignments,
        }
      : node,
  );
  const updated = nodes.find((node) => node.id === nodeId);
  if (!updated || !patch.props || (updated.type !== "wait" && updated.type !== "humanApproval")) {
    return { ...action, nodes };
  }
  const allowedPorts = new Set(portsOf(updated));
  const edges = action.edges.filter((edge) => edge.from !== nodeId || allowedPorts.has(edge.port));
  return { ...action, nodes, edges };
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
    if (!from || from.type === "exceptionHandler" || !to) continue;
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
  const queue = action.nodes.filter((node) => node.type === "start" || node.type === "exceptionHandler").map((node) => node.id);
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

/** What an Assign node may write to: the action's outputs and locals, and the project's Server Variables, or in the browser its Client Variables. */
