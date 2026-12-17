// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";

const { mockRender } = vi.hoisted(() => ({
  mockRender: vi.fn(),
}));

vi.mock("react-dom/client", () => ({
  createRoot: vi.fn(() => ({ render: mockRender })),
}));

vi.mock("agentation", () => ({
  Agentation: () => <div data-testid="agentation" />,
}));

vi.mock("@/components/theme-provider", () => ({
  ThemeProvider: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/components/AppErrorBoundary", () => ({
  AppErrorBoundary: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/features/auth/LoginPage", () => ({
  LoginPage: () => <div>MockLoginPage</div>,
}));

vi.mock("@/features/auth/RequireAuth", async () => {
  const { Outlet } = await import("react-router-dom");
  return {
    RequireAuth: () => (
      <div data-testid="require-auth">
        <Outlet />
      </div>
    ),
  };
});

vi.mock("@/features/projects/ProjectsPage", () => ({
  ProjectsPage: () => <div>MockProjectsPage</div>,
}));

vi.mock("@/features/documents/LibraryPage", () => ({
  LibraryPage: () => <div>MockLibraryPage</div>,
}));

vi.mock("@/features/studio/StudioPage", () => ({
  StudioPage: () => <div>MockStudioPage</div>,
}));

vi.mock("@/features/studio/editors/ui/StandalonePreviewPage", () => ({
  StandalonePreviewPage: () => <div>MockPreviewPage</div>,
}));

import { App } from "@/App";

describe("App routes", () => {
  afterEach(cleanup);

  it("renders login, projects, library, studio, preview, and wildcard routes", async () => {
    window.history.pushState({}, "", "/login");
    render(<App />);
    expect(screen.getByText("MockLoginPage")).toBeTruthy();
    cleanup();

    window.history.pushState({}, "", "/projects");
    render(<App />);
    await waitFor(() => expect(screen.getByText("MockProjectsPage")).toBeTruthy());
    cleanup();

    window.history.pushState({}, "", "/library");
    render(<App />);
    await waitFor(() => expect(screen.getByText("MockLibraryPage")).toBeTruthy());
    cleanup();

    window.history.pushState({}, "", "/projects/p1");
    render(<App />);
    await waitFor(() => expect(screen.getByText("MockStudioPage")).toBeTruthy());
    cleanup();

    window.history.pushState({}, "", "/projects/p1/preview");
    render(<App />);
    await waitFor(() => expect(screen.getByText("MockPreviewPage")).toBeTruthy());
    cleanup();

    window.history.pushState({}, "", "/unknown-route");
    render(<App />);
    await waitFor(() => expect(screen.getByText("MockProjectsPage")).toBeTruthy());
  });
});

describe("main entrypoint", () => {
  beforeEach(() => {
    vi.resetModules();
    mockRender.mockClear();
    document.body.innerHTML = '<div id="root"></div>';
    sessionStorage.clear();
  });

  it("mounts App and handles vite:preloadError reload, cooldown, and storage error", async () => {
    const reload = vi.fn();
    Object.defineProperty(window, "location", {
      value: { ...window.location, reload },
      configurable: true,
    });

    await import("@/main");
    expect(mockRender).toHaveBeenCalledTimes(1);

    // First preloadError reloads and sets sessionStorage
    const ev1 = new Event("vite:preloadError", { cancelable: true });
    window.dispatchEvent(ev1);
    expect(reload).toHaveBeenCalledTimes(1);
    expect(ev1.defaultPrevented).toBe(true);

    // Second preloadError within 10s skips reload
    const ev2 = new Event("vite:preloadError", { cancelable: true });
    window.dispatchEvent(ev2);
    expect(reload).toHaveBeenCalledTimes(1);
    expect(ev2.defaultPrevented).toBe(false);

    // sessionStorage throw fallback is caught cleanly
    const getSpy = vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    const ev3 = new Event("vite:preloadError", { cancelable: true });
    window.dispatchEvent(ev3);
    expect(reload).toHaveBeenCalledTimes(1);
    getSpy.mockRestore();
  });
});
