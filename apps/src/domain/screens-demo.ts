import { buildElement } from "./factories";
import { quoteWidgetTextProps } from "./expression";
import { flow, withInvoiceClientActions } from "./frontend-demo";
import { createId } from "./ids";
import type { BlockElement, ClientActionElement, ModelElement, Parameter, ScreenElement, StructureElement, Widget, WidgetType } from "./model";
import type { Project } from "./project";
import { WIDGET_DEFS } from "./widgets";

const widget = (type: WidgetType, name: string, props: Record<string, string> = {}, children: Widget[] = []): Widget => ({
  id: createId(),
  type,
  name,
  props: quoteWidgetTextProps({ ...WIDGET_DEFS[type].defaults, ...props }, type),
  children,
});

const field = (name: string, dataType: Parameter["dataType"] = "text"): Parameter => ({ id: createId(), name, dataType });
const asStructure = (name: string, target: StructureElement): Parameter => ({ id: createId(), name, dataType: "structure", refStructureId: target.id });
const structure = (name: string, attributes: Parameter[]): StructureElement => ({ ...(buildElement("structure", name) as StructureElement), layer: "logic", attributes });

/** A screen or block nobody has touched: nothing in it and nothing set. Only that is filled in, so an edited one is never replaced. */
const untouched = (element: ScreenElement | BlockElement): boolean =>
  element.widgets.length === 0 && element.inputs.length === 0 && element.locals.length === 0 && Object.keys(element.handlers).length === 0 && (element.kind === "screen" || element.events.length === 0);

const named = <T extends ModelElement>(elements: readonly ModelElement[], kind: T["kind"], name: string) =>
  elements.find((element): element is T => element.kind === kind && element.name === name);

/** A Client Action of the project, shared, that goes to a screen. Made once. */
function goTo(elements: ModelElement[], name: string, screen: ScreenElement): ClientActionElement {
  const existing = named<ClientActionElement>(elements, "clientAction", name);
  if (existing) return existing;
  const created = flow(buildElement("clientAction", name) as ClientActionElement, [{ type: "navigate", patch: { props: { screenId: screen.id } } }], true);
  elements.push(created);
  return created;
}

/** Gives the portal its screens, with the Header block, so there is something to see. */
function fillPortal(project: Project, api: Project): Project {
  const elements: ModelElement[] = [...project.elements];
  const login = named<ScreenElement>(elements, "screen", "Login");
  const invoices = named<ScreenElement>(elements, "screen", "Invoices");
  const detail = named<ScreenElement>(elements, "screen", "InvoiceDetail");
  const header = named<BlockElement>(elements, "block", "Header");
  const summary = named<StructureElement>(api.elements, "structure", "InvoiceSummary");
  const approve = named<ClientActionElement>(elements, "clientAction", "ApproveInvoice");
  if (!login || !invoices || !detail || !header || !summary || !approve) return project;
  if (![login, invoices, detail, header].every(untouched)) return project;

  const info = named<StructureElement>(elements, "structure", "HeaderInfo") ?? structure("HeaderInfo", [field("title"), field("user")]);
  const credentials = named<StructureElement>(elements, "structure", "Credentials") ?? structure("Credentials", [field("email"), field("password")]);
  for (const created of [info, credentials]) if (!elements.includes(created)) elements.push(created);
  const toInvoices = goTo(elements, "OpenInvoices", invoices);
  const toLogin = goTo(elements, "OpenLogin", login);

  // The Header block: a title, who is signed in, and a Sign out that tells whoever holds the block.
  const heading = asStructure("Heading", info);
  const signedOut = { id: createId(), name: "SignedOut", mandatory: true, params: [] };
  const signOut: ClientActionElement = flow({ ...(buildElement("clientAction", "SignOut") as ClientActionElement), ownerId: header.id }, [{ type: "triggerEvent", patch: { props: { eventId: signedOut.id } } }]);
  const filledHeader: BlockElement = {
    ...header,
    inputs: [heading],
    events: [signedOut],
    widgets: [widget("container", "Bar", { layout: "row" }, [
      widget("expression", "Title", { value: "Heading.title", style: "heading" }),
      widget("expression", "User", { value: "Heading.user", style: "muted" }),
      widget("button", "SignOutButton", { label: "Sign out", variant: "outline", onClick: signOut.id }),
    ])],
  };

  const creds = asStructure("Credentials", credentials);
  const submitLogin: ClientActionElement = flow(
    { ...(buildElement("clientAction", "SubmitLogin") as ClientActionElement), ownerId: login.id },
    [{ type: "runClientAction", patch: { props: { actionId: toInvoices.id } } }],
  );
  const filledLogin: ScreenElement = {
    ...login,
    locals: [creds],
    widgets: [
      widget("text", "Title", { text: "Sign in", style: "heading" }),
      widget("form", "SignInForm", { onSubmit: submitLogin.id }, [
        widget("input", "Email", { label: "Email", variable: "Credentials.email", inputType: "email", required: "true" }),
        widget("input", "Password", { label: "Password", variable: "Credentials.password", inputType: "password", required: "true" }),
        widget("button", "SignIn", { label: "Sign in", onClick: submitLogin.id }),
      ]),
    ],
  };

  // The Invoices screen prepares its heading, loads the invoices through the API's service, and lists them.
  const rows: Parameter = { id: createId(), name: "Invoices", dataType: "list", item: { dataType: "structure", refStructureId: summary.id } };
  const shown = asStructure("Info", info);
  const result: Parameter = { id: createId(), name: "Result", dataType: "list", item: { dataType: "structure", refStructureId: summary.id } };
  const service = named<ModelElement & { kind: "exposedService" }>(api.elements, "exposedService", "InvoicesApi");
  const list = service?.operations.find((operation) => operation.name === "List");
  const listed = named<ModelElement & { kind: "serverAction" }>(api.elements, "serverAction", "GetInvoices");
  const prepare: ClientActionElement = flow({ ...(buildElement("clientAction", "Prepare") as ClientActionElement), ownerId: invoices.id }, [
    { type: "assign", patch: { assignments: [{ id: createId(), variableId: shown.id, field: "title", value: '"Invoices"' }, { id: createId(), variableId: shown.id, field: "user", value: '"Finance team"' }] } },
  ]);
  const load: ClientActionElement | undefined = service && list && listed
    ? flow({ ...(buildElement("clientAction", "Load") as ClientActionElement), ownerId: invoices.id, locals: [result] }, [
        { type: "callServiceOperation", patch: { name: "GetInvoices", props: { serviceId: service.id, operationId: list.id, [`out:${listed.outputs[0].id}`]: result.id } } },
        { type: "assign", patch: { assignments: [{ id: createId(), variableId: rows.id, value: "Result" }] } },
      ])
    : undefined;
  const filledInvoices: ScreenElement = {
    ...invoices,
    locals: [rows, shown],
    handlers: { onInitialize: prepare.id, ...(load ? { onReady: load.id } : {}) },
    widgets: [
      widget("blockInstance", "Header", { blockId: header.id, [`in:${heading.id}`]: "Info", [`on:${signedOut.id}`]: toLogin.id }),
      widget("list", "InvoiceList", { source: "Invoices", emptyText: "No invoices yet." }, [
        widget("container", "Row", { layout: "row" }, [
          widget("expression", "Number", { value: "Current.Number" }),
          widget("expression", "Total", { value: "Current.Total", style: "muted" }),
          widget("link", "Open", { label: "Open", screenId: detail.id }),
        ]),
      ]),
    ],
  };

  const invoice = asStructure("Invoice", summary);
  const approveCurrent: ClientActionElement = flow(
    { ...(buildElement("clientAction", "ApproveCurrent") as ClientActionElement), ownerId: detail.id },
    [{ type: "runClientAction", patch: { props: { actionId: approve.id } } }],
  );
  const filledDetail: ScreenElement = {
    ...detail,
    inputs: [invoice],
    widgets: [
      widget("link", "Back", { label: "Back to the invoices", screenId: invoices.id }),
      widget("expression", "Number", { value: "Invoice.Number", style: "heading" }),
      widget("expression", "Total", { value: "Invoice.Total" }),
      widget("button", "Approve", { label: "Approve", onClick: approveCurrent.id }),
    ],
  };

  const replaced = new Map<string, ModelElement>([[login.id, filledLogin], [invoices.id, filledInvoices], [detail.id, filledDetail], [header.id, filledHeader]]);
  return { ...project, elements: [...elements.map((element) => replaced.get(element.id) ?? element), signOut, submitLogin, prepare, ...(load ? [load] : []), approveCurrent] };
}

/** Gives the suite's screens and block something to show. */
function fillSuite(project: Project): Project {
  const invoices = named<ScreenElement>(project.elements, "screen", "Invoices");
  const detail = named<ScreenElement>(project.elements, "screen", "InvoiceDetail");
  const header = named<BlockElement>(project.elements, "block", "Header");
  const open = named<ClientActionElement>(project.elements, "clientAction", "OpenInvoice");
  if (!invoices || !detail || !header || !open || ![invoices, detail, header].every(untouched)) return project;
  const viewState = named<StructureElement>(project.elements, "structure", "SuiteViewState") ?? structure("SuiteViewState", [field("selectedId")]);
  const selected = asStructure("ViewState", viewState);
  const openDetail: ClientActionElement = flow(
    { ...(buildElement("clientAction", "OpenDetail") as ClientActionElement), ownerId: invoices.id },
    [{ type: "runClientAction", patch: { props: { actionId: open.id } } }],
  );
  const replaced = new Map<string, ModelElement>([
    [header.id, { ...header, widgets: [widget("text", "Title", { text: "Invoice Suite", style: "heading" })] }],
    [
      invoices.id,
      {
        ...invoices,
        locals: [selected],
        widgets: [
          widget("blockInstance", "Header", { blockId: header.id }),
          widget("text", "Intro", { text: "Your invoices", style: "muted" }),
          widget("button", "OpenButton", { label: "Open an invoice", onClick: openDetail.id }),
        ],
      },
    ],
    [detail.id, { ...detail, widgets: [widget("link", "Back", { label: "Back to the invoices", screenId: invoices.id }), widget("text", "Title", { text: "Invoice detail", style: "heading" })] }],
  ]);
  const extras = project.elements.includes(viewState) ? [openDetail] : [viewState, openDetail];
  return { ...project, elements: [...project.elements.map((element) => replaced.get(element.id) ?? element), ...extras] };
}

/** The Invoice examples' Client Actions, screens and Header block. They look across projects, so they take every project. */
export function withInvoiceFrontend(projects: Project[]): Project[] {
  const api = projects.find((project) => project.id === "invoice-api");
  return withInvoiceClientActions(projects).map((project) => {
    if (project.id === "invoice-suite") return fillSuite(project);
    return project.id === "invoice-portal" && api ? fillPortal(project, api) : project;
  });
}
