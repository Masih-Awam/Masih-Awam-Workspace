import type {
  ProjectSyncEvent,
  ProjectSyncHead,
  SourceSyncBatch,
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
  type ConsumerResourceOutcome,
  type CoordinatedResourceState,
  type Outcome,
  type PendingSource,
  type ProjectSession,
  type ProjectSyncCallbackKind,
  type ProjectSyncConnectedMeta,
  type ProjectSyncHandlers,
  type Subscriber,
  type SyncHandlerResult,
  type SyncResourceResults,
} from "./project-sync-types";

interface Acc {
  applied: boolean;
  hasError: boolean;
  hasConflict: boolean;
  hasPending: boolean;
  error?: string;
}

interface Invocation {
  result?: unknown;
  error?: unknown;
  threw: boolean;
}

function newAcc(): Acc {
  return { applied: false, hasError: false, hasConflict: false, hasPending: false };
}

function recordError(acc: Acc, error: unknown): void {
  acc.hasError = true;
  if (!acc.error) acc.error = error instanceof Error ? error.message : String(error);
}

function recordOutcomeResult(acc: Acc, outcome: Outcome): void {
  if (outcome.state === "error") {
    recordError(acc, new Error(outcome.error || "Sync handler returned an invalid result."));
  } else if (outcome.state === "conflict") {
    acc.applied = true;
    acc.hasConflict = true;
  } else if (outcome.state === "pending") {
    acc.hasPending = true;
  } else if (outcome.state === "synced") {
    acc.applied = true;
  }
}

function outcomeFromValue(value: unknown): Outcome {
  if (value === "synced") return { state: "synced" };
  if (value === "conflict") return { state: "conflict" };
  if (value === "skipped" || value === undefined) return { state: "skipped" };
  if (
    typeof value === "object" &&
    value !== null &&
    (value as { state?: unknown }).state === "error" &&
    typeof (value as { error?: unknown }).error === "string"
  ) {
    return { state: "error", error: (value as { error: string }).error || "Sync handler failed." };
  }
  return { state: "error", error: "Sync handler returned an invalid result." };
}

function isResultMap(value: unknown): value is SyncResourceResults {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function outcomeFromResourceResult(result: unknown, resource: string): Outcome {
  if (isResultMap(result)) {
    return outcomeFromValue(Object.prototype.hasOwnProperty.call(result, resource) ? result[resource] : undefined);
  }
  return outcomeFromValue(result);
}

function outcomeFromInvocation(invocation: Invocation, resource: string): Outcome {
  return invocation.threw
    ? outcomeFromError(invocation.error)
    : outcomeFromResourceResult(invocation.result, resource);
}

function outcomeFromError(error: unknown): Outcome {
  return { state: "error", error: error instanceof Error ? error.message : String(error) };
}

function toOutcome(acc: Acc): Outcome {
  if (acc.hasError) return { state: "error", error: acc.error || "Sync handler failed." };
  if (acc.hasConflict) return { state: "conflict" };
  if (acc.hasPending) return { state: "pending" };
  if (acc.applied) return { state: "synced" };
  return { state: "skipped" };
}

function getCoordinated(session: ProjectSession, resource: string): CoordinatedResourceState {
  let state = session.resourceStates.get(resource);
  if (!state) {
    state = { token: 0, pending: false, outcomes: new Map() };
    session.resourceStates.set(resource, state);
  }
  return state;
}

export function currentResourceToken(session: ProjectSession, resource: string): number {
  return session.resourceStates.get(resource)?.token ?? 0;
}

function publicResourceSnapshot(
  projectId: string,
  resource: string,
): CoordinatedResourceState["previous"] {
  const entry = useSyncStore.getState().projects[projectId]?.resources?.[resource];
  if (entry?.state === "error" || entry?.state === "conflict") {
    return { state: entry.state, ...(entry.error ? { error: entry.error } : {}) };
  }
  return undefined;
}

export function noteResourceInvalidation(
  session: ProjectSession,
  resource: string,
  options: { pending?: boolean } = {},
): void {
  if (!isCurrent(session)) return;
  const state = getCoordinated(session, resource);
  state.previous = publicResourceSnapshot(session.projectId, resource);
  state.token += 1;
  state.pending = options.pending !== false;
  if (state.pending) {
    setProjectSyncResource(session.projectId, resource, "pending");
  }
}

function resourcesFor(handlers: ProjectSyncHandlers, kind: ProjectSyncCallbackKind): readonly string[] {
  return handlers.resourcesByCallback?.[kind] ?? handlers.ownedResources ?? [];
}

function aggregateOutcomes(state: CoordinatedResourceState): Outcome | null {
  let error: string | undefined;
  let conflict = false;
  let pending = false;
  let synced = false;
  for (const [subscriber, outcome] of state.outcomes) {
    if (!subscriber.active || outcome.token !== state.token) continue;
    if (outcome.state === "error") {
      if (error === undefined) error = outcome.error || "Sync handler failed.";
    } else if (outcome.state === "conflict") {
      conflict = true;
    } else if (outcome.state === "pending") {
      pending = true;
    } else {
      synced = true;
    }
  }
  if (error !== undefined) return { state: "error", error };
  if (conflict) return { state: "conflict" };
  if (pending) return { state: "pending" };
  if (synced) return { state: "synced" };
  return null;
}

function publishOutcome(session: ProjectSession, resource: string, outcome: Outcome): void {
  if (!isCurrent(session) || outcome.state === "skipped") return;
  setProjectSyncResource(
    session.projectId,
    resource,
    outcome.state,
    outcome.state === "error" ? outcome.error : undefined,
  );
}

function recordOutcome(
  session: ProjectSession,
  subscriber: Subscriber,
  resource: string,
  token: number,
  outcome: Outcome,
): boolean {
  if (!isCurrent(session) || !subscriber.active || outcome.state === "skipped") return false;
  const state = getCoordinated(session, resource);
  if (token !== state.token) return false;
  const entry: ConsumerResourceOutcome = {
    token,
    state: outcome.state,
    ...(outcome.state === "error" ? { error: outcome.error || "Sync handler failed." } : {}),
  };
  state.outcomes.set(subscriber, entry);
  return true;
}

function refreshOwnedResource(session: ProjectSession, resource: string, token: number): void {
  if (!isCurrent(session)) return;
  const state = getCoordinated(session, resource);
  if (token !== state.token || state.pending) return;
  const aggregate = aggregateOutcomes(state);
  if (aggregate) publishOutcome(session, resource, aggregate);
}

function finalizeInvocationResource(session: ProjectSession, resource: string, token: number): void {
  if (!isCurrent(session)) return;
  const state = getCoordinated(session, resource);
  if (token !== state.token) return;
  state.pending = false;
  const aggregate = aggregateOutcomes(state);
  if (aggregate) {
    publishOutcome(session, resource, aggregate);
    return;
  }
  if (state.previous) {
    publishOutcome(session, resource, state.previous);
    return;
  }
  // No consumer applied: never infer success; keep the pending state visible.
  if (!useSyncStore.getState().projects[session.projectId]?.resources?.[resource]) {
    setProjectSyncResource(session.projectId, resource, "pending");
  }
}

export function applyOutcome(session: ProjectSession, resource: string, outcome: Outcome): void {
  publishOutcome(session, resource, outcome);
}

async function invokeSubscriber(
  handlers: ProjectSyncHandlers,
  call: (handlers: ProjectSyncHandlers) => SyncHandlerResult | undefined,
): Promise<Invocation> {
  try {
    return { result: await call(handlers), threw: false };
  } catch (error) {
    return { error, threw: true };
  }
}

export async function invokeAll(
  session: ProjectSession,
  target: string,
  kind: ProjectSyncCallbackKind,
  call: (handlers: ProjectSyncHandlers) => SyncHandlerResult | undefined,
  tokenOverride?: number,
): Promise<Outcome> {
  if (!isCurrent(session)) return { state: "skipped" };
  const targetToken = tokenOverride ?? currentResourceToken(session, target);
  if (targetToken !== currentResourceToken(session, target)) return { state: "skipped" };
  const subscribers = [...session.subscribers].filter((subscriber) => subscriber.active);
  const ownedTokens = new Map<string, number>();
  for (const subscriber of subscribers) {
    for (const resource of resourcesFor(subscriber.handlers, kind)) {
      if (resource !== target && !ownedTokens.has(resource)) {
        ownedTokens.set(resource, currentResourceToken(session, resource));
      }
    }
  }

  const overall = newAcc();
  const results: Array<{ subscriber: Subscriber; invocation: Invocation }> = [];
  for (const subscriber of subscribers) {
    if (!subscriber.active) continue;
    const invocation = await invokeSubscriber(subscriber.handlers, call);
    recordOutcomeResult(overall, outcomeFromInvocation(invocation, target));
    results.push({ subscriber, invocation });
  }
  const overallOutcome = toOutcome(overall);
  if (!isCurrent(session) || currentResourceToken(session, target) !== targetToken) {
    return overallOutcome;
  }

  const appliedResources = new Set<string>();
  for (const { subscriber, invocation } of results) {
    if (!subscriber.active) continue;
    recordOutcome(session, subscriber, target, targetToken, outcomeFromInvocation(invocation, target));
    for (const resource of resourcesFor(subscriber.handlers, kind)) {
      if (resource === target) continue;
      const token = ownedTokens.get(resource);
      if (token === undefined || token !== currentResourceToken(session, resource)) continue;
      if (recordOutcome(session, subscriber, resource, token, outcomeFromInvocation(invocation, resource))) {
        appliedResources.add(resource);
      }
    }
  }
  finalizeInvocationResource(session, target, targetToken);
  for (const resource of appliedResources) {
    refreshOwnedResource(session, resource, ownedTokens.get(resource) ?? 0);
  }
  return overallOutcome;
}

async function withPending(
  session: ProjectSession,
  resource: string,
  token: number,
  task: () => Promise<Outcome>,
): Promise<Outcome> {
  if (!isCurrent(session)) return { state: "skipped" };
  const state = getCoordinated(session, resource);
  if (token !== state.token) return { state: "skipped" };
  state.pending = true;
  setProjectSyncResource(session.projectId, resource, "pending");
  return task();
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
        const token = currentResourceToken(session, "base");
        await withPending(session, "base", token, () =>
          invokeAll(session, "base", "reconcile", (handlers) => handlers.onReconcile?.(job.head, job.reason), token),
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
  noteResourceInvalidation(session, "base");
  startReconcileRunner(session);
}

function mergeOutcome(current: Outcome, next: Outcome): Outcome {
  if (current.state === "error" || next.state === "error") {
    return current.state === "error" ? current : next;
  }
  if (current.state === "conflict" || next.state === "conflict") return { state: "conflict" };
  if (current.state === "pending" || next.state === "pending") return { state: "pending" };
  if (current.state === "synced" || next.state === "synced") return { state: "synced" };
  return { state: "skipped" };
}

function toResourceResults(entries: Map<string, Outcome>): SyncResourceResults {
  const results: SyncResourceResults = {};
  for (const [resource, outcome] of entries) {
    if (outcome.state === "error") {
      results[resource] = { state: "error", error: outcome.error || "Sync handler failed." };
    } else if (outcome.state === "conflict" || outcome.state === "synced") {
      results[resource] = outcome.state;
    } else {
      results[resource] = "skipped";
    }
  }
  return results;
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
        const token = currentResourceToken(session, "base");
        await withPending(session, "base", token, () =>
          invokeAll(session, "base", "connected", async (handlers) => {
            const keys = [...new Set(["base", ...resourcesFor(handlers, "connected")])];
            const combined = new Map<string, Outcome>(keys.map((key) => [key, { state: "skipped" }]));
            const absorb = (result: unknown) => {
              for (const key of keys) {
                combined.set(key, mergeOutcome(combined.get(key) ?? { state: "skipped" }, outcomeFromResourceResult(result, key)));
              }
            };
            let firstError: unknown;
            if (handlers.onConnected) {
              try {
                absorb(await handlers.onConnected(job.head, job.meta));
              } catch (error) {
                firstError = error;
              }
            }
            if (handlers.onReconcile) {
              try {
                absorb(await handlers.onReconcile(job.head, reconcileReason));
              } catch (error) {
                if (firstError === undefined) firstError = error;
              }
            }
            if (firstError !== undefined) throw firstError;
            return toResourceResults(combined);
          }, token),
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
  noteResourceInvalidation(session, "base");
  if (!session.connectedQueued) startConnectedRunner(session);
  else if (session.pendingReconcile && session.pendingReconcile.head) {
    startReconcileRunner(session);
  }
}

function refreshLateResource(session: ProjectSession, resource: string, token: number): void {
  if (!isCurrent(session)) return;
  const state = getCoordinated(session, resource);
  if (token !== state.token || state.pending) return;
  const aggregate = aggregateOutcomes(state);
  if (aggregate) publishOutcome(session, resource, aggregate);
}

function lateResources(handlers: ProjectSyncHandlers): string[] {
  return [...new Set(["base", ...resourcesFor(handlers, "reconcile")])];
}

/** Marks only the newly mounted subscriber's required resources pending until its read settles. */
export function noteLateSubscriberPending(session: ProjectSession, subscriber: Subscriber): void {
  if (!subscriber.active || !isCurrent(session) || !subscriber.handlers.onReconcile) return;
  for (const resource of lateResources(subscriber.handlers)) {
    const state = getCoordinated(session, resource);
    state.outcomes.set(subscriber, { token: state.token, state: "pending" });
    refreshLateResource(session, resource, state.token);
  }
}

export async function reconcileLateSubscriber(
  session: ProjectSession,
  subscriber: Subscriber,
  head: ProjectSyncHead,
): Promise<void> {
  if (!subscriber.active || !isCurrent(session) || !subscriber.handlers.onReconcile) return;
  noteLateSubscriberPending(session, subscriber);
  const tokens = new Map(
    lateResources(subscriber.handlers).map((resource) => [resource, currentResourceToken(session, resource)]),
  );
  let invocation: Invocation;
  try {
    invocation = { result: await subscriber.handlers.onReconcile(head, "subscribed"), threw: false };
  } catch (error) {
    invocation = { error, threw: true };
  }
  if (!isCurrent(session) || !subscriber.active) return;
  for (const [resource, token] of tokens) {
    if (!isCurrent(session) || !subscriber.active) return;
    if (token !== currentResourceToken(session, resource)) continue;
    if (recordOutcome(session, subscriber, resource, token, outcomeFromInvocation(invocation, resource))) {
      // A late subscriber must never clear another active consumer's error/conflict.
      refreshLateResource(session, resource, token);
    }
  }
}

export function removeSubscriberOutcomes(session: ProjectSession, subscriber: Subscriber): void {
  if (!isCurrent(session)) return;
  const affected: string[] = [];
  for (const [resource, state] of session.resourceStates) {
    if (state.outcomes.delete(subscriber)) affected.push(resource);
  }
  for (const resource of affected) {
    const state = getCoordinated(session, resource);
    const aggregate = aggregateOutcomes(state);
    if (!state.pending && aggregate) {
      publishOutcome(session, resource, aggregate);
    } else if (!state.pending && !aggregate) {
      setProjectSyncResourceEntry(session.projectId, resource, undefined);
      state.previous = undefined;
    }
  }
}

function dispatchSourceBatch(session: ProjectSession, pending: PendingSource, token: number): void {
  const batch: SourceSyncBatch = {
    projectId: session.projectId,
    revision: pending.revision,
    ...(pending.treeDigest ? { treeDigest: pending.treeDigest } : {}),
    ...(pending.changedPaths.size > 0 ? { changedPaths: [...pending.changedPaths] } : {}),
    broad: pending.broad,
  };
  void enqueueWork(session, async () => {
    if (!isCurrent(session)) return;
    await withPending(session, "source", token, () =>
      invokeAll(session, "source", "sourceUpdated", (handlers) => handlers.onSourceUpdated?.(batch), token),
    );
  });
}

function dispatchProjectUpdated(session: ProjectSession, event: ProjectSyncEvent, token: number): void {
  const head = buildEventHead(session.lastHead, session.projectId, event);
  if (head.version > (session.lastHead?.version ?? 0)) session.lastHead = head;
  void enqueueWork(session, async () => {
    if (!isCurrent(session)) return;
    const latestHead = buildEventHead(session.lastHead, session.projectId, event);
    await withPending(session, "model", token, () =>
      invokeAll(session, "model", "projectUpdated", (handlers) => handlers.onProjectUpdated?.(event, latestHead), token),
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
    const token = currentResourceToken(session, "source");
    dispatchSourceBatch(session, pending, token);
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
    const token = currentResourceToken(session, "model");
    dispatchProjectUpdated(session, event, token);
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
    const entries = [...session.pendingResources.entries()].map(
      ([resource, item]) => [resource, item, currentResourceToken(session, resource)] as const,
    );
    session.pendingResources.clear();
    void enqueueWork(session, async () => {
      for (const [resource, item, token] of entries) {
        if (!isCurrent(session)) return;
        const hasConsumer = session.subscribers.some((subscriber) => {
          if (!subscriber.active || typeof subscriber.handlers.onResourceUpdated !== "function") return false;
          const owned = subscriber.handlers.resourcesByCallback?.resourceUpdated ?? subscriber.handlers.ownedResources;
          return !owned || owned.length === 0 || owned.includes(resource);
        });
        if (!hasConsumer) continue;
        await withPending(session, resource, token, () =>
          invokeAll(session, resource, "resourceUpdated", (handlers) => handlers.onResourceUpdated?.(item.event), token),
        );
      }
    });
    if (session.pendingResources.size > 0) scheduleResourceTimer(session);
  }, debounceDelay(firstAt));
}
