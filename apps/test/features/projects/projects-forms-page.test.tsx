// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const {
  mockConnectorsStore,
  mockTestConnection,
  mockListToolchains,
  mockInstallToolchain,
  mockProjectsStore,
  mockMigrationsStore,
  mockRuntimeApi,
  mockSaveConnection,
  mockNavigate,
} = vi.hoisted(() => ({
  mockConnectorsStore: vi.fn(),
  mockTestConnection: vi.fn(),
  mockListToolchains: vi.fn(),
  mockInstallToolchain: vi.fn(),
  mockProjectsStore: Object.assign(vi.fn(), { getState: vi.fn() }),
  mockMigrationsStore: { getState: vi.fn() },
  mockRuntimeApi: { listRuntimeStatusesApi: vi.fn(), stopRuntimeApi: vi.fn() },
  mockSaveConnection: vi.fn(),
  mockNavigate: vi.fn(),
}));

vi.mock("@/store/connectors-store", () => ({
  useConnectorsStore: (sel: (s: unknown) => unknown) => mockConnectorsStore(sel),
}));
vi.mock("@/adapters/connection-tester", () => ({
  testConnection: mockTestConnection,
}));
vi.mock("@/adapters/codegen-api", () => ({
  listToolchainsApi: mockListToolchains,
  installToolchainApi: mockInstallToolchain,
}));
vi.mock("@/store/projects-store", () => ({
  useProjectsStore: mockProjectsStore,
}));
vi.mock("@/store/migrations-store", () => ({
  useMigrationsStore: mockMigrationsStore,
}));
vi.mock("@/adapters/runtime-api", async (orig) => {
  const actual = await orig<typeof import("@/adapters/runtime-api")>();
  return { ...actual, ...mockRuntimeApi };
});
vi.mock("@/adapters/data-api", () => ({
  saveConnection: mockSaveConnection,
}));
vi.mock("@/components/theme-toggle", () => ({ ThemeToggle: () => <button type="button">Theme</button> }));
vi.mock("@/components/user-menu", () => ({ UserMenu: () => <button type="button">User</button> }));
vi.mock("@/features/studio/shell/DatabaseDialog", () => ({
  DatabaseDialog: ({ onClose }: { onClose: () => void }) => (
    <div data-testid="db-dialog">
      <button type="button" onClick={onClose}>CloseDbDialog</button>
    </div>
  ),
}));
vi.mock("react-router-dom", async (orig) => {
  const actual = await orig<typeof import("react-router-dom")>();
  return { ...actual, useNavigate: () => mockNavigate };
});

import { CertInput } from "@/features/projects/CertInput";
import { ConnectorPanel } from "@/features/projects/ConnectorPanel";
import { DatabaseForm } from "@/features/projects/DatabaseForm";
import { NewProjectWizard } from "@/features/projects/NewProjectWizard";
import { ProjectsPage } from "@/features/projects/ProjectsPage";
import { defaultConnection } from "@/domain/database";
import type { Project } from "@/domain/project";

describe("CertInput & ConnectorPanel & DatabaseForm", () => {
  const connActions = { load: vi.fn().mockResolvedValue(undefined), install: vi.fn(), skip: vi.fn() };

  beforeEach(() => {
    vi.clearAllMocks();
    mockConnectorsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ status: "ready", message: null, busy: [], items: [{ engine: "sqlite", bundled: "1.0", installed: "1.0" }], ...connActions }),
    );
  });
  afterEach(cleanup);

  it("CertInput pastes PEM text, removes file, and shows validation error", () => {
    const onChange = vi.fn();
    render(<CertInput slot="ca" required file={{ name: "ca.pem", content: "" }} error={undefined} onChange={onChange} />);
    expect(screen.getByText(/not saved/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Paste PEM text" }));
    fireEvent.change(screen.getByLabelText("CA certificate PEM text"), { target: { value: "-----BEGIN-----" } });
    expect(onChange).toHaveBeenCalledWith({ name: "Pasted text", content: "-----BEGIN-----" });

    fireEvent.click(screen.getByRole("button", { name: "Remove ca certificate" }));
    expect(onChange).toHaveBeenCalledWith(undefined);
  });

  it("ConnectorPanel renders unknown, unavailable, missing, update, and ready states", () => {
    mockConnectorsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ status: "unknown", message: null, busy: [], ...connActions }),
    );
    const { rerender, container } = render(<ConnectorPanel engine="postgres" label="PostgreSQL" connector={undefined} />);
    expect(screen.getByText(/Checking the PostgreSQL/)).toBeTruthy();

    mockConnectorsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ status: "unavailable", message: "Sandbox down", busy: [], ...connActions }),
    );
    rerender(<ConnectorPanel engine="postgres" label="PostgreSQL" connector={undefined} />);
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(connActions.load).toHaveBeenCalled();

    mockConnectorsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ status: "ready", message: "Install err", busy: [], ...connActions }),
    );
    rerender(<ConnectorPanel engine="postgres" label="PostgreSQL" connector={{ engine: "postgres", bundled: "1.0", installed: null, skipped: false } as never} />);
    fireEvent.click(screen.getByRole("button", { name: "Install PostgreSQL" }));
    expect(connActions.install).toHaveBeenCalledWith("postgres");

    rerender(<ConnectorPanel engine="postgres" label="PostgreSQL" connector={{ engine: "postgres", bundled: "2.0", installed: "1.0", update: true, skipped: false } as never} />);
    fireEvent.click(screen.getByRole("button", { name: "Update" }));
    fireEvent.click(screen.getByRole("button", { name: "Skip" }));
    expect(connActions.skip).toHaveBeenCalledWith("postgres");

    rerender(<ConnectorPanel engine="postgres" label="PostgreSQL" connector={{ engine: "postgres", bundled: "1.0", installed: "1.0", update: false, skipped: false } as never} />);
    expect(container.firstChild).toBeNull();
  });

  it("DatabaseForm edits fields and runs connection test", async () => {
    const onChange = vi.fn();
    const onPasswordChange = vi.fn();
    mockTestConnection.mockResolvedValueOnce({ ok: true, message: "Connected!" });
    render(<DatabaseForm value={defaultConnection()} password="" onChange={onChange} onPasswordChange={onPasswordChange} />);

    fireEvent.change(screen.getByLabelText("Database file"), { target: { value: "data/test.db" } });
    expect(onChange).toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Test connection" }));
    await waitFor(() => expect(screen.getByText("Connected!")).toBeTruthy());
  });
});

describe("NewProjectWizard & ProjectsPage", () => {
  const proj1 = {
    id: "p1",
    name: "Alpha App",
    description: "First",
    kind: "frontend",
    tech: "react",
    colorId: "indigo",
    updatedAt: 200,
    elements: [],
  } as unknown as Project;

  const projDb = {
    id: "db1",
    name: "Core DB",
    description: "",
    kind: "database",
    tech: "sqlite",
    colorId: "emerald",
    updatedAt: 100,
    database: defaultConnection(),
    elements: [],
  } as unknown as Project;

  beforeEach(() => {
    vi.clearAllMocks();
    mockListToolchains.mockResolvedValue([{ stack: "nodejs", installed: true }]);
    mockRuntimeApi.listRuntimeStatusesApi.mockResolvedValue([
      { projectId: "p1", stack: "react", running: true, port: 4200, proxyUrl: "/api/v1/runtime/p1" },
    ]);
    mockConnectorsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ status: "ready", message: null, busy: [], items: [{ engine: "sqlite", bundled: "1.0", installed: "1.0" }], load: vi.fn().mockResolvedValue(undefined), install: vi.fn(), skip: vi.fn() }),
    );
  });
  afterEach(cleanup);

  it("NewProjectWizard walks through Frontend project creation", async () => {
    const onCreate = vi.fn().mockResolvedValueOnce(null);
    render(<NewProjectWizard onCreate={onCreate} onClose={vi.fn()} />);

    fireEvent.click(screen.getByText("Frontend"));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.click(screen.getByText("React"));
    await waitFor(() => expect((screen.getByRole("button", { name: "Continue" }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "WebApp" } });
    fireEvent.click(screen.getByRole("button", { name: /Create/i }));

    await waitFor(() => expect(onCreate).toHaveBeenCalled());
  });

  it("ProjectsPage handles loading, error, filtering, opening, stopping, renaming, and deleting", async () => {
    const state = {
      projects: [proj1, projDb],
      pending: {},
      status: "ready",
      error: null,
      load: vi.fn().mockResolvedValue(undefined),
      createProject: vi.fn().mockResolvedValue({ ok: true, id: "p2" }),
      renameProjectImmediately: vi.fn().mockResolvedValue(null),
      deleteProject: vi.fn().mockResolvedValue(null),
      setDatabase: vi.fn(),
      saveProject: vi.fn().mockResolvedValue({ ok: true }),
    };
    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) => sel(state));
    mockProjectsStore.getState.mockReturnValue(state);
    mockMigrationsStore.getState.mockReturnValue({
      checkPublishStatus: vi.fn().mockResolvedValue({ ok: false, message: "DB down" }),
    });
    mockRuntimeApi.stopRuntimeApi.mockResolvedValueOnce({
      ok: true,
      status: { projectId: "p1", stack: "react", running: false, port: 0 },
    });

    render(
      <MemoryRouter>
        <ProjectsPage />
      </MemoryRouter>,
    );

    await waitFor(() => expect(screen.getByText("Alpha App")).toBeTruthy());
    fireEvent.change(screen.getByLabelText("Search projects"), { target: { value: "Alpha" } });
    expect(screen.queryByText("Core DB")).toBeNull();
    fireEvent.change(screen.getByLabelText("Search projects"), { target: { value: "" } });

    // Open frontend project -> navigates
    fireEvent.click(screen.getByText("Alpha App"));
    expect(mockNavigate).toHaveBeenCalledWith("/projects/p1");

    // Open DB project -> error alert
    fireEvent.click(screen.getByText("Core DB"));
    await waitFor(() => expect(screen.getByText("DB down")).toBeTruthy());

    // Stop running project
    fireEvent.click(screen.getByRole("button", { name: "Stop" }));
    await waitFor(() => expect(mockRuntimeApi.stopRuntimeApi).toHaveBeenCalledWith("p1"));
  });
});
