import type { ProjectSyncEvent, ProjectSyncHead } from "@/domain/sync";
import type { ProjectSession } from "./project-sync-types";

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function nonNegInt(value: unknown): number | undefined {
  return typeof value === "number" && Number.isInteger(value) && value >= 0 ? value : undefined;
}

export function parseResourceMap(value: unknown): Record<string, string> | undefined {
  if (!isRecord(value)) return undefined;
  const out: Record<string, string> = {};
  for (const [key, item] of Object.entries(value)) {
    if (typeof item === "string") out[key] = item;
  }
  return out;
}

export function resourcesEqual(
  a?: Record<string, string>,
  b?: Record<string, string>,
): boolean {
  if (!a && !b) return true;
  const left = a ?? {};
  const right = b ?? {};
  const keys = new Set([...Object.keys(left), ...Object.keys(right)]);
  for (const key of keys) {
    if ((left[key] ?? "") !== (right[key] ?? "")) return false;
  }
  return true;
}

export function readEventData(event: Event): Record<string, unknown> | null {
  const raw = (event as MessageEvent<unknown>).data;
  if (typeof raw === "string") {
    try {
      const parsed: unknown = JSON.parse(raw);
      return isRecord(parsed) ? parsed : null;
    } catch {
      return null;
    }
  }
  return isRecord(raw) ? raw : null;
}

export function readEventId(event: Event): string | undefined {
  const value = (event as MessageEvent).lastEventId;
  return typeof value === "string" && value ? value : undefined;
}

export function parseEvent(type: string, event: Event, projectId: string): ProjectSyncEvent | null {
  const data = readEventData(event);
  if (!data) return null;
  const eventId = readEventId(event);
  const version = nonNegInt(data.version);
  const revision = nonNegInt(data.revision);
  const generation = nonNegInt(data.generation);
  const changedPaths = Array.isArray(data.changedPaths)
    ? data.changedPaths.filter((item): item is string => typeof item === "string")
    : undefined;
  const resources = parseResourceMap(data.resources);
  return {
    type,
    ...(typeof data.projectId === "string" && data.projectId
      ? { projectId: data.projectId }
      : projectId
        ? { projectId }
        : {}),
    ...(version !== undefined ? { version } : {}),
    ...(revision !== undefined ? { revision } : {}),
    ...(typeof data.treeDigest === "string" ? { treeDigest: data.treeDigest } : {}),
    ...(resources ? { resources } : {}),
    ...(typeof data.fingerprint === "string" ? { fingerprint: data.fingerprint } : {}),
    ...(typeof data.cursor === "string" ? { cursor: data.cursor } : {}),
    ...(typeof data.epoch === "string" ? { epoch: data.epoch } : {}),
    ...(changedPaths ? { changedPaths } : {}),
    ...(typeof data.source === "string" ? { source: data.source } : {}),
    ...(typeof data.resource === "string" ? { resource: data.resource } : {}),
    ...(generation !== undefined ? { generation } : {}),
    ...(typeof data.reset === "boolean" ? { reset: data.reset } : {}),
    ...(typeof data.reason === "string" ? { reason: data.reason } : {}),
    ...(typeof data.timestamp === "string" ? { timestamp: data.timestamp } : {}),
    ...(eventId ? { eventId } : {}),
  };
}

export function headFromRecord(data: Record<string, unknown>, projectId: string): ProjectSyncHead | null {
  const version = nonNegInt(data.version);
  const revision = nonNegInt(data.revision);
  if (version === undefined && revision === undefined) return null;
  const resources = parseResourceMap(data.resources);
  return {
    projectId: typeof data.projectId === "string" && data.projectId ? data.projectId : projectId,
    version: version ?? 0,
    revision: revision ?? 0,
    treeDigest: typeof data.treeDigest === "string" ? data.treeDigest : "",
    ...(resources ? { resources } : {}),
    cursor: typeof data.cursor === "string" ? data.cursor : "",
    epoch: typeof data.epoch === "string" ? data.epoch : "",
  };
}

export function parseConnectedHead(event: Event, projectId: string): { head: ProjectSyncHead; reset: boolean } | null {
  const data = readEventData(event);
  if (!data) return null;
  const head = headFromRecord(data, projectId);
  if (!head) return null;
  return { head, reset: data.reset === true };
}

export function buildEventHead(
  base: ProjectSyncHead | null,
  projectId: string,
  event: ProjectSyncEvent,
): ProjectSyncHead {
  let resources = event.resources ?? base?.resources;
  if (event.resource && event.fingerprint !== undefined) {
    resources = { ...(base?.resources ?? {}), [event.resource]: event.fingerprint };
  }
  return {
    projectId: event.projectId || projectId,
    version: event.version ?? base?.version ?? 0,
    revision: event.revision ?? base?.revision ?? 0,
    treeDigest: event.treeDigest ?? base?.treeDigest ?? "",
    ...(resources ? { resources } : {}),
    cursor: event.cursor ?? base?.cursor ?? "",
    epoch: event.epoch ?? base?.epoch ?? "",
  };
}

export function isHidden(): boolean {
  return typeof document !== "undefined" && Boolean(document.hidden);
}

export function clearTimer(timer: ReturnType<typeof setTimeout> | null): null {
  if (timer) clearTimeout(timer);
  return null;
}

export function debounceDelay(firstAt: number): number {
  const elapsed = Date.now() - firstAt;
  return Math.max(0, Math.min(120, 500 - elapsed));
}

export function removeSourceListeners(session: ProjectSession, source: EventSource): void {
  for (const [type, listener] of session.sourceListeners) {
    try {
      source.removeEventListener(type, listener);
    } catch {
      // Ignore fake/closed event sources.
    }
  }
  session.sourceListeners = [];
}

export function closeSource(session: ProjectSession): void {
  const source = session.source;
  session.source = null;
  if (!source) return;
  removeSourceListeners(session, source);
  try {
    source.close();
  } catch {
    // Ignore close failures.
  }
}
