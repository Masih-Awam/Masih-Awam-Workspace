import { SyncStatusPill } from "@/components/SyncStatusPill";
import { useProjectsStore } from "@/store/projects-store";
import { useCatalogSyncStatus } from "@/store/sync-store";

/** Compact catalog sync state for the Projects toolbar, with a manual retry fallback. */
export function CatalogSyncStatus() {
  const sync = useCatalogSyncStatus();
  const catalogError = useProjectsStore((state) => state.catalogError);
  const presentation =
    catalogError && sync.label !== "Sync failed"
      ? { ...sync, label: "Sync failed", tone: "destructive" as const, detail: catalogError }
      : sync;
  const retry = () => {
    const store = useProjectsStore.getState();
    if (typeof store.reconcileCatalog !== "function") return;
    void Promise.resolve(store.reconcileCatalog()).catch(() => {});
  };
  return <SyncStatusPill presentation={presentation} retryLabel="Retry catalog sync" onRetry={retry} />;
}
