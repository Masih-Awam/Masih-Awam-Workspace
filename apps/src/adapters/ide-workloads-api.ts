import { fetchJSON, type ApiResult } from "@/adapters/ide-api";
import type {
  IdeMediaRenderRecord,
  IdeMediaSpec,
  IdeOpenAPIInspection,
  IdePreviewAnnotation,
  IdePreviewStatus,
  IdeSQLInspection,
  IdeWorkloadDescriptor,
} from "@/domain/ide";

const JSON_HEADERS = { "Content-Type": "application/json" };

export function getIdeWorkloadApi(projectId: string, signal?: AbortSignal): Promise<ApiResult<IdeWorkloadDescriptor>> {
  return fetchJSON<IdeWorkloadDescriptor>(`/api/v1/projects/${encodeURIComponent(projectId)}/ide/workload`, { signal });
}

export function startIdePreviewApi(projectId: string): Promise<ApiResult<IdePreviewStatus>> {
  return fetchJSON<IdePreviewStatus>(`/api/v1/projects/${encodeURIComponent(projectId)}/ide/preview/start`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({}),
  });
}

export function stopIdePreviewApi(projectId: string): Promise<ApiResult<{ stopped: boolean }>> {
  return fetchJSON<{ stopped: boolean }>(`/api/v1/projects/${encodeURIComponent(projectId)}/ide/preview/stop`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({}),
  });
}

export function getIdePreviewStatusApi(projectId: string, signal?: AbortSignal): Promise<ApiResult<IdePreviewStatus>> {
  return fetchJSON<IdePreviewStatus>(`/api/v1/projects/${encodeURIComponent(projectId)}/ide/preview/status`, { signal });
}

export function getIdePreviewLogsApi(
  projectId: string,
  offset = 0,
): Promise<ApiResult<{ logs: string; nextOffset: number; truncated: boolean }>> {
  return fetchJSON<{ logs: string; nextOffset: number; truncated: boolean }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/preview/logs?offset=${offset}`,
  );
}

export function requestIdePreviewApi(
  projectId: string,
  method: "GET" | "HEAD" | "POST",
  path: string,
  body?: string,
): Promise<ApiResult<{ statusCode: number; contentType: string; body: string }>> {
  return fetchJSON<{ statusCode: number; contentType: string; body: string }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/preview/request`,
    {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify({ method, path, body }),
    },
  );
}

export async function listIdeAnnotationsApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdePreviewAnnotation[]>> {
  const res = await fetchJSON<{ annotations: IdePreviewAnnotation[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/annotations`,
    { signal },
  );
  if (!res.ok) return res;
  return { ok: true, data: res.data.annotations ?? [] };
}

export function createIdeAnnotationApi(
  projectId: string,
  payload: {
    revision: number;
    route: string;
    viewport: "desktop" | "tablet" | "mobile";
    selector: string;
    tagName?: string;
    elementText?: string;
    captureSource?: "dom_pick" | "manual";
    timecodeSec?: number;
    comment: string;
  },
): Promise<ApiResult<IdePreviewAnnotation>> {
  return fetchJSON<IdePreviewAnnotation>(`/api/v1/projects/${encodeURIComponent(projectId)}/ide/annotations`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify(payload),
  });
}

export function updateIdeAnnotationApi(
  projectId: string,
  annotationId: string,
  payload: { status: "open" | "resolved"; resolvedRevision?: number; resolutionNote?: string },
): Promise<ApiResult<IdePreviewAnnotation>> {
  return fetchJSON<IdePreviewAnnotation>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/annotations/${encodeURIComponent(annotationId)}`,
    {
      method: "PATCH",
      headers: JSON_HEADERS,
      body: JSON.stringify(payload),
    },
  );
}

export function getIdeOpenApiApi(projectId: string, signal?: AbortSignal): Promise<ApiResult<IdeOpenAPIInspection>> {
  return fetchJSON<IdeOpenAPIInspection>(`/api/v1/projects/${encodeURIComponent(projectId)}/ide/openapi`, { signal });
}

export function verifyIdeOpenApiApi(
  projectId: string,
): Promise<ApiResult<{ results: Array<{ path: string; method: string; statusCode: number; passed: boolean; detail?: string }> }>> {
  return fetchJSON<{ results: Array<{ path: string; method: string; statusCode: number; passed: boolean; detail?: string }> }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/openapi/verify`,
    { method: "POST", headers: JSON_HEADERS, body: JSON.stringify({}) },
  );
}

export function inspectIdeSqlApi(projectId: string, signal?: AbortSignal): Promise<ApiResult<IdeSQLInspection>> {
  return fetchJSON<IdeSQLInspection>(`/api/v1/projects/${encodeURIComponent(projectId)}/ide/sql/inspect`, { signal });
}

export function migrateIdeSqlApi(projectId: string): Promise<ApiResult<unknown>> {
  return fetchJSON<unknown>(`/api/v1/projects/${encodeURIComponent(projectId)}/ide/sql/migrate`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({}),
  });
}

export function getIdeMediaApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<ApiResult<{ spec: IdeMediaSpec | null; renders: IdeMediaRenderRecord[] }>> {
  return fetchJSON<{ spec: IdeMediaSpec | null; renders: IdeMediaRenderRecord[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/media`,
    { signal },
  );
}

export function renderIdeMediaApi(projectId: string): Promise<ApiResult<IdeMediaRenderRecord>> {
  return fetchJSON<IdeMediaRenderRecord>(`/api/v1/projects/${encodeURIComponent(projectId)}/ide/media/render`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({}),
  });
}

export function cancelIdeMediaApi(projectId: string, renderId: string): Promise<ApiResult<{ canceled: boolean }>> {
  return fetchJSON<{ canceled: boolean }>(`/api/v1/projects/${encodeURIComponent(projectId)}/ide/media/cancel`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ renderId }),
  });
}
