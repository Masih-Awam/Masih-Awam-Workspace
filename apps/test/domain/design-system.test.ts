import { describe, expect, it } from "vitest";
import { canImportDesignSystem, designSystemOf, pageVariables, tokensOf, withDesignSystem } from "../../src/domain/design-system";
import { createProject, withDefaultDesignSystem, withDefaultUiComponents } from "../../src/domain/factories";
import { SHADCN_UI_COMPONENTS } from "../../src/domain/shadcn-catalog";
import { upgradeProjects } from "../../src/domain/migrate";
import type { DesignTokensElement, UiComponentElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import { importersOfProject } from "../../src/domain/sharing";
import { seedProjects } from "../../src/domain/seed";
import { foldersFor, tabsFor } from "../../src/domain/tree";
import { validateProject } from "../../src/domain/validate";
import { COMPONENT_BASES, addComponentAt, classesOf, propsOf } from "../../src/domain/widgets";
import { buildElement } from "../../src/domain/factories";
import type { ScreenElement } from "../../src/domain/model";
import { tailwindTheme as theme } from "../../src/lib/tailwind-theme";

const make = (kind: Project["kind"], name: string) => createProject({ name, description: "", kind, stackId: kind === "design" ? "tailwind" : "react", colorId: "blue" });
const system = () => make("design", "Brand");
const components = (project: Project) => project.elements.filter((element): element is UiComponentElement => element.kind === "uiComponent");

describe("a Design System project", () => {
  it("is its tokens and a UI Component for every widget, with no screens, tables or diagram", () => {
    const brand = system();
    expect(brand.elements.filter((element) => element.kind !== "uiComponent").map((element) => element.kind)).toEqual(["designTokens"]);
    expect(components(brand).map((component) => component.widget)).toEqual(COMPONENT_BASES);
    expect(tabsFor("design")).toEqual(["interface"]);
    expect(foldersFor("interface", "design").map((folder) => folder.kind)).toEqual(["designTokens", "uiComponent"]);
    expect(foldersFor("interface", "frontend").some((folder) => folder.kind === "designTokens")).toBe(true);
    const frontendApp = make("frontend", "WebApp");
    expect(tokensOf(frontendApp)?.colors.primary).toBe("#18181b");
    expect(SHADCN_UI_COMPONENTS).toHaveLength(68);
    expect(new Set(SHADCN_UI_COMPONENTS.map((c) => c.slug)).size).toBe(68);
    const shadcnSlugs = components(frontendApp).map((component) => component.shadcn).filter(Boolean);
    expect(shadcnSlugs).toEqual(SHADCN_UI_COMPONENTS.map((c) => c.slug));
    for (const widget of COMPONENT_BASES) {
      expect(components(frontendApp).some((component) => component.widget === widget)).toBe(true);
    }
    // Legacy project with only 11 Studio components gets backfilled to all 65 shadcn/ui components without duplicating Button/Form/Input.
    const legacyFrontend: Project = { ...frontendApp, elements: frontendApp.elements.filter((e) => !e.kind || e.kind !== "uiComponent" || ["Button", "Form", "Input"].includes(e.name)) };
    const backfilled = withDefaultDesignSystem(legacyFrontend);
    expect(components(backfilled)).toHaveLength(components(frontendApp).length);
    expect(components(backfilled).filter((c) => c.name === "Button")).toHaveLength(1);
    // Saved projects are upgraded without growing a diagram, which only a project with tables has.
    expect(upgradeProjects([brand]).map((project) => project.elements.some((element) => element.kind === "entityDiagram"))).toEqual([false]);
  });

  it("can be used by a project that has screens, and by nothing else", () => {
    expect(canImportDesignSystem("design", "frontend")).toBe(true);
    expect(canImportDesignSystem("design", "fullstack")).toBe(true);
    expect(canImportDesignSystem("design", "backend")).toBe(false);
    expect(canImportDesignSystem("design", "design")).toBe(false);
    expect(canImportDesignSystem("frontend", "frontend")).toBe(false);
  });

  it("is the one a project points to, unless it is gone, not a Design System, or the project itself", () => {
    const brand = system();
    const app = { ...make("frontend", "App"), designSystemId: brand.id };
    const projects = [brand, app];
    expect(designSystemOf(app, projects)).toBe(brand);
    expect(designSystemOf(app, [app])).toBeUndefined();
    expect(designSystemOf({ ...app, designSystemId: app.id }, projects)).toBeUndefined();
    expect(designSystemOf({ ...app, designSystemId: "nope" }, projects)).toBeUndefined();
    expect(designSystemOf(make("frontend", "Other"), projects)).toBeUndefined();
    expect(designSystemOf({ ...make("backend", "Api"), designSystemId: brand.id }, projects)).toBeUndefined();
    // A Design System cannot be deleted while a project uses it, as with the Database a project imports from.
    expect(importersOfProject(projects, brand.id)).toEqual([app]);
  });

  it("gives a project its own UI Components and those of its Design System, which its screens use as their own", () => {
    const brand = system();
    const app = { ...make("frontend", "App"), designSystemId: brand.id };
    const shared = components(brand).find((component) => component.widget === "button")!;
    const sharedStyled = { ...shared, classes: "bg-primary px-8", props: { ...shared.props, label: "Go" } };
    const projects = [{ ...brand, elements: brand.elements.map((element) => (element.id === shared.id ? sharedStyled : element)) }, app];
    const seen = withDesignSystem(app, projects);
    expect(components(seen)).toHaveLength(components(app).length + components(brand).length);
    // Nothing of the project itself changes.
    expect(app.elements.some((element) => element.id === shared.id)).toBe(false);

    const screen = buildElement("screen", "Page") as ScreenElement;
    const { owner, widget } = addComponentAt(screen, sharedStyled, null, 0);
    expect(classesOf(widget, seen, theme)).toBe("bg-primary px-8");
    expect(propsOf(widget, seen.elements).label).toBe("Go");
    // Without the Design System the component is gone.
    expect(classesOf(widget, app, theme)).not.toBe("bg-primary px-8");
    const issues = (project: Project, list: readonly Project[]) => validateProject({ ...project, elements: [...project.elements, owner] }, list).map((issue) => issue.message);
    expect(issues(app, projects).filter((message) => message.includes("gone"))).toEqual([]);
    expect(issues({ ...app, designSystemId: undefined }, [app]).some((message) => message.includes("gone"))).toBe(true);
  });

  it("sets its colors, fonts, corners and widths on a page, and nothing without tokens", () => {
    const tokens = tokensOf(system()) as DesignTokensElement;
    const variables = pageVariables({ ...tokens, colors: { ...tokens.colors, primary: "#0f766e" }, radius: "1rem" });
    expect(variables["--primary"]).toBe("#0f766e");
    expect(variables["--muted-foreground"]).toBe(tokens.colors["muted-foreground"]);
    expect(variables["--ds-radius"]).toBe("1rem");
    expect(variables["--ds-font-sans"]).toBe(tokens.fonts.sans);
    expect(variables["--ma-content-width"]).toBe("720px");
    expect(variables["--ma-wide-width"]).toBe("1200px");
    expect(pageVariables(undefined)).toEqual({});
    expect(tokensOf(undefined)).toBeUndefined();
  });

  it("is in the examples, with a teal of its own, and is not given a second set of components", () => {
    const example = seedProjects().find((project) => project.kind === "design")!;
    expect(example.name).toBe("Masih Awam UI");
    expect(tokensOf(example)?.colors.primary).toBe("#0f766e");
    expect(components(example)).toHaveLength(COMPONENT_BASES.length);
    expect(withDefaultUiComponents(example)).toBe(example);
  });
});
