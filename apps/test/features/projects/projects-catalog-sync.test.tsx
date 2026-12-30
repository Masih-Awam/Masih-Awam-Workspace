// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

type CatalogHandlers = {
  onConnected?: () => Promise<unknown> | void;
  onReconcile?: (...args: unknown[]) => Promise<unknown> | void;
  onUpdated?: (...args: unknown[]) => Promise<unknown> | void;
};

const h = vi.hoisted(() => ({
  handlers: null as CatalogHandlers | null,
  unsubscribe: vi.fn(),
  reconcileCatalog: vi.fn(async () => ({ ok: true as const, projects: [] })),
  requestCatalogSyncReconcile: vi.fn(),
  mockProjectsStore: Object.assign(vi.fn(), { getState: vi.fn() }),
  runtimeApi: { listRuntimeStatusesApi: vi.fn(async () => []), stopRuntimeApi: vi.fn() },
}));

vi.mock("@/lib/project-sync", () => ({
  subscribeCatalogSync: vi.fn((handlers: CatalogHandlers) => {
    h.handlers = handlers;
    return h.unsubscribe;
  }),
  subscribeProjectSync: vi.fn(() => () => {}),
  requestProjectSyncReconcile: vi.fn(),
  requestCatalogSyncReconcile: h.requestCatalogSyncReconcile,
}));
vi.mock("@/shared/state/projects-store", () => ({ useProjectsStore: h.mockProjectsStore }));
vi.mock("@/store/migrations-store", () => ({
  useMigrationsStore: { getState: () => ({ checkPublishStatus: vi.fn(async () => ({ ok: true })) }) },
}));
vi.mock("@/adapters/runtime-api", () => h.runtimeApi);
vi.mock("@/adapters/data-api", () => ({ saveConnection: vi.fn() }));
vi.mock("@/components/theme-toggle", () => ({ ThemeToggle: () => <button type="button">Theme</button> }));
vi.mock("@/components/use-is-dark", () => ({ useIsDark: () => false }));
vi.mock("@/components/user-menu", () => ({ UserMenu: () => <button type="button">User</button> }));
vi.mock("@/shared/components/database/DatabaseDialog", () => ({ DatabaseDialog: () => null }));

import { ProjectsPage } from "@/features/projects/ProjectsPage";
import { CatalogSyncStatus } from "@/features/projects/CatalogSyncStatus";
import { resetSyncStore, setCatalogSync } from "@/store/sync-store";

function makeState(catalogError: string | null = null) {
  return {
    projects: [],
    pending: {},
    status: "ready",
    error: null,
    catalogError,
    load: vi.fn(async () => {}),
    createProject: vi.fn(),
    renameProjectImmediately: vi.fn(),
    deleteProject: vi.fn(),
    setDatabase: vi.fn(),
    saveProject: vi.fn(),
    reconcileCatalog: h.reconcileCatalog,
  };
}

describe("ProjectsPage catalog sync", () => {
  let state: ReturnType<typeof makeState>;

  beforeEach(() => {
    vi.clearAllMocks();
    resetSyncStore();
    h.handlers = null;
    state = makeState();
    h.reconcileCatalog.mockResolvedValue({ ok: true, projects: [] });
    h.mockProjectsStore.mockImplementation((selector: (value: unknown) => unknown) => selector(state));
    h.mockProjectsStore.getState.mockReturnValue(state);
    Object.defineProperty(document, "hidden", { configurable: true, value: false });
  });
  afterEach(() => {
    cleanup();
    Object.defineProperty(document, "hidden", { configurable: true, value: false });
  });

  it("reconciles on connect and events, skips hidden updates, resumes on visibility, and cleans up", async () => {
    const view = render(
      <MemoryRouter>
        <ProjectsPage />
      </MemoryRouter>,
    );
    expect(screen.getByText("No projects yet. Create your first one.")).toBeInTheDocument();
    expect(h.handlers).not.toBeNull();

    await act(async () => {
      await h.handlers?.onConnected?.();
      await h.handlers?.onUpdated?.({ type: "catalog.updated" });
    });
    expect(h.reconcileCatalog).toHaveBeenCalledTimes(2);

    Object.defineProperty(document, "hidden", { configurable: true, value: true });
    await act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
      await h.handlers?.onReconcile?.();
    });
    expect(h.reconcileCatalog).toHaveBeenCalledTimes(2);

    Object.defineProperty(document, "hidden", { configurable: true, value: false });
    await act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
    });
    await waitFor(() => expect(h.reconcileCatalog).toHaveBeenCalledTimes(3));

    view.unmount();
    expect(h.unsubscribe).toHaveBeenCalledTimes(1);
    await act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
    });
    expect(h.reconcileCatalog).toHaveBeenCalledTimes(3);
  });

  it("shows a failed catalog sync with a working manual retry", async () => {
    state = makeState("Catalog unavailable.");
    h.mockProjectsStore.mockImplementation((selector: (value: unknown) => unknown) => selector(state));
    h.mockProjectsStore.getState.mockReturnValue(state);
    render(<CatalogSyncStatus />);
    expect(screen.getByText("Sync: Sync failed")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Retry catalog sync" }));
    expect(h.requestCatalogSyncReconcile).toHaveBeenCalledWith("manual");
    setCatalogSync({ transport: "connected" });
    expect(screen.getByText("Sync: Sync failed")).toBeInTheDocument();
  });

  it("shows pending application instead of overlaying stale catalogError while retrying", () => {
    state = makeState("Catalog unavailable.");
    h.mockProjectsStore.mockImplementation((selector: (value: unknown) => unknown) => selector(state));
    h.mockProjectsStore.getState.mockReturnValue(state);
    setCatalogSync({ transport: "connected", state: "pending", observedGeneration: 2 });
    render(<CatalogSyncStatus />);
    expect(screen.getByText("Sync: Syncing...")).toBeInTheDocument();
    expect(screen.queryByText("Sync: Sync failed")).not.toBeInTheDocument();
  });
});
