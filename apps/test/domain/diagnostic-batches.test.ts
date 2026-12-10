import { describe, expect, it } from "vitest";
import { MAX_BATCH_ISSUES, nextFixBatch } from "../../src/domain/diagnostic-batches";
import type { Project } from "../../src/domain/project";

const action = (id: string, calls: string[] = []) => ({
  id,
  name: id,
  kind: "clientAction",
  nodes: calls.map((c) => ({ props: { actionId: c } })),
});
const suite = (name: string, targetId: string) => ({ id: `s-${name}`, name, kind: "testSuite", targetId });
const fail = (suiteName: string, n = 1) => Array.from({ length: n }, (_, i) => `[Codegen error] Vitest Unit Tests: tests/frontend.test.ts > ${suiteName} > C${i}: AssertionError: expected 1, got 0 (at tests/frontend.test.ts:9:1)`);

// Prepare runs RecalcKpis, which runs Session and Variance; Save and Filter stand alone; Home is a screen.
const project = {
  elements: [
    action("Prepare", ["RecalcKpis"]),
    action("RecalcKpis", ["Session", "Variance"]),
    action("Session"),
    action("Variance"),
    action("Save"),
    action("Filter"),
    { id: "Home", name: "Home", kind: "screen" },
    suite("PrepareTest", "Prepare"),
    suite("RecalcKpisTest", "RecalcKpis"),
    suite("SessionTest", "Session"),
    suite("VarianceTest", "Variance"),
    suite("SaveTest", "Save"),
    suite("FilterTest", "Filter"),
    suite("HomeE2E", "Home"),
  ],
} as unknown as Project;

describe("nextFixBatch", () => {
  it("hands out one kind of problem at a time: static, then missing tests, then lint and types, then failing unit tests", () => {
    const all = [...fail("SaveTest"), "[Codegen error] Biome: x", "[Coverage error] Required action(s) have no logic test suite: A", "[TrueChange error] Save: bad"];
    expect(nextFixBatch(all, project)).toEqual(["[TrueChange error] Save: bad"]);
    expect(nextFixBatch(all.slice(0, 3), project)).toEqual(["[Coverage error] Required action(s) have no logic test suite: A"]);
    // Tests cannot be trusted while the code does not compile, so lint and type errors come before failing tests.
    expect(nextFixBatch([...fail("SaveTest"), "[Codegen error] Biome: x"], project)).toEqual(["[Codegen error] Biome: x"]);
    expect(nextFixBatch(fail("SaveTest"), project)).toEqual(fail("SaveTest"));
    expect(nextFixBatch([], project)).toEqual([]);
  });

  it("keeps an action and what it runs together, and fixes what is called first", () => {
    const issues = [...fail("PrepareTest"), ...fail("RecalcKpisTest"), ...fail("SessionTest"), ...fail("SaveTest")];
    const batch = nextFixBatch(issues, project);
    // The Prepare/RecalcKpis/Session cluster is one group; Save is unrelated and only joins while the batch stays small.
    expect(batch.slice(0, 3)).toEqual([...fail("PrepareTest"), ...fail("RecalcKpisTest"), ...fail("SessionTest")]);
    expect(batch).toContain(fail("SaveTest")[0]);
  });

  it("does not let unrelated groups grow a batch past the limit, but never splits a group", () => {
    const issues = [...fail("SaveTest", MAX_BATCH_ISSUES - 1), ...fail("FilterTest", 3)];
    expect(nextFixBatch(issues, project)).toEqual(fail("SaveTest", MAX_BATCH_ISSUES - 1));
    const big = [...fail("PrepareTest", MAX_BATCH_ISSUES), ...fail("SessionTest", 2)];
    expect(nextFixBatch(big, project)).toHaveLength(MAX_BATCH_ISSUES + 2);
  });

  it("puts the calls first and the screens last", () => {
    const issues = [...fail("HomeE2E"), ...fail("PrepareTest", MAX_BATCH_ISSUES), ...fail("SaveTest", MAX_BATCH_ISSUES)];
    const batch = nextFixBatch(issues, project);
    expect(batch.every((i) => !i.includes("HomeE2E"))).toBe(true);
    expect(nextFixBatch(fail("HomeE2E"), project)).toEqual(fail("HomeE2E"));
  });

  it("still batches when the project is not known", () => {
    expect(nextFixBatch([...fail("SaveTest"), ...fail("FilterTest")], undefined)).toHaveLength(2);
  });
});
