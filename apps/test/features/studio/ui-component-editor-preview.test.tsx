// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { UiComponentElement } from "@/domain/model";
import type { Project } from "@/domain/project";

const { mockUpdateElement, mockOpenElement } = vi.hoisted(() => ({
  mockUpdateElement: vi.fn(),
  mockOpenElement: vi.fn(),
}));

vi.mock("@/shared/state/projects-store", () => ({
  useProjectsStore: (selector: (s: unknown) => unknown) =>
    selector({
      projects: [],
      updateElement: mockUpdateElement,
    }),
}));

vi.mock("@/features/studio/state/studio-store", () => ({
  useStudioStore: (selector: (s: unknown) => unknown) =>
    selector({
      viewport: "desktop",
      openElement: mockOpenElement,
    }),
}));

vi.mock("@/features/studio/editors/ui/use-widget-tailwind", () => ({
  useWidgetTailwind: () => {},
}));

import { UiComponentEditor } from "@/features/studio/editors/ui/UiComponentEditor";

describe("UiComponentEditor fluid preview", () => {
  beforeEach(() => {
    globalThis.ResizeObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
  });

  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("renders a fluid 100%-width preview stage without horizontal overflow", () => {
    const buttonComp: UiComponentElement = {
      id: "comp-btn",
      kind: "uiComponent",
      name: "Button",
      widget: "button",
      shadcn: "button",
      props: { label: '"Button"', variant: "default" },
      classes: "inline-flex h-9 items-center justify-center rounded-md bg-primary px-4 text-sm",
    };

    const project: Project = {
      id: "proj-1",
      name: "Demo",
      description: "",
      kind: "frontend",
      stackId: "react",
      colorId: "blue",
      updatedAt: 1,
      elements: [buttonComp],
    };

    render(<UiComponentEditor project={project} element={buttonComp} />);

    expect(screen.getByRole("tab", { name: "Preview" })).toBeTruthy();
    expect(screen.getByRole("tab", { name: "Code" })).toBeTruthy();

    const iframe = screen.getByTitle("Button canvas") as HTMLIFrameElement;
    expect(iframe.style.width).toBe("100%");
    expect(iframe.style.height).toBe("100%");
    expect(iframe.parentElement?.style.width).toBe("100%");
    expect(iframe.parentElement?.parentElement?.className).toContain("overflow-hidden");
    expect(iframe.parentElement?.parentElement?.className).not.toContain("overflow-auto");
  });
});
