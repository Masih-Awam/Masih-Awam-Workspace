import { withDefaultExceptionHandler } from "./flow";
import { withInvoiceFrontend } from "./screens-demo";
import { addRecord, createAttribute, patchRecordName, patchRecordValue } from "./attributes";
import { setTrackTimes } from "./audit";
import { setDeleteMode } from "./delete-mode";
import { autoLayout, withRelationshipRoutes } from "./diagram";
import { buildDiagramGeometry, computeAutoRoutes } from "./diagram-routing";
import { buildElement, buildStaticEntity, withDefaultUiComponents } from "./factories";
import {
  createApproveInvoiceAction,
  createGetInvoicesAction,
  createInvoiceApprovalWorkflow,
  createInvoiceStructures,
  createInvoiceRepository,
  createOverdueRemindersAction,
  createSendReminderEmailAction,
  withInvoiceFinanceApproval,
} from "./invoice-workflows";
import type {
  Attribute,
  DiagramElement,
  ElementKind,
  EntityElement,
  ModelElement,
  ExposedServiceElement,
  ExternalServiceElement,
  Parameter,
  ServiceOperation,
  StructureElement,
  TimerElement,
  VariableElement,
} from "./model";
import { createParameter, newServiceFlow } from "./flow";
import { createProtocolsDemo } from "./protocols-demo";
import { createRestfulDemo, withRestfulHandler } from "./restful-demo";
import { buildDesignTokens } from "./design-system";
import { createId } from "./ids";
import { defaultConnection, type DbConnection } from "./database";
import type { Project } from "./project";
import { createDefaultDesign } from "./ui-styles";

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

function withAttributes(
  element: EntityElement,
  specs: readonly AttrSpec[],
  idOf: (entityName: string) => string,
): EntityElement {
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
  value: string,
  dataType: VariableElement["dataType"] = "text",
): VariableElement {
  return { ...(buildElement(kind, name) as VariableElement), dataType, value };
}

/** A Logic structure for the paging of a list, and the Client Variable that holds one: the structure comes first. */
function pagingElements(): ModelElement[] {
  const field = (name: string): Parameter => ({ ...createParameter([], "Field"), name, dataType: "integer" });
  const paging: StructureElement = {
    ...(buildElement("structure", "Paging") as StructureElement),
    layer: "logic",
    attributes: [field("PageSize"), field("PageNumber")],
  };
  return [paging, { ...(buildElement("clientVariable", "Paging") as VariableElement), dataType: "structure", refStructureId: paging.id }];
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
      ["DueOn", "date", undefined, true],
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
  const entities: EntityElement[] = [
    tracked(customerFull),
    statusFull,
    invoiceTracked,
    tracked(productFull),
    tracked(itemFull),
    tracked(tagFull),
    tracked(invoiceTagFull),
  ];
  const baseDiagram = buildElement("entityDiagram", "MainDiagram") as DiagramElement;
  const positions = autoLayout(entities);
  const geom = buildDiagramGeometry({
    owned: entities,
    external: [],
    schemaByEntityId: new Map(),
    positions,
  });
  const diagram = withRelationshipRoutes(baseDiagram, computeAutoRoutes(geom.routableEdges, geom.nodeRects));
  return {
    invoice: invoiceTracked,
    elements: [...entities, diagram],
  };
}

function serverSide(invoice: EntityElement, extra: ModelElement[]): ModelElement[] {
  const approvalLimit = variable("siteProperty", "ApprovalLimit", "5000", "currency");
  const structures = createInvoiceStructures(invoice, approvalLimit.id);
  const repository = createInvoiceRepository(invoice, structures);
  const getInvoices = createGetInvoicesAction(repository, structures.summary);
  const approve = createApproveInvoiceAction(structures.request, repository);
  const reminders = createOverdueRemindersAction(repository);

  const operation = (
    name: string,
    httpMethod: ServiceOperation["httpMethod"],
    route: string,
    actionId: string,
  ): ServiceOperation => ({ id: createId(), name, httpMethod, route, actionId });
  const api: ExposedServiceElement = {
    ...(buildElement("exposedService", "InvoicesApi") as ExposedServiceElement),
    protocol: "rest",
    address: "/api",
    operations: [
      operation("List", "GET", "/invoices", getInvoices.id),
      operation("Approve", "POST", "/invoices/approve", approve.id),
    ],
  };
  const mailer: ExternalServiceElement = {
    ...(buildElement("externalService", "Mailer") as ExternalServiceElement),
    protocol: "rest",
    address: "https://mail.example.com",
    operations: [operation("Send", "POST", "/send", "")],
    ...newServiceFlow("rest"),
  };
  const sendEmail = createSendReminderEmailAction(mailer);
  const timer: TimerElement = {
    ...(buildElement("timer", "SendReminders") as TimerElement),
    actionId: reminders.id,
    schedule: "daily",
    time: "08:00",
  };

  const financeRole = buildElement("role", "Finance");
  const approvalWorkflow = createInvoiceApprovalWorkflow(approve, financeRole.id, structures.request);

  return withRestfulHandler([
    ...Object.values(structures),
    ...Object.values(repository),
    sendEmail,
    mailer,
    ...createRestfulDemo(),
    ...createProtocolsDemo(),
    getInvoices,
    approve,
    approvalWorkflow,
    reminders,
    api,
    timer,
    financeRole,
    approvalLimit,
    ...extra,
  ]);
}

const POSTGRES_SEED: DbConnection = {
  ...defaultConnection("postgres"),
  database: "invoices",
  username: "invoice_app",
};

const SQLITE_SEED: DbConnection = { ...defaultConnection(), database: "data/invoices.db" };

/** The PostgreSQL that every project on this machine shares (compose.shared-postgres.yaml). The password is not stored. */
export const SHARED_POSTGRES: DbConnection = {
  ...defaultConnection("postgres"),
  host: "shared-postgres",
  database: "shared",
  username: "postgres",
};
const SHARED_SEED: DbConnection = SHARED_POSTGRES;

/** A Database project with one table, so importing tables can be tried right away. */
function sharedDataElements(): ModelElement[] {
  const country = buildElement("entity", "Country") as EntityElement;
  return [
    withAttributes(
      country,
      [
        ["Name", "text", undefined, true],
        ["IsoCode", "text", undefined, true],
      ],
      () => "",
    ),
    buildElement("entityDiagram", "MainDiagram"),
  ];
}

/** A Design System to try: the studio's colors, with a teal of its own, and a UI Component for every widget. */
export function seedDesignSystem(updatedAt: number): Project {
  const tokens = buildDesignTokens(createId(), "Tokens");
  return {
    id: "masih-awam-ui",
    name: "Masih Awam UI",
    description: "Colors, fonts and UI Components that Frontend and Full-stack projects can use.",
    kind: "design",
    stackId: "tailwind",
    colorId: "teal",
    updatedAt,
    elements: [{ ...tokens, colors: { ...tokens.colors, primary: "#0f766e", ring: "#0f766e" } }],
  };
}

export function seedProjects(): Project[] {
  const now = Date.now();
  const backendModel = dataModel();
  const fullstackModel = dataModel();
  const backendElements = backendModel.elements;
  const backendInvoice = backendElements.find(
    (element): element is EntityElement => element.kind === "entity" && element.name === "Invoice",
  ) ?? backendModel.invoice;
  const projects: Project[] = [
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
        ...pagingElements(),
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
      redis: { enabled: true, host: "redis", port: 6379 },
      updatedAt: now - 86_400_000,
      elements: withInvoiceFinanceApproval([...backendElements, ...serverSide(backendInvoice, [])]).map((element) => element.kind === "repositoryAction" || element.kind === "externalService" ? withDefaultExceptionHandler(element) : element),
    },
    {
      id: "invoice-suite",
      name: "Invoice Suite",
      description: "Screens and server logic for invoices in one Next.js project.",
      kind: "fullstack",
      stackId: "nextjs",
      colorId: "teal",
      database: SQLITE_SEED,
      redis: { enabled: true, host: "redis", port: 6379 },
      updatedAt: now - 2 * 86_400_000,
      elements: [
        ...fullstackModel.elements,
        ...elements("screen", ["Invoices", "InvoiceDetail"]),
        ...elements("block", ["Header"]),
        ...elements("clientAction", ["OpenInvoice"]),
        ...pagingElements(),
        ...serverSide(fullstackModel.invoice, []),
      ],
    },
    {
      id: "shared-data",
      name: "Shared Data",
      description: "Tables that Backend and Full-stack projects can import.",
      kind: "database",
      stackId: SHARED_SEED.engine,
      colorId: "green",
      database: SHARED_SEED,
      updatedAt: now - 3 * 86_400_000,
      elements: sharedDataElements(),
    },
    seedDesignSystem(now - 2 * 86_400_000),
  ];
  return withInvoiceFrontend(projects).map((project) => withDefaultUiComponents({ ...project, design: createDefaultDesign() }));
}
