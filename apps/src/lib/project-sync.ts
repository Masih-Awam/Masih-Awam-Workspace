import type { ProjectSyncHead } from "@/domain/sync";
import {
  setProjectSyncHead,
  setProjectSyncResource,
  setProjectSyncTransport,
} from "@/store/sync-store";
import { requestCatalogSyncReconcile, subscribeCatalogSync } from "./catalog-sync";
import {
  scheduleConnected,
  scheduleHeadReconcile,
  scheduleProjectTimer,
  scheduleResourceTimer,
  scheduleSourceTimer,
  enqueueWork,
  reconcileLateSubscriber,
  noteLateSubscriberPending,
  noteResourceInvalidation,
  removeSubscriberOutcomes,
} from "./project-sync-dispatch";
import {
  buildEventHead,
  clearTimer,
  closeSource,
  headFromRecord,
  parseConnectedHead,
  parseEvent,
  readEventData,
  resourcesEqual,
} from "./project-sync-events";
import {
  armSafety,
  armWatchdog,
  clearReconnect,
  clearSafety,
  clearWatchdog,
  handleSourceError,
  requestHeadCheck,
} from "./project-sync-health";
import {
  isCurrent,
  sessions,
  type ProjectSession,
  type ProjectSyncHandlers,
} from "./project-sync-types";

export { subscribeCatalogSync, requestCatalogSyncReconcile };
export type {
  CatalogSyncHandlers,
  ProjectSyncConnectedMeta,
  ProjectSyncHandlers,
  SyncHandlerResult,
} from "./project-sync-types";

function closeSourceForSession(session: ProjectSession): void {
  closeSource(session);
}

function mergePayloadHead(
  parsed: ProjectSyncHead,
  current: ProjectSyncHead | null,
  data: Record<string, unknown>,
): ProjectSyncHead {
  if (!current) return parsed;
  const resources = parsed.resources ?? current.resources;
  return {
    ...parsed,
    version: typeof data.version === "number" ? parsed.version : current.version,
    revision: typeof data.revision === "number" ? parsed.revision : current.revision,
    treeDigest: typeof data.treeDigest === "string" && data.treeDigest ? parsed.treeDigest : current.treeDigest,
    ...(resources ? { resources } : {}),
    cursor: typeof data.cursor === "string" && data.cursor ? parsed.cursor : current.cursor,
    epoch: typeof data.epoch === "string" && data.epoch ? parsed.epoch : current.epoch,
  };
}

function hasResourceConsumer(session: ProjectSession, resource: string): boolean {
  return session.subscribers.some((subscriber) => {
    if (!subscriber.active || typeof subscriber.handlers.onResourceUpdated !== "function") return false;
    const owned = subscriber.handlers.ownedResources;
    return !owned || owned.length === 0 || owned.includes(resource);
  });
}

function dropPendingEvents(session: ProjectSession): void {
  session.pendingSource = null;
  session.pendingProject = null;
  session.pendingResources.clear();
  session.sourceTimer = clearTimer(session.sourceTimer);
  session.projectTimer = clearTimer(session.projectTimer);
  session.resourceTimer = clearTimer(session.resourceTimer);
}

function attachSource(session: ProjectSession, source: EventSource): void {
  const on = (type: string, listener: (event: Event) => void) => {
    source.addEventListener(type, listener);
    session.sourceListeners.push([type, listener]);
  };
  const alive = () => session.active && session.source === source;
  const touch = () => {
    session.lastActivity = Date.now();
    if (session.transport === "connected") armWatchdog(session);
  };
  const onConnected = (event: Event) => {
    if (!alive()) return;
    touch();
    const parsed = parseConnectedHead(event, session.projectId);
    if (!parsed) return;
    const { head } = parsed;
    const epochChanged = Boolean(session.lastEpoch && head.epoch && session.lastEpoch !== head.epoch);
    const reset = parsed.reset || epochChanged;
    const reconnected = session.hadConnected || session.sawIssue;
    session.hadConnected = true;
    session.sawIssue = false;
    session.lastEpoch = head.epoch || session.lastEpoch;
    session.lastCursor = head.cursor || session.lastCursor;
    session.lastHead = head;
    if (reset) {
      session.pendingSource = null;
      session.pendingProject = null;
      session.pendingResources.clear();
      session.sourceTimer = clearTimer(session.sourceTimer);
      session.projectTimer = clearTimer(session.projectTimer);
      session.resourceTimer = clearTimer(session.resourceTimer);
    }
    session.lastRevisionSeen = reset
      ? head.revision
      : Math.max(session.lastRevisionSeen, head.revision);
    session.unauthorized = false;
    session.reconnectAttempts = 0;
    session.reconnectTimer = clearTimer(session.reconnectTimer);
    session.transport = "connected";
    setProjectSyncTransport(session.projectId, "connected");
    setProjectSyncHead(session.projectId, head);
    armWatchdog(session);
    armSafety(session);
    scheduleConnected(session, head, { reset, reconnected });
  };
  const onProjectUpdated = (event: Event) => {
    if (!alive()) return;
    touch();
    const parsed = parseEvent("project.updated", event, session.projectId);
    if (!parsed || parsed.version === undefined) return;
    if (!session.pendingProject) session.projectFirstAt = Date.now();
    if (!session.pendingProject || (parsed.version ?? 0) >= (session.pendingProject.version ?? 0)) {
      session.pendingProject = parsed;
    }
    const nextHead = buildEventHead(session.lastHead, session.projectId, parsed);
    session.lastHead = {
      ...nextHead,
      version: Math.max(session.lastHead?.version ?? 0, parsed.version),
    };
    setProjectSyncHead(session.projectId, { version: session.lastHead.version });
    noteResourceInvalidation(session, "model");
    scheduleProjectTimer(session);
  };
  const onSourceUpdated = (event: Event) => {
    if (!alive()) return;
    touch();
    const parsed = parseEvent("source.updated", event, session.projectId);
    if (!parsed || parsed.revision === undefined) return;
    const revision = parsed.revision;
    if (parsed.cursor) session.lastCursor = parsed.cursor;
    if (parsed.epoch) {
      if (session.lastEpoch && parsed.epoch !== session.lastEpoch) session.lastEpoch = parsed.epoch;
      else if (!session.lastEpoch) session.lastEpoch = parsed.epoch;
    }
    setProjectSyncHead(session.projectId, {
      revision: parsed.revision,
      ...(parsed.treeDigest !== undefined ? { treeDigest: parsed.treeDigest } : {}),
    });
    if (session.lastHead) {
      session.lastHead = {
        ...session.lastHead,
        revision: Math.max(session.lastHead.revision, revision),
        ...(parsed.treeDigest ? { treeDigest: parsed.treeDigest } : {}),
        ...(parsed.cursor ? { cursor: parsed.cursor } : {}),
      };
    }
    let gap = false;
    if (session.lastRevisionSeen > 0 && revision > session.lastRevisionSeen + 1) gap = true;
    if (revision < session.lastRevisionSeen) return;
    if (revision === session.lastRevisionSeen && !session.pendingSource) return;
    session.lastRevisionSeen = Math.max(session.lastRevisionSeen, revision);
    const pending = session.pendingSource ?? {
      revision: 0,
      changedPaths: new Set<string>(),
      broad: false,
      firstAt: Date.now(),
    };
    pending.revision = Math.max(pending.revision, revision);
    if (parsed.treeDigest) pending.treeDigest = parsed.treeDigest;
    if (gap || !parsed.changedPaths || parsed.changedPaths.length === 0) pending.broad = true;
    for (const path of parsed.changedPaths ?? []) pending.changedPaths.add(path);
    session.pendingSource = pending;
    noteResourceInvalidation(session, "source");
    scheduleSourceTimer(session);
  };
  const onResourceUpdated = (event: Event) => {
    if (!alive()) return;
    touch();
    const parsed = parseEvent("resource.updated", event, session.projectId);
    if (!parsed) return;
    const resource = parsed.resource || "resource";
    if (
      parsed.fingerprint !== undefined &&
      session.lastHead?.resources?.[resource] === parsed.fingerprint
    ) {
      return;
    }
    if (parsed.fingerprint !== undefined && session.lastHead) {
      session.lastHead = {
        ...session.lastHead,
        resources: { ...(session.lastHead.resources ?? {}), [resource]: parsed.fingerprint },
      };
    }
    if (!hasResourceConsumer(session, resource)) return;
    if (session.pendingResources.size === 0) session.resourceFirstAt = Date.now();
    const existing = session.pendingResources.get(resource);
    session.pendingResources.set(resource, {
      event: parsed,
      firstAt: existing?.firstAt ?? Date.now(),
    });
    noteResourceInvalidation(session, resource);
    scheduleResourceTimer(session);
  };
  const onResyncRequired = (event: Event) => {
    if (!alive()) return;
    touch();
    const data = readEventData(event);
    const parsed = parseEvent("resync_required", event, session.projectId);
    const rawHead = data ? headFromRecord(data, session.projectId) : null;
    if (data && rawHead) {
      const head = mergePayloadHead(rawHead, session.lastHead, data);
      if (parsed?.reset === true) dropPendingEvents(session);
      session.lastHead = head;
      session.lastCursor = head.cursor || session.lastCursor;
      if (head.epoch) session.lastEpoch = head.epoch;
      session.lastRevisionSeen = parsed?.reset
        ? head.revision
        : Math.max(session.lastRevisionSeen, head.revision);
      setProjectSyncHead(session.projectId, head);
      scheduleHeadReconcile(session, head, parsed?.reset ? "reset" : "resync_required", { force: true });
      return;
    }
    if (parsed?.cursor) session.lastCursor = parsed.cursor;
    requestHeadCheck(session, {
      reason: "resync_required",
      reconcile: true,
      force: true,
      reset: parsed?.reset === true,
      onFailureReconcile: true,
    });
  };
  const onHeads = (event: Event) => {
    if (!alive()) return;
    touch();
    const data = readEventData(event);
    if (!data) return;
    const rawHead = headFromRecord(data, session.projectId);
    if (!rawHead) return;
    const head = mergePayloadHead(rawHead, session.lastHead, data);
    const current = session.lastHead;
    if (
      current &&
      head.epoch &&
      current.epoch === head.epoch &&
      (head.version < current.version || head.revision < current.revision)
    ) {
      return;
    }
    const changed = !current ||
      head.version !== current.version ||
      head.revision !== current.revision ||
      head.treeDigest !== current.treeDigest ||
      !resourcesEqual(head.resources, current.resources) ||
      head.epoch !== current.epoch;
    if (changed || data.reset === true) {
      if (data.reset === true) dropPendingEvents(session);
      session.lastHead = head;
      session.lastCursor = head.cursor || session.lastCursor;
      if (head.epoch) session.lastEpoch = head.epoch;
      session.lastRevisionSeen = Math.max(session.lastRevisionSeen, head.revision);
      setProjectSyncHead(session.projectId, head);
      scheduleHeadReconcile(session, head, data.reset === true ? "reset" : "heads", { force: true });
    }
  };
  const onDeleted = () => {
    if (!alive()) return;
    touch();
    void handleDeleted(session);
  };
  const onOpen = () => {
    if (alive()) touch();
  };
  const onError = () => {
    if (!alive()) return;
    handleSourceError(session);
  };
  on("connected", onConnected);
  on("project.updated", onProjectUpdated);
  on("source.updated", onSourceUpdated);
  on("resource.updated", onResourceUpdated);
  on("resync_required", onResyncRequired);
  on("heads", onHeads);
  on("project.deleted", onDeleted);
  on("open", onOpen);
  on("error", onError);
  session.source = source;
}

function ensureEventSource(session: ProjectSession): void {
  if (!isCurrent(session) || session.deleted || session.unauthorized || session.source) return;
  if (typeof EventSource === "undefined") {
    session.transport = "error";
    setProjectSyncTransport(session.projectId, "error");
    setProjectSyncResource(session.projectId, "base", "error", "Live updates are not supported in this browser.");
    return;
  }
  try {
    const source = new EventSource(`/api/v1/projects/${encodeURIComponent(session.projectId)}/events`);
    attachSource(session, source);
  } catch {
    handleSourceError(session);
  }
}

async function handleDeleted(session: ProjectSession): Promise<void> {
  if (!isCurrent(session) || session.deleted) return;
  session.deleted = true;
  session.pendingSource = null;
  session.pendingProject = null;
  session.pendingResources.clear();
  session.pendingReconcile = null;
  session.pendingConnected = null;
  clearReconnect(session);
  clearWatchdog(session);
  clearSafety(session);
  session.sourceTimer = clearTimer(session.sourceTimer);
  session.projectTimer = clearTimer(session.projectTimer);
  session.resourceTimer = clearTimer(session.resourceTimer);
  session.headAbort?.abort();
  closeSourceForSession(session);
  session.transport = "idle";
  setProjectSyncTransport(session.projectId, "idle");
  for (const subscriber of [...session.subscribers]) {
    if (!subscriber.active) continue;
    try {
      await subscriber.handlers.onDeleted?.();
    } catch {
      // Deletion callback errors must not break cleanup.
    }
  }
}

function detachPresence(session: ProjectSession): void {
  if (session.visibilityListener && typeof document !== "undefined" && typeof document.removeEventListener === "function") {
    document.removeEventListener("visibilitychange", session.visibilityListener);
  }
  if (session.onlineListener && typeof window !== "undefined" && typeof window.removeEventListener === "function") {
    window.removeEventListener("online", session.onlineListener);
  }
  session.visibilityListener = null;
  session.onlineListener = null;
}

function attachPresence(session: ProjectSession): void {
  if (typeof document !== "undefined" && typeof document.addEventListener === "function") {
    session.visibilityListener = () => {
      if (!isCurrent(session)) return;
      if (document.hidden) {
        clearSafety(session);
        clearWatchdog(session);
        return;
      }
      if (session.deleted || session.unauthorized) return;
      if (session.transport === "connected") armWatchdog(session);
      requestHeadCheck(session, {
        reason: "visibility",
        reconcile: true,
        force: true,
        presence: true,
        onFailureReconcile: true,
      });
    };
    document.addEventListener("visibilitychange", session.visibilityListener);
  }
  if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
    session.onlineListener = () => {
      if (!isCurrent(session) || session.deleted || session.unauthorized) return;
      requestHeadCheck(session, {
        reason: "online",
        reconcile: true,
        force: true,
        presence: true,
        onFailureReconcile: true,
      });
    };
    window.addEventListener("online", session.onlineListener);
  }
}

function teardownSession(session: ProjectSession): void {
  if (!session.active) return;
  session.active = false;
  session.pendingSource = null;
  session.pendingProject = null;
  session.pendingResources.clear();
  session.pendingReconcile = null;
  session.pendingConnected = null;
  session.headCheckPending = null;
  clearReconnect(session);
  clearWatchdog(session);
  clearSafety(session);
  session.sourceTimer = clearTimer(session.sourceTimer);
  session.projectTimer = clearTimer(session.projectTimer);
  session.resourceTimer = clearTimer(session.resourceTimer);
  session.headAbort?.abort();
  closeSourceForSession(session);
  detachPresence(session);
  if (sessions.get(session.projectId) === session) {
    sessions.delete(session.projectId);
    setProjectSyncTransport(session.projectId, "idle");
  }
}

function createSession(projectId: string): ProjectSession {
  const session: ProjectSession = {
    projectId,
    subscribers: [],
    active: true,
    deleted: false,
    unauthorized: false,
    source: null,
    sourceListeners: [],
    transport: "idle",
    hadConnected: false,
    sawIssue: false,
    lastEpoch: "",
    lastCursor: "",
    lastHead: null,
    lastRevisionSeen: 0,
    lastActivity: Date.now(),
    work: Promise.resolve(),
    pendingSource: null,
    sourceTimer: null,
    pendingProject: null,
    projectFirstAt: 0,
    projectTimer: null,
    pendingResources: new Map(),
    resourceStates: new Map(),
    resourceFirstAt: 0,
    resourceTimer: null,
    pendingReconcile: null,
    reconcileQueued: false,
    pendingConnected: null,
    connectedQueued: false,
    headCheckPending: null,
    headCheckRunning: false,
    headPromise: null,
    headAbort: null,
    watchdogTimer: null,
    safetyTimer: null,
    safetyFailures: 0,
    reconnectTimer: null,
    reconnectAttempts: 0,
    visibilityListener: null,
    onlineListener: null,
    ensureSource: () => ensureEventSource(session),
  };
  sessions.set(projectId, session);
  return session;
}

/** Subscribes to a project's shared sync stream. At most one EventSource is open per project. */
export function subscribeProjectSync(projectId: string, handlers: ProjectSyncHandlers): () => void {
  let session = sessions.get(projectId);
  if (!session) {
    if (!projectId) return () => {};
    session = createSession(projectId);
    setProjectSyncTransport(projectId, "connecting");
    attachPresence(session);
    ensureEventSource(session);
  }
  const subscriber = { handlers, active: true };
  session.subscribers.push(subscriber);
  if (session.transport === "connected" && session.lastHead) {
    const head: ProjectSyncHead = session.lastHead;
    const current = session;
    noteLateSubscriberPending(current, subscriber);
    void enqueueWork(current, async () => {
      if (!subscriber.active || !isCurrent(current)) return;
      try {
        await reconcileLateSubscriber(current, subscriber, head);
      } catch {
        // Late-subscriber errors do not affect existing subscribers.
      }
    });
  }
  let disposed = false;
  return () => {
    if (disposed) return;
    disposed = true;
    subscriber.active = false;
    removeSubscriberOutcomes(session, subscriber);
    const index = session.subscribers.indexOf(subscriber);
    if (index >= 0) session.subscribers.splice(index, 1);
    if (session.subscribers.length === 0) teardownSession(session);
  };
}

/** Triggers a lightweight authoritative head check and reconcile for active project sessions. */
export function requestProjectSyncReconcile(projectId?: string, reason?: string): void {
  const targetReason = reason || "manual";
  const targets = projectId
    ? [sessions.get(projectId)].filter((session): session is ProjectSession => Boolean(session))
    : [...sessions.values()];
  for (const session of targets) {
    if (!isCurrent(session) || session.deleted) continue;
    if (session.unauthorized) {
      session.unauthorized = false;
      session.transport = "connecting";
      setProjectSyncTransport(session.projectId, "connecting");
    }
    requestHeadCheck(session, {
      reason: targetReason,
      reconcile: true,
      force: true,
      presence: true,
      onFailureReconcile: true,
    });
  }
}
