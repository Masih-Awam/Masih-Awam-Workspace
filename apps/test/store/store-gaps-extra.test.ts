import { beforeEach, describe, expect, it, vi } from "vitest";

const { mockFetchConnection, mockCallData, mockApplyTables } = vi.hoisted(() => ({
  mockFetchConnection: vi.fn(),
  mockCallData: vi.fn(),
  mockApplyTables: vi.fn(),
}));

vi.mock("@/adapters/data-api", () => ({
  fetchConnection: mockFetchConnection,
  callData: mockCallData,
  applyTables: mockApplyTables,
}));

import { useDataStore } from "@/store/data-store";
import { useProjectsStore } from "@/shared/state/projects-store";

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
