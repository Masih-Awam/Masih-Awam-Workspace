// @vitest-environment jsdom
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { TooltipProvider } from "@/components/ui/tooltip";
import { defaultConnection } from "@/domain/database";
import { createAttribute } from "@/domain/attributes";
import { createProject } from "@/domain/factories";
import type { EntityElement, ServerActionElement, StructureElement } from "@/domain/model";
import { tabsFor } from "@/domain/tree";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { WorkspaceInspector } from "@/features/studio/workspace/WorkspaceInspector";
import { WorkspaceStudioShell } from "@/features/studio/workspace/WorkspaceStudioShell";

describe("Unified Backend, Fullstack & Database Studio Shell", () => {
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

  it("renders vertical Activity Bar layers, docked resizable panels, and Back to Projects link for Backend", () => {
    const project = createProject({ name: "OrdersAPI", description: "", kind: "backend", stackId: "nodejs", colorId: "emerald" });
    const action: ServerActionElement = {
      id: "sa-1",
      kind: "serverAction",
      name: "CreateOrder",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [{ id: "n-start", type: "start", name: "Start", x: 100, y: 100, props: {}, assignments: [] }],
      edges: [],
    };
    const entity: EntityElement = {
      id: "en-1",
      kind: "entity",
      name: "Orders",
      isStatic: false,
      deleteMode: "hard",
      trackTimes: false,
      attributes: [createAttribute([])],
      records: [],
    };
    project.elements.push(action, entity);
    useProjectsStore.setState({ projects: [project] });
    useStudioStore.setState({ tab: "logic", activeId: entity.id, openIds: [entity.id, action.id] });

    const { container } = render(
      <MemoryRouter>
        <TooltipProvider>
          <WorkspaceStudioShell
            project={project}
            tab="logic"
            issues={[]}
            publishLog={[]}
            publishState={{ status: "up_to_date" }}
            onPublish={vi.fn()}
          />
        </TooltipProvider>
      </MemoryRouter>,
    );

    // Layer-scoped auto-switch: entering Logic while activeId was an entity switches to ServerAction
    expect(useStudioStore.getState().activeId).toBe(action.id);

    const layerSwitch = screen.getByRole("tablist", { name: "Studio layers" });
    expect(layerSwitch.closest("nav")).not.toBeNull();
    expect(layerSwitch.closest("header")).toBeNull();
    for (const label of ["Handlers", "Logic", "Repository", "Data"]) {
      expect(screen.getByRole("tab", { name: label })).toBeTruthy();
    }
    expect(screen.queryByRole("tab", { name: "Interface" })).toBeNull();

    expect(screen.getByRole("link", { name: "Back to Projects" }).getAttribute("href")).toBe("/projects");
    expect(screen.getByRole("separator", { name: "Resize left panel" })).toBeTruthy();
    expect(screen.getByRole("separator", { name: "Resize right inspector" })).toBeTruthy();
    expect(container.querySelector("main")?.className).toContain("overflow-hidden");
  });

  it("exposes unified 3 tabs (Interface, Logic, Data) for Fullstack and Data-only for Database with Schema/Data switch", () => {
    expect(tabsFor("fullstack")).toEqual(["interface", "logic", "data"]);

    const dbProject = createProject({
      name: "CoreDB",
      description: "",
      kind: "database",
      stackId: "postgres",
      colorId: "emerald",
      database: defaultConnection("postgres"),
    });
    const entity: EntityElement = {
      id: "en-db",
      kind: "entity",
      name: "Users",
      isStatic: false,
      deleteMode: "hard",
      trackTimes: false,
      attributes: [createAttribute([])],
      records: [],
    };
    dbProject.elements.push(entity);
    useProjectsStore.setState({ projects: [dbProject] });
    useStudioStore.setState({ tab: "data", activeId: entity.id, openIds: [entity.id] });

    render(
      <MemoryRouter>
        <TooltipProvider>
          <WorkspaceStudioShell
            project={dbProject}
            tab="data"
            issues={[]}
            publishLog={[]}
            publishState={{ status: "checking" }}
            onPublish={vi.fn()}
          />
        </TooltipProvider>
      </MemoryRouter>,
    );

    expect(screen.getByText("Checking…")).toBeTruthy();
    const dbLayerSwitch = screen.getByRole("tablist", { name: "Studio layers" });
    expect(within(dbLayerSwitch).getByRole("tab", { name: "Data" })).toBeTruthy();
    expect(within(dbLayerSwitch).queryByRole("tab", { name: "Handlers" })).toBeNull();

    const dataTab = screen.getByRole("tab", { name: /Data$/i, selected: false });
    fireEvent.click(dataTab);
    expect(useStudioStore.getState().activeId).toBe(`data:${entity.id}`);
  });

  it("opens data-layer structures in the Workspace Data tab", () => {
    const project = createProject({
      name: "Inventory",
      description: "",
      kind: "fullstack",
      stackId: "nodejs",
      colorId: "emerald",
    });
    const structure: StructureElement = {
      id: "structure-item-row",
      kind: "structure",
      layer: "data",
      name: "ItemRow",
      attributes: [],
    };
    project.elements.push(structure);
    useProjectsStore.setState({ projects: [project] });
    useStudioStore.setState({ tab: "data", activeId: structure.id, openIds: [structure.id] });

    render(
      <MemoryRouter>
        <TooltipProvider>
          <WorkspaceStudioShell
            project={project}
            tab="data"
            issues={[]}
            publishLog={[]}
            publishState={{ status: "up_to_date" }}
            onPublish={vi.fn()}
          />
        </TooltipProvider>
      </MemoryRouter>,
    );

    expect(screen.getByRole("button", { name: "Switch element" }).textContent).toContain("ItemRow");
    expect(screen.getByText("Data Structure")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Add field" })).toBeTruthy();
  });

  it("shows Project settings (Database & Redis) inside WorkspaceInspector", () => {
    const project = createProject({
      name: "BillingSvc",
      description: "",
      kind: "backend",
      stackId: "nodejs",
      colorId: "emerald",
      database: defaultConnection("postgres"),
    });
    useProjectsStore.setState({ projects: [project] });

    render(<WorkspaceInspector project={project} activeElement={null} />);
    expect(screen.getByLabelText("Project name")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Edit" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Enable" })).toBeTruthy();
  });
});
