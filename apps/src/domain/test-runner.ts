import type { CryptoExecutor } from "./crypto";
import {
  isServerLogicElement,
  type ExposedServiceElement,
  type FlowElement,
  type ServerActionElement,
  type ServerLogicElement,
  type TestActionStub,
  type TestCase,
  type TestDbStub,
  type TestSuiteElement,
} from "./model";
import { TraceRecorder } from "./profiler";
import type { Project } from "./project";
import {
  runFlow,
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
  outcome: TestRunOutcome;
  assertions: AssertionResult[];
  logs: RunLine[];
}

export interface TestSuiteResult {
  suiteId: string;
  passedCount: number;
  failedCount: number;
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

export async function runTestCase(
  project: Project,
  projects: readonly Project[],
  suite: TestSuiteElement,
  testCase: TestCase,
  executors: TestExecutors = {},
): Promise<TestCaseResult> {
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
  let capture: RunCapture = {
    ok: false,
    outputs: {},
    executedNodes: [],
    executedNodeIds: [],
    executedEdgeIds: [],
  };

  const baseOptions = {
    onLine: (line: RunLine) => logs.push(line),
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
  const outcome: TestRunOutcome = {
    ok: capture.ok,
    outputs: capture.outputs,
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

  return {
    caseId: testCase.id,
    caseName: testCase.name,
    passed,
    durationMs: trace.totalMs,
    dbCount: trace.summary.dbCount,
    outcome,
    assertions,
    logs,
  };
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
    const res = await runTestCase(project, projects, suite, testCase, executors);
    cases.push(res);
    totalMs += res.durationMs;
  }
  const passedCount = cases.filter((c) => c.passed).length;
  return {
    suiteId: suite.id,
    passedCount,
    failedCount: cases.length - passedCount,
    totalMs,
    ranAt: Date.now(),
    cases,
  };
}
