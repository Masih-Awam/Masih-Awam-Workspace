import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Project } from "@/domain/project";
import { defaultConnection } from "@/domain/database";

const mocks = vi.hoisted(() => ({
  fetchProject: vi.fn(),
  fetchProjects: vi.fn(),
  createProjectRequest: vi.fn(),
  saveProjectRequest: vi.fn(),
  deleteProjectRequest: vi.fn(),
  compileFrontendModel: vi.fn(() => ({ elements: [], folders: [], problems: ["fe-prob"] })),
  compileBackendModel: vi.fn(() => ({ elements: [], folders: [], problems: ["be-prob"] })),
}));

vi.mock("@/adapters/projects-api", () => ({
  fetchProject: mocks.fetchProject,
  fetchProjects: mocks.fetchProjects,
  createProjectRequest: mocks.createProjectRequest,
  saveProjectRequest: mocks.saveProjectRequest,
  deleteProjectRequest: mocks.deleteProjectRequest,
}));

vi.mock("@/domain/frontend-model", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/domain/frontend-model")>();
  return { ...actual, compileFrontendModel: mocks.compileFrontendModel };
});

vi.mock("@/domain/backend-model", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/domain/backend-model")>();
  return { ...actual, compileBackendModel: mocks.compileBackendModel };
});

import { useProjectsStore } from "@/shared/state/projects-store";

const dbProj: Project = {
  id: "db-1",
  name: "CoreDB",
  description: "",
  kind: "database",
  stackId: "postgres",
  colorId: "amber",
  updatedAt: 1000,
  elements: [
    { id: "ent-1", kind: "entity", name: "User", attributes: [], deleteMode: "hard" } as never,
  ],
};

const beProj: Project = {
  id: "be-1",
  name: "CoreAPI",
  description: "",
  kind: "backend",
  stackId: "nodejs",
  colorId: "amber",
  updatedAt: 1000,
  elements: [
    { id: "svc-1", kind: "service", name: "AuthSvc", protocol: "rest", operations: [] } as never,
    { id: "ent-2", kind: "entity", name: "Order", attributes: [], deleteMode: "hard" } as never,
  ],
};

const feProj: Project = {
  id: "fe-1",
  name: "WebApp",
  description: "",
  kind: "frontend",
  stackId: "react",
  colorId: "amber",
  updatedAt: 1000,
  elements: [
    { id: "scr-1", kind: "screen", name: "Home", route: "/", widgets: [] } as never,
    { id: "act-1", kind: "clientAction", name: "OnLoad", ownerId: "scr-1", nodes: [] } as never,
  ],
};

describe("useProjectsStore extra coverage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useProjectsStore.setState({
      projects: [dbProj, beProj, feProj],
      pending: {},
      saveError: {},
    });
  });

  it("manages database, redis, designSystem, imports, and serviceImports", () => {
    const s = useProjectsStore.getState();
    s.setDatabase("db-1", defaultConnection("postgres"));
    s.setRedis("be-1", { enabled: true, host: " ", port: 6380 });
    s.setRedis("be-1", { enabled: false });
    s.setDesignSystem("fe-1", "ds-1");

    const updated = useProjectsStore.getState().projects;
    expect(updated.find((p) => p.id === "be-1")?.redis).toBeUndefined();
    expect(updated.find((p) => p.id === "fe-1")?.designSystemId).toBe("ds-1");

    // Table imports
    const imp = { projectId: "db-1", entityId: "ent-1", name: "User" };
    s.addImport("be-1", imp);
    s.addImport("be-1", imp); // duplicate no-op
    s.addImport("missing", imp); // missing target no-op
    expect(useProjectsStore.getState().projects.find((p) => p.id === "be-1")?.imports).toHaveLength(1);
    expect(s.removeImport("missing", imp)).toEqual([]);
    expect(s.removeImport("be-1", imp)).toEqual([]);
    expect(useProjectsStore.getState().projects.find((p) => p.id === "be-1")?.imports).toEqual([]);

    // Service imports
    const svcImp = { projectId: "be-1", serviceId: "svc-1", name: "AuthSvc" };
    s.addServiceImport("fe-1", svcImp);
    s.addServiceImport("fe-1", svcImp); // duplicate no-op
    s.addServiceImport("be-1", svcImp); // self-import no-op
    expect(useProjectsStore.getState().projects.find((p) => p.id === "fe-1")?.serviceImports).toHaveLength(1);
    expect(s.removeServiceImport("missing", svcImp)).toEqual([]);
    expect(s.removeServiceImport("fe-1", svcImp)).toEqual([]);
    expect(useProjectsStore.getState().projects.find((p) => p.id === "fe-1")?.serviceImports).toEqual([]);
  });

  it("manages folders, elements, test suites, schemas, compiled models, and stylesheets", () => {
    const s = useProjectsStore.getState();
    expect(s.addFolder("missing", "logic")).toBeNull();
    const folder = s.addFolder("be-1", "repository");
    expect(folder).not.toBeNull();
    s.renameFolder("be-1", folder!.id, "Renamed");
    s.moveElement("be-1", "ent-2", folder!.id);
    s.moveElement("be-1", "missing-el", folder!.id);
    s.moveImport("be-1", { projectId: "db-1", entityId: "ent-1" }, folder!.id);
    s.deleteFolder("be-1", folder!.id);

    expect(s.addTestSuite("missing", { id: "ts-1" } as never)).toBeNull();
    expect(s.addTestSuite("be-1", { id: "ts-1", kind: "testSuite", name: "Suite" } as never)).not.toBeNull();

    s.setEntitySchema("be-1", "ent-2", "analytics");
    s.setEntitySchema("be-1", "ent-2", "analytics"); // already in schemas

    s.replaceProject({ ...feProj, name: "Replaced" });
    expect(useProjectsStore.getState().projects.find((p) => p.id === "fe-1")?.name).toBe("Replaced");

    expect(s.applyFrontendModel("missing", {} as never)).toEqual([]);
    expect(s.applyFrontendModel("fe-1", {} as never)).toEqual(["fe-prob"]);
    expect(s.applyBackendModel("missing", {} as never)).toEqual([]);
    expect(s.applyBackendModel("be-1", {} as never)).toEqual(["be-prob"]);

    s.commitCompiledProject("fe-1", {
      elements: feProj.elements,
      folders: [],
      fontStylesheets: ["https://fonts.example/a.css"],
      prototypeCss: ".a{}",
      motionScript: "console.log(1)",
    });
    s.addFontStylesheets("fe-1", []);
    s.addFontStylesheets("fe-1", ["https://fonts.example/b.css"]);
    s.setPrototypeCss("fe-1", "");
    s.setMotionScript("fe-1", "");

    s.renameElement("fe-1", "scr-1", "Landing");
    s.updateElement("fe-1", "scr-1", (el) => ({ ...el, name: "Landing2" }));
    s.deleteElement("fe-1", "scr-1"); // also deletes owned clientAction act-1
    expect(useProjectsStore.getState().projects.find((p) => p.id === "fe-1")?.elements).toEqual([]);
  });
});
