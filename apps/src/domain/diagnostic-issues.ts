/** A failed unit test as the project's own Node run reports it, mapped back to the suite and case that Studio knows. */
export interface TestFailure {
  suite: string;
  caseName: string;
}

const NODE_TEST_FAILURE = /^\[Codegen error\] Vitest Unit Tests: [^>]+ > ([^>]+?) > ([^:]+?)(?:: |$)/;

/** The suite and case a diagnostic is about, or null when it is not a failed unit test. */
export function parseTestFailure(issue: string): TestFailure | null {
  const match = NODE_TEST_FAILURE.exec(issue);
  return match ? { suite: match[1]!, caseName: match[2]! } : null;
}

/** The same problem across rounds, even when the words around it (the error, the location) change. */
export function issueKey(issue: string): string {
  const failure = parseTestFailure(issue);
  return failure ? `${failure.suite} > ${failure.caseName}` : issue.slice(0, 120);
}
