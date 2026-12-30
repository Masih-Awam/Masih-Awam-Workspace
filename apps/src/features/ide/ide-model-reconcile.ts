import type { ProjectSyncHead } from "@/domain/sync";
import type { SyncResourceResult } from "@/lib/project-sync-types";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useSyncStore } from "@/store/sync-store";

export function syncErrorResult(error: unknown): SyncResourceResult {
  return {
    state: "error",
    error: error instanceof Error ? error.message : String(error),
  };
}

export function combineProjectSyncOutcomes(
  sourceOutcome: SyncResourceResult,
  modelOutcome: SyncResourceResult,
): SyncResourceResult {
  const sourceError = typeof sourceOutcome === "object" ? sourceOutcome : null;
  const modelError = typeof modelOutcome === "object" ? modelOutcome : null;
  if (sourceError || modelError) return { state: "error", error: (sourceError ?? modelError)!.error };
  if (sourceOutcome === "conflict" || modelOutcome === "conflict") return "conflict";
  return sourceOutcome === "synced" && modelOutcome === "synced" ? "synced" : "skipped";
}

export async function reconcileIdeProjectModel(
  projectId: string,
  head: ProjectSyncHead | null,
  reason: string,
): Promise<SyncResourceResult> {
  const projectsState = useProjectsStore.getState();
  const project = projectsState.projects.find((item) => item.id === projectId);
  const modelState = useSyncStore.getState().projects[projectId]?.resources?.model;
  const baseVersion = projectsState.pending?.[projectId]?.version ?? project?.version;
  const headVersion = head && typeof head.version === "number" && Number.isFinite(head.version)
    ? head.version
    : undefined;
  const remoteVersion = projectsState.remoteVersion?.[projectId];
  const needsReconcile =
    !project ||
    headVersion === undefined ||
    baseVersion === undefined ||
    headVersion > baseVersion ||
    reason === "reset" ||
    (typeof remoteVersion === "number" && remoteVersion > baseVersion) ||
    modelState?.state === "pending" ||
    modelState?.state === "error" ||
    modelState?.state === "conflict" ||
    Boolean(projectsState.conflicts?.[projectId]) ||
    Boolean(projectsState.remoteError?.[projectId]);

  if (!needsReconcile) return "synced";
  try {
    return await useProjectsStore.getState().reconcileRemoteProject(projectId, headVersion);
  } catch (error) {
    return syncErrorResult(error);
  }
}
