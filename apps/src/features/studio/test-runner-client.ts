import { executeCrypto } from "@/adapters/crypto-executor";
import { executeEntityAction } from "@/adapters/entity-action-executor";
import { executeQuery } from "@/adapters/query-executor";
import type { TestLayer, TestSuiteElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { runTestSuite } from "@/domain/test-runner";
import { useStudioStore } from "@/store/studio-store";

export const LAYER_ORDER: readonly TestLayer[] = ["handlers", "logic", "repository"];

/** Returns project test suites ordered strictly by Handlers (E2E) -> Logic (Unit) -> Repository (Integration). */
export function orderedProjectTestSuites(project: Project, layer?: TestLayer): TestSuiteElement[] {
  const rank = new Map<TestLayer, number>(LAYER_ORDER.map((l, idx) => [l, idx]));
  return project.elements
    .filter((entry): entry is TestSuiteElement => entry.kind === "testSuite" && (!layer || entry.layer === layer))
    .sort((a, b) => {
      const diff = (rank.get(a.layer) ?? 99) - (rank.get(b.layer) ?? 99);
      return diff !== 0 ? diff : a.name.localeCompare(b.name);
    });
}

/** Runs the given test suites sequentially and streams each suite's result into studio-store. */
export async function runSuitesInStudio(
  project: Project,
  projects: readonly Project[],
  suites: readonly TestSuiteElement[],
): Promise<void> {
  const store = useStudioStore.getState();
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
