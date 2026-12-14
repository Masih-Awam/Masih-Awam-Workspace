import { createId } from "./ids";
import type {
  BlockElement,
  ClientActionElement,
  ModelElement,
  PlaywrightStep,
  ScreenElement,
  TestActionStub,
  TestAssertion,
  TestCase,
  TestLayer,
  TestSuiteElement,
} from "./model";
import { expectedText, GENERATED_ASSERTION_KINDS, methodologyForLayer } from "./testing";
import { identifier, nameKey, type TestSuiteSpec } from "./frontend-model-types";

/** Compiles declarative `testSuites` from an AI `<model>` into `TestSuiteElement`s, replacing matching suites by `(layer, targetId)` or name. */
export function compileTestSuitesSpec(
  specs: readonly TestSuiteSpec[] | undefined,
  elements: readonly ModelElement[],
  problems: string[],
): ModelElement[] {
  if (!specs || specs.length === 0) return [...elements];

  const screens = elements.filter((e): e is ScreenElement => e.kind === "screen");
  const blocks = elements.filter((e): e is BlockElement => e.kind === "block");
  const actions = elements.filter((e): e is ClientActionElement => e.kind === "clientAction");
  const existingSuites = elements.filter((e): e is TestSuiteElement => e.kind === "testSuite");

  const compiledSuites: TestSuiteElement[] = [];
  const replacedIds = new Set<string>();

  for (const spec of specs) {
    const targetKey = nameKey(spec.target);
    const ownerKey = spec.owner ? nameKey(spec.owner) : "";
    const ownerEl = ownerKey
      ? (screens.find((s) => nameKey(s.name) === ownerKey) ?? blocks.find((b) => nameKey(b.name) === ownerKey))
      : undefined;
    const screenMatch = screens.find((s) => nameKey(s.name) === targetKey);
    const actionMatch = ownerEl
      ? actions.find((a) => a.ownerId === ownerEl.id && nameKey(a.name) === targetKey)
      : (actions.find((a) => !a.ownerId && nameKey(a.name) === targetKey) ??
          actions.find((a) => nameKey(a.name) === targetKey));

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
      problems.push(`testSuite ${spec.name}: target "${spec.target}"${spec.owner ? ` (owner "${spec.owner}")` : ""} was not found.`);
      continue;
    }

    if (!spec.cases || spec.cases.length === 0) {
      problems.push(`testSuite ${spec.name}: must define at least one test case with meaningful assertions.`);
    }

    // A target has one suite: every older suite for it is replaced, so a stale duplicate can never outlive the fix that supersedes it.
    // Only when none targets it does the name decide what is replaced.
    const sameTarget = existingSuites.filter((s) => s.layer === layer && s.targetId === targetEl!.id);
    const superseded = sameTarget.length > 0 ? sameTarget : existingSuites.filter((s) => nameKey(s.name) === nameKey(spec.name));
    const prev = superseded[0];
    for (const old of superseded) replacedIds.add(old.id);

    for (const tc of spec.cases ?? []) {
      for (const a of tc.assertions ?? []) {
        if (!GENERATED_ASSERTION_KINDS.has(a.kind)) {
          problems.push(`testSuite ${spec.name} case ${tc.name}: assertion kind "${a.kind}" does not run in the generated Node tests (only succeeded, outputField and errorContains do).`);
        }
      }
    }

    const cases: TestCase[] = (spec.cases ?? []).map((tc) => {
      const assertions: TestAssertion[] =
        tc.assertions && tc.assertions.length > 0
          ? tc.assertions.map((a) => ({
              id: createId(),
              kind: a.kind,
              ...(a.target ? { target: a.target } : {}),
              operator: a.operator ?? "eq",
              expected: a.expected === undefined ? (a.kind === "succeeded" ? "true" : "") : expectedText(a.expected),
            }))
          : [{ id: createId(), kind: "succeeded", operator: "eq", expected: "true" }];

      const steps: PlaywrightStep[] | undefined =
        tc.steps && tc.steps.length > 0
          ? tc.steps.map((s) => ({
              id: createId(),
              action: s.action ?? s.kind ?? "goto",
              target: s.target ?? "",
              ...(s.value !== undefined ? { value: s.value } : {}),
            }))
          : undefined;

      const stubs: TestActionStub[] | undefined =
        tc.stubs && Object.keys(tc.stubs).length > 0
          ? Object.entries(tc.stubs).flatMap(([actionName, stub]) => {
              const targetAction = actions.find((a) => nameKey(a.name) === nameKey(actionName));
              if (!targetAction) {
                problems.push(`testSuite ${spec.name} case ${tc.name}: stubbed action "${actionName}" was not found.`);
                return [];
              }
              return [
                {
                  id: createId(),
                  calleeId: targetAction.id,
                  behavior: stub.error ? "throw" : "return",
                  ...(stub.outputs ? { outputs: stub.outputs } : {}),
                  ...(stub.error ? { errorMessage: stub.error } : {}),
                },
              ];
            })
          : undefined;

      return {
        id: createId(),
        name: tc.name.trim() || "Case",
        inputs: tc.inputs ?? {},
        ...(steps ? { steps } : {}),
        ...(stubs ? { stubs } : {}),
        assertions,
      };
    });

    const name = identifier(spec.name);
    // The same suite named twice for one target in a single model is one suite: the last one wins.
    const repeated = compiledSuites.findIndex((s) => s.layer === layer && s.targetId === targetEl!.id && s.name === name);
    if (repeated !== -1) compiledSuites.splice(repeated, 1);
    compiledSuites.push({
      id: prev?.id ?? createId(),
      name,
      kind: "testSuite",
      layer,
      methodology: methodologyForLayer(layer),
      targetId: targetEl.id,
      cases,
    });
  }

  return [...elements.filter((e) => !replacedIds.has(e.id)), ...compiledSuites];
}
