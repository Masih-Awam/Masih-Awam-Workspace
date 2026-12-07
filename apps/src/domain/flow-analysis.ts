import { HTTP_STATUSES } from "./http-status";
import type { ProjectKind } from "./project";
import { formatSeconds, laterWaitSeconds, readLater } from "./later";
import { describeApproval, describeWait, waitModeOf } from "./workflows";
import { readAggregateFilters, readAggregateJoins, readAggregateMetrics } from "./query";
import type {
  BlockElement, FlowElement, FlowKind, FlowNode, ModelElement,
} from "./model";
import { isServiceNode, NODE_DEFS, type NodeDef } from "./flow-nodes";
import { isRepositoryExceptionNode, readCases } from "./flow";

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
