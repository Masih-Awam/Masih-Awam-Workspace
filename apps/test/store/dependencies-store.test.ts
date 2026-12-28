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
