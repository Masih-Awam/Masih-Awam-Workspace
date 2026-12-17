// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { createProject } from "../../../../../../src/domain/factories";
import type { BlockStyle, ScreenElement, Widget } from "../../../../../../src/domain/model";
import { useProjectsStore } from "../../../../../../src/store/projects-store";
import { AddItemDrawer } from "../../../../../../src/features/studio/editors/ui/designer/AddItemDrawer";
import { SpacingBoxModel } from "../../../../../../src/features/studio/editors/ui/designer/SpacingBoxModel";
import { ColorPickerPopover } from "../../../../../../src/features/studio/editors/ui/designer/ColorPickerPopover";
import { DesignerStyleInspector } from "../../../../../../src/features/studio/editors/ui/designer/DesignerStyleInspector";

describe("Interface Designer Inspector components", () => {
  afterEach(cleanup);

  it("edits padding and margin sides in SpacingBoxModel", () => {
    const onChange = vi.fn();
    const style: BlockStyle = {
      padding: { desktop: { top: "12px", right: "24px", bottom: "12px", left: "24px" } },
    };
    render(<SpacingBoxModel style={style} defaultStyle={{}} viewport="desktop" onChange={onChange} />);

    fireEvent.click(screen.getByRole("button", { name: "padding top" }));
    const input = screen.getByRole("textbox", { name: "padding top" });
    fireEvent.change(input, { target: { value: "20" } });
    fireEvent.keyDown(input, { key: "Enter" });

    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({
        padding: { desktop: { top: "20px", right: "24px", bottom: "12px", left: "24px" } },
      }),
    );
  });

  it("opens ColorPickerPopover, shows contrast ratio, and picks a saved swatch", () => {
    const onChange = vi.fn();
    render(
      <ColorPickerPopover
        label="Text color"
        value="#292d32"
        contrastAgainst="#ffffff"
        presets={["#10b981", "#020202"]}
        onChange={onChange}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Text color color picker" }));
    expect(screen.getByText("Contrast ratio")).toBeTruthy();
    expect(screen.getByText("AAA")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Use #10b981" }));
    expect(onChange).toHaveBeenCalledWith("#10b981");
  });

  it("renders DesignerStyleInspector with selector pill, overflow toggle, and size inputs", () => {
    const project = createProject({ name: "Gearbox", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const widget: Widget = {
      id: "w-h1",
      type: "text",
      name: "H1 - heading",
      props: { text: '"Riding gear"', style: "heading" },
      classes: "text-5xl font-bold px-6 py-3",
      children: [],
    };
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
      widgets: [widget],
    };
    project.elements.push(screenEl);

    render(<DesignerStyleInspector project={project} owner={screenEl} widget={widget} />);
    expect(screen.getByText("H1 - heading")).toBeTruthy();
    expect(screen.getByText("1 item on the page")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Overflow Hidden" })).toBeTruthy();
    expect(screen.getByRole("textbox", { name: "Width" })).toBeTruthy();
  });

  it("normalizes numeric MetricInput values to px on Enter", () => {
    const project = createProject({ name: "Gearbox", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const widget: Widget = {
      id: "w-box",
      type: "container",
      name: "Box",
      props: {},
      classes: "flex flex-col",
      children: [],
    };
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
      widgets: [widget],
    };
    project.elements.push(screenEl);
    useProjectsStore.setState({ projects: [project] });

    render(<DesignerStyleInspector project={project} owner={screenEl} widget={widget} />);
    const widthInput = screen.getByRole("textbox", { name: "Width" });
    fireEvent.focus(widthInput);
    fireEvent.change(widthInput, { target: { value: "320" } });
    fireEvent.keyDown(widthInput, { key: "Enter" });

    const updatedProject = useProjectsStore.getState().projects.find((p) => p.id === project.id);
    const updatedScreen = updatedProject?.elements.find((e) => e.id === screenEl.id) as ScreenElement | undefined;
    expect(updatedScreen?.widgets[0]?.classes).toContain("w-80");
  });

  it("auto-expands collapsed sections in AddItemDrawer when searching", () => {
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

    render(<AddItemDrawer project={project} owner={screenEl} onClose={vi.fn()} />);
    expect(screen.queryByRole("button", { name: "Hero Section" })).toBeNull();

    const search = screen.getByRole("textbox", { name: "Search elements" });
    fireEvent.change(search, { target: { value: "Hero" } });
    expect(screen.getByRole("button", { name: "Hero Section" })).toBeTruthy();

    fireEvent.change(search, { target: { value: "zzz-not-found-zzz" } });
    expect(screen.getByText("No matching elements.")).toBeTruthy();
  });

  it("links opposite sides and all sides in SpacingBoxModel", () => {
    const onChange = vi.fn();
    const style: BlockStyle = {
      padding: { desktop: { top: "8px", right: "8px", bottom: "8px", left: "8px" } },
    };
    render(<SpacingBoxModel style={style} defaultStyle={{}} viewport="desktop" onChange={onChange} />);

    fireEvent.click(screen.getByRole("button", { name: "Link opposite sides" }));
    fireEvent.click(screen.getByRole("button", { name: "padding left" }));
    const leftInput = screen.getByRole("textbox", { name: "padding left" });
    fireEvent.change(leftInput, { target: { value: "24" } });
    fireEvent.keyDown(leftInput, { key: "Enter" });

    expect(onChange).toHaveBeenLastCalledWith(
      expect.objectContaining({
        padding: { desktop: { top: "8px", right: "24px", bottom: "8px", left: "24px" } },
      }),
    );

    fireEvent.click(screen.getByRole("button", { name: "Link all sides" }));
    fireEvent.click(screen.getByRole("button", { name: "margin top" }));
    const marginTopInput = screen.getByRole("textbox", { name: "margin top" });
    fireEvent.change(marginTopInput, { target: { value: "16" } });
    fireEvent.keyDown(marginTopInput, { key: "Enter" });

    expect(onChange).toHaveBeenLastCalledWith(
      expect.objectContaining({
        margin: { desktop: { top: "16px", right: "16px", bottom: "16px", left: "16px" } },
      }),
    );
  });

  it("renders context-aware sections for image vs text widgets", () => {
    const project = createProject({ name: "Gearbox", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const imageWidget: Widget = {
      id: "w-img",
      type: "image",
      name: "HeroImage",
      props: { src: '"https://example.com/a.jpg"' },
      classes: "max-w-full rounded-md",
      children: [],
    };
    const textWidget: Widget = {
      id: "w-txt",
      type: "text",
      name: "Title",
      props: { text: '"Hello"' },
      classes: "text-base",
      children: [],
    };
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
      widgets: [imageWidget, textWidget],
    };
    project.elements.push(screenEl);

    const { rerender } = render(<DesignerStyleInspector project={project} owner={screenEl} widget={imageWidget} />);
    expect(screen.queryByText("Typography")).toBeNull();
    expect(screen.getByRole("combobox", { name: "Object fit" })).toBeTruthy();

    rerender(<DesignerStyleInspector project={project} owner={screenEl} widget={textWidget} />);
    expect(screen.getByText("Typography")).toBeTruthy();
    expect(screen.queryByRole("combobox", { name: "Object fit" })).toBeNull();
  });
});
