import { describe, expect, it } from "vitest";
import { codegenStepIssues, failedVitestTests } from "@/store/assistant-codegen-output";

const ESC = String.fromCharCode(27);

// The shape of a real failed Vitest step: a long passing tree first, the failures only after it.
const VITEST_OUTPUT = [
  " RUN  v5.1.2 /tmp/mawam-build-1",
  " ✓ tests/runtime.test.tsx (6 tests) 27ms",
  " ❯ tests/frontend.test.ts (23 tests | 3 failed) 115ms",
  "   × executes all shared client actions without runtime errors 10ms",
  "",
  "⎯⎯⎯⎯⎯⎯ Failed Tests 3 ⎯⎯⎯⎯⎯⎯⎯",
  "",
  " FAIL  tests/frontend.test.ts > Frontend baseline > executes all shared client actions without runtime errors",
  'Error: "CountEntry" is not a variable, parameter or node result here.',
  " ❯ lookup src/shared/runtime/expression.ts:202:9",
  "    200|     return value;",
  "",
  " FAIL  tests/frontend.test.ts > [suite:9bf0585c-309b-4672-8cf8-0d87ba5a2178] CreateSessionTest > [case:bef6a2fc-f6b2-40c6-9c40-e3937d4c006b] EmptyTitleRejected",
  "AssertionError: expected null not to be null",
  " ❯ tests/frontend.test.ts:220:26",
  "",
  ` ${ESC}[41m${ESC}[1m FAIL ${ESC}[22m${ESC}[49m  tests/frontend.test.ts > [suite:2b5a7acc-0b5f-4130-b1df-aad6f9c4132f] CheckSkuUniqueTest > [case:14cc2d29-34ab-49e9-a41d-1a5a0d749ead] DuplicateSkuFound`,
  `${ESC}[31mAssertionError: expected '' to be '1'${ESC}[39m`,
  " ❯ tests/frontend.test.ts:653:60",
].join("\n");

describe("failedVitestTests", () => {
  it("lists each failed test with its first error and location, without generated ids", () => {
    const failures = failedVitestTests(VITEST_OUTPUT);
    expect(failures).toEqual([
      'tests/frontend.test.ts > Frontend baseline > executes all shared client actions without runtime errors: Error: "CountEntry" is not a variable, parameter or node result here. (at src/shared/runtime/expression.ts:202:9)',
      "tests/frontend.test.ts > CreateSessionTest > EmptyTitleRejected: AssertionError: expected null not to be null (at tests/frontend.test.ts:220:26)",
      "tests/frontend.test.ts > CheckSkuUniqueTest > DuplicateSkuFound: AssertionError: expected '' to be '1' (at tests/frontend.test.ts:653:60)",
    ]);
  });

  it("returns nothing when no test failed", () => {
    expect(failedVitestTests(" ✓ tests/runtime.test.tsx (6 tests) 27ms")).toEqual([]);
  });
});

describe("codegenStepIssues", () => {
  it("reports every failed Vitest test instead of the head of the output", () => {
    const issues = codegenStepIssues("Vitest Unit Tests", VITEST_OUTPUT);
    expect(issues).toHaveLength(3);
    expect(issues.every((i) => i.startsWith("[Codegen error] Vitest Unit Tests: tests/frontend.test.ts"))).toBe(true);
    expect(issues.join("\n")).not.toContain("RUN  v5.1.2");
  });

  it("caps the listed failures and says how many were left out", () => {
    const many = Array.from({ length: 12 }, (_, i) => ` FAIL  tests/a.test.ts > case ${i}\nError: boom ${i}\n ❯ tests/a.test.ts:${i + 1}:1`).join("\n\n");
    const issues = codegenStepIssues("Vitest Unit Tests", many);
    expect(issues).toHaveLength(9);
    expect(issues.at(-1)).toBe("[Codegen error] Vitest Unit Tests: 4 more failing test(s) not listed.");
  });

  it("keeps the tail when Vitest crashed before any test ran", () => {
    const issues = codegenStepIssues("Vitest Unit Tests", `${"x".repeat(1000)}\nSyntaxError-ish crash at config`);
    expect(issues).toHaveLength(1);
    expect(issues[0]).toContain("crash at config");
    expect(issues[0]!.length).toBeLessThan(400);
  });

  it("keeps the head of other steps, unchanged", () => {
    expect(codegenStepIssues("Biome Lint", "src/App.tsx: unused import")).toEqual(["[Codegen error] Biome Lint: src/App.tsx: unused import"]);
    expect(codegenStepIssues("Typecheck", undefined)).toEqual(["[Codegen error] Typecheck: Failed"]);
    expect(codegenStepIssues("Typecheck", "y".repeat(500))[0]!.length).toBe("[Codegen error] Typecheck: ".length + 320);
  });
});
