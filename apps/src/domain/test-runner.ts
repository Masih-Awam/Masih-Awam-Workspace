import type { CryptoExecutor } from "./crypto";
import type {
  FlowElement,
  ServerActionElement,
  TestActionStub,
  TestCase,
  TestSuiteElement,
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

  const profiler = new TraceRecorder();
  const logs: RunLine[] = [];
  let capture: RunCapture = { ok: false, outputs: {}, executedNodes: [] };

  const baseOptions = {
    onLine: (line: RunLine) => logs.push(line),
    projects,
    roleIds: testCase.roleId ? [testCase.roleId] : [],
    runEntityAction: executors.runEntityAction,
    runQuery: executors.runQuery,
    runCrypto: executors.runCrypto,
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
        };
        authBlocked = true;
      } else {
        const authOk = await runFlow(project, authAction, {
          ...baseOptions,
          inputs: testCase.authInputs,
        });
        if (!authOk) {
          authBlocked = true;
        }
      }
    }
    if (!authBlocked) {
      await runFlow(project, action, {
        ...baseOptions,
        inputs: testCase.inputs,
      });
    }
  } else {
    // Strictly enforce blackbox vs whitebox: handlers never get onCallAction stubs.
    const onCallAction = suite.methodology === "whitebox" ? buildStubHandler(testCase.stubs) : undefined;
    await runFlow(project, action, {
      ...baseOptions,
      inputs: testCase.inputs,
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
