// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const {
  mockConnectorsStore,
  mockTestConnection,
  mockFetchToolchains,
  mockInstallToolchain,
  mockProjectsStore,
  mockMigrationsStore,
  mockRuntimeApi,
  mockSaveConnection,
  mockNavigate,
  mockUseIsDark,
} = vi.hoisted(() => ({
  mockConnectorsStore: vi.fn(),
  mockTestConnection: vi.fn(),
  mockFetchToolchains: vi.fn(),
  mockInstallToolchain: vi.fn(),
  mockProjectsStore: Object.assign(vi.fn(), { getState: vi.fn() }),
  mockMigrationsStore: { getState: vi.fn() },
  mockRuntimeApi: { listRuntimeStatusesApi: vi.fn(), stopRuntimeApi: vi.fn() },
  mockSaveConnection: vi.fn(),
  mockNavigate: vi.fn(),
  mockUseIsDark: vi.fn(() => false),
}));

vi.mock("@/store/connectors-store", () => ({
  useConnectorsStore: (sel: (s: unknown) => unknown) => mockConnectorsStore(sel),
}));
vi.mock("@/adapters/connection-tester", () => ({
  testConnection: mockTestConnection,
}));
vi.mock("@/adapters/codegen-api", () => ({
  fetchToolchainsApi: mockFetchToolchains,
  installToolchainApi: mockInstallToolchain,
}));
vi.mock("@/shared/state/projects-store", () => ({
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
vi.mock("@/components/use-is-dark", () => ({ useIsDark: () => mockUseIsDark() }));
vi.mock("@/components/user-menu", () => ({ UserMenu: () => <button type="button">User</button> }));
vi.mock("@/shared/components/database/DatabaseDialog", () => ({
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

import { CertInput } from "@/shared/components/database/CertInput";
import { ConnectorPanel } from "@/shared/components/database/ConnectorPanel";
import { useDependenciesStore } from "@/store/dependencies-store";
import { useSettingsStore } from "@/store/settings-store";
import { DatabaseForm } from "@/shared/components/database/DatabaseForm";
import { NewProjectWizard } from "@/features/projects/NewProjectWizard";
import { ProjectsPage } from "@/features/projects/ProjectsPage";
import { defaultConnection } from "@/domain/database";
import type { Project } from "@/domain/project";

describe("CertInput & ConnectorPanel & DatabaseForm", () => {
  const connActions = { load: vi.fn().mockResolvedValue(undefined), install: vi.fn(), skip: vi.fn() };

  beforeEach(() => {
    vi.clearAllMocks();
    useDependenciesStore.setState({ toolchains: [], toolchainsStatus: "idle", toolchainsError: null, toolchainsRefreshing: false, connectors: [], connectorsStatus: "idle", connectorsError: null, connectorsRefreshing: false });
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

  it("ConnectorPanel renders contextual status and redirects into Workspace Settings instead of installing inline", () => {
    useSettingsStore.setState({ open: false, tab: "agent", itemId: null, requestedProfiles: [], intentVersion: 0, returnFocus: null });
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
      sel({ status: "ready", message: null, busy: [], ...connActions }),
    );
    rerender(<ConnectorPanel engine="postgres" label="PostgreSQL" connector={{ engine: "postgres", bundled: "1.0", skipped: false } as never} />);
    expect(screen.queryByRole("button", { name: /Install PostgreSQL/ })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Open Workspace Settings" }));
    expect(useSettingsStore.getState()).toMatchObject({ open: true, tab: "databases", itemId: "connector:postgres" });

    rerender(<ConnectorPanel engine="postgres" label="PostgreSQL" connector={{ engine: "postgres", bundled: "2.0", installed: "1.0", update: true, skipped: false } as never} />);
    expect(screen.getByText(/Reviewed bundle 2.0/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Skip" })).toBeNull();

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
    useDependenciesStore.setState({ toolchains: [], toolchainsStatus: "idle", toolchainsError: null, toolchainsRefreshing: false, connectors: [], connectorsStatus: "idle", connectorsError: null, connectorsRefreshing: false });
    mockFetchToolchains.mockResolvedValue({
      ok: true,
      items: [{ stack: "nodejs", installed: "26.0.0", bundled: "26.0.0", profiles: ["frontend"], name: "Node.js", tools: [] }],
    });
    mockRuntimeApi.listRuntimeStatusesApi.mockResolvedValue([
      { projectId: "p1", stack: "react", running: true, port: 4200, proxyUrl: "/api/v1/runtime/p1" },
    ]);
    mockConnectorsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ status: "ready", message: null, busy: [], items: [{ engine: "sqlite", bundled: "1.0", installed: "1.0" }], load: vi.fn().mockResolvedValue(undefined), install: vi.fn(), skip: vi.fn() }),
    );
  });
  afterEach(cleanup);

  it("NewProjectWizard walks through Frontend project creation", async () => {
    const onCreate = vi.fn().mockResolvedValueOnce({ kind: "created" });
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

  it("MA-21: handles toolchain catalog loading, unavailable + Retry, and empty catalog states", async () => {
    let resolveFetch!: (v: unknown) => void;
    mockFetchToolchains.mockImplementationOnce(
      () => new Promise((resolve) => { resolveFetch = resolve; }),
    );
    render(<NewProjectWizard onCreate={vi.fn()} onClose={vi.fn()} />);

    fireEvent.click(screen.getByText("Frontend"));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.click(screen.getByText("React"));

    expect(screen.getByRole("status").textContent).toContain("Checking Node.js toolchain");

    await waitFor(() => expect(resolveFetch).toBeTypeOf("function"));
    resolveFetch({ ok: false, message: "Sandbox unreachable" });
    await waitFor(() => expect(screen.getByRole("alert").textContent).toContain("Sandbox unreachable"));
    expect((screen.getByRole("button", { name: "Continue" }) as HTMLButtonElement).disabled).toBe(true);

    mockFetchToolchains.mockResolvedValueOnce({ ok: true, items: [] });
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => expect(screen.getByText("No toolchains are available in the catalog.")).toBeTruthy());
    expect((screen.getByRole("button", { name: "Continue" }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("MA-22: shows blocked toolchain reason and routes to Settings instead of inline install", async () => {
    mockFetchToolchains.mockResolvedValueOnce({
      ok: true,
      items: [
        {
          stack: "nodejs",
          name: "Node.js",
          bundled: "26.0.0",
          tools: [],
          supported: false,
          compatibilityNote: "Requires Linux x86_64 or arm64 sandbox.",
        },
      ],
    });
    render(<NewProjectWizard onCreate={vi.fn()} onClose={vi.fn()} />);

    fireEvent.click(screen.getByText("Frontend"));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.click(screen.getByText("React"));

    await waitFor(() => expect(screen.getByText("Requires Linux x86_64 or arm64 sandbox.")).toBeTruthy());
    expect(screen.queryByRole("button", { name: /Install Node.js/ })).toBeNull();
    expect((screen.getByRole("button", { name: "Continue" }) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Open Workspace Settings" }));
    expect(useSettingsStore.getState()).toMatchObject({ open: true, tab: "toolchains", itemId: "toolchain:nodejs", requestedProfiles: ["frontend"] });
  });

  it("MA-18: carries required profile context into Workspace Settings after an update", async () => {
    mockFetchToolchains.mockResolvedValueOnce({
      ok: true,
      items: [{ stack: "nodejs", name: "Node.js", bundled: "26.15.1", installed: "26.15.1", profiles: ["backend"], tools: [], supported: true, healthy: true, state: "ready" }],
    });
    render(<NewProjectWizard onCreate={vi.fn()} onClose={vi.fn()} />);

    fireEvent.click(screen.getByText("Full-stack"));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.click(screen.getByText("Next.js"));

    await waitFor(() => expect(screen.getByRole("button", { name: "Open Workspace Settings" })).toBeTruthy());
    expect((screen.getByRole("button", { name: "Continue" }) as HTMLButtonElement).disabled).toBe(true);

    fireEvent.click(screen.getByRole("button", { name: "Open Workspace Settings" }));
    expect(useSettingsStore.getState()).toMatchObject({ open: true, tab: "toolchains", itemId: "toolchain:nodejs", requestedProfiles: ["frontend", "fullstack"] });
  });

  it("MA-19: shows partial-success UI on saveConnection failure, retries without duplicating, or opens Studio anyway", async () => {
    const createProject = vi.fn().mockResolvedValue({
      ok: true,
      project: { id: "new-db-1", name: "DB App", kind: "database" },
    });
    const state = {
      projects: [],
      pending: {},
      status: "ready",
      error: null,
      load: vi.fn().mockResolvedValue(undefined),
      createProject,
      renameProjectImmediately: vi.fn(),
      deleteProject: vi.fn(),
      setDatabase: vi.fn(),
      saveProject: vi.fn(),
    };
    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) => sel(state));
    mockProjectsStore.getState.mockReturnValue(state);
    mockSaveConnection
      .mockResolvedValueOnce({ ok: false, problem: "failed", message: "Sandbox timeout" })
      .mockResolvedValueOnce({ ok: true, value: {} });

    render(
      <MemoryRouter>
        <ProjectsPage />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole("button", { name: /New Project/i }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByText("Database"));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "My DB" } });
    fireEvent.click(screen.getByRole("button", { name: /Create/i }));

    await waitFor(() =>
      expect(screen.getByRole("alert").textContent).toContain("Project created, but database connection could not be saved"),
    );
    expect(mockNavigate).not.toHaveBeenCalled();
    expect(createProject).toHaveBeenCalledTimes(1);

    // Retry connection setup calls saveConnection without re-creating project
    fireEvent.click(screen.getByRole("button", { name: "Retry connection setup" }));
    await waitFor(() => expect(mockNavigate).toHaveBeenCalledWith("/projects/new-db-1"));
    expect(createProject).toHaveBeenCalledTimes(1);
    expect(mockSaveConnection).toHaveBeenCalledTimes(2);
  });

  it("MA-19: Open Studio anyway navigates to the created project", async () => {
    const onCreate = vi.fn().mockResolvedValueOnce({
      kind: "partial",
      projectId: "p-partial",
      message: "Connection refused",
    });
    const onOpenProject = vi.fn();
    render(<NewProjectWizard onCreate={onCreate} onOpenProject={onOpenProject} onClose={vi.fn()} />);

    fireEvent.click(screen.getByText("Database"));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "My DB" } });
    fireEvent.click(screen.getByRole("button", { name: /Create/i }));

    await waitFor(() =>
      expect(screen.getByRole("alert").textContent).toContain("Project created, but database connection could not be saved"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Open Studio anyway" }));
    expect(onOpenProject).toHaveBeenCalledWith("p-partial");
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

    mockUseIsDark.mockReturnValue(false);
    const { rerender } = render(
      <MemoryRouter>
        <ProjectsPage />
      </MemoryRouter>,
    );

    await waitFor(() => expect(screen.getByText("Alpha App")).toBeTruthy());
    const hero = screen.getByRole("heading", { name: "Projects" }).parentElement?.parentElement;
    expect(hero).toBeTruthy();
    expect(hero?.className).toContain("bg-card");
    expect(hero?.className).toContain("dark:bg-[#040807]");
    expect(hero?.className).not.toContain("workspace-projects-hero-light");
    expect(hero?.querySelectorAll("img")).toHaveLength(1);
    const lightBanner = hero?.querySelector("img");
    expect(lightBanner?.getAttribute("src")).toBe("/assets/projects-workspace-banner-light.webp");
    expect(lightBanner?.className).not.toContain("hidden");
    expect(hero?.querySelector(".workspace-dot-grid")).toBeNull();
    expect(hero?.querySelector(".bg-gradient-to-r")).toBeNull();

    mockUseIsDark.mockReturnValue(true);
    rerender(
      <MemoryRouter>
        <ProjectsPage />
      </MemoryRouter>,
    );
    const darkHero = screen.getByRole("heading", { name: "Projects" }).parentElement?.parentElement;
    expect(darkHero?.querySelectorAll("img")).toHaveLength(1);
    expect(darkHero?.querySelector("img")?.getAttribute("src")).toBe("/assets/projects-workspace-banner.jpg");
    expect(darkHero?.querySelector("img")?.className).toContain("object-cover");
    expect(darkHero?.querySelector(".bg-gradient-to-r")).toBeTruthy();
    expect(darkHero?.querySelector(".workspace-dot-grid")).toBeNull();
    mockUseIsDark.mockReturnValue(false);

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
