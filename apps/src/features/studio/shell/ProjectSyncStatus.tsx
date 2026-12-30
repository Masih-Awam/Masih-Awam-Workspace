import { SyncStatusPill } from "@/components/SyncStatusPill";
import { requestProjectSyncReconcile } from "@/lib/project-sync";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useProjectSyncStatus } from "@/store/sync-store";

/** Compact Low-Code sync state for the existing Studio header; never claims success on failures. */
export function ProjectSyncStatus({ projectId }: { projectId: string }) {
  const sync = useProjectSyncStatus(projectId, ["base", "model"]);
  const hasLocalConflict = useProjectsStore((state) =>
    Boolean(
      state.conflicts?.[projectId] ||
        state.remoteDeleted?.[projectId] ||
        state.remoteVersion?.[projectId] !== undefined,
    ),
  );
  const presentation =
    hasLocalConflict && sync.label !== "Sync failed" && sync.label !== "Signed out"
      ? {
          key: `${projectId}:local-conflict`,
          label: "Conflict",
          tone: "destructive" as const,
          detail:
            "A newer server version is available. Reload the latest version or overwrite to keep your local changes.",
        }
      : sync;
  return (
    <SyncStatusPill
      presentation={presentation}
      retryLabel="Retry sync"
      onRetry={() => requestProjectSyncReconcile(projectId)}
    />
  );
}
