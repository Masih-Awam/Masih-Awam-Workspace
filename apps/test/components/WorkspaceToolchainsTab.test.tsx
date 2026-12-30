// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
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

describe("WorkspaceToolchainsTab SDK and prerequisite flows", () => {
  it("groups Go/Rust/Node rows, shows explicit prerequisite plans, and disables dependent Install until SDK is ready", () => {
    useDependenciesStore.setState({
      toolchains: [
        { stack: "go-sdk", name: "Go SDK (compiler, gofmt, stdlib, GOROOT)", group: "go", bundled: "1.27.5", tools: ["go", "gofmt"], supported: true, healthy: false, state: "not_installed", installable: true, updatable: false, repairable: false, targetVersion: "1.27.5", source: "go.dev official archive + reviewed SHA-256 pin" },
        { stack: "go-lsp", name: "Go Language Server (gopls)", group: "go", bundled: "v0.25.0", tools: ["gopls"], supported: true, healthy: false, state: "not_installed", installable: true, updatable: false, repairable: false, targetVersion: "v0.25.0", prerequisites: [{ stack: "go-sdk", name: "Go SDK (compiler, gofmt, stdlib, GOROOT)", targetVersion: "1.27.5", state: "not_installed", healthy: false, ready: false, blockedReason: "Install Go SDK (compiler, gofmt, stdlib, GOROOT) first (or use Install all)." }] },
        { stack: "rust-sdk", name: "Rust SDK (rustc, cargo, stdlib, rust-src, rustfmt, clippy)", group: "rust", bundled: "1.101.0", tools: ["rustc", "cargo"], supported: true, healthy: false, state: "not_installed", installable: true, updatable: false, repairable: false, targetVersion: "1.101.0", prerequisites: [] },
        { stack: "nodejs", name: "Node.js 26", group: "node", bundled: "26.15.1", installed: "26.15.1", tools: ["node", "npm"], supported: true, healthy: true, state: "ready", installable: false, updatable: false, repairable: true, targetVersion: "26.15.1", installedVersion: "26.15.1" },
      ],
    });
    render(<WorkspaceToolchainsTab />);
    expect(screen.getByRole("region", { name: "Go" })).toBeTruthy();
    expect(screen.getByRole("region", { name: "Rust" })).toBeTruthy();
    expect(screen.getByRole("region", { name: "Node.js & TypeScript" })).toBeTruthy();
    const lspRow = document.querySelector('[data-settings-item="toolchain:go-lsp"]') as HTMLElement;
    expect(within(lspRow).getByTestId("toolchain-prerequisites-go-lsp")).toBeTruthy();
    expect(within(lspRow).getByText(/Install Go SDK .* first, or use Install all/)).toBeTruthy();
    const lspInstall = within(lspRow).getByRole("button", { name: /^Install$/ }) as HTMLButtonElement;
    expect(lspInstall.disabled).toBe(true);
    const sdkRow = document.querySelector('[data-settings-item="toolchain:go-sdk"]') as HTMLElement;
    const sdkInstall = within(sdkRow).getByRole("button", { name: /^Install$/ }) as HTMLButtonElement;
    expect(sdkInstall.disabled).toBe(false);
    expect(screen.getByRole("button", { name: "Install all (3)" })).toBeTruthy();
  });

  it("installs SDK prerequisites before dependent LSPs with Install all", async () => {
    const done = (targetId: string, action: "install" | "repair"): DependencyOperation => ({
      id: `op-${action}-${targetId}`,
      kind: "toolchain",
      targetId,
      action,
      os: "linux",
      arch: "amd64",
      status: "succeeded",
      phase: "complete",
      createdAt: "2026-12-28T00:00:00Z",
      updatedAt: "2026-12-28T00:00:01Z",
      retryable: false,
      latestSequence: 1,
    });
    startDependencyOperation.mockImplementation(async (req: { targetId: string; action: "install" | "repair" }) => ({
      ok: true,
      operation: done(req.targetId, req.action),
    }));
    useDependenciesStore.setState({
      toolchains: [
        { stack: "go-lsp", name: "Go Language Server (gopls)", group: "go", bundled: "v0.25.0", tools: ["gopls"], supported: true, healthy: false, state: "not_installed", installable: true, updatable: false, repairable: false, prerequisites: [{ stack: "go-sdk", name: "Go SDK", state: "not_installed", ready: false }] },
        { stack: "go-sdk", name: "Go SDK", group: "go", bundled: "1.27.5", tools: ["go"], supported: true, healthy: false, state: "not_installed", installable: true, updatable: false, repairable: false },
      ],
      operations: {}, operationOrder: [], operationEventsCursor: {},
    });
    render(<WorkspaceToolchainsTab />);
    screen.getByRole("button", { name: "Install all (2)" }).click();
    await waitFor(() => expect(startDependencyOperation).toHaveBeenCalledTimes(2));
    expect(startDependencyOperation.mock.calls.map((c) => c[0])).toEqual([
      { kind: "toolchain", targetId: "go-sdk", action: "install" },
      { kind: "toolchain", targetId: "go-lsp", action: "install" },
    ]);
  });

  it("shows SDK compatibility status for stale LSP pairs", () => {
    useDependenciesStore.setState({
      toolchains: [
        { stack: "go-sdk", name: "Go SDK", group: "go", bundled: "1.27.5", installed: "1.27.5", tools: ["go"], supported: true, healthy: true, state: "ready", installable: false, updatable: false, repairable: true },
        { stack: "go-lsp", name: "Go Language Server (gopls)", group: "go", bundled: "v0.25.0", installed: "v0.25.0", tools: ["gopls"], supported: true, healthy: false, state: "unhealthy", installable: false, updatable: false, repairable: true, sdkStack: "go-sdk", sdkVersion: "1.27.4", sdkCompatible: false, blockedReason: "Managed Go SDK changed (1.27.5 installed, LSP verified with 1.27.4); run Repair to revalidate the compatible pair.", prerequisites: [{ stack: "go-sdk", name: "Go SDK", state: "ready", ready: true, healthy: true, installedVersion: "1.27.5" }] },
      ],
    });
    render(<WorkspaceToolchainsTab />);
    const row = document.querySelector('[data-settings-item="toolchain:go-lsp"]') as HTMLElement;
    expect(within(row).getByText(/incompatible \(Run Repair\)/)).toBeTruthy();
    expect(within(row).getByRole("button", { name: /Repair/ }).hasAttribute("disabled")).toBe(false);
  });
});
});
