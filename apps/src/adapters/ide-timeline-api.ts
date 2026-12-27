import { fetchJSON, type ApiResult } from "@/adapters/ide-api";
import type {
  IdeMediaInputAsset,
  IdeMediaTimeline,
  IdeTimelineConflict,
  IdeTimelineResponse,
} from "@/domain/timeline";

const JSON_HEADERS = { "Content-Type": "application/json" };

export function getIdeTimelineApi(
  projectId: string,
  signal?: AbortSignal,
): Promise<ApiResult<IdeTimelineResponse>> {
  return fetchJSON<IdeTimelineResponse>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/timeline`,
    { signal },
  );
}

export function saveIdeTimelineApi(
  projectId: string,
  expectedRevision: number,
  timeline: IdeMediaTimeline,
  message?: string,
): Promise<ApiResult<{ projectId: string; revision: number; timeline: IdeMediaTimeline }>> {
  return fetchJSON<{ projectId: string; revision: number; timeline: IdeMediaTimeline }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/timeline`,
    {
      method: "PUT",
      headers: JSON_HEADERS,
      body: JSON.stringify({ expectedRevision, timeline, message }),
    },
  );
}

export function retimeIdeTimelineApi(
  projectId: string,
  timeline: IdeMediaTimeline,
  apply = false,
  expectedRevision?: number,
): Promise<
  ApiResult<{
    projectId: string;
    revision: number;
    applied: boolean;
    timeline: IdeMediaTimeline;
    conflicts: IdeTimelineConflict[];
  }>
> {
  return fetchJSON(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/timeline/retime`,
    {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify({ timeline, apply, expectedRevision }),
    },
  );
}

export function uploadIdeMediaInputApi(
  projectId: string,
  file: Blob,
  filename: string,
): Promise<ApiResult<IdeMediaInputAsset>> {
  const form = new FormData();
  form.append("file", file, filename);
  return fetchJSON<IdeMediaInputAsset>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/media-inputs`,
    {
      method: "POST",
      body: form,
    },
  );
}

export function deleteIdeMediaInputApi(
  projectId: string,
  inputId: string,
): Promise<ApiResult<{ projectId: string; inputId: string; deleted: boolean }>> {
  return fetchJSON(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/media-inputs/${encodeURIComponent(inputId)}`,
    {
      method: "DELETE",
      headers: JSON_HEADERS,
    },
  );
}
