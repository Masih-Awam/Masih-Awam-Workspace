import { addNode, connect, patchNode, removeNode, type NodePatch } from "./flow";
import { createId } from "./ids";
import type { ClientActionElement, ExposedServiceElement, ModelElement, NodeType, Parameter, ServerActionElement, StructureElement } from "./model";
import type { Project } from "./project";

type Step = { type: NodeType; patch?: NodePatch };

/** A Client Action with the steps one after another from Start. It ends at End, or at a step that ends it, such as Navigate. */
export function flow(base: ClientActionElement, steps: Step[], endsItself = false): ClientActionElement {
  let action: ClientActionElement = { ...base, edges: [] };
  const end = action.nodes.find((node) => node.type === "end");
  let previous = action.nodes.find((node) => node.type === "start")!.id;
  steps.forEach((step, index) => {
    action = addNode(action, step.type, 200, 130 + index * 110);
    const id = action.nodes[action.nodes.length - 1].id;
    action = patchNode(action, id, step.patch ?? {});
    action = connect(action, previous, "out", id);
    previous = id;
  });
  if (end && endsItself) return removeNode(action, end.id);
  return end ? connect({ ...action, nodes: action.nodes.map((node) => (node.id === end.id ? { ...node, y: 130 + steps.length * 110 } : node)) }, previous, "out", end.id) : action;
}

/** A Client Action nobody has touched: only Start and End, and nothing declared. Only that is filled in, so an edited one is never replaced. */
const untouched = (action: ClientActionElement): boolean =>
  action.nodes.length === 2 && action.inputs.length === 0 && action.outputs.length === 0 && action.locals.length === 0;

const find = <T extends ModelElement>(elements: readonly ModelElement[], kind: T["kind"], name: string) =>
  elements.find((element): element is T => element.kind === kind && element.name === name);

/**
 * Gives the Client Actions of the Invoice examples something to do. The portal imports the API's service, loads the
 * invoices through its List operation and asks it to approve one. The suite, which has screens and server logic in
 * one project, opens an invoice by going to its screen.
 */
export function withInvoiceClientActions(projects: Project[]): Project[] {
  const api = projects.find((project) => project.id === "invoice-api");
  const service = api && find<ExposedServiceElement>(api.elements, "exposedService", "InvoicesApi");
  return projects.map((project) => {
    if (project.id === "invoice-suite") return withOpenInvoice(project);
    if (project.id !== "invoice-portal" || !api || !service) return project;
    const operation = (name: string) => service.operations.find((entry) => entry.name === name);
    const list = operation("List");
    const approve = operation("Approve");
    const listed = api.elements.find((element): element is ServerActionElement => element.kind === "serverAction" && element.id === list?.actionId);
    const approving = api.elements.find((element): element is ServerActionElement => element.kind === "serverAction" && element.id === approve?.actionId);
    const summary = find<StructureElement>(api.elements, "structure", "InvoiceSummary");
    const request = find<StructureElement>(api.elements, "structure", "ApproveRequest");
    if (!list || !approve || !listed || !approving || !summary || !request) return project;

    const invoices: Parameter = { id: createId(), name: "Invoices", dataType: "list", item: { dataType: "structure", refStructureId: summary.id } };
    const asked: Parameter = { id: createId(), name: "Request", dataType: "structure", refStructureId: request.id };
    let filled = false;
    const elements = project.elements.map((element): ModelElement => {
      if (element.kind !== "clientAction" || !untouched(element)) return element;
      if (element.name === "LoadInvoices") {
        filled = true;
        return flow({ ...element, locals: [invoices] }, [
          { type: "callServiceOperation", patch: { name: "GetInvoices", props: { serviceId: service.id, operationId: list.id, [`out:${listed.outputs[0].id}`]: invoices.id } } },
          { type: "feedbackMessage", patch: { props: { message: '"The invoices are loaded"', messageType: "success" } } },
        ]);
      }
      if (element.name === "ApproveInvoice") {
        filled = true;
        return flow({ ...element, inputs: [asked] }, [
          { type: "callServiceOperation", patch: { name: "SendApproval", props: { serviceId: service.id, operationId: approve.id, [`in:${approving.inputs[0].id}`]: "Request" } } },
          { type: "feedbackMessage", patch: { props: { message: '"The approval was sent"', messageType: "success" } } },
        ]);
      }
      return element;
    });
    const imports = project.serviceImports ?? [];
    const imported = imports.some((entry) => entry.projectId === api.id && entry.serviceId === service.id);
    return filled ? { ...project, elements, serviceImports: imported ? imports : [...imports, { projectId: api.id, serviceId: service.id }] } : project;
  });
}

function withOpenInvoice(project: Project): Project {
  const screen = project.elements.find((element) => element.kind === "screen" && element.name === "InvoiceDetail");
  if (!screen) return project;
  return {
    ...project,
    elements: project.elements.map((element): ModelElement =>
      element.kind === "clientAction" && element.name === "OpenInvoice" && untouched(element) ? flow(element, [{ type: "navigate", patch: { props: { screenId: screen.id } } }], true) : element,
    ),
  };
}
