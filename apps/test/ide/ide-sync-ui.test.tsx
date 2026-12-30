// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { IdeFooter } from "../../src/features/ide/IdeFooter";
import type { IdeTabState } from "@/features/ide/domain/ide";
import { resetSyncStore, useSyncStore } from "../../src/store/sync-store";

const { requestReconcileMock } = vi.hoisted(() => ({ requestReconcileMock: vi.fn() }));

vi.mock("../../src/lib/project-sync", () => ({
  requestProjectSyncReconcile: (...args: unknown[]) => requestReconcileMock(...args),
}));

const activeTab: IdeTabState = {
  path: "src/main.ts",
  content: "const x = 1;",
  savedContent: "const x = 1;",
  binary: false,
  truncated: false,
  size: 12,
  loading: false,
};

function renderFooter() {
  return render(
    <IdeFooter
      projectId="p1"
      mode="highcode"
      revision={4}
      capabilities={null}
      lspServers={[]}
      activeTab={activeTab}
      cursorPos={{ line: 3, col: 7 }}
    />,
  );
}

beforeEach(() => {
  resetSyncStore();
  requestReconcileMock.mockClear();
});

afterEach(() => {
  cleanup();
  resetSyncStore();
});

describe("IdeFooter truthful sync status", () => {
  it("shows connecting as Syncing..., updates to Up to date only when synced, and preserves layout info", () => {
    useSyncStore.setState({
      projects: { p1: { transport: "connecting", resources: {} } },
      catalog: { transport: "idle" },
    });
    const { rerender } = renderFooter();
    expect(screen.getByText("High-Code · r4")).toBeInTheDocument();
    expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Syncing...");
    expect(screen.getByText("Ln 3, Col 7")).toBeInTheDocument();
    expect(screen.getByText(/Sandbox: blocked · LSP: unavailable/)).toBeInTheDocument();

    useSyncStore.setState({
      projects: {
        p1: {
          transport: "connected",
          resources: { base: { state: "synced" }, source: { state: "pending" } },
        },
      },
      catalog: { transport: "idle" },
    });
    rerender(
      <IdeFooter
        projectId="p1"
        mode="highcode"
        revision={4}
        capabilities={null}
        lspServers={[]}
        activeTab={activeTab}
        cursorPos={{ line: 3, col: 7 }}
      />,
    );
    expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Syncing...");

    useSyncStore.setState({
      projects: {
        p1: {
          transport: "connected",
          resources: { base: { state: "synced" }, source: { state: "synced" } },
        },
      },
      catalog: { transport: "idle" },
    });
    rerender(
      <IdeFooter
        projectId="p1"
        mode="highcode"
        revision={4}
        capabilities={null}
        lspServers={[]}
        activeTab={activeTab}
        cursorPos={{ line: 3, col: 7 }}
      />,
    );
    const status = screen.getByTestId("ide-sync-status");
    expect(status).toHaveTextContent("Sync: Up to date");
    expect(status).toHaveAttribute("title", expect.stringContaining("All changes are synced"));
    expect(screen.queryByRole("button", { name: "Retry sync" })).not.toBeInTheDocument();
  });

  it("shows Conflict, Reconnecting..., Sync failed, and Signed out truthfully with retry fallback", () => {
    useSyncStore.setState({
      projects: {
        p1: {
          transport: "connected",
          resources: { base: { state: "synced" }, source: { state: "conflict" } },
        },
      },
      catalog: { transport: "idle" },
    });
    const { rerender } = renderFooter();
    expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Conflict");
    expect(screen.getByTestId("ide-sync-status")).toHaveAttribute("title", expect.stringContaining("Conflict"));

    useSyncStore.setState({
      projects: {
        p1: {
          transport: "reconnecting",
          resources: { base: { state: "synced" }, source: { state: "synced" } },
        },
      },
      catalog: { transport: "idle" },
    });
    rerender(
      <IdeFooter
        projectId="p1"
        mode="highcode"
        revision={4}
        capabilities={null}
        lspServers={[]}
        activeTab={activeTab}
        cursorPos={{ line: 3, col: 7 }}
      />,
    );
    expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Reconnecting...");

    useSyncStore.setState({
      projects: {
        p1: {
          transport: "connected",
          resources: { base: { state: "synced" }, source: { state: "error", error: "Network down" } },
        },
      },
      catalog: { transport: "idle" },
    });
    rerender(
      <IdeFooter
        projectId="p1"
        mode="highcode"
        revision={4}
        capabilities={null}
        lspServers={[]}
        activeTab={activeTab}
        cursorPos={{ line: 3, col: 7 }}
      />,
    );
    expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Sync failed");
    expect(screen.getByTestId("ide-sync-status")).toHaveAttribute("title", expect.stringContaining("Network down"));
    fireEvent.click(screen.getByRole("button", { name: "Retry sync" }));
    expect(requestReconcileMock).toHaveBeenCalledWith("p1", "manual");

    useSyncStore.setState({
      projects: { p1: { transport: "unauthorized", resources: {} } },
      catalog: { transport: "idle" },
    });
    rerender(
      <IdeFooter
        projectId="p1"
        mode="highcode"
        revision={4}
        capabilities={null}
        lspServers={[]}
        activeTab={activeTab}
        cursorPos={{ line: 3, col: 7 }}
      />,
    );
    expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Signed out");
  });
});
