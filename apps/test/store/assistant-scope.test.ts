import { describe, expect, it } from "vitest";
import { createProject } from "@/domain/factories";
import { compileFrontendModel } from "@/domain/frontend-model";
import type { Spec } from "@/domain/assistant";
import type { TestSuiteElement } from "@/domain/model";
import { approvedActionScopeIssues, approvedActionsOf, approvedRouteScopeIssues, canResumeBuild } from "@/store/assistant-scope";

const specWith = (routes: { route: string; required?: boolean; requiredActions?: string[] }[]): Spec =>
  ({ phase: "done", requirements: "", design: "", tasks: "", harness: { contract: { approvalRevision: 1, routes } } }) as unknown as Spec;

function projectWith(model: Parameters<typeof compileFrontendModel>[0]) {
  const base = createProject({ name: "App", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
  const compiled = compileFrontendModel(model, base);
  expect(compiled.problems).toEqual([]);
  return { ...base, elements: compiled.elements };
}

describe("approved scope reconciliation (routes and actions, not just the saved project's own coverage)", () => {
  it("collects required actions only from required routes, deduplicated in contract order", () => {
    const spec = specWith([
      { route: "/", requiredActions: ["SignIn", "Refresh"] },
      { route: "/a", requiredActions: ["Refresh", "Save"] },
      { route: "/optional", required: false, requiredActions: ["Ignored"] },
    ]);
    expect(approvedActionsOf(spec)).toEqual(["SignIn", "Refresh", "Save"]);
    expect(approvedActionsOf(null)).toEqual([]);
  });

  it("flags a project that has the route but lacks the approved actions, and one whose action has no logic suite", () => {
    const home = projectWith({ screens: [{ name: "Home", route: "/", widgets: [{ type: "text", name: "T", props: { text: '"Hi"' } }] }] });
    expect(approvedRouteScopeIssues(home, ["/"])).toEqual([]);
    const missing = approvedActionScopeIssues(home, ["SignIn", "SaveSku"], []);
    expect(missing).toHaveLength(1);
    expect(missing[0]).toContain("missing 2");
    expect(missing[0]).toContain("SignIn, SaveSku");

    const withAction = projectWith({
      actions: [{ name: "SignIn", steps: [{ feedback: '"ok"' }] }],
      screens: [{ name: "Home", route: "/", widgets: [{ type: "text", name: "T", props: { text: '"Hi"' } }] }],
    });
    const untested = approvedActionScopeIssues(withAction, ["SignIn"], []);
    expect(untested).toEqual(["[Coverage error] Required action(s) have no logic test suite: SignIn."]);

    const action = withAction.elements.find((e) => e.kind === "clientAction")!;
    const suite = { kind: "testSuite", layer: "logic", targetId: action.id } as unknown as TestSuiteElement;
    expect(approvedActionScopeIssues(withAction, ["SignIn"], [suite])).toEqual([]);
  });

  it("is not applicable outside frontend projects or when the contract requires no actions", () => {
    const backend = createProject({ name: "B", description: "", kind: "backend", stackId: "nodejs", colorId: "blue" });
    expect(approvedActionScopeIssues(backend, ["X"], [])).toEqual([]);
    const home = projectWith({ screens: [{ name: "Home", route: "/", widgets: [{ type: "text", name: "T", props: { text: '"Hi"' } }] }] });
    expect(approvedActionScopeIssues(home, [], [])).toEqual([]);
  });
});

describe("explicit resume eligibility", () => {
  const spec = (over: Record<string, unknown>) =>
    ({ phase: "done", requirements: "", design: "", tasks: "", harness: { terminalState: "blocked", contractStale: false, contract: { approvalRevision: 1, routes: [] }, ...over } }) as unknown as Spec;

  it("offers resume only for an approved, current, unfinished build", () => {
    expect(canResumeBuild(spec({}))).toBe(true);
    expect(canResumeBuild(spec({ terminalState: "incomplete_resumable" }))).toBe(true);
    expect(canResumeBuild(spec({ terminalState: "verified_complete" }))).toBe(false);
    expect(canResumeBuild(spec({ contractStale: true }))).toBe(false);
    expect(canResumeBuild(spec({ contract: { approvalRevision: 0 } }))).toBe(false);
    expect(canResumeBuild(spec({ contract: null }))).toBe(false);
    expect(canResumeBuild({ ...spec({}), phase: "tasks" } as Spec)).toBe(false);
    expect(canResumeBuild(null)).toBe(false);
  });
});
