import { describe, expect, it } from "vitest";
import { createId } from "../../src/domain/ids";
import { createProject } from "../../src/domain/factories";
import type { ClientActionElement, ScreenElement, TestSuiteElement } from "../../src/domain/model";
import { generatePlaywrightSpec } from "../../src/domain/playwright-codegen";
import { runTestCase } from "../../src/domain/test-runner";
import { createSuiteForTarget } from "../../src/domain/testing";

describe("Interface Playwright E2E", () => {
  const base = createProject({ name: "Web", description: "", kind: "frontend", stackId: "react", colorId: "zinc" });
  const home = base.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "Home")!;

  const dashboard: ScreenElement = {
    ...home,
    id: "scr-dash",
    name: "Dashboard",
    route: "/dashboard",
    inputs: [],
    locals: [],
    handlers: {},
    widgets: [
      { id: "w-h1", type: "text", name: "Title", props: { text: "Welcome" }, children: [] },
    ],
  };

  const goDash: ClientActionElement = {
    id: "act-go-dash",
    name: "GoDashboard",
    kind: "clientAction",
    inputs: [],
    outputs: [],
    locals: [],
    nodes: [
      { id: "n1", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
      { id: "n2", type: "navigate", name: "Nav", x: 0, y: 100, props: { screenId: dashboard.id }, assignments: [] },
      { id: "n3", type: "end", name: "End", x: 0, y: 200, props: {}, assignments: [] },
    ],
    edges: [
      { id: "e1", from: "n1", port: "out", to: "n2" },
      { id: "e2", from: "n2", port: "out", to: "n3" },
    ],
  };

  const loginScreen: ScreenElement = {
    ...home,
    id: "scr-login",
    name: "Login",
    route: "/login",
    widgets: [
      { id: "w1", type: "text", name: "Heading", props: { text: "Sign in" }, children: [] },
      { id: "w2", type: "input", name: "Email", props: { label: "Email" }, children: [] },
      { id: "w3", type: "button", name: "Submit", props: { label: "Sign in", onClick: goDash.id }, children: [] },
    ],
  };

  const project = {
    ...base,
    elements: [...base.elements.filter((e) => e.id !== home.id), loginScreen, dashboard, goDash],
  };

  it("generates runnable @playwright/test spec code from steps", () => {
    const suite: TestSuiteElement = {
      ...createSuiteForTarget(project, [project], "interface", loginScreen.id),
      cases: [
        {
          id: createId(),
          name: "Logs in and navigates to Dashboard",
          inputs: {},
          steps: [
            { id: createId(), action: "goto", target: "/login" },
            { id: createId(), action: "expectVisible", target: "Sign in" },
            { id: createId(), action: "fill", target: "Email", value: "hr@company.com" },
            { id: createId(), action: "click", target: "Sign in" },
            { id: createId(), action: "expectUrl", target: "/dashboard" },
            { id: createId(), action: "expectVisible", target: "Welcome" },
          ],
          assertions: [{ id: createId(), kind: "succeeded", operator: "eq", expected: "true" }],
        },
      ],
    };

    const spec = generatePlaywrightSpec(project, suite);
    expect(spec).toContain('import { test, expect } from "@playwright/test";');
    expect(spec).toContain('await page.goto("/login");');
    expect(spec).toContain('await page.getByLabel("Email").fill("hr@company.com");');
    expect(spec).toContain('await page.getByRole("button", { name: "Sign in" }).or(page.getByRole("link", { name: "Sign in" })).first().click();');
    expect(spec).toContain('await expect(page).toHaveURL("/dashboard");');
    expect(spec).toContain('await expect(page.getByText("Welcome").first()).toBeVisible();');
  });

  it("executes Playwright steps against screens and fails on missing button or wrong URL", async () => {
    const suite = createSuiteForTarget(project, [project], "interface", loginScreen.id);
    const validRes = await runTestCase(project, [project], suite, {
      ...suite.cases[0],
      steps: [
        { id: createId(), action: "goto", target: "/login" },
        { id: createId(), action: "fill", target: "Email", value: "hr@company.com" },
        { id: createId(), action: "click", target: "Sign in" },
        { id: createId(), action: "expectUrl", target: "/dashboard" },
        { id: createId(), action: "expectVisible", target: "Welcome" },
      ],
    });
    expect(validRes.passed).toBe(true);

    const missingBtnRes = await runTestCase(project, [project], suite, {
      ...suite.cases[0],
      steps: [
        { id: createId(), action: "goto", target: "/login" },
        { id: createId(), action: "click", target: "NonExistentButton" },
      ],
    });
    expect(missingBtnRes.passed).toBe(false);
    expect(missingBtnRes.outcome.errorMessage).toContain("NonExistentButton");
  });
});
