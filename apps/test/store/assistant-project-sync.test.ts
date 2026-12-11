import { beforeEach, describe, expect, it, vi } from "vitest";
import * as assistantApi from "@/adapters/assistant-api";
import { createProject } from "@/domain/factories";
import { readActiveProject } from "@/store/assistant-store-helpers";
import { useAssistantStore } from "@/store/assistant-store";
import { useProjectsStore } from "@/store/projects-store";

function installWindowStub() {
  const store = new Map<string, string>();
  const storage = {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => void store.set(k, v),
    removeItem: (k: string) => void store.delete(k),
    clear: () => store.clear(),
  };
  Object.defineProperty(globalThis, "window", {
    configurable: true,
    value: { location: { pathname: "/projects" }, localStorage: storage },
  });
  Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: storage,
  });
}

function setPathname(pathname: string) {
  Object.defineProperty(window, "location", {
    configurable: true,
    value: { ...window.location, pathname },
  });
}

describe("assistant project sync", () => {
  beforeEach(() => {
    installWindowStub();
    useProjectsStore.getState().reset();
    useAssistantStore.getState().syncRouteProject(null);
    setPathname("/projects");
    vi.restoreAllMocks();
  });

  it("returns no project on /projects even with stale localStorage, and restores matching project on refresh", () => {
    localStorage.setItem(
      "mawam_active_project",
      JSON.stringify({ id: "proj-a", name: "Alpha", kind: "frontend" }),
    );

    setPathname("/projects");
    expect(readActiveProject()).toBeNull();

    setPathname("/projects/proj-b");
    expect(readActiveProject()).toBeNull();

    setPathname("/projects/proj-a");
    expect(readActiveProject()).toEqual({ id: "proj-a", name: "Alpha", kind: "frontend" });
  });

  it("preserves conversation on metadata update, resets on project switch or leaving project", () => {
    const store = useAssistantStore.getState();

    store.syncRouteProject({ id: "proj-a", name: "Alpha", kind: "frontend" });
    expect(useAssistantStore.getState().project).toEqual({ id: "proj-a", name: "Alpha", kind: "frontend" });

    useAssistantStore.setState({ activeId: "conv-1" });
    store.syncRouteProject({ id: "proj-a", name: "Alpha Renamed", kind: "frontend" });
    expect(useAssistantStore.getState().activeId).toBe("conv-1");
    expect(useAssistantStore.getState().project?.name).toBe("Alpha Renamed");

    store.syncRouteProject({ id: "proj-b", name: "Beta", kind: "backend" });
    expect(useAssistantStore.getState().project).toEqual({ id: "proj-b", name: "Beta", kind: "backend" });
    expect(useAssistantStore.getState().activeId).toBeNull();

    store.syncRouteProject(null);
    expect(useAssistantStore.getState().project).toBeNull();
    expect(useAssistantStore.getState().activeId).toBeNull();
  });

  it("never auto-opens conversations without a bound project, and only auto-opens matching project conversations", async () => {
    const convA = {
      id: "conv-a",
      app: "workspace" as const,
      title: "Alpha chat",
      createdAt: "2026-12-10T00:00:00Z",
      updatedAt: "2026-12-10T00:00:00Z",
      running: true,
      context: { mode: "chat" as const, project: { source: "workspace" as const, id: "proj-a", name: "Alpha" } },
    };
    const convB = {
      ...convA,
      id: "conv-b",
      title: "Beta chat",
      context: { mode: "chat" as const, project: { source: "workspace" as const, id: "proj-b", name: "Beta" } },
    };

    vi.spyOn(assistantApi, "fetchConversations").mockResolvedValue([convB, convA]);
    const fetchConvSpy = vi.spyOn(assistantApi, "fetchConversation").mockResolvedValue({
      messages: [],
      running: false,
    });
    vi.spyOn(assistantApi, "fetchSpec").mockRejectedValue(new assistantApi.AssistantError(404, "not_found", "No spec"));

    await useAssistantStore.getState().loadConversations();
    expect(fetchConvSpy).not.toHaveBeenCalled();

    useAssistantStore.getState().syncRouteProject({ id: "proj-a", name: "Alpha", kind: "frontend" });
    await useAssistantStore.getState().loadConversations();
    expect(fetchConvSpy).toHaveBeenCalledWith("conv-a");
  });

  it("resets back to no project when the active project is deleted from projects store", () => {
    const projA = createProject({ name: "Alpha", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const projB = createProject({ name: "Beta", description: "", kind: "backend", stackId: "nestjs", colorId: "amber" });
    useProjectsStore.setState({ projects: [projA, projB], status: "ready" });

    useAssistantStore.getState().syncRouteProject({ id: projA.id, name: projA.name, kind: projA.kind });
    useAssistantStore.getState().toggleReferenceProject({ id: projB.id, name: projB.name, kind: projB.kind });
    expect(useAssistantStore.getState().project?.id).toBe(projA.id);
    expect(useAssistantStore.getState().referenceProjects).toHaveLength(1);

    // Deleting reference project removes it from referenceProjects.
    useProjectsStore.setState({ projects: [projA] });
    expect(useAssistantStore.getState().referenceProjects).toHaveLength(0);
    expect(useAssistantStore.getState().project?.id).toBe(projA.id);

    // Deleting active project resets assistant back to no project.
    useProjectsStore.setState({ projects: [] });
    expect(useAssistantStore.getState().project).toBeNull();
  });

  it("binds a project chosen from the list without opening it, and a different choice starts a clean conversation", () => {
    const store = useAssistantStore;
    store.getState().syncRouteProject({ id: "p1", name: "Shop", kind: "frontend" });
    expect(store.getState().project?.id).toBe("p1");
    store.setState({ activeId: "conv-1", messages: [{ role: "user", content: "hi" } as never] });
    store.getState().syncRouteProject({ id: "p2", name: "Api", kind: "backend" });
    expect(store.getState().project?.id).toBe("p2");
    expect(store.getState().activeId).toBeNull();
    expect(store.getState().messages).toEqual([]);
  });
});
