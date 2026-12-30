// @vitest-environment jsdom
import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import type { UiComponentElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { UiComponentEditor } from "@/features/studio/editors/ui/UiComponentEditor";

vi.mock("@/shared/state/projects-store", () => ({
  useProjectsStore: (selector: (s: { updateElement: () => void }) => unknown) =>
    selector({ updateElement: vi.fn() }),
}));

vi.mock("@/features/studio/editors/ui/use-widget-tailwind", () => ({
  useWidgetTailwind: vi.fn(),
}));

vi.mock("@/features/studio/editors/ui/WidgetPreview", () => ({
  WidgetPreview: ({ owner, colorMode }: { owner: { widgets: Array<{ props: Record<string, string> }> }; colorMode?: string }) => (
    <div data-testid="mock-widget-preview" data-color-mode={colorMode} data-props={JSON.stringify(owner.widgets[0]?.props ?? {})} />
  ),
}));

const BASE_PROJECT: Project = {
  id: "proj-1",
  name: "Test Project",
  description: "",
  colorId: "amber",
  kind: "frontend",
  stackId: "react",
  updatedAt: 1700000000000,
  elements: [],
};

const BUTTON_COMPONENT: UiComponentElement = {
  id: "comp-btn",
  kind: "uiComponent",
  name: "Button",
  widget: "button",
  shadcn: "button",
  props: { label: "Button", variant: "default", size: "default" },
  classes: "inline-flex h-9 items-center justify-center rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground",
};

describe("UiComponentEditor preview state switcher", () => {
  it("renders interactive variant/size/state controls and updates preview without mutating element.props", () => {
    render(<UiComponentEditor project={BASE_PROJECT} element={BUTTON_COMPONENT} />);

    const switcher = screen.getByTestId("preview-state-switcher");
    expect(switcher).toBeTruthy();

    const variantSelect = screen.getByLabelText("Preview Variant") as HTMLSelectElement;
    const disabledSelect = screen.getByLabelText("Preview Disabled") as HTMLSelectElement;
    const loadingSelect = screen.getByLabelText("Preview Loading") as HTMLSelectElement;

    fireEvent.change(variantSelect, { target: { value: "destructive" } });
    fireEvent.change(disabledSelect, { target: { value: "true" } });
    fireEvent.change(loadingSelect, { target: { value: "true" } });

    const preview = screen.getByTestId("mock-widget-preview");
    const renderedProps = JSON.parse(preview.getAttribute("data-props") ?? "{}") as Record<string, string>;
    expect(renderedProps).toEqual({
      variant: "destructive",
      disabled: "true",
      loading: "true",
    });

    // Original component props remain untouched.
    expect(BUTTON_COMPONENT.props).toEqual({ label: "Button", variant: "default", size: "default" });

    // Clicking Reset clears preview overrides.
    fireEvent.click(within(switcher).getByRole("button", { name: "Reset" }));
    const resetProps = JSON.parse(screen.getByTestId("mock-widget-preview").getAttribute("data-props") ?? "{}") as Record<string, string>;
    expect(resetProps).toEqual({});

    // Toggling Light/Dark preview updates WidgetPreview colorMode.
    expect(screen.getByTestId("mock-widget-preview").getAttribute("data-color-mode")).toBe("light");
    fireEvent.click(screen.getByRole("button", { name: "Dark preview" }));
    expect(screen.getByTestId("mock-widget-preview").getAttribute("data-color-mode")).toBe("dark");
  });
});
