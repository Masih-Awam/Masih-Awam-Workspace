// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";

const {
  mockProjectsStore,
  mockStudioStore,
  mockMigrationsStore,
  mockRuntimeApi,
  mockUseLayout,
} = vi.hoisted(() => ({
  mockProjectsStore: Object.assign(vi.fn(), {
    getState: vi.fn(),
    temporal: { getState: () => ({ clear: vi.fn() }) },
  }),
  mockStudioStore: Object.assign(vi.fn(), { getState: vi.fn() }),
  mockMigrationsStore: Object.assign(vi.fn(), { getState: vi.fn() }),
  mockRuntimeApi: {
    getRuntimeStatusApi: vi.fn(),
    listRuntimeStatusesApi: vi.fn(),
    runAppApi: vi.fn(),
  },
  mockUseLayout: vi.fn(),
}));

vi.mock("@/shared/state/projects-store", () => ({ useProjectsStore: mockProjectsStore }));
vi.mock("@/features/studio/state/studio-store", () => ({ useStudioStore: mockStudioStore }));
vi.mock("@/store/migrations-store", () => ({ useMigrationsStore: mockMigrationsStore }));
vi.mock("@/adapters/runtime-api", () => mockRuntimeApi);
vi.mock("@/lib/use-layout", () => ({ useLayout: mockUseLayout }));

vi.mock("@/features/studio/shell/TopBar", () => ({
  TopBar: ({ onPublish }: { onPublish: () => void }) => (
    <button type="button" onClick={onPublish}>MockPublish</button>
  ),
}));
vi.mock("@/features/studio/shell/SideTreePanel", () => ({
  SideTreePanel: () => <div data-testid="side-tree" />,
}));
vi.mock("@/features/studio/shell/EditorArea", () => ({
  EditorArea: () => <div data-testid="editor-area" />,
}));
vi.mock("@/features/studio/shell/PropertiesPanel", () => ({
  PropertiesPanel: () => <div data-testid="props-panel" />,
}));
vi.mock("@/features/studio/shell/Toolbox", () => ({
  Toolbox: () => <div data-testid="toolbox" />,
}));
vi.mock("@/features/studio/shell/BottomPanel", () => ({
  BottomPanel: () => <div data-testid="bottom-panel" />,
}));
vi.mock("@/features/studio/shell/MobileNav", () => ({
  MobileNav: ({ issueCount }: { issueCount: number }) => <div data-testid="mobile-nav">{issueCount}</div>,
}));
vi.mock("@/shared/components/database/DatabaseDialog", () => ({
  DatabaseDialog: () => <div data-testid="db-dialog" />,
}));
vi.mock("@/features/studio/shell/PublishDialog", () => ({
  PublishDialog: () => <div data-testid="publish-dialog" />,
}));
vi.mock("@/features/studio/shell/RunInputsDialog", () => ({
  RunInputsDialog: () => null,
}));
vi.mock("@/features/studio/editors/ui/designer/InterfaceDesignerShell", () => ({
  InterfaceDesignerShell: () => <div data-testid="interface-shell" />,
}));
vi.mock("@/features/studio/frontend/LogicStudioShell", () => ({
  LogicStudioShell: () => <div data-testid="logic-shell" />,
}));
vi.mock("@/features/studio/frontend/DataStudioShell", () => ({
  DataStudioShell: () => <div data-testid="data-shell" />,
}));
vi.mock("@/features/studio/workspace/WorkspaceStudioShell", () => ({
  WorkspaceStudioShell: ({ tab }: { tab: string }) => <div data-testid={`workspace-shell-${tab}`} />,
}));

import { StudioMobile } from "@/features/studio/StudioMobile";
import { StudioPage } from "@/features/studio/StudioPage";
import { useAddOwnedAction } from "@/features/studio/shell/use-add-owned-action";
import type { Project } from "@/domain/project";

function OwnedActionProbe({ project }: { project: Project }) {
  const add = useAddOwnedAction(project, { id: "sc1", kind: "screen" } as never);
  return <button type="button" onClick={add}>AddOwned</button>;
}

describe("Studio hooks & StudioMobile & StudioPage", () => {
  const project = {
    id: "p1",
    name: "Shop",
    kind: "frontend",
    tech: "react",
    stackId: "react",
    elements: [],
    fontStylesheets: ["https://fonts.googleapis.com/css2?family=Inter"],
  } as unknown as Project;

  const projectsState = {
    projects: [project],
    pending: {},
    status: "ready",
    error: null,
    load: vi.fn().mockResolvedValue(undefined),
    setDatabase: vi.fn(),
    saveProject: vi.fn().mockResolvedValue({ ok: true }),
    addElement: vi.fn(() => ({ id: "ca1", kind: "clientAction" })),
    updateElement: vi.fn(),
    replaceProject: vi.fn(),
  };

  const studioState = {
    projectId: "p1",
    activeId: null,
    mobilePane: "editor",
    showBottom: false,
    bottomOpen: false,
    diagramNodeSizes: {},
    canvasGridSize: 20,
    enter: vi.fn(),
    setViewport: vi.fn(),
    setBottomOpen: vi.fn(),
    openElement: vi.fn(),
  };

  const migrationsState = {
    publishCheck: { projectId: "p1", status: "ready", checkedSignature: "" },
    simulatedPublished: {},
    checkPublishStatus: vi.fn().mockResolvedValue({ ok: true }),
    markSimulatedPublished: vi.fn(),
  };

  beforeEach(() => {
    vi.clearAllMocks();
    globalThis.ResizeObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
    mockUseLayout.mockReturnValue("desktop");
    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) => sel(projectsState));
    mockProjectsStore.getState.mockReturnValue(projectsState);
    mockStudioStore.mockImplementation((sel: (s: unknown) => unknown) => sel(studioState));
    mockStudioStore.getState.mockReturnValue(studioState);
    mockMigrationsStore.mockImplementation((sel: (s: unknown) => unknown) => sel(migrationsState));
    mockMigrationsStore.getState.mockReturnValue(migrationsState);
    mockRuntimeApi.listRuntimeStatusesApi.mockResolvedValue([]);
    mockRuntimeApi.getRuntimeStatusApi.mockResolvedValue({ ok: true, status: { running: false } });
  });

  afterEach(cleanup);

  it("covers useAddOwnedAction", () => {
    render(<OwnedActionProbe project={project} />);
    fireEvent.click(screen.getByRole("button", { name: "AddOwned" }));
    expect(projectsState.updateElement).toHaveBeenCalled();
    expect(studioState.openElement).toHaveBeenCalledWith("ca1");
  });

  it("renders StudioMobile across panes", () => {
    const panes = ["elements", "editor", "properties", "toolbox", "output"] as const;
    for (const pane of panes) {
      mockStudioStore.mockImplementation((sel: (s: unknown) => unknown) => sel({ ...studioState, mobilePane: pane }));
      render(
        <StudioMobile
          project={project}
          issues={[{ severity: "error", message: "e1", elementId: "x", elementName: "x", elementKind: "screen" } as never]}
          publishLog={[]}
          publishState={{ label: "Publish", disabled: false } as never}
          onPublish={vi.fn()}
        />,
      );
      cleanup();
    }
  });

  it("renders StudioPage loading, error, missing redirect, and unified desktop shells", async () => {
    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ ...projectsState, status: "loading", projects: [] }),
    );
    const { rerender } = render(
      <MemoryRouter initialEntries={["/projects/p1"]}>
        <Routes>
          <Route path="/projects/:projectId" element={<StudioPage />} />
          <Route path="/projects" element={<div>BackToProjects</div>} />
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByText(/Loading project/i)).toBeTruthy();

    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ ...projectsState, status: "error", error: "Load failed", projects: [] }),
    );
    rerender(
      <MemoryRouter initialEntries={["/projects/p1"]}>
        <Routes>
          <Route path="/projects/:projectId" element={<StudioPage />} />
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByRole("alert").textContent).toContain("Load failed");

    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) => sel(projectsState));
    mockStudioStore.mockImplementation((sel: (s: unknown) => unknown) => sel({ ...studioState, tab: "interface" }));
    rerender(
      <MemoryRouter initialEntries={["/projects/p1"]}>
        <Routes>
          <Route path="/projects/:projectId" element={<StudioPage />} />
        </Routes>
      </MemoryRouter>,
    );
    expect(await screen.findByTestId("interface-shell")).toBeTruthy();

    cleanup();
    const backendProject = { ...project, id: "p-be", kind: "backend", stackId: "nodejs" } as unknown as Project;
    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ ...projectsState, projects: [backendProject] }),
    );
    mockStudioStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ ...studioState, projectId: "p-be", tab: "handlers" }),
    );
    render(
      <MemoryRouter initialEntries={["/projects/p-be"]}>
        <Routes>
          <Route path="/projects/:projectId" element={<StudioPage />} />
        </Routes>
      </MemoryRouter>,
    );
    expect(await screen.findByTestId("workspace-shell-handlers")).toBeTruthy();
  });
});
