import { entitySchema, supportsSchemas } from "./database";
import { entitiesOf } from "./model";
import type { Project } from "./project";

export interface SqlColumn {
  name: string;
  type: string;
  nullable: boolean;
  readOnly: boolean;
}

export interface QueryHistoryEntry {
  id: string;
  projectId: string;
  executedBy: string;
  engine: string;
  schema?: string;
  sql: string;
  readOnly: boolean;
  status: "ok" | "error" | "blocked";
  rowCount: number;
  rowsAffected: number;
  durationMs: number;
  errorMessage?: string;
  createdAt: string;
}

export interface QueryExecutionResult {
  ok: boolean;
  message: string;
  columns: SqlColumn[];
  rows: (string | null)[][];
  rowsAffected: number;
  truncated: boolean;
  durationMs: number;
  commandTag: string;
  history?: QueryHistoryEntry;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function parseSqlColumns(raw: unknown): SqlColumn[] {
  if (!Array.isArray(raw)) return [];
  return raw.flatMap((entry): SqlColumn[] => {
    if (!isRecord(entry) || typeof entry.name !== "string") return [];
    return [{
      name: entry.name,
      type: typeof entry.type === "string" ? entry.type : "text",
      nullable: entry.nullable !== false,
      readOnly: entry.readOnly !== false,
    }];
  });
}

function parseSqlRows(raw: unknown): (string | null)[][] {
  if (!Array.isArray(raw)) return [];
  return raw.flatMap((row): (string | null)[][] => {
    if (!Array.isArray(row)) return [];
    return [row.map((cell) => (cell === null || cell === undefined ? null : String(cell)))];
  });
}

export function parseQueryHistoryEntry(raw: unknown): QueryHistoryEntry | null {
  if (!isRecord(raw)) return null;
  if (
    typeof raw.id !== "string" ||
    typeof raw.projectId !== "string" ||
    typeof raw.sql !== "string" ||
    typeof raw.createdAt !== "string"
  ) {
    return null;
  }
  const status = raw.status === "error" || raw.status === "blocked" ? raw.status : "ok";
  return {
    id: raw.id,
    projectId: raw.projectId,
    executedBy: typeof raw.executedBy === "string" ? raw.executedBy : "",
    engine: typeof raw.engine === "string" ? raw.engine : "",
    schema: typeof raw.schema === "string" && raw.schema ? raw.schema : undefined,
    sql: raw.sql,
    readOnly: raw.readOnly !== false,
    status,
    rowCount: typeof raw.rowCount === "number" ? raw.rowCount : 0,
    rowsAffected: typeof raw.rowsAffected === "number" ? raw.rowsAffected : 0,
    durationMs: typeof raw.durationMs === "number" ? raw.durationMs : 0,
    errorMessage: typeof raw.errorMessage === "string" && raw.errorMessage ? raw.errorMessage : undefined,
    createdAt: raw.createdAt,
  };
}

export function parseQueryHistoryList(raw: unknown): QueryHistoryEntry[] {
  if (!Array.isArray(raw)) return [];
  return raw.map(parseQueryHistoryEntry).filter((entry): entry is QueryHistoryEntry => entry !== null);
}

export function parseQueryExecutionResult(raw: unknown): QueryExecutionResult {
  if (!isRecord(raw)) {
    return {
      ok: false,
      message: "No answer from the backend.",
      columns: [],
      rows: [],
      rowsAffected: 0,
      truncated: false,
      durationMs: 0,
      commandTag: "",
    };
  }
  return {
    ok: raw.ok === true,
    message: typeof raw.message === "string" ? raw.message : "No answer from the backend.",
    columns: parseSqlColumns(raw.columns),
    rows: parseSqlRows(raw.rows),
    rowsAffected: typeof raw.rowsAffected === "number" ? raw.rowsAffected : 0,
    truncated: raw.truncated === true,
    durationMs: typeof raw.durationMs === "number" ? raw.durationMs : 0,
    commandTag: typeof raw.commandTag === "string" ? raw.commandTag : "",
    history: parseQueryHistoryEntry(raw.history) ?? undefined,
  };
}

/** Strips SQL comments (-- and /* * /) and quoted strings/identifiers ('...' and "..."). */
export function stripSqlCommentsAndLiterals(sql: string): string {
  let out = "";
  const n = sql.length;
  for (let i = 0; i < n; ) {
    const ch = sql[i];
    if (ch === "-" && i + 1 < n && sql[i + 1] === "-") {
      out += " ";
      i += 2;
      while (i < n && sql[i] !== "\n") i++;
      continue;
    }
    if (ch === "/" && i + 1 < n && sql[i + 1] === "*") {
      out += " ";
      i += 2;
      while (i + 1 < n && !(sql[i] === "*" && sql[i + 1] === "/")) i++;
      i = i + 1 < n ? i + 2 : n;
      continue;
    }
    if (ch === "'" || ch === '"') {
      const quote = ch;
      out += " ";
      i++;
      while (i < n) {
        if (sql[i] === quote) {
          if (i + 1 < n && sql[i + 1] === quote) {
            i += 2;
            continue;
          }
          i++;
          break;
        }
        i++;
      }
      continue;
    }
    out += ch;
    i++;
  }
  return out;
}

export function detectDestructiveSql(sql: string): string[] {
  const cleaned = stripSqlCommentsAndLiterals(sql);
  const stmts = cleaned.split(";");
  const reasons: string[] = [];
  const add = (reason: string) => {
    if (!reasons.includes(reason)) reasons.push(reason);
  };

  for (const rawStmt of stmts) {
    const s = rawStmt.trim();
    if (!s) continue;
    if (/\bDROP\b/i.test(s)) add("Contains DROP statement");
    if (/\bTRUNCATE\b/i.test(s)) add("Contains TRUNCATE statement");
    if (/\bALTER\b/i.test(s)) add("Contains ALTER statement");
    if (/\bDELETE\b/i.test(s) && !/\bWHERE\b/i.test(s)) add("Contains DELETE without WHERE clause");
    if (/\bUPDATE\b/i.test(s) && /\bSET\b/i.test(s) && !/\bWHERE\b/i.test(s)) {
      add("Contains UPDATE without WHERE clause");
    }
  }
  return reasons;
}

/** Maps modeled tables (`schema.Table` and `Table`) to their columns for CodeMirror SQL autocomplete. */
export function buildSqlSchemaMap(project: Project): Record<string, string[]> {
  const map: Record<string, string[]> = {};
  const hasSchemas = supportsSchemas(project);
  for (const entity of entitiesOf(project.elements)) {
    const cols = ["Id", ...entity.attributes.map((a) => a.name)];
    map[entity.name] = cols;
    if (hasSchemas) {
      const schema = entitySchema(entity, project);
      map[`${schema}.${entity.name}`] = cols;
    }
  }
  return map;
}

function escapeCsvCell(value: string | null): string {
  if (value === null) return "";
  if (/[",\r\n]/.test(value)) {
    return `"${value.replace(/"/g, '""')}"`;
  }
  return value;
}

export function exportRowsToCsv(columns: readonly SqlColumn[], rows: readonly (readonly (string | null)[])[]): string {
  const header = columns.map((c) => escapeCsvCell(c.name)).join(",");
  const body = rows.map((row) => row.map(escapeCsvCell).join(","));
  return [header, ...body].join("\r\n");
}

export function exportRowsToJson(columns: readonly SqlColumn[], rows: readonly (readonly (string | null)[])[]): string {
  const objects = rows.map((row) => {
    const obj: Record<string, string | null> = {};
    columns.forEach((col, idx) => {
      obj[col.name] = row[idx] ?? null;
    });
    return obj;
  });
  return JSON.stringify(objects, null, 2);
}

export function wrapExplainSql(sql: string, engine: string, analyze = false): string {
  const trimmed = sql.trim().replace(/;+\s*$/, "");
  if (!trimmed) return "";
  if (engine === "sqlite") {
    return `EXPLAIN QUERY PLAN ${trimmed}`;
  }
  return analyze ? `EXPLAIN (ANALYZE, BUFFERS) ${trimmed}` : `EXPLAIN ${trimmed}`;
}
