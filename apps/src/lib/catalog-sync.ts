import type { ProjectSyncEvent, SyncApplyResult } from "@/domain/sync";
import { fetchProjects } from "@/adapters/projects-api";
import { setCatalogSync } from "@/store/sync-store";
import { clearTimer, isHidden, parseEvent } from "./project-sync-events";
import type { CatalogSyncHandlers, Outcome } from "./project-sync-types";

interface CatalogSubscriber {
  handlers: CatalogSyncHandlers;
  active: boolean;
}

type CatalogJobKind = "connected" | "updated" | "reconcile";

interface CatalogJob {
  kind: CatalogJobKind;
  reason: string;
  event: ProjectSyncEvent;
  generation?: number;
  meta?: { reset: boolean; reconnected: boolean };
}

interface CatalogSession {
  active: boolean;
  subscribers: CatalogSubscriber[];
  source: EventSource | null;
  sourceListeners: Array<[string, (event: Event) => void]>;
  hadConnected: boolean;
  watchdogTimer: ReturnType<typeof setTimeout> | null;
  reconnectTimer: ReturnType<typeof setTimeout> | null;
  reconnectAttempts: number;
  visibilityListener: (() => void) | null;
  onlineListener: (() => void) | null;
  unauthorized: boolean;
  observedGeneration?: number;
  appliedGeneration?: number;
  settled?: { state: "synced" | "conflict" | "error"; error?: string };
  running: boolean;
  runningGeneration?: number;
  pendingJob: CatalogJob | null;
  authCheck: Promise<void> | null;
}

let catalogSession: CatalogSession | null = null;

function closeCatalogSource(session: CatalogSession): void {
  const source = session.source;
  session.source = null;
  if (!source) return;
  for (const [type, listener] of session.sourceListeners) {
    try {
      source.removeEventListener(type, listener);
    } catch {
      // Ignore.
    }
  }
  session.sourceListeners = [];
  try {
    source.close();
  } catch {
    // Ignore.
  }
}

function clearCatalogWatchdog(session: CatalogSession): void {
  session.watchdogTimer = clearTimer(session.watchdogTimer);
}

function armCatalogWatchdog(session: CatalogSession): void {
  session.watchdogTimer = clearTimer(session.watchdogTimer);
  if (!session.active || isHidden() || session.unauthorized) return;
  session.watchdogTimer = setTimeout(() => {
    session.watchdogTimer = null;
    if (!session.active || isHidden() || session.unauthorized) return;
    setCatalogSync({ transport: "reconnecting" });
    closeCatalogSource(session);
    scheduleCatalogReconnect(session);
  }, 45000);
}

function clearCatalogReconnect(session: CatalogSession): void {
  session.reconnectTimer = clearTimer(session.reconnectTimer);
}

function scheduleCatalogReconnect(session: CatalogSession): void {
  if (!session.active || session.unauthorized || session.reconnectTimer) return;
  const attempt = session.reconnectAttempts++;
  const base = Math.min(15000, 500 * 2 ** Math.min(attempt, 5));
  session.reconnectTimer = setTimeout(() => {
    session.reconnectTimer = null;
    if (!session.active || session.unauthorized) return;
    openCatalogSource(session);
  }, base);
}

function markCatalogUnauthorized(session: CatalogSession): void {
  if (!session.active) return;
  session.unauthorized = true;
  session.reconnectAttempts = 0;
  clearCatalogReconnect(session);
  clearCatalogWatchdog(session);
  session.pendingJob = null;
  closeCatalogSource(session);
  setCatalogSync({ transport: "unauthorized", state: "error", error: "Signed out. Sign in again to resume catalog updates." });
}

function probeCatalogAuth(session: CatalogSession): void {
  if (!session.active || session.unauthorized || session.authCheck) return;
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 5000);
  const promised = fetchProjects(controller.signal)
    .then((result) => {
      if (!session.active) return;
      if (!result.ok && result.unauthorized) {
        markCatalogUnauthorized(session);
        return;
      }
      if (session.unauthorized) return;
      setCatalogSync({ transport: "reconnecting" });
      scheduleCatalogReconnect(session);
    })
    .catch(() => {
      if (!session.active || session.unauthorized) return;
      setCatalogSync({ transport: "reconnecting" });
      scheduleCatalogReconnect(session);
    })
    .finally(() => {
      clearTimeout(timer);
      if (session.authCheck === promised) session.authCheck = null;
    });
  session.authCheck = promised;
}

function updateObservedGeneration(session: CatalogSession, generation: number | undefined): void {
  if (generation === undefined) return;
  if (session.observedGeneration !== undefined && generation <= session.observedGeneration) return;
  session.observedGeneration = generation;
  setCatalogSync({ observedGeneration: generation });
}

function outcomeFromResult(result: SyncApplyResult | undefined): Outcome {
  if (result === "synced") return { state: "synced" };
  if (result === "conflict") return { state: "conflict" };
  if (result === "skipped" || result === undefined) return { state: "skipped" };
  return { state: "error", error: "Catalog sync handler returned an invalid result." };
}

function outcomeFromError(error: unknown): Outcome {
  return { state: "error", error: error instanceof Error ? error.message : String(error) };
}

function mergeOutcome(current: Outcome, next: Outcome): Outcome {
  if (current.state === "error" || next.state === "error") {
    return current.state === "error" ? current : next;
  }
  if (current.state === "conflict" || next.state === "conflict") return { state: "conflict" };
  if (current.state === "synced" || next.state === "synced") return { state: "synced" };
  return { state: "skipped" };
}

async function runConnectedSubscriber(
  handlers: CatalogSyncHandlers,
  job: CatalogJob,
): Promise<Outcome> {
  let combined: Outcome = { state: "skipped" };
  let firstError: unknown;
  if (handlers.onConnected) {
    try {
      combined = mergeOutcome(combined, outcomeFromResult(await handlers.onConnected(job.event)));
    } catch (error) {
      firstError = error;
    }
  }
  if (handlers.onReconcile) {
    try {
      combined = mergeOutcome(
        combined,
        outcomeFromResult(await handlers.onReconcile(job.reason, job.event)),
      );
    } catch (error) {
      if (firstError === undefined) firstError = error;
    }
  }
  if (firstError !== undefined) return outcomeFromError(firstError);
  return combined;
}

async function runUpdatedSubscriber(handlers: CatalogSyncHandlers, job: CatalogJob): Promise<Outcome> {
  if (!handlers.onUpdated) return { state: "skipped" };
  try {
    return outcomeFromResult(await handlers.onUpdated(job.event));
  } catch (error) {
    return outcomeFromError(error);
  }
}

async function runReconcileSubscriber(handlers: CatalogSyncHandlers, job: CatalogJob): Promise<Outcome> {
  if (!handlers.onReconcile) return { state: "skipped" };
  try {
    return outcomeFromResult(await handlers.onReconcile(job.reason, job.event));
  } catch (error) {
    return outcomeFromError(error);
  }
}

function applyCatalogOutcome(
  session: CatalogSession,
  job: CatalogJob,
  outcome: Outcome,
): void {
  const observed = session.observedGeneration;
  if (
    job.generation !== undefined &&
    observed !== undefined &&
    job.generation < observed
  ) {
    // A newer generation arrived while this read was in flight; keep pending for the trailing job.
    setCatalogSync({ state: "pending", observedGeneration: observed });
    return;
  }
  if (outcome.state === "error") {
    session.settled = { state: "error", error: outcome.error };
    setCatalogSync({
      state: "error",
      error: outcome.error || "Catalog updates failed. Retry to reconnect.",
      ...(observed !== undefined ? { observedGeneration: observed } : {}),
    });
    return;
  }
  if (outcome.state === "conflict") {
    session.settled = { state: "conflict" };
    setCatalogSync({
      transport: "connected",
      state: "conflict",
      error: undefined,
      ...(observed !== undefined ? { observedGeneration: observed } : {}),
    });
    return;
  }
  if (outcome.state === "synced") {
    session.appliedGeneration = job.generation ?? observed;
    session.settled = { state: "synced" };
    const applied = session.appliedGeneration;
    const mismatch = observed !== undefined && applied !== observed;
    setCatalogSync({
      transport: "connected",
      state: mismatch ? "pending" : "synced",
      error: undefined,
      lastUpdatedAt: Date.now(),
      ...(observed !== undefined ? { observedGeneration: observed } : {}),
      ...(applied !== undefined ? { appliedGeneration: applied } : {}),
    });
    return;
  }
  // Skipped is not success; preserve an existing error/conflict until an applied read succeeds.
  if (session.settled?.state === "error" || session.settled?.state === "conflict") {
    setCatalogSync({
      state: session.settled.state,
      error: session.settled.error,
    });
    return;
  }
  setCatalogSync({ state: "pending" });
}

async function executeCatalogJob(session: CatalogSession, job: CatalogJob): Promise<void> {
  if (!session.active || session.unauthorized) return;
  setCatalogSync({
    state: "pending",
    ...(session.observedGeneration !== undefined
      ? { observedGeneration: session.observedGeneration }
      : {}),
  });
  let combined: Outcome = { state: "skipped" };
  for (const subscriber of [...session.subscribers]) {
    if (!subscriber.active) continue;
    const outcome =
      job.kind === "connected"
        ? await runConnectedSubscriber(subscriber.handlers, job)
        : job.kind === "updated"
          ? await runUpdatedSubscriber(subscriber.handlers, job)
          : await runReconcileSubscriber(subscriber.handlers, job);
    combined = mergeOutcome(combined, outcome);
  }
  if (!session.active || session.unauthorized) return;
  applyCatalogOutcome(session, job, combined);
}

function mergeCatalogJob(previous: CatalogJob, next: CatalogJob): CatalogJob {
  const prevGen = previous.generation;
  const nextGen = next.generation;
  if (prevGen !== undefined && nextGen !== undefined && prevGen > nextGen) return previous;
  if (prevGen !== undefined && nextGen === undefined) return previous;
  return {
    ...next,
    reason: next.reason || previous.reason,
  };
}

function queueCatalogJob(session: CatalogSession, job: CatalogJob): void {
  if (!session.active || session.unauthorized) return;
  if (job.generation === undefined && job.event.generation !== undefined) {
    job.generation = job.event.generation;
  }
  if (session.running) {
    if (session.pendingJob) {
      session.pendingJob = mergeCatalogJob(session.pendingJob, job);
    } else if (
      job.generation !== undefined &&
      session.runningGeneration !== undefined &&
      job.generation <= session.runningGeneration
    ) {
      // Coalesce duplicate same-generation work while an identical generation is in flight.
      return;
    } else {
      session.pendingJob = job;
    }
    return;
  }
  session.pendingJob = job;
  void drainCatalogJobs(session);
}

async function drainCatalogJobs(session: CatalogSession): Promise<void> {
  if (session.running) return;
  session.running = true;
  try {
    while (session.active && !session.unauthorized && session.pendingJob) {
      const job = session.pendingJob;
      session.pendingJob = null;
      session.runningGeneration = job.generation;
      await executeCatalogJob(session, job);
      session.runningGeneration = undefined;
    }
  } finally {
    session.running = false;
    session.runningGeneration = undefined;
    if (session.active && !session.unauthorized && session.pendingJob) {
      void drainCatalogJobs(session);
    }
  }
}

function openCatalogSource(session: CatalogSession): void {
  if (!session.active || session.source || session.unauthorized) return;
  if (typeof EventSource === "undefined") {
    setCatalogSync({ transport: "error", state: "error", error: "Catalog live updates are not supported in this browser." });
    return;
  }
  try {
    const source = new EventSource("/api/v1/catalog/events");
    session.source = source;
    const on = (type: string, listener: (event: Event) => void) => {
      source.addEventListener(type, listener);
      session.sourceListeners.push([type, listener]);
    };
    const alive = () => session.active && session.source === source;
    const touch = () => {
      if (alive()) armCatalogWatchdog(session);
    };
    const onConnected = (event: Event) => {
      if (!alive()) return;
      touch();
      const parsed = parseEvent("connected", event, "");
      const reason = session.hadConnected ? "reconnected" : "connected";
      session.hadConnected = true;
      session.reconnectAttempts = 0;
      clearCatalogReconnect(session);
      if (parsed?.generation !== undefined) updateObservedGeneration(session, parsed.generation);
      queueCatalogJob(session, {
        kind: "connected",
        reason,
        event: parsed ?? { type: "connected" },
        generation: parsed?.generation,
        meta: { reset: parsed?.reset === true, reconnected: session.hadConnected },
      });
    };
    const onUpdated = (event: Event) => {
      if (!alive()) return;
      touch();
      const parsed = parseEvent("catalog.updated", event, "");
      if (!parsed) return;
      const generation = parsed.generation;
      if (
        generation !== undefined &&
        session.appliedGeneration === generation &&
        session.settled?.state === "synced"
      ) {
        return;
      }
      if (generation !== undefined) updateObservedGeneration(session, generation);
      queueCatalogJob(session, {
        kind: "updated",
        reason: "updated",
        event: parsed,
        generation,
      });
    };
    const onResync = (event: Event) => {
      if (!alive()) return;
      touch();
      const parsed = parseEvent("resync_required", event, "");
      if (parsed?.generation !== undefined) updateObservedGeneration(session, parsed.generation);
      queueCatalogJob(session, {
        kind: "reconcile",
        reason: "resync_required",
        event: parsed ?? { type: "resync_required" },
        generation: parsed?.generation,
      });
    };
    const onHeads = (event: Event) => {
      if (!alive()) return;
      touch();
      const parsed = parseEvent("heads", event, "");
      if (!parsed) return;
      const generation = parsed.generation;
      if (generation === undefined) return;
      const previousObserved = session.observedGeneration;
      updateObservedGeneration(session, generation);
      const observed = session.observedGeneration;
      const applied = session.appliedGeneration;
      const needsRecovery =
        observed !== undefined &&
        (applied !== observed ||
          session.settled?.state === "error" ||
          (previousObserved !== undefined && generation > previousObserved));
      if (needsRecovery) {
        queueCatalogJob(session, {
          kind: "reconcile",
          reason: "heads",
          event: parsed,
          generation,
        });
      }
    };
    const onError = () => {
      if (!alive()) return;
      clearCatalogWatchdog(session);
      closeCatalogSource(session);
      setCatalogSync({ transport: "reconnecting" });
      probeCatalogAuth(session);
    };
    const onOpen = () => {
      if (alive()) touch();
    };
    on("connected", onConnected);
    on("catalog.updated", onUpdated);
    on("resync_required", onResync);
    on("heads", onHeads);
    on("open", onOpen);
    on("error", onError);
  } catch {
    setCatalogSync({ transport: "error", state: "error" });
  }
}

function teardownCatalogSession(session: CatalogSession): void {
  if (!session.active) return;
  session.active = false;
  clearCatalogReconnect(session);
  clearCatalogWatchdog(session);
  session.authCheck = null;
  closeCatalogSource(session);
  if (session.visibilityListener && typeof document !== "undefined" && typeof document.removeEventListener === "function") {
    document.removeEventListener("visibilitychange", session.visibilityListener);
  }
  if (session.onlineListener && typeof window !== "undefined" && typeof window.removeEventListener === "function") {
    window.removeEventListener("online", session.onlineListener);
  }
  if (catalogSession === session) {
    catalogSession = null;
    setCatalogSync({ transport: "idle" });
  }
}

function runCatalogReconcile(session: CatalogSession, reason: string, event?: ProjectSyncEvent): void {
  if (!session.active || session.unauthorized) return;
  queueCatalogJob(session, {
    kind: "reconcile",
    reason,
    event: event ?? { type: "reconcile", generation: session.observedGeneration },
    generation: event?.generation ?? session.observedGeneration,
  });
}

/** Requests an authoritative catalog reconcile/retry through the shared coordinator. */
export function requestCatalogSyncReconcile(reason = "manual"): void {
  const session = catalogSession;
  if (!session || !session.active) return;
  if (session.unauthorized) {
    session.unauthorized = false;
    setCatalogSync({ transport: "connecting", state: "pending", error: undefined });
    openCatalogSource(session);
  }
  runCatalogReconcile(session, reason);
}

/** Subscribes to the single shared catalog EventSource. Refcounted and StrictMode-safe. */
export function subscribeCatalogSync(handlers: CatalogSyncHandlers): () => void {
  let session = catalogSession;
  if (!session) {
    session = {
      active: true,
      subscribers: [],
      source: null,
      sourceListeners: [],
      hadConnected: false,
      watchdogTimer: null,
      reconnectTimer: null,
      reconnectAttempts: 0,
      visibilityListener: null,
      onlineListener: null,
      unauthorized: false,
      running: false,
      pendingJob: null,
      authCheck: null,
    };
    catalogSession = session;
    setCatalogSync({ transport: "connecting", state: "pending" });
    const activeSession = session;
    if (typeof document !== "undefined" && typeof document.addEventListener === "function") {
      activeSession.visibilityListener = () => {
        if (!activeSession.active || activeSession.unauthorized) return;
        if (document.hidden) {
          clearCatalogWatchdog(activeSession);
          return;
        }
        if (!activeSession.source) openCatalogSource(activeSession);
        runCatalogReconcile(activeSession, "visibility");
      };
      document.addEventListener("visibilitychange", activeSession.visibilityListener);
    }
    if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
      activeSession.onlineListener = () => {
        if (!activeSession.active || activeSession.unauthorized) return;
        if (!activeSession.source) openCatalogSource(activeSession);
        runCatalogReconcile(activeSession, "online");
      };
      window.addEventListener("online", activeSession.onlineListener);
    }
    openCatalogSource(activeSession);
  }
  const subscriber: CatalogSubscriber = { handlers, active: true };
  session.subscribers.push(subscriber);
  const activeSession = session;
  let disposed = false;
  return () => {
    if (disposed) return;
    disposed = true;
    subscriber.active = false;
    const index = activeSession.subscribers.indexOf(subscriber);
    if (index >= 0) activeSession.subscribers.splice(index, 1);
    if (activeSession.subscribers.length === 0) teardownCatalogSession(activeSession);
  };
}
