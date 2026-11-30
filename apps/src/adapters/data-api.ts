import { schemaOf, testPayload, type DbConnection } from "@/domain/database";
import {
  dataProblem,
  parseConnectionInfo,
  parseDataAnswer,
  PROBLEM_MESSAGES,
  type ConnectionInfo,
  type DataAnswer,
  type DataProblem,
} from "@/domain/data";
import { parseApplyOutcome, type ApplyOutcome, type ApplyTable } from "@/domain/database-apply";

/** A call either answered, or could not be made for a reason the Data view explains. */
export type DataCall<T> = { ok: true; value: T } | { ok: false; problem: DataProblem; message: string };

const JSON_HEADERS = { "Content-Type": "application/json" };

async function failure(response: Response): Promise<DataCall<never>> {
  let code = "";
  try {
    code = ((await response.json()) as { error?: string }).error ?? "";
  } catch {
    // An answer without a body still has a status.
  }
  const problem = dataProblem(response.status, code);
  return { ok: false, problem, message: PROBLEM_MESSAGES[problem] };
}

const unreachable: DataCall<never> = { ok: false, problem: "failed", message: PROBLEM_MESSAGES.failed };

const project = (id: string) => `/api/projects/${encodeURIComponent(id)}`;

/**
 * Saves a project's connection in the sandbox, encrypted. The password goes in and never comes back. Leaving the
 * password blank keeps the saved one while the connection still points at the same server.
 */
export async function saveConnection(projectId: string, connection: DbConnection, password: string): Promise<DataCall<ConnectionInfo>> {
  try {
    const response = await fetch(`${project(projectId)}/connection`, {
      method: "PUT",
      headers: JSON_HEADERS,
      body: JSON.stringify({ ...testPayload(connection, password), schema: schemaOf(connection) }),
    });
    if (!response.ok) return await failure(response);
    const info = parseConnectionInfo(await response.json());
    return info ? { ok: true, value: info } : unreachable;
  } catch {
    return unreachable;
  }
}

export async function fetchConnection(projectId: string): Promise<DataCall<ConnectionInfo>> {
  try {
    const response = await fetch(`${project(projectId)}/connection`, { cache: "no-store" });
    if (!response.ok) return await failure(response);
    const info = parseConnectionInfo(await response.json());
    return info ? { ok: true, value: info } : unreachable;
  } catch {
    return unreachable;
  }
}

/** Forgets a project's saved connection. Best effort: a project that is gone should not wait for it. */
export async function forgetConnection(projectId: string): Promise<void> {
  try {
    await fetch(`${project(projectId)}/connection`, { method: "DELETE", headers: JSON_HEADERS, body: "{}" });
  } catch {
    // Nothing to do: the sandbox keeps an unused encrypted file at worst.
  }
}

export interface DataBody {
  action: "table" | "list" | "insert" | "update" | "delete" | "apply";
  table?: string;
  limit?: number;
  offset?: number;
  search?: string;
  sort?: string;
  desc?: boolean;
  values?: Record<string, string>;
  id?: string;
  tables?: readonly ApplyTable[];
  dryRun?: boolean;
}

async function post(projectId: string, body: DataBody): Promise<DataCall<unknown>> {
  try {
    const response = await fetch(`${project(projectId)}/data`, { method: "POST", headers: JSON_HEADERS, body: JSON.stringify(body) });
    if (!response.ok) return await failure(response);
    return { ok: true, value: await response.json() };
  } catch {
    return unreachable;
  }
}

/** One operation on the project's real database, with its saved connection. The browser never sends credentials or SQL. */
export async function callData(projectId: string, body: DataBody): Promise<DataCall<DataAnswer>> {
  const call = await post(projectId, body);
  return call.ok ? { ok: true, value: parseDataAnswer(call.value) } : call;
}

/** Previews (dryRun) or creates the tables that are not in the database yet. The backend builds the SQL from the table model. */
export async function applyTables(projectId: string, tables: readonly ApplyTable[], dryRun: boolean): Promise<DataCall<ApplyOutcome>> {
  const call = await post(projectId, { action: "apply", tables, dryRun });
  return call.ok ? { ok: true, value: parseApplyOutcome(call.value) } : call;
}
