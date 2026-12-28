import type {
  ProjectSyncEvent,
  ProjectSyncHead,
  SourceSyncBatch,
  SyncApplyResult,
  SyncResourceEntry,
} from "@/domain/sync";
import {
  setProjectSyncHead,
  setProjectSyncResource,
  setProjectSyncResourceEntry,
  useSyncStore,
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
  type Subscriber,
  type SyncHandlerResult,
} from "./project-sync-types";

interface Acc {
  applied: boolean;
  hasError: boolean;
  hasConflict: boolean;
  error?: string;
}

function newAcc(): Acc {
  return { applied: false, hasError: false, hasConflict: false };
}

function recordError(acc: Acc, error: unknown): void {
  acc.hasError = true;
  if (!acc.error) acc.error = error instanceof Error ? error.message : String(error);
}

function recordResult(acc: Acc, result: SyncApplyResult | undefined): void {
  if (result === "synced") {
    acc.applied = true;
    return;
  }
  if (result === "conflict") {
    acc.applied = true;
    acc.hasConflict = true;
    return;
  }
  if (result === "skipped" || result === undefined) {
    // Absent/void/skipped is not an applied success.
    return;
  }
  recordError(acc, new Error("Sync handler returned an invalid result."));
}

function toOutcome(acc: Acc): Outcome {
  if (acc.hasError) return { state: "error", error: acc.error || "Sync handler failed." };
  if (acc.hasConflict) return { state: "conflict" };
  if (acc.applied) return { state: "synced" };
  return { state: "skipped" };
}

function reasonToOutcome(acc: Acc): Outcome {
  return toOutcome(acc);
}

function snapshotResource(projectId: string, resource: string): SyncResourceEntry | undefined {
  const value = useSyncStore.getState().projects[projectId]?.resources?.[resource];
  return value ? { ...value } : undefined;
}

function restoreResource(projectId: string, resource: string, snapshot: SyncResourceEntry | undefined): void {
  setProjectSyncResourceEntry(projectId, resource, snapshot);
}

export function applyOutcome(session: ProjectSession, resource: string, outcome: Outcome): void {
  if (!isCurrent(session)) return;
  if (outcome.state === "skipped") return;
  setProjectSyncResource(
    session.projectId,
    resource,
    outcome.state,
    outcome.state === "error" ? outcome.error : undefined,
  );
}

export async function invokeAll(
  session: ProjectSession,
  target: string,
  call: (handlers: ProjectSyncHandlers) => SyncHandlerResult | undefined,
): Promise<Outcome> {
  const overall = newAcc();
  const owned = new Map<string, Acc>();
  for (const subscriber of [...session.subscribers]) {
    if (!subscriber.active) continue;
    const handlers = subscriber.handlers;
    let result: SyncApplyResult | undefined;
    try {
      result = await call(handlers);
      recordResult(overall, result);
    } catch (error) {
      recordError(overall, error);
      for (const resource of handlers.ownedResources ?? []) {
        const acc = owned.get(resource) ?? newAcc();
        recordError(acc, error);
        owned.set(resource, acc);
      }
      continue;
    }
    if (result !== "skipped" && result !== undefined) {
      for (const resource of handlers.ownedResources ?? []) {
        const acc = owned.get(resource) ?? newAcc();
        recordResult(acc, result);
        owned.set(resource, acc);
      }
    }
  }
  const outcome = toOutcome(overall);
  if (!isCurrent(session)) return outcome;
  applyOutcome(session, target, outcome);
  for (const [resource, acc] of owned) {
    if (resource === target) continue;
    applyOutcome(session, resource, reasonToOutcome(acc));
  }
  return outcome;
}

async function withPending(
  session: ProjectSession,
  resource: string,
  task: () => Promise<Outcome>,
): Promise<Outcome> {
  if (!isCurrent(session)) return { state: "skipped" };
  const snapshot = snapshotResource(session.projectId, resource);
  setProjectSyncResource(session.projectId, resource, "pending");
  const outcome = await task();
  if (outcome.state === "skipped" && isCurrent(session) && snapshot) {
    restoreResource(session.projectId, resource, snapshot);
  }
  return outcome;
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
        await withPending(session, "base", () =>
          invokeAll(session, "base", (handlers) => handlers.onReconcile?.(job.head, job.reason)),
        );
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

function mergeConnectedResult(
  current: SyncApplyResult | undefined,
  next: SyncApplyResult | undefined,
): SyncApplyResult | undefined {
  if (current === "conflict" || next === "conflict") return "conflict";
  if (current === "synced" || next === "synced") return "synced";
  if (current === "skipped" || next === "skipped") return "skipped";
  return undefined;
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
        const reconcileReason = job.meta.reset
          ? "reset"
          : job.meta.reconnected
            ? "reconnected"
            : "connected";
        await withPending(session, "base", () =>
          invokeAll(session, "base", async (handlers) => {
            let combined: SyncApplyResult | undefined;
            let firstError: unknown;
            if (handlers.onConnected) {
              try {
                combined = mergeConnectedResult(
                  combined,
                  await handlers.onConnected(job.head, job.meta),
                );
              } catch (error) {
                firstError = error;
              }
            }
            if (handlers.onReconcile) {
              try {
                combined = mergeConnectedResult(
                  combined,
                  await handlers.onReconcile(job.head, reconcileReason),
                );
              } catch (error) {
                if (firstError === undefined) firstError = error;
              }
            }
            if (firstError !== undefined) throw firstError;
            return combined ?? "skipped";
          }),
        );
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
    startReconcileRunner(session);
  }
}

export async function reconcileLateSubscriber(
  session: ProjectSession,
  subscriber: Subscriber,
  head: ProjectSyncHead,
): Promise<void> {
  if (!subscriber.active || !isCurrent(session)) return;
  const overall = newAcc();
  const owned = new Map<string, Acc>();
  try {
    const result = await subscriber.handlers.onReconcile?.(head, "subscribed");
    recordResult(overall, result);
    if (result !== "skipped" && result !== undefined) {
      for (const resource of subscriber.handlers.ownedResources ?? []) {
        const acc = owned.get(resource) ?? newAcc();
        recordResult(acc, result);
        owned.set(resource, acc);
      }
    }
  } catch (error) {
    recordError(overall, error);
    for (const resource of subscriber.handlers.ownedResources ?? []) {
      const acc = owned.get(resource) ?? newAcc();
      recordError(acc, error);
      owned.set(resource, acc);
    }
  }
  if (!isCurrent(session)) return;
  const outcome = toOutcome(overall);
  if (outcome.state !== "skipped") applyOutcome(session, "base", outcome);
  for (const [resource, acc] of owned) {
    const ownedOutcome = reasonToOutcome(acc);
    if (ownedOutcome.state !== "skipped") applyOutcome(session, resource, ownedOutcome);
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
    await withPending(session, "source", () =>
      invokeAll(session, "source", (handlers) => handlers.onSourceUpdated?.(batch)),
    );
  });
}

function dispatchProjectUpdated(session: ProjectSession, event: ProjectSyncEvent): void {
  const head = buildEventHead(session.lastHead, session.projectId, event);
  if (head.version > (session.lastHead?.version ?? 0)) session.lastHead = head;
  void enqueueWork(session, async () => {
    if (!isCurrent(session)) return;
    const latestHead = buildEventHead(session.lastHead, session.projectId, event);
    await withPending(session, "model", () =>
      invokeAll(session, "model", (handlers) => handlers.onProjectUpdated?.(event, latestHead)),
    );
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
        const hasConsumer = session.subscribers.some((subscriber) => {
          if (!subscriber.active || typeof subscriber.handlers.onResourceUpdated !== "function") return false;
          const owned = subscriber.handlers.ownedResources;
          return !owned || owned.length === 0 || owned.includes(resource);
        });
        if (!hasConsumer) continue;
        await withPending(session, resource, () =>
          invokeAll(session, resource, (handlers) => handlers.onResourceUpdated?.(item.event)),
        );
      }
    });
    if (session.pendingResources.size > 0) scheduleResourceTimer(session);
  }, debounceDelay(firstAt));
}
