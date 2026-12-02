import { addNode, connect, createParameter, isRepositoryExceptionNode, isRequiredEdge, nodeHeight, patchNode, type NodePatch } from "./flow";
import { autoLayoutWorkflow } from "./workflows";
import { buildElement, uniqueName } from "./factories";
import type { EntityElement, ExternalServiceElement, FlowElement, ModelElement, StructureElement, NodeType, Parameter, RepositoryActionElement, ServerActionElement, WorkflowElement } from "./model";

type StepArgs = [type: NodeType, x: number, y: number, patch?: NodePatch];

function step<T extends FlowElement>(action: T, type: NodeType, x: number, y: number, patch: NodePatch = {}): [T, string] {
  const added = addNode(action, type, x, y);
  const id = added.nodes[added.nodes.length - 1].id;
  return [patchNode(added, id, patch), id];
}

function field(name: string, type: Partial<Parameter> & Pick<Parameter, "dataType">): Parameter {
  return { ...createParameter([], "Field"), name, ...type };
}

/** An input or output that is a structure, as every input and output is. */
function structureParameter(name: string, structure: StructureElement, kind: "Input" | "Output"): Parameter {
  return { ...createParameter([], kind), name, dataType: "structure", refStructureId: structure.id };
}

/**
 * The shapes the Invoice seed passes around. Table rows reach an action only inside a structure, so the
 * Repository has one with a Record list, and a single identifier is wrapped in a structure too.
 */
interface InvoiceStructures {
  /** Repository: the id of one invoice, to look it up. */
  key: StructureElement;
  /** Repository: the invoice rows read from the table. */
  rows: StructureElement;
  /** Logic: what is needed to approve an invoice. */
  request: StructureElement;
  /** Logic: only what the use case shows of an invoice, not the table row. */
  summary: StructureElement;
}

export function createInvoiceStructures(invoice: EntityElement, approvalLimitId: string): InvoiceStructures {
  const make = (name: string, layer: "logic" | "repository", attributes: Parameter[]): StructureElement => ({
    ...(buildElement("structure", name) as StructureElement),
    layer,
    attributes,
  });
  const invoiceId = () => field("InvoiceId", { dataType: "identifier", refEntityId: invoice.id });
  return {
    key: make("InvoiceKey", "repository", [invoiceId()]),
    rows: make("InvoiceRows", "repository", [field("Invoices", { dataType: "list", item: { dataType: "record", refEntityId: invoice.id } })]),
    // The limit is not typed in again here: the field takes it from the ApprovalLimit environment variable.
    request: make("ApproveRequest", "logic", [invoiceId(), field("Limit", { dataType: "environment", refEnvironmentId: approvalLimitId })]),
    summary: make("InvoiceSummary", "logic", [field("Number", { dataType: "text" }), field("Total", { dataType: "currency" }), field("DueOn", { dataType: "date" })]),
  };
}

/** A Repository Action with a single Table Action between Start and End. */
function tableStep(
  name: string,
  invoice: EntityElement,
  node: { name: string; props: Record<string, string> },
  inputs: Parameter[] = [],
  outputs: Parameter[] = [],
): RepositoryActionElement {
  const base = buildElement("repositoryAction", name) as RepositoryActionElement;
  const [start, end] = base.nodes;
  const [withNode, id] = step({ ...base, inputs, outputs, edges: base.edges.filter((edge) => isRequiredEdge(base, edge)) }, "entityAction", 200, 150, {
    name: node.name,
    props: { entityId: invoice.id, ...node.props },
  });
  const action = connect(connect(withNode, start.id, "out", id), id, "out", end.id);
  return { ...action, nodes: action.nodes.map((entry) => (entry.id === end.id ? { ...entry, y: 240 } : entry)) };
}

/** The data access of the Invoice seed: Logic never touches the table itself. */
interface InvoiceRepository {
  getInvoices: RepositoryActionElement;
  getInvoice: RepositoryActionElement;
  approveInvoice: RepositoryActionElement;
  getOverdueInvoices: RepositoryActionElement;
}

export function createInvoiceRepository(invoice: EntityElement, structures: InvoiceStructures): InvoiceRepository {
  return {
    getInvoices: tableStep("GetInvoices", invoice, { name: "GetInvoices", props: { action: "Get" } }, [], [structureParameter("Result", structures.rows, "Output")]),
    getInvoice: tableStep(
      "GetInvoice",
      invoice,
      { name: "GetInvoice", props: { action: "Get", filter: "Id = Key.InvoiceId" } },
      [structureParameter("Key", structures.key, "Input")],
    ),
    approveInvoice: tableStep(
      "MarkInvoiceApproved",
      invoice,
      {
        name: "ApproveInvoice",
        props: { action: "Update", filter: "Id = Key.InvoiceId", values: "StatusId = InvoiceStatus.Approved" },
      },
      [structureParameter("Key", structures.key, "Input")],
    ),
    getOverdueInvoices: tableStep(
      "GetOverdueInvoices",
      invoice,
      { name: "GetOverdueInvoices", props: { action: "Get", filter: "StatusId = InvoiceStatus.Approved and DueOn < Today()" } },
      [],
      [structureParameter("Result", structures.rows, "Output")],
    ),
  };
}

export function createGetInvoicesAction(repository: InvoiceRepository, summary: StructureElement): ServerActionElement {
  const base = {
    ...(buildElement("serverAction", "GetInvoices") as ServerActionElement),
    // Logic hands back its own structure, never the table row that the Repository read.
    outputs: [{ ...createParameter([], "Output"), name: "Invoices", dataType: "list" as const, item: { dataType: "structure" as const, refStructureId: summary.id } }],
  };
  const [start, end] = base.nodes;
  const [withRun, run] = step({ ...base, edges: [] }, "runRepositoryAction", 200, 150, {
    name: "GetInvoices",
    props: { actionId: repository.getInvoices.id },
  });
  const action = connect(connect(withRun, start.id, "out", run), run, "out", end.id);
  return { ...action, nodes: action.nodes.map((node) => (node.id === end.id ? { ...node, y: 240 } : node)) };
}

export function createApproveInvoiceAction(
  request: StructureElement,
  repository: InvoiceRepository,
): ServerActionElement {
  const base = buildElement("serverAction", "ApproveInvoice") as ServerActionElement;
  const [start, end] = base.nodes;
  let action: ServerActionElement = {
    ...base,
    inputs: [structureParameter("Request", request, "Input")],
    edges: [],
    nodes: [start, { ...end, x: 200, y: 510 }],
  };
  const add = (...args: StepArgs) => {
    const [next, id] = step(action, ...args);
    action = next;
    return id;
  };
  const get = add("runRepositoryAction", 200, 150, {
    name: "GetInvoice",
    props: { actionId: repository.getInvoice.id },
  });
  const check = add("if", 200, 220, {
    name: "NeedsFinanceApproval",
    props: { condition: "GetInvoice.Total > ApprovalLimit" },
  });
  const raise = add("raiseException", 0, 330, {
    name: "RequireFinanceApproval",
    props: { status: "400", message: '"Invoice is above the approval limit"' },
  });
  const update = add("runRepositoryAction", 340, 330, {
    name: "ApproveInvoice",
    props: { actionId: repository.approveInvoice.id },
  });
  action = connect(action, start.id, "out", get);
  action = connect(action, get, "out", check);
  action = connect(action, check, "true", raise);
  action = connect(action, check, "false", update);
  action = connect(action, update, "out", end.id);
  return action;
}

const APPROVAL_CHECK = "NeedsFinanceApproval";
/** What the check said before the amount was read from a structure, and the role was a node of its own. */
const FIRST_CONDITION = "GetInvoice.Total > ApprovalLimit";
/** The role function an earlier version put at the end of the condition. */
const ROLE_FUNCTION = /\s+and\s+not\s+Check\w+Role\(\)\s*$/;

const approvalOf = (elements: readonly ModelElement[]) =>
  elements.find((element): element is ServerActionElement => element.kind === "serverAction" && element.name === "ApproveInvoice");

/** Reads the invoice's total from the lookup into a local variable, so the check can compare it with the limit. */
function withApprovalAmount(elements: ModelElement[]): ModelElement[] {
  const approval = approvalOf(elements);
  const summary = elements.find((element): element is StructureElement => element.kind === "structure" && element.layer === "logic" && element.name === "InvoiceSummary");
  if (!approval || !summary) return elements;

  const check = approval.nodes.find((node) => node.type === "if" && node.name === APPROVAL_CHECK && node.props.condition === FIRST_CONDITION);
  if (!check) return elements;
  const deniedId = approval.edges.find((edge) => edge.from === check.id && edge.port === "true")?.to;
  const denied = approval.nodes.find((node) => node.id === deniedId && node.type === "raiseException" && node.name === "RequireFinanceApproval");
  const read = approval.nodes.find((node) => node.type === "runRepositoryAction" && node.name === "GetInvoice");
  const lookup = elements.find((element): element is RepositoryActionElement =>
    element.kind === "repositoryAction" && element.id === read?.props.actionId && element.name === "GetInvoice");
  const request = approval.inputs.find((input) => input.name === "Request");
  if (!denied || !read || !lookup || !request) return elements;

  const names = elements.filter((element) => element.kind === "structure" && element.layer === "repository").map((element) => element.name);
  const shapeName = names.some((name) => name.toLowerCase() === "invoiceapprovalamount")
    ? uniqueName("InvoiceApprovalAmount", names) : "InvoiceApprovalAmount";
  const shape: StructureElement = {
    ...(buildElement("structure", shapeName) as StructureElement),
    layer: "repository",
    attributes: [field("Total", { dataType: "currency" })],
  };
  const outputName = lookup.outputs.length ? uniqueName("ApprovalAmount", lookup.outputs.map((output) => output.name)) : "ApprovalAmount";
  const output = structureParameter(outputName, shape, "Output");
  const taken = [...approval.inputs, ...approval.outputs, ...approval.locals].map((parameter) => parameter.name);
  const variable = {
    ...createParameter([], "Invoice"),
    name: taken.some((name) => name.toLowerCase() === "invoice") ? uniqueName("Invoice", taken) : "Invoice",
    dataType: "structure" as const,
    refStructureId: summary.id,
  };
  const key = lookup.inputs.find((input) => input.name === "Key");
  const props: Record<string, string> = { ...read.props, [`out:${output.id}`]: variable.id };
  if (key && !props[`in:${key.id}`]) props[`in:${key.id}`] = request.name;

  let action = { ...approval, locals: [...approval.locals, variable] };
  action = patchNode(action, read.id, { props });
  action = patchNode(action, check.id, { props: { condition: `${variable.name}.Total > TextToDecimal(ApprovalLimit)` } });
  action = patchNode(action, denied.id, {
    props: { status: "403", message: '"Finance role is required to approve invoices above the approval limit."' },
  });

  const updated = elements.map((element) => {
    if (element.id === action.id) return action;
    if (element.id === lookup.id) return { ...lookup, outputs: [...lookup.outputs, output] };
    return element;
  });
  return [...updated, shape];
}

/**
 * An invoice above the limit goes through a Check Role node: the caller with the Finance role carries on to the
 * approval, anyone else is refused. An earlier version of the example folded this into the condition, as a
 * function of the expression, so a saved copy is rebuilt with the node.
 */
function withFinanceRoleCheck(elements: ModelElement[], role: ModelElement): ModelElement[] {
  const approval = approvalOf(elements);
  if (!approval || approval.nodes.some((node) => node.type === "checkRole")) return elements;
  const check = approval.nodes.find((node) => node.type === "if" && node.name === APPROVAL_CHECK && node.props.condition?.includes("TextToDecimal(ApprovalLimit)"));
  if (!check) return elements;
  const next = (port: string) => approval.edges.find((edge) => edge.from === check.id && edge.port === port)?.to;
  const denied = approval.nodes.find((node) => node.id === next("true") && node.type === "raiseException");
  const approve = approval.nodes.find((node) => node.id === next("false"));
  const end = approval.nodes.find((node) => node.type === "end");
  if (!denied || !approve || !end) return elements;

  let action = patchNode(approval, check.id, { props: { condition: (check.props.condition ?? "").replace(ROLE_FUNCTION, "") } });
  const [withNode, id] = step(action, "checkRole", 60, 350, { name: `Check${role.name}Role`, props: { roleId: role.id } });
  action = connect(withNode, check.id, "true", id);
  action = connect(action, id, "denied", denied.id);
  action = connect(action, id, "granted", approve.id);
  // Room for the two ways out of the check: refused on the left, carried on with the approval on the right.
  const places = new Map([[denied.id, [-100, 510]], [approve.id, [330, 510]], [end.id, [330, 640]]]);
  action = { ...action, nodes: action.nodes.map((node) => { const at = places.get(node.id); return at ? { ...node, x: at[0], y: at[1] } : node; }) };
  return elements.map((element) => (element.id === action.id ? action : element));
}

/** Installs Finance authorization on the standard Invoice API example, including already-saved copies. */
export function withInvoiceFinanceApproval(elements: ModelElement[]): ModelElement[] {
  const role = elements.find((element) => element.kind === "role" && element.name === "Finance");
  return role ? withFinanceRoleCheck(withApprovalAmount(elements), role) : elements;
}

export function createOverdueRemindersAction(repository: InvoiceRepository): ServerActionElement {
  const base = buildElement("serverAction", "SendOverdueReminders") as ServerActionElement;
  const [start, end] = base.nodes;
  let action: ServerActionElement = { ...base, edges: [], nodes: [start, { ...end, x: 200, y: 410 }] };
  const add = (...args: StepArgs) => {
    const [next, id] = step(action, ...args);
    action = next;
    return id;
  };
  const query = add("runRepositoryAction", 200, 150, {
    name: "GetOverdueInvoices",
    props: { actionId: repository.getOverdueInvoices.id },
  });
  const each = add("forEach", 200, 230, { name: "ForEachOverdueInvoice", props: { source: "GetOverdueInvoices" } });
  action = connect(action, start.id, "out", query);
  action = connect(action, query, "out", each);
  action = connect(action, each, "each", end.id);
  action = connect(action, each, "done", end.id);
  return action;
}

/** A Repository Action that sends through an external service: Logic reaches the service only by running it. */
export function createSendReminderEmailAction(service: ExternalServiceElement): RepositoryActionElement {
  const base = buildElement("repositoryAction", "SendReminderEmail") as RepositoryActionElement;
  const [start, end] = base.nodes;
  const [withNode, id] = step({ ...base, edges: base.edges.filter((edge) => isRequiredEdge(base, edge)) }, "callExternalService", 200, 150, {
    name: "SendEmail",
    props: { serviceId: service.id, operationId: service.operations[0].id },
  });
  const action = connect(connect(withNode, start.id, "out", id), id, "out", end.id);
  return { ...action, nodes: action.nodes.map((node) => (node.id === end.id ? { ...node, y: 240 } : node)) };
}


type InvoiceRepositoryFlow = RepositoryActionElement | ExternalServiceElement;
type Position = [x: number, y: number];

// The two branching examples need room for their failure paths and for RestfulApi's 204 bypass.
// The Exception Handler stands on its own at the top; the Raise Exception is where the failure paths come together.
const BRANCH_POSITIONS: Record<string, { main: Record<string, Position>; handler: Position; raise: Position }> = {
  RestfulApi: {
    main: {
      Start: [200, 40],
      JSONSerialize1: [200, 140],
      REST: [200, 240],
      NoContent: [200, 350],
      UnexpectedJsonResponse: [720, 490],
      JSONDeserialize1: [720, 635],
      End: [200, 930],
    },
    handler: [460, 40],
    raise: [460, 740],
  },
  GatewayStatusTest: {
    main: {
      Start: [200, 40],
      ReadUpstreamStatus: [200, 145],
      UpstreamUnavailable: [200, 255],
      UpstreamTimedOut: [335, 405],
      UnexpectedUpstreamStatus: [470, 555],
      AMQP: [600, 715],
      End: [600, 820],
    },
    handler: [-70, 40],
    raise: [-70, 820],
  },
};

/** Updates the positions of Invoice API's saved examples, retaining their graph and configuration. */
export function alignInvoiceRepositoryFlow<T extends InvoiceRepositoryFlow>(flow: T): T {
  const main = flow.nodes.filter((node) => !isRepositoryExceptionNode(flow, node.type));
  const example = Object.hasOwn(BRANCH_POSITIONS, flow.name) ? BRANCH_POSITIONS[flow.name] : undefined;
  const positions = new Map<string, Position>();
  let handler: Position = [480, 40];
  let raise: Position = [480, 145];
  if (example && main.length === Object.keys(example.main).length && main.every((node) => Object.hasOwn(example.main, node.name))) {
    for (const node of main) positions.set(node.id, example.main[node.name]);
    ({ handler, raise } = example);
  } else {
    // Only arrange simple chains automatically. Leave other custom branching flows as drawn.
    const seen = new Set<string>();
    let node = main.find((entry) => entry.type === "start");
    let y = 40;
    while (node && !seen.has(node.id)) {
      seen.add(node.id);
      positions.set(node.id, [200, y]);
      y += nodeHeight(node.type) + 60;
      if (node.type === "end") break;
      const outgoing = flow.edges.filter((edge) => edge.from === node?.id);
      if (outgoing.length !== 1 || outgoing[0].port !== "out") return flow;
      node = main.find((entry) => entry.id === outgoing[0].to);
    }
    if (node?.type !== "end" || seen.size !== main.length) return flow;
  }
  return {
    ...flow,
    nodes: flow.nodes.map((node) => {
      const position = node.type === "exceptionHandler" ? handler : node.type === "raiseException" ? raise : positions.get(node.id);
      if (!position) return node;
      const [x, y] = position;
      return { ...node, x, y };
    }),
  };
}

/** Seeded stateful Workflow example in Logic: Finance approval with timeout and audit logging. */
export function createInvoiceApprovalWorkflow(
  approveAction: ServerActionElement,
  financeRoleId: string,
  requestStructure: StructureElement,
): WorkflowElement {
  const base = buildElement("workflow", "InvoiceApprovalFlow") as WorkflowElement;
  const [start, end] = base.nodes;
  let workflow: WorkflowElement = {
    ...base,
    inputs: [structureParameter("Request", requestStructure, "Input")],
    edges: [],
  };
  const add = (...args: StepArgs) => {
    const [next, id] = step(workflow, ...args);
    workflow = next;
    return id;
  };
  const approval = add("humanApproval", 200, 140, {
    name: "FinanceApproval",
    props: {
      roleId: financeRoleId,
      summary: '"Approve invoice " + Request.InvoiceId',
      useTimeout: "true",
      timeout: "3",
      timeoutUnit: "days",
      testOutcome: "approved",
    },
  });
  const approveInputKey = approveAction.inputs[0] ? { [`in:${approveAction.inputs[0].id}`]: "Request" } : {};
  const runApprove = add("runServerAction", 40, 260, {
    name: "ApproveInvoice",
    props: { actionId: approveAction.id, ...approveInputKey },
  });
  const logApproved = add("log", 40, 360, {
    name: "LogApproved",
    props: { message: '"Invoice approved by Finance"', severity: "INFO" },
  });
  const logRejected = add("log", 220, 260, {
    name: "LogRejected",
    props: { message: '"Invoice rejected by Finance"', severity: "WARN" },
  });
  const logEscalated = add("log", 400, 260, {
    name: "LogEscalated",
    props: { message: '"Finance approval timed out"', severity: "WARN" },
  });

  workflow = connect(workflow, start.id, "out", approval);
  workflow = connect(workflow, approval, "approved", runApprove);
  workflow = connect(workflow, runApprove, "out", logApproved);
  workflow = connect(workflow, logApproved, "out", end.id);
  workflow = connect(workflow, approval, "rejected", logRejected);
  workflow = connect(workflow, logRejected, "out", end.id);
  workflow = connect(workflow, approval, "timeout", logEscalated);
  workflow = connect(workflow, logEscalated, "out", end.id);
  return autoLayoutWorkflow(workflow, "vertical");
}
