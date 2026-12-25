// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const { mockUseAuthStore, mockFetchAuthStatus, mockStartNexusLogin } = vi.hoisted(() => ({
  mockUseAuthStore: vi.fn(),
  mockFetchAuthStatus: vi.fn(),
  mockStartNexusLogin: vi.fn(),
}));

vi.mock("@/store/auth-store", () => ({
  SSO_LOGGED_OUT_KEY: "mawam.sso.loggedOut",
  useAuthStore: (selector: (s: unknown) => unknown) => mockUseAuthStore(selector),
}));

vi.mock("@/adapters/auth-api", () => ({
  fetchAuthStatus: () => mockFetchAuthStatus(),
  startNexusLogin: (returnTo?: string) => mockStartNexusLogin(returnTo),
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
    expect(screen.getByText(/Redirecting to Masih Awam Nexus/i)).toBeTruthy();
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

    fireEvent.click(screen.getByRole("button", { name: /Continue with Masih Awam Nexus/i }));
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
    expect(alert.textContent).toContain("issuer verification");
    expect(mockStartNexusLogin).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: /Continue with Masih Awam Nexus/i }));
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
});
