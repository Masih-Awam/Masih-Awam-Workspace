import { describe, expect, it } from "vitest";
import { issueWithContext } from "../../src/domain/diagnostic-context";
import type { Project } from "../../src/domain/project";

const project = {
  elements: [
    {
      id: "a1",
      name: "FilterItems",
      kind: "clientAction",
      nodes: [
        { name: "Start", type: "start" },
        { name: "If1", type: "if", props: { condition: 'Trim(ItemFilter.Query) = ""' } },
        { name: "ForEach1", type: "forEach", props: { source: "Items" } },
      ],
    },
    { id: "v1", name: "Items", kind: "clientVariable", value: '[{"Sku":"BIM-1L-BTL"}]' },
    { id: "v2", name: "ItemFilter", kind: "clientVariable", value: '{"Query":""}' },
    { id: "v3", name: "Unrelated", kind: "clientVariable", value: "x" },
    { id: "s1", name: "FilterItemsTest", kind: "testSuite", targetId: "a1" },
  ],
} as unknown as Project;

const issue = "[Codegen error] Vitest Unit Tests: tests/frontend.test.ts > FilterItemsTest > FindsSkuMatch: AssertionError: expected '' to be 'BIM-1L-BTL' (at tests/frontend.test.ts:452:61)";

describe("issueWithContext", () => {
  it("adds the decisions the action makes and the mock data it reads, and nothing it does not read", () => {
    const text = issueWithContext(issue, project);
    expect(text.startsWith(issue)).toBe(true);
    expect(text).toContain('decides on If1: Trim(ItemFilter.Query) = ""');
    expect(text).toContain('reads Items = [{"Sku":"BIM-1L-BTL"}]; ItemFilter = {"Query":""}');
    expect(text).not.toContain("Unrelated");
  });

  it("leaves an issue it cannot place as it is", () => {
    expect(issueWithContext("[Coverage error] x", project)).toBe("[Coverage error] x");
    expect(issueWithContext(issue, undefined)).toBe(issue);
    expect(issueWithContext("[Codegen error] Vitest Unit Tests: tests/frontend.test.ts > Unknown > C: x", project)).toBe("[Codegen error] Vitest Unit Tests: tests/frontend.test.ts > Unknown > C: x");
  });

  it("keeps long data short", () => {
    const long = { ...project, elements: project.elements.map((e) => (e.id === "v1" ? { ...e, value: "x".repeat(900) } : e)) } as unknown as Project;
    expect(issueWithContext(issue, long).length).toBeLessThan(issue.length + 520);
  });
});
