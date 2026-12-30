import { SyncStatusPill } from "@/components/SyncStatusPill";
import { requestCatalogSyncReconcile } from "@/lib/project-sync";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useCatalogSyncStatus, useSyncStore } from "@/store/sync-store";

/** Compact catalog sync state for the Projects toolbar, with a manual retry fallback. */
export function CatalogSyncStatus() {
  const sync = useCatalogSyncStatus();
  const catalogError = useProjectsStore((state) => state.catalogError);
  const catalogState = useSyncStore((state) => state.catalog.state);
  const presentation =
    catalogError &&
    catalogState !== "pending" &&
    sync.label !== "Sync failed" &&
    sync.label !== "Signed out" &&
    sync.label !== "Conflict"
      ? { ...sync, label: "Sync failed", tone: "destructive" as const, detail: catalogError }
      : sync;
  const retry = () => {
    requestCatalogSyncReconcile("manual");
  };
  return <SyncStatusPill presentation={presentation} retryLabel="Retry catalog sync" onRetry={retry} />;
}
