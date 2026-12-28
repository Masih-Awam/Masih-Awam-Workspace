import {
  parseDependencyOperation,
  parseDependencyOperations,
  type ApiProblem,
  type DependencyAction,
  type DependencyKind,
  type DependencyOperation,
} from "@/domain/dependencies";

const JSON_HEADERS = { "Content-Type": "application/json" };
const NETWORK_PROBLEM: ApiProblem = {
  status: 0,
  code: "network_error",
  message: "Could not reach the backend server.",
  remediation: "Check that the Workspace server is running, then retry.",
  retryable: true,
};

export async function readApiProblem(response: Response): Promise<ApiProblem> {
  let body: Record<string, unknown> = {};
  try {
    const parsed: unknown = await response.json();
    if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
      body = parsed as Record<string, unknown>;
    }
  } catch {
    // Keep a safe status-derived message when a non-JSON proxy response is returned.
  }
  const code =
    (typeof body.code === "string" && body.code) ||
    (typeof body.error === "string" && body.error) ||
    (response.status === 401 ? "unauthenticated" : "request_failed");
  const message =
    (typeof body.detail === "string" && body.detail) ||
    (typeof body.message === "string" && body.message) ||
    (typeof body.title === "string" && body.title) ||
    (response.status === 401 ? "Your session has expired. Sign in again." : "The dependency request failed.");
  return {
    status: response.status,
    code,
    message,
    ...(typeof body.remediation === "string" ? { remediation: body.remediation } : {}),
    ...(typeof body.retryable === "boolean" ? { retryable: body.retryable } : {}),
    ...(typeof body.phase === "string" ? { phase: body.phase } : {}),
    ...(typeof body.operationId === "string" ? { operationId: body.operationId } : {}),
  };
}

export function apiProblemMessage(problem: ApiProblem): string {
  if (problem.status === 401) return "Your session has expired. Sign in again.";
  else if (problem.status === 503) return "The sandbox is unavailable. Check `mawam doctor` or restart the Workspace server.";
  const base = problem.message || "The dependency request failed.";
  return problem.remediation ? `${base} ${problem.remediation}` : base;
}

export type OperationResult =
  | { ok: true; operation: DependencyOperation }
  | { ok: false; problem: ApiProblem; message: string };

async function parseOperationResponse(response: Response): Promise<OperationResult> {
  if (!response.ok) {
    const problem = await readApiProblem(response);
    return { ok: false, problem, message: apiProblemMessage(problem) };
  }
  const parsed = parseDependencyOperation(await response.json().catch(() => null));
  if (!parsed) {
    const problem: ApiProblem = { status: 502, code: "invalid_response", message: "The backend returned an invalid dependency operation." };
    return { ok: false, problem, message: apiProblemMessage(problem) };
  }
  return { ok: true, operation: parsed };
}

export async function fetchDependencyOperations(
  opts: { kind?: DependencyKind; targetId?: string; limit?: number } = {},
  signal?: AbortSignal,
): Promise<{ ok: true; operations: DependencyOperation[] } | { ok: false; problem: ApiProblem; message: string }> {
  const params = new URLSearchParams();
  if (opts.kind) params.set("kind", opts.kind);
  if (opts.targetId) params.set("targetId", opts.targetId);
  if (opts.limit) params.set("limit", String(opts.limit));
  const qs = params.toString();
  try {
    const response = await fetch(`/api/v1/dependencies/operations${qs ? `?${qs}` : ""}`, {
      cache: "no-store",
      signal,
    });
    if (!response.ok) {
      const problem = await readApiProblem(response);
      return { ok: false, problem, message: apiProblemMessage(problem) };
    }
    const raw: unknown = await response.json().catch(() => null);
    if (!Array.isArray(raw)) {
      const problem: ApiProblem = { status: 502, code: "invalid_response", message: "The backend returned an invalid operation list." };
      return { ok: false, problem, message: apiProblemMessage(problem) };
    }
    return { ok: true, operations: parseDependencyOperations(raw) };
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") {
      return { ok: false, problem: { ...NETWORK_PROBLEM, code: "aborted" }, message: "Request canceled." };
    }
    return { ok: false, problem: NETWORK_PROBLEM, message: apiProblemMessage(NETWORK_PROBLEM) };
  }
}

export async function fetchDependencyOperation(
  id: string,
  after = 0,
  signal?: AbortSignal,
): Promise<OperationResult> {
  try {
    const response = await fetch(
      `/api/v1/dependencies/operations/${encodeURIComponent(id)}${after > 0 ? `?after=${after}` : ""}`,
      { cache: "no-store", signal },
    );
    return parseOperationResponse(response);
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") {
      return { ok: false, problem: { ...NETWORK_PROBLEM, code: "aborted" }, message: "Request canceled." };
    }
    return { ok: false, problem: NETWORK_PROBLEM, message: apiProblemMessage(NETWORK_PROBLEM) };
  }
}

export async function startDependencyOperation(
  request: { kind: DependencyKind; targetId: string; action: DependencyAction; profiles?: string[] },
  signal?: AbortSignal,
): Promise<OperationResult> {
  try {
    const response = await fetch("/api/v1/dependencies/operations", {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(request),
      signal,
    });
    return parseOperationResponse(response);
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") {
      return { ok: false, problem: { ...NETWORK_PROBLEM, code: "aborted" }, message: "Request canceled." };
    }
    return { ok: false, problem: NETWORK_PROBLEM, message: apiProblemMessage(NETWORK_PROBLEM) };
  }
}

export async function retryDependencyOperation(id: string, signal?: AbortSignal): Promise<OperationResult> {
  try {
    const response = await fetch(`/api/v1/dependencies/operations/${encodeURIComponent(id)}/retry`, {
      method: "POST",
      headers: JSON_HEADERS,
      body: "{}",
      signal,
    });
    return parseOperationResponse(response);
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") {
      return { ok: false, problem: { ...NETWORK_PROBLEM, code: "aborted" }, message: "Request canceled." };
    }
    return { ok: false, problem: NETWORK_PROBLEM, message: apiProblemMessage(NETWORK_PROBLEM) };
  }
}

export interface ToolchainsInventoryResult {
  ok: true;
  items: import("@/adapters/codegen-api").ToolchainItem[];
}
interface ToolchainsInventoryError {
  ok: false;
  message: string;
  code?: string;
  remediation?: string;
  retryable?: boolean;
}

export async function fetchToolchainsInventory(
  signal?: AbortSignal,
  recheck = false,
): Promise<ToolchainsInventoryResult | ToolchainsInventoryError> {
  try {
    const response = await fetch(`/api/v1/toolchains${recheck ? "?recheck=1" : ""}`, {
      cache: "no-store",
      signal,
    });
    if (!response.ok) {
      const problem = await readApiProblem(response);
      return { ok: false, message: apiProblemMessage(problem), code: problem.code, remediation: problem.remediation, retryable: problem.retryable };
    }
    const raw: unknown = await response.json().catch(() => null);
    if (!Array.isArray(raw)) {
      return { ok: false, message: "The backend returned an invalid toolchain list.", code: "invalid_response" };
    }
    return { ok: true, items: raw as import("@/adapters/codegen-api").ToolchainItem[] };
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") return { ok: false, message: "Request canceled.", code: "aborted" };
    return { ok: false, message: "Sandbox is unavailable.", code: "network_error", retryable: true };
  }
}
