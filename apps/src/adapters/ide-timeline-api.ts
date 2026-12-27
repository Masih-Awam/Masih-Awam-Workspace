import { fetchJSON, type ApiResult } from "@/adapters/ide-api";
import type { IdeMediaTimeline, IdeTimelineResponse } from "@/domain/timeline";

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
): Promise<ApiResult<{ projectId: string; revision: number; timelinePath: string; timeline: IdeMediaTimeline }>> {
  return fetchJSON<{ projectId: string; revision: number; timelinePath: string; timeline: IdeMediaTimeline }>(
    `/api/v1/projects/${encodeURIComponent(projectId)}/ide/timeline`,
    {
      method: "PUT",
      headers: JSON_HEADERS,
      body: JSON.stringify({ expectedRevision, timeline, message }),
    },
  );
}
