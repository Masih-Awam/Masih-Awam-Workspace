import { fetchProjectHead, type ProjectHeadResult } from "@/adapters/projects-api";
import {
  setProjectSyncHead,
  setProjectSyncTransport,
  useSyncStore,
} from "@/store/sync-store";
import { scheduleHeadReconcile } from "./project-sync-dispatch";
import { clearTimer, closeSource, isHidden, resourcesEqual } from "./project-sync-events";
import {
  isCurrent,
  type HeadCheckJob,
  type ProjectSession,
} from "./project-sync-types";

export function clearWatchdog(session: ProjectSession): void {
  session.watchdogTimer = clearTimer(session.watchdogTimer);
}

export function armWatchdog(session: ProjectSession): void {
  session.watchdogTimer = clearTimer(session.watchdogTimer);
  if (!isCurrent(session) || session.deleted || session.unauthorized || isHidden()) return;
  if (session.transport !== "connected") return;
  session.watchdogTimer = setTimeout(() => {
    session.watchdogTimer = null;
    if (!isCurrent(session) || session.deleted || session.unauthorized || isHidden()) return;
    if (session.transport !== "connected") return;
    session.sawIssue = true;
    session.transport = "reconnecting";
    setProjectSyncTransport(session.projectId, "reconnecting");
    clearSafety(session);
    closeSource(session);
    requestHeadCheck(session, { reason: "watchdog", reconnect: true, reconcile: false });
  }, 45000);
}

export function clearSafety(session: ProjectSession): void {
  session.safetyTimer = clearTimer(session.safetyTimer);
}

export function armSafety(session: ProjectSession): void {
  session.safetyTimer = clearTimer(session.safetyTimer);
  if (!isCurrent(session) || session.deleted || session.unauthorized || isHidden()) return;
  if (session.transport !== "connected") return;
  let delay = 12000;
  if (session.safetyFailures > 0) {
    const exp = Math.min(30000, 12000 * 2 ** Math.min(session.safetyFailures, 2));
    const jitter = Math.floor(Math.random() * Math.min(1000, exp * 0.1));
    delay = Math.min(30000, exp + jitter);
  }
  session.safetyTimer = setTimeout(() => {
    session.safetyTimer = null;
    if (!isCurrent(session) || session.deleted || session.unauthorized || isHidden()) return;
    requestHeadCheck(session, { reason: "safety", reconcile: false, safety: true });
  }, delay);
}

export function clearReconnect(session: ProjectSession): void {
  session.reconnectTimer = clearTimer(session.reconnectTimer);
}

function scheduleReconnectRetry(session: ProjectSession): void {
  if (!isCurrent(session) || session.deleted || session.unauthorized) return;
  if (session.reconnectTimer) return;
  const attempt = session.reconnectAttempts++;
  const base = Math.min(15000, 500 * 2 ** Math.min(attempt, 5));
  session.reconnectTimer = setTimeout(() => {
    session.reconnectTimer = null;
    if (!isCurrent(session) || session.deleted || session.unauthorized) return;
    requestHeadCheck(session, { reason: "reconnect", reconnect: true, reconcile: false });
  }, base);
}

export function markUnauthorized(session: ProjectSession): void {
  if (!isCurrent(session)) return;
  session.unauthorized = true;
  session.reconnectAttempts = 0;
  clearReconnect(session);
  clearWatchdog(session);
  clearSafety(session);
  if (session.sourceTimer) clearTimeout(session.sourceTimer);
  if (session.projectTimer) clearTimeout(session.projectTimer);
  if (session.resourceTimer) clearTimeout(session.resourceTimer);
  session.sourceTimer = null;
  session.projectTimer = null;
  session.resourceTimer = null;
  session.pendingSource = null;
  session.pendingProject = null;
  session.pendingResources.clear();
  session.pendingReconcile = null;
  session.pendingConnected = null;
  session.transport = "unauthorized";
  closeSource(session);
  setProjectSyncTransport(session.projectId, "unauthorized");
}

export function handleSourceError(session: ProjectSession): void {
  if (!isCurrent(session) || session.deleted || session.unauthorized) return;
  session.sawIssue = true;
  session.transport = "reconnecting";
  clearWatchdog(session);
  clearSafety(session);
  clearReconnect(session);
  closeSource(session);
  setProjectSyncTransport(session.projectId, "reconnecting");
  requestHeadCheck(session, { reason: "reconnect", reconnect: true, reconcile: false });
}

async function fetchHeadSingle(session: ProjectSession): Promise<ProjectHeadResult> {
  if (session.headPromise) return session.headPromise;
  const controller = new AbortController();
  session.headAbort = controller;
  const promise = fetchProjectHead(session.projectId, controller.signal).finally(() => {
    if (session.headPromise === promise) {
      session.headPromise = null;
      session.headAbort = null;
    }
  });
  session.headPromise = promise;
  return promise;
}

function mergeHeadCheck(a: HeadCheckJob, b: HeadCheckJob): HeadCheckJob {
  return {
    reason: b.reason === "safety" && a.reason !== "safety" ? a.reason : b.reason,
    reconnect: Boolean(a.reconnect || b.reconnect),
    reconcile: Boolean(a.reconcile || b.reconcile),
    force: Boolean(a.force || b.force),
    reset: Boolean(a.reset || b.reset),
    presence: Boolean(a.presence || b.presence),
    safety: Boolean(a.safety || b.safety),
    onFailureReconcile: Boolean(a.onFailureReconcile || b.onFailureReconcile),
  };
}

export function requestHeadCheck(session: ProjectSession, job: HeadCheckJob): void {
  if (!isCurrent(session) || session.deleted || session.unauthorized) return;
  session.headCheckPending = session.headCheckPending
    ? mergeHeadCheck(session.headCheckPending, job)
    : job;
  if (!session.headCheckRunning) void pumpHeadChecks(session);
}

function hasResourceError(projectId: string): boolean {
  const resources = useSyncStore.getState().projects[projectId]?.resources ?? {};
  return Object.values(resources).some((resource) => resource?.state === "error");
}

async function pumpHeadChecks(session: ProjectSession): Promise<void> {
  if (session.headCheckRunning) return;
  session.headCheckRunning = true;
  try {
    while (isCurrent(session) && !session.unauthorized && session.headCheckPending) {
      const job = session.headCheckPending;
      session.headCheckPending = null;
      const previousHead = session.lastHead;
      const result = await fetchHeadSingle(session);
      if (!isCurrent(session)) break;
      if (!result.ok) {
        if (result.unauthorized) {
          markUnauthorized(session);
          continue;
        }
        if (job.reconnect) {
          scheduleReconnectRetry(session);
          continue;
        }
        if (job.safety) {
          session.safetyFailures += 1;
          armSafety(session);
        }
        if (job.presence) armSafety(session);
        if (job.reconcile && job.onFailureReconcile) {
          scheduleHeadReconcile(session, null, `${job.reason}-error`);
        }
        continue;
      }
      const latestHead = session.lastHead;
      const staleHead = Boolean(
        latestHead &&
          result.head.epoch &&
          latestHead.epoch &&
          result.head.epoch === latestHead.epoch &&
          (result.head.version < latestHead.version || result.head.revision < latestHead.revision),
      );
      const fetchedHead = staleHead && latestHead ? latestHead : result.head;
      const head = latestHead?.resources && !fetchedHead.resources
        ? { ...fetchedHead, resources: latestHead.resources }
        : fetchedHead;
      session.lastHead = head;
      session.lastRevisionSeen = job.reset
        ? head.revision
        : Math.max(session.lastRevisionSeen, head.revision);
      session.lastCursor = head.cursor || session.lastCursor;
      if (head.epoch) session.lastEpoch = head.epoch;
      setProjectSyncHead(session.projectId, head);
      session.reconnectAttempts = 0;
      if (job.reconnect) {
        clearReconnect(session);
        session.ensureSource();
      }
      if (job.reason === "heads") {
        const changed = !previousHead ||
          head.version !== previousHead.version ||
          head.revision !== previousHead.revision ||
          head.treeDigest !== previousHead.treeDigest ||
          !resourcesEqual(head.resources, previousHead.resources) ||
          head.epoch !== previousHead.epoch;
        if (changed || job.reconcile || job.reset) {
          scheduleHeadReconcile(session, head, job.reset ? "reset" : "heads", { force: true });
        }
      } else if (job.reason === "safety") {
        const changed = !previousHead ||
          head.version !== previousHead.version ||
          head.revision !== previousHead.revision ||
          head.treeDigest !== previousHead.treeDigest ||
          !resourcesEqual(head.resources, previousHead.resources);
        if (changed || hasResourceError(session.projectId)) {
          scheduleHeadReconcile(session, head, "safety");
        }
        session.safetyFailures = 0;
        armSafety(session);
      } else if (job.reconcile) {
        if (!session.source && session.transport !== "connected") session.ensureSource();
        scheduleHeadReconcile(session, head, job.reason, { force: job.force });
        if (job.presence) armSafety(session);
      } else if (job.presence) {
        armSafety(session);
      }
    }
  } finally {
    session.headCheckRunning = false;
    if (isCurrent(session) && session.headCheckPending) void pumpHeadChecks(session);
  }
}
