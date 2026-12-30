import { fetchJSON, type ApiResult } from "@/adapters/http";
import type { IdeArtifactRecord, IdeArtifactsResponse, IdeDocumentPreview } from "@/features/ide/domain/artifacts";

export function listIdeArtifactsApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeArtifactsResponse>> {
  return fetchJSON<IdeArtifactsResponse>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/artifacts`,
    { signal },
  );
}

export function getIdeArtifactApi(
  projectId: string,
  artifactId: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeArtifactRecord>> {
  return fetchJSON<IdeArtifactRecord>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/artifacts/${encodeURIComponent(artifactId)}`,
    { signal },
  );
}

export function getIdeArtifactPreviewApi(
  projectId: string,
  artifactId: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeDocumentPreview>> {
  return fetchJSON<IdeDocumentPreview>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/artifacts/${encodeURIComponent(artifactId)}/preview`,
    { signal },
  );
}

export function deleteIdeArtifactApi(
  projectId: string,
  artifactId: string,
): Promise<ApiResult<{ projectId: string; artifactId: string; deleted: boolean }>> {
  return fetchJSON<{ projectId: string; artifactId: string; deleted: boolean }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/artifacts/${encodeURIComponent(artifactId)}`,
    {
      method: "DELETE",
      headers: { "Content-Type": "application/json" },
    },
  );
}
