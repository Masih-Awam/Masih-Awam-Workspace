import { beforeEach, describe, expect, it, vi } from "vitest";
import type { DeleteProjectResult, ProjectResult, ProjectsResult } from "../../src/adapters/projects-api";
import type { Project } from "../../src/domain/project";

const fetchProjects = vi.fn<() => Promise<ProjectsResult>>();
const createProjectRequest = vi.fn<(project: Project) => Promise<ProjectResult>>();
const saveProjectRequest = vi.fn<(project: Project) => Promise<ProjectResult>>();
const deleteProjectRequest = vi.fn<(id: string) => Promise<DeleteProjectResult>>();

vi.mock("@/adapters/projects-api", () => ({
  fetchProjects: () => fetchProjects(),
  createProjectRequest: (project: Project) => createProjectRequest(project),
  saveProjectRequest: (project: Project) => saveProjectRequest(project),
  deleteProjectRequest: (id: string) => deleteProjectRequest(id),
}));

const setItem = vi.fn();
vi.stubGlobal("localStorage", { setItem, getItem: () => null, removeItem: vi.fn() });
vi.stubGlobal("sessionStorage", { setItem, getItem: () => null, removeItem: vi.fn() });

const { useProjectsStore } = await import("../../src/store/projects-store");

const sample: Project = {
  id: "proj-1",
  name: "Portal",
  description: "",
  kind: "frontend",
  stackId: "react",
  colorId: "amber",
  updatedAt: 1000,
  elements: [],
};

beforeEach(() => {
  vi.clearAllMocks();
  useProjectsStore.getState().reset();
});

describe("projects store", () => {
  it("loads empty list from backend and coalesces concurrent loads", async () => {
    fetchProjects.mockResolvedValue({ ok: true, projects: [] });
    await Promise.all([useProjectsStore.getState().load(), useProjectsStore.getState().load()]);
    expect(fetchProjects).toHaveBeenCalledTimes(1);
    expect(useProjectsStore.getState()).toMatchObject({ status: "ready", projects: [], error: null });
  });

  it("handles load failure and recovers on retry", async () => {
    fetchProjects.mockResolvedValueOnce({ ok: false, message: "Cannot reach backend." });
    await useProjectsStore.getState().load();
    expect(useProjectsStore.getState()).toMatchObject({ status: "error", error: "Cannot reach backend." });

    fetchProjects.mockResolvedValueOnce({ ok: true, projects: [sample] });
    await useProjectsStore.getState().load(true);
    const loaded = useProjectsStore.getState();
    expect(loaded).toMatchObject({ status: "ready", error: null });
    expect(loaded.projects).toHaveLength(1);
    expect(loaded.projects[0]).toMatchObject({ id: sample.id, name: sample.name });
    expect(loaded.projects[0].elements.some((e) => e.kind === "designTokens")).toBe(true);
  });

  it("creates, edits with pending snapshot, saves, and keeps pending on save failure", async () => {
    createProjectRequest.mockImplementation(async (project) => ({ ok: true, project }));
    const created = await useProjectsStore.getState().createProject({
      name: "Portal",
      description: "",
      kind: "frontend",
      stackId: "react",
      colorId: "amber",
    });
    expect(created.ok).toBe(true);
    if (!created.ok) return;

    useProjectsStore.getState().renameProject(created.project.id, "Portal v2");
    expect(useProjectsStore.getState().pending[created.project.id]).toBeDefined();

    saveProjectRequest.mockResolvedValueOnce({ ok: false, message: "Save failed." });
    const fail = await useProjectsStore.getState().saveProject(created.project.id);
    expect(fail).toEqual({ ok: false, message: "Save failed." });
    expect(useProjectsStore.getState().pending[created.project.id]).toBeDefined();
    expect(useProjectsStore.getState().saveError[created.project.id]).toBe("Save failed.");

    saveProjectRequest.mockImplementationOnce(async (project) => ({ ok: true, project }));
    const ok = await useProjectsStore.getState().saveProject(created.project.id);
    expect(ok.ok).toBe(true);
    expect(useProjectsStore.getState().pending[created.project.id]).toBeUndefined();
    expect(useProjectsStore.getState().saveError[created.project.id]).toBeUndefined();
  });

  it("cancels edits back to saved snapshot", () => {
    useProjectsStore.setState({ projects: [sample], status: "ready" });
    useProjectsStore.getState().renameProject("proj-1", "Temp");
    expect(useProjectsStore.getState().projects[0].name).toBe("Temp");
    useProjectsStore.getState().cancelProject("proj-1");
    expect(useProjectsStore.getState().projects[0].name).toBe("Portal");
    expect(useProjectsStore.getState().pending["proj-1"]).toBeUndefined();
  });

  it("renames immediately and deletes when not imported", async () => {
    const dbProject: Project = { ...sample, id: "db-1", kind: "database", stackId: "postgres" };
    const apiProject: Project = {
      ...sample,
      id: "be-1",
      kind: "backend",
      stackId: "nodejs",
      imports: [{ projectId: "db-1", entityId: "t1" }],
    };
    useProjectsStore.setState({ projects: [dbProject, apiProject], status: "ready" });

    const blocked = await useProjectsStore.getState().deleteProject("db-1");
    expect(blocked.ok).toBe(false);
    expect(deleteProjectRequest).not.toHaveBeenCalled();

    saveProjectRequest.mockResolvedValueOnce({ ok: true, project: { ...apiProject, name: "API v2" } });
    const renamed = await useProjectsStore.getState().renameProjectImmediately("be-1", "API v2");
    expect(renamed.ok).toBe(true);
    expect(useProjectsStore.getState().projects.find((p) => p.id === "be-1")?.name).toBe("API v2");

    deleteProjectRequest.mockResolvedValueOnce({ ok: true });
    const deleted = await useProjectsStore.getState().deleteProject("be-1");
    expect(deleted).toEqual({ ok: true });
    expect(useProjectsStore.getState().projects.map((p) => p.id)).toEqual(["db-1"]);
  });

  it("never writes projects to web storage", async () => {
    fetchProjects.mockResolvedValue({ ok: true, projects: [sample] });
    saveProjectRequest.mockResolvedValue({ ok: true, project: sample });
    await useProjectsStore.getState().load();
    useProjectsStore.getState().renameProject("proj-1", "Updated");
    await useProjectsStore.getState().saveProject("proj-1");
    expect(setItem).not.toHaveBeenCalled();
  });

  it("manages schemas and schema-scoped tables for PostgreSQL projects", () => {
    const pgProj: Project = {
      ...sample,
      id: "pg-1",
      kind: "database",
      stackId: "postgres",
      database: { engine: "postgres", host: "shared-postgres", port: 5432, database: "shared", username: "postgres", ssl: { mode: "disable", files: {}, trustServerCertificate: false, hostNameInCertificate: "", serverDn: "" } },
      schemas: ["public"],
    };
    useProjectsStore.setState({ projects: [pgProj], status: "ready" });

    expect(useProjectsStore.getState().addSchema("pg-1", "billing")).toBeNull();
    expect(useProjectsStore.getState().addSchema("pg-1", "billing")).toContain("already exists");

    const table = useProjectsStore.getState().addElement("pg-1", "entity", undefined, undefined, "billing");
    expect(table?.kind).toBe("entity");
    if (table?.kind === "entity") expect(table.schema).toBe("billing");

    expect(useProjectsStore.getState().renameSchema("pg-1", "billing", "finance")).toBeNull();
    const renamedTable = useProjectsStore.getState().projects[0].elements.find((e) => e.id === table?.id);
    if (renamedTable?.kind === "entity") expect(renamedTable.schema).toBe("finance");

    useProjectsStore.getState().syncSchemas("pg-1", ["public", "analytics"]);
    expect(useProjectsStore.getState().projects[0].schemas).toEqual(["public", "finance", "analytics"]);

    expect(useProjectsStore.getState().deleteSchema("pg-1", "finance")).toEqual([]);
    expect(useProjectsStore.getState().projects[0].elements.some((e) => e.id === table?.id)).toBe(false);

    expect(useProjectsStore.getState().deleteSchema("pg-1", "public")).toEqual([]);
    expect(useProjectsStore.getState().projects[0].schemas).toEqual(["analytics"]);
  });
});
