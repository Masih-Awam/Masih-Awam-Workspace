// @vitest-environment jsdom
import { describe, expect, it, vi } from "vitest";
import {
  clampFloatingPosition,
  extractA11y,
  extractComputedStyles,
  extractElementTarget,
  extractNearbyContext,
  formatAnnotationsMarkdown,
  type UiAnnotation,
} from "@/domain/ui-annotations";

describe("ui-annotations extra coverage", () => {
  it("extractComputedStyles, extractA11y, extractNearbyContext, and extractElementTarget inspect DOM elements", () => {
    document.body.innerHTML = `
      <div id="wrap" class="flex __mawam-ignore">
        <span class="prev-cls">Prev</span>
        <button id="save-btn" data-testid="save" data-widget-id="w1" class="btn primary __mawam-hl" aria-label="Save Item" aria-expanded="true" disabled>Save</button>
        <p id="next-p">Next</p>
      </div>
    `;
    const btn = document.getElementById("save-btn")!;
    vi.spyOn(window, "getComputedStyle").mockReturnValue({
      getPropertyValue: (prop: string) =>
        prop === "display" ? "inline-flex" : prop === "margin" ? "0px" : "",
    } as unknown as CSSStyleDeclaration);

    expect(extractComputedStyles(btn)).toEqual({ display: "inline-flex" });
    expect(extractA11y(btn)).toEqual({
      accessibleName: "Save Item",
      ariaAttributes: { "aria-expanded": "true" },
      focusable: true,
      disabled: true,
    });
    expect(extractNearbyContext(btn)).toEqual({
      parent: "div#wrap",
      prevSibling: "span.prev-cls",
      nextSibling: "p#next-p",
    });

    btn.getBoundingClientRect = () => ({ left: -5, top: 10, right: 500, bottom: 50, width: 505, height: 40 } as DOMRect);
    const target = extractElementTarget(btn, 50, 20, 400, 800);
    expect(target).toMatchObject({
      tag: "button",
      id: "save-btn",
      testId: "save",
      widgetId: "w1",
      overflowing: true,
    });

    // Plain orphan div with no a11y/nearby & 0 viewport
    const orphan = document.createElement("div");
    expect(extractA11y(orphan)).toBeUndefined();
    expect(extractNearbyContext(orphan)).toBeUndefined();
    const orphanTarget = extractElementTarget(orphan, Number.NaN, 10, 0, 0);
    expect(orphanTarget.point).toEqual({ xPct: 0, yPct: 100 });

    vi.restoreAllMocks();
  });

  it("formatAnnotationsMarkdown and clampFloatingPosition format full markdown and clamp coordinates", () => {
    const ann: UiAnnotation = {
      id: "a1",
      index: 1,
      screenId: "s1",
      screenName: "Home",
      screenRoute: "/",
      projectKind: "frontend",
      viewport: { width: 1280, height: 720 },
      scroll: { x: 0, y: 120 },
      dpr: 2,
      comment: "Fix alignment",
      createdAt: 1,
      target: {
        tag: "button",
        testId: "save",
        widgetId: "w1",
        classes: ["btn"],
        selector: "#save-btn",
        fullDomPath: "body > div > button#save-btn",
        outerHtmlSnippet: "<button>Save</button>",
        text: "Save",
        rect: { x: 10, y: 20, width: 80, height: 32 },
        point: { xPct: 5, yPct: 10 },
        computedStyles: { display: "flex" },
        a11y: { role: "button", accessibleName: "Save", focusable: true, disabled: true, ariaAttributes: { "aria-pressed": "false" } },
        nearby: { parent: "div#wrap", prevSibling: "span", nextSibling: "p" },
        overflowing: true,
      },
    };
    const md = formatAnnotationsMarkdown({ projectName: "Portal", projectKind: "frontend", annotations: [ann] });
    expect(md).toContain("## UI Forensic Annotations — Portal (Frontend)");
    expect(md).toContain("OVERFLOW");
    expect(md).toContain("Computed Styles:");
    expect(md).toContain("Accessibility:");
    expect(md).toContain("Nearby Context:");

    expect(clampFloatingPosition({ x: -10, y: 900 }, { width: 200, height: 100 }, { width: 500, height: 400 })).toEqual({
      x: 8,
      y: 292,
    });
  });
});
