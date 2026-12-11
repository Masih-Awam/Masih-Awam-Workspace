import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { contrastChecks, contrastRatio } from "../../src/domain/contrast";
import { buildDesignTokens, DEFAULT_DARK_COLORS, darkPalette, pageVariables, startingMode } from "../../src/domain/design-system";

const tokens = (colors: Record<string, string> = {}, darkColors?: Record<string, string>) => ({
  ...buildDesignTokens("t", "Tokens"),
  colors: { ...buildDesignTokens("t", "Tokens").colors, ...colors },
  ...(darkColors ? { darkColors } : {}),
});

describe("darkPalette against the cases the generated app is tested with", () => {
  const cases = JSON.parse(readFileSync(resolve(import.meta.dirname, "../../../backend/internal/codegen/testdata/dark-palette-cases.json"), "utf8")) as {
    name: string;
    colors: Record<string, string>;
    darkColors: Record<string, string>;
    dark: Record<string, string>;
  }[];
  it.each(cases.map((c) => [c.name, c] as const))("%s", (_name, c) => {
    expect(darkPalette(tokens(c.colors, c.darkColors))).toEqual(c.dark);
  });
});

describe("darkPalette", () => {
  it("is the neutral dark palette for a Design System that sets no dark colors and keeps the neutral brand", () => {
    expect(darkPalette(tokens())).toEqual(DEFAULT_DARK_COLORS);
    expect(darkPalette(tokens({ background: "#fffaf0", border: "#d6d3d1" }))).toEqual(DEFAULT_DARK_COLORS);
  });

  it("keeps a custom brand primary, its foreground and its ring in dark mode instead of turning them back into white", () => {
    const dark = darkPalette(tokens({ primary: "#0f766e", "primary-foreground": "#ffffff", ring: "#0f766e" }));
    expect(dark.primary).toBe("#0f766e");
    expect(dark["primary-foreground"]).toBe("#ffffff");
    expect(dark.ring).toBe("#0f766e");
    expect(dark.background).toBe("#09090b");
  });

  it("compares the brand colors without caring about case", () => {
    expect(darkPalette(tokens({ primary: "#18181B" })).primary).toBe("#fafafa");
  });

  it("lets dark colors win over the carried brand color and over the neutral ones, and ignores blank ones", () => {
    const dark = darkPalette(tokens({ primary: "#0f766e" }, { primary: "#5eead4", background: "#1c1917", foreground: "  ", success: "#4ade80" }));
    expect(dark.primary).toBe("#5eead4");
    expect(dark.background).toBe("#1c1917");
    expect(dark.foreground).toBe("#fafafa");
    expect(dark.success).toBe("#4ade80");
  });
});

describe("pageVariables in dark mode", () => {
  it("is the light variables by default and when asked for light", () => {
    const t = tokens({ primary: "#0f766e" });
    expect(pageVariables(t)).toEqual(pageVariables(t, "light"));
    expect(pageVariables(t)["--primary"]).toBe("#0f766e");
    expect(pageVariables(t)["--background"]).toBe("#ffffff");
  });

  it("uses the dark palette for dark, keeps the colors dark does not name (success, warning) from light, and the rest as before", () => {
    const t = tokens({ primary: "#0f766e" }, { background: "#1c1917" });
    const vars = pageVariables(t, "dark");
    expect(vars["--background"]).toBe("#1c1917");
    expect(vars["--primary"]).toBe("#0f766e");
    expect(vars["--secondary"]).toBe("#27272a");
    expect(vars["--success"]).toBe(t.colors.success);
    expect(vars["--ds-radius"]).toBe(t.radius);
  });

  it("is empty with no tokens in either mode", () => {
    expect(pageVariables(undefined, "dark")).toEqual({});
  });
});

describe("contrast", () => {
  it("knows the extremes and the shorthand form", () => {
    expect(contrastRatio("#000000", "#ffffff")).toBeCloseTo(21, 5);
    expect(contrastRatio("#fff", "#ffffff")).toBeCloseTo(1, 5);
    expect(contrastRatio("#777777", "#ffffff")).toBeCloseTo(4.48, 2);
  });

  it("has no ratio for something that is not a hex color", () => {
    expect(contrastRatio("rgb(0,0,0)", "#ffffff")).toBeNull();
    expect(contrastRatio("", "#ffffff")).toBeNull();
  });

  it("passes the neutral dark palette, and the neutral light one except the red destructive button, which is under 4.5:1 and is shown as such", () => {
    const t = tokens();
    expect(contrastChecks({ ...t.colors, ...darkPalette(t) }).filter((c) => !c.pass).map((c) => c.label)).toEqual([]);
    expect(contrastChecks(t.colors).filter((c) => !c.pass).map((c) => c.label)).toEqual(["Text on destructive"]);
  });

  it("flags text under 4.5:1 and a control under 3:1, and a value that is not a hex color", () => {
    const checks = contrastChecks({ ...tokens().colors, "primary-foreground": "#e5e5e5", ring: "#f0f0f0", primary: "#ffffff", background: "#ffffff" });
    const failed = checks.filter((c) => !c.pass).map((c) => c.label);
    expect(failed).toContain("Text on primary");
    expect(failed).toContain("Focus ring against background");
    expect(failed).toContain("Primary against background");
    expect(checks.find((c) => c.label === "Text on primary")?.required).toBe(4.5);
    expect(checks.find((c) => c.label === "Focus ring against background")?.required).toBe(3);
    const bad = contrastChecks({ ...tokens().colors, foreground: "red" });
    expect(bad.find((c) => c.label === "Text on background")).toMatchObject({ ratio: null, pass: false });
  });
});

describe("startingMode", () => {
  it("is dark only when the Design System says so", () => {
    expect(startingMode({ defaultMode: "dark" })).toBe("dark");
    expect(startingMode({ defaultMode: "light" })).toBe("light");
    expect(startingMode({})).toBe("light");
    expect(startingMode(undefined)).toBe("light");
  });
});
