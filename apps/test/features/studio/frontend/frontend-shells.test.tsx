// @vitest-environment jsdom
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { TooltipProvider } from "@/components/ui/tooltip";
import { createProject } from "@/domain/factories";
import type { ClientActionElement, ScreenElement, VariableElement } from "@/domain/model";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { InterfaceDesignerShell } from "@/features/studio/editors/ui/designer/InterfaceDesignerShell";
import { DataExplorerDrawer } from "@/features/studio/frontend/DataExplorerDrawer";
import { DataInspector } from "@/features/studio/frontend/DataInspector";
import { DataStudioShell } from "@/features/studio/frontend/DataStudioShell";
import { LogicInspector } from "@/features/studio/frontend/LogicInspector";
import { LogicNodeDrawer } from "@/features/studio/frontend/LogicNodeDrawer";
import { LogicStudioShell } from "@/features/studio/frontend/LogicStudioShell";
import { StudioLayerSwitch } from "@/features/studio/frontend/StudioLayerSwitch";

describe("Frontend Logic & Data Studio Shells", () => {
  beforeAll(() => {
    if (typeof globalThis.ResizeObserver === "undefined") {
      globalThis.ResizeObserver = class ResizeObserver {
        observe() {}
        unobserve() {}
        disconnect() {}
      };
    }
    if (typeof window.matchMedia !== "function") {
      window.matchMedia = (query: string) => ({
        matches: false,
        media: query,
        onchange: null,
        addListener: () => {},
        removeListener: () => {},
        addEventListener: () => {},
        removeEventListener: () => {},
        dispatchEvent: () => false,
      });
    }
  });

  afterEach(cleanup);

  it("switches between Interface, Logic, and Data in StudioLayerSwitch", () => {
    const onChange = vi.fn();
    render(<StudioLayerSwitch active="interface" onChange={onChange} />);

    fireEvent.click(screen.getByRole("tab", { name: "Logic" }));
    fireEvent.click(screen.getByRole("tab", { name: "Data" }));
    expect(onChange).toHaveBeenNthCalledWith(1, "logic");
    expect(onChange).toHaveBeenNthCalledWith(2, "data");
  });

  it("filters and inserts flow nodes from LogicNodeDrawer and manages parameters in LogicInspector", () => {
    const project = createProject({ name: "App", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const action: ClientActionElement = {
      id: "ca-1",
      kind: "clientAction",
      name: "SubmitOrder",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [{ id: "n-start", type: "start", name: "Start", x: 100, y: 100, props: {}, assignments: [] }],
      edges: [],
    };
    project.elements.push(action);
    useProjectsStore.setState({ projects: [project] });

    render(<LogicNodeDrawer project={project} action={action} onClose={vi.fn()} />);
    const search = screen.getByRole("textbox", { name: "Search nodes" });
    fireEvent.change(search, { target: { value: "Assign" } });
    fireEvent.click(screen.getByRole("button", { name: "Assign" }));

    const updatedProject = useProjectsStore.getState().projects.find((p) => p.id === project.id)!;
    const updated = updatedProject.elements.find((e) => e.id === action.id) as ClientActionElement;
    expect(updated.nodes.some((n) => n.type === "assign")).toBe(true);

    cleanup();
    render(<LogicInspector project={updatedProject} activeElement={updated} />);
    expect(screen.getByText("Assign1")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Parameters" }));
    fireEvent.click(screen.getByRole("button", { name: "Add Inputs" }));

    const withParam = useProjectsStore.getState().projects.find((p) => p.id === project.id)?.elements.find((e) => e.id === action.id) as ClientActionElement;
    expect(withParam.inputs).toHaveLength(1);
  });

  it("displays category counts in DataExplorerDrawer and expression reference + where-used in DataInspector", () => {
    const project = createProject({ name: "App", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const envVar: VariableElement = {
      id: "var-api",
      kind: "siteProperty",
      name: "API_URL",
      dataType: "text",
      value: '"https://api.example.com"',
    };
    const screenEl: ScreenElement = {
      id: "sc-1",
      kind: "screen",
      name: "HomeScreen",
      route: "/",
      access: "anyone",
      inputs: [],
      outputs: [],
      locals: [],
      handlers: {},
      widgets: [
        { id: "w-1", type: "text", name: "Title", props: { text: "Env.API_URL" }, children: [] },
      ],
    };
    project.elements.push(envVar, screenEl);
    useProjectsStore.setState({ projects: [project] });

    const onSelectKind = vi.fn();
    render(
      <DataExplorerDrawer
        project={project}
        activeKind="siteProperty"
        search=""
        onSearchChange={vi.fn()}
        onSelectKind={onSelectKind}
        onClose={vi.fn()}
      />,
    );
    expect(screen.queryByText("Manage Services & Tree")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /Client Variables/i }));
    expect(onSelectKind).toHaveBeenCalledWith("clientVariable");

    cleanup();
    render(
      <DataInspector
        project={project}
        activeKind="siteProperty"
        selectedVariable={envVar}
        onAddVariable={vi.fn()}
      />,
    );
    expect(screen.getByText("Env.API_URL")).toBeTruthy();
    expect(screen.getByText("HomeScreen")).toBeTruthy();
  });

  it("renders Add item and Add node drawers as docked siblings with overflow-hidden on main", () => {
    const project = createProject({ name: "App", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const screenEl: ScreenElement = {
      id: "sc-dock",
      kind: "screen",
      name: "HomeScreen",
      route: "/",
      access: "anyone",
      inputs: [],
      outputs: [],
      locals: [],
      handlers: {},
      widgets: [],
    };
    const action: ClientActionElement = {
      id: "ca-dock",
      kind: "clientAction",
      name: "HandleSave",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [{ id: "n-start", type: "start", name: "Start", x: 100, y: 100, props: {}, assignments: [] }],
      edges: [],
    };
    project.elements.push(screenEl, action);
    useProjectsStore.setState({ projects: [project] });
    useStudioStore.setState({ tab: "interface", activeId: screenEl.id, openIds: [screenEl.id] });

    const { container } = render(
      <MemoryRouter>
        <TooltipProvider>
          <InterfaceDesignerShell
            project={project}
            issues={[]}
            publishLog={[]}
            publishState={{ status: "up_to_date" }}
            onPublish={vi.fn()}
          />
        </TooltipProvider>
      </MemoryRouter>,
    );

    const addDrawer = screen.getByRole("complementary", { name: "Add item" });
    expect(addDrawer.parentElement?.className).toContain("shrink-0");
    expect(addDrawer.parentElement?.className).not.toContain("absolute");
    expect(container.querySelector("main")?.className).toContain("overflow-hidden");
    const layerSwitch = screen.getByRole("tablist", { name: "Studio layers" });
    expect(layerSwitch.closest("nav")).not.toBeNull();
    expect(layerSwitch.closest("header")).toBeNull();

    cleanup();
    useStudioStore.setState({ tab: "logic", activeId: action.id, openIds: [action.id] });

    const logicRender = render(
      <MemoryRouter>
        <TooltipProvider>
          <LogicStudioShell
            project={project}
            issues={[]}
            publishLog={[]}
            publishState={{ status: "up_to_date" }}
            onPublish={vi.fn()}
          />
        </TooltipProvider>
      </MemoryRouter>,
    );

    const nodeDrawer = screen.getByRole("complementary", { name: "Add node" });
    expect(nodeDrawer.parentElement?.className).toContain("shrink-0");
    expect(nodeDrawer.parentElement?.className).not.toContain("absolute");
    expect(logicRender.container.querySelector("main")?.className).toContain("overflow-hidden");
    const logicLayerSwitch = screen.getByRole("tablist", { name: "Studio layers" });
    expect(logicLayerSwitch.closest("nav")).not.toBeNull();
    expect(logicLayerSwitch.closest("header")).toBeNull();
  });

  it("resizes left and right panels via keyboard, double-click reset, and pointer drag with iframe guard", () => {
    window.localStorage.clear();
    const project = createProject({ name: "App", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const screenEl: ScreenElement = {
      id: "sc-resize",
      kind: "screen",
      name: "HomeScreen",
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
    useStudioStore.setState({ tab: "interface", activeId: screenEl.id, openIds: [screenEl.id] });

    render(
      <MemoryRouter>
        <TooltipProvider>
          <InterfaceDesignerShell
            project={project}
            issues={[]}
            publishLog={[]}
            publishState={{ status: "up_to_date" }}
            onPublish={vi.fn()}
          />
        </TooltipProvider>
      </MemoryRouter>,
    );

    const leftHandle = screen.getByRole("separator", { name: "Resize left panel" });
    const rightHandle = screen.getByRole("separator", { name: "Resize right inspector" });

    expect(leftHandle.getAttribute("aria-valuenow")).toBe("268");
    expect(rightHandle.getAttribute("aria-valuenow")).toBe("304");

    fireEvent.keyDown(leftHandle, { key: "ArrowRight" });
    expect(leftHandle.getAttribute("aria-valuenow")).toBe("284");
    fireEvent.doubleClick(leftHandle);
    expect(leftHandle.getAttribute("aria-valuenow")).toBe("268");

    fireEvent.keyDown(rightHandle, { key: "ArrowLeft" });
    expect(rightHandle.getAttribute("aria-valuenow")).toBe("320");
    fireEvent.keyDown(rightHandle, { key: "Home" });
    expect(rightHandle.getAttribute("aria-valuenow")).toBe("304");

    fireEvent.pointerDown(leftHandle, { button: 0, clientX: 268, pointerId: 1 });
    expect(document.body.classList.contains("studio-resizing")).toBe(true);
    fireEvent.pointerMove(leftHandle, { clientX: 318, pointerId: 1 });
    expect(leftHandle.getAttribute("aria-valuenow")).toBe("318");
    fireEvent.pointerUp(leftHandle, { pointerId: 1 });
    expect(document.body.classList.contains("studio-resizing")).toBe(false);
    expect(window.localStorage.getItem("mawam.studio.panel.left")).toBe("318");
  });

  it("switches active element when changing between Interface, Logic, and Data shells", () => {
    const project = createProject({ name: "App", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const screenEl: ScreenElement = {
      id: "sc-switch",
      kind: "screen",
      name: "HomeScreen",
      route: "/",
      access: "anyone",
      inputs: [],
      outputs: [],
      locals: [],
      handlers: {},
      widgets: [],
    };
    const action: ClientActionElement = {
      id: "ca-switch",
      kind: "clientAction",
      name: "SubmitOrder",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [{ id: "n-start", type: "start", name: "Start", x: 100, y: 100, props: {}, assignments: [] }],
      edges: [],
    };
    project.elements.push(screenEl, action);
    useProjectsStore.setState({ projects: [project] });

    // Switching Logic -> Interface while activeId is still the ClientAction must auto-switch to HomeScreen.
    useStudioStore.setState({ tab: "interface", activeId: action.id, openIds: [screenEl.id, action.id] });
    render(
      <MemoryRouter>
        <TooltipProvider>
          <InterfaceDesignerShell
            project={project}
            issues={[]}
            publishLog={[]}
            publishState={{ status: "up_to_date" }}
            onPublish={vi.fn()}
          />
        </TooltipProvider>
      </MemoryRouter>,
    );
    expect(useStudioStore.getState().activeId).toBe(screenEl.id);
    expect(screen.getByTitle("HomeScreen canvas")).toBeTruthy();

    cleanup();

    // Switching Interface -> Logic while activeId is still HomeScreen must auto-switch to SubmitOrder.
    useStudioStore.setState({ tab: "logic", activeId: screenEl.id, openIds: [screenEl.id, action.id] });
    render(
      <MemoryRouter>
        <TooltipProvider>
          <LogicStudioShell
            project={project}
            issues={[]}
            publishLog={[]}
            publishState={{ status: "up_to_date" }}
            onPublish={vi.fn()}
          />
        </TooltipProvider>
      </MemoryRouter>,
    );
    expect(useStudioStore.getState().activeId).toBe(action.id);

    cleanup();

    // DataStudioShell omits duplicate Variable categories top-bar tabs.
    useStudioStore.setState({ tab: "data" });
    render(
      <MemoryRouter>
        <TooltipProvider>
          <DataStudioShell
            project={project}
            issues={[]}
            publishLog={[]}
            publishState={{ status: "up_to_date" }}
            onPublish={vi.fn()}
          />
        </TooltipProvider>
      </MemoryRouter>,
    );
    expect(screen.queryByRole("tablist", { name: "Variable categories" })).toBeNull();
  });

  it("places Filter variables inside DataExplorerDrawer without redundant top-bar Add variable button", () => {
    const project = createProject({ name: "App", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    useProjectsStore.setState({ projects: [project] });
    useStudioStore.setState({ tab: "data", activeId: null });

    render(
      <MemoryRouter>
        <TooltipProvider>
          <DataStudioShell
            project={project}
            issues={[]}
            publishLog={[]}
            publishState={{ status: "up_to_date" }}
            onPublish={vi.fn()}
          />
        </TooltipProvider>
      </MemoryRouter>,
    );

    const header = document.querySelector("header")!;
    expect(within(header).queryByRole("button", { name: /Add variable/i })).toBeNull();
    expect(within(header).queryByPlaceholderText("Filter variables...")).toBeNull();

    const explorer = screen.getByRole("complementary", { name: "Data Explorer" });
    const filterInput = within(explorer).getByPlaceholderText("Filter variables...");
    expect(filterInput).toBeTruthy();

    fireEvent.change(filterInput, { target: { value: "NonExistentVar" } });
    expect(within(explorer).getByRole("button", { name: "Clear filter" })).toBeTruthy();
  });

  it("filters Logic Actions & Structures by name from the left sidebar", () => {
    const project = createProject({ name: "App", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const firstAction: ClientActionElement = {
      id: "ca-fetch",
      kind: "clientAction",
      name: "FetchUsers",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [{ id: "n-1", type: "start", name: "Start", x: 100, y: 100, props: {}, assignments: [] }],
      edges: [],
    };
    const secondAction: ClientActionElement = {
      id: "ca-submit",
      kind: "clientAction",
      name: "SubmitOrder",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [{ id: "n-2", type: "start", name: "Start", x: 100, y: 100, props: {}, assignments: [] }],
      edges: [],
    };
    project.elements.push(firstAction, secondAction);
    useProjectsStore.setState({ projects: [project] });
    useStudioStore.setState({ tab: "logic", activeId: firstAction.id });

    render(
      <MemoryRouter>
        <TooltipProvider>
          <LogicStudioShell
            project={project}
            issues={[]}
            publishLog={[]}
            publishState={{ status: "up_to_date" }}
            onPublish={vi.fn()}
          />
        </TooltipProvider>
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Actions and Structures" }));
    const explorer = screen.getByRole("complementary", { name: "Actions and Structures" });
    const filterInput = within(explorer).getByPlaceholderText("Filter by name...");
    fireEvent.change(filterInput, { target: { value: "Submit" } });

    expect(within(explorer).getByText("SubmitOrder")).toBeTruthy();
    expect(within(explorer).queryByText("FetchUsers")).toBeNull();

    fireEvent.click(within(explorer).getByRole("button", { name: "Clear filter" }));
    expect((filterInput as HTMLInputElement).value).toBe("");
    fireEvent.click(within(explorer).getByRole("button", { name: "Client Actions" }));
    expect(within(explorer).getByText("FetchUsers")).toBeTruthy();
  });

  it("uses off-canvas drawers and collapsed inspector on tablet viewports without crushing main", () => {
    const previousWidth = window.innerWidth;
    Object.defineProperty(window, "innerWidth", { writable: true, configurable: true, value: 800 });
    try {
      const project = createProject({ name: "App", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
      const screenEl: ScreenElement = {
        id: "sc-tab",
        kind: "screen",
        name: "HomeScreen",
        route: "/",
        access: "anyone",
        inputs: [],
        outputs: [],
        locals: [],
        handlers: {},
        widgets: [],
      };
      const action: ClientActionElement = {
        id: "ca-tab",
        kind: "clientAction",
        name: "SubmitOrder",
        inputs: [],
        outputs: [],
        locals: [],
        nodes: [{ id: "n-1", type: "start", name: "Start", x: 100, y: 100, props: {}, assignments: [] }],
        edges: [],
      };
      project.elements.push(screenEl, action);
      useProjectsStore.setState({ projects: [project] });
      useStudioStore.setState({ tab: "interface", activeId: screenEl.id, openIds: [screenEl.id, action.id] });

      render(
        <MemoryRouter>
          <TooltipProvider>
            <InterfaceDesignerShell
              project={project}
              issues={[]}
              publishLog={[]}
              publishState={{ status: "up_to_date" }}
              onPublish={vi.fn()}
            />
          </TooltipProvider>
        </MemoryRouter>,
      );

      // Tablet starts with collapsed drawer and collapsed inspector so <main> has full width.
      expect(screen.queryByRole("complementary", { name: "Add item" })).toBeNull();
      expect(screen.getByRole("button", { name: "Show Style Inspector" })).toBeTruthy();
      expect(screen.queryByRole("separator", { name: "Resize left panel" })).toBeNull();

      // Opening drawer on tablet renders an off-canvas overlay + backdrop.
      fireEvent.click(screen.getByRole("button", { name: "Add item" }));
      const addDrawer = screen.getByRole("complementary", { name: "Add item" });
      expect(addDrawer.parentElement?.className).toContain("absolute");
      expect(screen.getByRole("button", { name: "Close overlay panel" })).toBeTruthy();

      fireEvent.click(screen.getByRole("button", { name: "Close overlay panel" }));
      expect(screen.queryByRole("complementary", { name: "Add item" })).toBeNull();

      cleanup();
      useStudioStore.setState({ tab: "logic", activeId: action.id, openIds: [action.id] });

      render(
        <MemoryRouter>
          <TooltipProvider>
            <LogicStudioShell
              project={project}
              issues={[]}
              publishLog={[]}
              publishState={{ status: "up_to_date" }}
              onPublish={vi.fn()}
            />
          </TooltipProvider>
        </MemoryRouter>,
      );

      expect(screen.queryByRole("complementary", { name: "Add node" })).toBeNull();
      expect(screen.getByRole("button", { name: "Show Logic Inspector" })).toBeTruthy();
    } finally {
      Object.defineProperty(window, "innerWidth", { writable: true, configurable: true, value: previousWidth });
    }
  });
});
