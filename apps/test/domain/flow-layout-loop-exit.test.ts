import { describe, expect, it } from "vitest";
import { createProject } from "../../src/domain/factories";
import { compileFrontendModel } from "../../src/domain/frontend-model";
import { autoLayoutFlow, findFlowLayoutIssues } from "../../src/domain/flow-layout";
import type { ClientActionElement } from "../../src/domain/model";

// The shape of an assistant-written KPI action: a loop whose body is two ifs in a row, then work after the loop.
const model = {
  structures: [{ name: "CountLine", fields: [{ name: "status", type: "text" }] }],
  variables: [{ name: "Lines", type: "list:CountLine", value: [{ status: "Berjalan" }] }],
  actions: [
    {
      name: "TallyLines",
      outputs: [
        { name: "Active", type: "integer" },
        { name: "Done", type: "integer" },
      ],
      steps: [
        { assign: [{ to: "Active", value: "0" }, { to: "Done", value: "0" }] },
        {
          forEach: "Lines",
          steps: [
            { if: 'ForEach1.Current.status = "Berjalan"', then: [{ assign: [{ to: "Active", value: "Active + 1" }] }] },
            { if: 'ForEach1.Current.status = "Selesai"', then: [{ assign: [{ to: "Done", value: "Done + 1" }] }] },
          ],
        },
        { assign: [{ to: "Active", value: "Active" }] },
      ],
    },
  ],
};

describe("auto-layout of a loop followed by more steps", () => {
  const compile = () => {
    const project = createProject({ name: "Opname", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const compiled = compileFrontendModel(model as never, project);
    expect(compiled.problems).toEqual([]);
    return compiled.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.name === "TallyLines")!;
  };

  it("leaves no crossing, overlapping or hidden lines", () => {
    const action = compile();
    expect(findFlowLayoutIssues(action).map((i) => i.message)).toEqual([]);
    expect(findFlowLayoutIssues(autoLayoutFlow(action)).map((i) => i.message)).toEqual([]);
  });

  it("continues below the whole loop body, to the right of it", () => {
    const action = autoLayoutFlow(compile());
    const byName = new Map(action.nodes.map((n) => [n.name, n]));
    const firstAfterLoop = action.edges.find((e) => e.port === "done");
    const exit = action.nodes.find((n) => n.id === firstAfterLoop?.to)!;
    const bodyNodes = action.nodes.filter((n) => ["If1", "If2", "Assign2", "Assign3"].includes(n.name));
    expect(bodyNodes.length).toBe(4);
    for (const body of bodyNodes) {
      expect(exit.y).toBeGreaterThan(body.y);
      expect(exit.x).toBeGreaterThan(body.x);
    }
    expect(byName.get("End")!.y).toBeGreaterThanOrEqual(exit.y);
  });

  it("is stable: laying out twice gives the same positions", () => {
    const once = autoLayoutFlow(compile());
    const twice = autoLayoutFlow(once);
    expect(twice.nodes.map((n) => [n.name, n.x, n.y])).toEqual(once.nodes.map((n) => [n.name, n.x, n.y]));
  });
});
