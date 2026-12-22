// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { createProject } from "../../../../../../src/domain/factories";
import type { ScreenElement } from "../../../../../../src/domain/model";
import { useProjectsStore } from "../../../../../../src/store/projects-store";
import { AddItemDrawer } from "../../../../../../src/features/studio/editors/ui/designer/AddItemDrawer";
import { DesignerCommandPalette } from "../../../../../../src/features/studio/editors/ui/designer/DesignerCommandPalette";
import { WireframePreview } from "../../../../../../src/features/studio/editors/ui/designer/WireframeThumbnails";

describe("Interface Designer Batch 3 features", () => {
  afterEach(cleanup);

  it("renders miniature SVG wireframes for layouts and templates", () => {
    const { container } = render(
      <div>
        <WireframePreview kind="container" compact />
        <WireframePreview kind="heroSection" />
        <WireframePreview kind="pricingSection" />
      </div>,
    );
    expect(container.querySelectorAll("svg")).toHaveLength(3);
  });

  it("renders wireframe cards in AddItemDrawer for layouts and searched templates", () => {
    const project = createProject({ name: "Gearbox", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const screenEl: ScreenElement = {
      id: "sc-home",
      kind: "screen",
      name: "Home",
      route: "/",
      access: "anyone",
      inputs: [],
      outputs: [],
      locals: [],
      handlers: {},
      widgets: [],
    };
    project.elements.push(screenEl);

    const { container } = render(<AddItemDrawer project={project} owner={screenEl} onClose={vi.fn()} />);
    expect(container.querySelectorAll("svg[aria-hidden='true']").length).toBeGreaterThan(5);
  });

  it("filters and executes inserts and actions in DesignerCommandPalette", () => {
    const project = createProject({ name: "Gearbox", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const screenEl: ScreenElement = {
      id: "sc-home",
      kind: "screen",
      name: "Home",
      route: "/",
      access: "anyone",
      inputs: [],
      outputs: [],
      locals: [],
      handlers: {},
      widgets: [],
    };
    project.elements.push(screenEl);
    useProjectsStore.setState({ projects: [project] });

    const onOpenChange = vi.fn();
    const onToggleMacroMode = vi.fn();

    render(
      <DesignerCommandPalette
        open
        onOpenChange={onOpenChange}
        project={project}
        owner={screenEl}
        onToggleMacroMode={onToggleMacroMode}
        onTogglePreview={vi.fn()}
        onOpenDrawer={vi.fn()}
        onSwitchLayer={vi.fn()}
        onToggleBottom={vi.fn()}
      />,
    );

    const input = screen.getByRole("textbox", { name: "Quick insert command" });
    fireEvent.change(input, { target: { value: "Macro Zoom" } });
    fireEvent.keyDown(input, { key: "Enter" });

    expect(onToggleMacroMode).toHaveBeenCalledTimes(1);
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});
