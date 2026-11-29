import { describe, expect, it } from "vitest";
import { buildTailwind, withPrefix } from "../../src/lib/tailwind-runtime";

describe("the Tailwind engine for widgets", () => {
  it("names every class for the widgets, variants included, and ignores extra spaces", () => {
    expect(withPrefix("  flex   hover:bg-blue-600 md:p-4 ")).toBe("ma:flex ma:hover:bg-blue-600 ma:md:p-4");
    expect(withPrefix("")).toBe("");
  });

  it("builds CSS only for the classes given, under names that cannot reach the studio's own styles", async () => {
    const css = await buildTailwind(["inline-flex", "bg-blue-600", "hover:underline", "not-a-class"]);
    expect(css).toContain(".ma\\:inline-flex");
    expect(css).toContain(".ma\\:bg-blue-600");
    expect(css).toContain("--ma-color-blue-600");
    expect(css).toContain(".ma\\:hover\\:underline");
    expect(css).not.toContain("not-a-class");
    // Nothing is written under a name the studio's own CSS uses.
    expect(css).not.toMatch(/(^|[^:\\a-z-])\.inline-flex/);
    expect(css).not.toMatch(/--color-blue-600/);
  });
});
