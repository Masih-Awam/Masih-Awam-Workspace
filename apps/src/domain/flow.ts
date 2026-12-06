import { HTTP_STATUSES } from "./http-status";
import { createId, uniqueName } from "./ids";
import type { ProjectKind } from "./project";
import { formatSeconds, laterWaitSeconds, readLater } from "./later";
import { describeApproval, describeWait, waitModeOf } from "./workflows";
import { PROTOCOLS, changeProtocol } from "./services";
import { readAggregateFilters, readAggregateJoins, readAggregateMetrics } from "./query";
import { retype } from "./types";
import type {
  Assignment,
  FlowNode,
  FlowKind,
  BlockElement,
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
  | "httpStatus"
  | "logSeverity"
  | "text"
  | "serverAction"
  | "workflow"
  | "repositoryAction"
  | "role"
  /** Any Server Action, this one too: a poll schedules itself again, which is not a call that comes back. */
  | "laterAction"
  /** A Client Action of the project. */
  | "clientAction"
  /** One of the events of the block this action belongs to, and what it carries (each argument is "arg:<id>"). */
  | "blockEvent"
  | "eventArgs"
  /** A Screen of the project, to go to. */
  | "screen"
  /** What the message is: information, success, warning or an error. */
  | "messageType"
  /** The conditions of a Switch, each with its own exit. */
  | "cases"
  /** A backend service the client reaches through an Exposed Service, and one of its operations. */
  | "backendService"
  | "backendOperation"
  /** A length of time: the number in the field, and its unit in the field named with "Unit" after it. */
  | "duration"
  | "waitMode"
  | "waitDuration"
  | "waitEventOutcome"
  | "approvalOutcome"
  | "count"
  | "backoff"
  | "externalService"
  | "externalOperation"
  | "entity"
  | "entityAction"
  | "aggregateJoins"
  | "aggregateFilters"
  | "aggregateMetrics"
  | "aggregateSorts"
  | "sqlCode"
  | "sqlParams"
  | "checkbox"
  | "cryptoOperation"
  | "cryptoAlgorithm"
  | "environment"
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
  layers?: readonly FlowKind[];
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
  /** In a Client Action, only when the action belongs to a block. */
  blockOnly?: boolean;
  /** In a Client Action, only where the project has server logic of its own: a frontend reaches the backend through a service. */
  needsServerLogic?: boolean;
  /** Set on the nodes that hold a service's connection settings: the protocol they stand for. */
  protocol?: ServiceProtocol;
}

const BOTH: readonly FlowKind[] = ["serverAction", "repositoryAction"];
const LOGIC_ONLY: readonly FlowKind[] = ["serverAction"];
const WORKFLOW_ONLY: readonly FlowKind[] = ["workflow"];
const SERVER_LOGIC: readonly FlowKind[] = ["serverAction", "workflow"];
const CLIENT_ONLY: readonly FlowKind[] = ["clientAction"];
/** Logic of either side: it decides and calls, and never touches a table. */
const ANY_LOGIC: readonly FlowKind[] = ["serverAction", "clientAction", "workflow"];
const DATA_ONLY: readonly FlowKind[] = ["repositoryAction"];
const SERVICE_ONLY: readonly FlowKind[] = ["externalService"];
/**
 * Every kind of flow. An External Service is drawn like a Repository Action and has the same nodes, except
 * the ones that reach a table: it talks to the outside world, never to the database.
 */
const ACTION_FLOWS: readonly FlowKind[] = [...BOTH, "externalService", "clientAction"];
const EVERY_FLOW: readonly FlowKind[] = [...ACTION_FLOWS, "workflow"];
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
  denied: "Denied",
  granted: "Allowed",
  scheduled: "Scheduled",
  exhausted: "Out of attempts",
  received: "Received",
  timeout: "Timeout",
  approved: "Approved",
  rejected: "Rejected",
  otherwise: "Otherwise",
};

export const NODE_DEFS: Record<NodeType, NodeDef> = {
  ...SERVICE_NODES,
  // It starts on its own: nothing leads into it, and it leads straight to the Raise Exception.
  exceptionHandler: { type: "exceptionHandler", label: "Exception Handler", group: "Control", ports: ["out"], hasInput: false, fields: [], inPalette: true, layers: OUTSIDE_LOGIC },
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
  aggregate: {
    type: "aggregate",
    label: "Aggregate",
    group: "Data",
    ports: ["out"],
    hasInput: true,
    fields: [
      { key: "entityId", label: "Primary Table", kind: "entity" },
      { key: "alias", label: "Alias", kind: "text" },
      { key: "joins", label: "Joins", kind: "aggregateJoins" },
      { key: "filters", label: "Filters (WHERE)", kind: "aggregateFilters" },
      { key: "groupBy", label: "Group By (comma-separated)", kind: "text" },
      { key: "metrics", label: "Aggregations", kind: "aggregateMetrics" },
      { key: "sorts", label: "Sort (ORDER BY)", kind: "aggregateSorts" },
      { key: "distinct", label: "Distinct rows", kind: "checkbox" },
      { key: "includeDeleted", label: "Include soft-deleted", kind: "checkbox" },
      { key: "maxRecords", label: "Max records", kind: "text" },
      { key: "offset", label: "Offset", kind: "text" },
    ],
    inPalette: true,
    layers: DATA_ONLY,
  },
  sql: {
    type: "sql",
    label: "SQL",
    group: "Data",
    ports: ["out"],
    hasInput: true,
    fields: [
      { key: "entityId", label: "Database Table (target DB)", kind: "entity" },
      { key: "sql", label: "SQL Query", kind: "sqlCode" },
      { key: "params", label: "Parameters (@name)", kind: "sqlParams" },
      { key: "readOnly", label: "Read-only transaction", kind: "checkbox" },
      { key: "maxRows", label: "Max rows", kind: "text" },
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
    // The browser runs one too, but only where the client and the server are one project. A frontend goes through a service.
    layers: ANY_LOGIC,
    needsServerLogic: true,
  },
  runClientAction: {
    type: "runClientAction",
    label: "Run Client Action",
    group: "Logic",
    ports: ["out"],
    hasInput: true,
    fields: [
      { key: "actionId", label: "Action", kind: "clientAction" },
      { key: "inputs", label: "Inputs", kind: "calleeInputs" },
      { key: "outputs", label: "Outputs", kind: "calleeOutputs" },
    ],
    inPalette: true,
    layers: CLIENT_ONLY,
  },
  triggerEvent: {
    type: "triggerEvent",
    label: "Trigger Event",
    group: "Logic",
    ports: ["out"],
    hasInput: true,
    // Only in an action of a block: it tells whatever holds the block that something happened.
    fields: [
      { key: "eventId", label: "Event", kind: "blockEvent" },
      { key: "args", label: "Arguments", kind: "eventArgs" },
    ],
    inPalette: true,
    layers: CLIENT_ONLY,
    blockOnly: true,
  },
  callServiceOperation: {
    type: "callServiceOperation",
    label: "Call Service Operation",
    group: "Logic",
    ports: ["out"],
    hasInput: true,
    // What the operation takes in and gives back is what its Server Action takes in and gives back.
    fields: [
      { key: "serviceId", label: "Service", kind: "backendService" },
      { key: "operationId", label: "Operation", kind: "backendOperation" },
      { key: "inputs", label: "Inputs", kind: "calleeInputs" },
      { key: "outputs", label: "Outputs", kind: "calleeOutputs" },
    ],
    inPalette: true,
    layers: CLIENT_ONLY,
  },
  switch: {
    type: "switch",
    label: "Switch",
    group: "Control",
    // The exits are the cases the node has, one each, and Otherwise. See portsOf.
    ports: ["otherwise"],
    hasInput: true,
    fields: [{ key: "cases", label: "Cases", kind: "cases" }],
    inPalette: true,
    layers: EVERY_FLOW,
  },
  navigate: {
    type: "navigate",
    label: "Navigate",
    group: "Control",
    // Navigates to the target screen, then continues to End.
    ports: ["out"],
    hasInput: true,
    fields: [{ key: "screenId", label: "Screen", kind: "screen" }],
    inPalette: true,
    layers: CLIENT_ONLY,
  },
  feedbackMessage: {
    type: "feedbackMessage",
    label: "Feedback Message",
    group: "Other",
    ports: ["out"],
    hasInput: true,
    fields: [
      { key: "message", label: "Message", kind: "expression" },
      { key: "messageType", label: "Type", kind: "messageType" },
    ],
    inPalette: true,
    layers: CLIENT_ONLY,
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
  runLater: {
    type: "runLater",
    label: "Run Later",
    group: "Logic",
    // The run is queued and the flow goes on at once. Out of attempts is where it goes when the attempts have run out.
    ports: ["scheduled", "exhausted"],
    hasInput: true,
    fields: [
      { key: "actionId", label: "Action", kind: "laterAction" },
      { key: "inputs", label: "Inputs", kind: "calleeInputs" },
      { key: "wait", label: "First wait", kind: "duration" },
      { key: "backoff", label: "Backoff", kind: "backoff" },
      { key: "maxWait", label: "Longest wait", kind: "duration" },
      { key: "attempts", label: "Max attempts", kind: "count" },
    ],
    inPalette: true,
    layers: LOGIC_ONLY,
  },
  checkRole: {
    type: "checkRole",
    label: "Check Role",
    group: "Logic",
    // The problem path is on the left and the way on on the right, like the True and False of an If.
    ports: ["denied", "granted"],
    hasInput: true,
    // Branches on whether whoever called the action has the role. The debugger's "Run as" says who that is.
    fields: [{ key: "roleId", label: "Role", kind: "role" }],
    inPalette: true,
    layers: LOGIC_ONLY,
  },
  crypto: {
    type: "crypto",
    label: "Crypto",
    group: "Logic",
    ports: ["out"],
    hasInput: true,
    fields: [
      { key: "operation", label: "Operation", kind: "cryptoOperation" },
      { key: "algorithm", label: "Algorithm", kind: "cryptoAlgorithm" },
      { key: "input", label: "Input", kind: "expression" },
      { key: "hash", label: "Stored hash", kind: "expression" },
      { key: "secretEnvId", label: "Secret", kind: "environment" },
      { key: "expiresIn", label: "Expires in (s)", kind: "text" },
    ],
    inPalette: true,
    layers: LOGIC_ONLY,
  },
  wait: {
    type: "wait",
    label: "Wait",
    group: "Control",
    ports: ["out"],
    hasInput: true,
    fields: [
      { key: "mode", label: "Wait for", kind: "waitMode" },
      { key: "wait", label: "Duration", kind: "waitDuration" },
      { key: "eventName", label: "Event name", kind: "text" },
      { key: "timeout", label: "Timeout", kind: "waitDuration" },
      { key: "testOutcome", label: "Test run", kind: "waitEventOutcome" },
    ],
    inPalette: true,
    layers: WORKFLOW_ONLY,
  },
  humanApproval: {
    type: "humanApproval",
    label: "Approval",
    group: "Logic",
    ports: ["approved", "rejected"],
    hasInput: true,
    fields: [
      { key: "roleId", label: "Approver role", kind: "role" },
      { key: "summary", label: "Task summary", kind: "expression" },
      { key: "useTimeout", label: "Enable timeout", kind: "toggle" },
      { key: "timeout", label: "Timeout", kind: "waitDuration" },
      { key: "testOutcome", label: "Test run", kind: "approvalOutcome" },
    ],
    inPalette: true,
    layers: WORKFLOW_ONLY,
  },
  startWorkflow: {
    type: "startWorkflow",
    label: "Start Workflow",
    group: "Logic",
    ports: ["out"],
    hasInput: true,
    fields: [
      { key: "workflowId", label: "Workflow", kind: "workflow" },
      { key: "inputs", label: "Inputs", kind: "calleeInputs" },
    ],
    inPalette: true,
    layers: SERVER_LOGIC,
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
      { key: "keepGoing", label: "On 4xx response", kind: "toggle" },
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
  httpInformational: {
    type: "httpInformational", label: "Informational Response", group: "Control", ports: ["out"], hasInput: true,
    fields: [{ key: "status", label: "Status", kind: "httpStatus" }], inPalette: true, layers: LOGIC_ONLY,
  },
  httpResponse: {
    type: "httpResponse", label: "HTTP Response", group: "Control", ports: ["out"], hasInput: true,
    fields: [{ key: "status", label: "Status", kind: "httpStatus" }, { key: "body", label: "Body", kind: "expression" }, { key: "location", label: "Location", kind: "expression" }], inPalette: true, layers: LOGIC_ONLY,
  },
  raiseException: {
    type: "raiseException",
    label: "Raise Exception",
    group: "Control",
    ports: [],
    hasInput: true,
    fields: [
      { key: "status", label: "Status", kind: "httpStatus", layers: LOGIC_ONLY },
      { key: "message", label: "Message", kind: "expression", layers: ANY_LOGIC },
      { key: "challenge", label: "WWW-Authenticate", kind: "text", layers: LOGIC_ONLY },
    ],
    inPalette: true,
    layers: ACTION_FLOWS,
  },
  log: {
    type: "log",
    label: "Log Message",
    group: "Other",
    ports: ["out"],
    hasInput: true,
    fields: [
      { key: "message", label: "Message", kind: "expression" },
      { key: "severity", label: "Severity", kind: "logSeverity" },
    ],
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
export function assignableTargets(action: FlowElement, elements: readonly ModelElement[]): { id: string; name: string }[] {
  const owner = action.kind === "clientAction" && action.ownerId ? elements.find((element) => element.id === action.ownerId) : undefined;
  const ownerLocals = owner?.kind === "screen" || owner?.kind === "block" ? owner.locals : [];
  return [
    ...[...action.outputs, ...action.locals].map(({ id, name }) => ({ id, name })),
    ...ownerLocals.map(({ id, name }) => ({ id, name: `${name} (${owner?.kind} variable)` })),
    ...(action.kind === "clientAction"
      ? elements
          .filter((element) => element.kind === "clientVariable" || element.kind === "sessionVariable")
          .map(({ id, name, kind }) => ({ id, name: `${name} (${kind === "sessionVariable" ? "session" : "client"} variable)` }))
      : elements.filter((element) => element.kind === "serverVariable").map(({ id, name }) => ({ id, name: `${name} (server variable)` }))),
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
      const shared = (element: ModelElement) => element.kind === "serverVariable" || element.kind === "clientVariable" || element.kind === "sessionVariable";
      const used = node.assignments.map((a) => elements.find((element) => element.id === a.variableId && shared(element))).find(Boolean);
      const list = used && elements.find((element) => element.kind === used.kind);
      return used && list ? { elementId: list.id, focusId: used.id } : null;
    }
    case "runServerAction":
    case "runRepositoryAction":
    case "runClientAction":
    case "runLater": {
      const id = exists(node.props.actionId);
      return id ? { elementId: id } : null;
    }
    case "startWorkflow": {
      const id = exists(node.props.workflowId);
      return id ? { elementId: id } : null;
    }
    case "humanApproval": {
      const id = exists(node.props.roleId);
      return id ? { elementId: id } : null;
    }
    case "navigate": {
      const id = exists(node.props.screenId);
      return id ? { elementId: id } : null;
    }
    case "triggerEvent":
      return null;
    case "entityAction": {
      const id = exists(node.props.entityId);
      return id ? { elementId: id } : null;
    }
    case "callExternalService": {
      const id = exists(node.props.serviceId);
      return id ? { elementId: id } : null;
    }
    case "checkRole": {
      const id = exists(node.props.roleId);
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
    case "aggregate": {
      const entity = nameOf(node.props.entityId);
      if (!entity) return "";
      const joinCount = readAggregateJoins(node.props).length;
      const filterCount = readAggregateFilters(node.props).length;
      const metricCount = readAggregateMetrics(node.props).length;
      const parts = [entity];
      if (joinCount > 0) parts.push(`${joinCount} join`);
      if (filterCount > 0) parts.push(`${filterCount} filter`);
      if (metricCount > 0) parts.push(`${metricCount} agg`);
      return parts.join(" · ");
    }
    case "sql": {
      const firstLine = (node.props.sql ?? "").trim().split("\n")[0] ?? "";
      return firstLine.length > 36 ? `${firstLine.slice(0, 33)}...` : firstLine;
    }
    case "runServerAction":
    case "runRepositoryAction":
      return nameOf(node.props.actionId) ?? "";
    case "runClientAction":
      return nameOf(node.props.actionId) ?? "";
    case "navigate":
      return nameOf(node.props.screenId) ? `Go to ${nameOf(node.props.screenId)}` : "";
    case "feedbackMessage":
      return node.props.message ?? "";
    case "triggerEvent": {
      const block = owner && owningBlock(owner, elements);
      return block?.events.find((event) => event.id === node.props.eventId)?.name ?? "";
    }
    case "switch": {
      const count = readCases(node.props).length;
      return count === 0 ? "Which case?" : `${count} ${count === 1 ? "case" : "cases"}`;
    }
    case "callServiceOperation": {
      const service = nameOf(node.props.serviceId);
      const operation = elements.find((element) => element.id === node.props.serviceId && element.kind === "exposedService");
      const name = operation && "operations" in operation ? operation.operations.find((entry) => entry.id === node.props.operationId)?.name : undefined;
      return service && name ? `${service}.${name}` : (service ?? "");
    }
    case "runLater": {
      const action = nameOf(node.props.actionId);
      return action ? `${action} in ${formatSeconds(laterWaitSeconds(readLater(node.props), 1))}` : "";
    }
    case "wait":
      return describeWait(node.props);
    case "humanApproval":
      return describeApproval(node.props, nameOf(node.props.roleId));
    case "startWorkflow":
      return nameOf(node.props.workflowId) ?? "";
    case "checkRole": {
      const role = nameOf(node.props.roleId);
      return role ? `Has role ${role}?` : "Which role?";
    }
    case "crypto": {
      const op = node.props.operation;
      if (!op) return "";
      if (op === "HashPassword") return `HashPassword (${node.props.algorithm || "argon2id"})`;
      if (op === "HashToken") return "HashToken (SHA-256)";
      if (op === "SignJWT" || op === "VerifyJWT") return `${op} (HS256)`;
      return op;
    }
    case "callExternalService": {
      const service = elements.find((element) => element.id === node.props.serviceId);
      const operation = service && "operations" in service ? service.operations.find((entry) => entry.id === node.props.operationId) : undefined;
      return service && operation ? `${service.name}.${operation.name}` : (service?.name ?? "");
    }
    case "raiseException": {
      if (owner && isRepositoryExceptionNode(owner, node.type)) return "Automatic 5xx";
      const status = Number(node.props.status || 400);
      return `${status} ${HTTP_STATUSES[status] ?? ""}`;
    }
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
  type?: "list" | "text" | "number" | "item";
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
    const result = (part: string, type?: NodeResult["type"]): NodeResult => ({
      label: `${node.name}.${part}`,
      insert: `${node.name}.${part}`,
      ...(type ? { type } : {}),
    });
    if (isServiceNode(node) || node.type === "callExternalService") return [result("Response", "text"), result("Status", "number")];
    if (node.type === "jsonSerialize") return [result("JSON", "text")];
    if (node.type === "humanApproval") return [result("Outcome", "text")];
    if (node.type === "wait" && waitModeOf(node.props) === "event") return [result("Outcome", "text")];
    if (node.type === "startWorkflow") return [result("RunId", "text")];
    if (node.type === "forEach") return [result("Current", "item"), result("Index", "number")];
    if (node.type === "entityAction") {
      switch (node.props.action) {
        case "List":
          return [result("List", "list"), result("Count", "number")];
        case "Get":
        case "GetForUpdate":
          return [result("Record", "item"), result("Found")];
        case "Create":
        case "CreateOrUpdate":
          return [result("Id", "text"), result("Record", "item")];
        case "Update":
        case "Delete":
        case "Restore":
        case "DeletePermanently":
          return [result("Id", "text")];
        default:
          return [];
      }
    }
    if (node.type === "aggregate") {
      return [result("List", "list"), result("Current", "item"), result("Count", "number"), result("Empty")];
    }
    if (node.type === "sql") {
      return [result("List", "list"), result("Current", "item"), result("Count", "number"), result("Empty"), result("RowsAffected", "number")];
    }
    if (node.type === "crypto") {
      switch (node.props.operation) {
        case "HashPassword":
        case "HashToken":
          return [result("Hash", "text")];
        case "VerifyPassword":
          return [result("Valid")];
        case "GenerateToken":
          return [result("Token", "text")];
        case "SignJWT":
          return [result("Token", "text")];
        case "VerifyJWT":
          return [result("Valid"), result("Payload", "item")];
        default:
          return [];
      }
    }
    return [];
  });
}

/** The nodes the toolbox offers for a kind of action. */
export function nodesFor(kind: FlowKind, projectKind?: ProjectKind, ownedByBlock = false): NodeDef[] {
  const frontend = kind === "clientAction" && projectKind === "frontend";
  return Object.values(NODE_DEFS).filter((def) => def.inPalette && def.layers.includes(kind) && !(frontend && def.needsServerLogic) && !(def.blockOnly && !ownedByBlock));
}

/** The block an action belongs to, if it is a Block Action. */
export function owningBlock(action: FlowElement, elements: readonly ModelElement[]): BlockElement | undefined {
  const owner = action.kind === "clientAction" && action.ownerId ? elements.find((element) => element.id === action.ownerId) : undefined;
  return owner?.kind === "block" ? owner : undefined;
}

/**
 * Action id to the actions it runs. Logic may call logic, but never in a circle. A Server Action runs Server
 * Actions; a Client Action runs Client Actions and Server Actions, and nothing on the server runs one in the browser.
 */
export function actionCalls(elements: readonly ModelElement[]): Map<string, string[]> {
  const calls = new Map<string, string[]>();
  for (const element of elements) {
    if (element.kind !== "serverAction" && element.kind !== "clientAction" && element.kind !== "workflow") continue;
    calls.set(
      element.id,
      element.nodes.flatMap((node) => {
        if ((node.type === "runServerAction" || node.type === "runClientAction") && node.props.actionId) {
          return [node.props.actionId];
        }
        if (node.type === "startWorkflow" && node.props.workflowId) {
          return [node.props.workflowId];
        }
        return [];
      }),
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
