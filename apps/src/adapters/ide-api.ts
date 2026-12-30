import type {
  IdeCapabilityReport,
  IdeDiffResponse,
  IdeExecutionGrant,
  IdeFileContent,
  IdeFileEntry,
  IdeGrantAuditEvent,
  IdeJobDetail,
  IdeJobRecord,
  IdeLSPCompletionItem,
  IdeLSPDiagnostic,
  IdeLSPLocation,
  IdeLSPServerStatus,
  IdeMakefileResponse,
  IdeMCPCredential,
  IdeRevisionMeta,
  IdeSearchMatch,
  IdeSnapshotSummary,
  IdeWorkspaceSnapshot,
} from "@/domain/ide";

export type ApiResult<T> =
  | { ok: true; data: T }
  | { ok: false; message: string; status: number; code?: string; currentRevision?: number };

export interface ChangesetOpInput {
  op: "upsert" | "delete" | "rename";
  path: string;
  oldPath?: string;
  content?: string;
}

export interface SourceTreeResponse {
  projectId: string;
  revision: number;
  treeDigest: string;
  fileCount: number;
  totalBytes: number;
  files: IdeFileEntry[];
}

const JSON_HEADERS = { "Content-Type": "application/json" };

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

export async function listIdeSnapshotsApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeSnapshotSummary[]>> {
  const res = await fetchJSON<{ snapshots: IdeSnapshotSummary[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/snapshots`,
    { signal },
  );
  if (!res.ok) return res;
  return { ok: true, data: res.data.snapshots ?? [] };
}

export async function generateDraftSnapshotApi(projectId: string): Promise<ApiResult<IdeSnapshotSummary>> {
  return fetchJSON<IdeSnapshotSummary>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/snapshots/draft`,
    { method: "POST", headers: JSON_HEADERS, body: "{}" },
  );
}

export async function getSnapshotTreeApi(
  projectId: string,
  generationId: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeFileEntry[]>> {
  const res = await fetchJSON<{ files: IdeFileEntry[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/snapshots/${encodeURIComponent(generationId)}/tree`,
    { signal },
  );
  if (!res.ok) return res;
  return { ok: true, data: res.data.files ?? [] };
}

export async function getSnapshotFileApi(
  projectId: string,
  generationId: string,
  filePath: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeFileContent>> {
  const q = new URLSearchParams({ path: filePath }).toString();
  return fetchJSON<IdeFileContent>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/snapshots/${encodeURIComponent(generationId)}/file?${q}`,
    { signal },
  );
}

export async function searchSnapshotApi(
  projectId: string,
  generationId: string,
  query: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeSearchMatch[]>> {
  const q = new URLSearchParams({ q: query }).toString();
  const res = await fetchJSON<{ matches: IdeSearchMatch[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/snapshots/${encodeURIComponent(generationId)}/search?${q}`,
    { signal },
  );
  if (!res.ok) return res;
  return { ok: true, data: res.data.matches ?? [] };
}

export async function getSourceTreeApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<ApiResult<SourceTreeResponse>> {
  return fetchJSON<SourceTreeResponse>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/files/tree`,
    { signal },
  );
}

export async function getSourceFileApi(
  projectId: string,
  filePath: string,
  revision?: number,
  signal?: AbortSignal,
): Promise<ApiResult<IdeFileContent>> {
  const params = new URLSearchParams({ path: filePath });
  if (revision && revision > 0) params.set("revision", String(revision));
  return fetchJSON<IdeFileContent>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/files/content?${params.toString()}`,
    { signal },
  );
}

export async function searchSourceFilesApi(
  projectId: string,
  query: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeSearchMatch[]>> {
  const q = new URLSearchParams({ q: query }).toString();
  const res = await fetchJSON<{ matches: IdeSearchMatch[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/files/search?${q}`,
    { signal },
  );
  if (!res.ok) return res;
  return { ok: true, data: res.data.matches ?? [] };
}

export async function applySourceChangesetApi(
  projectId: string,
  expectedRevision: number,
  message: string,
  ops: ChangesetOpInput[],
): Promise<ApiResult<IdeRevisionMeta>> {
  return fetchJSON<IdeRevisionMeta>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/files/changeset`,
    {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify({ expectedRevision, message, ops }),
    },
  );
}

export async function getSourceHistoryApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeRevisionMeta[]>> {
  const res = await fetchJSON<{ revisions: IdeRevisionMeta[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/files/history`,
    { signal },
  );
  if (!res.ok) return res;
  return { ok: true, data: res.data.revisions ?? [] };
}

export async function getSourceDiffApi(
  projectId: string,
  fromRevision: number,
  toRevision: number,
  filePath?: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeDiffResponse>> {
  const params = new URLSearchParams({
    from: String(fromRevision),
    to: String(toRevision),
  });
  if (filePath) params.set("path", filePath);
  return fetchJSON<IdeDiffResponse>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/files/diff?${params.toString()}`,
    { signal },
  );
}

export async function revertSourceRevisionApi(
  projectId: string,
  targetRevision: number,
  expectedRevision: number,
  message?: string,
): Promise<ApiResult<IdeRevisionMeta>> {
  return fetchJSON<IdeRevisionMeta>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/files/revert`,
    {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify({ targetRevision, expectedRevision, message }),
    },
  );
}

export async function getIdeCapabilitiesApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<ApiResult<{ projectId: string; authoringMode: string; capabilities: IdeCapabilityReport }>> {
  return fetchJSON(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/capabilities`,
    { signal },
  );
}

export async function listIdeJobsApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeJobRecord[]>> {
  const res = await fetchJSON<{ jobs: IdeJobRecord[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/jobs`,
    { signal },
  );
  if (!res.ok) return res;
  return { ok: true, data: res.data.jobs ?? [] };
}

export async function getIdeWorkspaceApi(
  projectId: string,
  options?: { revision?: number; target?: string; component?: string },
  signal?: AbortSignal,
): Promise<ApiResult<IdeWorkspaceSnapshot>> {
  const params = new URLSearchParams();
  if (options?.revision && options.revision > 0) params.set("revision", String(options.revision));
  if (options?.target) params.set("target", options.target);
  if (options?.component) params.set("component", options.component);
  const query = params.toString();
  return fetchJSON<IdeWorkspaceSnapshot>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/workspace${query ? `?${query}` : ""}`,
    { signal },
  );
}

export async function startIdeJobApi(
  projectId: string,
  taskId: string,
  component?: string,
): Promise<ApiResult<IdeJobRecord>> {
  const body: Record<string, unknown> = { taskId, executionMode: "workspace_sandbox" };
  if (component && component.trim()) body.component = component.trim();
  return fetchJSON<IdeJobRecord>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/jobs`,
    {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    },
  );
}

export async function getIdeJobApi(
  projectId: string,
  jobId: string,
  offset = 0,
  signal?: AbortSignal,
): Promise<ApiResult<IdeJobDetail>> {
  return fetchJSON<IdeJobDetail>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/jobs/${encodeURIComponent(jobId)}?offset=${offset}`,
    { signal },
  );
}

export async function cancelIdeJobApi(
  projectId: string,
  jobId: string,
): Promise<ApiResult<IdeJobRecord>> {
  return fetchJSON<IdeJobRecord>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/jobs/${encodeURIComponent(jobId)}/cancel`,
    { method: "POST", headers: JSON_HEADERS, body: "{}" },
  );
}

export async function evictIdeCacheApi(projectId: string): Promise<ApiResult<{ evicted: boolean }>> {
  return fetchJSON<{ evicted: boolean }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/cache/evict`,
    { method: "POST", headers: JSON_HEADERS, body: "{}" },
  );
}

export async function getIdeLspStatusApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeLSPServerStatus[]>> {
  const res = await fetchJSON<{ servers: IdeLSPServerStatus[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/lsp/status`,
    { signal },
  );
  if (!res.ok) return res;
  return { ok: true, data: res.data.servers ?? [] };
}

export async function getIdeLspDiagnosticsApi(
  projectId: string,
  language: string,
  path: string,
  content: string,
  signal?: AbortSignal,
  component?: string,
): Promise<ApiResult<IdeLSPDiagnostic[]>> {
  const body: Record<string, unknown> = { language, path, content };
  if (component && component.trim()) body.component = component.trim();
  const res = await fetchJSON<{ diagnostics: IdeLSPDiagnostic[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/lsp/diagnostics`,
    {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
      signal,
    },
  );
  if (!res.ok) return res;
  return { ok: true, data: res.data.diagnostics ?? [] };
}

export async function getIdeLspHoverApi(
  projectId: string,
  language: string,
  path: string,
  content: string,
  line: number,
  col: number,
  component?: string,
): Promise<ApiResult<{ found: boolean; contents?: string }>> {
  const body: Record<string, unknown> = { language, path, content, line, col };
  if (component && component.trim()) body.component = component.trim();
  return fetchJSON<{ found: boolean; contents?: string }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/lsp/hover`,
    {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    },
  );
}

export async function getIdeLspCompletionApi(
  projectId: string,
  language: string,
  path: string,
  content: string,
  line: number,
  col: number,
  component?: string,
): Promise<ApiResult<IdeLSPCompletionItem[]>> {
  const body: Record<string, unknown> = { language, path, content, line, col };
  if (component && component.trim()) body.component = component.trim();
  const res = await fetchJSON<{ items: IdeLSPCompletionItem[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/lsp/completion`,
    {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    },
  );
  if (!res.ok) return res;
  return { ok: true, data: res.data.items ?? [] };
}

export async function getIdeLspDefinitionApi(
  projectId: string,
  language: string,
  path: string,
  content: string,
  line: number,
  col: number,
  component?: string,
): Promise<ApiResult<IdeLSPLocation[]>> {
  const body: Record<string, unknown> = { language, path, content, line, col };
  if (component && component.trim()) body.component = component.trim();
  const res = await fetchJSON<{ locations: IdeLSPLocation[] }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/lsp/definition`,
    {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    },
  );
  if (!res.ok) return res;
  return { ok: true, data: res.data.locations ?? [] };
}

export async function listIdeGrantsApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<ApiResult<{ grants: IdeExecutionGrant[]; audit: IdeGrantAuditEvent[]; credentials: IdeMCPCredential[] }>> {
  const res = await fetchJSON<{
    grants: IdeExecutionGrant[];
    audit: IdeGrantAuditEvent[];
    credentials?: IdeMCPCredential[];
  }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/grants`,
    { signal },
  );
  if (!res.ok) return res;
  return {
    ok: true,
    data: {
      grants: res.data.grants ?? [],
      audit: res.data.audit ?? [],
      credentials: res.data.credentials ?? [],
    },
  };
}

export async function issueIdeGrantApi(
  projectId: string,
  payload: {
    kind: "single_shot" | "dev_session";
    actorId?: string;
    credentialId: string;
    capability: string;
    tasks: string[];
    component?: string;
    ttlSeconds?: number;
  },
): Promise<ApiResult<IdeExecutionGrant>> {
  return fetchJSON<IdeExecutionGrant>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/grants`,
    {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(payload),
    },
  );
}

export async function revokeIdeGrantApi(
  projectId: string,
  grantId: string,
  reason?: string,
): Promise<ApiResult<IdeExecutionGrant>> {
  return fetchJSON<IdeExecutionGrant>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/grants/${encodeURIComponent(grantId)}/revoke`,
    {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(reason ? { reason } : {}),
    },
  );
}

export async function getIdeMakefileApi(
  projectId: string,
  signal?: AbortSignal,
  options?: { component?: string; revision?: number },
): Promise<ApiResult<IdeMakefileResponse>> {
  const params = new URLSearchParams();
  if (options?.component && options.component.trim()) params.set("component", options.component.trim());
  if (options?.revision && options.revision > 0) params.set("revision", String(options.revision));
  const query = params.toString();
  return fetchJSON<IdeMakefileResponse>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/makefile${query ? `?${query}` : ""}`,
    { signal },
  );
}
