import { create } from "zustand";
import { applyTables, callData, fetchConnection, type DataBody } from "@/adapters/data-api";
import { FIRST_PAGE, nextSort, PAGE_SIZE, type DataProblem, type DataQuery, type TableData } from "@/domain/data";
import type { ApplyOutcome, ApplyTable } from "@/domain/database-apply";

/** What the Data view of the open table can show. */
export type DataPhase = "loading" | DataProblem | "missing-table" | "ready";

const NO_DATA: TableData = { exists: false, writable: false, columns: [], rows: [], total: 0 };

interface DataState {
  projectId: string | null;
  schema: string;
  table: string | null;
  phase: DataPhase;
  /** Why the view is not ready: the explanation of the problem. */
  message: string | null;
  /** The engine of the project's saved connection, so the view can offer to install its connector. */
  engine: string;
  data: TableData;
  query: DataQuery;
  busy: boolean;
  /** The outcome of the last row change, shown above the rows. */
  notice: string | null;
  open: (projectId: string, table: string, schema?: string) => Promise<void>;
  reload: () => Promise<void>;
  search: (text: string) => Promise<void>;
  toggleSort: (column: string) => Promise<void>;
  goTo: (offset: number) => Promise<void>;
  insert: (values: Record<string, string>) => Promise<boolean>;
  update: (id: string, values: Record<string, string>) => Promise<boolean>;
  remove: (id: string) => Promise<boolean>;
  /** Previews (dryRun) or creates the tables that are not in the database yet. */
  createTables: (tables: readonly ApplyTable[], dryRun: boolean) => Promise<ApplyOutcome>;
}

// Only the answer to the latest request may change the view: a slow answer to an older one is dropped.
let latest = 0;

// Nothing is persisted: every row comes from the database each time, and the only credential is the HttpOnly cookie.
export const useDataStore = create<DataState>()((set, get) => {
  const list = async (query: DataQuery): Promise<void> => {
    const { projectId, schema, table } = get();
    if (!projectId || !table) return;
    const seq = ++latest;
    set({ busy: true });
    const call = await callData(projectId, {
      action: "list",
      ...(schema ? { schema } : {}),
      table,
      limit: PAGE_SIZE,
      offset: query.offset,
      search: query.search,
      sort: query.sort,
      desc: query.desc,
    });
    if (seq !== latest) return;
    if (!call.ok) return void set({ phase: call.problem, message: call.message, busy: false });
    if (!call.value.ok) return void set({ phase: "failed", message: call.value.message, busy: false });
    set({ phase: "ready", message: null, data: call.value.data, query, busy: false });
  };

  const change = async (body: DataBody): Promise<boolean> => {
    const { projectId, schema, table, query } = get();
    if (!projectId || !table) return false;
    set({ busy: true, notice: null });
    const call = await callData(projectId, { ...body, ...(schema ? { schema } : {}), table });
    if (!call.ok) {
      set({ busy: false, notice: call.message });
      return false;
    }
    if (!call.value.ok) {
      set({ busy: false, notice: call.value.message });
      return false;
    }
    await list(query);
    return true;
  };

  return {
    projectId: null,
    schema: "",
    table: null,
    phase: "loading",
    message: null,
    engine: "",
    data: NO_DATA,
    query: FIRST_PAGE,
    busy: false,
    notice: null,

    open: async (projectId, table, schema = "") => {
      const seq = ++latest;
      set({ projectId, schema, table, phase: "loading", message: null, data: NO_DATA, query: FIRST_PAGE, busy: true, notice: null });
      const connection = await fetchConnection(projectId);
      if (seq !== latest) return;
      if (!connection.ok) return void set({ phase: connection.problem, message: connection.message, busy: false });
      set({ engine: connection.value.engine });
      const call = await callData(projectId, { action: "table", ...(schema ? { schema } : {}), table });
      if (seq !== latest) return;
      if (!call.ok) return void set({ phase: call.problem, message: call.message, busy: false });
      if (!call.value.ok) return void set({ phase: "failed", message: call.value.message, busy: false });
      if (!call.value.data.exists) return void set({ phase: "missing-table", message: null, data: call.value.data, busy: false });
      await list(FIRST_PAGE);
    },

    reload: () => list(get().query),
    search: (text) => list({ ...get().query, search: text, offset: 0 }),
    toggleSort: (column) => list({ ...get().query, ...nextSort(get().query, column), offset: 0 }),
    goTo: (offset) => list({ ...get().query, offset: Math.max(0, offset) }),

    insert: (values) => change({ action: "insert", values }),
    update: (id, values) => change({ action: "update", id, values }),
    remove: (id) => change({ action: "delete", id }),

    createTables: async (tables, dryRun) => {
      const { projectId, schema } = get();
      const failed = (message: string): ApplyOutcome => ({ ok: false, applied: false, message, statements: [] });
      if (!projectId) return failed("No project is open.");
      set({ busy: true });
      const filtered = schema ? tables.filter((t) => (t.schema || "public") === schema) : tables;
      const call = await applyTables(projectId, filtered, dryRun, schema || undefined);
      set({ busy: false });
      if (!call.ok) return failed(call.message);
      // The table that was missing exists now: show its rows.
      if (call.value.applied) await get().open(projectId, get().table ?? "", schema);
      return call.value;
    },
  };
});
