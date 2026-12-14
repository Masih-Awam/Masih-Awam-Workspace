import { describe, expect, it } from "vitest";
import { createProject } from "../../src/domain/factories";
import { compileFrontendModel } from "../../src/domain/frontend-model";
import type { TestAssertion, TestSuiteElement } from "../../src/domain/model";
import { evaluateAssertion, type TestRunOutcome } from "../../src/domain/testing";
import { runTestSuite } from "../../src/domain/test-runner";

const outcome = (executedNodes: string[]): TestRunOutcome => ({
  ok: true,
  outputs: {},
  executedNodes,
  executedNodeIds: [],
  executedEdgeIds: [],
  dbCount: 0,
  totalMs: 0,
});

const node = (kind: "nodeExecuted" | "nodeNotExecuted", expected: string, target?: string): TestAssertion => ({
  id: "a",
  kind,
  operator: "eq",
  expected,
  ...(target ? { target } : {}),
});

describe("node assertions name their node in the target or in the expected value", () => {
  const ran = outcome(["Start", "Assign1", "End"]);

  it("reads the node from the target when the expected value is true or false", () => {
    expect(evaluateAssertion(node("nodeExecuted", "true", "Assign1"), ran).passed).toBe(true);
    expect(evaluateAssertion(node("nodeExecuted", "true", "Missing"), ran).passed).toBe(false);
    expect(evaluateAssertion(node("nodeExecuted", "false", "Assign1"), ran).passed).toBe(false);
    expect(evaluateAssertion(node("nodeExecuted", "false", "Missing"), ran).passed).toBe(true);
    expect(evaluateAssertion(node("nodeNotExecuted", "true", "Missing"), ran).passed).toBe(true);
    expect(evaluateAssertion(node("nodeNotExecuted", "true", "Assign1"), ran).passed).toBe(false);
  });

  it("still reads the node from the expected value, as the editor stores it", () => {
    expect(evaluateAssertion(node("nodeExecuted", "Assign1"), ran).passed).toBe(true);
    expect(evaluateAssertion(node("nodeNotExecuted", "Assign1"), ran).passed).toBe(false);
    expect(evaluateAssertion(node("nodeNotExecuted", "Missing"), ran).passed).toBe(true);
  });
});

describe("a test run starts client variables from their declared mock value", () => {
  it("lets an action read the mock data a Client Variable carries", async () => {
    const project = createProject({ name: "Opname", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const compiled = compileFrontendModel(
      {
        schemaVersion: 2,
        variables: [{ name: "Counter", type: "integer", kind: "client", value: 5 }],
        actions: [{ name: "ReadCounter", outputs: [{ name: "Total", type: "integer" }], steps: [{ assign: [{ to: "Total", value: "Counter" }] }] }],
        testSuites: [
          {
            name: "ReadCounterTest",
            layer: "logic",
            target: "ReadCounter",
            cases: [{ name: "Seeded", assertions: [{ kind: "outputField", target: "Total", operator: "eq", expected: "5" }] }],
          },
        ],
      },
      project,
    );
    expect(compiled.problems).toEqual([]);
    const seeded = { ...project, elements: compiled.elements };
    const suite = seeded.elements.find((e): e is TestSuiteElement => e.kind === "testSuite")!;
    const result = await runTestSuite(seeded, [seeded], suite);
    expect(result.failedCount).toBe(0);
    expect(result.passedCount).toBe(1);
  });
});

describe("an expected value that is not text", () => {
  const ran = outcome(["Start", "Assign1", "End"]);

  it("is read as its text, so a boolean or a number never crashes an assertion", () => {
    const flag = { id: "a", kind: "nodeExecuted", operator: "eq", target: "Assign1", expected: true } as unknown as TestAssertion;
    expect(evaluateAssertion(flag, ran).passed).toBe(true);
    const error = { id: "b", kind: "errorContains", operator: "eq", expected: 5 } as unknown as TestAssertion;
    expect(() => evaluateAssertion(error, ran)).not.toThrow();
    const missing = { id: "c", kind: "nodeExecuted", operator: "eq", target: "Assign1" } as unknown as TestAssertion;
    expect(evaluateAssertion(missing, ran).passed).toBe(true);
  });
});

describe("a test that crashes", () => {
  it("is a failed case with the reason, and the other cases still run", async () => {
    const project = createProject({ name: "Opname", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const compiled = compileFrontendModel(
      { actions: [{ name: "Noop", steps: [{ assign: [] }] }], testSuites: [{ name: "NoopTest", layer: "logic", target: "Noop", cases: [{ name: "Fine" }, { name: "Boom" }] }] } as never,
      project,
    );
    const built = { ...project, elements: compiled.elements };
    const suite = built.elements.find((e): e is TestSuiteElement => e.kind === "testSuite")!;
    const crashing = { ...suite, cases: [suite.cases[0]!, { ...suite.cases[1]!, get assertions(): never { throw new Error("boom"); } }] } as TestSuiteElement;
    const result = await runTestSuite(built, [built], crashing);
    expect(result.cases).toHaveLength(2);
    expect(result.cases[1]).toMatchObject({ passed: false, caseName: "Boom" });
    expect(result.cases[1]!.outcome.errorMessage).toBe("The test could not run: boom");
    expect(result.failedCount).toBeGreaterThanOrEqual(1);
  });
});
