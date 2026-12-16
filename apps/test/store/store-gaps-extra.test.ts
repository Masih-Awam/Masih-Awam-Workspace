import { beforeEach, describe, expect, it, vi } from "vitest";

const { mockFetchConnection, mockCallData, mockApplyTables, mockGetCandidate, mockDeleteCandidate } = vi.hoisted(() => ({
  mockFetchConnection: vi.fn(),
  mockCallData: vi.fn(),
  mockApplyTables: vi.fn(),
  mockGetCandidate: vi.fn(),
  mockDeleteCandidate: vi.fn(),
}));

vi.mock("@/adapters/data-api", () => ({
  fetchConnection: mockFetchConnection,
  callData: mockCallData,
  applyTables: mockApplyTables,
}));

vi.mock("@/adapters/assistant-candidates-api", () => ({
  getCandidate: mockGetCandidate,
  deleteCandidate: mockDeleteCandidate,
}));

import { useDataStore } from "@/store/data-store";
import { projectSyncActions } from "@/store/assistant-project-sync";
import {
  discardExactCandidate,
  discardRetainedCandidate,
  loadRetainedModel,
} from "@/store/assistant-candidate";
import { useProjectsStore } from "@/store/projects-store";
import { saveActiveConversationId, saveActiveProject, type AssistantState } from "@/store/assistant-store-helpers";

describe("data-store extra coverage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useDataStore.setState({
      projectId: null,
      schema: "",
      table: null,
      phase: "loading",
      message: null,
      engine: "",
      data: { exists: false, writable: false, columns: [], rows: [], total: 0 },
      query: { search: "", sort: "", limit: 50, offset: 0 } as never,
      busy: false,
      notice: null,
    });
  });

  it("handles open stale seq, table errors, list helpers, and createTables", async () => {
    // createTables when no projectId
    expect(await useDataStore.getState().createTables([], true)).toEqual({
      ok: false,
      applied: false,
      message: "No project is open.",
      statements: [],
    });

    // open: !connection.ok, !call.ok, !call.value.ok, !exists
    mockFetchConnection.mockResolvedValueOnce({ ok: false, problem: "failed", message: "no conn" });
    await useDataStore.getState().open("p1", "Users", "public");
    expect(useDataStore.getState().phase).toBe("failed");

    mockFetchConnection.mockResolvedValueOnce({ ok: true, value: { engine: "sqlite" } });
    mockCallData.mockResolvedValueOnce({ ok: false, problem: "failed", message: "net err" });
    await useDataStore.getState().open("p1", "Users");
    expect(useDataStore.getState().message).toBe("net err");

    mockFetchConnection.mockResolvedValueOnce({ ok: true, value: { engine: "sqlite" } });
    mockCallData.mockResolvedValueOnce({ ok: true, value: { ok: false, message: "bad table" } });
    await useDataStore.getState().open("p1", "Users");
    expect(useDataStore.getState().message).toBe("bad table");

    // Stale seq on open
    let resolveConn!: (v: unknown) => void;
    mockFetchConnection.mockImplementationOnce(
      () => new Promise((r) => { resolveConn = r; }),
    );
    const firstOpen = useDataStore.getState().open("p1", "Users");
    mockFetchConnection.mockResolvedValueOnce({ ok: false, problem: "failed", message: "second" });
    await useDataStore.getState().open("p2", "Orders");
    resolveConn({ ok: true, value: { engine: "pg" } });
    await firstOpen;
    expect(useDataStore.getState().projectId).toBe("p2");

    // Successful open + reload/search/toggleSort/goTo
    mockFetchConnection.mockResolvedValueOnce({ ok: true, value: { engine: "sqlite" } });
    mockCallData
      .mockResolvedValueOnce({ ok: true, value: { ok: true, data: { exists: true, columns: [], rows: [], total: 0, limit: 50, offset: 0 } } })
      .mockResolvedValue({ ok: true, value: { ok: true, data: { columns: [], rows: [], total: 10, limit: 50, offset: 0 } } });
    await useDataStore.getState().open("p1", "Users", "public");
    await useDataStore.getState().reload();
    await useDataStore.getState().search("alice");
    await useDataStore.getState().toggleSort("Name");
    await useDataStore.getState().goTo(-10);

    // createTables: !call.ok and applied: true
    mockApplyTables.mockResolvedValueOnce({ ok: false, message: "apply err" });
    expect(await useDataStore.getState().createTables([], false)).toMatchObject({
      ok: false,
      message: "apply err",
    });

    mockApplyTables.mockResolvedValueOnce({
      ok: true,
      value: { ok: true, applied: true, message: "done", statements: [] },
    });
    mockFetchConnection.mockResolvedValueOnce({ ok: true, value: { engine: "sqlite" } });
    mockCallData.mockResolvedValueOnce({ ok: true, value: { ok: true, data: { exists: false, columns: [], rows: [], total: 0, limit: 50, offset: 0 } } });
    expect(
      await useDataStore.getState().createTables([{ name: "Users", schema: "other", attributes: [] }] as never, false),
    ).toMatchObject({ ok: true, applied: true });
  });
});

describe("assistant-project-sync extra coverage", () => {
  beforeEach(() => {
    saveActiveProject(null);
    saveActiveConversationId(null);
  });

  it("handles setProject, toggleReferenceProject, syncRouteProject, and clearDeletedProject", () => {
    let state = {
      project: null,
      activeId: null,
      mode: "chat",
      referenceProjects: [{ id: "p2", name: "Two", kind: "backend" }],
      messages: [],
    } as unknown as AssistantState;
    const set = (partial: Partial<AssistantState>) => {
      state = { ...state, ...partial };
    };
    const get = () => state;
    const actions = projectSyncActions(set, get);
    state = { ...state, ...actions };

    // setProject when activeId is null
    actions.setProject({ id: "p2", name: "Two", kind: "backend" });
    expect(state.project?.id).toBe("p2");
    expect(state.referenceProjects).toEqual([]);

    // setProject ignored when activeId !== null && project !== null
    state.activeId = "c1";
    actions.setProject({ id: "p3", name: "Three", kind: "frontend" });
    expect(state.project?.id).toBe("p2");

    // toggleReferenceProject ignores bound project, adds and removes other
    actions.toggleReferenceProject({ id: "p2", name: "Two", kind: "backend" });
    actions.toggleReferenceProject({ id: "p3", name: "Three", kind: "frontend" });
    expect(state.referenceProjects).toHaveLength(1);
    actions.toggleReferenceProject({ id: "p3", name: "Three", kind: "frontend" });
    expect(state.referenceProjects).toHaveLength(0);

    // syncRouteProject same id with name change, then different id, then null
    actions.syncRouteProject({ id: "p2", name: "Two Renamed", kind: "backend" });
    expect(state.project?.name).toBe("Two Renamed");
    actions.syncRouteProject({ id: "p3", name: "Three", kind: "frontend" });
    expect(state.project?.id).toBe("p3");

    // clearDeletedProject on reference project and bound project
    actions.toggleReferenceProject({ id: "p4", name: "Four", kind: "backend" });
    actions.clearDeletedProject("p4");
    expect(state.referenceProjects).toHaveLength(0);
    actions.clearDeletedProject("p3");
    expect(state.project).toBeNull();
    // syncRouteProject(null) early return when already clean
    actions.syncRouteProject(null);
  });
});

describe("assistant-candidate extra coverage", () => {
  beforeEach(() => vi.clearAllMocks());

  it("handles loadRetainedModel and discard error/success paths", async () => {
    mockGetCandidate.mockRejectedValueOnce(new Error("read fail"));
    expect(await loadRetainedModel("p1")).toMatchObject({ kind: "unavailable" });

    mockGetCandidate.mockResolvedValueOnce(null);
    expect(await loadRetainedModel("p1")).toEqual({ kind: "none" });

    mockGetCandidate.mockResolvedValueOnce({ id: "c1", digest: "d1", stale: true, payload: "{}" });
    expect(await loadRetainedModel("p1")).toMatchObject({ kind: "stale" });

    mockGetCandidate.mockResolvedValueOnce({
      id: "c1",
      digest: "d1",
      stale: false,
      scope: "other",
      payload: "{bad json",
    });
    expect(await loadRetainedModel("p1")).toEqual({
      kind: "unavailable",
      reason: "The retained candidate payload is not valid JSON.",
    });

    mockDeleteCandidate.mockRejectedValueOnce(new Error("del fail"));
    expect(await discardExactCandidate("p1", { id: "c1", digest: "d1" })).toContain("del fail");

    mockGetCandidate.mockRejectedValueOnce(new Error("get fail"));
    expect(await discardRetainedCandidate("p1")).toContain("get fail");
  });
});

describe("projects-store extra coverage", () => {
  it("handles concurrent saveProject guard, missing project save, and deleteSchema blocker", async () => {
    useProjectsStore.setState({
      projects: [
        {
          id: "db1",
          name: "DB1",
          kind: "database",
          database: { engine: "postgres" },
          schemas: ["sales"],
          elements: [
            { id: "t1", kind: "entity", name: "Order", schema: "sales", attributes: [], x: 0, y: 0 } as never,
          ],
        } as never,
        {
          id: "be1",
          name: "BE1",
          kind: "backend",
          imports: [{ projectId: "db1", entityId: "t1" }],
          elements: [],
        } as never,
      ],
      saving: ["db1"],
    });

    expect(await useProjectsStore.getState().saveProject("db1")).toEqual({
      ok: false,
      message: "Save is already in progress.",
    });
    expect(await useProjectsStore.getState().saveProject("missing")).toEqual({
      ok: false,
      message: "Project not found.",
    });
    expect(useProjectsStore.getState().deleteSchema("db1", "sales")).toEqual(["BE1"]);
  });
});
