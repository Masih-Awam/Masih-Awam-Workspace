export type ProjectSyncTransport =
  | "idle"
  | "connecting"
  | "connected"
  | "reconnecting"
  | "error"
  | "unauthorized";

export type SyncResourceState = "pending" | "synced" | "conflict" | "error";

export interface ProjectSyncHead {
  projectId: string;
  version: number;
  revision: number;
  treeDigest: string;
  resources?: Record<string, string>;
  cursor: string;
  epoch: string;
}

export interface ProjectSyncEvent {
  type: string;
  projectId?: string;
  version?: number;
  revision?: number;
  treeDigest?: string;
  resources?: Record<string, string>;
  fingerprint?: string;
  cursor?: string;
  epoch?: string;
  changedPaths?: string[];
  source?: string;
  resource?: string;
  generation?: number;
  reset?: boolean;
  reason?: string;
  timestamp?: string;
  eventId?: string;
}

export interface SourceSyncBatch {
  projectId: string;
  revision: number;
  treeDigest?: string;
  changedPaths?: string[];
  broad: boolean;
}

export type SyncApplyResult = "synced" | "conflict" | "skipped";

export interface SyncResourceEntry {
  state: SyncResourceState;
  error?: string;
}

export interface ProjectSyncEntry {
  transport: ProjectSyncTransport;
  resources: Record<string, SyncResourceEntry>;
  observedVersion?: number;
  observedRevision?: number;
  observedTreeDigest?: string;
  observedResources?: Record<string, string>;
  lastConnectedAt?: number;
}

export interface CatalogSyncEntry {
  transport: ProjectSyncTransport;
  state?: SyncResourceState;
  observedGeneration?: number;
  appliedGeneration?: number;
  error?: string;
  lastUpdatedAt?: number;
}

export type ProjectSyncProjects = Record<string, ProjectSyncEntry | undefined>;

export interface ProjectSyncPresentation {
  key: string;
  label: string;
  tone: "muted" | "warning" | "success" | "destructive";
  detail: string;
}

function isEntryLike(value: unknown): value is ProjectSyncEntry {
  if (!value || typeof value !== "object") return false;
  const record = value as Record<string, unknown>;
  return typeof record.transport === "string" || (record.resources !== undefined && typeof record.resources === "object");
}

function resolveStateSlice(
  stateSlice: ProjectSyncEntry | ProjectSyncProjects | { projects?: ProjectSyncProjects } | null | undefined,
  projectId: string,
): ProjectSyncEntry | undefined {
  if (!stateSlice || typeof stateSlice !== "object") return undefined;
  if (isEntryLike(stateSlice)) return stateSlice;
  const wrapper = stateSlice as { projects?: ProjectSyncProjects };
  if (wrapper.projects && typeof wrapper.projects === "object") {
    return wrapper.projects[projectId];
  }
  const map = stateSlice as ProjectSyncProjects;
  return map[projectId];
}

/**
 * Pure, truthful sync status for a project. "Up to date" is only reported while the live
 * transport is connected and every requested resource is synced (or absent) with no errors or
 * conflicts. Empty resource keys default to the base resource.
 */
export function projectSyncPresentation(
  stateSlice: ProjectSyncEntry | ProjectSyncProjects | { projects?: ProjectSyncProjects } | null | undefined,
  projectId: string,
  resources?: readonly string[],
): ProjectSyncPresentation {
  const entry = resolveStateSlice(stateSlice, projectId);
  const requested = resources && resources.length > 0 ? [...resources] : ["base"];
  const keys = [...new Set([...requested, ...Object.keys(entry?.resources ?? {})])];
  const transport: ProjectSyncTransport = entry?.transport ?? "idle";
  const states = keys.map((key) => ({ key, value: entry?.resources?.[key] }));
  const conflicts = states.filter((item) => item.value?.state === "conflict");
  const errors = states.filter((item) => item.value?.state === "error");
  const pending = states.filter((item) => item.value?.state === "pending");

  if (transport === "unauthorized") {
    return {
      key: `${projectId || "project"}:unauthorized`,
      label: "Signed out",
      tone: "warning",
      detail: "Signed out. Sign in again to resume live sync.",
    };
  }
  if (conflicts.length > 0) {
    return {
      key: `${projectId || "project"}:conflict`,
      label: "Conflict",
      tone: "destructive",
      detail: `Remote updates conflict with your local changes in ${conflicts.map((item) => item.key).join(", ")}.`,
    };
  }
  if (transport === "error" || errors.length > 0) {
    const detail = errors.find((item) => item.value?.error)?.value?.error ?? "Live sync failed. Retry to reconnect.";
    return {
      key: `${projectId || "project"}:error`,
      label: "Sync failed",
      tone: "destructive",
      detail,
    };
  }
  if (transport === "reconnecting") {
    return {
      key: `${projectId || "project"}:reconnecting`,
      label: "Reconnecting...",
      tone: "warning",
      detail: "Connection to live updates was interrupted. Retrying...",
    };
  }
  if (transport !== "connected") {
    return {
      key: `${projectId || "project"}:syncing`,
      label: "Syncing...",
      tone: "warning",
      detail: "Waiting for the live sync connection.",
    };
  }
  if (pending.length > 0) {
    return {
      key: `${projectId || "project"}:syncing`,
      label: "Syncing...",
      tone: "warning",
      detail: `Syncing ${pending.map((item) => item.key).join(", ")}...`,
    };
  }
  return {
    key: `${projectId || "project"}:up-to-date`,
    label: "Up to date",
    tone: "success",
    detail: "All changes are synced with the server.",
  };
}
