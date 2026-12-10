import { describe, expect, it } from "vitest";
import { createProject } from "../../src/domain/factories";
import { compileFrontendModel } from "../../src/domain/frontend-model";
import type { TestSuiteElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";

const tally = {
  name: "Tally",
  outputs: [{ name: "Total", type: "integer" }],
  steps: [{ assign: [{ to: "Total", value: "1" }] }],
};

const suite = (name: string, caseName: string) => ({ name, layer: "logic" as const, target: "Tally", cases: [{ name: caseName }] });

function build(project: Project, model: Parameters<typeof compileFrontendModel>[0]): Project {
  const compiled = compileFrontendModel(model, project);
  expect(compiled.problems).toEqual([]);
  return { ...project, elements: compiled.elements };
}

const suitesOf = (project: Project): TestSuiteElement[] => project.elements.filter((e): e is TestSuiteElement => e.kind === "testSuite");

describe("replacing test suites from a model", () => {
  const base = () => createProject({ name: "Opname", description: "", kind: "frontend", stackId: "react", colorId: "blue" });

  it("replaces every older suite of the same target, so no stale duplicate survives the fix", () => {
    const seeded = build(base(), { schemaVersion: 2, actions: [tally], testSuites: [suite("TallyTest", "Old"), suite("TallyLegacyTest", "Stale")] });
    expect(suitesOf(seeded)).toHaveLength(2);
    const keptId = suitesOf(seeded)[0]!.id;

    const fixed = build(seeded, { schemaVersion: 2, testSuites: [suite("TallyTest", "Fixed")] });
    const suites = suitesOf(fixed);
    expect(suites).toHaveLength(1);
    expect(suites[0]).toMatchObject({ name: "TallyTest", id: keptId });
    expect(suites[0]!.cases.map((c) => c.name)).toEqual(["Fixed"]);
  });

  it("treats the same suite named twice in one model as one suite, the last winning", () => {
    const built = build(base(), { schemaVersion: 2, actions: [tally], testSuites: [suite("TallyTest", "First"), suite("TallyTest", "Second")] });
    const suites = suitesOf(built);
    expect(suites).toHaveLength(1);
    expect(suites[0]!.cases.map((c) => c.name)).toEqual(["Second"]);
  });

  it("keeps suites of other targets untouched", () => {
    const other = { name: "Other", outputs: [{ name: "Total", type: "integer" }], steps: [{ assign: [{ to: "Total", value: "2" }] }] };
    const seeded = build(base(), {
      schemaVersion: 2,
      actions: [tally, other],
      testSuites: [suite("TallyTest", "A"), { name: "OtherTest", layer: "logic" as const, target: "Other", cases: [{ name: "B" }] }],
    });
    const fixed = build(seeded, { schemaVersion: 2, testSuites: [suite("TallyTest", "A2")] });
    expect(suitesOf(fixed).map((s) => s.name).sort()).toEqual(["OtherTest", "TallyTest"]);
  });
});
