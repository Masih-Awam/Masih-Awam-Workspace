import type { CryptoExecutor } from "./crypto";
import {
  isServerLogicElement,
  type BlockElement,
  type ExposedServiceElement,
  type FlowElement,
  type ScreenElement,
  type ServerActionElement,
  type ServerLogicElement,
  type StructureElement,
  type TestActionStub,
  type TestCase,
  type TestDbStub,
  type TestSuiteElement,
  type VariableElement,
  type Widget,
} from "./model";
import { TraceRecorder } from "./profiler";
import type { Project } from "./project";
import {
  runFlow,
  startingValue,
  type EntityActionExecutor,
  type QueryExecutor,
  type RunCapture,
  type RunLine,
} from "./run";
import { setNestedValue } from "./run-inputs";
import {
  evaluateAssertion,
  resolveSuiteTarget,
  type AssertionResult,
  type TestRunOutcome,
} from "./testing";

export interface TestExecutors {
  runEntityAction?: EntityActionExecutor;
  runQuery?: QueryExecutor;
  runCrypto?: CryptoExecutor;
}

export interface TestCaseResult {
  caseId: string;
  caseName: string;
  passed: boolean;
  durationMs: number;
  dbCount: number;
  meaningfulAssertions?: number;
  outcome: TestRunOutcome;
  assertions: AssertionResult[];
  logs: RunLine[];
}

export interface TestSuiteResult {
  suiteId: string;
  passedCount: number;
  failedCount: number;
  meaningfulAssertions?: number;
  totalMs: number;
  ranAt: number;
  cases: TestCaseResult[];
}

function buildStubHandler(stubs: readonly TestActionStub[] | undefined) {
  if (!stubs || stubs.length === 0) return undefined;
  const byCallee = new Map(stubs.map((stub) => [stub.calleeId, stub]));
  return async (callee: FlowElement) => {
    const stub = byCallee.get(callee.id);
    if (!stub) return { handled: false as const };
    if (stub.behavior === "throw") {
      throw new Error(stub.errorMessage?.trim() || `Stubbed failure in ${callee.name}`);
    }
    return { handled: true as const, outputs: stub.outputs ?? {} };
  };
}

function wrapDbExecutors(
  base: TestExecutors,
  dbStub: TestDbStub | undefined,
): TestExecutors {
  if (!dbStub) return base;
  return {
    ...base,
    runQuery: async () => {
      if (dbStub.behavior === "throw") {
        return { ok: false, message: dbStub.errorMessage?.trim() || "Stubbed database query error." };
      }
      const rows = dbStub.rows ?? [];
      return {
        ok: true,
        rows,
        count: rows.length,
        rowsAffected: 1,
        truncated: false,
        durationMs: 0,
      };
    },
    runEntityAction: async () => {
      if (dbStub.behavior === "throw") {
        return { ok: false, message: dbStub.errorMessage?.trim() || "Stubbed database action error." };
      }
      const rows = dbStub.rows ?? [];
      return {
        ok: true,
        rows,
        count: rows.length,
        record: rows[0] ?? null,
        found: rows.length > 0,
        id: dbStub.id ?? (rows[0]?.Id !== undefined ? String(rows[0].Id) : "stub-1"),
        durationMs: 0,
      };
    },
  };
}

function extractCookieValue(headers: Record<string, string | string[]> | undefined, cookieName: string): string | undefined {
  if (!headers) return undefined;
  const key = Object.keys(headers).find((k) => k.toLowerCase() === "set-cookie");
  if (!key) return undefined;
  const rawList = Array.isArray(headers[key]) ? headers[key] : [headers[key]];
  for (const entry of rawList) {
    const firstPart = entry.split(";")[0]?.trim() ?? "";
    const eqIdx = firstPart.indexOf("=");
    if (eqIdx <= 0) continue;
    const name = firstPart.slice(0, eqIdx).trim();
    if (name === cookieName) return firstPart.slice(eqIdx + 1).trim();
  }
  return undefined;
}

function expandWidgets(project: Project, widgets: readonly Widget[], depth = 0): Widget[] {
  if (depth > 6) return [];
  const out: Widget[] = [];
  for (const w of widgets) {
    out.push(w);
    if (w.type === "blockInstance" && w.props.blockId) {
      const blk = project.elements.find((e): e is BlockElement => e.kind === "block" && e.id === w.props.blockId);
      if (blk) out.push(...expandWidgets(project, blk.widgets, depth + 1));
    }
    if (w.children.length > 0) {
      out.push(...expandWidgets(project, w.children, depth + 1));
    }
  }
  return out;
}

export async function runTestCase(
  project: Project,
  projects: readonly Project[],
  suite: TestSuiteElement,
  testCase: TestCase,
  executors: TestExecutors = {},
): Promise<TestCaseResult> {
  if (suite.layer === "interface") {
    const initialScreen = project.elements.find((entry): entry is ScreenElement => entry.kind === "screen" && entry.id === suite.targetId);
    if (!initialScreen) {
      const outcome: TestRunOutcome = {
        ok: false,
        outputs: {},
        errorMessage: "Target screen was not found.",
        executedNodes: [],
        executedNodeIds: [],
        executedEdgeIds: [],
        dbCount: 0,
        totalMs: 0,
      };
      return {
        caseId: testCase.id,
        caseName: testCase.name,
        passed: false,
        durationMs: 0,
        dbCount: 0,
        outcome,
        assertions: testCase.assertions.map((a) => evaluateAssertion(a, outcome)),
        logs: [{ level: "error", text: outcome.errorMessage ?? "Screen not found.", depth: 0 }],
      };
    }

    const profiler = new TraceRecorder();
    const logs: RunLine[] = [];
    const executedNodes: string[] = [];
    const executedNodeIds: string[] = [];
    const executedEdgeIds: string[] = [];
    const screenState = new Map<string, unknown>();
    let currentScreen: ScreenElement = initialScreen;
    let ok = true;
    let errorMessage: string | undefined;

    const runScreenHandlers = async (scr: ScreenElement): Promise<boolean> => {
      for (const handlerId of [scr.handlers.onInitialize, scr.handlers.onReady]) {
        if (!handlerId) continue;
        const handler = project.elements.find(
          (el): el is ServerActionElement => (el.kind === "clientAction" || el.kind === "serverAction") && el.id === handlerId,
        );
        if (!handler) continue;
        let cap: RunCapture = { ok: false, outputs: {}, executedNodes: [], executedNodeIds: [], executedEdgeIds: [] };
        await runFlow(project, handler, {
          onLine: (line) => logs.push(line),
          projects,
          state: screenState,
          inputs: testCase.inputs,
          profiler,
          onCallAction: async () => ({ handled: true, outputs: {} }),
          onResult: (res) => { cap = res; },
        });
        executedNodes.push(...cap.executedNodes);
        executedNodeIds.push(...(cap.executedNodeIds ?? []));
        executedEdgeIds.push(...(cap.executedEdgeIds ?? []));
        if (!cap.ok) {
          errorMessage = cap.errorMessage;
          return false;
        }
      }
      return true;
    };

    const steps = testCase.steps ?? [];
    if (steps.length === 0) {
      ok = await runScreenHandlers(currentScreen);
    } else {
      for (const step of steps) {
        if (!ok) break;
        const widgets = expandWidgets(project, currentScreen.widgets);
        switch (step.action) {
          case "goto": {
            const targetScreen = project.elements.find((e): e is ScreenElement => e.kind === "screen" && e.route === step.target);
            if (!targetScreen) {
              ok = false;
              errorMessage = `Playwright goto failed: no screen found for route "${step.target}".`;
              logs.push({ level: "error", text: errorMessage, depth: 0 });
              break;
            }
            currentScreen = targetScreen;
            logs.push({ level: "info", text: `Playwright: page.goto("${step.target}") -> ${currentScreen.name}`, depth: 0 });
            ok = await runScreenHandlers(currentScreen);
            break;
          }
          case "fill": {
            const match = widgets.find((w) => w.type === "input" && (w.props.label === step.target || w.name === step.target));
            if (!match) {
              ok = false;
              errorMessage = `Playwright fill failed: input "${step.target}" not found on ${currentScreen.name}.`;
              logs.push({ level: "error", text: errorMessage, depth: 0 });
              break;
            }
            const varName = match.props.variable?.split(".")[0];
            if (varName) {
              const targetParam =
                [...currentScreen.locals, ...currentScreen.inputs].find((p) => p.name === varName) ??
                project.elements.find((e) => (e.kind === "clientVariable" || e.kind === "sessionVariable") && e.name === varName);
              if (targetParam) {
                screenState.set(targetParam.id, step.value ?? "");
              }
            }
            logs.push({ level: "info", text: `Playwright: fill("${step.target}", "${step.value ?? ""}")`, depth: 0 });
            break;
          }
          case "click": {
            const match = widgets.find(
              (w) => (w.type === "button" || w.type === "link") && (w.props.label === step.target || w.name === step.target),
            );
            if (!match) {
              ok = false;
              errorMessage = `Playwright click failed: button/link "${step.target}" not found on ${currentScreen.name}.`;
              logs.push({ level: "error", text: errorMessage, depth: 0 });
              break;
            }
            logs.push({ level: "info", text: `Playwright: click("${step.target}")`, depth: 0 });
            if (match.type === "link" && match.props.screenId) {
              const nextScreen = project.elements.find((e): e is ScreenElement => e.kind === "screen" && e.id === match.props.screenId);
              if (nextScreen) {
                currentScreen = nextScreen;
                ok = await runScreenHandlers(currentScreen);
              }
            } else if (match.type === "button" && match.props.onClick) {
              const actionEl = project.elements.find(
                (el): el is ServerActionElement => (el.kind === "clientAction" || el.kind === "serverAction") && el.id === match.props.onClick,
              );
              if (actionEl) {
                const startLogIdx = logs.length;
                let cap: RunCapture = { ok: false, outputs: {}, executedNodes: [], executedNodeIds: [], executedEdgeIds: [] };
                await runFlow(project, actionEl, {
                  onLine: (line) => logs.push(line),
                  projects,
                  inputs: testCase.inputs,
                  profiler,
                  onCallAction: async () => ({ handled: true, outputs: {} }),
                  onResult: (res) => { cap = res; },
                });
                executedNodes.push(...cap.executedNodes);
                executedNodeIds.push(...(cap.executedNodeIds ?? []));
                executedEdgeIds.push(...(cap.executedEdgeIds ?? []));
                if (!cap.ok) {
                  ok = false;
                  errorMessage = cap.errorMessage;
                  break;
                }
                const navLog = logs.slice(startLogIdx).find((l) => l.text.startsWith("Navigate to "));
                if (navLog) {
                  const targetName = navLog.text.slice("Navigate to ".length).trim();
                  const nextScreen = project.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === targetName);
                  if (nextScreen) {
                    currentScreen = nextScreen;
                    ok = await runScreenHandlers(currentScreen);
                  }
                }
              }
            }
            break;
          }
          case "expectVisible":
          case "expectText": {
            const needle = (step.action === "expectText" && step.value ? step.value : step.target).trim();
            const found = widgets.some((w) =>
              [w.props.text, w.props.label, w.props.placeholder].some((v) => v && v.includes(needle)),
            );
            if (!found) {
              ok = false;
              errorMessage = `Playwright expectVisible failed: "${needle}" not visible on ${currentScreen.name}.`;
              logs.push({ level: "error", text: errorMessage, depth: 0 });
              break;
            }
            logs.push({ level: "info", text: `Playwright: expect("${needle}").toBeVisible()`, depth: 0 });
            break;
          }
          case "expectUrl": {
            if (currentScreen.route !== step.target) {
              ok = false;
              errorMessage = `Playwright expectUrl failed: expected "${step.target}", got "${currentScreen.route}".`;
              logs.push({ level: "error", text: errorMessage, depth: 0 });
              break;
            }
            logs.push({ level: "info", text: `Playwright: expect(page).toHaveURL("${step.target}")`, depth: 0 });
            break;
          }
        }
      }
    }

    const trace = profiler.finish(testCase.name);
    const outcome: TestRunOutcome = {
      ok,
      outputs: {},
      response: {
        status: ok ? 200 : 500,
        body: { screen: currentScreen.name, route: currentScreen.route, widgets: currentScreen.widgets.length, steps: steps.length },
        headers: {},
      },
      errorMessage,
      executedNodes,
      executedNodeIds,
      executedEdgeIds,
      dbCount: trace.summary.dbCount,
      totalMs: trace.totalMs,
    };
    const assertions = testCase.assertions.map((assertion) => evaluateAssertion(assertion, outcome));
    const passed = assertions.length > 0 ? assertions.every((result) => result.passed) : outcome.ok;
    const meaningfulAssertions =
      testCase.assertions.filter((a) => a.kind !== "succeeded" || a.expected === "false").length +
      (testCase.steps?.filter((s) => s.action.startsWith("expect")).length ?? 0);
    return {
      caseId: testCase.id,
      caseName: testCase.name,
      passed,
      durationMs: trace.totalMs,
      dbCount: trace.summary.dbCount,
      meaningfulAssertions,
      outcome,
      assertions,
      logs,
    };
  }

  const { action, handlerContext } = resolveSuiteTarget(project, suite);
  if (!action) {
    const outcome: TestRunOutcome = {
      ok: false,
      outputs: {},
      errorMessage: "Target element or Server Action was not found.",
      executedNodes: [],
      executedNodeIds: [],
      executedEdgeIds: [],
      dbCount: 0,
      totalMs: 0,
    };
    const assertions = testCase.assertions.map((a) => evaluateAssertion(a, outcome));
    return {
      caseId: testCase.id,
      caseName: testCase.name,
      passed: false,
      durationMs: 0,
      dbCount: 0,
      outcome,
      assertions,
      logs: [{ level: "error", text: outcome.errorMessage ?? "Target not found.", depth: 0 }],
    };
  }

  let effectiveInputs = testCase.inputs;
  let effectiveAuthInputs = testCase.authInputs;

  if (testCase.preRequest) {
    const preSvc = project.elements.find(
      (el): el is ExposedServiceElement => el.kind === "exposedService" && el.id === testCase.preRequest?.serviceId,
    );
    const preOp = preSvc?.operations.find((op) => op.id === testCase.preRequest?.operationId);
    const preAction = preOp
      ? project.elements.find((el): el is ServerLogicElement => isServerLogicElement(el) && el.id === preOp.actionId)
      : undefined;
    if (preAction) {
      let preCapture: RunCapture = { ok: false, outputs: {}, executedNodes: [], executedNodeIds: [], executedEdgeIds: [] };
      await runFlow(project, preAction, {
        onLine: () => {},
        projects,
        inputs: testCase.preRequest.inputs,
        runEntityAction: executors.runEntityAction,
        runQuery: executors.runQuery,
        runCrypto: executors.runCrypto,
        onResult: (res) => {
          preCapture = res;
        },
      });
      const token = extractCookieValue(preCapture.response?.headers, testCase.preRequest.extractCookie);
      if (token) {
        if (testCase.preRequest.assignToAuthPath) {
          effectiveAuthInputs = setNestedValue(
            effectiveAuthInputs ?? {},
            testCase.preRequest.assignToAuthPath.split(".").filter(Boolean),
            token,
          );
        }
        if (testCase.preRequest.assignToInputPath) {
          effectiveInputs = setNestedValue(
            effectiveInputs ?? {},
            testCase.preRequest.assignToInputPath.split(".").filter(Boolean),
            token,
          );
        }
      }
    }
  }

  const effectiveExecutors =
    suite.methodology === "whitebox" ? wrapDbExecutors(executors, testCase.dbStub) : executors;

  const profiler = new TraceRecorder();
  const logs: RunLine[] = [];
  const feedbacks: string[] = [];
  const stateMap = new Map<string, unknown>();
  const structures = project.elements.filter((el): el is StructureElement => el.kind === "structure");
  const clientVars = project.elements.filter(
    (el): el is VariableElement => el.kind === "clientVariable" || el.kind === "sessionVariable",
  );
  for (const v of clientVars) {
    stateMap.set(v.id, structuredClone(startingValue(v, structures)));
  }
  if (testCase.initialState) {
    for (const [key, val] of Object.entries(testCase.initialState)) {
      const dotIdx = key.indexOf(".");
      const varName = dotIdx >= 0 ? key.slice(0, dotIdx) : key;
      const targetVar = clientVars.find((v) => v.name === varName);
      if (!targetVar) continue;
      if (dotIdx >= 0) {
        const path = key.slice(dotIdx + 1).split(".").filter(Boolean);
        const cur = (stateMap.get(targetVar.id) as Record<string, unknown> | undefined) ?? {};
        stateMap.set(targetVar.id, setNestedValue(structuredClone(cur), path, structuredClone(val)));
      } else if (val && typeof val === "object" && !Array.isArray(val) && stateMap.get(targetVar.id) && typeof stateMap.get(targetVar.id) === "object" && !Array.isArray(stateMap.get(targetVar.id))) {
        stateMap.set(targetVar.id, { ...(stateMap.get(targetVar.id) as Record<string, unknown>), ...structuredClone(val as Record<string, unknown>) });
      } else {
        stateMap.set(targetVar.id, structuredClone(val));
      }
    }
  }

  let capture: RunCapture = {
    ok: false,
    outputs: {},
    executedNodes: [],
    executedNodeIds: [],
    executedEdgeIds: [],
  };

  const baseOptions = {
    onLine: (line: RunLine) => logs.push(line),
    onFeedback: (_kind: string, text: string) => feedbacks.push(text),
    state: stateMap,
    projects,
    roleIds: testCase.roleId ? [testCase.roleId] : [],
    runEntityAction: effectiveExecutors.runEntityAction,
    runQuery: effectiveExecutors.runQuery,
    runCrypto: effectiveExecutors.runCrypto,
    profiler,
    onResult: (next: RunCapture) => {
      capture = next;
    },
  };

  if (handlerContext) {
    const { service, operation } = handlerContext;
    let authBlocked = false;
    if (!operation.allowAnonymous && service.auth.type === "action" && service.auth.authActionId) {
      const authAction = project.elements.find(
        (el): el is ServerActionElement => el.kind === "serverAction" && el.id === service.auth.authActionId,
      );
      if (!authAction) {
        capture = {
          ok: false,
          outputs: {},
          errorMessage: "Auth middleware Server Action is missing.",
          executedNodes: [],
          executedNodeIds: [],
          executedEdgeIds: [],
        };
        authBlocked = true;
      } else {
        const authOk = await runFlow(project, authAction, {
          ...baseOptions,
          inputs: effectiveAuthInputs,
        });
        if (!authOk) {
          authBlocked = true;
        }
      }
    }
    if (!authBlocked) {
      await runFlow(project, action, {
        ...baseOptions,
        inputs: effectiveInputs,
      });
    }
  } else {
    // Strictly enforce blackbox vs whitebox: handlers never get onCallAction stubs.
    const onCallAction = suite.methodology === "whitebox" ? buildStubHandler(testCase.stubs) : undefined;
    await runFlow(project, action, {
      ...baseOptions,
      inputs: effectiveInputs,
      ...(onCallAction ? { onCallAction } : {}),
    });
  }

  const trace = profiler.finish(testCase.name);
  const stateSnapshot: Record<string, unknown> = {};
  for (const v of clientVars) {
    if (stateMap.has(v.id)) stateSnapshot[v.name] = stateMap.get(v.id);
  }
  const outcome: TestRunOutcome = {
    ok: capture.ok,
    outputs: capture.outputs,
    state: stateSnapshot,
    feedbacks,
    response: capture.response,
    errorMessage: capture.errorMessage,
    executedNodes: capture.executedNodes,
    executedNodeIds: capture.executedNodeIds,
    executedEdgeIds: capture.executedEdgeIds,
    dbCount: trace.summary.dbCount,
    totalMs: trace.totalMs,
  };
  const assertions = testCase.assertions.map((assertion) => evaluateAssertion(assertion, outcome));
  const passed = assertions.length > 0 ? assertions.every((result) => result.passed) : outcome.ok;
  const meaningfulAssertions = testCase.assertions.filter(
    (a) => a.kind !== "succeeded" || a.expected === "false",
  ).length + (testCase.steps?.filter((s) => s.action.startsWith("expect")).length ?? 0);

  return {
    caseId: testCase.id,
    caseName: testCase.name,
    passed,
    durationMs: trace.totalMs,
    dbCount: trace.summary.dbCount,
    meaningfulAssertions,
    outcome,
    assertions,
    logs,
  };
}

/** A case whose run threw is a failed case that says why, so one broken test cannot take the verification of the whole project down. */
function crashedCase(testCase: TestCase, error: unknown): TestCaseResult {
  const errorMessage = `The test could not run: ${error instanceof Error ? error.message : String(error)}`;
  const outcome: TestRunOutcome = { ok: false, outputs: {}, errorMessage, executedNodes: [], executedNodeIds: [], executedEdgeIds: [], dbCount: 0, totalMs: 0 };
  return { caseId: testCase.id, caseName: testCase.name, passed: false, durationMs: 0, dbCount: 0, outcome, assertions: [], logs: [{ level: "error", text: errorMessage, depth: 0 }] };
}

export async function runTestSuite(
  project: Project,
  projects: readonly Project[],
  suite: TestSuiteElement,
  executors: TestExecutors = {},
): Promise<TestSuiteResult> {
  const cases: TestCaseResult[] = [];
  let totalMs = 0;
  for (const testCase of suite.cases) {
    const res = await runTestCase(project, projects, suite, testCase, executors).catch((error: unknown) => crashedCase(testCase, error));
    cases.push(res);
    totalMs += res.durationMs;
  }
  const passedCount = cases.filter((c) => c.passed).length;
  const meaningfulAssertions = cases.reduce((sum, c) => sum + (c.meaningfulAssertions ?? 0), 0);
  return {
    suiteId: suite.id,
    passedCount,
    failedCount: cases.length - passedCount,
    meaningfulAssertions,
    totalMs,
    ranAt: Date.now(),
    cases,
  };
}
