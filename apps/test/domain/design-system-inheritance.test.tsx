// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";
import { buildDesignTokens, pageVariables } from "@/domain/design-system";
import { applyThemePreset, loadPresetFont } from "@/domain/theme-presets";
import { renderShadcnWidget } from "@/features/studio/editors/ui/shadcn/shadcn-renderer";

afterEach(() => cleanup());

describe("Design System inheritance across UI Components", () => {
  it("propagates Primary, Neutral, Font, and Radius into light & dark CSS variables", () => {
    const base = buildDesignTokens("tok-1", "Tokens");
    const tokens = applyThemePreset(base, {
      style: "shadcn",
      primary: "emerald",
      neutral: "slate",
      font: "inter",
      radius: "0.75rem",
    });

    const light = pageVariables(tokens, "light");
    expect(light["--primary"]).toBe("#059669");
    expect(light["--primary-foreground"]).toBe("#ffffff");
    expect(light["--background"]).toBe("#ffffff");
    expect(light["--muted"]).toBe("#f1f5f9");
    expect(light["--border"]).toBe("#e2e8f0");
    expect(light["--ds-radius"]).toBe("0.75rem");
    expect(light["--ds-font-sans"]).toContain("Inter");

    const dark = pageVariables(tokens, "dark");
    expect(dark["--primary"]).toBe("#34d399");
    expect(dark["--primary-foreground"]).toBe("#052e16");
    expect(dark["--background"]).toBe("#020617");
    expect(dark["--card"]).toBe("#0f172a");
    expect(dark["--muted"]).toBe("#1e293b");
  });

  it("loads curated Google Font stylesheet idempotently into target Document", () => {
    const doc = document.implementation.createHTMLDocument("preview");
    loadPresetFont("inter", doc);
    loadPresetFont("inter", doc);

    const links = doc.head.querySelectorAll('link[data-ma-font="inter"]');
    expect(links.length).toBe(1);
    expect(links[0]?.getAttribute("href")).toContain("Inter");
  });

  it("renders core UI components using semantic Design System token classes (no hardcoded status colors)", () => {
    const cases: Array<[string, Record<string, string>, string[]]> = [
      ["button", { variant: "default", label: "Save" }, ["bg-primary", "text-primary-foreground"]],
      ["badge", { variant: "success", text: "Active" }, ["bg-success/15", "text-success"]],
      ["alert", { variant: "warning", title: "Warn" }, ["border-warning/50", "text-warning"]],
      ["sonner", { variant: "error", title: "Failed" }, ["border-destructive/40", "text-destructive"]],
      ["card", { variant: "default" }, ["bg-card", "border-border"]],
      ["input", { placeholder: "Name" }, ["border-input", "bg-background", "text-foreground"]],
      ["tabs", { variant: "line" }, ["border-border", "text-muted-foreground"]],
      ["sidebar", { variant: "inset" }, ["bg-muted/40", "border-border"]],
      ["item", { variant: "muted" }, ["bg-muted/50", "text-card-foreground"]],
      ["empty", { variant: "default", title: "Empty" }, ["bg-card", "border-border"]],
    ];

    for (const [slug, props, expectedClasses] of cases) {
      cleanup();
      const { container } = render(
        <>
          {renderShadcnWidget({
            slug,
            props,
            className: "",
            domEditProps: {},
            mode: "preview",
            portalContainer: null,
            children: null,
            hasChildren: false,
          })}
        </>,
      );
      const html = container.innerHTML;
      for (const cls of expectedClasses) {
        expect(html, `${slug} should include semantic class ${cls}`).toContain(cls);
      }
    }

    // Avatar status dot must use bg-success / bg-muted-foreground instead of hardcoded bg-emerald-500 / bg-zinc-400
    cleanup();
    const { container: onlineAvatar } = render(
      <>
        {renderShadcnWidget({
          slug: "avatar",
          props: { status: "online", fallback: "FM" },
          className: "",
          domEditProps: {},
          mode: "preview",
          portalContainer: null,
          children: null,
          hasChildren: false,
        })}
      </>,
    );
    expect(onlineAvatar.innerHTML).toContain("bg-success");
    expect(onlineAvatar.innerHTML).not.toContain("bg-emerald-500");

    cleanup();
    const { container: offlineAvatar } = render(
      <>
        {renderShadcnWidget({
          slug: "avatar",
          props: { status: "offline", fallback: "FM" },
          className: "",
          domEditProps: {},
          mode: "preview",
          portalContainer: null,
          children: null,
          hasChildren: false,
        })}
      </>,
    );
    expect(offlineAvatar.innerHTML).toContain("bg-muted-foreground");
    expect(offlineAvatar.innerHTML).not.toContain("bg-zinc-400");
  });
});
