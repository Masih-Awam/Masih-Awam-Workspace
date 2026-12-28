import { beforeEach, describe, expect, it, vi } from "vitest";
import type { DeleteProjectResult, ProjectResult, ProjectsResult } from "../../src/adapters/projects-api";
import type { Project } from "../../src/domain/project";

const fetchProject = vi.fn<(id: string) => Promise<ProjectResult>>();
const fetchProjects = vi.fn<() => Promise<ProjectsResult>>();
const createProjectRequest = vi.fn<(project: Project) => Promise<ProjectResult>>();
const saveProjectRequest = vi.fn<(project: Project, expectedVersion?: number) => Promise<ProjectResult>>();
const deleteProjectRequest = vi.fn<(id: string) => Promise<DeleteProjectResult>>();

vi.mock("@/adapters/projects-api", () => ({
  fetchProject: (id: string) => fetchProject(id),
  fetchProjects: () => fetchProjects(),
  createProjectRequest: (project: Project) => createProjectRequest(project),
  saveProjectRequest: (project: Project, expectedVersion?: number) => saveProjectRequest(project, expectedVersion),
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

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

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

  it("keeps an edit made while Save is in flight and rebases the pending snapshot", async () => {
    const v1: Project = { ...sample, version: 1 };
    const request = deferred<ProjectResult>();
    useProjectsStore.setState({ projects: [v1], status: "ready" });
    useProjectsStore.getState().renameProject(v1.id, "First edit");
    saveProjectRequest.mockReturnValueOnce(request.promise);

    const saving = useProjectsStore.getState().saveProject(v1.id);
    useProjectsStore.getState().renameProject(v1.id, "Edit made during save");
    request.resolve({ ok: true, project: { ...v1, name: "First edit", version: 2 } });
    await saving;

    const state = useProjectsStore.getState();
    expect(state.projects[0]).toMatchObject({ name: "Edit made during save", version: 2 });
    expect(state.pending[v1.id]).toMatchObject({ name: "First edit", version: 2 });
    expect(state.saving).toEqual([]);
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

  it("preserves local edits and pending snapshot on 409 version_conflict", async () => {
    const v1: Project = { ...sample, id: "proj-1", version: 2, name: "Portal" };
    useProjectsStore.setState({ projects: [v1], status: "ready" });
    useProjectsStore.getState().renameProject("proj-1", "Local Draft");

    const conflictMessage = "This project was updated elsewhere. Reload the latest version or overwrite to resolve the conflict.";
    saveProjectRequest.mockResolvedValueOnce({
      ok: false,
      message: conflictMessage,
      status: 409,
      code: "version_conflict",
      conflict: true,
      currentVersion: 5,
    });

    const res = await useProjectsStore.getState().saveProject("proj-1");
    expect(res.ok).toBe(false);
    expect(saveProjectRequest).toHaveBeenCalledWith(expect.objectContaining({ id: "proj-1", name: "Local Draft" }), 2);

    const state = useProjectsStore.getState();
    expect(state.projects[0].name).toBe("Local Draft");
    expect(state.pending["proj-1"]).toBeDefined();
    expect(state.conflicts["proj-1"]).toEqual({ message: conflictMessage, currentVersion: 5 });
    expect(state.saveError["proj-1"]).toBeUndefined();
    expect(state.saving).toEqual([]);

    // Force save fetches latest version and saves local draft on top of it
    fetchProject.mockResolvedValueOnce({ ok: true, project: { ...v1, version: 5, name: "Remote v5" } });
    saveProjectRequest.mockResolvedValueOnce({ ok: true, project: { ...v1, version: 6, name: "Local Draft" } });
    const forced = await useProjectsStore.getState().forceSaveProject("proj-1");
    expect(forced.ok).toBe(true);
    expect(saveProjectRequest).toHaveBeenLastCalledWith(expect.objectContaining({ name: "Local Draft" }), 5);
    expect(useProjectsStore.getState().conflicts["proj-1"]).toBeUndefined();
    expect(useProjectsStore.getState().pending["proj-1"]).toBeUndefined();
    expect(useProjectsStore.getState().projects[0].version).toBe(6);
  });

  it("uses edits made during overwrite's GET and preserves edits made during its PUT", async () => {
    const v1: Project = { ...sample, version: 2 };
    const latestRequest = deferred<ProjectResult>();
    const saveRequest = deferred<ProjectResult>();
    useProjectsStore.setState({ projects: [v1], status: "ready" });
    useProjectsStore.getState().renameProject(v1.id, "Before overwrite");
    fetchProject.mockReturnValueOnce(latestRequest.promise);
    saveProjectRequest.mockReturnValueOnce(saveRequest.promise);

    const forcing = useProjectsStore.getState().forceSaveProject(v1.id);
    useProjectsStore.getState().renameProject(v1.id, "Changed during latest GET");
    latestRequest.resolve({ ok: true, project: { ...v1, version: 5, name: "Remote v5" } });
    await Promise.resolve();
    expect(saveProjectRequest).toHaveBeenCalledWith(expect.objectContaining({ name: "Changed during latest GET" }), 5);
    useProjectsStore.getState().renameProject(v1.id, "Changed during overwrite PUT");
    saveRequest.resolve({ ok: true, project: { ...v1, version: 6, name: "Changed during latest GET" } });
    await forcing;

    expect(useProjectsStore.getState().projects[0]).toMatchObject({ name: "Changed during overwrite PUT", version: 6 });
    expect(useProjectsStore.getState().pending[v1.id]).toMatchObject({ name: "Changed during latest GET", version: 6 });
  });

  it("merges an immediate rename with concurrent edits and does not erase a newer rename", async () => {
    const v1: Project = { ...sample, version: 1 };
    const firstRequest = deferred<ProjectResult>();
    useProjectsStore.setState({ projects: [v1], status: "ready" });
    saveProjectRequest.mockReturnValueOnce(firstRequest.promise);

    const renaming = useProjectsStore.getState().renameProjectImmediately(v1.id, "Saved name");
    useProjectsStore.getState().editProject(v1.id, (project) => ({ ...project, description: "Concurrent note" }));
    firstRequest.resolve({ ok: true, project: { ...v1, name: "Saved name", version: 2 } });
    await renaming;

    expect(useProjectsStore.getState().projects[0]).toMatchObject({ name: "Saved name", description: "Concurrent note", version: 2 });
    expect(useProjectsStore.getState().pending[v1.id]).toMatchObject({ name: "Saved name", version: 2 });

    const secondRequest = deferred<ProjectResult>();
    saveProjectRequest.mockReturnValueOnce(secondRequest.promise);
    const renamingAgain = useProjectsStore.getState().renameProjectImmediately(v1.id, "First rename");
    useProjectsStore.getState().renameProject(v1.id, "User's newer rename");
    secondRequest.resolve({ ok: true, project: { ...v1, name: "First rename", version: 3 } });
    await renamingAgain;
    expect(useProjectsStore.getState().projects[0]).toMatchObject({ name: "User's newer rename", version: 3 });
    expect(useProjectsStore.getState().pending[v1.id]).toMatchObject({ name: "First rename", version: 3 });
  });

  it("refreshes a clean project on remote update without clearing other projects pending state", async () => {
    const p1: Project = { ...sample, id: "proj-1", version: 1, name: "Clean" };
    const p2: Project = { ...sample, id: "proj-2", version: 1, name: "Other" };
    useProjectsStore.setState({ projects: [p1, p2], status: "ready" });
    useProjectsStore.getState().renameProject("proj-2", "Other Dirty");

    // Stale or equal version is ignored
    await useProjectsStore.getState().handleRemoteProjectEvent("proj-1", { type: "updated", version: 1 });
    expect(fetchProject).not.toHaveBeenCalled();

    fetchProject.mockResolvedValueOnce({ ok: true, project: { ...p1, version: 2, name: "Clean v2" } });
    await useProjectsStore.getState().handleRemoteProjectEvent("proj-1", { type: "updated", version: 2 });

    const state = useProjectsStore.getState();
    expect(state.projects.find((p) => p.id === "proj-1")).toMatchObject({ name: "Clean v2", version: 2 });
    expect(state.pending["proj-2"]).toBeDefined();
    expect(state.projects.find((p) => p.id === "proj-2")?.name).toBe("Other Dirty");
  });

  it("preserves dirty edits on remote update and remote delete events", async () => {
    const p1: Project = { ...sample, id: "proj-1", version: 1, name: "Original" };
    const p2: Project = { ...sample, id: "proj-2", version: 1, name: "Other" };
    useProjectsStore.setState({ projects: [p1, p2], status: "ready" });
    useProjectsStore.getState().renameProject("proj-1", "My Dirty Edit");
    useProjectsStore.getState().renameProject("proj-2", "Other Dirty");

    await useProjectsStore.getState().handleRemoteProjectEvent("proj-1", { type: "updated", version: 3 });
    expect(fetchProject).not.toHaveBeenCalled();
    expect(useProjectsStore.getState().projects.find((p) => p.id === "proj-1")?.name).toBe("My Dirty Edit");
    expect(useProjectsStore.getState().remoteVersion["proj-1"]).toBe(3);

    await useProjectsStore.getState().handleRemoteProjectEvent("proj-1", { type: "deleted" });
    expect(useProjectsStore.getState().remoteDeleted["proj-1"]).toBe(true);
    expect(useProjectsStore.getState().projects.find((p) => p.id === "proj-1")?.name).toBe("My Dirty Edit");

    fetchProject.mockResolvedValueOnce({ ok: true, project: { ...p1, version: 3, name: "Server v3" } });
    const reloaded = await useProjectsStore.getState().reloadProject("proj-1");
    expect(reloaded.ok).toBe(true);
    const state = useProjectsStore.getState();
    expect(state.projects.find((p) => p.id === "proj-1")).toMatchObject({ name: "Server v3", version: 3 });
    expect(state.pending["proj-1"]).toBeUndefined();
    expect(state.remoteVersion["proj-1"]).toBeUndefined();
    expect(state.remoteDeleted["proj-1"]).toBeUndefined();
    expect(state.pending["proj-2"]).toBeDefined();
  });

  it("ignores an out-of-order remote GET after a newer revision was already applied", async () => {
    const v1: Project = { ...sample, version: 1, name: "Original" };
    const older = deferred<ProjectResult>();
    const newer = deferred<ProjectResult>();
    useProjectsStore.setState({ projects: [v1], status: "ready" });
    fetchProject.mockReturnValueOnce(older.promise).mockReturnValueOnce(newer.promise);

    const oldEvent = useProjectsStore.getState().handleRemoteProjectEvent(v1.id, { type: "updated", version: 2 });
    const newEvent = useProjectsStore.getState().handleRemoteProjectEvent(v1.id, { type: "updated", version: 3 });
    newer.resolve({ ok: true, project: { ...v1, version: 3, name: "Remote v3" } });
    await newEvent;
    older.resolve({ ok: true, project: { ...v1, version: 2, name: "Remote v2" } });
    await oldEvent;

    expect(useProjectsStore.getState().projects[0]).toMatchObject({ version: 3, name: "Remote v3" });
  });

  it("keeps the old If-Match base when a reload races a later local edit", async () => {
    const v1: Project = { ...sample, version: 1 };
    const reloadRequest = deferred<ProjectResult>();
    useProjectsStore.setState({ projects: [v1], status: "ready" });
    useProjectsStore.getState().renameProject(v1.id, "First draft");
    fetchProject.mockReturnValueOnce(reloadRequest.promise);

    const reloading = useProjectsStore.getState().reloadProject(v1.id);
    useProjectsStore.getState().renameProject(v1.id, "Later local draft");
    reloadRequest.resolve({ ok: true, project: { ...v1, version: 2, name: "Remote v2" } });
    await reloading;

    const afterReload = useProjectsStore.getState();
    expect(afterReload.projects[0]).toMatchObject({ name: "Later local draft", version: 1 });
    expect(afterReload.pending[v1.id]).toMatchObject({ version: 1, name: "Portal" });
    expect(afterReload.remoteVersion[v1.id]).toBe(2);

    saveProjectRequest.mockResolvedValueOnce({ ok: false, message: "Conflict." });
    await useProjectsStore.getState().saveProject(v1.id);
    expect(saveProjectRequest).toHaveBeenLastCalledWith(expect.objectContaining({ name: "Later local draft" }), 1);
  });

  it("retries a stale remote snapshot when a connected version is newer", async () => {
    const v1: Project = { ...sample, version: 1 };
    useProjectsStore.setState({ projects: [v1], status: "ready" });
    fetchProject
      .mockResolvedValueOnce({ ok: true, project: { ...v1, version: 1, name: "Stale response" } })
      .mockResolvedValueOnce({ ok: true, project: { ...v1, version: 2, name: "Fresh connected response" } });

    await useProjectsStore.getState().handleRemoteProjectEvent(v1.id, { type: "updated", version: 2 });
    expect(fetchProject).toHaveBeenCalledTimes(2);
    expect(useProjectsStore.getState().projects[0]).toMatchObject({ version: 2, name: "Fresh connected response" });
  });

  it("does not restore a project deleted while an explicit reload was in flight", async () => {
    const v1: Project = { ...sample, version: 1 };
    const reloadRequest = deferred<ProjectResult>();
    useProjectsStore.setState({ projects: [v1], status: "ready" });
    fetchProject.mockReturnValueOnce(reloadRequest.promise);
    deleteProjectRequest.mockResolvedValueOnce({ ok: true });

    const reloading = useProjectsStore.getState().reloadProject(v1.id);
    await useProjectsStore.getState().deleteProject(v1.id);
    reloadRequest.resolve({ ok: true, project: { ...v1, version: 2 } });
    await reloading;

    expect(useProjectsStore.getState().projects).toEqual([]);
  });

  it("reconciles authoritatively, reports fetch failure, and retries equal versions after failure", async () => {
    const v1: Project = { ...sample, version: 1, name: "Original" };
    useProjectsStore.setState({ projects: [v1], status: "ready" });

    fetchProject.mockResolvedValueOnce({ ok: false, message: "Backend offline." });
    await expect(useProjectsStore.getState().reconcileRemoteProject(v1.id)).rejects.toThrow("Backend offline.");
    expect(useProjectsStore.getState().projects[0]).toMatchObject({ version: 1, name: "Original" });
    expect(useProjectsStore.getState().remoteError[v1.id]).toBe("Backend offline.");
    expect(useProjectsStore.getState().saveError[v1.id]).toBe("Backend offline.");

    // A retry at the same local version must fetch again, not skip as already seen.
    fetchProject.mockResolvedValueOnce({ ok: true, project: { ...v1, version: 2, name: "Remote v2" } });
    await expect(useProjectsStore.getState().reconcileRemoteProject(v1.id)).resolves.toBe("synced");
    const reconciled = useProjectsStore.getState();
    expect(reconciled.projects[0]).toMatchObject({ version: 2, name: "Remote v2" });
    expect(reconciled.remoteError[v1.id]).toBeUndefined();
    expect(reconciled.saveError[v1.id]).toBeUndefined();

    // Equal observed version after a failure still retries through the event path.
    fetchProject.mockResolvedValueOnce({ ok: false, message: "Temporary failure." });
    await expect(useProjectsStore.getState().reconcileRemoteProject(v1.id)).rejects.toThrow("Temporary failure.");
    expect(useProjectsStore.getState().projects[0]).toMatchObject({ version: 2, name: "Remote v2" });
    expect(useProjectsStore.getState().remoteError[v1.id]).toBe("Temporary failure.");

    fetchProject.mockResolvedValueOnce({ ok: true, project: { ...v1, version: 2, name: "Remote v2 normalized" } });
    await expect(useProjectsStore.getState().handleRemoteProjectEvent(v1.id, { type: "updated", version: 2 })).resolves.toBe(
      "synced",
    );
    expect(fetchProject).toHaveBeenCalledTimes(4);
    expect(useProjectsStore.getState().projects[0]).toMatchObject({ version: 2, name: "Remote v2 normalized" });
    expect(useProjectsStore.getState().remoteError[v1.id]).toBeUndefined();
  });

  it("preserves local drafts when a remote reconcile overlaps pending or in-flight edits", async () => {
    const v1: Project = { ...sample, version: 1, name: "Original" };
    const request = deferred<ProjectResult>();
    useProjectsStore.setState({ projects: [v1], status: "ready" });
    fetchProject.mockReturnValueOnce(request.promise);

    const reconciling = useProjectsStore.getState().reconcileRemoteProject(v1.id);
    useProjectsStore.getState().renameProject(v1.id, "Typing while fetching");
    request.resolve({ ok: true, project: { ...v1, version: 3, name: "Remote v3" } });
    await expect(reconciling).resolves.toBe("conflict");

    let state = useProjectsStore.getState();
    expect(state.projects[0]).toMatchObject({ version: 1, name: "Typing while fetching" });
    expect(state.pending[v1.id]).toMatchObject({ version: 1, name: "Original" });
    expect(state.remoteVersion[v1.id]).toBe(3);

    // Another reconcile while dirty keeps the draft and records the newer authoritative version.
    fetchProject.mockResolvedValueOnce({ ok: true, project: { ...v1, version: 4, name: "Remote v4" } });
    await expect(useProjectsStore.getState().reconcileRemoteProject(v1.id)).resolves.toBe("conflict");
    state = useProjectsStore.getState();
    expect(state.projects[0]).toMatchObject({ version: 1, name: "Typing while fetching" });
    expect(state.remoteVersion[v1.id]).toBe(4);
    expect(state.pending[v1.id]).toBeDefined();

    // Failure while dirty keeps the draft and surfaces the error.
    fetchProject.mockResolvedValueOnce({ ok: false, message: "Still offline." });
    await expect(useProjectsStore.getState().reconcileRemoteProject(v1.id)).rejects.toThrow("Still offline.");
    state = useProjectsStore.getState();
    expect(state.projects[0].name).toBe("Typing while fetching");
    expect(state.pending[v1.id]).toBeDefined();
    expect(state.remoteError[v1.id]).toBe("Still offline.");
  });

  it("applies remote snapshots without adding them to local undo history", async () => {
    const v1: Project = { ...sample, version: 1, name: "Original" };
    useProjectsStore.setState({ projects: [v1], status: "ready" });
    useProjectsStore.temporal.getState().clear();

    fetchProject.mockResolvedValueOnce({ ok: true, project: { ...v1, version: 2, name: "Remote v2" } });
    await useProjectsStore.getState().reconcileRemoteProject(v1.id);

    expect(useProjectsStore.getState().projects[0]).toMatchObject({ version: 2, name: "Remote v2" });
    expect(useProjectsStore.temporal.getState().pastStates.length).toBe(0);

    // The store throttles undo snapshots to 500ms to group rapid edits.
    await new Promise((resolve) => setTimeout(resolve, 520));
    useProjectsStore.getState().renameProject(v1.id, "Local edit");
    expect(useProjectsStore.temporal.getState().pastStates.length).toBe(1);

    useProjectsStore.temporal.getState().undo();
    expect(useProjectsStore.getState().projects[0]).toMatchObject({ version: 2, name: "Remote v2" });
  });

  it("reconciles the authorized catalog without wiping pending or saving local projects", async () => {
    const clean: Project = { ...sample, id: "clean", version: 1, name: "Clean" };
    const dirty: Project = { ...sample, id: "dirty", version: 1, name: "Dirty" };
    const saving: Project = { ...sample, id: "saving", version: 1, name: "Saving" };
    const removed: Project = { ...sample, id: "removed", version: 1, name: "Removed" };
    useProjectsStore.setState({ projects: [clean, dirty, saving, removed], status: "ready", saving: ["saving"] });
    useProjectsStore.getState().renameProject("dirty", "Dirty local draft");
    useProjectsStore.temporal.getState().clear();

    const added: Project = { ...sample, id: "added", version: 1, name: "Added remotely" };
    fetchProjects.mockResolvedValueOnce({
      ok: true,
      projects: [
        { ...clean, version: 2, name: "Clean renamed remotely" },
        { ...dirty, version: 5, name: "Dirty remote v5" },
        { ...saving, version: 3, name: "Saving remote v3" },
        added,
      ],
    });

    await expect(useProjectsStore.getState().reconcileCatalog()).resolves.toMatchObject({ ok: true });

    const state = useProjectsStore.getState();
    expect(state.catalogError).toBeNull();
    expect(state.projects.map((project) => project.id).sort()).toEqual(["added", "clean", "dirty", "saving"]);
    expect(state.projects.find((project) => project.id === "clean")).toMatchObject({
      version: 2,
      name: "Clean renamed remotely",
    });
    expect(state.projects.find((project) => project.id === "added")?.name).toBe("Added remotely");
    expect(state.projects.find((project) => project.id === "removed")).toBeUndefined();
    expect(state.projects.find((project) => project.id === "dirty")).toMatchObject({
      version: 1,
      name: "Dirty local draft",
    });
    expect(state.pending["dirty"]).toBeDefined();
    expect(state.remoteVersion["dirty"]).toBe(5);
    expect(state.projects.find((project) => project.id === "saving")).toMatchObject({
      version: 1,
      name: "Saving",
    });
    expect(state.saving).toEqual(["saving"]);
    expect(useProjectsStore.temporal.getState().pastStates.length).toBe(0);

    fetchProjects.mockResolvedValueOnce({ ok: false, message: "Catalog unavailable." });
    await expect(useProjectsStore.getState().reconcileCatalog()).resolves.toEqual({
      ok: false,
      message: "Catalog unavailable.",
    });
    expect(useProjectsStore.getState().catalogError).toBe("Catalog unavailable.");
    expect(useProjectsStore.getState().projects.map((project) => project.id).sort()).toEqual([
      "added",
      "clean",
      "dirty",
      "saving",
    ]);
  });

  it("does not regress newer local state from a stale catalog list or in-flight create", async () => {
    const localNewer: Project = { ...sample, id: "fresh", version: 5, name: "Local save" };
    useProjectsStore.setState({ projects: [localNewer], status: "ready" });

    fetchProjects.mockResolvedValueOnce({
      ok: true,
      projects: [{ ...sample, id: "fresh", version: 4, name: "Stale catalog" }],
    });
    await useProjectsStore.getState().reconcileCatalog();
    expect(useProjectsStore.getState().projects[0]).toMatchObject({
      version: 5,
      name: "Local save",
    });

    const catalogRequest = deferred<ProjectsResult>();
    fetchProjects.mockReturnValueOnce(catalogRequest.promise);
    const reconciling = useProjectsStore.getState().reconcileCatalog();
    const created: Project = { ...sample, id: "created-during-sync", version: 1, name: "Created" };
    createProjectRequest.mockResolvedValueOnce({ ok: true, project: created });
    await useProjectsStore.getState().createProject({
      name: "Created",
      description: "",
      kind: "frontend",
      stackId: "react",
      colorId: "amber",
    });
    catalogRequest.resolve({ ok: true, projects: [localNewer] });
    await reconciling;
    expect(useProjectsStore.getState().projects.some((project) => project.id === created.id)).toBe(true);
  });
});
