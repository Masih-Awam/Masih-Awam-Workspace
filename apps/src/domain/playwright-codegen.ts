import { createId } from "./ids";
import type { PlaywrightStep, PlaywrightStepAction, ScreenElement, TestSuiteElement, Widget } from "./model";
import type { Project } from "./project";

export const PLAYWRIGHT_ACTION_LABELS: Record<PlaywrightStepAction, string> = {
  goto: "Go to URL",
  click: "Click",
  fill: "Fill input",
  expectVisible: "Expect visible",
  expectText: "Expect text",
  expectUrl: "Expect URL",
};

function flattenWidgets(widgets: readonly Widget[]): Widget[] {
  const out: Widget[] = [];
  for (const w of widgets) {
    out.push(w);
    if (w.children.length > 0) out.push(...flattenWidgets(w.children));
  }
  return out;
}

/** Builds starter Playwright E2E steps from a Screen's route and interactive widgets. */
export function defaultPlaywrightStepsForScreen(screen: ScreenElement): PlaywrightStep[] {
  const steps: PlaywrightStep[] = [
    { id: createId(), action: "goto", target: screen.route || "/" },
  ];
  const all = flattenWidgets(screen.widgets);
  const heading = all.find((w) => w.type === "text" && w.props.text?.trim());
  if (heading) {
    steps.push({ id: createId(), action: "expectVisible", target: heading.props.text.trim() });
  }
  const inputs = all.filter((w) => w.type === "input" && w.props.label?.trim()).slice(0, 2);
  for (const inp of inputs) {
    steps.push({ id: createId(), action: "fill", target: inp.props.label.trim(), value: `test-${inp.name.toLowerCase()}` });
  }
  const btn = all.find((w) => w.type === "button" && w.props.label?.trim());
  if (btn) {
    steps.push({ id: createId(), action: "click", target: btn.props.label.trim() });
  }
  return steps;
}

function renderStep(step: PlaywrightStep): string {
  const target = JSON.stringify(step.target);
  const value = JSON.stringify(step.value ?? "");
  switch (step.action) {
    case "goto":
      return `    await page.goto(${target});`;
    case "fill":
      return `    await page.getByLabel(${target}).fill(${value});`;
    case "click":
      return `    await page.getByRole("button", { name: ${target} }).or(page.getByRole("link", { name: ${target} })).first().click();`;
    case "expectVisible":
      return `    await expect(page.getByText(${target}).first()).toBeVisible();`;
    case "expectText":
      return `    await expect(page.getByText(${step.value ? value : target}).first()).toBeVisible();`;
    case "expectUrl":
      return `    await expect(page).toHaveURL(${target});`;
  }
}

/** Generates a runnable `@playwright/test` `.spec.ts` file for an Interface E2E test suite. */
export function generatePlaywrightSpec(_project: Project, suite: TestSuiteElement): string {
  const lines: string[] = [
    'import { test, expect } from "@playwright/test";',
    "",
    `test.describe(${JSON.stringify(suite.name)}, () => {`,
  ];

  for (const testCase of suite.cases) {
    lines.push(`  test(${JSON.stringify(testCase.name)}, async ({ page }) => {`);
    const steps = testCase.steps ?? [];
    if (steps.length === 0) {
      lines.push("    // Add Playwright steps in the Steps tab.");
    } else {
      for (const step of steps) {
        lines.push(renderStep(step));
      }
    }
    lines.push("  });");
  }

  lines.push("});", "");
  return lines.join("\n");
}
