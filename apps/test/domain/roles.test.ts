import { describe, expect, it } from "vitest";
import { insertOnEdge, newServerActionFlow, patchNode, withDefaultExceptionHandler } from "../../src/domain/flow";
import { upgradeProjects } from "../../src/domain/migrate";
import type { RepositoryActionElement, ServerActionElement } from "../../src/domain/model";
import { runFlow, type RunLine } from "../../src/domain/run";
import { seedProjects } from "../../src/domain/seed";
import { validateProject } from "../../src/domain/validate";

function invoiceProject() {
  const project = seedProjects().find((entry) => entry.id === "invoice-api")!;
  const approval = project.elements.find((element): element is ServerActionElement => element.kind === "serverAction" && element.name === "ApproveInvoice")!;
  const lookup = project.elements.find((element): element is RepositoryActionElement => element.kind === "repositoryAction" && element.name === "GetInvoice")!;
  const save = project.elements.find((element): element is RepositoryActionElement => element.kind === "repositoryAction" && element.name === "MarkInvoiceApproved")!;
  const role = project.elements.find((element) => element.kind === "role" && element.name === "Finance")!;
  return { project, approval, lookup, save, role };
}

describe("the Finance role in ApproveInvoice", () => {
  it.each([
    { total: 10000, finance: false, approved: false },
    { total: 10000, finance: true, approved: true },
    { total: 5000, finance: false, approved: true },
    { total: 999, finance: false, approved: true },
  ])("handles a total of $total with Finance=$finance", async ({ total, finance, approved }) => {
    const { project, approval, lookup, save, role } = invoiceProject();
    // Give the real approval flow deterministic table results without connecting a database.
    let read = withDefaultExceptionHandler({ ...lookup, ...newServerActionFlow() });
    read = insertOnEdge(read, read.edges[0].id, "assign", 0, 0);
    read = patchNode(read, read.nodes.find((node) => node.type === "assign")!.id, {
      assignments: [{ id: "total", variableId: lookup.outputs[0].id, field: "Total", value: String(total) }],
    });
    const write = withDefaultExceptionHandler({ ...save, ...newServerActionFlow() });
    project.elements = project.elements.map((element) => element.id === lookup.id ? read : element.id === save.id ? write : element);

    const lines: RunLine[] = [];
    const ok = await runFlow(project, approval, { roleIds: finance ? [role.id] : undefined, onLine: (line) => lines.push(line) });
    expect(ok).toBe(approved);
    expect(lines.some((line) => line.text === "Running MarkInvoiceApproved")).toBe(approved);
    expect(lines.some((line) => line.text === "HTTP 403 Forbidden")).toBe(!approved);
  });

  /** The approval flow as it was saved before Check Role was a node: the If led straight to the refusal or the approval. */
  function savedBefore(condition: string, withLocals: boolean) {
    const { project, approval, lookup } = invoiceProject();
    const check = approval.nodes.find((node) => node.name === "NeedsFinanceApproval")!;
    const get = approval.nodes.find((node) => node.type === "runRepositoryAction" && node.name === "GetInvoice")!;
    const denied = approval.nodes.find((node) => node.name === "RequireFinanceApproval")!;
    const gate = approval.nodes.find((node) => node.type === "checkRole")!;
    const approve = approval.nodes.find((node) => node.type === "runRepositoryAction" && node.name === "ApproveInvoice")!;
    const output = lookup.outputs[0];
    const previous = {
      ...approval,
      locals: withLocals ? approval.locals : [],
      nodes: approval.nodes.filter((node) => node.id !== gate.id).map((node) => {
        if (node.id === check.id) return { ...node, props: { condition } };
        if (node.id === get.id) return { ...node, props: withLocals ? get.props : { actionId: lookup.id } };
        if (node.id === denied.id) return { ...node, props: withLocals ? denied.props : { status: "400", message: '"Invoice is above the approval limit"' } };
        return node;
      }),
      edges: [
        ...approval.edges.filter((edge) => edge.from !== check.id && edge.from !== gate.id && edge.to !== gate.id),
        { id: "old-true", from: check.id, port: "true", to: denied.id },
        { id: "old-false", from: check.id, port: "false", to: approve.id },
      ],
    };
    const saved = {
      ...project,
      elements: project.elements.filter((element) => withLocals || element.id !== output.refStructureId).map((element) => {
        if (element.id === approval.id) return previous;
        if (element.id === lookup.id && !withLocals) return { ...lookup, outputs: [] };
        return element;
      }),
    };
    return { saved, approval, lookup, check, get, denied, approve, gate };
  }

  function expectCheckRoleNode(upgraded: ReturnType<typeof upgradeProjects>[number], ids: ReturnType<typeof savedBefore>) {
    const migrated = upgraded.elements.find((element): element is ServerActionElement => element.kind === "serverAction" && element.id === ids.approval.id)!;
    const role = upgraded.elements.find((element) => element.kind === "role" && element.name === "Finance")!;
    const gates = migrated.nodes.filter((node) => node.type === "checkRole");
    expect(gates).toHaveLength(1);
    expect(gates[0].props.roleId).toBe(role.id);
    const lead = (from: string, port: string) => migrated.edges.find((edge) => edge.from === from && edge.port === port)?.to;
    expect(migrated.nodes.find((node) => node.id === ids.check.id)?.props.condition).toBe("Invoice.Total > TextToDecimal(ApprovalLimit)");
    expect(lead(ids.check.id, "true")).toBe(gates[0].id);
    expect(lead(gates[0].id, "denied")).toBe(ids.denied.id);
    expect(lead(gates[0].id, "granted")).toBe(ids.approve.id);
    expect(lead(ids.check.id, "false")).toBe(ids.approve.id);
    expect(migrated.nodes.find((node) => node.id === ids.denied.id)?.props.status).toBe("403");
    expect(validateProject(upgraded)).toEqual([]);
    expect(upgradeProjects([upgraded])[0].elements.find((element) => element.id === ids.approval.id)).toEqual(migrated);
    return migrated;
  }

  it("updates the saved example and keeps the bindings stable on subsequent upgrades", () => {
    const ids = savedBefore("GetInvoice.Total > ApprovalLimit", false);
    const [upgraded] = upgradeProjects([ids.saved]);
    const migrated = expectCheckRoleNode(upgraded, ids);
    const migratedOutput = (upgraded.elements.find((element) => element.id === ids.lookup.id) as RepositoryActionElement).outputs[0];
    expect(migrated.nodes.find((node) => node.id === ids.get.id)?.props[`out:${migratedOutput.id}`]).toBe(migrated.locals[0].id);
  });

  it("moves the role function that was in the condition into a Check Role node", () => {
    const ids = savedBefore("Invoice.Total > TextToDecimal(ApprovalLimit) and not CheckFinanceRole()", true);
    expectCheckRoleNode(upgradeProjects([ids.saved])[0], ids);
  });
});

describe("the Check Role node", () => {
  it("needs a role, and only belongs in a Server Action", () => {
    const { project, approval, lookup } = invoiceProject();
    const gate = approval.nodes.find((node) => node.type === "checkRole")!;
    const messages = (changed: typeof project) => validateProject(changed).map((issue) => issue.message);
    const cleared = { ...project, elements: project.elements.map((element) => element.id === approval.id ? patchNode(approval, gate.id, { props: { roleId: "" } }) : element) };
    expect(messages(cleared)).toContain(`${gate.name} in ${approval.name} needs a role to check.`);
    const misplaced = { ...project, elements: project.elements.map((element) => element.id === lookup.id ? { ...lookup, nodes: [...lookup.nodes, { ...gate, id: "gate" }], edges: [...lookup.edges, { id: "to-gate", from: lookup.nodes[0].id, port: "out", to: "gate" }] } : element) };
    expect(messages(misplaced)).toContain("Who may do something is business logic. Check the role in a Server Action.");
  });
});
