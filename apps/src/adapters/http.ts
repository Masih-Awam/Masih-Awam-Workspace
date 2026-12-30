export type ApiResult<T> =
  | { ok: true; data: T }
  | { ok: false; message: string; status: number; code?: string; currentRevision?: number };

export const JSON_HEADERS = { "Content-Type": "application/json" };

async function readProblem<T>(response: Response): Promise<ApiResult<T>> {
  let detail = `Request failed (${response.status})`;
  let code: string | undefined;
  let currentRevision: number | undefined;
  try {
    const body = (await response.json()) as {
      detail?: unknown;
      message?: unknown;
      code?: unknown;
      error?: unknown;
      currentRevision?: unknown;
    };
    if (typeof body.detail === "string" && body.detail) detail = body.detail;
    else if (typeof body.message === "string" && body.message) detail = body.message;
    if (typeof body.code === "string" && body.code) code = body.code;
    else if (typeof body.error === "string" && body.error) code = body.error;
    if (typeof body.currentRevision === "number" && Number.isInteger(body.currentRevision)) {
      currentRevision = body.currentRevision;
    }
  } catch {
    // Ignore parse error on non-JSON response.
  }
  return { ok: false, message: detail, status: response.status, code, currentRevision };
}

export async function fetchJSON<T>(url: string, init?: RequestInit): Promise<ApiResult<T>> {
  try {
    const response = await fetch(url, { cache: "no-store", ...init });
    if (!response.ok) return await readProblem<T>(response);
    return { ok: true, data: (await response.json()) as T };
  } catch (err) {
    if (err instanceof DOMException && err.name === "AbortError") {
      return { ok: false, message: "Request aborted", status: 0, code: "aborted" };
    }
    return { ok: false, message: "Cannot reach the Workspace backend.", status: 0 };
  }
}
