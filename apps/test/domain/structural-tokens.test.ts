import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { buildDesignTokens, DEFAULT_MICRO_INTERACTION_CSS, pageVariables, safeStructuralValue, safeStylePreset, scopedMicroInteractionCss, scopedStructuralCss, structuralCss, structuralVariables, stylePresetCss } from "../../src/domain/design-system";

interface Case {
  name: string;
  tokens: Record<string, string>;
  stylePreset: string;
  variables: Record<string, string>;
  css: string;
}

const cases = JSON.parse(readFileSync(resolve(import.meta.dirname, "../../../backend/internal/codegen/testdata/structural-cases.json"), "utf8")) as Case[];

describe("structural tokens against the cases the generated app is tested with", () => {
  it.each(cases.map((c) => [c.name, c] as const))("%s", (_name, c) => {
    expect(structuralVariables(c.tokens)).toEqual(c.variables);
    expect(structuralCss(c.tokens)).toBe(c.css);
    expect(safeStylePreset(c.tokens.stylePreset) ?? "").toBe(c.stylePreset);
  });
});

describe("structural tokens", () => {
  it("add nothing to the page variables of a Design System that sets none", () => {
    const vars = pageVariables(buildDesignTokens("t", "Tokens"));
    expect(Object.keys(vars).filter((k) => k.startsWith("--ds-") && !["--ds-radius", "--ds-font-sans", "--ds-font-serif", "--ds-font-mono"].includes(k))).toEqual([]);
  });

  it("are page variables in both modes when set", () => {
    const tokens = { ...buildDesignTokens("t", "Tokens"), borderWidth: "2px", density: "0.9", shadowCard: "0 1px 2px rgb(0 0 0 / 0.1)" };
    for (const mode of ["light", "dark"] as const) {
      const vars = pageVariables(tokens, mode);
      expect(vars["--ds-border-width"]).toBe("2px");
      expect(vars["--ds-density"]).toBe("0.9");
      expect(vars["--ds-shadow-card"]).toBe("0 1px 2px rgb(0 0 0 / 0.1)");
      expect(vars["--ds-shadow-control"]).toBeUndefined();
    }
  });

  it("write no CSS at all when none is set", () => {
    expect(structuralCss(buildDesignTokens("t", "Tokens"))).toBe("");
    expect(structuralCss(undefined)).toBe("");
  });

  it("only accept values that cannot leave the rule they are written into", () => {
    for (const bad of ["1px; color: red", "1px}", "{", "url(http://x)", "expression(1)", "1px /* c */", "a\\b", '1px"', "1px'", "@import", ""]) {
      expect(safeStructuralValue("borderWidth", bad), bad).toBeNull();
    }
    expect(safeStructuralValue("shadowCard", "0 1px 2px 0 rgb(0 0 0 / 0.05), inset 0 1px 0 #fff")).not.toBeNull();
    expect(safeStructuralValue("backdropBlur", "calc(8px + 2px)")).toBe("calc(8px + 2px)");
  });

  it("keep a density between 0.5 and 2 and write it as a plain number", () => {
    expect(safeStructuralValue("density", "1.0")).toBe("1");
    expect(safeStructuralValue("density", "0.5")).toBe("0.5");
    expect(safeStructuralValue("density", "2")).toBe("2");
    for (const bad of ["0.49", "2.01", "-1", "abc", "1e1", "1,5", "NaN"]) expect(safeStructuralValue("density", bad), bad).toBeNull();
  });

  it("take a style name of lowercase letters, digits and dashes", () => {
    expect(safeStylePreset("editorial-warm")).toBe("editorial-warm");
    for (const bad of ["Editorial", "a b", "-x", "x".repeat(41), "", "a\"b", undefined]) expect(safeStylePreset(bad as string | undefined), String(bad)).toBeNull();
  });

  it("emit per-style CSS signatures only for the 5 signature styles", () => {
    for (const style of ["fluent", "material", "apple", "linear", "brutalist", "avalonia"] as const) {
      const css = stylePresetCss(style);
      expect(css).toContain(`[data-style="${style}"]`);
      expect(css).toContain("transition-duration:");
      expect(css).toContain(":focus-visible");
      expect(css).toContain('[data-slot="popover"]');
      expect(css).toContain('[data-slot="dialog"]');
      expect(css).toContain(":active");
    }
    for (const empty of ["shadcn", "", "unknown", "Bad Name", undefined]) {
      expect(stylePresetCss(empty)).toBe("");
    }
  });

  it("prefixes every structural rule with the scope selector in scopedStructuralCss", () => {
    const tokens = {
      ...buildDesignTokens("t", "Tokens"),
      stylePreset: "fluent",
      borderWidth: "1px",
      shadowCard: "0 2px 4px rgb(0 0 0 / 0.08)",
      shadowControl: "0 1px 2px rgb(0 0 0 / 0.06)",
      backdropBlur: "16px",
      density: "0.9",
    };
    const css = scopedStructuralCss(tokens, '[data-testid="design-system-preview"]');
    expect(css).toContain('[data-testid="design-system-preview"] [data-slot="card"]');
    expect(css).toContain('[data-testid="design-system-preview"] [data-slot="nav"]');
    expect(css).toContain('[data-testid="design-system-preview"] [data-slot="table"] :is(th, td)');
    expect(css).toContain("backdrop-filter: blur(var(--ds-backdrop-blur));");
    expect(css).toContain('[data-style="fluent"] :is([data-slot="input"], [data-slot="select-trigger"]):focus-visible');
  });

  it("provides design-system-governed default micro-interactions and Radix open/close animations", () => {
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain("@keyframes maOverlayIn");
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain("@keyframes maAccordionIn");
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain("@keyframes maCheckIn");
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain('[data-slot="button"]:active:not(:disabled)');
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain('[data-variant="default"]');
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain('[data-variant="outline"]');
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain('[data-variant="ghost"]');
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain('[data-variant="link"]');
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain('[data-variant="destructive"]');
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain('[data-variant="secondary"]');
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain('[data-slot="card"][data-interactive="true"]:hover');
    expect(DEFAULT_MICRO_INTERACTION_CSS).toContain("prefers-reduced-motion: reduce");

    const scoped = scopedMicroInteractionCss('[data-testid="design-system-preview"]');
    expect(scoped).toContain('[data-testid="design-system-preview"] [data-slot="button"]');
    const fluent = stylePresetCss("fluent");
    expect(fluent).not.toContain("@layer components");
    expect(fluent).toContain("border-bottom-width: 2px;");
    expect(fluent).toContain("box-shadow: none;");
    expect(stylePresetCss("linear")).toContain('[data-slot="button"][data-variant="outline"]');
    expect(stylePresetCss("material")).toContain('[data-slot="button"]:not([data-variant="ghost"]):not([data-variant="link"]):hover');
  });
});
