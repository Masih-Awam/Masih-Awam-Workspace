import { upgradeProjects } from "@/domain/migrate";
import { withoutPending, type PendingEdits } from "@/domain/pending";
import type { Project } from "@/domain/project";

export interface ProjectConflict {
  message: string;
  currentVersion?: number;
}

export interface ProjectsSyncSnapshot {
  projects: Project[];
  pending: PendingEdits;
  saving: readonly string[];
  saveError: Record<string, string>;
  conflicts: Record<string, ProjectConflict | undefined>;
  remoteVersion: Record<string, number | undefined>;
  remoteDeleted: Record<string, boolean | undefined>;
  remoteError: Record<string, string | undefined>;
  catalogError: string | null;
}

export type RemoteApplyOutcome = "synced" | "conflict" | "behind";

export function withoutKey<T>(record: Record<string, T>, projectId: string): Record<string, T> {
  if (!(projectId in record)) return record;
  return Object.fromEntries(Object.entries(record).filter(([id]) => id !== projectId));
}

export function highestVersion(...versions: (number | undefined)[]): number | undefined {
  const present = versions.filter((version): version is number => version !== undefined);
  return present.length > 0 ? Math.max(...present) : undefined;
}

export function remoteFailureState(
  state: ProjectsSyncSnapshot,
  projectId: string,
  message: string,
): Partial<ProjectsSyncSnapshot> {
  return {
    remoteError: { ...state.remoteError, [projectId]: message },
    saveError: { ...state.saveError, [projectId]: message },
  };
}

export function clearProjectSyncState(state: ProjectsSyncSnapshot, projectId: string) {
  return {
    saveError: withoutKey(state.saveError, projectId),
    conflicts: withoutKey(state.conflicts, projectId),
    remoteVersion: withoutKey(state.remoteVersion, projectId),
    remoteDeleted: withoutKey(state.remoteDeleted, projectId),
    remoteError: withoutKey(state.remoteError, projectId),
  };
}

function localBaseVersion(state: ProjectsSyncSnapshot, projectId: string, current: Project): number | undefined {
  return state.pending[projectId]?.version ?? current.version;
}

function hasLocalOverlap(state: ProjectsSyncSnapshot, projectId: string): boolean {
  return (
    Boolean(state.pending[projectId]) ||
    state.saving.includes(projectId) ||
    Boolean(state.conflicts[projectId])
  );
}

/** Applies a successful write without replacing local edits made after the request started. */
export function applySaveSuccess(
  state: ProjectsSyncSnapshot,
  projectId: string,
  requestProject: Project,
  savedProject: Project,
  submittedProject: Project = requestProject,
): Partial<ProjectsSyncSnapshot> {
  const current = state.projects.find((project) => project.id === projectId);
  const editedDuringSave = current !== undefined && current !== requestProject;
  const remoteVersion = state.remoteVersion[projectId];
  const nextRemoteVersion = remoteVersion !== undefined && savedProject.version !== undefined && remoteVersion > savedProject.version
    ? remoteVersion
    : undefined;
  const preservedCurrent = editedDuringSave && current
    ? Object.fromEntries(Object.entries(current).map(([key, value]) => {
        const baseValue = requestProject[key as keyof Project];
        const submittedValue = submittedProject[key as keyof Project];
        const saveChangedField = JSON.stringify(baseValue) !== JSON.stringify(submittedValue);
        const userChangedField = JSON.stringify(baseValue) !== JSON.stringify(value);
        return [key, saveChangedField && !userChangedField ? savedProject[key as keyof Project] : value];
      })) as unknown as Project
    : undefined;
  return {
    projects: state.projects.map((project) =>
      project.id === projectId && editedDuringSave
        ? { ...preservedCurrent!, version: savedProject.version ?? project.version }
        : project.id === projectId
          ? savedProject
          : project,
    ),
    pending: editedDuringSave
      ? { ...state.pending, [projectId]: savedProject }
      : withoutPending(state.pending, [projectId]),
    saveError: withoutKey(state.saveError, projectId),
    conflicts: withoutKey(state.conflicts, projectId),
    remoteVersion: nextRemoteVersion === undefined
      ? withoutKey(state.remoteVersion, projectId)
      : { ...state.remoteVersion, [projectId]: nextRemoteVersion },
    // A deletion event received while the write was in flight must remain visible.
    remoteDeleted: state.remoteDeleted[projectId]
      ? state.remoteDeleted
      : withoutKey(state.remoteDeleted, projectId),
    remoteError: withoutKey(state.remoteError, projectId),
  };
}

/**
 * Applies an authoritative project fetch to store state. Clean projects replace their local
 * snapshot; dirty or saving projects keep their draft and only record the newer remote version.
 */
export function applyRemoteProjectSnapshot(
  state: ProjectsSyncSnapshot,
  projectId: string,
  fetched: Project,
  observedVersion?: number,
): { next: Partial<ProjectsSyncSnapshot>; outcome: RemoteApplyOutcome } {
  const current = state.projects.find((project) => project.id === projectId);
  if (!current) {
    return { next: { remoteError: withoutKey(state.remoteError, projectId) }, outcome: "synced" };
  }
  const fetchedVersion = fetched.version;
  const knownRemoteVersion = highestVersion(fetchedVersion, observedVersion);
  const baseVersion = localBaseVersion(state, projectId, current);

  if (hasLocalOverlap(state, projectId)) {
    const newer =
      knownRemoteVersion !== undefined &&
      baseVersion !== undefined &&
      knownRemoteVersion > baseVersion;
    const recorded = highestVersion(
      state.remoteVersion[projectId],
      newer ? knownRemoteVersion : undefined,
    );
    return {
      next: {
        remoteVersion:
          recorded === undefined
            ? withoutKey(state.remoteVersion, projectId)
            : { ...state.remoteVersion, [projectId]: recorded },
        saveError: withoutKey(state.saveError, projectId),
        remoteError: withoutKey(state.remoteError, projectId),
      },
      outcome:
        newer || state.conflicts[projectId] || state.remoteDeleted[projectId]
          ? "conflict"
          : "synced",
    };
  }

  if (
    current.version !== undefined &&
    fetchedVersion !== undefined &&
    fetchedVersion < current.version
  ) {
    return {
      next: {
        saveError: withoutKey(state.saveError, projectId),
        remoteError: withoutKey(state.remoteError, projectId),
      },
      outcome: "synced",
    };
  }
  if (
    observedVersion !== undefined &&
    fetchedVersion !== undefined &&
    fetchedVersion < observedVersion
  ) {
    return { next: {}, outcome: "behind" };
  }

  const synced: Project =
    fetched.version === undefined && observedVersion !== undefined
      ? { ...fetched, version: observedVersion }
      : fetched;
  return {
    next: {
      projects: state.projects.map((project) => (project.id === projectId ? synced : project)),
      pending: withoutPending(state.pending, [projectId]),
      ...clearProjectSyncState(state, projectId),
    },
    outcome: "synced",
  };
}

/**
 * Reconciles the authorized project catalog from an authoritative list. Clean projects adopt
 * server data, new projects are added, deleted clean projects disappear, and pending/saving/
 * conflicting local projects are preserved untouched.
 */
export function applyCatalogSnapshot(
  state: ProjectsSyncSnapshot,
  serverProjects: readonly Project[],
): Partial<ProjectsSyncSnapshot> {
  const server = upgradeProjects([...serverProjects], false);
  const serverById = new Map(server.map((project) => [project.id, project]));
  const existingById = new Map(state.projects.map((project) => [project.id, project]));
  const dirtyIds = new Set<string>([
    ...Object.keys(state.pending),
    ...state.saving,
    ...Object.keys(state.conflicts).filter((id) => Boolean(state.conflicts[id])),
  ]);

  const kept: Project[] = [];
  const removed: string[] = [];
  for (const local of state.projects) {
    const remote = serverById.get(local.id);
    if (remote) {
      const localNewer =
        local.version !== undefined &&
        remote.version !== undefined &&
        local.version > remote.version;
      kept.push(dirtyIds.has(local.id) || localNewer ? local : remote);
    } else if (dirtyIds.has(local.id)) {
      kept.push(local);
    } else {
      removed.push(local.id);
    }
  }
  const added = server.filter((remote) => !existingById.has(remote.id));

  let saveError = state.saveError;
  let conflicts = state.conflicts;
  let remoteVersion = state.remoteVersion;
  let remoteDeleted = state.remoteDeleted;
  let remoteError = state.remoteError;
  const clearOne = (projectId: string) => {
    saveError = withoutKey(saveError, projectId);
    conflicts = withoutKey(conflicts, projectId);
    remoteVersion = withoutKey(remoteVersion, projectId);
    remoteDeleted = withoutKey(remoteDeleted, projectId);
    remoteError = withoutKey(remoteError, projectId);
  };

  for (const project of kept) {
    if (!dirtyIds.has(project.id)) {
      clearOne(project.id);
      continue;
    }
    const remote = serverById.get(project.id);
    if (!remote) continue;
    const base = state.pending[project.id]?.version ?? project.version;
    if (remote.version !== undefined && base !== undefined && remote.version > base) {
      remoteVersion = {
        ...remoteVersion,
        [project.id]: highestVersion(remoteVersion[project.id], remote.version),
      };
    }
  }
  for (const projectId of removed) clearOne(projectId);

  return {
    projects: [...added, ...kept],
    pending: state.pending,
    saveError,
    conflicts,
    remoteVersion,
    remoteDeleted,
    remoteError,
    catalogError: null,
  };
}
