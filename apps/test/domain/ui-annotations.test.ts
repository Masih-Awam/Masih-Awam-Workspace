import { describe, expect, it } from "vitest";
import {
  clampFloatingPosition,
  formatAnnotationsMarkdown,
  type UiAnnotation,
} from "@/domain/ui-annotations";

function sampleAnnotation(overrides: Partial<UiAnnotation> = {}): UiAnnotation {
  return {
    id: "ann-1",
    index: 1,
    screenId: "scr-1",
    screenName: "DashboardHR",
    screenRoute: "/dashboard",
    projectKind: "frontend",
    viewport: { width: 1440, height: 900 },
    scroll: { x: 0, y: 120 },
    dpr: 2,
    target: {
      tag: "button",
      classes: ["btn-primary", "px-4", "py-2"],
      selector: "header > div.actions > button.btn-primary",
      fullDomPath: "body > div.app > header > div.actions > button.btn-primary",
      outerHtmlSnippet: '<button class="btn-primary px-4 py-2">Tambah Karyawan</button>',
      text: "Tambah Karyawan",
      rect: { x: 1120, y: 24, width: 160, height: 40 },
      point: { xPct: 83.33, yPct: 4.89 },
      computedStyles: {
        display: "inline-flex",
        position: "relative",
        width: "160px",
        height: "40px",
        "font-size": "14px",
        color: "rgb(255, 255, 255)",
        "background-color": "rgb(37, 99, 235)",
      },
      a11y: {
        role: "button",
        accessibleName: "Tambah Karyawan",
        focusable: true,
      },
      nearby: {
        parent: "div.actions",
        prevSibling: "button.btn-secondary",
      },
      overflowing: true,
    },
    comment: "Tombol terpotong di viewport mobile, tambahkan padding.",
    createdAt: 1700000000000,
    ...overrides,
  };
}

describe("formatAnnotationsMarkdown", () => {
  it("formats a forensic Frontend annotation with DOM path, styles, a11y, nearby context, and bounding box", () => {
    const md = formatAnnotationsMarkdown({
      projectName: "ERP HR",
      projectKind: "frontend",
      annotations: [sampleAnnotation()],
    });

    expect(md).toContain("## UI Forensic Annotations — ERP HR (Frontend)");
    expect(md).toContain("### #1 · DashboardHR (`/dashboard`) — `<button>`");
    expect(md).toContain("- **Feedback:** Tombol terpotong di viewport mobile, tambahkan padding.");
    expect(md).toContain("- **Full DOM Path:** `body > div.app > header > div.actions > button.btn-primary`");
    expect(md).toContain("- **Selector:** `header > div.actions > button.btn-primary`");
    expect(md).toContain("- **Classes:** `btn-primary px-4 py-2`");
    expect(md).toContain('- **HTML Snippet:** `<button class="btn-primary px-4 py-2">Tambah Karyawan</button>`');
    expect(md).toContain('- **Text:** "Tambah Karyawan"');
    expect(md).toContain(
      "- **Bounding Box:** `x: 1120, y: 24, w: 160, h: 40` (click `83.33%, 4.89%` · viewport `1440x900` · scroll `0,120` · dpr `2` · OVERFLOW)",
    );
    expect(md).toContain("- **Computed Styles:** `display: inline-flex; position: relative; width: 160px; height: 40px; font-size: 14px; color: rgb(255, 255, 255); background-color: rgb(37, 99, 235)`");
    expect(md).toContain('- **Accessibility:** role=button · name="Tambah Karyawan" · focusable=true');
    expect(md).toContain("- **Nearby Context:** parent=`div.actions` · prev=`button.btn-secondary`");
  });

  it("formats multi-screen Frontend annotations with optional testId/widgetId and omits empty text", () => {
    const md = formatAnnotationsMarkdown({
      projectName: "Portal Karyawan",
      projectKind: "frontend",
      annotations: [
        sampleAnnotation({
          index: 1,
          projectKind: "frontend",
          screenName: "Login",
          screenRoute: "/login",
          scroll: undefined,
          dpr: undefined,
          target: {
            tag: "input",
            testId: "email-input",
            widgetId: "w-email",
            classes: [],
            selector: '[data-testid="email-input"]',
            text: "",
            rect: { x: 100, y: 200, width: 320, height: 40 },
            point: { xPct: 25, yPct: 30 },
          },
          comment: "Label kurang kontras.",
        }),
        sampleAnnotation({
          id: "ann-2",
          index: 2,
          projectKind: "frontend",
          screenName: "Cuti",
          screenRoute: "/cuti",
          comment: "Tambahkan filter status.",
        }),
      ],
    });

    expect(md).toContain("## UI Forensic Annotations — Portal Karyawan (Frontend)");
    expect(md).toContain('data-testid="email-input", data-widget-id="w-email"');
    expect(md).not.toContain('- **Text:** ""');
    expect(md).toContain("### #2 · Cuti (`/cuti`) — `<button>`");
    expect(md).toContain("- **Feedback:** Tambahkan filter status.");
  });
});

describe("clampFloatingPosition", () => {
  const box = { width: 480, height: 640 };
  const viewport = { width: 1280, height: 800 };

  it("keeps position unchanged when inside safe bounds", () => {
    expect(clampFloatingPosition({ x: 200, y: 100 }, box, viewport)).toEqual({ x: 200, y: 100 });
  });

  it("clamps negative coordinates to padding", () => {
    expect(clampFloatingPosition({ x: -50, y: -20 }, box, viewport)).toEqual({ x: 8, y: 8 });
  });

  it("clamps right and bottom overflow within viewport minus padding", () => {
    expect(clampFloatingPosition({ x: 1200, y: 700 }, box, viewport)).toEqual({
      x: 1280 - 480 - 8,
      y: 800 - 640 - 8,
    });
  });

  it("falls back to padding when viewport is smaller than the floating box", () => {
    expect(clampFloatingPosition({ x: 100, y: 100 }, box, { width: 360, height: 500 })).toEqual({
      x: 8,
      y: 8,
    });
  });
});
