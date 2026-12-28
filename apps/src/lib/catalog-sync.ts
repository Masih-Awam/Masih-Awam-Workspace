import type { ProjectSyncEvent } from "@/domain/sync";
import { setCatalogSync } from "@/store/sync-store";
import { clearTimer, isHidden, parseEvent } from "./project-sync-events";
import type { CatalogSyncHandlers } from "./project-sync-types";

interface CatalogSubscriber {
  handlers: CatalogSyncHandlers;
  active: boolean;
}

interface CatalogSession {
  active: boolean;
  subscribers: CatalogSubscriber[];
  source: EventSource | null;
  sourceListeners: Array<[string, (event: Event) => void]>;
  work: Promise<void>;
  hadConnected: boolean;
  watchdogTimer: ReturnType<typeof setTimeout> | null;
  reconnectTimer: ReturnType<typeof setTimeout> | null;
  reconnectAttempts: number;
  visibilityListener: (() => void) | null;
  onlineListener: (() => void) | null;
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
  if (!session.active || isHidden()) return;
  session.watchdogTimer = setTimeout(() => {
    session.watchdogTimer = null;
    if (!session.active || isHidden()) return;
    setCatalogSync({ transport: "reconnecting" });
    closeCatalogSource(session);
    scheduleCatalogReconnect(session);
  }, 45000);
}

function enqueueCatalogWork(session: CatalogSession, task: () => Promise<void>): void {
  const run = session.work.then(async () => {
    if (!session.active) return;
    try {
      await task();
    } catch {
      // Catalog handlers are isolated.
    }
  });
  session.work = run.catch(() => {});
}

function clearCatalogReconnect(session: CatalogSession): void {
  session.reconnectTimer = clearTimer(session.reconnectTimer);
}

function scheduleCatalogReconnect(session: CatalogSession): void {
  if (!session.active || session.reconnectTimer) return;
  const attempt = session.reconnectAttempts++;
  const base = Math.min(15000, 500 * 2 ** Math.min(attempt, 5));
  session.reconnectTimer = setTimeout(() => {
    session.reconnectTimer = null;
    if (!session.active) return;
    openCatalogSource(session);
  }, base);
}

function openCatalogSource(session: CatalogSession): void {
  if (!session.active || session.source) return;
  if (typeof EventSource === "undefined") {
    setCatalogSync({ transport: "error" });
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
      setCatalogSync({ transport: "connected" });
      enqueueCatalogWork(session, async () => {
        for (const subscriber of [...session.subscribers]) {
          if (!subscriber.active) continue;
          try {
            await subscriber.handlers.onConnected?.(parsed ?? { type: "connected" });
            await subscriber.handlers.onReconcile?.(reason, parsed ?? { type: "connected" });
          } catch {
            // Handler errors are isolated.
          }
        }
      });
    };
    const onUpdated = (event: Event) => {
      if (!alive()) return;
      touch();
      const parsed = parseEvent("catalog.updated", event, "");
      if (!parsed) return;
      setCatalogSync({ transport: "connected", lastUpdatedAt: Date.now() });
      enqueueCatalogWork(session, async () => {
        for (const subscriber of [...session.subscribers]) {
          if (!subscriber.active) continue;
          try {
            await subscriber.handlers.onUpdated?.(parsed);
          } catch {
            // Handler errors are isolated.
          }
        }
      });
    };
    const onResync = (event: Event) => {
      if (!alive()) return;
      touch();
      const parsed = parseEvent("resync_required", event, "");
      enqueueCatalogWork(session, async () => {
        for (const subscriber of [...session.subscribers]) {
          if (!subscriber.active) continue;
          try {
            await subscriber.handlers.onReconcile?.("resync_required", parsed ?? { type: "resync_required" });
          } catch {
            // Handler errors are isolated.
          }
        }
      });
    };
    const onHeads = () => {
      if (alive()) touch();
    };
    const onError = () => {
      if (!alive()) return;
      clearCatalogWatchdog(session);
      setCatalogSync({ transport: "reconnecting" });
      closeCatalogSource(session);
      scheduleCatalogReconnect(session);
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
    setCatalogSync({ transport: "error" });
  }
}

function teardownCatalogSession(session: CatalogSession): void {
  if (!session.active) return;
  session.active = false;
  clearCatalogReconnect(session);
  clearCatalogWatchdog(session);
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
  enqueueCatalogWork(session, async () => {
    for (const subscriber of [...session.subscribers]) {
      if (!subscriber.active) continue;
      try {
        await subscriber.handlers.onReconcile?.(reason, event);
      } catch {
        // Handler errors are isolated.
      }
    }
  });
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
      work: Promise.resolve(),
      hadConnected: false,
      watchdogTimer: null,
      reconnectTimer: null,
      reconnectAttempts: 0,
      visibilityListener: null,
      onlineListener: null,
    };
    catalogSession = session;
    setCatalogSync({ transport: "connecting" });
    const activeSession = session;
    if (typeof document !== "undefined" && typeof document.addEventListener === "function") {
      activeSession.visibilityListener = () => {
        if (!activeSession.active) return;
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
        if (!activeSession.active) return;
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
