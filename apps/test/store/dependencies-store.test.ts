import { beforeEach, describe, expect, it, vi } from "vitest";
import type { DependencyOperation } from "../../src/domain/dependencies";

const fetchDependencyOperations = vi.fn();
const fetchDependencyOperation = vi.fn();
const startDependencyOperation = vi.fn();
const retryDependencyOperation = vi.fn();
const fetchConnectorsInventory = vi.fn();
const fetchToolchainsInventory = vi.fn();
const fetchToolchainsApi = vi.fn();
vi.mock("@/adapters/dependencies-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../src/adapters/dependencies-api")>();
  return {
    ...actual,
    fetchDependencyOperations: (...a: unknown[]) => fetchDependencyOperations(...a),
    fetchDependencyOperation: (...a: unknown[]) => fetchDependencyOperation(...a),
    startDependencyOperation: (...a: unknown[]) => startDependencyOperation(...a),
    retryDependencyOperation: (...a: unknown[]) => retryDependencyOperation(...a),
    fetchConnectorsInventory: (...a: unknown[]) => fetchConnectorsInventory(...a),
    fetchToolchainsInventory: (...a: unknown[]) => fetchToolchainsInventory(...a),
  };
});
vi.mock("@/adapters/connectors-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../src/adapters/connectors-api")>();
  return { ...actual, fetchConnectorsInventory: (...a: unknown[]) => fetchConnectorsInventory(...a) };
});
vi.mock("@/adapters/codegen-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../src/adapters/codegen-api")>();
  return { ...actual, fetchToolchainsApi: (...a: unknown[]) => fetchToolchainsApi(...a) };
});

const { useDependenciesStore } = await import("../../src/store/dependencies-store");

const summary: DependencyOperation = {
  id: "op-1", kind: "toolchain", targetId: "nodejs", action: "install", os: "linux", arch: "amd64",
  status: "running", phase: "download", createdAt: "2026-12-28T00:00:00Z", updatedAt: "2026-12-28T00:00:01Z", retryable: false, latestSequence: 4,
};
const detail: DependencyOperation = {
  ...summary, status: "failed", retryable: true,
  error: { code: "checksum_mismatch", message: "bad digest", remediation: "Retry", retryable: true },
  events: [{ sequence: 4, timestamp: "2026-12-28T00:00:01Z", level: "error", message: "bad digest" }],
};

beforeEach(() => {
  vi.clearAllMocks();
  useDependenciesStore.setState({
    connectors: [], connectorsStatus: "idle", connectorsError: null, connectorsRefreshing: false,
    toolchains: [], toolchainsStatus: "idle", toolchainsError: null, toolchainsRefreshing: false,
    operations: {}, operationOrder: [], operationEventsCursor: {}, operationsLoaded: false, operationsLoading: false,
    operationsError: null, actionError: null, actionPending: false,
  });
});

describe("dependencies store", () => {
  it("does not advance event cursor from summary-only list responses, so historical logs remain readable", async () => {
    fetchDependencyOperations.mockResolvedValue({ ok: true, operations: [summary] });
    fetchDependencyOperation.mockResolvedValue({ ok: true, operation: detail });
    fetchToolchainsApi.mockResolvedValue({ ok: true, items: [] });
    await useDependenciesStore.getState().loadOperations();
    expect(useDependenciesStore.getState().operationEventsCursor["op-1"]).toBe(0);
    await useDependenciesStore.getState().pollOperation("op-1");
    expect(fetchDependencyOperation).toHaveBeenCalledWith("op-1", 0, undefined);
    const op = useDependenciesStore.getState().operations["op-1"];
    expect(op.events?.[0].message).toBe("bad digest");
    expect(op.error?.code).toBe("checksum_mismatch");
    expect(useDependenciesStore.getState().operationEventsCursor["op-1"]).toBe(4);
  });

  it("merges newer list summaries without skipping cached event sequences", async () => {
    const cached: DependencyOperation = {
      ...summary,
      latestSequence: 2,
      events: [
        { sequence: 1, timestamp: "2026-12-28T00:00:00Z", level: "info", message: "queued" },
        { sequence: 2, timestamp: "2026-12-28T00:00:01Z", level: "info", message: "started" },
      ],
    };
    useDependenciesStore.setState({
      operations: { "op-1": cached },
      operationOrder: ["op-1"],
      operationEventsCursor: { "op-1": 2 },
      operationsLoaded: true,
    });
    fetchDependencyOperations.mockResolvedValue({
      ok: true,
      operations: [{ ...summary, latestSequence: 5, status: "running", updatedAt: "2026-12-28T00:00:05Z" }],
    });
    await useDependenciesStore.getState().loadOperations();
    let state = useDependenciesStore.getState();
    expect(state.operationEventsCursor["op-1"]).toBe(2);
    expect(state.operations["op-1"].events?.map((e) => e.sequence)).toEqual([1, 2]);
    expect(state.operations["op-1"].latestSequence).toBe(5);

    fetchDependencyOperation.mockResolvedValue({
      ok: true,
      operation: {
        ...summary,
        status: "failed",
        retryable: true,
        latestSequence: 5,
        events: [
          { sequence: 3, timestamp: "2026-12-28T00:00:02Z", level: "info", message: "download" },
          { sequence: 4, timestamp: "2026-12-28T00:00:03Z", level: "warn", message: "checksum" },
          { sequence: 5, timestamp: "2026-12-28T00:00:04Z", level: "error", message: "failed" },
        ],
      },
    });
    await useDependenciesStore.getState().pollOperation("op-1");
    expect(fetchDependencyOperation).toHaveBeenCalledWith("op-1", 2, undefined);
    state = useDependenciesStore.getState();
    expect(state.operationEventsCursor["op-1"]).toBe(5);
    expect(state.operations["op-1"].events?.map((e) => e.sequence)).toEqual([1, 2, 3, 4, 5]);
  });

  it("reset clears operations, cursors, and inventory caches", () => {
    useDependenciesStore.setState({
      connectors: [{ engine: "sqlite", name: "SQLite", bundled: "1.0.0", installed: "1.0.0" } as never],
      connectorsStatus: "ready",
      toolchains: [{ stack: "nodejs", name: "Node.js", bundled: "26.15.1" } as never],
      toolchainsStatus: "ready",
      operations: { "op-1": detail },
      operationOrder: ["op-1"],
      operationEventsCursor: { "op-1": 4 },
      operationsLoaded: true,
      actionError: { status: 502, code: "failed", message: "boom" },
    });
    useDependenciesStore.getState().reset();
    const state = useDependenciesStore.getState();
    expect(state.connectors).toEqual([]);
    expect(state.toolchains).toEqual([]);
    expect(state.operations).toEqual({});
    expect(state.operationOrder).toEqual([]);
    expect(state.operationEventsCursor).toEqual({});
    expect(state.operationsLoaded).toBe(false);
    expect(state.actionError).toBeNull();
    expect(state.connectorsStatus).toBe("idle");
    expect(state.toolchainsStatus).toBe("idle");
  });

  it("drops in-flight operation responses after account reset", async () => {
    let resolveStart!: (value: { ok: true; operation: DependencyOperation }) => void;
    startDependencyOperation.mockImplementation(
      () => new Promise((resolve) => { resolveStart = resolve; }),
    );
    const pending = useDependenciesStore.getState().startOperation({
      kind: "connector",
      targetId: "sqlite",
      action: "install",
    });
    useDependenciesStore.getState().reset();
    resolveStart({ ok: true, operation: detail });
    await pending;
    expect(useDependenciesStore.getState().operations).toEqual({});
    expect(useDependenciesStore.getState().operationOrder).toEqual([]);
    expect(useDependenciesStore.getState().actionPending).toBe(false);
  });

  it("retries an existing operation id instead of reloading history", async () => {
    fetchDependencyOperations.mockResolvedValue({ ok: true, operations: [detail] });
    fetchDependencyOperation.mockResolvedValue({ ok: true, operation: detail });
    const retried = { ...detail, id: "op-2", status: "queued" as const, previousOperationId: "op-1", events: undefined, latestSequence: 0 };
    retryDependencyOperation.mockResolvedValue({ ok: true, operation: retried });
    await useDependenciesStore.getState().loadOperations();
    await useDependenciesStore.getState().retryOperation("op-1");
    expect(retryDependencyOperation).toHaveBeenCalledWith("op-1", undefined);
    expect(useDependenciesStore.getState().operations["op-2"].previousOperationId).toBe("op-1");
    expect(fetchDependencyOperations).toHaveBeenCalledTimes(1);
  });
});
