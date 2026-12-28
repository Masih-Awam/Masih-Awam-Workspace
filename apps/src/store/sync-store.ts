import { useMemo } from "react";
import { create } from "zustand";
import {
  projectSyncPresentation,
  type CatalogSyncEntry,
  type ProjectSyncEntry,
  type ProjectSyncPresentation,
  type ProjectSyncTransport,
  type SyncResourceEntry,
  type SyncResourceState,
} from "@/domain/sync";

export interface SyncStoreState {
  projects: Record<string, ProjectSyncEntry>;
  catalog: CatalogSyncEntry;
}

const INITIAL_STATE: SyncStoreState = {
  projects: {},
  catalog: { transport: "idle" },
};

export const useSyncStore = create<SyncStoreState>()(() => ({ ...INITIAL_STATE }));

const EMPTY_RESOURCES: Record<string, { state: SyncResourceState; error?: string }> = {};

function withProject(
  state: SyncStoreState,
  projectId: string,
  update: (entry: ProjectSyncEntry) => ProjectSyncEntry,
): Partial<SyncStoreState> {
  const current = state.projects[projectId] ?? { transport: "idle" as const, resources: EMPTY_RESOURCES };
  return {
    projects: {
      ...state.projects,
      [projectId]: update(current),
    },
  };
}

/** Sets an exact resource entry (or removes it when undefined) without touching transport state. */
export function setProjectSyncResourceEntry(
  projectId: string,
  resource: string,
  value: SyncResourceEntry | undefined,
): void {
  if (!projectId) return;
  useSyncStore.setState((current) =>
    withProject(current, projectId, (entry) => {
      const resources = { ...entry.resources };
      if (value) resources[resource] = value;
      else delete resources[resource];
      return { ...entry, resources };
    }),
  );
}

/** Marks a single sync resource pending/synced/conflict/error without touching transport state. */
export function setProjectSyncResource(
  projectId: string,
  resource: string,
  state: SyncResourceState,
  error?: string,
): void {
  setProjectSyncResourceEntry(projectId, resource, error ? { state, error } : { state });
}

export function setProjectSyncTransport(projectId: string, transport: ProjectSyncTransport): void {
  if (!projectId) return;
  useSyncStore.setState((current) =>
    withProject(current, projectId, (entry) => ({
      ...entry,
      transport,
      ...(transport === "connected" ? { lastConnectedAt: Date.now() } : {}),
    })),
  );
}

export function setProjectSyncHead(
  projectId: string,
  head: { version?: number; revision?: number; treeDigest?: string; resources?: Record<string, string> },
): void {
  if (!projectId) return;
  useSyncStore.setState((current) =>
    withProject(current, projectId, (entry) => ({
      ...entry,
      ...(typeof head.version === "number" && Number.isFinite(head.version)
        ? { observedVersion: head.version }
        : {}),
      ...(typeof head.revision === "number" && Number.isFinite(head.revision)
        ? { observedRevision: head.revision }
        : {}),
      ...(typeof head.treeDigest === "string" ? { observedTreeDigest: head.treeDigest } : {}),
      ...(head.resources ? { observedResources: { ...head.resources } } : {}),
    })),
  );
}

export function setCatalogSync(next: Partial<CatalogSyncEntry>): void {
  useSyncStore.setState((current) => ({
    catalog: {
      ...current.catalog,
      ...next,
    },
  }));
}

/** Clears all sync state; intended for tests and full account resets. */
export function resetSyncStore(): void {
  useSyncStore.setState({ projects: {}, catalog: { transport: "idle" } });
}

function usePresentationResourcesKey(resources?: readonly string[]): string {
  return resources && resources.length > 0 ? resources.join("\u0000") : "base";
}

/** Subscribes to the sync store and returns the pure presentation for the project's sync state. */
export function useProjectSyncStatus(
  projectId: string | null | undefined,
  resources?: readonly string[],
): ProjectSyncPresentation {
  const entry = useSyncStore((state) => (projectId ? state.projects[projectId] : undefined));
  const key = usePresentationResourcesKey(resources);
  return useMemo(() => {
    const keys = key === "base" ? undefined : key.split("\u0000");
    return projectSyncPresentation(entry, projectId ?? "", keys);
  }, [entry, projectId, key]);
}

/** Returns a compact truthful presentation for the shared catalog sync stream. */
export function useCatalogSyncStatus(): ProjectSyncPresentation {
  const catalog = useSyncStore((state) => state.catalog);
  return useMemo(() => catalogPresentation(catalog), [catalog]);
}

export function catalogPresentation(catalog: CatalogSyncEntry | undefined): ProjectSyncPresentation {
  const transport: ProjectSyncTransport = catalog?.transport ?? "idle";
  const state = catalog?.state ?? "pending";
  if (transport === "unauthorized") {
    return {
      key: "catalog:unauthorized",
      label: "Signed out",
      tone: "warning",
      detail: "Signed out. Sign in again to resume catalog updates.",
    };
  }
  if (state === "conflict") {
    return {
      key: "catalog:conflict",
      label: "Conflict",
      tone: "destructive",
      detail: "Catalog updates conflict with local changes.",
    };
  }
  if (transport === "error" || state === "error") {
    return {
      key: "catalog:error",
      label: "Sync failed",
      tone: "destructive",
      detail: catalog?.error || "Catalog updates failed. Retry to reconnect.",
    };
  }
  if (transport === "reconnecting") {
    return {
      key: "catalog:reconnecting",
      label: "Reconnecting...",
      tone: "warning",
      detail: "Catalog updates were interrupted. Retrying...",
    };
  }
  if (transport !== "connected") {
    return {
      key: "catalog:syncing",
      label: "Syncing...",
      tone: "warning",
      detail: "Waiting for the catalog sync connection and applied catalog state.",
    };
  }
  const observed = catalog?.observedGeneration;
  const applied = catalog?.appliedGeneration;
  const generationMismatch = observed !== undefined && applied !== observed;
  if (state === "pending" || generationMismatch) {
    return {
      key: "catalog:syncing",
      label: "Syncing...",
      tone: "warning",
      detail: "Applying catalog updates...",
    };
  }
  return {
    key: "catalog:up-to-date",
    label: "Up to date",
    tone: "success",
    detail: catalog?.lastUpdatedAt
      ? `Catalog is live. Last updated ${new Date(catalog.lastUpdatedAt).toISOString()}.`
      : "Catalog is live.",
  };
}
