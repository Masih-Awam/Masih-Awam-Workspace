import type { Attribute } from "./model";

/** A column of a real table, as the database reports it. */
export interface DataColumn {
  name: string;
  type: string;
  nullable: boolean;
  /** Filled in by the database (identity, auto number) or of a type that cannot be edited as text. */
  readOnly: boolean;
}

/** Rows hold text; null is a NULL in the database. */
export type DataRow = (string | null)[];

export interface TableData {
  exists: boolean;
  /** False for a table without an Id column: its rows can be read but not changed. */
  writable: boolean;
  columns: DataColumn[];
  rows: DataRow[];
  total: number;
}

/** Who a project's saved database connection points at. It never carries a password. */
export interface ConnectionInfo {
  engine: string;
  host: string;
  port: number;
  database: string;
  username: string;
  schema: string;
  hasPassword: boolean;
}

export const PAGE_SIZE = 50;

export interface DataQuery {
  offset: number;
  search: string;
  sort: string;
  desc: boolean;
}

export const FIRST_PAGE: DataQuery = { offset: 0, search: "", sort: "", desc: false };

function record(value: unknown): Record<string, unknown> | null {
  return typeof value === "object" && value !== null && !Array.isArray(value) ? (value as Record<string, unknown>) : null;
}

export function parseConnectionInfo(value: unknown): ConnectionInfo | null {
  const body = record(value);
  if (!body || typeof body.engine !== "string" || typeof body.database !== "string") return null;
  return {
    engine: body.engine,
    host: typeof body.host === "string" ? body.host : "",
    port: typeof body.port === "number" ? body.port : 0,
    database: body.database,
    username: typeof body.username === "string" ? body.username : "",
    schema: typeof body.schema === "string" ? body.schema : "",
    hasPassword: body.hasPassword === true,
  };
}

/** What a data call answered: whether it worked, what to tell the user, and whatever it returned. */
export interface DataAnswer {
  ok: boolean;
  message: string;
  data: TableData;
  /** The Id of a row that was just inserted. */
  id: string;
}

function parseColumns(value: unknown): DataColumn[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((entry): DataColumn[] => {
    const column = record(entry);
    if (!column || typeof column.name !== "string" || typeof column.type !== "string") return [];
    return [{ name: column.name, type: column.type, nullable: column.nullable === true, readOnly: column.readOnly === true }];
  });
}

/** Reads the backend's answer to a data call. Anything unexpected is a refusal, never a success. */
export function parseDataAnswer(value: unknown): DataAnswer {
  const empty: TableData = { exists: false, writable: false, columns: [], rows: [], total: 0 };
  const body = record(value);
  if (!body) return { ok: false, message: "No answer from the backend.", data: empty, id: "" };
  const columns = parseColumns(body.columns);
  const rows = Array.isArray(body.rows)
    ? body.rows.flatMap((row): DataRow[] =>
        Array.isArray(row) ? [row.map((cell) => (typeof cell === "string" ? cell : null))] : [],
      )
    : [];
  return {
    ok: body.ok === true,
    message: typeof body.message === "string" ? body.message : "",
    id: typeof body.id === "string" ? body.id : "",
    data: {
      exists: body.exists === true,
      writable: body.writable === true,
      columns,
      rows,
      total: typeof body.total === "number" ? body.total : 0,
    },
  };
}

/** Why a data call could not be answered, and what the Data view should show for it. */
export type DataProblem = "no-connection" | "not-installed" | "sandbox" | "session" | "failed";

export function dataProblem(status: number, code: string): DataProblem {
  if (status === 401) return "session";
  if (status === 409 && code === "no_connection") return "no-connection";
  if (status === 409) return "not-installed";
  if (status === 503) return "sandbox";
  return "failed";
}

export const PROBLEM_MESSAGES: Record<DataProblem, string> = {
  "no-connection": "This project has no saved database connection. Open Database in Properties, enter the password and save.",
  "not-installed": "The connector for this database is not installed. Open Database in Properties and install it.",
  sandbox: "The sandbox is unavailable. Check `mawam doctor` or restart the Workspace CLI server.",
  session: "Your session has expired. Sign in again.",
  failed: "Cannot reach the backend. Check that it is running.",
};

/** The table the model describes against the table the database has, by column name. The Id column is the database's own. */
export function columnDrift(model: readonly Attribute[], real: readonly DataColumn[]): { missing: string[]; extra: string[] } {
  const modelNames = model.map((attribute) => attribute.name);
  const realNames = real.map((column) => column.name).filter((name) => name !== "Id");
  return {
    missing: modelNames.filter((name) => !realNames.includes(name)),
    extra: realNames.filter((name) => !modelNames.includes(name)),
  };
}

export function pageRange(query: DataQuery, shown: number, total: number): string {
  if (total === 0 || shown === 0) return "No rows";
  return `${query.offset + 1}-${query.offset + shown} of ${total}`;
}

/** The next sort for a clicked column heading: ascending, then descending, then the table's own order. */
export function nextSort(query: DataQuery, column: string): Pick<DataQuery, "sort" | "desc"> {
  if (query.sort !== column) return { sort: column, desc: false };
  return query.desc ? { sort: "", desc: false } : { sort: column, desc: true };
}

/** A row as column name to text, for the columns that can be written. */
export function writableValues(columns: readonly DataColumn[], row: DataRow): Record<string, string> {
  const values: Record<string, string> = {};
  columns.forEach((column, index) => {
    if (!column.readOnly) values[column.name] = row[index] ?? "";
  });
  return values;
}
