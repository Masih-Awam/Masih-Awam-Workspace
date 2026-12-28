// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useDependenciesStore } from "../../src/store/dependencies-store";
import { useSettingsStore } from "../../src/store/settings-store";
import { WorkspaceDatabasesTab } from "../../src/components/WorkspaceDatabasesTab";
import type { DependencyOperation } from "../../src/domain/dependencies";

const startDependencyOperation = vi.fn();
const retryDependencyOperation = vi.fn();
vi.mock("../../src/adapters/dependencies-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../src/adapters/dependencies-api")>();
  return { ...actual, startDependencyOperation: (...args: unknown[]) => startDependencyOperation(...args), retryDependencyOperation: (...args: unknown[]) => retryDependencyOperation(...args) };
});

const failedOp: DependencyOperation = {
  id: "op-fail",
  kind: "connector",
  targetId: "sqlite",
  action: "install",
  os: "linux",
  arch: "amd64",
  status: "failed",
  phase: "checksum",
  createdAt: "2026-12-28T00:00:00Z",
  updatedAt: "2026-12-28T00:00:02Z",
  finishedAt: "2026-12-28T00:00:02Z",
  retryable: true,
  latestSequence: 1,
  error: { code: "trust_pin_missing", message: "Missing reviewed pin", remediation: "Update manifest", retryable: false },
  events: [{ sequence: 1, timestamp: "2026-12-28T00:00:01Z", level: "error", message: "missing pin" }],
};

beforeEach(() => {
  vi.clearAllMocks();
  useDependenciesStore.setState({
    connectors: [{
      engine: "sqlite", name: "SQLite", driver: "go-sqlite", bundled: "1.21.2",
      installed: "1.21.2", update: false, skipped: false,
      state: "ready", healthy: true, installable: false, updatable: false, repairable: true,
      source: "builtin", installedVersion: "1.21.2", targetVersion: "1.21.2", driverVersion: "1.21.2",
    }],
    connectorsStatus: "ready", connectorsError: null, connectorsRefreshing: false,
    operations: { "op-fail": failedOp }, operationOrder: ["op-fail"], operationEventsCursor: { "op-fail": 1 },
    operationsLoaded: true, operationsLoading: false, operationsError: null, actionError: null, actionPending: false,
  });
});

afterEach(cleanup);

describe("WorkspaceDatabasesTab", () => {
  it("shows per-item state and routes install/repair through the operation API", async () => {
    startDependencyOperation.mockResolvedValue({ ok: false, problem: { status: 422, code: "blocked", message: "blocked" }, message: "blocked" });
    render(<WorkspaceDatabasesTab />);
    expect(screen.getAllByText("SQLite").length).toBeGreaterThan(0);
    expect(screen.getByText(/embedded driver directly/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Repair/ }));
    expect(startDependencyOperation).toHaveBeenCalledWith({ kind: "connector", targetId: "sqlite", action: "repair" }, undefined);
  });

  it("keeps operation errors and logs visible and retries the same operation rather than refreshing inventory", async () => {
    retryDependencyOperation.mockResolvedValue({ ok: false, problem: { status: 409, code: "conflict", message: "busy" }, message: "busy" });
    render(<WorkspaceDatabasesTab />);
    fireEvent.click(screen.getByRole("button", { name: /Show logs for op-fail/ }));
    expect(screen.getAllByText(/Missing reviewed pin/).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/Update manifest/).length).toBeGreaterThan(0);
    expect(screen.getByText("op-fail", { exact: false })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Retry/ }));
    expect(retryDependencyOperation).toHaveBeenCalledWith("op-fail", undefined);
  });

  it("opens the target item context from the Settings store", async () => {
    useSettingsStore.getState().openSettings({ tab: "databases", itemId: "connector:sqlite" });
    render(<WorkspaceDatabasesTab itemId="connector:sqlite" />);
    const row = document.querySelector('[data-settings-item="connector:sqlite"]') as HTMLElement;
    expect(row).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(row));
  });
});
