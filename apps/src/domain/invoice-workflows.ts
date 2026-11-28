import { addNode, connect, patchNode, type NodePatch } from "./flow";
import { createParameter } from "./flow";
import { buildElement } from "./factories";
import type { EntityElement, NodeType, Parameter, ServerActionElement } from "./model";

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

export function createGetInvoicesAction(invoice: EntityElement): ServerActionElement {
  const base = buildElement("serverAction", "GetInvoices") as ServerActionElement;
  const [start, end] = base.nodes;
  let action: ServerActionElement = { ...base, edges: [] };
  const [withGet, get] = step(action, "entityAction", 200, 120, {
    name: "GetInvoices",
    props: { entityId: invoice.id, action: "Get" },
  });
  action = connect(connect(withGet, start.id, "out", get), get, "out", end.id);
  return { ...action, nodes: action.nodes.map((node) => (node.id === end.id ? { ...node, y: 240 } : node)) };
}

export function createApproveInvoiceAction(invoice: EntityElement, approvalRequiredId: string): ServerActionElement {
  const base = buildElement("serverAction", "ApproveInvoice") as ServerActionElement;
  const [start, end] = base.nodes;
  const invoiceId: Parameter = {
    ...createParameter([], "Input"),
    name: "InvoiceId",
    dataType: "identifier",
    refEntityId: invoice.id,
  };
  let action: ServerActionElement = {
    ...base,
    inputs: [invoiceId],
    edges: [],
    nodes: [start, { ...end, x: 200, y: 510 }],
  };
  const add = (...args: StepArgs) => {
    const [next, id] = step(action, ...args);
    action = next;
    return id;
  };
  const get = add("entityAction", 200, 120, {
    name: "GetInvoice",
    props: { entityId: invoice.id, action: "Get", filter: "Id = InvoiceId" },
  });
  const check = add("if", 200, 220, {
    name: "NeedsFinanceApproval",
    props: { condition: "GetInvoice.Total > ApprovalLimit" },
  });
  const raise = add("raiseException", 0, 330, {
    name: "RequireFinanceApproval",
    props: { exceptionId: approvalRequiredId, message: '"Invoice is above the approval limit"' },
  });
  const update = add("entityAction", 340, 330, {
    name: "ApproveInvoice",
    props: {
      entityId: invoice.id,
      action: "Update",
      filter: "Id = InvoiceId",
      values: "StatusId = InvoiceStatus.Approved",
    },
  });
  action = connect(action, start.id, "out", get);
  action = connect(action, get, "out", check);
  action = connect(action, check, "true", raise);
  action = connect(action, check, "false", update);
  action = connect(action, update, "out", end.id);
  return action;
}

export function createOverdueRemindersAction(invoice: EntityElement): ServerActionElement {
  const base = buildElement("serverAction", "SendOverdueReminders") as ServerActionElement;
  const [start, end] = base.nodes;
  let action: ServerActionElement = { ...base, edges: [], nodes: [start, { ...end, x: 200, y: 410 }] };
  const add = (...args: StepArgs) => {
    const [next, id] = step(action, ...args);
    action = next;
    return id;
  };
  const query = add("entityAction", 200, 120, {
    name: "GetOverdueInvoices",
    props: {
      entityId: invoice.id,
      action: "Get",
      filter: "StatusId = InvoiceStatus.Approved and DueOn < Today()",
    },
  });
  const each = add("forEach", 200, 230, { name: "ForEachOverdueInvoice", props: { source: "GetOverdueInvoices" } });
  action = connect(action, start.id, "out", query);
  action = connect(action, query, "out", each);
  action = connect(action, each, "each", end.id);
  action = connect(action, each, "done", end.id);
  return action;
}
