import { describe, expect, it } from "vitest";
import { designOf } from "../../src/domain/ui-styles";
import { responsiveSides, responsiveValue, setResponsiveSides, setResponsiveValue, styleForViewport, mergeStyles } from "../../src/domain/ui-styles";
import { createProject } from "../../src/domain/factories";
import { upgradeProjects } from "../../src/domain/migrate";
import type { Project } from "../../src/domain/project";
import { WIDGET_DEFS } from "../../src/domain/widgets";

const project = createProject({ name: "Site", description: "", kind: "frontend", stackId: "react", colorId: "blue" });

describe("Screen and Block styles", () => {
  it("inherits responsive values from Desktop through Tablet to Mobile", () => {
    const style = { gap: { desktop: "16px", mobile: "8px" } };
    expect(responsiveValue(style.gap, "desktop")).toBe("16px");
    expect(responsiveValue(style.gap, "tablet")).toBe("16px");
    expect(responsiveValue(style.gap, "mobile")).toBe("8px");
  });

  it("preserves explicit zero values and resets only the chosen viewport", () => {
    const value = { padding: { desktop: { top: "0px", right: "8px" } } };
    expect(responsiveSides(value.padding, "desktop")).toEqual({ top: "0px", right: "8px" });
    expect(setResponsiveSides(value.padding, "desktop", { top: "" })).toEqual({ desktop: { right: "8px" } });
    expect(setResponsiveValue({ desktop: "16px" }, "mobile", "")).toEqual({ desktop: "16px" });
  });

  it("merges project defaults with local responsive overrides", () => {
    const merged = mergeStyles(
      { padding: { desktop: { top: "8px", left: "8px" } }, color: { desktop: "#111111" } },
      { padding: { mobile: { top: "0px" } }, color: { mobile: "#ffffff" } },
    );
    expect(responsiveSides(merged.padding, "mobile")).toEqual({ top: "0px", left: "8px" });
    expect(responsiveValue(merged.color, "tablet")).toBe("#111111");
    expect(responsiveValue(merged.color, "mobile")).toBe("#ffffff");
  });

  it("translates layout and content width presets into preview styles", () => {
    expect(styleForViewport({ display: { desktop: "grid" }, columns: { desktop: "2" }, width: { desktop: "content" } }, "desktop")).toMatchObject({
      display: "grid",
      gridTemplateColumns: "repeat(2, minmax(0, 1fr))",
      width: "100%",
      maxWidth: "var(--ma-content-width)",
    });
    expect(styleForViewport({ layout: { desktop: "row" } }, "desktop")).toMatchObject({ display: "flex", flexDirection: "row" });
    expect(styleForViewport({ layout: { mobile: "grid" }, columns: { mobile: "2" } }, "mobile")).toMatchObject({ display: "grid", gridTemplateColumns: "repeat(2, minmax(0, 1fr))" });
    expect(styleForViewport({ height: { desktop: "400px" }, minWidth: { desktop: "120px" }, minHeight: { desktop: "80px" }, overflow: { desktop: "hidden" } }, "desktop")).toMatchObject({
      height: "400px",
      minWidth: "120px",
      minHeight: "80px",
      overflow: "hidden",
    });
  });

  it("declares supported style controls in the widget registry", () => {
    expect(WIDGET_DEFS.container.styleSupports).toContain("layout");
    expect(WIDGET_DEFS.container.styleSupports).toContain("gap");
    expect(WIDGET_DEFS.text.styleSupports).toContain("fontSize");
    expect(WIDGET_DEFS.if.styleSupports).not.toContain("fontSize");
  });

  it("provides design defaults for new and older projects", () => {
    expect(designOf(project).spacingScale).toContain("24px");
    expect(designOf(project).defaults.container?.gap?.desktop).toBe("12px");
    const legacy = { ...project, design: undefined } as Project;
    expect(designOf(upgradeProjects([legacy])[0]).palette.length).toBeGreaterThan(0);
  });
});
