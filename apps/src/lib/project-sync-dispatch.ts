import type { ProjectSyncEvent, ProjectSyncHead, SourceSyncBatch, SyncApplyResult } from "@/domain/sync";
import {
  setProjectSyncHead,
  setProjectSyncResource,
} from "@/store/sync-store";
import {
  buildEventHead,
  debounceDelay,
} from "./project-sync-events";
import {
  isCurrent,
  type Outcome,
  type PendingSource,
  type ProjectSession,
  type ProjectSyncConnectedMeta,
  type ProjectSyncHandlers,
  type SyncHandlerResult,
} from "./project-sync-types";

function recordResult(
  acc: { hasError: boolean; hasConflict: boolean; error?: string },
  result: SyncApplyResult,
): void {
  if (result === "conflict") acc.hasConflict = true;
}

function recordError(acc: { hasError: boolean; hasConflict: boolean; error?: string }, error: unknown): void {
  acc.hasError = true;
  if (!acc.error) acc.error = error instanceof Error ? error.message : String(error);
}

function toOutcome(acc: { hasError: boolean; hasConflict: boolean; error?: string }): Outcome {
  if (acc.hasError) return { state: "error", error: acc.error || "Sync handler failed." };
  if (acc.hasConflict) return { state: "conflict" };
  return { state: "synced" };
}

export async function invokeAll(
  session: ProjectSession,
  call: (handlers: ProjectSyncHandlers) => SyncHandlerResult | undefined,
): Promise<Outcome> {
  const acc = { hasError: false, hasConflict: false, error: undefined as string | undefined };
  for (const subscriber of [...session.subscribers]) {
    if (!subscriber.active) continue;
    try {
      const result = await call(subscriber.handlers);
      if (result === "conflict" || result === "synced") recordResult(acc, result);
    } catch (error) {
      recordError(acc, error);
    }
  }
  return toOutcome(acc);
}

export function applyOutcome(session: ProjectSession, resource: string, outcome: Outcome): void {
  if (!isCurrent(session)) return;
  setProjectSyncResource(
    session.projectId,
    resource,
    outcome.state,
    outcome.state === "error" ? outcome.error : undefined,
  );
}

export function enqueueWork(session: ProjectSession, task: () => Promise<void>): Promise<void> {
  const run = session.work.then(async () => {
    if (!session.active) return;
    try {
      await task();
    } catch {
        // Individual handler outcomes are already recorded; keep the queue alive.
    }
  });
  session.work = run.catch(() => {});
  return run;
}

function startReconcileRunner(session: ProjectSession): void {
  if (session.reconcileQueued) return;
  session.reconcileQueued = true;
  void enqueueWork(session, async () => {
    try {
      while (isCurrent(session) && session.pendingReconcile) {
        const job = session.pendingReconcile;
        session.pendingReconcile = null;
        if (job.head) {
          session.lastHead = job.head;
          setProjectSyncHead(session.projectId, job.head);
        }
        setProjectSyncResource(session.projectId, "base", "pending");
        const outcome = await invokeAll(session, (handlers) => handlers.onReconcile?.(job.head, job.reason));
        applyOutcome(session, "base", outcome);
      }
    } finally {
      session.reconcileQueued = false;
      if (isCurrent(session) && session.pendingReconcile) startReconcileRunner(session);
    }
  });
}

export function scheduleHeadReconcile(
  session: ProjectSession,
  head: ProjectSyncHead | null,
  reason: string,
  options: { force?: boolean } = {},
): void {
  if (!isCurrent(session)) return;
  const previous = session.pendingReconcile;
  const newer = previous?.head && head && previous.head.revision > head.revision ? previous.head : head;
  session.pendingReconcile = {
    head: newer ?? null,
    reason: reason || previous?.reason || "reconcile",
    force: Boolean(options.force || previous?.force),
  };
  startReconcileRunner(session);
}

function startConnectedRunner(session: ProjectSession): void {
  if (session.connectedQueued) return;
  session.connectedQueued = true;
  void enqueueWork(session, async () => {
    try {
      while (isCurrent(session) && session.pendingConnected) {
        const job = session.pendingConnected;
        session.pendingConnected = null;
        session.lastHead = job.head;
        setProjectSyncHead(session.projectId, job.head);
        setProjectSyncResource(session.projectId, "base", "pending");
        const acc = { hasError: false, hasConflict: false, error: undefined as string | undefined };
        for (const subscriber of [...session.subscribers]) {
          if (!subscriber.active) continue;
          try {
            const result = await subscriber.handlers.onConnected?.(job.head, job.meta);
            if (result === "conflict" || result === "synced") recordResult(acc, result);
          } catch (error) {
            recordError(acc, error);
          }
        }
        const reconcileReason = job.meta.reset
          ? "reset"
          : job.meta.reconnected
            ? "reconnected"
            : "connected";
        for (const subscriber of [...session.subscribers]) {
          if (!subscriber.active) continue;
          try {
            const result = await subscriber.handlers.onReconcile?.(job.head, reconcileReason);
            if (result === "conflict" || result === "synced") recordResult(acc, result);
          } catch (error) {
            recordError(acc, error);
          }
        }
        applyOutcome(session, "base", toOutcome(acc));
      }
    } finally {
      session.connectedQueued = false;
      if (isCurrent(session) && session.pendingConnected) startConnectedRunner(session);
    }
  });
}

export function scheduleConnected(
  session: ProjectSession,
  head: ProjectSyncHead,
  meta: ProjectSyncConnectedMeta,
): void {
  if (!isCurrent(session)) return;
  session.pendingConnected = { head, meta };
  if (!session.connectedQueued) startConnectedRunner(session);
  else if (session.pendingReconcile && session.pendingReconcile.head) {
    // A newer authoritative head arrived while a handler was running: queue a trailing reconcile.
    startReconcileRunner(session);
  }
}

function dispatchSourceBatch(session: ProjectSession, pending: PendingSource): void {
  const batch: SourceSyncBatch = {
    projectId: session.projectId,
    revision: pending.revision,
    ...(pending.treeDigest ? { treeDigest: pending.treeDigest } : {}),
    ...(pending.changedPaths.size > 0 ? { changedPaths: [...pending.changedPaths] } : {}),
    broad: pending.broad,
  };
  void enqueueWork(session, async () => {
    if (!isCurrent(session)) return;
    setProjectSyncResource(session.projectId, "source", "pending");
    const outcome = await invokeAll(session, (handlers) => handlers.onSourceUpdated?.(batch));
    applyOutcome(session, "source", outcome);
  });
}

function dispatchProjectUpdated(session: ProjectSession, event: ProjectSyncEvent): void {
  const head = buildEventHead(session.lastHead, session.projectId, event);
  if (head.version > (session.lastHead?.version ?? 0)) session.lastHead = head;
  void enqueueWork(session, async () => {
    if (!isCurrent(session)) return;
    setProjectSyncResource(session.projectId, "model", "pending");
    const latestHead = buildEventHead(session.lastHead, session.projectId, event);
    const outcome = await invokeAll(session, (handlers) => handlers.onProjectUpdated?.(event, latestHead));
    applyOutcome(session, "model", outcome);
  });
}

export function scheduleSourceTimer(session: ProjectSession): void {
  if (session.sourceTimer) clearTimeout(session.sourceTimer);
  session.sourceTimer = null;
  if (!session.active || !session.pendingSource) return;
  session.sourceTimer = setTimeout(() => {
    session.sourceTimer = null;
    if (!session.active || !session.pendingSource) return;
    const pending = session.pendingSource;
    session.pendingSource = null;
    dispatchSourceBatch(session, pending);
    if (session.pendingSource) scheduleSourceTimer(session);
  }, debounceDelay(session.pendingSource.firstAt));
}

export function scheduleProjectTimer(session: ProjectSession): void {
  if (session.projectTimer) clearTimeout(session.projectTimer);
  session.projectTimer = null;
  if (!session.active || !session.pendingProject) return;
  session.projectTimer = setTimeout(() => {
    session.projectTimer = null;
    if (!session.active || !session.pendingProject) return;
    const event = session.pendingProject;
    session.pendingProject = null;
    dispatchProjectUpdated(session, event);
    if (session.pendingProject) scheduleProjectTimer(session);
  }, debounceDelay(session.projectFirstAt));
}

export function scheduleResourceTimer(session: ProjectSession): void {
  if (session.resourceTimer) clearTimeout(session.resourceTimer);
  session.resourceTimer = null;
  if (!session.active || session.pendingResources.size === 0) return;
  const firstAt = Math.min(...[...session.pendingResources.values()].map((item) => item.firstAt));
  session.resourceTimer = setTimeout(() => {
    session.resourceTimer = null;
    if (!session.active || session.pendingResources.size === 0) return;
    const entries = [...session.pendingResources.entries()];
    session.pendingResources.clear();
    void enqueueWork(session, async () => {
      for (const [resource, item] of entries) {
        if (!isCurrent(session)) return;
        setProjectSyncResource(session.projectId, resource, "pending");
        const outcome = await invokeAll(session, (handlers) => handlers.onResourceUpdated?.(item.event));
        applyOutcome(session, resource, outcome);
      }
    });
    if (session.pendingResources.size > 0) scheduleResourceTimer(session);
  }, debounceDelay(firstAt));
}
