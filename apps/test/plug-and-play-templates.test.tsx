// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { LAYOUT_PATTERNS, addPatternAt } from "@/domain/shadcn-patterns";
import { scaffoldTemplateActions } from "@/domain/template-actions";
import { scaffoldWidgetLogic } from "@/domain/widget-actions-scaffold";
import { addWidget } from "@/domain/widgets";
import { validateProject } from "@/domain/validate";
import type { ScreenElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { StudioDialogNode } from "@/features/studio/editors/ui/shadcn/dialog-node";
import { dispatchDialogToggle } from "@/features/studio/editors/ui/shadcn/dialog-events";
import { StudioBrandView } from "@/features/studio/editors/ui/shadcn/shell-blocks";
import { StudioPageHeaderView } from "@/features/studio/editors/ui/shadcn/page-header-variant";
import { StudioTopBarView } from "@/features/studio/editors/ui/shadcn/topbar-variant";
import type { Scope } from "@/domain/expression";

const baseScreen = (): ScreenElement => ({
  id: "scr-home",
  kind: "screen",
  name: "Dashboard",
  route: "/dashboard",
  access: "anyone",
  inputs: [],
  outputs: [],
  locals: [],
  handlers: {},
  widgets: [],
});

const screens = [
  { id: "scr-home", name: "Dashboard" },
  { id: "scr-analytics", name: "Analytics" },
  { id: "scr-customers", name: "Customers" },
  { id: "scr-settings", name: "Settings" },
  { id: "scr-account", name: "Account" },
  { id: "scr-login", name: "Login" },
  { id: "scr-signup", name: "Sign Up" },
];

function findByName(widgets: readonly Widget[], name: string): Widget | undefined {
  for (const w of widgets) {
    if (w.name === name || w.name.startsWith(name)) return w;
    const nested = findByName(w.children, name);
    if (nested) return nested;
  }
  return undefined;
}

describe("Plug-and-play built-in templates", () => {
  afterEach(cleanup);

  it("auto-wires DashboardPage sidebar items, user profile screens, and clean TopBar", () => {
    const res = addPatternAt(baseScreen(), "dashboard-page", null, 0, screens);
    expect(res.widget).toBeTruthy();
    const w = res.widget!;
    expect(findByName([w], "NavOverview")?.props.screenId).toBe("scr-home");
    expect(findByName([w], "NavAnalytics")?.props.screenId).toBe("scr-analytics");
    expect(findByName([w], "NavCustomers")?.props.screenId).toBe("scr-customers");
    expect(findByName([w], "NavSettings")?.props.screenId).toBe("scr-settings");
    expect(findByName([w], "UserProfile")?.props.accountScreenId).toBe("scr-account");
    expect(findByName([w], "UserProfile")?.props.settingsScreenId).toBe("scr-settings");
    expect(findByName([w], "UserProfile")?.props.screenId).toBe("scr-login");
    expect(findByName([w], "SidebarToggleBtn")?.props.sidebarToggle).toBe("true");
    expect(findByName([w], "ThemeToggleBtn")?.props.themeToggle).toBe("true");
    expect(findByName([w], "NewItemBtn")).toBeUndefined();
    expect(findByName([w], "NewItemModal")).toBeUndefined();
    expect(LAYOUT_PATTERNS.some((p) => p.id === "topbar")).toBe(true);
    // Overview content hierarchy inside MainContent: PageHeader -> StatCardsRow -> OverviewSplit (DataTableCard + ActivityFeed)
    const main = findByName([w], "MainContent");
    expect(main?.children.map((c) => c.name)).toEqual(["PageHeader1", "StatCardsRow1", "OverviewSplit1"]);
    expect(findByName([w], "PageHeader")?.props.shellRole).toBe("page-header");
    expect(findByName([w], "DataTableCard")).toBeTruthy();
    expect(findByName([w], "ActivityFeed")).toBeTruthy();
  });

  it("wires Marketing templates with #section anchors, screen links, and Demo modal", () => {
    const hdr = addPatternAt(baseScreen(), "site-header", null, 0, screens).widget!;
    expect(findByName([hdr], "NavFeaturesLink")?.props.href).toBe("#features");
    expect(findByName([hdr], "NavPricingLink")?.props.href).toBe("#pricing");
    expect(findByName([hdr], "SignInBtn")?.props.screenId).toBe("scr-login");
    expect(findByName([hdr], "GetStartedBtn")?.props.screenId).toBe("scr-signup");

    const features = addPatternAt(baseScreen(), "feature-grid", null, 0, screens).widget!;
    expect(features.props.domId).toBe("features");

    const pricing = addPatternAt(baseScreen(), "pricing-section", null, 0, screens).widget!;
    expect(pricing.props.domId).toBe("pricing");
    expect(findByName([pricing], "ProPlanBtn")?.props.href).toBe("#cta");

    const cta = addPatternAt(baseScreen(), "cta-banner", null, 0, screens).widget!;
    expect(cta.props.domId).toBe("cta");
    expect(findByName([cta], "CtaSecondaryBtn")?.props.openDialogId).toBe("book-demo-modal");
    expect(findByName([cta], "BookDemoModal")?.type).toBe("dialog");
  });

  it("wires DataTableCard, LoginScreen, and EmptyState with modals and feedback", () => {
    const table = addPatternAt(baseScreen(), "data-table-card", null, 0, screens).widget!;
    expect(findByName([table], "AddRecordBtn")?.props.openDialogId).toBe("add-record-modal");
    expect(findByName([table], "AddRecordModal")?.type).toBe("dialog");

    const login = addPatternAt(baseScreen(), "login-screen", null, 0, screens).widget!;
    expect(findByName([login], "SignInBtn")?.props.screenId).toBe("scr-home");
    expect(findByName([login], "ForgotPasswordLink")?.props.href).toBe("#");
    expect(findByName([login], "ForgotPasswordModal")).toBeUndefined();
  });

  it("opens and closes StudioDialogNode via dispatchDialogToggle and Escape", () => {
    render(
      <StudioDialogNode
        mode="preview"
        domId="new-item-modal"
        title="Create New Item"
        openExpr="False"
        scope={new Map()}
        className=""
        fullCls=""
        domEditProps={{}}
        onRunAction={vi.fn()}
      >
        <p>Modal content</p>
      </StudioDialogNode>,
    );

    expect(screen.queryByRole("dialog")).toBeNull();

    act(() => {
      dispatchDialogToggle(document, "new-item-modal", true);
    });
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(screen.getByText("Create New Item")).toBeTruthy();

    fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();

    // Cross-iframe document dispatch also opens & closes StudioDialogNode
    const iframe = document.createElement("iframe");
    document.body.appendChild(iframe);
    act(() => {
      dispatchDialogToggle(iframe.contentDocument!, "new-item-modal", true);
    });
    expect(screen.getByRole("dialog")).toBeTruthy();
    act(() => {
      dispatchDialogToggle(iframe.contentDocument!, "new-item-modal", false);
    });
    expect(screen.queryByRole("dialog")).toBeNull();
    iframe.remove();
  });

  it("scaffolds real Client Actions with 0 validation errors and no duplicates on DashboardPage", () => {
    const scr = baseScreen();
    const res = addPatternAt(scr, "dashboard-page", null, 0, [{ id: scr.id, name: scr.name }]);
    const project = {
      id: "proj-1",
      name: "Test",
      kind: "frontend",
      elements: [scr],
      folders: [],
    } as unknown as Project;

    const first = scaffoldTemplateActions(project, scr, "dashboard-page", res.widget!);
    expect(first.actions.map((a) => a.name)).toEqual([
      "OnNavigateOverview",
      "OnNavigateAnalytics",
      "OnNavigateCustomers",
      "OnNavigateSettings",
      "OnLogout",
      "OnExportData",
      "OnCreateRecord",
      "OnFilterRecords",
      "OnAddRecord",
      "OnPaginateRecords",
    ]);
    expect(findByName([first.widget], "NavOverview")?.props.onClick).toBe(first.actions[0]!.id);

    const updatedProject: Project = {
      ...project,
      elements: [
        { ...scr, locals: [...scr.locals, ...first.locals], widgets: [first.widget] },
        ...first.structures,
        ...first.actions,
      ],
    };
    const second = scaffoldTemplateActions(updatedProject, scr, "dashboard-page", res.widget!);
    expect(second.actions).toHaveLength(0);

    const issues = validateProject(updatedProject, [updatedProject]).filter((i) => i.severity === "error");
    expect(issues).toEqual([]);
  });

  it("scaffolds built-in logic for individual interactive widgets & consolidates Form Structure without static bloat", () => {
    let scr = baseScreen();
    const projectBase = { id: "proj-1", name: "Test", kind: "frontend", elements: [scr], folders: [] } as unknown as Project;

    // 1. Static Text -> 0 actions, 0 structures
    const textAdded = addWidget(scr, "text", null);
    const textRes = scaffoldWidgetLogic(projectBase, textAdded.owner, textAdded.widget);
    expect(textRes.actions).toHaveLength(0);
    expect(textRes.structures).toHaveLength(0);

    // 2. Button -> OnButton1Click
    const btnAdded = addWidget(scr, "button", null);
    const btnRes = scaffoldWidgetLogic(projectBase, btnAdded.owner, btnAdded.widget);
    expect(btnRes.actions.map((a) => a.name)).toEqual(["OnButton1Click"]);
    expect(btnRes.widget.props.onClick).toBe(btnRes.actions[0]!.id);

    // 3. Two Inputs -> consolidated into 1 DashboardForm Structure
    const in1Added = addWidget(btnAdded.owner, "input", null);
    const in1Res = scaffoldWidgetLogic(projectBase, in1Added.owner, in1Added.widget);
    expect(in1Res.structures).toHaveLength(1);
    expect(in1Res.structures[0]!.name).toBe("DashboardForm");
    expect(in1Res.widget.props.variable).toBe("DashboardForm.Input1");

    const projectAfterIn1 = {
      ...projectBase,
      elements: [{ ...in1Added.owner, locals: [...in1Added.owner.locals, ...in1Res.locals] }, ...in1Res.structures, ...btnRes.actions],
    } as unknown as Project;
    const in2Added = addWidget(projectAfterIn1.elements[0] as ScreenElement, "input", null);
    const in2Res = scaffoldWidgetLogic(projectAfterIn1, in2Added.owner, in2Added.widget);
    expect(in2Res.structures).toHaveLength(0);
    expect(in2Res.updatedStructure?.attributes.map((a) => a.name)).toEqual(["Input1", "Input2"]);
    expect(in2Res.widget.props.variable).toBe("DashboardForm.Input2");

    // 4. Switch UI component -> DashboardForm.Switch1 + OnSwitch1Change
    const swAdded = addWidget(in2Added.owner, "container", null);
    const swNamed = { ...swAdded.widget, name: "Switch1" };
    const swRes = scaffoldWidgetLogic(
      { ...projectAfterIn1, elements: [in2Added.owner, in2Res.updatedStructure!, ...btnRes.actions] } as unknown as Project,
      in2Added.owner,
      swNamed,
      "switch",
    );
    expect(swRes.actions.map((a) => a.name)).toEqual(["OnSwitch1Change"]);
    expect(swRes.widget.props.onChange).toBe(swRes.actions[0]!.id);
    expect(swRes.widget.props.variable).toBe("DashboardForm.Switch1");
  });

  it("validates EVERY built-in block template with 0 TrueChange errors after scaffolding", () => {
    const blockTemplates = LAYOUT_PATTERNS.filter((p) => p.group === "blocks");
    for (const tpl of blockTemplates) {
      const scr = baseScreen();
      const res = addPatternAt(scr, tpl.id, null, 0, [{ id: scr.id, name: scr.name }]);
      expect(res.widget, `${tpl.id} should build a widget`).toBeTruthy();
      const projectBase = {
        id: `proj-${tpl.id}`,
        name: "Test",
        kind: "frontend",
        elements: [scr],
        folders: [],
      } as unknown as Project;
      const scaffolded = scaffoldTemplateActions(projectBase, scr, tpl.id, res.widget!);
      const updatedProject: Project = {
        ...projectBase,
        elements: [
          { ...scr, locals: [...scr.locals, ...scaffolded.locals], widgets: [scaffolded.widget] },
          ...scaffolded.structures,
          ...scaffolded.actions,
        ],
      };
      const errors = validateProject(updatedProject, [updatedProject]).filter((i) => i.severity === "error");
      expect(errors, `${tpl.id} should have 0 validation errors`).toEqual([]);
    }
  });

  it("renders default Masih Awam SVG logo adapting to design system, preserves custom logo colors by default, and supports monochrome tint", () => {
    const projectBase = {
      id: "proj-brand",
      name: "BrandTest",
      kind: "frontend",
      elements: [],
      folders: [],
    } as unknown as Project;

    const emptyScope: Scope = new Map();

    // 1. Default Masih Awam SVG mark (no MA initials)
    const { container, rerender } = render(
      <StudioBrandView
        props={{ title: "Masih Awam", subtitle: "Workspace" }}
        className="flex items-center gap-2"
        domEditProps={{}}
        project={projectBase}
        scope={emptyScope}
        extraChildren={null}
      />,
    );
    const defaultLogo = container.querySelector('[data-brand-logo="default"]');
    expect(defaultLogo).toBeTruthy();
    const defaultText = defaultLogo?.querySelector("svg text");
    expect(defaultText?.textContent).toBe("0...n");
    const defaultTile = defaultLogo?.querySelector("svg rect");
    expect(defaultTile?.getAttribute("x")).toBe("1");
    expect(defaultTile?.getAttribute("y")).toBe("1");
    expect(defaultTile?.getAttribute("width")).toBe("30");
    expect(defaultTile?.getAttribute("height")).toBe("30");
    expect(defaultTile?.getAttribute("rx")).toBe("8");
    expect(defaultTile?.getAttribute("fill")).toBe("var(--brand-mark, var(--primary))");
    expect(defaultTile?.getAttribute("fill-opacity")).toBe("0.06");
    expect(defaultTile?.getAttribute("stroke-opacity")).toBe("0.45");
    expect(defaultTile?.getAttribute("stroke-width")).toBe("1.5");
    expect(defaultLogo?.querySelector("svg path")).toBeNull();
    expect(defaultText?.getAttribute("x")).toBe("16");
    expect(defaultText?.getAttribute("y")).toBe("16.5");
    expect(defaultText?.getAttribute("font-size")).toBe("8.8");
    expect(defaultText?.getAttribute("font-weight")).toBe("700");
    expect(defaultText?.getAttribute("letter-spacing")).toBe("-0.03em");
    expect(defaultText?.getAttribute("fill")).toBe("var(--brand-mark, var(--primary))");
    expect(container.textContent).not.toContain("MA");

    // 2. Custom colored logo (e.g., teal Sensio) keeps original colors by default
    rerender(
      <StudioBrandView
        props={{ title: "Sensio", src: '"https://example.com/sensio-teal.png"' }}
        className="flex items-center gap-2"
        domEditProps={{}}
        project={projectBase}
        scope={emptyScope}
        extraChildren={null}
      />,
    );
    const customImg = container.querySelector('img[data-brand-logo="custom"]') as HTMLImageElement | null;
    expect(customImg).toBeTruthy();
    expect(customImg?.getAttribute("src")).toBe("https://example.com/sensio-teal.png");

    // 3. Monochrome B&W custom logo with logoTint="primary" and "foreground" adapts via mask-image
    rerender(
      <StudioBrandView
        props={{ title: "MonoCorp", src: '"https://example.com/mono.svg"', logoTint: "primary" }}
        className="flex items-center gap-2"
        domEditProps={{}}
        project={projectBase}
        scope={emptyScope}
        extraChildren={null}
      />,
    );
    const tintedLogo = container.querySelector('[data-brand-logo="tinted"]');
    expect(tintedLogo).toBeTruthy();
    const tintedStyle = tintedLogo?.getAttribute("style") ?? "";
    expect(tintedStyle).toContain("var(--brand-mark, var(--primary))");
    expect(tintedStyle).toContain("mask-image");
    expect(tintedStyle).toContain("https://example.com/mono.svg");

    rerender(
      <StudioBrandView
        props={{ title: "MonoCorp", src: '"https://example.com/mono.svg"', logoTint: "foreground" }}
        className="flex items-center gap-2"
        domEditProps={{}}
        project={projectBase}
        scope={emptyScope}
        extraChildren={null}
      />,
    );
    const fgTinted = container.querySelector('[data-brand-logo="tinted"]');
    expect(fgTinted?.getAttribute("style") ?? "").toContain("var(--brand-fg, var(--foreground))");
  });

  it("provides 5 distinct Page Header styles with default props and interactive tabs", () => {
    const scr = baseScreen();
    const res = addPatternAt(scr, "page-header", null, 0, [{ id: scr.id, name: scr.name }]);
    expect(res.widget?.props.shellRole).toBe("page-header");
    expect(res.widget?.props.headerStyle).toBe("classic");
    expect(res.widget?.props.breadcrumb).toBe("Workspace / Projects");
    expect(res.widget?.props.statusBadge).toBe("12 Active");
    expect(res.widget?.props.tabs).toBe("Overview, Active, Archived, Settings");
    expect(res.widget?.props.src).toContain("https://images.unsplash.com/");

    // Render Style 2: breadcrumb-badge (ensure stretch CSS rule is emitted so meta row spans full width)
    const { container, rerender } = render(
      <StudioPageHeaderView
        className="flex w-full items-center"
        domEditProps={{}}
        headerStyle="breadcrumb-badge"
        breadcrumb="Inventory / Cooking Oil"
        statusBadge="Live Sync"
      >
        <div>Header Content</div>
      </StudioPageHeaderView>,
    );
    const styleTag = container.querySelector('style[data-ma-page-header-css="1"]');
    expect(styleTag?.textContent).toContain("align-items: stretch !important");
    expect(styleTag?.textContent).toContain("align-items: flex-end");
    expect(container.querySelector('[data-ph-breadcrumb]')?.textContent).toContain("Inventory");
    expect(container.querySelector('[data-ph-status]')?.textContent).toContain("Live Sync");

    // Render Style 3: tabbed + click tab
    rerender(
      <StudioPageHeaderView
        className="flex w-full"
        domEditProps={{}}
        headerStyle="tabbed"
        tabs="Overview, Active, Archived"
        isEdit={false}
      >
        <div>Header Content</div>
      </StudioPageHeaderView>,
    );
    const tabs = container.querySelectorAll('[data-ph-tab]');
    expect(tabs).toHaveLength(3);
    expect(tabs[0]?.getAttribute("data-active")).toBe("1");
    fireEvent.click(tabs[1]!);
    expect(tabs[1]?.getAttribute("data-active")).toBe("1");

    // Render Style 4: banner-card
    rerender(
      <StudioPageHeaderView
        className="flex w-full"
        domEditProps={{}}
        headerStyle="banner-card"
        breadcrumb="Workspace / Operations"
        statusBadge="Synced"
      >
        <div>Header Content</div>
      </StudioPageHeaderView>,
    );
    expect(container.querySelector('[data-ph-icon-badge]')).toBeTruthy();

    // Render Style 5: cover-banner
    rerender(
      <StudioPageHeaderView
        className="flex w-full"
        domEditProps={{}}
        headerStyle="cover-banner"
        imageUrl="https://example.com/banner.jpg"
        alt="Banner"
      >
        <div>Header Content</div>
      </StudioPageHeaderView>,
    );
    const coverImg = container.querySelector('img[data-ph-cover-img]') as HTMLImageElement | null;
    expect(coverImg?.getAttribute("src")).toBe("https://example.com/banner.jpg");
    expect(container.querySelector('[data-ph-overlap-badge]')).toBeTruthy();
  });

  it("provides 4 distinct TopBar styles inside DashboardPage with interactive bell popover", () => {
    const scr = baseScreen();
    const res = addPatternAt(scr, "dashboard-page", null, 0, [{ id: scr.id, name: scr.name }]);
    const findByRole = (w: Widget, role: string): Widget | undefined => {
      if (w.props.shellRole === role) return w;
      for (const c of w.children) {
        const hit = findByRole(c, role);
        if (hit) return hit;
      }
      return undefined;
    };
    const topbar = findByRole(res.widget!, "topbar");
    expect(topbar?.props.topbarStyle).toBe("classic");
    expect(topbar?.props.searchPlaceholder).toBe("Search anything...");
    expect(topbar?.props.envBadge).toBe("Production");

    // Style 2: command-search + bell popover
    const { container, rerender } = render(
      <StudioTopBarView
        className="flex h-14 items-center justify-between px-4"
        domEditProps={{}}
        topbarStyle="command-search"
        searchPlaceholder="Jump to stock..."
        isEdit={false}
      >
        <div>Left</div>
        <div>Actions</div>
      </StudioTopBarView>,
    );
    expect(container.querySelector('[data-topbar-center]')?.textContent).toContain("Jump to stock...");
    expect(container.querySelector('[data-topbar-kbd]')?.textContent).toBe("⌘K");
    const bell = container.querySelector('[data-topbar-bell]') as HTMLButtonElement;
    expect(bell).toBeTruthy();
    fireEvent.click(bell);
    expect(container.querySelector('[data-topbar-popover]')?.textContent).toContain("Notifications");

    // Style 3: breadcrumb-env
    rerender(
      <StudioTopBarView
        className="flex h-14 items-center justify-between px-4"
        domEditProps={{}}
        topbarStyle="breadcrumb-env"
        envBadge="Staging"
      >
        <div>Left</div>
        <div>Actions</div>
      </StudioTopBarView>,
    );
    expect(container.querySelector('[data-topbar-env]')?.textContent).toContain("Staging");
  });
});
