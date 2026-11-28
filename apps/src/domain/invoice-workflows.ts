import { addNode, connect, patchNode, type NodePatch } from "./flow";
import { createParameter } from "./flow";
import { buildElement } from "./factories";
import type { EntityElement, ExternalServiceElement, FlowElement, StructureElement, NodeType, Parameter, RepositoryActionElement, ServerActionElement } from "./model";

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
export interface InvoiceStructures {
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
  const [withNode, id] = step({ ...base, inputs, outputs, edges: [] }, "entityAction", 200, 120, {
    name: node.name,
    props: { entityId: invoice.id, ...node.props },
  });
  const action = connect(connect(withNode, start.id, "out", id), id, "out", end.id);
  return { ...action, nodes: action.nodes.map((entry) => (entry.id === end.id ? { ...entry, y: 240 } : entry)) };
}

/** The data access of the Invoice seed: Logic never touches the table itself. */
export interface InvoiceRepository {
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
  const [withRun, run] = step({ ...base, edges: [] }, "runRepositoryAction", 200, 120, {
    name: "GetInvoices",
    props: { actionId: repository.getInvoices.id },
  });
  const action = connect(connect(withRun, start.id, "out", run), run, "out", end.id);
  return { ...action, nodes: action.nodes.map((node) => (node.id === end.id ? { ...node, y: 240 } : node)) };
}

export function createApproveInvoiceAction(
  request: StructureElement,
  approvalRequiredId: string,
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
  const get = add("runRepositoryAction", 200, 120, {
    name: "GetInvoice",
    props: { actionId: repository.getInvoice.id },
  });
  const check = add("if", 200, 220, {
    name: "NeedsFinanceApproval",
    props: { condition: "GetInvoice.Total > ApprovalLimit" },
  });
  const raise = add("raiseException", 0, 330, {
    name: "RequireFinanceApproval",
    props: { exceptionId: approvalRequiredId, message: '"Invoice is above the approval limit"' },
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

export function createOverdueRemindersAction(repository: InvoiceRepository): ServerActionElement {
  const base = buildElement("serverAction", "SendOverdueReminders") as ServerActionElement;
  const [start, end] = base.nodes;
  let action: ServerActionElement = { ...base, edges: [], nodes: [start, { ...end, x: 200, y: 410 }] };
  const add = (...args: StepArgs) => {
    const [next, id] = step(action, ...args);
    action = next;
    return id;
  };
  const query = add("runRepositoryAction", 200, 120, {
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
  const [withNode, id] = step({ ...base, edges: [] }, "callExternalService", 200, 120, {
    name: "SendEmail",
    props: { serviceId: service.id, operationId: service.operations[0].id },
  });
  const action = connect(connect(withNode, start.id, "out", id), id, "out", end.id);
  return { ...action, nodes: action.nodes.map((node) => (node.id === end.id ? { ...node, y: 240 } : node)) };
}
