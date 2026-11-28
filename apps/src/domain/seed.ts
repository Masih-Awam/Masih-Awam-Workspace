import { addRecord, createAttribute, patchRecordName, patchRecordValue } from "./attributes";
import { addNode, connect, createParameter, patchNode, type NodePatch } from "./flow";
import { setTrackTimes } from "./audit";
import { setDeleteMode } from "./delete-mode";
import { buildElement, buildStaticEntity } from "./factories";
import type {
  Attribute,
  ElementKind,
  EntityElement,
  ModelElement,
  NodeType,
  Parameter,
  RestConsumedElement,
  RestMethod,
  ServerActionElement,
  StructureElement,
  TimerElement,
  VariableElement,
} from "./model";
import { createId } from "./ids";
import { defaultConnection, type DbConnection } from "./database";
import type { Project } from "./project";

function elements(kind: ElementKind, names: readonly string[]): ModelElement[] {
  return names.map((name) => buildElement(kind, name));
}

type AttrSpec = [
  name: string,
  dataType: Attribute["dataType"],
  target?: string,
  mandatory?: boolean,
  deleteRule?: Attribute["deleteRule"],
];

function withAttributes<T extends EntityElement | StructureElement>(
  element: T,
  specs: readonly AttrSpec[],
  idOf: (entityName: string) => string,
): T {
  const attributes: Attribute[] = [];
  for (const [name, dataType, target, mandatory, deleteRule] of specs) {
    attributes.push({
      ...createAttribute(attributes),
      name,
      dataType,
      refEntityId: target ? idOf(target) : undefined,
      mandatory: mandatory ?? false,
      deleteRule: deleteRule ?? "protect",
    });
  }
  return { ...element, attributes };
}

function variable(
  kind: VariableElement["kind"],
  name: string,
  defaultValue: string,
  dataType: VariableElement["dataType"] = "text",
): VariableElement {
  return { ...(buildElement(kind, name) as VariableElement), dataType, defaultValue };
}

function structure(name: string, specs: readonly AttrSpec[]): StructureElement {
  return withAttributes(buildElement("structure", name) as StructureElement, specs, () => "");
}

interface DataModel {
  invoice: EntityElement;
  elements: ModelElement[];
}

/**
 * The Invoice API data model. It is built to show every kind of relation the editor supports:
 * one-to-many with Protect (Customer to Invoice), a mandatory and an optional reference, a self reference
 * (Customer.ReferredById), cascade delete (InvoiceItem), a many-to-many junction table (InvoiceTag), a
 * reference to a static table (Invoice.StatusId), and a soft-delete table with children (Invoice).
 */
function dataModel(): DataModel {
  const named = (name: string) => buildElement("entity", name) as EntityElement;
  const customer = named("Customer");
  const status = buildStaticEntity("InvoiceStatus");
  const invoice = named("Invoice");
  const product = named("Product");
  const item = named("InvoiceItem");
  const tag = named("Tag");
  const invoiceTag = named("InvoiceTag");
  const ids = new Map([customer, status, invoice, product, item, tag, invoiceTag].map((e) => [e.name, e.id]));
  const idOf = (name: string) => ids.get(name) ?? "";

  const customerFull = withAttributes(
    customer,
    [
      ["Name", "text", undefined, true],
      ["Email", "email"],
      // Self reference and optional: a customer may have been referred by another one. Ignore keeps the
      // referred customer if the referrer is deleted.
      ["ReferredById", "identifier", "Customer", false, "ignore"],
    ],
    idOf,
  );
  let statusFull = status;
  const label = statusFull.attributes.find((attribute) => attribute.name === "Label");
  for (const name of ["Draft", "Approved", "Paid"]) {
    statusFull = addRecord(statusFull);
    const record = statusFull.records[statusFull.records.length - 1];
    statusFull = patchRecordName(statusFull, record.id, name);
    if (label) statusFull = patchRecordValue(statusFull, record.id, label.id, name);
  }
  const invoiceBase = withAttributes(
    invoice,
    [
      ["Number", "text", undefined, true],
      ["Total", "currency", undefined, true],
      ["IssuedOn", "date"],
      // Protect: a customer who still has invoices cannot be deleted.
      ["CustomerId", "identifier", "Customer", true, "protect"],
      ["StatusId", "identifier", "InvoiceStatus", true, "protect"],
    ],
    idOf,
  );
  // Invoices are kept for the books, so deleting one only marks it as deleted.
  const invoiceFull = setDeleteMode(invoiceBase, "soft").entity;
  const productFull = withAttributes(
    product,
    [
      ["Name", "text", undefined, true],
      ["Price", "currency", undefined, true],
    ],
    idOf,
  );
  const itemFull = withAttributes(
    item,
    [
      // Delete (cascade): the lines of an invoice go away with it.
      ["InvoiceId", "identifier", "Invoice", true, "delete"],
      ["ProductId", "identifier", "Product", true, "protect"],
      ["Quantity", "integer", undefined, true],
      ["UnitPrice", "currency", undefined, true],
    ],
    idOf,
  );
  const tagFull = withAttributes(tag, [["Name", "text", undefined, true]], idOf);
  // A junction table makes Invoice and Tag many-to-many; each side cascades.
  const invoiceTagFull = withAttributes(
    invoiceTag,
    [
      ["InvoiceId", "identifier", "Invoice", true, "delete"],
      ["TagId", "identifier", "Tag", true, "delete"],
    ],
    idOf,
  );
  // Every normal table keeps created and updated times; the static one holds fixed values.
  const tracked = (table: EntityElement) => setTrackTimes(table, true).entity;
  const invoiceTracked = tracked(invoiceFull);
  return {
    invoice: invoiceTracked,
    elements: [
      tracked(customerFull),
      statusFull,
      invoiceTracked,
      tracked(productFull),
      tracked(itemFull),
      tracked(tagFull),
      tracked(invoiceTagFull),
      buildElement("entityDiagram", "MainDiagram"),
    ],
  };
}

/** Adds a node, applies its settings, and returns the updated action with the new node's id. */
type StepArgs = [type: NodeType, x: number, y: number, patch?: NodePatch];

function step(
  action: ServerActionElement,
  type: NodeType,
  x: number,
  y: number,
  patch: NodePatch = {},
): [ServerActionElement, string] {
  const added = addNode(action, type, x, y);
  const id = added.nodes[added.nodes.length - 1].id;
  return [patchNode(added, id, patch), id];
}

function getInvoicesAction(invoice: EntityElement): ServerActionElement {
  const base = buildElement("serverAction", "GetInvoices") as ServerActionElement;
  const [start, end] = base.nodes;
  let action: ServerActionElement = { ...base, edges: [] };
  const add = (...args: StepArgs) => {
    const [next, id] = step(action, ...args);
    action = next;
    return id;
  };
  const get = add("entityAction", 200, 120, {
    name: "GetInvoices",
    props: { entityId: invoice.id, action: "Get" },
  });
  action = connect(action, start.id, "out", get);
  action = connect(action, get, "out", end.id);
  return { ...action, nodes: action.nodes.map((n) => (n.id === end.id ? { ...n, y: 240 } : n)) };
}

function approveInvoiceAction(invoice: EntityElement, approvalRequiredId: string): ServerActionElement {
  const base = buildElement("serverAction", "ApproveInvoice") as ServerActionElement;
  const [start, end] = base.nodes;
  const invoiceIdParam: Parameter = {
    ...createParameter([], "Input"),
    name: "InvoiceId",
    dataType: "identifier",
    refEntityId: invoice.id,
  };
  const approved: Parameter = { ...createParameter([], "Local"), name: "Approved", dataType: "boolean" };
  let action: ServerActionElement = {
    ...base,
    inputs: [invoiceIdParam],
    locals: [approved],
    edges: [],
    nodes: [start, { ...end, x: 200, y: 560 }],
  };
  const add = (...args: StepArgs) => {
    const [next, id] = step(action, ...args);
    action = next;
    return id;
  };
  const get = add("entityAction", 200, 120, {
    name: "GetInvoice",
    props: { entityId: invoice.id, action: "Get" },
  });
  const check = add("if", 200, 220, {
    name: "TooBig",
    props: { condition: "GetInvoice.Total > ApprovalLimit" },
  });
  const raise = add("raiseException", 0, 330, {
    name: "NeedsFinance",
    props: { exceptionId: approvalRequiredId, message: '"Invoice is above the approval limit"' },
  });
  const assign = add("assign", 330, 330, {
    name: "MarkApproved",
    assignments: [{ id: createId(), variableId: approved.id, value: "True" }],
  });
  const update = add("entityAction", 330, 440, {
    name: "UpdateInvoice",
    props: { entityId: invoice.id, action: "Update" },
  });
  action = connect(action, start.id, "out", get);
  action = connect(action, get, "out", check);
  action = connect(action, check, "true", raise);
  action = connect(action, check, "false", assign);
  action = connect(action, assign, "out", update);
  action = connect(action, update, "out", end.id);
  return action;
}

function serverSide(invoice: EntityElement, extra: ModelElement[]): ModelElement[] {
  const approvalRequired = buildElement("exception", "ApprovalRequired");
  const getInvoices = getInvoicesAction(invoice);
  const approve = approveInvoiceAction(invoice, approvalRequired.id);

  const method = (
    name: string,
    httpMethod: RestMethod["httpMethod"],
    path: string,
    actionId: string,
  ): RestMethod => ({ id: createId(), name, httpMethod, path, actionId });
  const api = {
    ...(buildElement("restExposed", "InvoicesApi") as ModelElement),
    basePath: "/api",
    methods: [
      method("List", "GET", "/invoices", getInvoices.id),
      method("Approve", "POST", "/invoices/approve", approve.id),
    ],
  } as ModelElement;
  const timer: TimerElement = {
    ...(buildElement("timer", "SendReminders") as TimerElement),
    actionId: getInvoices.id,
    schedule: "daily",
    time: "08:00",
  };

  return [
    getInvoices,
    approve,
    api,
    timer,
    approvalRequired,
    ...elements("role", ["Finance"]),
    variable("siteProperty", "ApprovalLimit", "5000", "currency"),
    ...extra,
  ];
}

const POSTGRES_SEED: DbConnection = {
  ...defaultConnection("postgres"),
  database: "invoices",
  username: "invoice_app",
};

const SQLITE_SEED: DbConnection = { ...defaultConnection(), database: "data/invoices.db" };

export function seedProjects(): Project[] {
  const now = Date.now();
  const backendModel = dataModel();
  const fullstackModel = dataModel();
  const filter = structure("InvoiceFilter", [
    ["Search", "text"],
    ["OnlyUnpaid", "boolean"],
  ]);
  const summary = structure("InvoiceSummary", [
    ["Number", "text"],
    ["Total", "currency"],
  ]);

  return [
    {
      // Fixed ids so a refresh on a seed project's URL keeps working before anything is saved.
      id: "invoice-portal",
      name: "Invoice Portal",
      description: "Customers see their invoices and finance approves the big ones.",
      kind: "frontend",
      stackId: "react",
      colorId: "amber",
      updatedAt: now,
      elements: [
        ...elements("screen", ["Login", "Invoices", "InvoiceDetail"]),
        ...elements("block", ["Header"]),
        ...elements("clientAction", ["LoadInvoices", "ApproveInvoice"]),
        {
          ...(buildElement("restConsumed", "InvoiceApi") as RestConsumedElement),
          baseUrl: "https://api.example.com",
          methods: [
            { id: createId(), name: "List", httpMethod: "GET", path: "/invoices", actionId: "" },
          ],
        },
        ...elements("role", ["Customer", "Finance"]),
        ...elements("exception", ["InvoiceNotFound"]),
        filter,
        variable("clientVariable", "PageSize", "20", "integer"),
      ],
    },
    {
      id: "invoice-api",
      name: "Invoice API",
      description: "Stores invoices and exposes them over REST.",
      kind: "backend",
      stackId: "go",
      frameworkId: "fiber",
      colorId: "blue",
      database: POSTGRES_SEED,
      updatedAt: now - 86_400_000,
      elements: [...backendModel.elements, summary, ...serverSide(backendModel.invoice, [])],
    },
    {
      id: "invoice-suite",
      name: "Invoice Suite",
      description: "Screens and server logic for invoices in one Next.js project.",
      kind: "fullstack",
      stackId: "nextjs",
      colorId: "teal",
      database: SQLITE_SEED,
      updatedAt: now - 2 * 86_400_000,
      elements: [
        ...fullstackModel.elements,
        ...elements("screen", ["Invoices", "InvoiceDetail"]),
        ...elements("block", ["Header"]),
        ...elements("clientAction", ["OpenInvoice"]),
        variable("clientVariable", "PageSize", "20", "integer"),
        ...serverSide(fullstackModel.invoice, []),
      ],
    },
  ];
}
