import { PROTOCOLS } from "./services";
import type {
  FlowKind, FlowNode, NodeType, ServiceNodeType, ServiceProtocol } from "./model";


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

export interface NodeDef {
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

export function serviceNodeType(protocol: ServiceProtocol): ServiceNodeType {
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
export const NODE_HEIGHT = 52;

