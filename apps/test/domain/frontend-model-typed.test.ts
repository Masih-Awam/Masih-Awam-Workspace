import { describe, expect, it } from "vitest";
import { computeProjectCoverage } from "../../src/domain/coverage";
import { buildElement, createProject } from "../../src/domain/factories";
import { compileFrontendModel } from "../../src/domain/frontend-model";
import { runFlow } from "../../src/domain/run";
import { runTestSuite } from "../../src/domain/test-runner";
import type {
  BlockElement,
  ClientActionElement,
  ExternalServiceElement,
  ScreenElement,
  TestSuiteElement,
  VariableElement,
} from "../../src/domain/model";

describe("declarative frontend typed actions, events, services, and exact coverage", () => {
  it("compiles typed action outputs, call mappings, block event params, session variables, and executes them", async () => {
    const project = createProject({
      name: "ReactiveApp",
      description: "",
      kind: "frontend",
      stackId: "react",
      colorId: "blue",
    });

    const svc: ExternalServiceElement = {
      ...(buildElement("externalService", "InventoryApi") as ExternalServiceElement),
      id: "svc-inv",
      protocol: "rest",
      address: "https://api.example.com",
      operations: [{ id: "op-sync", name: "SyncCount", httpMethod: "POST", route: "/counts", actionId: "" }],
    };
    project.elements.push(svc);

    const res = compileFrontendModel(
      {
        schemaVersion: 2,
        variables: [{ name: "AuthSession", type: "text", kind: "session", value: "anon" }],
        actions: [
          {
            name: "ComputeVariance",
            inputs: [
              { name: "Expected", type: "integer" },
              { name: "Counted", type: "integer" },
            ],
            outputs: [{ name: "Variance", type: "integer" }],
            steps: [
              {
                if: "Counted < 0",
                then: [{ raiseException: "Counted cannot be negative" }],
                else: [{ assign: [{ to: "Variance", value: "Counted - Expected" }] }],
              },
            ],
          },
        ],
        blocks: [
          {
            name: "CountRow",
            inputs: [{ name: "Expected", type: "integer" }],
            locals: [{ name: "Delta", type: "integer" }],
            events: [{ name: "OnRecorded", mandatory: true, params: [{ name: "Variance", type: "integer" }] }],
            actions: [
              {
                name: "SubmitRow",
                inputs: [{ name: "Counted", type: "integer" }],
                steps: [
                  {
                    run: {
                      action: "ComputeVariance",
                      inputs: { Expected: "Expected", Counted: "Counted" },
                      outputs: { Variance: "Delta" },
                    },
                  },
                  { trigger: { event: "OnRecorded", args: { Variance: "Delta" } } },
                ],
              },
            ],
          },
        ],
        screens: [
          {
            name: "Stocktake",
            route: "/stocktake",
            locals: [{ name: "LastVariance", type: "integer" }],
            actions: [
              {
                name: "HandleRecorded",
                inputs: [{ name: "Variance", type: "integer" }],
                steps: [
                  { assign: [{ to: "LastVariance", value: "Variance" }] },
                  {
                    callService: {
                      service: "InventoryApi",
                      operation: "SyncCount",
                      inputs: { variance: "Variance" },
                      outputs: { status: "AuthSession" },
                    },
                  },
                ],
              },
            ],
            widgets: [
              {
                type: "block",
                block: "CountRow",
                in: { Expected: "10" },
                on: { OnRecorded: "HandleRecorded" },
              },
            ],
          },
        ],
      },
      project,
    );

    expect(res.problems).toEqual([]);

    const sessionVar = res.elements.find((e): e is VariableElement => e.kind === "sessionVariable" && e.name === "AuthSession");
    expect(sessionVar).toBeDefined();

    const computeAction = res.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.name === "ComputeVariance");
    expect(computeAction?.outputs.map((o) => o.name)).toEqual(["Variance"]);

    const block = res.elements.find((e): e is BlockElement => e.kind === "block" && e.name === "CountRow");
    expect(block?.events[0]?.mandatory).toBe(true);
    expect(block?.events[0]?.params.map((p) => p.name)).toEqual(["Variance"]);

    const submitAction = res.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.ownerId === block?.id);
    expect(submitAction).toBeDefined();

    let triggeredArgs: Record<string, unknown> | undefined;
    const compiledProj = { ...project, elements: res.elements };
    const ok = await runFlow(compiledProj, submitAction!, {
      inputs: { Counted: 7 },
      state: new Map([[block!.inputs[0]!.id, 10]]),
      onLine: () => undefined,
      onTriggerEvent: (_eventId, args) => {
        triggeredArgs = args;
      },
    });
    expect(ok).toBe(true);
    expect(triggeredArgs).toEqual({ Variance: -3 });
  });

  it("rejects unsupported schemaVersion and unknown step keys visibly", () => {
    const project = createProject({ name: "BadModel", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const res = compileFrontendModel(
      {
        schemaVersion: 99,
        actions: [{ name: "A", steps: [{ unknownStep: true } as unknown as { feedback: string }] }],
      },
      project,
    );
    expect(res.problems.some((p) => p.includes("schemaVersion 99"))).toBe(true);
    expect(res.problems.some((p) => p.includes("unsupported step key"))).toBe(true);
  });

  it("includes scoped screen/block actions in exact 100% coverage and rejects near-100% or 0/0", async () => {
    const project = createProject({ name: "CovFrontend", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const emptyCov = computeProjectCoverage(project, {});
    expect(emptyCov.exactPass).toBe(false);
    expect(emptyCov.targets.status).toBe("fail");
    expect(emptyCov.nodes.status).toBe("not_applicable");

    const compiled = compileFrontendModel(
      {
        schemaVersion: 2,
        screens: [
          {
            name: "Home",
            route: "/",
            locals: [{ name: "Status", type: "text" }],
            actions: [
              {
                name: "Check",
                inputs: [{ name: "Ok", type: "boolean" }],
                steps: [
                  {
                    if: "Ok",
                    then: [{ assign: [{ to: "Status", value: '"ready"' }] }],
                    else: [{ assign: [{ to: "Status", value: '"blocked"' }] }],
                  },
                ],
              },
            ],
          },
        ],
        testSuites: [
          { name: "HomeScreenTest", layer: "interface", target: "Home", cases: [{ name: "Loads" }] },
          {
            name: "CheckTest",
            layer: "logic",
            target: "Check",
            owner: "Home",
            cases: [
              {
                name: "TrueBranchOnly",
                inputs: { Ok: true },
                assertions: [{ kind: "succeeded", operator: "eq", expected: "true" }],
              },
            ],
          },
        ],
      },
      project,
    );
    expect(compiled.problems).toEqual([]);
    const p2 = { ...project, elements: compiled.elements };
    const suites = p2.elements.filter((e): e is TestSuiteElement => e.kind === "testSuite");
    const results: Record<string, Awaited<ReturnType<typeof runTestSuite>>> = {};
    for (const s of suites) results[s.id] = await runTestSuite(p2, [p2], s);

    const partialCov = computeProjectCoverage(p2, results);
    expect(partialCov.byLayer.logic.targets.exactPass).toBe(true);
    expect(partialCov.byLayer.logic.branches.exactPass).toBe(false);
    expect(partialCov.exactPass).toBe(false);

    // Cover the false branch too and verify meaningfulAssertions > 0
    const logicSuite = suites.find((s) => s.layer === "logic")!;
    logicSuite.cases.push({
      id: "c-false",
      name: "FalseBranch",
      inputs: { Ok: false },
      assertions: [{ id: "a-false", kind: "succeeded", operator: "eq", expected: "true" }],
    });
    results[logicSuite.id] = await runTestSuite(p2, [p2], logicSuite);
    const fullCov = computeProjectCoverage(p2, results);
    expect(fullCov.exactPass).toBe(true);
    expect(fullCov.targets.status).toBe("pass");
    expect(fullCov.branches.status).toBe("pass");
    expect((p2.elements.find((e) => e.kind === "screen") as ScreenElement).name).toBe("Home");
  });

  it("supports caller-before-callee forward references and preserves parameter IDs across patches", () => {
    const project = createProject({ name: "TwoPassApp", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const first = compileFrontendModel(
      {
        schemaVersion: 2,
        actions: [
          {
            name: "CallerFirst",
            inputs: [{ name: "RawVal", type: "integer" }],
            outputs: [{ name: "Doubled", type: "integer" }],
            steps: [
              {
                run: {
                  action: "CalleeSecond",
                  inputs: { X: "RawVal" },
                  outputs: { Y: "Doubled" },
                },
              },
            ],
          },
          {
            name: "CalleeSecond",
            inputs: [{ name: "X", type: "integer" }],
            outputs: [{ name: "Y", type: "integer" }],
            steps: [{ assign: [{ to: "Y", value: "X * 2" }] }],
          },
        ],
      },
      project,
    );
    expect(first.problems).toEqual([]);
    const callee1 = first.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.name === "CalleeSecond")!;
    const prevInputId = callee1.inputs[0]!.id;
    const prevOutputId = callee1.outputs[0]!.id;

    // Re-compile with an updated step; parameter IDs must remain stable!
    const patched = compileFrontendModel(
      {
        schemaVersion: 2,
        actions: [
          {
            name: "CalleeSecond",
            inputs: [{ name: "X", type: "integer" }],
            outputs: [{ name: "Y", type: "integer" }],
            steps: [{ assign: [{ to: "Y", value: "X * 3" }] }],
          },
        ],
      },
      { ...project, elements: first.elements },
    );
    expect(patched.problems).toEqual([]);
    const callee2 = patched.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.name === "CalleeSecond")!;
    expect(callee2.inputs[0]!.id).toBe(prevInputId);
    expect(callee2.outputs[0]!.id).toBe(prevOutputId);
  });
});

describe("assigning to an input is rejected where the model is compiled, with a specific cause", () => {
  it("names the input and says to use an output, a local or a variable (the validator has the same rule)", () => {
    const project = createProject({ name: "P", description: "", kind: "frontend", stackId: "react", colorId: "amber" });
    const compiled = compileFrontendModel(
      {
        schemaVersion: 2,
        structures: [{ name: "Probe", fields: [{ name: "Stage", type: "text" }] }],
        actions: [
          { name: "Classify", inputs: [{ name: "Probe", type: "Probe" }], steps: [{ assign: [{ to: "Probe.Stage", value: '"x"' }] }] },
          { name: "ClassifyOut", inputs: [{ name: "Probe", type: "Probe" }], outputs: [{ name: "Result", type: "Probe" }], steps: [{ assign: [{ to: "Result.Stage", value: '"x"' }] }] },
        ],
      },
      project,
    );
    expect(compiled.problems.join("\n")).toMatch(/assign target "Probe.Stage" is an input, and an input is read-only/);
    expect(compiled.problems.filter((p) => p.includes("ClassifyOut"))).toEqual([]);
  });
});
