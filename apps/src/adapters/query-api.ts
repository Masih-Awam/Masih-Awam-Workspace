import { projectFailureMessage } from "@/domain/projects-api";
import {
  parseQueryExecutionResult,
  parseQueryHistoryList,
  type QueryExecutionResult,
  type QueryHistoryEntry,
} from "@/domain/sql-query";

export type ExecuteQueryCallResult =
  | { ok: true; result: QueryExecutionResult }
  | { ok: false; confirmationRequired?: boolean; reasons?: string[]; message: string };

export type QueryHistoryCallResult =
  | { ok: true; items: QueryHistoryEntry[] }
  | { ok: false; message: string };

export type ClearQueryHistoryCallResult = { ok: true } | { ok: false; message: string };

const JSON_HEADERS = { "Content-Type": "application/json" };

async function readJson(response: Response): Promise<Record<string, unknown>> {
  try {
    const data = await response.json();
    return typeof data === "object" && data !== null ? (data as Record<string, unknown>) : {};
  } catch {
    return {};
  }
}

export async function executeQueryApi(
  projectId: string,
  payload: {
    sql: string;
    schema?: string;
    readOnly: boolean;
    maxRows: number;
    confirmDestructive: boolean;
  },
): Promise<ExecuteQueryCallResult> {
  try {
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/query`, {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(payload),
    });
    const body = await readJson(response);
    if (!response.ok) {
      const code = typeof body.error === "string" ? body.error : "";
      if (code === "confirmation_required") {
        const reasons = Array.isArray(body.reasons)
          ? body.reasons.filter((r): r is string => typeof r === "string")
          : ["Destructive SQL statement"];
        return {
          ok: false,
          confirmationRequired: true,
          reasons,
          message: "Confirm destructive SQL execution.",
        };
      }
      if (code === "no_connection") {
        return { ok: false, message: "Save the project's database connection first before running queries." };
      }
      if (code === "not_installed") {
        return { ok: false, message: "Install the database connector first before running queries." };
      }
      if (code === "empty_sql") {
        return { ok: false, message: "SQL query is empty." };
      }
      return { ok: false, message: projectFailureMessage(response.status, code) };
    }
    return { ok: true, result: parseQueryExecutionResult(body) };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}

export async function fetchQueryHistoryApi(projectId: string): Promise<QueryHistoryCallResult> {
  try {
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/query/history`, {
      cache: "no-store",
    });
    if (!response.ok) {
      const body = await readJson(response);
      const code = typeof body.error === "string" ? body.error : "";
      return { ok: false, message: projectFailureMessage(response.status, code) };
    }
    return { ok: true, items: parseQueryHistoryList(await response.json()) };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}

export async function clearQueryHistoryApi(projectId: string): Promise<ClearQueryHistoryCallResult> {
  try {
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/query/history`, {
      method: "DELETE",
      headers: JSON_HEADERS,
    });
    if (!response.ok) {
      const body = await readJson(response);
      const code = typeof body.error === "string" ? body.error : "";
      return { ok: false, message: projectFailureMessage(response.status, code) };
    }
    return { ok: true };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}
