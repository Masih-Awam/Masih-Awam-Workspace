import { describe, expect, it } from "vitest";
import { issueKey, parseTestFailure } from "../../src/domain/diagnostic-issues";

describe("parseTestFailure", () => {
  it("reads the suite and case of a failed unit test from the project's own Node run", () => {
    const issue = "[Codegen error] Vitest Unit Tests: tests/frontend.test.ts > CreateSessionTest > EmptyTitleRejected: AssertionError: expected null not to be null (at tests/frontend.test.ts:220:26)";
    expect(parseTestFailure(issue)).toEqual({ suite: "CreateSessionTest", caseName: "EmptyTitleRejected" });
  });

  it("reads the baseline tests as a suite too, and ignores everything else", () => {
    expect(parseTestFailure("[Codegen error] Vitest Unit Tests: tests/frontend.test.ts > Frontend baseline > executes all shared client actions: Error: x")).toEqual({ suite: "Frontend baseline", caseName: "executes all shared client actions" });
    expect(parseTestFailure("[Codegen error] Biome Lint: src/App.tsx: unused import")).toBeNull();
    expect(parseTestFailure("[Coverage error] 2 target(s) have no test suite")).toBeNull();
  });
});

describe("issueKey", () => {
  it("is the same for the same failing test whatever the error says, and the text otherwise", () => {
    const a = "[Codegen error] Vitest Unit Tests: tests/frontend.test.ts > S > C: AssertionError: expected 1 (at tests/frontend.test.ts:1:1)";
    const b = "[Codegen error] Vitest Unit Tests: tests/frontend.test.ts > S > C: Error: other (at tests/frontend.test.ts:9:9)";
    expect(issueKey(a)).toBe(issueKey(b));
    expect(issueKey("[TrueChange error] A: x")).toBe("[TrueChange error] A: x");
  });
});
