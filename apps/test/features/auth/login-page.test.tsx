// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const {
  mockUseAuthStore,
  mockFetchAuthStatus,
  mockStartNexusLogin,
  mockIsDesktopMode,
  mockStartDesktopLogin,
  mockPollDesktopLogin,
  mockCancelDesktopLogin,
  mockOpenExternalUrl,
} = vi.hoisted(() => ({
  mockUseAuthStore: vi.fn(),
  mockFetchAuthStatus: vi.fn(),
  mockStartNexusLogin: vi.fn(),
  mockIsDesktopMode: vi.fn(),
  mockStartDesktopLogin: vi.fn(),
  mockPollDesktopLogin: vi.fn(),
  mockCancelDesktopLogin: vi.fn(),
  mockOpenExternalUrl: vi.fn(),
}));

vi.mock("@/store/auth-store", () => ({
  SSO_LOGGED_OUT_KEY: "mawam.sso.loggedOut",
  useAuthStore: (selector: (s: unknown) => unknown) => mockUseAuthStore(selector),
}));

vi.mock("@/adapters/auth-api", () => ({
  fetchAuthStatus: () => mockFetchAuthStatus(),
  startNexusLogin: (returnTo?: string) => mockStartNexusLogin(returnTo),
}));

vi.mock("@/adapters/desktop-api", () => ({
  isDesktopMode: () => mockIsDesktopMode(),
  startDesktopLogin: (...args: unknown[]) => mockStartDesktopLogin(...args),
  pollDesktopLogin: (...args: unknown[]) => mockPollDesktopLogin(...args),
  cancelDesktopLogin: (...args: unknown[]) => mockCancelDesktopLogin(...args),
  openExternalUrl: (...args: unknown[]) => mockOpenExternalUrl(...args),
}));

vi.mock("@/components/theme-toggle", () => ({
  ThemeToggle: () => <button type="button">Theme</button>,
}));

import { LoginPage } from "@/features/auth/LoginPage";
import { SSO_LOGGED_OUT_KEY } from "@/store/auth-store";

interface AuthState {
  user: { email: string; name: string } | null;
  checked: boolean;
  sessionStatus?: "unknown" | "authenticated" | "anonymous" | "unreachable";
  check: () => Promise<void>;
}

function setAuthState(state: AuthState) {
  mockUseAuthStore.mockImplementation((selector: (s: AuthState) => unknown) => selector(state));
}

describe("LoginPage Nexus SSO", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockIsDesktopMode.mockReturnValue(false);
    mockCancelDesktopLogin.mockResolvedValue(undefined);
    mockOpenExternalUrl.mockReturnValue(true);
    window.sessionStorage.removeItem(SSO_LOGGED_OUT_KEY);
  });

  afterEach(() => {
    cleanup();
  });

  it("auto-redirects directly to Nexus SSO preserving safe return_to", async () => {
    mockFetchAuthStatus.mockResolvedValue({
      status: "ok",
      issuer: "http://localhost:8790/oidc",
      loginUrl: "/api/v1/auth/login",
    });
    setAuthState({ user: null, checked: true, sessionStatus: "anonymous", check: vi.fn() });

    render(
      <MemoryRouter initialEntries={["/login?return_to=%2Fprojects%2Fp1"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    await waitFor(() => expect(mockStartNexusLogin).toHaveBeenCalledWith("/projects/p1"));
    expect(screen.getByText(/Signing in\.\.\./i)).toBeTruthy();
  });

  it("does not auto-redirect right after logout and lets user sign back in manually", async () => {
    window.sessionStorage.setItem(SSO_LOGGED_OUT_KEY, "1");
    mockFetchAuthStatus.mockResolvedValue({
      status: "ok",
      issuer: "http://localhost:8790/oidc",
      loginUrl: "/api/v1/auth/login",
    });
    setAuthState({ user: null, checked: true, sessionStatus: "anonymous", check: vi.fn() });

    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    const status = await screen.findByText(/You have been signed out\./i);
    expect(status.closest('[role="status"]')).not.toBeNull();
    expect(mockStartNexusLogin).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: /Continue with Nexus/i }));
    expect(mockStartNexusLogin).toHaveBeenCalledWith("/projects");
  });

  it("does not auto-redirect when ?auth_error= is present and allows manual retry", async () => {
    mockFetchAuthStatus.mockResolvedValue({
      status: "ok",
      issuer: "http://localhost:8790/oidc",
      loginUrl: "/api/v1/auth/login",
    });
    setAuthState({ user: null, checked: true, sessionStatus: "anonymous", check: vi.fn() });

    render(
      <MemoryRouter initialEntries={["/login?auth_error=issuer_mismatch"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("verify");
    expect(mockStartNexusLogin).not.toHaveBeenCalled();
    expect(screen.queryByText(/PKCE/i)).toBeNull();
    expect(screen.queryByText(/Provider:/i)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: /Continue with Nexus/i }));
    expect(mockStartNexusLogin).toHaveBeenCalledWith("/projects");
  });

  it("renders unreachable retry state when backend status check fails", async () => {
    const check = vi.fn().mockResolvedValue(undefined);
    mockFetchAuthStatus.mockResolvedValue({ status: "unreachable" });
    setAuthState({ user: null, checked: true, sessionStatus: "unreachable", check });

    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    const retry = await screen.findByRole("button", { name: /Retry/i });
    fireEvent.click(retry);
    expect(check).toHaveBeenCalledTimes(1);
    expect(mockStartNexusLogin).not.toHaveBeenCalled();
  });

  it("keeps the desktop login split in two columns without 12-column spans", async () => {
    mockFetchAuthStatus.mockResolvedValue({ status: "unreachable" });
    setAuthState({ user: null, checked: true, sessionStatus: "unreachable", check: vi.fn() });

    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    await screen.findByRole("button", { name: /Retry/i });
    const aside = screen.getByRole("complementary", { name: "Workspace highlights" });
    expect(aside.className).not.toContain("col-span-6");
    expect(aside.className).toContain("bg-card");
    expect(aside.className).toContain("dark:bg-background");
    expect(aside.className).not.toContain("bg-[#020202]");
    expect(aside.parentElement?.className).toContain("lg:grid-cols-[minmax(440px,1.05fr)_1fr]");
    expect(screen.getByText(/LOCAL-FIRST WORKSPACE/i).className).toContain("text-primary");
  });

  it("desktop mode starts external-browser sign-in, shows waiting/cancel state, and completes via polling", async () => {
    mockIsDesktopMode.mockReturnValue(true);
    mockFetchAuthStatus.mockResolvedValue({
      status: "ok",
      issuer: "https://masihawam.com/oidc",
      loginUrl: "/api/v1/auth/login",
    });
    const check = vi.fn().mockResolvedValue(undefined);
    setAuthState({ user: null, checked: true, sessionStatus: "anonymous", check });
    mockStartDesktopLogin.mockResolvedValue({
      transactionId: "tx-desktop-1",
      browserUrl: "http://localhost:8787/api/v1/auth/desktop/authorize?tx=tx-desktop-1",
    });
    mockPollDesktopLogin.mockResolvedValue({ status: "pending" });

    render(
      <MemoryRouter initialEntries={["/login?return_to=%2Fprojects%2Fp1"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    await screen.findByText(/Finish signing in with Nexus in your browser/i);
    expect(mockStartDesktopLogin).toHaveBeenCalledWith("/projects/p1");
    expect(mockStartNexusLogin).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: /Open browser again/i })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Open browser again/i }));
    expect(mockOpenExternalUrl).toHaveBeenCalledWith("http://localhost:8787/api/v1/auth/desktop/authorize?tx=tx-desktop-1");

    fireEvent.click(screen.getByRole("button", { name: /Cancel/i }));
    await waitFor(() => expect(mockCancelDesktopLogin).toHaveBeenCalledWith("tx-desktop-1"));
    expect(screen.queryByText(/Finish signing in with Nexus in your browser/i)).toBeNull();
    expect(screen.getByRole("button", { name: /Continue with Nexus/i })).toBeTruthy();
  });

  it("desktop mode reports provider denial and allows retry", async () => {
    mockIsDesktopMode.mockReturnValue(true);
    mockFetchAuthStatus.mockResolvedValue({
      status: "ok",
      issuer: "https://masihawam.com/oidc",
      loginUrl: "/api/v1/auth/login",
    });
    setAuthState({ user: null, checked: true, sessionStatus: "anonymous", check: vi.fn() });
    mockStartDesktopLogin.mockResolvedValue({
      transactionId: "tx-desktop-2",
      browserUrl: "http://localhost:8787/api/v1/auth/desktop/authorize?tx=tx-desktop-2",
    });
    mockPollDesktopLogin.mockResolvedValue({ status: "error", error: "access_denied" });

    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    await screen.findByRole("alert");
    expect(screen.getByRole("alert").textContent).toContain("canceled or denied");
    expect(screen.getByRole("button", { name: /Try again/i })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Try again/i }));
    await waitFor(() => expect(mockStartDesktopLogin).toHaveBeenCalledTimes(2));
  });

  it("desktop mode completes sign-in and transitions to the app", async () => {
    mockIsDesktopMode.mockReturnValue(true);
    mockFetchAuthStatus.mockResolvedValue({
      status: "ok",
      issuer: "https://masihawam.com/oidc",
      loginUrl: "/api/v1/auth/login",
    });
    const check = vi.fn().mockResolvedValue(undefined);
    setAuthState({ user: null, checked: true, sessionStatus: "anonymous", check });
    mockStartDesktopLogin.mockResolvedValue({
      transactionId: "tx-desktop-3",
      browserUrl: "http://localhost:8787/api/v1/auth/desktop/authorize?tx=tx-desktop-3",
    });
    mockPollDesktopLogin.mockResolvedValue({ status: "complete" });

    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    await waitFor(() => expect(check).toHaveBeenCalledTimes(1));
  });
});
