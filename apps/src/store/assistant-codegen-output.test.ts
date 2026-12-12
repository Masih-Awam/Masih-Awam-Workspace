import { describe, expect, it } from "vitest";
import { biomeErrors, codegenStepIssues } from "./assistant-codegen-output";

const BAR = "━".repeat(40);
const OUTPUT = [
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
    expect(biomeErrors(OUTPUT)).toEqual([
      "src/pages/Home.tsx:12:7 lint/a11y/useAltText: Provide a text alternative through the alt attribute.",
      "src/pages/Menu.tsx:30:9 lint/a11y/useButtonType: Provide an explicit type prop for the button element.",
    ]);
  });

  it("are the issues of the step, one line each, and not the head of its output", () => {
    const issues = codegenStepIssues("Biome Format & Lint", OUTPUT);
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
