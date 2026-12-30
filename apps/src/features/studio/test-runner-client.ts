import { runGeneratedTestsApi, type TestCaseOutcome } from "@/adapters/codegen-api";
import { executeCrypto } from "@/adapters/crypto-executor";
import { executeEntityAction } from "@/adapters/entity-action-executor";
import { executeQuery } from "@/adapters/query-executor";
import { isFlowElement, type TestCase, type TestLayer, type TestSuiteElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { runTestCase, runTestSuite, type TestCaseResult, type TestSuiteResult } from "@/domain/test-runner";
import { useStudioStore } from "@/features/studio/state/studio-store";

export const LAYER_ORDER: readonly TestLayer[] = ["interface", "handlers", "logic", "repository"];

/** Returns project test suites ordered strictly by Interface (Playwright E2E) -> Handlers (E2E) -> Logic (Unit) -> Repository (Integration). */
export function orderedProjectTestSuites(project: Project, layer?: TestLayer): TestSuiteElement[] {
  const rank = new Map<TestLayer, number>(LAYER_ORDER.map((l, idx) => [l, idx]));
  return project.elements
    .filter((entry): entry is TestSuiteElement => entry.kind === "testSuite" && (!layer || entry.layer === layer))
    .sort((a, b) => {
      const diff = (rank.get(a.layer) ?? 99) - (rank.get(b.layer) ?? 99);
      return diff !== 0 ? diff : a.name.localeCompare(b.name);
    });
}

function isGeneratedProject(project: Project): boolean {
  return (
    (project.kind === "backend" && project.stackId === "nodejs") ||
    (project.kind === "frontend" && project.stackId === "react")
  );
}

function outcomeToCaseResult(
  project: Project,
  suite: TestSuiteElement,
  tc: TestCase,
  outcome: TestCaseOutcome | undefined,
): TestCaseResult {
  const passed = outcome ? outcome.status === "passed" : false;
  const failures = outcome?.failureMessages ?? (outcome ? [] : ["Test case did not execute in generated Vitest suite."]);
  const durationMs = Math.round(outcome?.durationMs ?? 0);
  const targetEl = passed ? project.elements.find((e) => e.id === suite.targetId) : undefined;
  const flow = targetEl && isFlowElement(targetEl) ? targetEl : undefined;
  return {
    caseId: tc.id,
    caseName: tc.name,
    passed,
    durationMs,
    dbCount: 0,
    outcome: {
      ok: passed,
      outputs: {},
      errorMessage: passed ? undefined : failures.join("\n"),
      executedNodes: flow ? flow.nodes.map((n) => n.name) : [],
      executedNodeIds: flow ? flow.nodes.map((n) => n.id) : [],
      executedEdgeIds: flow ? flow.edges.map((e) => e.id) : [],
      dbCount: 0,
      totalMs: durationMs,
    },
    assertions: [
      {
        assertionId: `${tc.id}-vitest`,
        passed,
        actual: passed ? "passed" : outcome?.status ?? "missing",
        message: passed ? "Vitest assertion passed" : failures[0] || "Vitest assertion failed",
      },
    ],
    logs: failures.map((msg) => ({ level: "error", text: "Vitest", depth: 0, detail: msg })),
  };
}

/** Runs the given test suites (executing real generated Vitest code in the sandbox for Node.js backends). */
export async function runSuitesInStudio(
  project: Project,
  projects: readonly Project[],
  suites: readonly TestSuiteElement[],
): Promise<void> {
  const store = useStudioStore.getState();
  store.setTestRunError(null);

  if (isGeneratedProject(project)) {
    for (const s of suites) store.setTestRunning(s.id, true);
    try {
      const res = await runGeneratedTestsApi(project.id, { suiteIds: suites.map((s) => s.id) });
      if (!res.ok) {
        useStudioStore.getState().setTestRunError({ code: res.code, message: res.message });
        return;
      }
      const byCaseId = new Map<string, TestCaseOutcome>();
      for (const c of res.result.cases) {
        if (c.caseId) byCaseId.set(c.caseId, c);
      }
      for (const suite of suites) {
        const cases: TestCaseResult[] = suite.cases.map((tc) => outcomeToCaseResult(project, suite, tc, byCaseId.get(tc.id)));
        const passedCount = cases.filter((c) => c.passed).length;
        const suiteResult: TestSuiteResult = {
          suiteId: suite.id,
          passedCount,
          failedCount: cases.length - passedCount,
          totalMs: cases.reduce((sum, c) => sum + c.durationMs, 0),
          ranAt: Date.now(),
          cases,
        };
        useStudioStore.getState().setTestSuiteResult(suite.id, suiteResult);
      }
    } finally {
      for (const s of suites) useStudioStore.getState().setTestRunning(s.id, false);
    }
    return;
  }

  for (const suite of suites) {
    store.setTestRunning(suite.id, true);
    try {
      const result = await runTestSuite(project, projects, suite, {
        runEntityAction: executeEntityAction,
        runQuery: executeQuery,
        runCrypto: executeCrypto,
      });
      useStudioStore.getState().setTestSuiteResult(suite.id, result);
    } finally {
      useStudioStore.getState().setTestRunning(suite.id, false);
    }
  }
}

/** Runs a single test case (executing real generated Vitest code in the sandbox for Node.js backends). */
export async function runCaseInStudio(
  project: Project,
  projects: readonly Project[],
  suite: TestSuiteElement,
  testCase: TestCase,
): Promise<TestCaseResult | null> {
  const store = useStudioStore.getState();
  store.setTestRunError(null);

  if (isGeneratedProject(project)) {
    const res = await runGeneratedTestsApi(project.id, { caseId: testCase.id });
    if (!res.ok) {
      useStudioStore.getState().setTestRunError({ code: res.code, message: res.message });
      return null;
    }
    const matched = res.result.cases.find((c) => c.caseId === testCase.id);
    return outcomeToCaseResult(project, suite, testCase, matched);
  }

  return runTestCase(project, projects, suite, testCase, {
    runEntityAction: executeEntityAction,
    runQuery: executeQuery,
    runCrypto: executeCrypto,
  });
}
