import type { DataColumn } from "@/domain/data";
import type { QueryExecutionRequest, QueryExecutionResult, QueryExecutor } from "@/domain/run";

interface QueryApiResponse {
  ok?: boolean;
  message?: string;
  columns?: DataColumn[];
  rows?: (string | null)[][];
  rowsAffected?: number;
  truncated?: boolean;
  durationMs?: number;
  error?: string;
}

function rowsToObjects(columns: readonly DataColumn[], rows: readonly (readonly (string | null)[])[]): Record<string, unknown>[] {
  return rows.map((cells) => {
    const obj: Record<string, unknown> = {};
    columns.forEach((col, index) => {
      const cell = cells[index] ?? null;
      if (cell !== null && /bool/i.test(col.type) && (cell === "True" || cell === "False" || cell === "true" || cell === "false")) {
        obj[col.name] = cell === "True" || cell === "true";
      } else {
        obj[col.name] = cell;
      }
    });
    return obj;
  });
}

/**
 * Executes a parameterized Aggregate or raw SQL query against the target project's database
 * via `/api/v1/projects/:id/query`. Credentials never leave the Sandbox.
 */
export const executeQuery: QueryExecutor = async (req: QueryExecutionRequest): Promise<QueryExecutionResult> => {
  try {
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(req.targetProjectId)}/query`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      signal: req.signal,
      body: JSON.stringify({
        sql: req.sql,
        params: req.params,
        ...(req.schema ? { schema: req.schema } : {}),
        readOnly: req.readOnly,
        ...(req.maxRows ? { maxRows: req.maxRows } : {}),
        confirmDestructive: false,
        recordHistory: false,
      }),
    });
    const data = (await response.json().catch(() => null)) as QueryApiResponse | null;
    if (!response.ok || !data?.ok) {
      return { ok: false, message: data?.message || data?.error || `Database query failed (HTTP ${response.status}).` };
    }
    const cols = data.columns ?? [];
    const rawRows = data.rows ?? [];
    const rows = rowsToObjects(cols, rawRows);
    return {
      ok: true,
      rows,
      count: rows.length,
      rowsAffected: data.rowsAffected ?? 0,
      truncated: Boolean(data.truncated),
      durationMs: data.durationMs ?? 0,
    };
  } catch (err) {
    return { ok: false, message: err instanceof Error ? err.message : "Database query failed." };
  }
};
