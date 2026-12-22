import { describe, expect, it } from "vitest";
import { buildDesignTokens, safeStructuralValue } from "@/domain/design-system";
import {
  applyStylePreset,
  applyThemePreset,
  DEFAULT_THEME_PRESET,
  inferThemePreset,
  isDefaultThemePreset,
  STYLE_OPTIONS,
} from "@/domain/theme-presets";

describe("theme-presets", () => {
  it("applies Style, Primary, Neutral, Font, and Radius into full light/dark DesignTokensElement", () => {
    const base = buildDesignTokens("tok-1", "Tokens");
    const next = applyThemePreset(base, {
      style: "fluent",
      primary: "emerald",
      neutral: "slate",
      font: "inter",
      radius: "0.75rem",
    });

    expect(next.stylePreset).toBe("fluent");
    expect(next.backdropBlur).toBe("16px");
    expect(next.density).toBe("0.9");
    expect(next.colors.primary).toBe("#059669");
    expect(next.colors.background).toBe("#ffffff");
    expect(next.colors.muted).toBe("#f1f5f9");
    expect(next.darkColors?.primary).toBe("#34d399");
    expect(next.darkColors?.background).toBe("#020617");
    expect(next.fonts.sans).toContain("Inter");
    expect(next.radius).toBe("0.75rem");
    expect(next.contentWidth).toBe(base.contentWidth);
  });

  it("supports all 6 curated styles with valid structural tokens", () => {
    expect(STYLE_OPTIONS.map((s) => s.id)).toEqual(["shadcn", "fluent", "material", "apple", "linear", "brutalist", "avalonia"]);
    const base = buildDesignTokens("tok-s", "Tokens");

    for (const style of STYLE_OPTIONS) {
      const applied = applyStylePreset(base, style.id);
      expect(applied.stylePreset).toBe(style.id);
      expect(applied.radius).toBe(style.defaults.radius);
      if (style.structural.borderWidth) expect(safeStructuralValue("borderWidth", applied.borderWidth)).not.toBeNull();
      if (style.structural.shadowCard) expect(safeStructuralValue("shadowCard", applied.shadowCard)).not.toBeNull();
      if (style.structural.shadowControl) expect(safeStructuralValue("shadowControl", applied.shadowControl)).not.toBeNull();
      if (style.structural.backdropBlur) expect(safeStructuralValue("backdropBlur", applied.backdropBlur)).not.toBeNull();
      if (style.structural.density) expect(safeStructuralValue("density", applied.density)).not.toBeNull();
    }
  });

  it("infers preset config back from DesignTokensElement and detects default preset", () => {
    const base = buildDesignTokens("tok-2", "Tokens");
    const custom = applyThemePreset(base, {
      style: "brutalist",
      primary: "blue",
      neutral: "stone",
      font: "jetbrains-mono",
      radius: "0.25rem",
    });

    expect(inferThemePreset(custom)).toEqual({
      style: "brutalist",
      primary: "blue",
      neutral: "stone",
      font: "jetbrains-mono",
      radius: "0.25rem",
      iconLibrary: "lucide",
      iconWeight: "regular",
    });
    expect(isDefaultThemePreset(inferThemePreset(custom))).toBe(false);

    const reset = applyThemePreset(custom, DEFAULT_THEME_PRESET);
    expect(isDefaultThemePreset(inferThemePreset(reset))).toBe(true);
  });
});
