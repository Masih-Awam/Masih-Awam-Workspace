// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ProjectResult } from "@/adapters/projects-api";
import type { Project } from "@/domain/project";

type Handlers = {
  onConnected?: () => Promise<unknown> | void;
  onReconcile?: (...args: unknown[]) => Promise<unknown> | void;
  onProjectUpdated?: (...args: unknown[]) => Promise<unknown> | void;
  onResourceUpdated?: (event?: { resource?: string }) => Promise<unknown> | void;
};

const h = vi.hoisted(() => ({
  handlers: new Map<string, Handlers>(),
  unsubscribe: vi.fn(),
  requestReconcile: vi.fn(),
  fetchProject: vi.fn<(id: string) => Promise<ProjectResult>>(),
  fetchProjects: vi.fn(async () => ({ ok: true as const, projects: [] })),
  saveProjectRequest: vi.fn(),
  createProjectRequest: vi.fn(),
  deleteProjectRequest: vi.fn(),
  runtime: {
    getRuntimeStatusApi: vi.fn(async () => null),
    listRuntimeStatusesApi: vi.fn(async () => []),
    runAppApi: vi.fn(),
  },
}));

vi.mock("@/lib/project-sync", () => ({
  subscribeProjectSync: vi.fn((projectId: string, handlers: Handlers) => {
    h.handlers.set(projectId, handlers);
    return h.unsubscribe;
  }),
  subscribeCatalogSync: vi.fn(() => () => {}),
  requestProjectSyncReconcile: h.requestReconcile,
}));
vi.mock("@/adapters/projects-api", () => ({
  fetchProject: (id: string) => h.fetchProject(id),
  fetchProjects: () => h.fetchProjects(),
  createProjectRequest: (project: Project) => h.createProjectRequest(project),
  saveProjectRequest: (project: Project, expected?: number) => h.saveProjectRequest(project, expected),
  deleteProjectRequest: (id: string) => h.deleteProjectRequest(id),
  subscribeProjectEvents: vi.fn(() => () => {}),
}));
vi.mock("@/adapters/runtime-api", () => h.runtime);
vi.mock("@/lib/use-layout", () => ({ useLayout: () => "desktop" }));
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
  WorkspaceStudioShell: () => <div data-testid="workspace-shell" />,
}));
vi.mock("@/features/studio/StudioMobile", () => ({
  StudioMobile: () => <div data-testid="mobile-shell" />,
}));
vi.mock("@/shared/components/database/DatabaseDialog", () => ({ DatabaseDialog: () => null }));
vi.mock("@/features/studio/shell/PublishDialog", () => ({ PublishDialog: () => null }));
vi.mock("@/features/studio/shell/RunInputsDialog", () => ({ RunInputsDialog: () => null }));

import { StudioPage } from "@/features/studio/StudioPage";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";

const screenA = {
  id: "scr-a",
  kind: "screen",
  name: "A",
  route: "/a",
  access: "anyone",
  inputs: [],
  outputs: [],
  locals: [],
  handlers: {},
  widgets: [],
};
const screenB = {
  ...screenA,
  id: "scr-b",
  name: "B",
  route: "/b",
};
const project: Project = {
  id: "proj-1",
  name: "Portal",
  description: "",
  kind: "frontend",
  stackId: "vue",
  colorId: "amber",
  updatedAt: 1000,
  version: 1,
  elements: [screenA, screenB] as never,
};

function renderStudio() {
  return render(
    <MemoryRouter initialEntries={["/projects/proj-1"]}>
      <Routes>
        <Route path="/projects/:projectId" element={<StudioPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("StudioPage remote sync", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    h.handlers.clear();
    h.fetchProject.mockReset();
    h.requestReconcile.mockReset();
    useProjectsStore.getState().reset();
    useProjectsStore.setState({ projects: [project], status: "ready" });
  });
  afterEach(cleanup);

  it("subscribes once and applies clean remote updates with safe selection fallback", async () => {
    renderStudio();
    await screen.findByTestId("interface-shell");
    const handlers = h.handlers.get("proj-1");
    expect(handlers).toBeDefined();
    act(() => {
      useStudioStore.setState({
        openIds: ["scr-a", "scr-b"],
        activeId: "scr-a",
        selectedId: "scr-a",
        selectedNodeId: null,
        history: ["scr-a", "scr-b"],
        cursor: 0,
        viewport: "mobile",
      });
    });

    const remote: Project = {
      ...project,
      version: 2,
      updatedAt: 2000,
      name: "Portal remote",
      elements: [{ ...screenB, name: "B remote" }] as never,
    };
    h.fetchProject.mockResolvedValueOnce({ ok: true, project: remote });
    await act(async () => {
      await handlers?.onReconcile?.();
    });

    const projects = useProjectsStore.getState();
    expect(projects.projects[0]).toMatchObject({ version: 2, name: "Portal remote" });
    const studio = useStudioStore.getState();
    expect(studio.activeId).toBe("scr-b");
    expect(studio.selectedId).toBe("scr-b");
    expect(studio.openIds).toEqual(["scr-b"]);
    expect(studio.tab).toBe("interface");
    expect(studio.viewport).toBe("mobile");

    // Resource events for the model reconcile authoritatively too.
    h.fetchProject.mockResolvedValueOnce({
      ok: true,
      project: { ...remote, version: 3, name: "Portal v3" },
    });
    await act(async () => {
      await handlers?.onResourceUpdated?.({ resource: "model" });
    });
    expect(useProjectsStore.getState().projects[0]).toMatchObject({ version: 3, name: "Portal v3" });
    expect(h.fetchProject).toHaveBeenCalledTimes(2);
  });

  it("keeps dirty local drafts, records remote versions, and retries after discard", async () => {
    renderStudio();
    await screen.findByTestId("interface-shell");
    const handlers = h.handlers.get("proj-1");

    act(() => {
      useProjectsStore.getState().renameProject("proj-1", "Local draft");
    });
    h.fetchProject.mockResolvedValueOnce({
      ok: true,
      project: { ...project, version: 4, name: "Remote v4" },
    });
    await act(async () => {
      await handlers?.onReconcile?.();
    });

    let projects = useProjectsStore.getState();
    expect(projects.projects[0]).toMatchObject({ version: 1, name: "Local draft" });
    expect(projects.remoteVersion["proj-1"]).toBe(4);
    expect(projects.pending["proj-1"]).toBeDefined();

    act(() => {
      useProjectsStore.getState().cancelProject("proj-1");
    });
    expect(useProjectsStore.getState().pending["proj-1"]).toBeUndefined();
    expect(useProjectsStore.getState().remoteVersion["proj-1"]).toBe(4);
    expect(h.requestReconcile).toHaveBeenCalledWith("proj-1");
  });

  it("surfaces failed reconciliation while preserving the last-known project", async () => {
    renderStudio();
    await screen.findByTestId("interface-shell");
    const handlers = h.handlers.get("proj-1");
    h.fetchProject.mockResolvedValueOnce({ ok: false, message: "Remote read failed." });
    await act(async () => {
      await expect(handlers?.onProjectUpdated?.()).rejects.toThrow("Remote read failed.");
    });
    expect(useProjectsStore.getState().projects[0]).toMatchObject({ version: 1, name: "Portal" });
    expect(useProjectsStore.getState().remoteError["proj-1"]).toBe("Remote read failed.");
  });
});
