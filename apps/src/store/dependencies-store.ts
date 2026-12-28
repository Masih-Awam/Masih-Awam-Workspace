import { create } from "zustand";
import { fetchConnectorsInventory, skipConnectorUpdate } from "@/adapters/connectors-api";
import {
  fetchDependencyOperation,
  fetchDependencyOperations,
  fetchToolchainsInventory,
  retryDependencyOperation,
  startDependencyOperation,
  type OperationResult,
} from "@/adapters/dependencies-api";
import { fetchToolchainsApi, type ToolchainItem } from "@/adapters/codegen-api";
import type { Connector } from "@/domain/connectors";
import {
  isActiveOperation,
  mergeOperationEvents,
  type ApiProblem,
  type DependencyAction,
  type DependencyKind,
  type DependencyOperation,
} from "@/domain/dependencies";

type LoadStatus = "idle" | "loading" | "ready" | "error";

interface DependenciesState {
  connectors: Connector[];
  connectorsStatus: LoadStatus;
  connectorsError: string | null;
  connectorsRefreshing: boolean;
  toolchains: ToolchainItem[];
  toolchainsStatus: LoadStatus;
  toolchainsError: string | null;
  toolchainsRefreshing: boolean;
  operations: Record<string, DependencyOperation>;
  operationOrder: string[];
  operationEventsCursor: Record<string, number>;
  operationsLoaded: boolean;
  operationsLoading: boolean;
  operationsError: string | null;
  actionError: ApiProblem | null;
  actionPending: boolean;
  loadConnectors: (signal?: AbortSignal, refresh?: boolean) => Promise<void>;
  loadToolchains: (signal?: AbortSignal, refresh?: boolean) => Promise<void>;
  refreshConnectors: (signal?: AbortSignal) => Promise<void>;
  refreshToolchains: (signal?: AbortSignal) => Promise<void>;
  loadOperations: (signal?: AbortSignal) => Promise<void>;
  startOperation: (req: {
    kind: DependencyKind;
    targetId: string;
    action: DependencyAction;
    profiles?: string[];
  }, signal?: AbortSignal) => Promise<OperationResult>;
  retryOperation: (id: string, signal?: AbortSignal) => Promise<OperationResult>;
  pollOperation: (id: string, signal?: AbortSignal) => Promise<void>;
  clearActionError: () => void;
  skipConnectorUpdate: (engine: string) => Promise<void>;
  reset: () => void;
}

let connectorsGen = 0;
let toolchainsGen = 0;
let operationsGen = 0;
let sessionGen = 0;
let inflightConnectors: Promise<void> | null = null;
let inflightToolchains: Promise<void> | null = null;

function upsertOperation(
  state: Pick<DependenciesState, "operations" | "operationOrder" | "operationEventsCursor">,
  incoming: DependencyOperation,
): Pick<DependenciesState, "operations" | "operationOrder" | "operationEventsCursor"> {
  const existing = state.operations[incoming.id];
  const merged = mergeOperationEvents(existing, incoming);
  const order = state.operationOrder.includes(incoming.id)
    ? state.operationOrder
    : [incoming.id, ...state.operationOrder];
  // Advance the cursor only to a sequence actually delivered by the server response.
  // List summaries (no events field) and merged cached events must never skip unseen lines.
  const delivered = Array.isArray(incoming.events) ? incoming.events : [];
  const previousCursor = state.operationEventsCursor[incoming.id] ?? 0;
  const nextCursor = delivered.length > 0
    ? Math.max(previousCursor, ...delivered.map((event) => event.sequence))
    : previousCursor;
  return {
    operations: { ...state.operations, [incoming.id]: merged },
    operationOrder: order.slice(0, 50),
    operationEventsCursor: {
      ...state.operationEventsCursor,
      [incoming.id]: nextCursor,
    },
  };
}

function problemFromFailure(problem?: ApiProblem, message = "Dependency operation failed."): ApiProblem {
  return problem ?? { status: 0, code: "request_failed", message };
}

export const useDependenciesStore = create<DependenciesState>()((set, get) => ({
  connectors: [],
  connectorsStatus: "idle",
  connectorsError: null,
  connectorsRefreshing: false,
  toolchains: [],
  toolchainsStatus: "idle",
  toolchainsError: null,
  toolchainsRefreshing: false,
  operations: {},
  operationOrder: [],
  operationEventsCursor: {},
  operationsLoaded: false,
  operationsLoading: false,
  operationsError: null,
  actionError: null,
  actionPending: false,

  loadConnectors: (signal, refresh = false) => {
    if (!refresh && inflightConnectors && get().connectorsStatus === "loading") return inflightConnectors;
    const gen = ++connectorsGen;
    if (refresh) set({ connectorsRefreshing: true });
    else set({ connectorsStatus: "loading", connectorsError: null });
    const task = fetchConnectorsInventory(signal, refresh).then((res) => {
      if (gen !== connectorsGen) return;
      if (signal?.aborted) {
        set((state) => refresh
          ? { connectorsRefreshing: false }
          : { connectorsStatus: state.connectors.length > 0 ? "ready" : "idle", connectorsError: null });
        return;
      }
      if (res.ok) {
        void import("@/store/connectors-store").then(({ useConnectorsStore }) => {
          useConnectorsStore.setState({ items: res.items, status: "ready", message: null });
        });
        set({
          connectors: res.items,
          connectorsStatus: "ready",
          connectorsError: null,
          connectorsRefreshing: false,
        });
      } else {
        if (res.code === "aborted") return;
        set((state) => ({
          connectorsStatus: refresh && state.connectors.length > 0 && signal?.aborted !== true && res.code === "aborted" ? state.connectorsStatus : "error",
          connectorsError: res.message,
          connectorsRefreshing: false,
        }));
      }
    });
    inflightConnectors = task;
    void task.finally(() => {
      if (inflightConnectors === task) inflightConnectors = null;
    });
    return task;
  },

  loadToolchains: (signal, refresh = false) => {
    if (!refresh && inflightToolchains && get().toolchainsStatus === "loading") return inflightToolchains;
    const gen = ++toolchainsGen;
    if (refresh) set({ toolchainsRefreshing: true });
    else set({ toolchainsStatus: "loading", toolchainsError: null });
    const request = refresh
      ? fetchToolchainsInventory(signal, true).then((res) =>
          res.ok
            ? { ok: true as const, items: res.items }
            : { ok: false as const, message: res.message, code: res.code },
        )
      : fetchToolchainsApi(signal).then((res) =>
          res.ok ? { ok: true as const, items: res.items } : { ok: false as const, message: res.message, code: "load_failed" },
        );
    const task = request.then((res) => {
      if (gen !== toolchainsGen) return;
      if (signal?.aborted) {
        set((state) => refresh
          ? { toolchainsRefreshing: false }
          : { toolchainsStatus: state.toolchains.length > 0 ? "ready" : "idle", toolchainsError: null });
        return;
      }
      if (res.ok) {
        set({
          toolchains: res.items,
          toolchainsStatus: "ready",
          toolchainsError: null,
          toolchainsRefreshing: false,
        });
      } else {
        if (res.code === "aborted") return;
        set({ toolchainsStatus: "error", toolchainsError: res.message, toolchainsRefreshing: false });
      }
    });
    inflightToolchains = task;
    void task.finally(() => {
      if (inflightToolchains === task) inflightToolchains = null;
    });
    return task;
  },

  refreshConnectors: (signal) => get().loadConnectors(signal, true),
  refreshToolchains: (signal) => get().loadToolchains(signal, true),

  loadOperations: async (signal) => {
    const gen = ++operationsGen;
    set({ operationsLoading: true, operationsError: null });
    const res = await fetchDependencyOperations({ limit: 20 }, signal);
    if (gen !== operationsGen) return;
    if (!res.ok) {
      if (res.problem.code === "aborted") return;
      set({ operationsLoading: false, operationsError: res.message });
      return;
    }
    set((state) => {
      const operations = { ...state.operations };
      const operationEventsCursor = { ...state.operationEventsCursor };
      const serverIds: string[] = [];
      for (const op of res.operations) {
        const existing = operations[op.id];
        const preservedEvents = existing?.events?.length
          ? existing.events
          : undefined;
        operations[op.id] = {
          ...op,
          ...(preservedEvents
            ? {
                events: preservedEvents,
                latestSequence: Math.max(op.latestSequence, existing?.latestSequence ?? 0),
              }
            : {}),
        };
        // Summary responses carry no events, so keep the delivered-sequence cursor unchanged.
        if (!(op.id in operationEventsCursor)) operationEventsCursor[op.id] = 0;
        if (!serverIds.includes(op.id)) serverIds.push(op.id);
      }
      // Keep newest first as returned by server while preserving newly started local operations.
      const rest = state.operationOrder.filter((id) => !serverIds.includes(id));
      return {
        operations,
        operationEventsCursor,
        operationOrder: [...serverIds, ...rest].slice(0, 50),
        operationsLoaded: true,
        operationsLoading: false,
        operationsError: null,
      };
    });
  },

  startOperation: async (req, signal) => {
    const gen = sessionGen;
    set({ actionPending: true, actionError: null });
    const res = await startDependencyOperation(req, signal);
    if (gen !== sessionGen) return res;
    if (res.ok) {
      set((state) => ({
        ...upsertOperation(state, res.operation),
        actionPending: false,
        actionError: null,
      }));
    } else if (res.problem.code !== "aborted") {
      set({ actionPending: false, actionError: res.problem });
    } else {
      set({ actionPending: false });
    }
    return res;
  },

  retryOperation: async (id, signal) => {
    const gen = sessionGen;
    set({ actionPending: true, actionError: null });
    const res = await retryDependencyOperation(id, signal);
    if (gen !== sessionGen) return res;
    if (res.ok) {
      set((state) => ({
        ...upsertOperation(state, res.operation),
        actionPending: false,
        actionError: null,
      }));
    } else if (res.problem.code !== "aborted") {
      set({ actionPending: false, actionError: res.problem });
    } else {
      set({ actionPending: false });
    }
    return res;
  },

  pollOperation: async (id, signal) => {
    const gen = sessionGen;
    const state = get();
    const existing = state.operations[id];
    const cursor = state.operationEventsCursor[id] ?? 0;
    const res = await fetchDependencyOperation(id, cursor, signal);
    if (gen !== sessionGen) return;
    if (!res.ok) {
      if (res.problem.code === "aborted") return;
      // Polling errors are separate from inventory errors and do not erase operation state.
      return;
    }
    const wasActive = isActiveOperation(existing);
    const nowTerminal = !isActiveOperation(res.operation);
    set((current) => upsertOperation(current, res.operation));
    if (wasActive && nowTerminal) {
      if (res.operation.kind === "connector") void get().loadConnectors(undefined, false);
      else void get().loadToolchains(undefined, false);
    }
  },

  clearActionError: () => set({ actionError: null }),

  skipConnectorUpdate: async (engine) => {
    set({ actionPending: true, actionError: null });
    const res = await skipConnectorUpdate(engine);
    if (!res.ok) {
      set({ actionPending: false, actionError: { status: 400, code: "skip_failed", message: res.message } });
      return;
    }
    await get().loadConnectors(undefined, false);
    set({ actionPending: false });
  },

  reset: () => {
    connectorsGen++;
    toolchainsGen++;
    operationsGen++;
    sessionGen++;
    inflightConnectors = null;
    inflightToolchains = null;
    set({
      connectors: [], connectorsStatus: "idle", connectorsError: null, connectorsRefreshing: false,
      toolchains: [], toolchainsStatus: "idle", toolchainsError: null, toolchainsRefreshing: false,
      operations: {}, operationOrder: [], operationEventsCursor: {},
      operationsLoaded: false, operationsLoading: false, operationsError: null,
      actionError: null, actionPending: false,
    });
  },
}));

export function selectOperationsForKind(
  state: Pick<DependenciesState, "operations" | "operationOrder">,
  kind: DependencyKind,
): DependencyOperation[] {
  return state.operationOrder
    .map((id) => state.operations[id])
    .filter((op): op is DependencyOperation => Boolean(op) && op.kind === kind);
}

export function selectActiveOperationForTarget(
  state: Pick<DependenciesState, "operations" | "operationOrder">,
  kind: DependencyKind,
  targetId: string,
): DependencyOperation | undefined {
  return state.operationOrder
    .map((id) => state.operations[id])
    .find((op) => op && op.kind === kind && op.targetId === targetId && isActiveOperation(op));
}

export { problemFromFailure };
