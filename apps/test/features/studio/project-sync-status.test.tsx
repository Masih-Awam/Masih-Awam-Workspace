// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const requestProjectSyncReconcile = vi.hoisted(() => vi.fn());

vi.mock("@/lib/project-sync", () => ({
  subscribeProjectSync: vi.fn(() => () => {}),
  subscribeCatalogSync: vi.fn(() => () => {}),
  requestProjectSyncReconcile,
}));

import { ProjectSyncStatus } from "@/features/studio/shell/ProjectSyncStatus";
import { useProjectsStore } from "@/shared/state/projects-store";
import {
  resetSyncStore,
  setProjectSyncResource,
  setProjectSyncTransport,
} from "@/store/sync-store";

describe("ProjectSyncStatus", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    resetSyncStore();
    useProjectsStore.getState().reset();
  });
  afterEach(cleanup);

  it("shows truthful compact states, local conflict override, and manual retry", () => {
    setProjectSyncTransport("p1", "connected");
    setProjectSyncResource("p1", "base", "synced");
    setProjectSyncResource("p1", "model", "synced");
    render(<ProjectSyncStatus projectId="p1" />);
    expect(screen.getByText("Sync: Up to date")).toBeInTheDocument();

    act(() => setProjectSyncResource("p1", "base", "pending"));
    expect(screen.getByText("Sync: Syncing...")).toBeInTheDocument();

    act(() => {
      setProjectSyncResource("p1", "base", "synced");
      setProjectSyncResource("p1", "model", "synced");
      setProjectSyncTransport("p1", "reconnecting");
    });
    expect(screen.getByText("Sync: Reconnecting...")).toBeInTheDocument();

    act(() => {
      setProjectSyncTransport("p1", "connected");
      setProjectSyncResource("p1", "model", "conflict");
    });
    expect(screen.getByText("Sync: Conflict")).toBeInTheDocument();

    act(() => setProjectSyncResource("p1", "model", "error", "Remote read failed"));
    expect(screen.getByText("Sync: Sync failed")).toBeInTheDocument();
    expect(screen.getByTitle("Remote read failed")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Retry sync" }));
    expect(requestProjectSyncReconcile).toHaveBeenCalledWith("p1");

    act(() => setProjectSyncResource("p1", "model", "synced"));
    expect(screen.getByText("Sync: Up to date")).toBeInTheDocument();
    act(() => useProjectsStore.setState({ remoteVersion: { p1: 4 } }));
    expect(screen.queryByText("Sync: Up to date")).not.toBeInTheDocument();
    expect(screen.getByText("Sync: Conflict")).toBeInTheDocument();
  });
});
