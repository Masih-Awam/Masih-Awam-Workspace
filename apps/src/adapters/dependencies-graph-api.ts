import { fetchJSON, type ApiResult } from "./ide-api";
import type {
  DependencyAuditConsentRecord,
  DependencyAuditPreview,
  DependencyAuditRecord,
  DependencyExplain,
  DependencyGraphData,
  DependencyRevisionDiff,
  DependencySummaryResponse,
} from "@/domain/dependency-graph";

const JSON_HEADERS = { "Content-Type": "application/json" };

function depsBase(projectId: string): string {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/dependencies`;
}

export async function getDependencySummaryApi(
  projectId: string,
  params: { revision?: number; rootId?: string; filter?: string; query?: string; cursor?: number } = {},
  signal?: AbortSignal,
): Promise<ApiResult<DependencySummaryResponse>> {
  const q = new URLSearchParams();
  if (params.revision && params.revision > 0) q.set("revision", String(params.revision));
  if (params.rootId) q.set("rootId", params.rootId);
  if (params.filter) q.set("filter", params.filter);
  if (params.query) q.set("q", params.query);
  if (params.cursor && params.cursor > 0) q.set("cursor", String(params.cursor));
  const suffix = q.toString();
  return fetchJSON<DependencySummaryResponse>(`${depsBase(projectId)}${suffix ? `?${suffix}` : ""}`, { signal });
}

export async function getDependencyGraphApi(
  projectId: string,
  params: { revision?: number; rootId?: string; nodeId?: string; depth?: number; cursor?: number } = {},
  signal?: AbortSignal,
): Promise<ApiResult<DependencySummaryResponse>> {
  const q = new URLSearchParams();
  if (params.revision && params.revision > 0) q.set("revision", String(params.revision));
  if (params.rootId) q.set("rootId", params.rootId);
  if (params.nodeId) q.set("nodeId", params.nodeId);
  if (params.depth && params.depth > 0) q.set("depth", String(params.depth));
  if (params.cursor && params.cursor > 0) q.set("cursor", String(params.cursor));
  const suffix = q.toString();
  return fetchJSON<DependencySummaryResponse>(`${depsBase(projectId)}/graph${suffix ? `?${suffix}` : ""}`, { signal });
}

export async function getDependencyExplainApi(
  projectId: string,
  nodeId: string,
  revision?: number,
  signal?: AbortSignal,
): Promise<ApiResult<DependencyExplain>> {
  const q = new URLSearchParams({ nodeId });
  if (revision && revision > 0) q.set("revision", String(revision));
  return fetchJSON<DependencyExplain>(`${depsBase(projectId)}/explain?${q.toString()}`, { signal });
}

export async function getDependencyDiffApi(
  projectId: string,
  fromRevision: number,
  toRevision: number,
  rootId?: string,
  signal?: AbortSignal,
): Promise<ApiResult<DependencyRevisionDiff>> {
  const q = new URLSearchParams({ from: String(fromRevision), to: String(toRevision) });
  if (rootId) q.set("rootId", rootId);
  return fetchJSON<DependencyRevisionDiff>(`${depsBase(projectId)}/diff?${q.toString()}`, { signal });
}

export async function getDependencyAuditPreviewApi(
  projectId: string,
  params: { revision: number; rootId?: string; page?: number },
  signal?: AbortSignal,
): Promise<ApiResult<DependencyAuditPreview>> {
  const q = new URLSearchParams({ revision: String(params.revision) });
  if (params.rootId) q.set("rootId", params.rootId);
  if (params.page && params.page > 1) q.set("cursor", String(params.page));
  return fetchJSON<DependencyAuditPreview>(
    `${depsBase(projectId)}/audit-preview?${q.toString()}`,
    { signal },
  );
}

export async function createDependencyAuditConsentApi(
  projectId: string,
  input: {
    revision: number;
    rootId?: string;
    scope: string;
    eligibleCount: number;
    scopeDigest: string;
  },
  signal?: AbortSignal,
): Promise<ApiResult<DependencyAuditConsentRecord>> {
  return fetchJSON<DependencyAuditConsentRecord>(`${depsBase(projectId)}/audit-consents`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
    signal,
  });
}

export async function startDependencyAuditApi(
  projectId: string,
  input: {
    consentId: string;
    revision: number;
    rootId?: string;
    confirm: boolean;
  },
  signal?: AbortSignal,
): Promise<ApiResult<DependencyAuditRecord>> {
  return fetchJSON<DependencyAuditRecord>(`${depsBase(projectId)}/audits`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
    signal,
  });
}

export async function getDependencyAuditApi(
  projectId: string,
  auditId: string,
  signal?: AbortSignal,
): Promise<ApiResult<DependencyAuditRecord>> {
  return fetchJSON<DependencyAuditRecord>(
    `${depsBase(projectId)}/audits/${encodeURIComponent(auditId)}`,
    { signal },
  );
}

export type { DependencyGraphData };
