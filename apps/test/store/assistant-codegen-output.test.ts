import { describe, expect, it } from "vitest";
import { biomeErrors, codegenStepIssues, failedVitestTests } from "@/store/assistant-codegen-output";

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

const BAR = "━".repeat(40);
const BIOME_OUTPUT = [
  `/tmp/mawam-build-1/biome.json:11:13 deserialize  DEPRECATED  ${BAR}`,
  "",
  "  i The use of the recommended field has been deprecated.",
  "",
  `server.mjs:174:45 lint/style/useTemplate  FIXABLE  ${BAR}`,
  "",
  "  i Template literals are preferred over string concatenation.",
  "",
  "    172 │     const range = parseRange(req.headers.range, size);",
  "",
  `src/shared/runtime/render.tsx:944:20 lint/style/noNonNullAssertion  FIXABLE  ${BAR}`,
  "",
  "  ! Forbidden non-null assertion.",
  "",
  `src/pages/Home.tsx:12:7 lint/a11y/useAltText ${BAR}`,
  "",
  "  × Provide a text alternative through the alt attribute.",
  "",
  "    10 │   return (",
  "",
  `src/pages/Menu.tsx:30:9 lint/a11y/useButtonType ${BAR}`,
  "",
  "  × Provide an explicit type prop for the button element.",
  "",
  "Checked 60 files in 120ms. Fixed 2 files.",
  "Found 2 errors.",
  "Found 1 warning.",
  "Found 3 infos.",
].join("\n");

describe("the errors of a Biome run", () => {
  it("are picked out of the infos and warnings that come first, with file, line and rule", () => {
    expect(biomeErrors(BIOME_OUTPUT)).toEqual([
      "src/pages/Home.tsx:12:7 lint/a11y/useAltText: Provide a text alternative through the alt attribute.",
      "src/pages/Menu.tsx:30:9 lint/a11y/useButtonType: Provide an explicit type prop for the button element.",
    ]);
  });

  it("are the issues of the step, one line each, and not the head of its output", () => {
    const issues = codegenStepIssues("Biome Format & Lint", BIOME_OUTPUT);
    expect(issues).toEqual([
      "[Codegen error] Biome Format & Lint: src/pages/Home.tsx:12:7 lint/a11y/useAltText: Provide a text alternative through the alt attribute.",
      "[Codegen error] Biome Format & Lint: src/pages/Menu.tsx:30:9 lint/a11y/useButtonType: Provide an explicit type prop for the button element.",
    ]);
    expect(issues.join("\n")).not.toContain("DEPRECATED");
  });

  it("keep the head of the output when it has no error to pick (a config failure, for example)", () => {
    const text = "biome.json:3:1 configuration ━━━\n  × Unknown key";
    expect(biomeErrors(text)).toEqual([]);
    expect(codegenStepIssues("Biome Format & Lint", text)[0]).toContain("Biome Format & Lint: biome.json:3:1 configuration");
  });

  it("list at most six, and a rule once per place", () => {
    const many = Array.from({ length: 9 }, (_, i) => `src/a${i}.tsx:1:1 lint/x/y ${BAR}\n\n  × Bad ${i}.`).join("\n");
    expect(codegenStepIssues("Biome Format & Lint", many)).toHaveLength(6);
  });
});
