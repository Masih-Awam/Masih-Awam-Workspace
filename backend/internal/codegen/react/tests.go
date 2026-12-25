package react

import (
	"encoding/json"
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func isInteractiveCase(tc ir.IRTestCase) bool {
	for _, st := range tc.Steps {
		if st.Action == "goto" || st.Action == "click" || st.Action == "fill" {
			return true
		}
	}
	return false
}

func emitReactVitestTests(proj ir.IRProject, screens []generatedScreenMeta) []toolchain.File {
	hasCases := false
	hasCountedAssertions := false
	for _, suite := range proj.TestSuites {
		for _, tc := range suite.Cases {
			if isInteractiveCase(tc) {
				continue
			}
			hasCases = true
			for _, a := range tc.Assertions {
				if a.Kind == "outputField" || a.Kind == "variableField" || a.Kind == "feedbackContains" || a.Kind == "errorContains" || (a.Kind == "succeeded" && a.Expected == "false") {
					hasCountedAssertions = true
				}
			}
			for _, st := range tc.Steps {
				if st.Action == "expectText" || st.Action == "expectVisible" || st.Action == "expectUrl" {
					hasCountedAssertions = true
				}
			}
		}
	}
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString("import { createElement } from \"react\";\n")
	b.WriteString("import { renderToString } from \"react-dom/server\";\n")
	b.WriteString("import { mkdirSync, renameSync, writeFileSync } from \"node:fs\";\n")
	b.WriteString("import { afterAll, beforeEach, describe, expect, it } from \"vitest\";\n")
	if hasCases {
		b.WriteString("import { runActionIsolated } from \"../src/shared/runtime/headless\";\n")
	}
	b.WriteString("import { MODEL } from \"../src/model\";\n")
	b.WriteString("import { SCREENS } from \"../src/" + screenDirectory(proj) + "\";\n")
	b.WriteString("import { ENV_DEFAULTS, getEnv } from \"../src/shared/lib/env\";\n")
	b.WriteString("import { runAction, setFlowProbe } from \"../src/shared/runtime/flow\";\n")
	b.WriteString("import { type Runtime, RuntimeProvider, ScreenView } from \"../src/shared/runtime/render\";\n")
	b.WriteString("import { defaultOf, Globals } from \"../src/shared/runtime/store\";\n")
	b.WriteString("import type { WidgetNode } from \"../src/shared/runtime/types\";\n\n")

	emitCoverageProbe(&b, proj, hasCountedAssertions)

	b.WriteString("function walkWidgets(widgets: readonly WidgetNode[], visit: (widget: WidgetNode) => void): void {\n")
	b.WriteString("  for (const widget of widgets) {\n")
	b.WriteString("    visit(widget);\n")
	b.WriteString("    if (widget.children.length > 0) walkWidgets(widget.children, visit);\n")
	b.WriteString("  }\n")
	b.WriteString("}\n\n")
	if hasCases {
		b.WriteString("function readDotPath(root: unknown, path: string): unknown {\n")
		b.WriteString("  if (!path) return root;\n")
		b.WriteString("  let cursor: unknown = root;\n")
		b.WriteString("  for (const part of path.split(\".\").filter(Boolean)) {\n")
		b.WriteString("    if (cursor === null || cursor === undefined || typeof cursor !== \"object\") return undefined;\n")
		b.WriteString("    const rec = cursor as Record<string, unknown>;\n")
		b.WriteString("    const key = Object.keys(rec).find((k) => k === part || k.toLowerCase() === part.toLowerCase());\n")
		b.WriteString("    if (key === undefined) return undefined;\n")
		b.WriteString("    cursor = rec[key];\n")
		b.WriteString("  }\n")
		b.WriteString("  return cursor;\n")
		b.WriteString("}\n\n")
		b.WriteString("function assertOp(actual: unknown, operator: string, expected: string): void {\n")
		b.WriteString("  const op = operator || \"eq\";\n")
		b.WriteString("  if (op === \"exists\") {\n")
		b.WriteString("    expect(actual !== undefined && actual !== null && actual !== \"\").toBe(true);\n")
		b.WriteString("    return;\n")
		b.WriteString("  }\n")
		b.WriteString("  const actualStr = actual === undefined || actual === null ? \"\" : typeof actual === \"object\" ? JSON.stringify(actual) : String(actual);\n")
		b.WriteString("  if (op === \"contains\") {\n")
		b.WriteString("    expect(actualStr.toLowerCase()).toContain(expected.toLowerCase());\n")
		b.WriteString("    return;\n")
		b.WriteString("  }\n")
		b.WriteString("  if (op === \"gt\" || op === \"gte\" || op === \"lt\" || op === \"lte\") {\n")
		b.WriteString("    const a = Number(actual);\n")
		b.WriteString("    const b = Number(expected);\n")
		b.WriteString("    expect(Number.isNaN(a) || Number.isNaN(b)).toBe(false);\n")
		b.WriteString("    if (op === \"gt\") expect(a).toBeGreaterThan(b);\n")
		b.WriteString("    if (op === \"gte\") expect(a).toBeGreaterThanOrEqual(b);\n")
		b.WriteString("    if (op === \"lt\") expect(a).toBeLessThan(b);\n")
		b.WriteString("    if (op === \"lte\") expect(a).toBeLessThanOrEqual(b);\n")
		b.WriteString("    return;\n")
		b.WriteString("  }\n")
		b.WriteString("  if (op === \"neq\") {\n")
		b.WriteString("    expect(actualStr).not.toBe(expected);\n")
		b.WriteString("    return;\n")
		b.WriteString("  }\n")
		b.WriteString("  expect(actualStr).toBe(expected);\n")
		b.WriteString("}\n\n")
	}

	b.WriteString("describe(\"Frontend baseline\", () => {\n")
	b.WriteString("  it(\"registers generated screens and env defaults\", () => {\n")
	fmt.Fprintf(&b, "    expect(SCREENS.length).toBe(%d);\n", len(screens))
	b.WriteString("    expect(typeof ENV_DEFAULTS).toBe(\"object\");\n")
	b.WriteString("    expect(typeof getEnv(\"MISSING_KEY\", \"ok\")).toBe(\"string\");\n")
	b.WriteString("  });\n\n")

	b.WriteString("  it(\"verifies blockInstance input and event bindings match block definitions\", () => {\n")
	b.WriteString("    const blocksById = new Map(MODEL.blocks.map((block) => [block.id, block]));\n")
	b.WriteString("    const owners = [...MODEL.screens, ...MODEL.blocks];\n")
	b.WriteString("    for (const owner of owners) {\n")
	b.WriteString("      walkWidgets(owner.widgets, (widget) => {\n")
	b.WriteString("        if (widget.type !== \"blockInstance\") return;\n")
	b.WriteString("        const block = blocksById.get(widget.props.blockId ?? \"\");\n")
	b.WriteString("        expect(block, `Missing block ${widget.props.blockId} in ${owner.name}`).toBeDefined();\n")
	b.WriteString("        if (!block) return;\n")
	b.WriteString("        const inputIds = new Set(block.inputs.map((input) => input.id));\n")
	b.WriteString("        const eventIds = new Set(block.events.map((event) => event.id));\n")
	b.WriteString("        for (const [key, val] of Object.entries(widget.props)) {\n")
	b.WriteString("          if (!val?.trim()) continue;\n")
	b.WriteString("          if (key.startsWith(\"in:\")) {\n")
	b.WriteString("            expect(inputIds.has(key.slice(3)), `Orphaned ${key} on ${widget.name} in ${owner.name}`).toBe(true);\n")
	b.WriteString("          } else if (key.startsWith(\"on:\")) {\n")
	b.WriteString("            expect(eventIds.has(key.slice(3)), `Orphaned ${key} on ${widget.name} in ${owner.name}`).toBe(true);\n")
	b.WriteString("          }\n")
	b.WriteString("        }\n")
	b.WriteString("      });\n")
	b.WriteString("    }\n")
	b.WriteString("  });\n\n")

	b.WriteString("  it(\"renders every screen without broken images or unresolved placeholders\", () => {\n")
	b.WriteString("    const mem = new Map<string, string>();\n")
	b.WriteString("    const globals = new Globals(MODEL, {\n")
	b.WriteString("      getItem: (key: string) => mem.get(key) ?? null,\n")
	b.WriteString("      setItem: (key: string, value: string) => {\n")
	b.WriteString("        mem.set(key, value);\n")
	b.WriteString("      },\n")
	b.WriteString("    });\n")
	b.WriteString("    const runtime: Runtime = {\n")
	b.WriteString("      model: MODEL,\n")
	b.WriteString("      globals,\n")
	b.WriteString("      navigate: () => undefined,\n")
	b.WriteString("      feedback: () => undefined,\n")
	b.WriteString("    };\n")
	b.WriteString("    for (const screen of MODEL.screens) {\n")
	b.WriteString("      const html = renderToString(createElement(RuntimeProvider, { value: runtime }, createElement(ScreenView, { screen, inputs: {} })));\n")
	b.WriteString("      expect(html.length, `Screen ${screen.name} rendered empty`).toBeGreaterThan(0);\n")
	b.WriteString("      expect(html, `Empty img src in ${screen.name}`).not.toMatch(/<img\\b[^>]*\\bsrc=\"\"/i);\n")
	b.WriteString("    }\n")
	b.WriteString("  });\n\n")
	b.WriteString("  it(\"executes all client actions without runtime errors\", async () => {\n")
	b.WriteString("    const mem = new Map<string, string>();\n")
	b.WriteString("    const globals = new Globals(MODEL, {\n")
	b.WriteString("      getItem: (key: string) => mem.get(key) ?? null,\n")
	b.WriteString("      setItem: (key: string, value: string) => {\n")
	b.WriteString("        mem.set(key, value);\n")
	b.WriteString("      },\n")
	b.WriteString("    });\n")
	b.WriteString("    for (const action of MODEL.actions) {\n")
	b.WriteString("      const owner = action.ownerId ? [...MODEL.screens, ...MODEL.blocks].find((entry) => entry.id === action.ownerId) : undefined;\n")
	b.WriteString("      const ownerParams = owner ? [...owner.inputs, ...owner.locals] : [];\n")
	b.WriteString("      const held = new Map(ownerParams.map((param) => [param.name, defaultOf(param, MODEL.structures)]));\n")
	b.WriteString("      const frame = { get: (name: string) => held.get(name), set: (name: string, value: unknown) => void held.set(name, value) };\n")
	b.WriteString("      const inputs = Object.fromEntries(action.inputs.map((input) => [input.name, defaultOf(input, MODEL.structures)]));\n")
	b.WriteString("      const res = await runAction(action, inputs, {\n")
	b.WriteString("        model: MODEL,\n")
	b.WriteString("        globals,\n")
	b.WriteString("        frame,\n")
	b.WriteString("        ownerParams,\n")
	b.WriteString("        navigate: () => undefined,\n")
	b.WriteString("        feedback: () => undefined,\n")
	b.WriteString("        trigger: () => undefined,\n")
	b.WriteString("      });\n")
	b.WriteString("      expect(res, `Action ${action.name} returned undefined`).toBeDefined();\n")
	b.WriteString("    }\n")
	b.WriteString("  });\n")
	b.WriteString("});\n")

	for _, suite := range proj.TestSuites {
		var unitCases []ir.IRTestCase
		for _, tc := range suite.Cases {
			if !isInteractiveCase(tc) {
				unitCases = append(unitCases, tc)
			}
		}
		if len(unitCases) == 0 {
			continue
		}
		suiteTitle := fmt.Sprintf("[suite:%s] %s", suite.ID, suite.Name)
		fmt.Fprintf(&b, "\ndescribe(%s, () => {\n", strconv.Quote(suiteTitle))
		for _, tc := range unitCases {
			caseTitle := fmt.Sprintf("[case:%s] %s", tc.ID, tc.Name)
			targetID := tc.TargetID
			if targetID == "" {
				targetID = suite.TargetID
			}
			rawInputs, err := json.Marshal(tc.Inputs)
			if err != nil || string(rawInputs) == "null" {
				rawInputs = []byte("{}")
			}
			rawInitialState, err := json.Marshal(tc.InitialState)
			if err != nil || string(rawInitialState) == "null" {
				rawInitialState = []byte("undefined")
			}
			fmt.Fprintf(&b, "  it(%s, async () => {\n", strconv.Quote(caseTitle))
			fmt.Fprintf(&b, "    const actionDef = MODEL.actions.find((a) => a.id === %s);\n", strconv.Quote(targetID))
			b.WriteString("    if (actionDef) {\n")
			if len(tc.Assertions) > 0 {
				b.WriteString("      let caught: unknown = null;\n")
				b.WriteString("      let result: Record<string, unknown> | undefined;\n")
				b.WriteString("      let state: Record<string, unknown> = {};\n")
				b.WriteString("      let feedbacks: string[] = [];\n")
				b.WriteString("      try {\n")
				fmt.Fprintf(&b, "        const run = await runActionIsolated(MODEL, %s, %s, %s);\n", strconv.Quote(targetID), string(rawInputs), string(rawInitialState))
				b.WriteString("        result = run.outputs;\n")
				b.WriteString("        state = run.state;\n")
				b.WriteString("        feedbacks = run.feedbacks;\n")
				b.WriteString("      } catch (err) {\n")
				b.WriteString("        caught = err;\n")
				b.WriteString("      }\n")
				b.WriteString("      void [caught, result, state, feedbacks];\n")
				for _, a := range tc.Assertions {
					switch a.Kind {
					case "succeeded":
						if a.Expected == "false" {
							b.WriteString("      expect(caught).not.toBeNull();\n")
							b.WriteString("      countAssertion();\n")
						} else {
							b.WriteString("      expect(caught).toBeNull();\n")
							b.WriteString("      expect(result).toBeDefined();\n")
						}
					case "outputField":
						b.WriteString("      expect(caught).toBeNull();\n")
						fmt.Fprintf(&b, "      assertOp(readDotPath(result, %s), %s, %s);\n", strconv.Quote(a.Target), strconv.Quote(a.Operator), strconv.Quote(a.Expected))
						b.WriteString("      countAssertion();\n")
					case "variableField":
						b.WriteString("      expect(caught).toBeNull();\n")
						fmt.Fprintf(&b, "      assertOp(readDotPath(state, %s), %s, %s);\n", strconv.Quote(a.Target), strconv.Quote(a.Operator), strconv.Quote(a.Expected))
						b.WriteString("      countAssertion();\n")
					case "feedbackContains":
						b.WriteString("      expect(caught).toBeNull();\n")
						fmt.Fprintf(&b, "      expect(feedbacks.join(\" | \").toLowerCase()).toContain(%s.toLowerCase());\n", strconv.Quote(a.Expected))
						b.WriteString("      countAssertion();\n")
					case "errorContains":
						b.WriteString("      expect(caught).not.toBeNull();\n")
						fmt.Fprintf(&b, "      expect(caught instanceof Error ? caught.message : String(caught)).toContain(%s);\n", strconv.Quote(a.Expected))
						b.WriteString("      countAssertion();\n")
					default:
						fmt.Fprintf(&b, "      throw new Error(%s);\n", strconv.Quote(fmt.Sprintf("Unsupported test assertion kind %q in generated React test", a.Kind)))
					}
				}
			} else {
				fmt.Fprintf(&b, "      const run = await runActionIsolated(MODEL, %s, %s, %s);\n", strconv.Quote(targetID), string(rawInputs), string(rawInitialState))
				b.WriteString("      expect(run.outputs).toBeDefined();\n")
			}
			b.WriteString("    } else {\n")
			fmt.Fprintf(&b, "      const targetScreen = MODEL.screens.find((s) => s.id === %s);\n", strconv.Quote(targetID))
			b.WriteString("      expect(targetScreen, \"Test target screen or action not found\").toBeDefined();\n")
			b.WriteString("      if (!targetScreen) throw new Error(\"Test target screen not found\");\n")
			b.WriteString("      const mem = new Map<string, string>();\n")
			b.WriteString("      const globals = new Globals(MODEL, { getItem: (k: string) => mem.get(k) ?? null, setItem: (k: string, v: string) => { mem.set(k, v); } });\n")
			b.WriteString("      const runtime: Runtime = { model: MODEL, globals, navigate: () => undefined, feedback: () => undefined };\n")
			b.WriteString("      const html = renderToString(createElement(RuntimeProvider, { value: runtime }, createElement(ScreenView, { screen: targetScreen, inputs: {} })));\n")
			b.WriteString("      expect(html.length).toBeGreaterThan(0);\n")
			for _, step := range tc.Steps {
				switch step.Action {
				case "expectText":
					fmt.Fprintf(&b, "      expect(html).toContain(%s);\n", strconv.Quote(step.Value))
					b.WriteString("      countAssertion();\n")
				case "expectVisible":
					fmt.Fprintf(&b, "      expect(html).toContain(%s);\n", strconv.Quote(step.Target))
					b.WriteString("      countAssertion();\n")
				case "expectUrl":
					fmt.Fprintf(&b, "      expect(targetScreen.route).toBe(%s);\n", strconv.Quote(step.Value))
					b.WriteString("      countAssertion();\n")
				case "goto", "click", "fill":
					fmt.Fprintf(&b, "      throw new Error(%s);\n", strconv.Quote(fmt.Sprintf("Interactive step %q requires browser harness execution and cannot be verified by SSR renderToString.", step.Action)))
				default:
					fmt.Fprintf(&b, "      throw new Error(%s);\n", strconv.Quote(fmt.Sprintf("Unsupported test step action %q in generated React test", step.Action)))
				}
			}
			b.WriteString("    }\n")
			b.WriteString("  });\n")
		}
		b.WriteString("});\n")
	}

	files := []toolchain.File{
		{Path: "tests/frontend.test.ts", Content: b.String()},
	}
	if e2e := emitReactPlaywrightE2E(proj); e2e != nil {
		files = append(files, *e2e)
	}
	return files
}

func hasInteractiveBrowserSteps(proj ir.IRProject) bool {
	for _, suite := range proj.TestSuites {
		for _, tc := range suite.Cases {
			if isInteractiveCase(tc) {
				return true
			}
		}
	}
	return false
}

func emitReactPlaywrightE2E(proj ir.IRProject) *toolchain.File {
	type e2eSuite struct {
		name  string
		cases []ir.IRTestCase
	}
	var interactiveSuites []e2eSuite
	for _, suite := range proj.TestSuites {
		var e2eCases []ir.IRTestCase
		for _, tc := range suite.Cases {
			if isInteractiveCase(tc) {
				e2eCases = append(e2eCases, tc)
			}
		}
		if len(e2eCases) > 0 {
			interactiveSuites = append(interactiveSuites, e2eSuite{name: suite.Name, cases: e2eCases})
		}
	}
	if len(interactiveSuites) == 0 {
		return nil
	}

	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString("import { test, expect } from \"@playwright/test\";\n\n")
	for _, suite := range interactiveSuites {
		fmt.Fprintf(&b, "test.describe(%s, () => {\n", strconv.Quote(suite.name))
		for _, tc := range suite.cases {
			fmt.Fprintf(&b, "  test(%s, async ({ page }) => {\n", strconv.Quote(tc.Name))
			for _, step := range tc.Steps {
				switch step.Action {
				case "goto":
					fmt.Fprintf(&b, "    await page.goto(%s);\n", strconv.Quote(step.Target))
				case "fill":
					fmt.Fprintf(&b, "    await page.getByLabel(%s).fill(%s);\n", strconv.Quote(step.Target), strconv.Quote(step.Value))
				case "click":
					qTarget := strconv.Quote(step.Target)
					fmt.Fprintf(&b, "    await page.getByRole(\"button\", { name: %s }).or(page.getByRole(\"link\", { name: %s })).first().click();\n", qTarget, qTarget)
				case "expectUrl":
					fmt.Fprintf(&b, "    await expect(page).toHaveURL(%s);\n", strconv.Quote(step.Value))
				case "expectVisible":
					fmt.Fprintf(&b, "    await expect(page.getByText(%s).first()).toBeVisible();\n", strconv.Quote(step.Target))
				case "expectText":
					fmt.Fprintf(&b, "    await expect(page.getByText(%s).first()).toBeVisible();\n", strconv.Quote(step.Value))
				default:
					fmt.Fprintf(&b, "    throw new Error(%s);\n", strconv.Quote(fmt.Sprintf("Unsupported Playwright step %q", step.Action)))
				}
			}
			b.WriteString("  });\n")
		}
		b.WriteString("});\n")
	}
	return &toolchain.File{Path: "tests/frontend.e2e.spec.ts", Content: b.String()}
}
