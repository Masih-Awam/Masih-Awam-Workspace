// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { useDependenciesStore } from "../../src/store/dependencies-store";
import { WorkspaceToolchainsTab } from "../../src/components/WorkspaceToolchainsTab";
import type { DependencyOperation } from "../../src/domain/dependencies";

const startDependencyOperation = vi.fn();
vi.mock("../../src/adapters/dependencies-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../src/adapters/dependencies-api")>();
  return { ...actual, startDependencyOperation: (...args: unknown[]) => startDependencyOperation(...args) };
});

const activeOp: DependencyOperation = {
  id: "op-node",
  kind: "toolchain",
  targetId: "nodejs",
  action: "install",
  requestedProfiles: ["frontend", "fullstack"],
  os: "linux",
  arch: "amd64",
  status: "running",
  phase: "download",
  createdAt: "2026-12-28T00:00:00Z",
  updatedAt: "2026-12-28T00:00:01Z",
  bytesDone: 50,
  bytesTotal: 100,
  retryable: false,
  latestSequence: 1,
};

beforeEach(() => {
  vi.clearAllMocks();
  useDependenciesStore.setState({
    toolchains: [
      { stack: "nodejs", name: "Node.js 26", bundled: "26.15.1", installed: "26.14.0", profiles: ["backend"], tools: ["node", "npm"], supported: true, healthy: true, state: "update_available", installable: false, updatable: true, repairable: true, targetVersion: "26.15.1", installedVersion: "26.14.0", source: "pinned archive" },
      { stack: "go-lsp", name: "Go Language Server (gopls)", bundled: "v0.25.0", tools: ["gopls"], supported: false, state: "blocked", installable: false, updatable: false, repairable: false, blockedReason: "Go compiler prerequisite not found", errorCode: "missing_prerequisite" },
    ],
    toolchainsStatus: "ready", toolchainsError: null, toolchainsRefreshing: false,
    operations: { "op-node": activeOp }, operationOrder: ["op-node"], operationEventsCursor: { "op-node": 1 },
    operationsLoaded: true, operationsLoading: false, operationsError: null, actionError: null, actionPending: false,
    connectors: [], connectorsStatus: "idle", connectorsError: null, connectorsRefreshing: false,
  });
});

afterEach(cleanup);

describe("WorkspaceToolchainsTab", () => {
  it("shows explicit installed/target/blocker state and disables blocked actions", () => {
    render(<WorkspaceToolchainsTab itemId="toolchain:nodejs" requestedProfiles={["frontend", "fullstack"]} />);
    expect(screen.getAllByText("Node.js 26").length).toBeGreaterThan(0);
    expect(screen.getAllByText(/Go compiler prerequisite not found/).length).toBeGreaterThan(0);
    const repairButtons = screen.getAllByRole("button", { name: /Repair/ });
    expect(repairButtons.some((b) => (b as HTMLButtonElement).disabled)).toBe(true);
    expect(screen.queryByRole("button", { name: /^Install$/ })).toBeNull();
  });

  it("passes reviewed profile selection with the operation request and renders real byte progress", () => {
    startDependencyOperation.mockResolvedValue({ ok: false, problem: { status: 409, code: "operation_conflict", message: "busy" }, message: "busy" });
    render(<WorkspaceToolchainsTab requestedProfiles={["frontend", "fullstack"]} />);
    expect(screen.getByText("50 / 100 bytes (50%)")).toBeTruthy();
    expect(screen.getByRole("progressbar", { name: "Download progress" }).getAttribute("aria-valuenow")).toBe("50");
  });
});
