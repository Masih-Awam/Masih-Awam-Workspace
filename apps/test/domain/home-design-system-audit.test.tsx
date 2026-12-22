// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";
import { buildDesignTokens, structuralCss } from "@/domain/design-system";
import { applyStylePreset, STYLE_OPTIONS, type StyleId } from "@/domain/theme-presets";
import { renderShadcnWidget } from "@/features/studio/editors/ui/shadcn/shadcn-renderer";

afterEach(() => {
  cleanup();
});

function renderHomeWidget(slug: string, props: Record<string, string>) {
  return render(
    <>
      {renderShadcnWidget({
        slug,
        props,
        className: "",
        domEditProps: {},
        mode: "preview",
        portalContainer: null,
        children: slug === "card" ? <span>Card content</span> : null,
        hasChildren: slug === "card",
      })}
    </>,
  );
}

describe("Home (Linear Landing) 1-by-1 6-style design system audit", () => {
  it("renders every Home widget family with the required data-slot and data-variant hooks", () => {
    renderHomeWidget("button", { label: "Product", variant: "ghost", size: "sm" });
    const ghostBtn = document.querySelector('[data-slot="button"]');
    expect(ghostBtn?.getAttribute("data-variant")).toBe("ghost");

    cleanup();
    renderHomeWidget("button", { label: "Start building", variant: "default", size: "lg" });
    expect(document.querySelector('[data-slot="button"]')?.getAttribute("data-variant")).toBe("default");

    cleanup();
    renderHomeWidget("badge", { text: "ENG • Cycle 48", variant: "outline" });
    expect(document.querySelector('[data-slot="badge"]')).toBeTruthy();

    cleanup();
    renderHomeWidget("card", {});
    expect(document.querySelector('[data-slot="card"]')).toBeTruthy();

    cleanup();
    renderHomeWidget("data-table", {});
    expect(document.querySelector('[data-slot="table-wrapper"]')).toBeTruthy();
    expect(document.querySelector('[data-slot="table"]')).toBeTruthy();
    expect(document.querySelector('[data-slot="input"]')).toBeTruthy();
    expect(document.querySelector('[data-slot="checkbox"]')).toBeTruthy();

    cleanup();
    renderHomeWidget("tabs", {
      items: JSON.stringify([
        { value: "planning", label: "Project Planning", content: "Specs" },
        { value: "triage", label: "Issue Triage", content: "Queue" },
      ]),
      value: "planning",
    });
    expect(document.querySelector('[data-slot="tabs-list"]')).toBeTruthy();
    expect(document.querySelector('[data-slot="tabs-trigger"]')).toBeTruthy();
    expect(document.querySelector('[data-slot="tabs-content"]')).toBeTruthy();

    cleanup();
    renderHomeWidget("input", { placeholder: "name@company.com" });
    expect(document.querySelector('[data-slot="input"]')).toBeTruthy();

    cleanup();
    renderHomeWidget("progress", { value: "68" });
    expect(document.querySelector('[data-slot="progress"]')).toBeTruthy();

    cleanup();
    renderHomeWidget("kbd", { text: "⌘" });
    expect(document.querySelector('[data-slot="kbd"]')).toBeTruthy();
  });

  const expectedByStyle: Record<StyleId, string[]> = {
    shadcn: [],
    fluent: [
      '[data-style="fluent"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"])',
      '[data-style="fluent"] [data-slot="tabs-trigger"][data-state="active"]',
      '[data-style="fluent"] [data-slot="tabs-trigger"][data-state="inactive"]:hover',
      '[data-style="fluent"] :is([data-slot="input"], [data-slot="select-trigger"]):focus-visible',
      '[data-style="fluent"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="empty"])',
      '[data-style="fluent"] [data-slot="table"] tbody tr:hover',
      '[data-style="fluent"] [data-slot="switch"][data-state="unchecked"]',
      '[data-style="fluent"] [data-slot="slider-thumb"]',
      '[data-style="fluent"] [data-slot="progress"]',
    ],
    material: [
      '[data-style="material"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"])',
      '[data-style="material"] :is([data-slot="input"], [data-slot="select-trigger"]):focus-visible',
      'border-width: 2px;',
      '[data-style="material"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="code-block"], [data-slot="empty"], [data-slot="item"], [data-slot="attachment"], [data-slot="bubble"], [data-slot="trace"])',
      'border-radius: 1.75rem;',
      '[data-style="material"] [data-slot="button"]:active',
      '[data-style="material"] [data-slot="tabs-trigger"][data-state="active"]',
      'border-radius: 0.125rem;',
      '[data-style="material"] [data-slot="slider-thumb"]',
      '[data-style="material"] [data-slot="progress"]',
    ],
    apple: [
      '[data-style="apple"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"])',
      '[data-style="apple"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="code-block"], [data-slot="empty"], [data-slot="item"], [data-slot="attachment"], [data-slot="bubble"], [data-slot="trace"], [data-slot="sidebar"], [data-slot="nav"], [data-slot="popover"], [data-slot="dialog"])',
      '[data-style="apple"] :is([data-slot="input"], [data-slot="select-trigger"], [data-slot="input-group"])',
      '[data-style="apple"] [data-slot="tabs-trigger"][data-state="active"]',
      '[data-style="apple"] [data-slot="badge"]',
      '[data-style="apple"] [data-slot="slider-thumb"]',
      '[data-style="apple"] [data-slot="progress"]',
    ],
    linear: [
      '[data-style="linear"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"])',
      '[data-style="linear"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="code-block"], [data-slot="empty"], [data-slot="item"], [data-slot="attachment"], [data-slot="bubble"], [data-slot="trace"], [data-slot="popover"], [data-slot="dialog"])',
      '[data-style="linear"] :is([data-slot="button"][data-variant="outline"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="input-group"]):hover',
      '[data-style="linear"] [data-slot="tabs-trigger"][data-state="active"]',
      '[data-style="linear"] :is([data-slot="badge"], [data-slot="checkbox"])',
      '[data-style="linear"] [data-slot="slider-thumb"]',
    ],
    brutalist: [
      '[data-style="brutalist"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"])',
      '[data-style="brutalist"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"]):hover',
      '[data-style="brutalist"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="code-block"], [data-slot="empty"])',
      '[data-style="brutalist"] [data-slot="tabs-trigger"][data-state="active"]',
      '[data-style="brutalist"] [data-slot="switch"]',
      '[data-style="brutalist"] [data-slot="slider-thumb"]',
    ],
    avalonia: [
      '[data-style="avalonia"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="code-block"], [data-slot="empty"], [data-slot="item"], [data-slot="attachment"], [data-slot="bubble"], [data-slot="trace"])',
      '[data-style="avalonia"] :is([data-slot="input"], [data-slot="select-trigger"]):focus-visible',
      '[data-style="avalonia"] [data-slot="tabs-trigger"][data-state="active"]',
      '[data-style="avalonia"] [data-slot="switch"][data-state="checked"]',
      '[data-style="avalonia"] [data-slot="slider-thumb"]',
    ],
  };

  it.each(STYLE_OPTIONS.map((opt) => [opt.id, opt.label] as const))(
    "verifies style %s (%s) structural tokens and Home component rules",
    (styleId) => {
      const tokens = applyStylePreset(buildDesignTokens("dt", "Tokens"), styleId);
      expect(tokens.stylePreset).toBe(styleId);

      const css = structuralCss(tokens);
      if (styleId === "shadcn") {
        expect(css).not.toContain('[data-style="shadcn"]');
        return;
      }

      for (const snippet of expectedByStyle[styleId]) {
        expect(css, `${styleId} missing rule: ${snippet}`).toContain(snippet);
      }
    },
  );
});
