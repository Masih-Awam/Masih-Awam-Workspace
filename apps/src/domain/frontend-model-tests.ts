import { createId } from "./ids";
import type {
  ClientActionElement,
  ModelElement,
  ScreenElement,
  TestAssertion,
  TestCase,
  TestLayer,
  TestSuiteElement,
} from "./model";
import { methodologyForLayer } from "./testing";
import { identifier, nameKey, type TestSuiteSpec } from "./frontend-model-types";

/** Compiles declarative `testSuites` from an AI `<model>` into `TestSuiteElement`s, replacing matching suites by `(layer, targetId)` or name. */
export function compileTestSuitesSpec(
  specs: readonly TestSuiteSpec[] | undefined,
  elements: readonly ModelElement[],
  problems: string[],
): ModelElement[] {
  if (!specs || specs.length === 0) return [...elements];

  const screens = elements.filter((e): e is ScreenElement => e.kind === "screen");
  const actions = elements.filter((e): e is ClientActionElement => e.kind === "clientAction");
  const existingSuites = elements.filter((e): e is TestSuiteElement => e.kind === "testSuite");

  const compiledSuites: TestSuiteElement[] = [];
  const replacedIds = new Set<string>();

  for (const spec of specs) {
    const targetKey = nameKey(spec.target);
    const screenMatch = screens.find((s) => nameKey(s.name) === targetKey);
    const actionMatch = actions.find((a) => !a.ownerId && nameKey(a.name) === targetKey) ?? actions.find((a) => nameKey(a.name) === targetKey);

    let layer: TestLayer;
    let targetEl: ScreenElement | ClientActionElement | undefined;
    if (spec.layer === "interface") {
      layer = "interface";
      targetEl = screenMatch;
    } else if (spec.layer === "logic") {
      layer = "logic";
      targetEl = actionMatch;
    } else if (screenMatch) {
      layer = "interface";
      targetEl = screenMatch;
    } else {
      layer = "logic";
      targetEl = actionMatch;
    }

    if (!targetEl) {
      problems.push(`testSuite ${spec.name}: target "${spec.target}" was not found.`);
      continue;
    }

    const prev =
      existingSuites.find((s) => s.layer === layer && s.targetId === targetEl!.id) ??
      existingSuites.find((s) => nameKey(s.name) === nameKey(spec.name));
    if (prev) replacedIds.add(prev.id);

    const cases: TestCase[] = (spec.cases ?? []).map((tc) => {
      const assertions: TestAssertion[] =
        tc.assertions && tc.assertions.length > 0
          ? tc.assertions.map((a) => ({
              id: createId(),
              kind: a.kind,
              ...(a.target ? { target: a.target } : {}),
              operator: a.operator ?? "eq",
              expected: a.expected ?? (a.kind === "succeeded" ? "true" : ""),
            }))
          : [{ id: createId(), kind: "succeeded", operator: "eq", expected: "true" }];

      return {
        id: createId(),
        name: tc.name.trim() || "Case",
        inputs: tc.inputs ?? {},
        assertions,
      };
    });

    if (cases.length === 0) {
      cases.push({
        id: createId(),
        name: "Default",
        inputs: {},
        assertions: [{ id: createId(), kind: "succeeded", operator: "eq", expected: "true" }],
      });
    }

    compiledSuites.push({
      id: prev?.id ?? createId(),
      name: identifier(spec.name),
      kind: "testSuite",
      layer,
      methodology: methodologyForLayer(layer),
      targetId: targetEl.id,
      cases,
    });
  }

  return [...elements.filter((e) => !replacedIds.has(e.id)), ...compiledSuites];
}
