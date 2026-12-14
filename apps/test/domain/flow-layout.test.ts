import { describe, expect, it } from "vitest";
import { buildElement, createProject } from "../../src/domain/factories";
import { addNode, connect, insertOnEdge, moveNode } from "../../src/domain/flow";
import { autoLayoutFlow, findFlowLayoutIssues } from "../../src/domain/flow-layout";
import type { RepositoryActionElement, ServerActionElement } from "../../src/domain/model";
import { validateProject } from "../../src/domain/validate";

function baseProject() {
  return createProject({ name: "Test", description: "", kind: "backend", stackId: "express", colorId: "blue" });
}

describe("findFlowLayoutIssues", () => {
  it("warns when two flow nodes overlap", () => {
    const p = baseProject();
    let action = buildElement("serverAction", "OverlapTest") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "assign", 200, 40);
    p.elements.push(action);

    const warnings = validateProject(p).filter((issue) => issue.severity === "warning" && issue.elementId === action.id);
    expect(warnings.some((w) => w.message.includes("overlaps"))).toBe(true);
    expect(warnings.every((w) => typeof w.nodeId === "string" && w.nodeId.length > 0)).toBe(true);
  });

  it("warns when a flow line passes behind another node", () => {
    let action = buildElement("serverAction", "OccludedEdge") as ServerActionElement;
    const [start, end] = action.nodes;
    action = addNode(action, "log", 200, 120);
    // Start (y=40) -> End (y=220) passes straight through Log (y=120)
    action = moveNode(action, start.id, 200, 40);
    action = moveNode(action, end.id, 200, 220);
    const issues = findFlowLayoutIssues(action);
    expect(issues.some((i) => i.message.includes("passes behind"))).toBe(true);
  });

  it("warns when same-row branches cross each other like cramped GetJobGradeService", () => {
    const action: ServerActionElement = {
      id: "srv-get",
      kind: "serverAction",
      name: "GetJobGradeService",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [
        { id: "n-start", type: "start", name: "Start", x: 220, y: 60, props: {}, assignments: [] },
        { id: "n-check-id", type: "if", name: "CheckId", x: 220, y: 160, props: { condition: "True" }, assignments: [] },
        { id: "n-400", type: "raiseException", name: "BadRequest400", x: 460, y: 160, props: { status: "400" }, assignments: [] },
        { id: "n-call", type: "assign", name: "CallGetRepo", x: 220, y: 270, props: {}, assignments: [] },
        { id: "n-resp", type: "httpResponse", name: "Respond200", x: 220, y: 380, props: { status: "200" }, assignments: [] },
      ],
      edges: [
        { id: "e-1", from: "n-start", to: "n-check-id", port: "out" },
        { id: "e-2", from: "n-check-id", to: "n-400", port: "true" },
        { id: "e-3", from: "n-check-id", to: "n-call", port: "false" },
        { id: "e-4", from: "n-call", to: "n-resp", port: "out" },
      ],
    };

    const issues = findFlowLayoutIssues(action);
    expect(issues.some((i) => i.message.includes("cross or overlap"))).toBe(true);

    const tidied = autoLayoutFlow(action, 20);
    expect(findFlowLayoutIssues(tidied)).toEqual([]);
  });

  it("does not warn when two branches cleanly merge into a shared target", () => {
    let action = buildElement("serverAction", "CleanMerge") as ServerActionElement;
    const [start, end] = action.nodes;
    action = { ...action, edges: [] };
    action = addNode(action, "if", 200, 140);
    const check = action.nodes.find((n) => n.type === "if")!;
    action = addNode(action, "assign", 40, 280);
    const left = action.nodes.find((n) => n.type === "assign")!;
    action = addNode(action, "log", 360, 280);
    const right = action.nodes.find((n) => n.type === "log")!;
    action = moveNode(action, end.id, 200, 420);
    action = connect(action, start.id, "out", check.id);
    action = connect(action, check.id, "true", left.id);
    action = connect(action, check.id, "false", right.id);
    action = connect(action, left.id, "out", end.id);
    action = connect(action, right.id, "out", end.id);

    expect(findFlowLayoutIssues(action)).toEqual([]);
  });
});

describe("autoLayoutFlow", () => {
  it("tidies multi-branch guards, repository exception handlers, and loops with 0 layout warnings", () => {
    // 1. Multi-guard ServerAction
    const multiGuard: ServerActionElement = {
      id: "srv-create",
      kind: "serverAction",
      name: "CreateJobGradeService",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [
        { id: "s", type: "start", name: "Start", x: 220, y: 60, props: {}, assignments: [] },
        { id: "r", type: "checkRole", name: "RequireHRAdmin", x: 220, y: 160, props: {}, assignments: [] },
        { id: "e403", type: "raiseException", name: "Forbidden403", x: 460, y: 160, props: { status: "403" }, assignments: [] },
        { id: "v1", type: "if", name: "ValidateRequired", x: 220, y: 270, props: { condition: "True" }, assignments: [] },
        { id: "e422a", type: "raiseException", name: "Unprocessable422", x: 460, y: 270, props: { status: "422" }, assignments: [] },
        { id: "v2", type: "if", name: "ValidateSalary", x: 220, y: 380, props: { condition: "False" }, assignments: [] },
        { id: "e422b", type: "raiseException", name: "SalaryRange422", x: 460, y: 380, props: { status: "422" }, assignments: [] },
        { id: "c", type: "runRepositoryAction", name: "CallCreateRepo", x: 220, y: 490, props: {}, assignments: [] },
        { id: "ok", type: "httpResponse", name: "Respond201", x: 220, y: 600, props: { status: "201" }, assignments: [] },
      ],
      edges: [
        { id: "e1", from: "s", to: "r", port: "out" },
        { id: "e2", from: "r", to: "e403", port: "denied" },
        { id: "e3", from: "r", to: "v1", port: "granted" },
        { id: "e4", from: "v1", to: "e422a", port: "true" },
        { id: "e5", from: "v1", to: "v2", port: "false" },
        { id: "e6", from: "v2", to: "e422b", port: "true" },
        { id: "e7", from: "v2", to: "c", port: "false" },
        { id: "e8", from: "c", to: "ok", port: "out" },
      ],
    };
    const tidiedGuard = autoLayoutFlow(multiGuard, 20);
    expect(findFlowLayoutIssues(tidiedGuard)).toEqual([]);
    for (const n of tidiedGuard.nodes) {
      expect(n.x % 20).toBe(0);
      expect(n.y % 20).toBe(0);
    }

    // 2. Repository action with AllExceptions -> RaiseError stacked on top of Start
    let repo = buildElement("repositoryAction", "StackedRepo") as RepositoryActionElement;
    repo = moveNode(repo, repo.nodes.find((n) => n.type === "exceptionHandler")!.id, 200, 40);
    const tidiedRepo = autoLayoutFlow(repo, 20);
    expect(findFlowLayoutIssues(tidiedRepo)).toEqual([]);

    // 3. Cyclic flow does not hang and produces clean layout
    let cyclic = buildElement("serverAction", "RetryLoop") as ServerActionElement;
    const [start, end] = cyclic.nodes;
    cyclic = { ...cyclic, edges: [] };
    cyclic = addNode(cyclic, "if", 200, 120);
    const check = cyclic.nodes.find((n) => n.type === "if")!;
    cyclic = connect(cyclic, start.id, "out", check.id);
    cyclic = connect(cyclic, check.id, "true", check.id);
    cyclic = connect(cyclic, check.id, "false", end.id);
    const tidiedCycle = autoLayoutFlow(cyclic, 20);
    expect(tidiedCycle.nodes).toHaveLength(3);

    // 4. ForEach loop with inner If + skip-layer done -> End (FindInviteByHash topology) produces 0 layout warnings
    const findInvite: RepositoryActionElement = {
      id: "repo-find-invite",
      kind: "repositoryAction",
      name: "FindInviteByHash",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [
        { id: "start", type: "start", name: "Start", x: 100, y: 40, props: {}, assignments: [] },
        { id: "list", type: "entityAction", name: "FindInviteByHash1", x: 100, y: 120, props: { action: "List" }, assignments: [] },
        { id: "loop", type: "forEach", name: "ForEachToken", x: 100, y: 200, props: {}, assignments: [] },
        { id: "match", type: "if", name: "MatchesHash", x: 100, y: 280, props: { condition: "True" }, assignments: [] },
        { id: "found", type: "assign", name: "SetFoundToken", x: 100, y: 360, props: {}, assignments: [] },
        { id: "end", type: "end", name: "End", x: 100, y: 440, props: {}, assignments: [] },
        { id: "ex", type: "exceptionHandler", name: "AllExceptions", x: 300, y: 40, props: {}, assignments: [] },
        { id: "raise", type: "raiseException", name: "RaiseError", x: 300, y: 120, props: {}, assignments: [] },
      ],
      edges: [
        { id: "e1", from: "start", to: "list", port: "out" },
        { id: "e2", from: "list", to: "loop", port: "out" },
        { id: "e3", from: "loop", to: "match", port: "each" },
        { id: "e4", from: "match", to: "found", port: "true" },
        { id: "e5", from: "found", to: "end", port: "out" },
        { id: "e6", from: "match", to: "loop", port: "false" },
        { id: "e7", from: "loop", to: "end", port: "done" },
        { id: "e8", from: "ex", to: "raise", port: "out" },
      ],
    };
    const tidiedInvite = autoLayoutFlow(findInvite, 24);
    expect(findFlowLayoutIssues(tidiedInvite)).toEqual([]);

    // 5. Simple ForEach -> each -> Assign -> ForEach, done -> End produces 0 layout warnings
    const simpleLoop: RepositoryActionElement = {
      id: "repo-simple-loop",
      kind: "repositoryAction",
      name: "SimpleLoop",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [
        { id: "s", type: "start", name: "Start", x: 100, y: 40, props: {}, assignments: [] },
        { id: "l", type: "forEach", name: "Loop", x: 100, y: 120, props: {}, assignments: [] },
        { id: "a", type: "assign", name: "Step", x: 100, y: 200, props: {}, assignments: [] },
        { id: "e", type: "end", name: "End", x: 100, y: 280, props: {}, assignments: [] },
      ],
      edges: [
        { id: "e1", from: "s", to: "l", port: "out" },
        { id: "e2", from: "l", to: "a", port: "each" },
        { id: "e3", from: "a", to: "l", port: "out" },
        { id: "e4", from: "l", to: "e", port: "done" },
      ],
    };
    expect(findFlowLayoutIssues(autoLayoutFlow(simpleLoop, 24))).toEqual([]);

    // 6. Asymmetric If (short FeedbackMessage1 -> End vs long Assign1 -> Assign2 -> Assign3 -> FeedbackMessage2 -> End)
    const asymmetricIf: ServerActionElement = {
      id: "ca-asym",
      kind: "serverAction",
      name: "SimpanPO",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [
        { id: "s", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        { id: "c", type: "if", name: "If1", x: 0, y: 0, props: { condition: "True" }, assignments: [] },
        { id: "fb1", type: "feedbackMessage", name: "FeedbackMessage1", x: 0, y: 0, props: {}, assignments: [] },
        { id: "a1", type: "assign", name: "Assign1", x: 0, y: 0, props: {}, assignments: [] },
        { id: "a2", type: "assign", name: "Assign2", x: 0, y: 0, props: {}, assignments: [] },
        { id: "a3", type: "assign", name: "Assign3", x: 0, y: 0, props: {}, assignments: [] },
        { id: "fb2", type: "feedbackMessage", name: "FeedbackMessage2", x: 0, y: 0, props: {}, assignments: [] },
        { id: "e", type: "end", name: "End", x: 0, y: 0, props: {}, assignments: [] },
      ],
      edges: [
        { id: "e1", from: "s", to: "c", port: "out" },
        { id: "e2", from: "c", to: "fb1", port: "true" },
        { id: "e3", from: "fb1", to: "e", port: "out" },
        { id: "e4", from: "c", to: "a1", port: "false" },
        { id: "e5", from: "a1", to: "a2", port: "out" },
        { id: "e6", from: "a2", to: "a3", port: "out" },
        { id: "e7", from: "a3", to: "fb2", port: "out" },
        { id: "e8", from: "fb2", to: "e", port: "out" },
      ],
    };
    expect(findFlowLayoutIssues(autoLayoutFlow(asymmetricIf, 24))).toEqual([]);

    // 7. Nested If (SimpanPO topology: FeedbackMessage1 -> End must not cross Assign1 -> Assign2 -> Assign3 -> FeedbackMessage2)
    const simpanPO: ServerActionElement = {
      id: "ca-simpan-po",
      kind: "serverAction",
      name: "SimpanPO",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [
        { id: "s", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        { id: "if1", type: "if", name: "If1", x: 0, y: 0, props: { condition: "True" }, assignments: [] },
        { id: "fb1", type: "feedbackMessage", name: "FeedbackMessage1", x: 0, y: 0, props: {}, assignments: [] },
        { id: "if2", type: "if", name: "If2", x: 0, y: 0, props: { condition: "True" }, assignments: [] },
        { id: "a1", type: "assign", name: "Assign1", x: 0, y: 0, props: {}, assignments: [] },
        { id: "a2", type: "assign", name: "Assign2", x: 0, y: 0, props: {}, assignments: [] },
        { id: "a3", type: "assign", name: "Assign3", x: 0, y: 0, props: {}, assignments: [] },
        { id: "fb2", type: "feedbackMessage", name: "FeedbackMessage2", x: 0, y: 0, props: {}, assignments: [] },
        { id: "fb3", type: "feedbackMessage", name: "FeedbackMessage3", x: 0, y: 0, props: {}, assignments: [] },
        { id: "e", type: "end", name: "End", x: 0, y: 0, props: {}, assignments: [] },
      ],
      edges: [
        { id: "e1", from: "s", to: "if1", port: "out" },
        { id: "e2", from: "if1", to: "fb1", port: "true" },
        { id: "e3", from: "if1", to: "if2", port: "false" },
        { id: "e4", from: "if2", to: "a1", port: "true" },
        { id: "e5", from: "a1", to: "a2", port: "out" },
        { id: "e6", from: "a2", to: "a3", port: "out" },
        { id: "e7", from: "a3", to: "fb2", port: "out" },
        { id: "e8", from: "if2", to: "fb3", port: "false" },
        { id: "e9", from: "fb1", to: "e", port: "out" },
        { id: "e10", from: "fb2", to: "e", port: "out" },
        { id: "e11", from: "fb3", to: "e", port: "out" },
      ],
    };
    expect(findFlowLayoutIssues(autoLayoutFlow(simpanPO, 24))).toEqual([]);

    // 8. Shorter Nested If (SimpanStokMasuk topology: 2 assigns)
    const simpanStok: ServerActionElement = {
      ...simpanPO,
      id: "ca-simpan-stok",
      name: "SimpanStokMasuk",
      nodes: simpanPO.nodes.filter((n) => n.id !== "a3"),
      edges: [
        { id: "e1", from: "s", to: "if1", port: "out" },
        { id: "e2", from: "if1", to: "fb1", port: "true" },
        { id: "e3", from: "if1", to: "if2", port: "false" },
        { id: "e4", from: "if2", to: "a1", port: "true" },
        { id: "e5", from: "a1", to: "a2", port: "out" },
        { id: "e7", from: "a2", to: "fb2", port: "out" },
        { id: "e8", from: "if2", to: "fb3", port: "false" },
        { id: "e9", from: "fb1", to: "e", port: "out" },
        { id: "e10", from: "fb2", to: "e", port: "out" },
        { id: "e11", from: "fb3", to: "e", port: "out" },
      ],
    };
    expect(findFlowLayoutIssues(autoLayoutFlow(simpanStok, 24))).toEqual([]);
  });
});

describe("loop returns sharing one bus", () => {
  it("does not flag two back edges into the same ForEach as crossing", () => {
    const action = {
      name: "CheckSkuUnique",
      kind: "clientAction" as const,
      nodes: [{"id": "n1", "type": "start", "name": "Start", "x": 312, "y": 48, "props": {}, "assignments": []}, {"id": "n2", "type": "end", "name": "End", "x": 312, "y": 384, "props": {}, "assignments": []}, {"id": "n3", "type": "assign", "name": "Assign1", "x": 312, "y": 144, "props": {}, "assignments": []}, {"id": "n4", "type": "forEach", "name": "ForEach1", "x": 312, "y": 264, "props": {}, "assignments": []}, {"id": "n5", "type": "if", "name": "If1", "x": 72, "y": 384, "props": {}, "assignments": [], "flipped": true}, {"id": "n6", "type": "assign", "name": "Assign2", "x": 72, "y": 528, "props": {}, "assignments": []}],
      edges: [{"id": "e1", "from": "n1", "to": "n3", "port": "out"}, {"id": "e2", "from": "n3", "to": "n4", "port": "out"}, {"id": "e3", "from": "n4", "to": "n5", "port": "each"}, {"id": "e4", "from": "n5", "to": "n6", "port": "true"}, {"id": "e5", "from": "n6", "to": "n4", "port": "out"}, {"id": "e6", "from": "n5", "to": "n4", "port": "false"}, {"id": "e7", "from": "n4", "to": "n2", "port": "done"}],
    };
    const issues = findFlowLayoutIssues(action as unknown as Parameters<typeof findFlowLayoutIssues>[0]);
    expect(issues.filter((i) => i.message.includes("cross or overlap"))).toEqual([]);
  });
});
