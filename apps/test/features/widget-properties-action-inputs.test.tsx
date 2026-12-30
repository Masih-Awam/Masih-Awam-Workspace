// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@/components/ui/tooltip";
import type { ClientActionElement, ModelElement, ScreenElement, Widget } from "@/domain/model";
import { buildElement } from "@/domain/factories";
import type { Project } from "@/domain/project";

const mockStore = vi.hoisted(() => ({
  projects: [] as Project[],
  addElement: vi.fn(),
  updateElement: vi.fn(),
}));

vi.mock("@/shared/state/projects-store", () => ({
  useProjectsStore: (selector: (state: typeof mockStore) => unknown) => selector(mockStore),
}));

import { WidgetProperties } from "@/features/studio/shell/WidgetProperties";

describe("WidgetProperties Client Action inputs", () => {
  afterEach(() => {
    cleanup();
    mockStore.projects = [];
    mockStore.updateElement.mockReset();
  });

  it("renders a selected action input in List scope and saves it by parameter id", () => {
    const action = {
      ...(buildElement("clientAction", "OnSelectItem") as ClientActionElement),
      inputs: [{ id: "parameter-current", name: "Current", dataType: "text" as const }],
    };
    const button: Widget = {
      id: "widget-button",
      type: "button" as const,
      name: "SelectItem",
      props: { label: '"Select"', onClick: action.id },
      children: [],
    };
    const list: Widget = {
      id: "widget-list",
      type: "list" as const,
      name: "Items",
      props: { source: "MissingListSource" },
      children: [button],
    };
    const owner = {
      ...(buildElement("screen", "StockList") as ScreenElement),
      widgets: [list],
    };
    const project = {
      id: "project-1",
      name: "Inventory",
      kind: "frontend",
      elements: [owner, action] as ModelElement[],
    } as Project;
    mockStore.projects = [project];
    mockStore.updateElement.mockImplementation((_projectId: string, _ownerId: string, change: (current: ScreenElement) => ScreenElement) => {
      const next = change(owner);
      owner.widgets = next.widgets;
    });

    render(
      <TooltipProvider>
        <WidgetProperties project={project} owner={owner} widget={button} />
      </TooltipProvider>,
    );

    const inputEditor = screen.getByRole("button", { name: "Edit On Click Current input" });
    fireEvent.click(inputEditor);
    expect(screen.getByRole("button", { name: "Current" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Current" }));
    fireEvent.click(screen.getByRole("button", { name: "Apply" }));

    expect(mockStore.updateElement).toHaveBeenCalledTimes(1);
    expect(owner.widgets[0].children[0].props["in:parameter-current"]).toBe("Current");
  });
});
