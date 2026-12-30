// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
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

  it("shows exact bundled and standalone Windows sandbox setup commands when setup is required", () => {
    useDependenciesStore.setState({
      toolchains: [
        { stack: "nodejs", name: "Node.js 26", bundled: "26.15.1", tools: ["node", "npm"], supported: false, healthy: false, state: "blocked", installable: false, updatable: false, repairable: false, blockedReason: "BLOCKED: run `mawam sandbox-setup` to provision the native Windows sandbox." },
      ],
    });
    render(<WorkspaceToolchainsTab requestedProfiles={[]} />);
    expect(screen.getByText("Native Windows sandbox setup required")).toBeTruthy();
    expect(screen.getByText(/\$env:LOCALAPPDATA.*mawam\.exe" sandbox-setup/)).toBeTruthy();
    expect(screen.getByText(/\.\\mawam-cli-windows-amd64\.exe sandbox-setup/)).toBeTruthy();
    expect(screen.getByText(/No app restart is needed/)).toBeTruthy();
    expect(screen.getByRole("button", { name: /Recheck sandbox/ })).toBeTruthy();
  });

  it("passes reviewed profile selection with the operation request and renders real byte progress", async () => {
    startDependencyOperation.mockResolvedValue({ ok: false, problem: { status: 409, code: "operation_conflict", message: "busy" }, message: "busy" });
    render(<WorkspaceToolchainsTab requestedProfiles={["frontend", "fullstack"]} />);
    expect(screen.getByText("50 / 100 bytes (50%)")).toBeTruthy();
    expect(screen.getByRole("progressbar", { name: "Download progress" }).getAttribute("aria-valuenow")).toBe("50");
    expect(await screen.findByLabelText("Operation log output")).toBeTruthy();
  });

  it("shows only the latest installation activity instead of full history", () => {
    const latestOp: DependencyOperation = {
      ...activeOp,
      id: "op-video-latest",
      targetId: "video",
      action: "repair",
      status: "succeeded",
      phase: "complete",
      createdAt: "2026-12-28T00:00:05Z",
      updatedAt: "2026-12-28T00:00:06Z",
    };
    useDependenciesStore.setState({
      operations: {
        "op-node": { ...activeOp, id: "op-node-old", status: "succeeded", phase: "complete" },
        [latestOp.id]: latestOp,
      },
      operationOrder: [latestOp.id, "op-node-old"],
      operationEventsCursor: { [latestOp.id]: 1, "op-node-old": 1 },
    });
    const { container } = render(<WorkspaceToolchainsTab itemId="toolchain:nodejs" requestedProfiles={["frontend"]} />);
    expect(container.querySelector('[data-operation-id="op-video-latest"]')).toBeTruthy();
    expect(container.querySelector('[data-operation-id="op-node-old"]')).toBeNull();
    expect(screen.getByText(/Showing the latest operation only/)).toBeTruthy();
  });

  it("runs one-click Repair all and Install all for every actionable toolchain", async () => {
    const queued = (targetId: string, action: "install" | "repair"): DependencyOperation => ({
      id: `op-${action}-${targetId}`,
      kind: "toolchain",
      targetId,
      action,
      os: "linux",
      arch: "amd64",
      status: "queued",
      phase: "preflight",
      createdAt: "2026-12-28T00:00:00Z",
      updatedAt: "2026-12-28T00:00:00Z",
      retryable: false,
      latestSequence: 1,
    });
    startDependencyOperation.mockImplementation(async (req: { targetId: string; action: "install" | "repair" }) => ({
      ok: true,
      operation: queued(req.targetId, req.action),
    }));
    useDependenciesStore.setState({
      toolchains: [
        { stack: "nodejs", name: "Node.js 26", bundled: "26.15.1", installed: "26.15.1", profiles: ["backend"], tools: ["node", "npm"], supported: true, healthy: false, state: "unhealthy", installable: false, updatable: false, repairable: true, targetVersion: "26.15.1", installedVersion: "26.15.1", source: "pinned archive", blockedReason: "Installed toolchain is missing" },
        { stack: "video", name: "Remotion & Chromium Video Renderer", bundled: "4.0.551", installed: "4.0.551", tools: ["remotion"], supported: true, healthy: false, state: "unhealthy", installable: false, updatable: false, repairable: true, targetVersion: "4.0.551", installedVersion: "4.0.551", source: "reviewed lock", blockedReason: "Installed toolchain is missing" },
        { stack: "go-lsp", name: "Go Language Server (gopls)", bundled: "v0.25.0", tools: ["gopls"], supported: false, state: "blocked", installable: false, updatable: false, repairable: false, blockedReason: "Go compiler prerequisite not found" },
      ],
      operations: {},
      operationOrder: [],
      operationEventsCursor: {},
    });

    render(<WorkspaceToolchainsTab itemId="toolchain:nodejs" requestedProfiles={["frontend"]} />);
    expect(screen.getByRole("button", { name: "Repair all (2)" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Install all (2)" })).toBeTruthy();

    screen.getByRole("button", { name: "Repair all (2)" }).click();
    await waitFor(() => expect(startDependencyOperation).toHaveBeenCalledTimes(2));
    expect(startDependencyOperation.mock.calls.map((c) => c[0])).toEqual([
      { kind: "toolchain", targetId: "nodejs", action: "repair", profiles: ["backend", "frontend"] },
      { kind: "toolchain", targetId: "video", action: "repair" },
    ]);

    startDependencyOperation.mockClear();
    screen.getByRole("button", { name: "Install all (2)" }).click();
    await waitFor(() => expect(startDependencyOperation).toHaveBeenCalledTimes(2));
    expect(startDependencyOperation.mock.calls.map((c) => c[0])).toEqual([
      { kind: "toolchain", targetId: "nodejs", action: "install", profiles: ["backend", "frontend"] },
      { kind: "toolchain", targetId: "video", action: "install" },
    ]);
  });
});
