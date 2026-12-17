import { beforeEach, describe, expect, it, vi } from "vitest";
import type { DataBody, DataCall } from "../../src/adapters/data-api";
import type { ConnectionInfo, DataAnswer } from "../../src/domain/data";
import type { ApplyOutcome } from "../../src/domain/database-apply";

const fetchConnection = vi.fn<(id: string) => Promise<DataCall<ConnectionInfo>>>();
const callData = vi.fn<(id: string, body: DataBody) => Promise<DataCall<DataAnswer>>>();
const applyTables = vi.fn<(id: string, tables: unknown, dryRun: boolean, schema?: string) => Promise<DataCall<ApplyOutcome>>>();
vi.mock("@/adapters/data-api", () => ({
  fetchConnection: (id: string) => fetchConnection(id),
  callData: (id: string, body: DataBody) => callData(id, body),
  applyTables: (id: string, tables: unknown, dryRun: boolean, schema?: string) => applyTables(id, tables, dryRun, schema),
}));

// Rows come from the database every time: nothing may be written to web storage.
const setItem = vi.fn();
vi.stubGlobal("localStorage", { setItem, getItem: () => null, removeItem: vi.fn() });
vi.stubGlobal("sessionStorage", { setItem, getItem: () => null, removeItem: vi.fn() });

const { useDataStore } = await import("../../src/store/data-store");

const info: ConnectionInfo = { engine: "postgres", host: "shared-postgres", port: 5432, database: "shared", username: "postgres", schema: "public", hasPassword: true };
const columns = [
  { name: "Id", type: "bigint", nullable: false, readOnly: true },
  { name: "Name", type: "text", nullable: false, readOnly: false },
];
const answer = (over: Partial<DataAnswer["data"]> = {}, rest: Partial<DataAnswer> = {}): DataCall<DataAnswer> => ({
  ok: true,
  value: { ok: true, message: "", id: "", data: { exists: true, writable: true, columns, rows: [["1", "Peru"]], total: 1, ...over }, ...rest },
});
const problem = (p: "no-connection" | "not-installed" | "sandbox", message = "x"): DataCall<never> => ({ ok: false, problem: p, message });

beforeEach(() => {
  vi.clearAllMocks();
  fetchConnection.mockResolvedValue({ ok: true, value: info });
  callData.mockResolvedValue(answer());
  useDataStore.setState({ projectId: null, table: null, phase: "loading", message: null, engine: "", busy: false, notice: null });
});

describe("opening a table", () => {
  it("checks the connection, then the table, then loads the first page", async () => {
    await useDataStore.getState().open("shared-data", "Country");
    expect(fetchConnection).toHaveBeenCalledWith("shared-data");
    expect(callData.mock.calls.map(([, body]) => body.action)).toEqual(["table", "list"]);
    expect(callData.mock.calls[1][1]).toMatchObject({ table: "Country", limit: 50, offset: 0, search: "", sort: "", desc: false });
    expect(useDataStore.getState()).toMatchObject({ phase: "ready", engine: "postgres", busy: false });
    expect(useDataStore.getState().data.rows).toEqual([["1", "Peru"]]);
  });

  it("stops at a project without a saved connection", async () => {
    fetchConnection.mockResolvedValue(problem("no-connection", "Save a connection."));
    await useDataStore.getState().open("p", "T");
    expect(useDataStore.getState()).toMatchObject({ phase: "no-connection", message: "Save a connection.", busy: false });
    expect(callData).not.toHaveBeenCalled();
  });

  it("offers to install a connector that is missing, remembering the engine", async () => {
    callData.mockResolvedValueOnce(problem("not-installed", "Install it."));
    await useDataStore.getState().open("p", "T");
    expect(useDataStore.getState()).toMatchObject({ phase: "not-installed", engine: "postgres" });
  });

  it("shows that the sandbox is down", async () => {
    fetchConnection.mockResolvedValue(problem("sandbox", "Not running."));
    await useDataStore.getState().open("p", "T");
    expect(useDataStore.getState()).toMatchObject({ phase: "sandbox", message: "Not running." });
  });

  it("recognises a table that is not in the database yet, without trying to list it", async () => {
    callData.mockResolvedValueOnce(answer({ exists: false, columns: [], rows: [] }));
    await useDataStore.getState().open("p", "T");
    expect(useDataStore.getState().phase).toBe("missing-table");
    expect(callData).toHaveBeenCalledTimes(1);
  });

  it("shows the database's own refusal", async () => {
    callData.mockResolvedValueOnce(answer()).mockResolvedValueOnce({ ok: true, value: { ok: false, message: "The rows could not be read.", id: "", data: { exists: true, writable: false, columns: [], rows: [], total: 0 } } });
    await useDataStore.getState().open("p", "T");
    expect(useDataStore.getState()).toMatchObject({ phase: "failed", message: "The rows could not be read." });
  });

  it("drops a slow answer that belongs to a table that is no longer open", async () => {
    let release: (value: DataCall<ConnectionInfo>) => void = () => {};
    fetchConnection.mockReturnValueOnce(new Promise((resolve) => (release = resolve)));
    const slow = useDataStore.getState().open("p", "Slow");
    await useDataStore.getState().open("p", "Fast");
    release({ ok: true, value: info });
    await slow;
    expect(useDataStore.getState().table).toBe("Fast");
    expect(callData.mock.calls.every(([, body]) => body.table === "Fast")).toBe(true);
  });
});

describe("searching, sorting and paging", () => {
  beforeEach(async () => {
    await useDataStore.getState().open("p", "Country");
    callData.mockClear();
  });
  const last = () => callData.mock.calls.at(-1)![1];

  it("searches from the first page", async () => {
    await useDataStore.getState().goTo(50);
    await useDataStore.getState().search("pe");
    expect(last()).toMatchObject({ action: "list", search: "pe", offset: 0 });
  });
  it("sorts by a heading, and back to the table's order on the third click", async () => {
    await useDataStore.getState().toggleSort("Name");
    expect(last()).toMatchObject({ sort: "Name", desc: false });
    await useDataStore.getState().toggleSort("Name");
    expect(last()).toMatchObject({ sort: "Name", desc: true });
    await useDataStore.getState().toggleSort("Name");
    expect(last()).toMatchObject({ sort: "", desc: false });
  });
  it("pages, never below the first page, and reloads current query", async () => {
    await useDataStore.getState().goTo(50);
    expect(last().offset).toBe(50);
    await useDataStore.getState().reload();
    expect(last().offset).toBe(50);
    await useDataStore.getState().goTo(-50);
    expect(last().offset).toBe(0);
  });
  it("keeps the search while sorting and paging", async () => {
    await useDataStore.getState().search("pe");
    await useDataStore.getState().goTo(50);
    expect(last()).toMatchObject({ search: "pe", offset: 50 });
    await useDataStore.getState().toggleSort("Name");
    expect(last()).toMatchObject({ search: "pe", sort: "Name", offset: 0 });
  });
});

describe("changing rows", () => {
  beforeEach(async () => {
    await useDataStore.getState().open("p", "Country");
    callData.mockClear();
  });

  it("inserts, updates and deletes, then reloads the rows from the database", async () => {
    callData.mockResolvedValue(answer());
    expect(await useDataStore.getState().insert({ Name: "Chile" })).toBe(true);
    expect(await useDataStore.getState().update("1", { Name: "Peru!" })).toBe(true);
    expect(await useDataStore.getState().remove("1")).toBe(true);
    expect(callData.mock.calls.map(([, body]) => body.action)).toEqual(["insert", "list", "update", "list", "delete", "list"]);
    expect(callData.mock.calls[0][1]).toMatchObject({ table: "Country", values: { Name: "Chile" } });
    expect(callData.mock.calls[2][1]).toMatchObject({ id: "1", values: { Name: "Peru!" } });
  });

  it("shows the database's reason when a change is refused, and does not reload", async () => {
    callData.mockResolvedValueOnce({ ok: true, value: { ok: false, message: '"Name" is required.', id: "", data: { exists: false, writable: false, columns: [], rows: [], total: 0 } } });
    expect(await useDataStore.getState().insert({})).toBe(false);
    expect(useDataStore.getState()).toMatchObject({ notice: '"Name" is required.', busy: false });
    expect(callData).toHaveBeenCalledTimes(1);
  });

  it("shows why a change could not be made at all", async () => {
    callData.mockResolvedValueOnce(problem("sandbox", "The sandbox is not running."));
    expect(await useDataStore.getState().remove("1")).toBe(false);
    expect(useDataStore.getState().notice).toBe("The sandbox is not running.");
  });

  it("clears an old notice when the next change starts", async () => {
    useDataStore.setState({ notice: "old" });
    callData.mockResolvedValue(answer());
    await useDataStore.getState().insert({ Name: "x" });
    expect(useDataStore.getState().notice).toBeNull();
  });
});

describe("creating tables", () => {
  const outcome = (over: Partial<ApplyOutcome> = {}): DataCall<ApplyOutcome> => ({ ok: true, value: { ok: true, applied: false, message: "1 table will be created.", statements: [], ...over } });

  beforeEach(async () => {
    callData.mockResolvedValueOnce(answer({ exists: false, columns: [], rows: [] }));
    await useDataStore.getState().open("p", "Country");
    callData.mockClear();
    callData.mockResolvedValue(answer());
  });

  it("previews without reloading anything", async () => {
    applyTables.mockResolvedValue(outcome());
    const result = await useDataStore.getState().createTables([{ name: "Country", columns: [] }], true);
    expect(result.ok).toBe(true);
    expect(applyTables).toHaveBeenCalledWith("p", [{ name: "Country", columns: [] }], true, undefined);
    expect(callData).not.toHaveBeenCalled();
    expect(useDataStore.getState().phase).toBe("missing-table");
  });

  it("creates for real and then shows the new table's rows", async () => {
    applyTables.mockResolvedValue(outcome({ applied: true, message: "Created 1 table." }));
    const result = await useDataStore.getState().createTables([{ name: "Country", columns: [] }], false);
    expect(result.applied).toBe(true);
    expect(useDataStore.getState().phase).toBe("ready");
  });

  it("reports a failure without pretending it worked", async () => {
    applyTables.mockResolvedValue({ ok: false, problem: "sandbox", message: "The sandbox is not running." });
    const result = await useDataStore.getState().createTables([], false);
    expect(result).toMatchObject({ ok: false, applied: false, message: "The sandbox is not running." });
    expect(useDataStore.getState().busy).toBe(false);
  });
});

describe("storage", () => {
  it("never writes anything to web storage", async () => {
    await useDataStore.getState().open("p", "Country");
    await useDataStore.getState().insert({ Name: "x" });
    expect(setItem).not.toHaveBeenCalled();
  });
});
