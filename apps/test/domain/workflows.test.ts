import { describe, expect, it } from "vitest";
import { buildElement, createProject } from "../../src/domain/factories";
import { addNode, connect, nodesFor, patchNode, portsOf } from "../../src/domain/flow";
import type {
  ExposedServiceElement,
  NodeType,
  ServerActionElement,
  StructureElement,
  TimerElement,
  WorkflowElement,
} from "../../src/domain/model";
import { runFlow, type RunLine } from "../../src/domain/run";
import { seedProjects } from "../../src/domain/seed";
import { foldersFor } from "../../src/domain/tree";
import { validateProject } from "../../src/domain/validate";
import { findFlowLayoutIssues } from "../../src/domain/flow-layout";
import { appendWorkflowStep, autoLayoutWorkflow, computeWorkflowEdgeRoutes, workflowNodeSize } from "../../src/domain/workflows";

function backendProject() {
  return createProject({
    name: "WorkflowBackend",
    description: "",
    kind: "backend",
    stackId: "go",
    colorId: "teal",
  });
}

function addFlowNode(
  flow: WorkflowElement | ServerActionElement,
  type: NodeType,
  patch: Parameters<typeof patchNode>[2] = {},
): [WorkflowElement | ServerActionElement, string] {
  const withNode = addNode(flow, type, 200, 120);
  const id = withNode.nodes[withNode.nodes.length - 1].id;
  return [patchNode(withNode, id, patch), id];
}

describe("Workflows in Logic", () => {
  it("places Workflows in the Logic tab only for backend and fullstack projects", () => {
    expect(foldersFor("logic", "backend").some((f) => f.kind === "workflow")).toBe(true);
    expect(foldersFor("logic", "fullstack").some((f) => f.kind === "workflow")).toBe(true);
    expect(foldersFor("logic", "frontend").some((f) => f.kind === "workflow")).toBe(false);
    expect(foldersFor("logic", "database").some((f) => f.kind === "workflow")).toBe(false);
    expect(foldersFor("logic", "design").some((f) => f.kind === "workflow")).toBe(false);
    expect(foldersFor("handlers", "backend").some((f) => f.kind === "workflow")).toBe(false);
  });

  it("exposes the curated 11-node palette for workflows and enforces Clean Architecture", () => {
    const types = nodesFor("workflow").map((def) => def.type).sort();
    expect(types).toEqual([
      "assign",
      "comment",
      "end",
      "forEach",
      "humanApproval",
      "if",
      "log",
      "runServerAction",
      "startWorkflow",
      "switch",
      "wait",
    ]);

    const project = backendProject();
    let wf = buildElement("workflow", "BadWorkflow") as WorkflowElement;
    const start = wf.nodes.find((n) => n.type === "start")!;
    const end = wf.nodes.find((n) => n.type === "end")!;
    wf = { ...wf, edges: [] };
    const [wf2, entityNodeId] = addFlowNode(wf, "entityAction", { name: "DirectTable" });
    wf = wf2 as WorkflowElement;
    wf = connect(connect(wf, start.id, "out", entityNodeId), entityNodeId, "out", end.id);
    project.elements = [wf];

    const messages = validateProject(project).map((issue) => issue.message);
    expect(messages.some((m) => /Table Actions belong in a Repository Action, not a Workflow/.test(m))).toBe(true);
  });

  it("validates Wait, Approval, Start Workflow, and Handler targets", () => {
    const project = backendProject();
    const role = buildElement("role", "Finance");

    let invalidWf = buildElement("workflow", "InvalidFlow") as WorkflowElement;
    const start = invalidWf.nodes.find((n) => n.type === "start")!;
    const end = invalidWf.nodes.find((n) => n.type === "end")!;
    invalidWf = { ...invalidWf, edges: [] };
    const [wfWithWait, waitId] = addFlowNode(invalidWf, "wait", {
      props: { mode: "event", eventName: "", timeout: "0" },
    });
    const [wfWithApproval, approvalId] = addFlowNode(wfWithWait, "humanApproval", {
      props: { roleId: "", useTimeout: "true", timeout: "0" },
    });
    invalidWf = wfWithApproval as WorkflowElement;
    invalidWf = connect(invalidWf, start.id, "out", waitId);
    invalidWf = connect(invalidWf, waitId, "received", approvalId);
    invalidWf = connect(invalidWf, waitId, "timeout", end.id);
    invalidWf = connect(invalidWf, approvalId, "approved", end.id);
    invalidWf = connect(invalidWf, approvalId, "rejected", end.id);
    invalidWf = connect(invalidWf, approvalId, "timeout", end.id);

    let starter = buildElement("serverAction", "Starter") as ServerActionElement;
    const sStart = starter.nodes.find((n) => n.type === "start")!;
    const sEnd = starter.nodes.find((n) => n.type === "end")!;
    starter = { ...starter, edges: [] };
    const [starter2, swId] = addFlowNode(starter, "startWorkflow", { props: { workflowId: "" } });
    starter = connect(connect(starter2, sStart.id, "out", swId), swId, "out", sEnd.id) as ServerActionElement;

    project.elements = [role, invalidWf, starter];
    const msgs = validateProject(project).map((issue) => issue.message);
    expect(msgs.some((m) => /Enter an event name to wait for/.test(m))).toBe(true);
    expect(msgs.some((m) => /Timeout: enter a whole number/.test(m))).toBe(true);
    expect(msgs.some((m) => /needs an approver role/.test(m))).toBe(true);
    expect(msgs.some((m) => /needs a Workflow to start/.test(m))).toBe(true);

    // Valid Timer and ExposedService targeting a Workflow should pass validation.
    const validWf = buildElement("workflow", "ValidFlow") as WorkflowElement;
    const timer: TimerElement = {
      ...(buildElement("timer", "DailyFlow") as TimerElement),
      actionId: validWf.id,
    };
    const svc: ExposedServiceElement = {
      ...(buildElement("exposedService", "FlowApi") as ExposedServiceElement),
      operations: [{ id: "op1", name: "Start", httpMethod: "POST", route: "/start", actionId: validWf.id }],
    };
    project.elements = [validWf, timer, svc];
    expect(validateProject(project).some((i) => i.id === "project:redis-required" && i.severity === "error")).toBe(true);
    project.redis = { enabled: true, host: "redis", port: 6379 };
    expect(validateProject(project)).toEqual([]);
  });

  it("prunes stale outgoing edges when Wait mode or Approval timeout toggles", () => {
    let wf = buildElement("workflow", "ToggleFlow") as WorkflowElement;
    const start = wf.nodes.find((n) => n.type === "start")!;
    const end = wf.nodes.find((n) => n.type === "end")!;
    wf = { ...wf, edges: [] };

    const [wf1, waitId] = addFlowNode(wf, "wait", { props: { mode: "event", eventName: "Paid" } });
    const [wf2, approvalId] = addFlowNode(wf1, "humanApproval", { props: { useTimeout: "true" } });
    wf = wf2 as WorkflowElement;
    wf = connect(wf, start.id, "out", waitId);
    wf = connect(wf, waitId, "received", approvalId);
    wf = connect(wf, waitId, "timeout", end.id);
    wf = connect(wf, approvalId, "approved", end.id);
    wf = connect(wf, approvalId, "rejected", end.id);
    wf = connect(wf, approvalId, "timeout", end.id);

    expect(portsOf(wf.nodes.find((n) => n.id === waitId)!)).toEqual(["received", "timeout"]);
    expect(portsOf(wf.nodes.find((n) => n.id === approvalId)!)).toEqual(["approved", "rejected", "timeout"]);

    wf = patchNode(wf, waitId, { props: { mode: "duration" } });
    expect(portsOf(wf.nodes.find((n) => n.id === waitId)!)).toEqual(["out"]);
    expect(wf.edges.some((e) => e.from === waitId)).toBe(false);

    wf = patchNode(wf, approvalId, { props: { useTimeout: "false" } });
    expect(portsOf(wf.nodes.find((n) => n.id === approvalId)!)).toEqual(["approved", "rejected"]);
    expect(wf.edges.some((e) => e.from === approvalId && e.port === "timeout")).toBe(false);
    expect(wf.edges.some((e) => e.from === approvalId && e.port === "approved")).toBe(true);
  });

  it("executes Wait (duration & event), Approval branches, and Start Workflow in runFlow", async () => {
    const project = backendProject();
    const role = buildElement("role", "Finance");
    const outStruct = buildElement("structure", "ResultPayload") as StructureElement;
    outStruct.attributes = [{ id: "a1", name: "Text", dataType: "text" }];

    // Child workflow: Wait (duration) -> Wait (event) -> Approval -> Log -> End
    let wf = buildElement("workflow", "ChildFlow") as WorkflowElement;
    wf.outputs = [{ id: "o1", name: "Result", dataType: "structure", refStructureId: outStruct.id }];
    const wfStart = wf.nodes.find((n) => n.type === "start")!;
    const wfEnd = wf.nodes.find((n) => n.type === "end")!;
    wf = { ...wf, edges: [] };

    const [wf1, waitDurId] = addFlowNode(wf, "wait", {
      name: "Pause1h",
      props: { mode: "duration", wait: "1", waitUnit: "hours" },
    });
    const [wf2, waitEvtId] = addFlowNode(wf1, "wait", {
      name: "WaitPayment",
      props: { mode: "event", eventName: "PaymentReceived", timeout: "2", timeoutUnit: "hours", testOutcome: "received" },
    });
    const [wf3, appId] = addFlowNode(wf2, "humanApproval", {
      name: "FinanceCheck",
      props: { roleId: role.id, summary: '"Review"', useTimeout: "true", timeout: "1", timeoutUnit: "days", testOutcome: "timeout" },
    });
    const [wf4, assignId] = addFlowNode(wf3, "assign", {
      name: "SaveOutcome",
      assignments: [{ id: "as1", variableId: "o1", field: "Text", value: 'WaitPayment.Outcome + ":" + FinanceCheck.Outcome' }],
    });
    wf = wf4 as WorkflowElement;
    wf = connect(wf, wfStart.id, "out", waitDurId);
    wf = connect(wf, waitDurId, "out", waitEvtId);
    wf = connect(wf, waitEvtId, "received", appId);
    wf = connect(wf, waitEvtId, "timeout", wfEnd.id);
    wf = connect(wf, appId, "approved", wfEnd.id);
    wf = connect(wf, appId, "rejected", wfEnd.id);
    wf = connect(wf, appId, "timeout", assignId);
    wf = connect(wf, assignId, "out", wfEnd.id);

    // Server Action that launches ChildFlow via Start Workflow
    let launcher = buildElement("serverAction", "LaunchOrder") as ServerActionElement;
    launcher.outputs = [{ id: "lo1", name: "Launch", dataType: "structure", refStructureId: outStruct.id }];
    const lStart = launcher.nodes.find((n) => n.type === "start")!;
    const lEnd = launcher.nodes.find((n) => n.type === "end")!;
    launcher = { ...launcher, edges: [] };
    const [l1, swId] = addFlowNode(launcher, "startWorkflow", {
      name: "LaunchChild",
      props: { workflowId: wf.id },
    });
    const [l2, lAssignId] = addFlowNode(l1, "assign", {
      name: "SaveRunId",
      assignments: [{ id: "las1", variableId: "lo1", field: "Text", value: "LaunchChild.RunId" }],
    });
    launcher = connect(connect(connect(l2, lStart.id, "out", swId), swId, "out", lAssignId), lAssignId, "out", lEnd.id) as ServerActionElement;

    project.elements = [role, outStruct, wf, launcher];

    const lines: RunLine[] = [];
    let outputs: Record<string, unknown> = {};
    const ok = await runFlow(project, launcher, {
      onLine: (line) => lines.push(line),
      onResult: (capture) => {
        outputs = capture.outputs;
      },
    });
    expect(ok).toBe(true);
    expect(outputs.Launch).toEqual({ Text: "wf-1" });
    expect(lines.some((l) => l.text.includes("Started workflow ChildFlow (wf-1)"))).toBe(true);
    expect(lines.some((l) => l.text.includes("Running workflow ChildFlow"))).toBe(true);
    expect(lines.some((l) => l.text.includes("Waited 1h (skipped in test run)"))).toBe(true);
    expect(lines.some((l) => l.text.includes('Waiting for event "PaymentReceived" -> received'))).toBe(true);
    expect(lines.some((l) => l.text.includes("Approval (Finance): Review -> timeout"))).toBe(true);

    // Also run ChildFlow directly to check WaitPayment.Outcome + FinanceCheck.Outcome
    let wfOutputs: Record<string, unknown> = {};
    const wfOk = await runFlow(project, wf, {
      onLine: () => {},
      onResult: (capture) => {
        wfOutputs = capture.outputs;
      },
    });
    expect(wfOk).toBe(true);
    expect(wfOutputs.Result).toEqual({ Text: "received:timeout" });
  });

  it("seeds valid InvoiceApprovalFlow in Invoice API and Invoice Suite", async () => {
    const projects = seedProjects();
    for (const id of ["invoice-api", "invoice-suite"]) {
      const project = projects.find((entry) => entry.id === id)!;
      const workflow = project.elements.find(
        (entry): entry is WorkflowElement => entry.kind === "workflow" && entry.name === "InvoiceApprovalFlow",
      );
      expect(workflow).toBeDefined();
      const issues = validateProject(project, projects).filter((issue) => issue.elementId === workflow!.id);
      expect(issues).toEqual([]);

      const financeRole = project.elements.find((entry) => entry.kind === "role" && entry.name === "Finance");
      const approveAction = project.elements.find((entry) => entry.kind === "serverAction" && entry.name === "ApproveInvoice");
      const lines: RunLine[] = [];
      const ok = await runFlow(project, workflow!, {
        projects,
        roleIds: financeRole ? [financeRole.id] : [],
        inputs: { Request: { InvoiceId: "inv-42", Limit: 1000 } },
        onCallAction: async (callee) =>
          callee.id === approveAction?.id ? { handled: true, outputs: {} } : { handled: false },
        onLine: (line) => lines.push(line),
      });
      expect(ok).toBe(true);
      expect(lines.some((line) => line.text.includes("Invoice approved by Finance"))).toBe(true);
    }
  });

  it("supports quick-append and vertical/horizontal auto-layout without overlaps", () => {
    let wf = buildElement("workflow", "QuickBuild") as WorkflowElement;
    const start = wf.nodes.find((n) => n.type === "start")!;
    wf = { ...wf, edges: [] };

    const step1 = appendWorkflowStep(wf, start.id, "out", "humanApproval", "vertical");
    wf = step1.workflow;
    const step2 = appendWorkflowStep(wf, step1.nodeId, "approved", "runServerAction", "vertical");
    wf = step2.workflow;
    const step3 = appendWorkflowStep(wf, step1.nodeId, "rejected", "log", "vertical");
    wf = step3.workflow;

    expect(wf.edges.some((e) => e.from === start.id && e.port === "out" && e.to === step1.nodeId)).toBe(true);
    expect(wf.edges.some((e) => e.from === step1.nodeId && e.port === "approved" && e.to === step2.nodeId)).toBe(true);
    expect(wf.edges.some((e) => e.from === step1.nodeId && e.port === "rejected" && e.to === step3.nodeId)).toBe(true);

    const vertical = autoLayoutWorkflow(wf, "vertical");
    const vStart = vertical.nodes.find((n) => n.id === start.id)!;
    const vApp = vertical.nodes.find((n) => n.id === step1.nodeId)!;
    const vLeft = vertical.nodes.find((n) => n.id === step2.nodeId)!;
    const vRight = vertical.nodes.find((n) => n.id === step3.nodeId)!;
    expect(vApp.y).toBeGreaterThan(vStart.y);
    expect(vLeft.y).toBe(vRight.y);
    expect(vLeft.x).not.toBe(vRight.x);

    const horizontal = autoLayoutWorkflow(wf, "horizontal");
    const hStart = horizontal.nodes.find((n) => n.id === start.id)!;
    const hApp = horizontal.nodes.find((n) => n.id === step1.nodeId)!;
    const hTop = horizontal.nodes.find((n) => n.id === step2.nodeId)!;
    const hBot = horizontal.nodes.find((n) => n.id === step3.nodeId)!;
    expect(hApp.x).toBeGreaterThan(hStart.x);
    expect(hTop.x).toBe(hBot.x);
    expect(hTop.y).not.toBe(hBot.y);
  });

  it("flags overlapping workflow nodes and fixes all layout issues with autoLayoutWorkflow", () => {
    const project = backendProject();
    const role = buildElement("role", "Manager");
    let wf = buildElement("workflow", "OverlapTest") as WorkflowElement;
    const start = wf.nodes.find((n) => n.type === "start")!;
    const end = wf.nodes.find((n) => n.type === "end")!;
    wf = { ...wf, edges: [] };

    const [wf1, appId] = addFlowNode(wf, "humanApproval", {
      name: "ManagerApproval",
      props: { roleId: role.id, useTimeout: "true", timeout: "2", timeoutUnit: "days" },
    });
    const [wf2, logOkId] = addFlowNode(wf1, "log", { name: "LogApproved", props: { message: '"ok"' } });
    const [wf3, logRejId] = addFlowNode(wf2, "log", { name: "LogRejected", props: { message: '"no"' } });
    const [wf4, logTimeId] = addFlowNode(wf3, "log", { name: "LogTimeout", props: { message: '"late"' } });
    wf = wf4 as WorkflowElement;
    // Deliberately stack cards on top of each other
    wf = {
      ...wf,
      nodes: wf.nodes.map((n) => (n.id === appId || n.id === logOkId || n.id === logRejId ? { ...n, x: 200, y: 120 } : n)),
    };
    wf = connect(wf, start.id, "out", appId);
    wf = connect(wf, appId, "approved", logOkId);
    wf = connect(wf, appId, "rejected", logRejId);
    wf = connect(wf, appId, "timeout", logTimeId);
    wf = connect(wf, logOkId, "out", end.id);
    wf = connect(wf, logRejId, "out", end.id);
    wf = connect(wf, logTimeId, "out", end.id);

    project.elements = [role, wf];
    const beforeIssues = findFlowLayoutIssues(wf);
    expect(beforeIssues.length).toBeGreaterThan(0);
    const warnings = validateProject(project).filter((i) => i.severity === "warning" && i.elementId === wf.id);
    expect(warnings.length).toBeGreaterThan(0);

    const fixed = autoLayoutWorkflow(wf, "vertical");
    expect(findFlowLayoutIssues(fixed)).toEqual([]);
  });

  it("produces 0 layout issues on real HR ERP LeaveRequestApprovalWorkflow and EmployeeOnboardingWorkflow", () => {
    const wfNode = (id: string, type: NodeType, name: string, props: Record<string, string> = {}) => ({
      id,
      type,
      name,
      x: 0,
      y: 0,
      props,
      assignments: [],
    });
    const wfEdge = (id: string, from: string, port: string, to: string) => ({ id, from, port, to });

    const leaveWf: WorkflowElement = {
      ...(buildElement("workflow", "LeaveRequestApprovalWorkflow") as WorkflowElement),
      nodes: [
        wfNode("lv-start", "start", "Start"),
        wfNode("lv-mgr-app", "humanApproval", "ManagerApproval", { roleId: "r1", useTimeout: "true", timeout: "2", timeoutUnit: "days" }),
        wfNode("lv-log-esc", "log", "LogManagerEscalated"),
        wfNode("lv-dept-esc", "humanApproval", "DeptHeadEscalation", { roleId: "r2", useTimeout: "true", timeout: "2", timeoutUnit: "days" }),
        wfNode("lv-mark-esc", "assign", "MarkEscalated"),
        wfNode("lv-chk-long", "if", "CheckLongLeave", { condition: "Request.TotalDays > 3" }),
        wfNode("lv-hrbp-app", "humanApproval", "HRBPApproval", { roleId: "r3", useTimeout: "true", timeout: "2", timeoutUnit: "days" }),
        wfNode("lv-set-app-hr", "assign", "SetApprovedHR"),
        wfNode("lv-set-app-short", "assign", "SetApprovedShort"),
        wfNode("lv-set-rej-mgr", "assign", "SetRejectedManager"),
        wfNode("lv-set-rej-dept", "assign", "SetRejectedDeptHead"),
        wfNode("lv-set-rej-hr", "assign", "SetRejectedHR"),
        wfNode("lv-set-exp-dept", "assign", "SetDeptHeadExpired"),
        wfNode("lv-set-exp-hr", "assign", "SetHRExpired"),
        wfNode("lv-log-app-hr", "log", "LogHRApproved"),
        wfNode("lv-log-app-short", "log", "LogShortApproved"),
        wfNode("lv-log-rej-mgr", "log", "LogManagerRejected"),
        wfNode("lv-log-rej-dept", "log", "LogDeptHeadRejected"),
        wfNode("lv-log-rej-hr", "log", "LogHRRejected"),
        wfNode("lv-log-exp-dept", "log", "LogDeptHeadExpired"),
        wfNode("lv-log-exp-hr", "log", "LogHRExpired"),
        wfNode("lv-end", "end", "End"),
        wfNode("lv-end-mgr-rej", "end", "End"),
        wfNode("lv-end-dept-rej", "end", "End"),
        wfNode("lv-end-dept-exp", "end", "End"),
      ],
      edges: [
        wfEdge("le-1", "lv-start", "out", "lv-mgr-app"),
        wfEdge("le-2", "lv-mgr-app", "approved", "lv-chk-long"),
        wfEdge("le-3", "lv-mgr-app", "rejected", "lv-set-rej-mgr"),
        wfEdge("le-4", "lv-mgr-app", "timeout", "lv-log-esc"),
        wfEdge("le-5", "lv-log-esc", "out", "lv-dept-esc"),
        wfEdge("le-6", "lv-dept-esc", "approved", "lv-mark-esc"),
        wfEdge("le-7", "lv-mark-esc", "out", "lv-chk-long"),
        wfEdge("le-8", "lv-dept-esc", "rejected", "lv-set-rej-dept"),
        wfEdge("le-9", "lv-dept-esc", "timeout", "lv-set-exp-dept"),
        wfEdge("le-10", "lv-chk-long", "true", "lv-hrbp-app"),
        wfEdge("le-11", "lv-chk-long", "false", "lv-set-app-short"),
        wfEdge("le-12", "lv-hrbp-app", "approved", "lv-set-app-hr"),
        wfEdge("le-13", "lv-hrbp-app", "rejected", "lv-set-rej-hr"),
        wfEdge("le-14", "lv-hrbp-app", "timeout", "lv-set-exp-hr"),
        wfEdge("le-15", "lv-set-app-hr", "out", "lv-log-app-hr"),
        wfEdge("le-16", "lv-set-app-short", "out", "lv-log-app-short"),
        wfEdge("le-17", "lv-log-app-hr", "out", "lv-end"),
        wfEdge("le-18", "lv-log-app-short", "out", "lv-end"),
        wfEdge("le-19", "lv-set-rej-mgr", "out", "lv-log-rej-mgr"),
        wfEdge("le-20", "lv-log-rej-mgr", "out", "lv-end-mgr-rej"),
        wfEdge("le-21", "lv-set-rej-dept", "out", "lv-log-rej-dept"),
        wfEdge("le-22", "lv-log-rej-dept", "out", "lv-end-dept-rej"),
        wfEdge("le-23", "lv-set-rej-hr", "out", "lv-log-rej-hr"),
        wfEdge("le-24", "lv-log-rej-hr", "out", "lv-end"),
        wfEdge("le-25", "lv-set-exp-dept", "out", "lv-log-exp-dept"),
        wfEdge("le-26", "lv-log-exp-dept", "out", "lv-end-dept-exp"),
        wfEdge("le-27", "lv-set-exp-hr", "out", "lv-log-exp-hr"),
        wfEdge("le-28", "lv-log-exp-hr", "out", "lv-end"),
      ],
    };

    const onboardWf: WorkflowElement = {
      ...(buildElement("workflow", "EmployeeOnboardingWorkflow") as WorkflowElement),
      nodes: [
        wfNode("ob-start", "start", "Start"),
        wfNode("ob-hr-app", "humanApproval", "HRProvisionApproval", { roleId: "r1", useTimeout: "true", timeout: "3", timeoutUnit: "days" }),
        wfNode("ob-prep", "assign", "PrepareInvite"),
        wfNode("ob-invite", "runServerAction", "ProvisionAccount"),
        wfNode("ob-save-usr", "assign", "SaveProvisionedUser"),
        wfNode("ob-wait-act", "wait", "WaitAccountActivation", { mode: "event", eventName: "AccountActivated", timeout: "7", timeoutUnit: "days" }),
        wfNode("ob-wait-prob", "wait", "WaitProbationPeriod", { mode: "duration", wait: "90", waitUnit: "days" }),
        wfNode("ob-prob-rev", "humanApproval", "ProbationReview", { roleId: "r2", useTimeout: "true", timeout: "7", timeoutUnit: "days" }),
        wfNode("ob-set-perm", "assign", "SetPermanent"),
        wfNode("ob-set-term", "assign", "SetTerminated"),
        wfNode("ob-set-over", "assign", "SetProbationOverdue"),
        wfNode("ob-set-pend", "assign", "SetPendingActivation"),
        wfNode("ob-set-canc", "assign", "SetOnboardingCancelled"),
        wfNode("ob-log-done", "log", "LogOnboardingDone"),
        wfNode("ob-log-fail", "log", "LogProbationFailed"),
        wfNode("ob-log-over", "log", "LogProbationOverdue"),
        wfNode("ob-log-act", "log", "LogActivationTimeout"),
        wfNode("ob-log-canc", "log", "LogOnboardingCancelled"),
        wfNode("ob-end", "end", "End"),
      ],
      edges: [
        wfEdge("oe-1", "ob-start", "out", "ob-hr-app"),
        wfEdge("oe-2", "ob-hr-app", "approved", "ob-prep"),
        wfEdge("oe-3", "ob-hr-app", "rejected", "ob-set-canc"),
        wfEdge("oe-4", "ob-hr-app", "timeout", "ob-set-canc"),
        wfEdge("oe-5", "ob-prep", "out", "ob-invite"),
        wfEdge("oe-6", "ob-invite", "out", "ob-save-usr"),
        wfEdge("oe-7", "ob-save-usr", "out", "ob-wait-act"),
        wfEdge("oe-8", "ob-wait-act", "received", "ob-wait-prob"),
        wfEdge("oe-9", "ob-wait-act", "timeout", "ob-set-pend"),
        wfEdge("oe-10", "ob-wait-prob", "out", "ob-prob-rev"),
        wfEdge("oe-11", "ob-prob-rev", "approved", "ob-set-perm"),
        wfEdge("oe-12", "ob-prob-rev", "rejected", "ob-set-term"),
        wfEdge("oe-13", "ob-prob-rev", "timeout", "ob-set-over"),
        wfEdge("oe-14", "ob-set-perm", "out", "ob-log-done"),
        wfEdge("oe-15", "ob-set-term", "out", "ob-log-fail"),
        wfEdge("oe-16", "ob-set-over", "out", "ob-log-over"),
        wfEdge("oe-17", "ob-set-pend", "out", "ob-log-act"),
        wfEdge("oe-18", "ob-set-canc", "out", "ob-log-canc"),
        wfEdge("oe-19", "ob-log-done", "out", "ob-end"),
        wfEdge("oe-20", "ob-log-fail", "out", "ob-end"),
        wfEdge("oe-21", "ob-log-over", "out", "ob-end"),
        wfEdge("oe-22", "ob-log-act", "out", "ob-end"),
        wfEdge("oe-23", "ob-log-canc", "out", "ob-end"),
      ],
    };

    for (const gridSize of [20, 24]) {
      const fixedLeave = autoLayoutWorkflow(leaveWf, "vertical", gridSize);
      const fixedOnboard = autoLayoutWorkflow(onboardWf, "vertical", gridSize);
      expect(findFlowLayoutIssues(fixedOnboard, "vertical")).toEqual([]);
      expect(findFlowLayoutIssues(fixedOnboard)).toEqual([]);
      expect(findFlowLayoutIssues(fixedLeave, "vertical")).toEqual([]);
      expect(findFlowLayoutIssues(fixedLeave)).toEqual([]);

      const leaveRoutes = computeWorkflowEdgeRoutes(fixedLeave, "vertical");
      for (const route of leaveRoutes.values()) {
        const pts = route.points;
        expect(Math.abs(pts[pts.length - 2].x - pts[pts.length - 1].x)).toBeLessThan(0.5);
      }

      // Converging edges into CheckLongLeave and shared End must share one horizontal bus mergeY
      const checkMergeYs = ["le-2", "le-7"].map((id) => {
        const pts = leaveRoutes.get(id)!.points;
        return pts[pts.length - 2].y;
      });
      expect(new Set(checkMergeYs).size).toBe(1);

      const endMergeYs = ["le-17", "le-18", "le-24", "le-28"].map((id) => {
        const pts = leaveRoutes.get(id)!.points;
        return pts[pts.length - 2].y;
      });
      expect(new Set(endMergeYs).size).toBe(1);

      // Single-parent End nodes must align straight under their parent (2-point straight vertical line)
      for (const [parentId, endId, edgeId] of [
        ["lv-log-rej-dept", "lv-end-dept-rej", "le-22"],
        ["lv-log-exp-dept", "lv-end-dept-exp", "le-26"],
      ] as const) {
        const pNode = fixedLeave.nodes.find((n) => n.id === parentId)!;
        const eNode = fixedLeave.nodes.find((n) => n.id === endId)!;
        const pCenter = pNode.x + workflowNodeSize(pNode).width / 2;
        const eCenter = eNode.x + workflowNodeSize(eNode).width / 2;
        expect(Math.abs(pCenter - eCenter)).toBeLessThan(1);
        expect(leaveRoutes.get(edgeId)!.points).toHaveLength(2);
      }

      // Horizontal mode parity: 0 warnings, 90° horizontal entry, shared vertical mergeX, straight End
      const horizLeave = autoLayoutWorkflow(leaveWf, "horizontal", gridSize);
      const horizOnboard = autoLayoutWorkflow(onboardWf, "horizontal", gridSize);
      expect(findFlowLayoutIssues(horizOnboard, "horizontal")).toEqual([]);
      expect(findFlowLayoutIssues(horizOnboard)).toEqual([]);
      expect(findFlowLayoutIssues(horizLeave, "horizontal")).toEqual([]);
      expect(findFlowLayoutIssues(horizLeave)).toEqual([]);

      const hLeaveRoutes = computeWorkflowEdgeRoutes(horizLeave, "horizontal");
      for (const route of hLeaveRoutes.values()) {
        const pts = route.points;
        expect(Math.abs(pts[pts.length - 2].y - pts[pts.length - 1].y)).toBeLessThan(0.5);
      }

      const hCheckMergeXs = ["le-2", "le-7"].map((id) => {
        const pts = hLeaveRoutes.get(id)!.points;
        return pts[pts.length - 2].x;
      });
      expect(new Set(hCheckMergeXs).size).toBe(1);

      const hEndMergeXs = ["le-17", "le-18", "le-24", "le-28"].map((id) => {
        const pts = hLeaveRoutes.get(id)!.points;
        return pts[pts.length - 2].x;
      });
      expect(new Set(hEndMergeXs).size).toBe(1);

      for (const [parentId, endId, edgeId] of [
        ["lv-log-rej-dept", "lv-end-dept-rej", "le-22"],
        ["lv-log-exp-dept", "lv-end-dept-exp", "le-26"],
      ] as const) {
        const pNode = horizLeave.nodes.find((n) => n.id === parentId)!;
        const eNode = horizLeave.nodes.find((n) => n.id === endId)!;
        const pCenter = pNode.y + workflowNodeSize(pNode).height / 2;
        const eCenter = eNode.y + workflowNodeSize(eNode).height / 2;
        expect(Math.abs(pCenter - eCenter)).toBeLessThan(1);
        expect(hLeaveRoutes.get(edgeId)!.points).toHaveLength(2);
      }
    }
  });
});
