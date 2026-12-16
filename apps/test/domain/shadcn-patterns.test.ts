import { describe, expect, it } from "vitest";
import type { ScreenElement } from "@/domain/model";
import { addPatternAt, LAYOUT_PATTERNS } from "@/domain/shadcn-patterns";
import { walkWidgets } from "@/domain/widgets";

function emptyScreen(): ScreenElement {
  return {
    id: "scr-1",
    kind: "screen",
    name: "Login",
    route: "/login",
    access: "anyone",
    inputs: [],
    outputs: [],
    locals: [],
    handlers: {},
    widgets: [],
  };
}

describe("LAYOUT_PATTERNS component blocks", () => {
  it("gives Page Header default horizontal and vertical padding", () => {
    const spec = LAYOUT_PATTERNS.find((p) => p.id === "page-header");
    expect(spec).toBeDefined();
    const root = spec!.build([]);
    expect(root.classes).toContain("px-6");
    expect(root.classes).toContain("py-4");
  });

  it("builds Login Screen under Component Blocks with expected widgets and unique names on repeat insert", () => {
    const spec = LAYOUT_PATTERNS.find((p) => p.id === "login-screen");
    expect(spec).toBeDefined();
    expect(spec!.group).toBe("blocks");

    const first = addPatternAt(emptyScreen(), "login-screen", null, 0);
    expect(first.widget).toBeDefined();
    expect(first.widget!.classes).toContain("min-h-screen");

    const nodes = walkWidgets(first.owner.widgets).map((entry) => entry.widget);
    const byName = new Map(nodes.map((w) => [w.name, w]));

    expect(byName.get("LoginBrand1")?.props.shellRole).toBe("brand");
    expect(byName.get("EmailInput1")?.props.inputType).toBe("email");
    expect(byName.get("PasswordInput1")?.props.inputType).toBe("password");
    expect(byName.get("SignInBtn1")?.type).toBe("button");
    expect(byName.get("SsoBtn1")?.type).toBe("button");
    expect(byName.get("ForgotPasswordLink1")?.type).toBe("link");
    expect(byName.get("SignUpLink1")?.type).toBe("link");

    const second = addPatternAt(first.owner, "login-screen", null, 1);
    expect(second.widget).toBeDefined();
    const allNames = walkWidgets(second.owner.widgets).map((entry) => entry.widget.name);
    expect(new Set(allNames).size).toBe(allNames.length);
  });

  it("registers all Dashboard and Marketing blocks with unique IDs and unique names on double insert", () => {
    const ids = LAYOUT_PATTERNS.map((p) => p.id);
    expect(new Set(ids).size).toBe(ids.length);

    const expectedBlocks = [
      "signup-screen",
      "data-table-card",
      "activity-feed",
      "settings-card",
      "empty-state",
      "site-header",
      "hero-section",
      "feature-grid",
      "pricing-section",
      "cta-banner",
      "site-footer",
    ];
    for (const id of expectedBlocks) {
      const spec = LAYOUT_PATTERNS.find((p) => p.id === id);
      expect(spec, `missing block ${id}`).toBeDefined();
      expect(spec!.group).toBe("blocks");

      const first = addPatternAt(emptyScreen(), id, null, 0);
      expect(first.widget).toBeDefined();
      const second = addPatternAt(first.owner, id, null, 1);
      expect(second.widget).toBeDefined();

      const names = walkWidgets(second.owner.widgets).map((entry) => entry.widget.name);
      expect(new Set(names).size).toBe(names.length);
    }
  });

  it("includes editable brand nodes on brand-enabled blocks", () => {
    for (const id of ["site-header", "site-footer", "signup-screen"]) {
      const spec = LAYOUT_PATTERNS.find((p) => p.id === id)!;
      const root = spec.build([]);
      const nodes = walkWidgets([root]).map((entry) => entry.widget);
      expect(nodes.some((w) => w.props.shellRole === "brand"), `missing brand node in ${id}`).toBe(true);
    }
  });

  it("includes interactive password strength & confirm match group on Sign Up Screen", () => {
    const spec = LAYOUT_PATTERNS.find((p) => p.id === "signup-screen")!;
    const root = spec.build([]);
    const nodes = walkWidgets([root]).map((entry) => entry.widget);
    const pwdGroup = nodes.find((w) => w.name === "SignupPasswordGroup1");
    expect(pwdGroup).toBeDefined();
    expect(pwdGroup?.props.shellRole).toBe("password-group");
    expect(pwdGroup?.props.confirmLabel).toBe('"Confirm Password"');
    expect(pwdGroup?.props.minLength).toBe("8");
  });

  it("builds Hero Section with selectable heroStyle property", () => {
    const spec = LAYOUT_PATTERNS.find((p) => p.id === "hero-section")!;
    const root = spec.build([]);
    expect(root.props.shellRole).toBe("hero");
    expect(root.props.heroStyle).toBe("style-1");
    expect(root.props.title).toBeTruthy();
    expect(root.props.primaryLabel).toBeTruthy();
    expect(root.props.secondaryLabel).toBeTruthy();
    expect(root.props.alt).toBeTruthy();
  });
});
