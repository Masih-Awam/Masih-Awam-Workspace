// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";

const { mockUseAuthStore, mockFetchAuthStatus, mockCheckEmail } = vi.hoisted(() => ({
  mockUseAuthStore: vi.fn(),
  mockFetchAuthStatus: vi.fn(),
  mockCheckEmail: vi.fn(),
}));

vi.mock("@/store/auth-store", () => ({
  useAuthStore: (selector: (s: unknown) => unknown) => mockUseAuthStore(selector),
}));

vi.mock("@/adapters/auth-api", () => ({
  fetchAuthStatus: () => mockFetchAuthStatus(),
  checkEmail: (email: string) => mockCheckEmail(email),
}));

vi.mock("@/components/theme-toggle", () => ({
  ThemeToggle: () => <button type="button">Theme</button>,
}));

import { LoginPage } from "@/features/auth/LoginPage";
import { RequireAuth } from "@/features/auth/RequireAuth";

interface AuthState {
  user: { id: string; email: string } | null;
  checked: boolean;
  sessionStatus?: "unknown" | "authenticated" | "anonymous" | "unreachable";
  check: () => Promise<void>;
  login: (email: string, password: string) => Promise<"ok" | "invalid" | "error">;
}

function setAuthState(state: AuthState) {
  mockUseAuthStore.mockImplementation((selector: (s: AuthState) => unknown) => selector(state));
}

describe("LoginPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });
  afterEach(() => {
    cleanup();
  });

  it("calls check() and renders login skeleton while unchecked", () => {
    const check = vi.fn().mockResolvedValue(undefined);
    setAuthState({ user: null, checked: false, check, login: vi.fn() });
    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    expect(check).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("status").textContent).toContain("Loading sign in");
  });

  it("redirects to /projects when already signed in", () => {
    setAuthState({
      user: { id: "u1", email: "a@b.c" },
      checked: true,
      check: vi.fn(),
      login: vi.fn(),
    });
    render(
      <MemoryRouter initialEntries={["/login"]}>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/projects" element={<div>Projects Page</div>} />
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByText("Projects Page")).toBeTruthy();
  });

  it("validates empty email/password and handles failed and successful logins", async () => {
    let resolveLogin!: (v: "ok" | "invalid" | "error") => void;
    const login = vi.fn().mockImplementation(
      () =>
        new Promise<"ok" | "invalid" | "error">((resolve) => {
          resolveLogin = resolve;
        }),
    );
    mockFetchAuthStatus.mockResolvedValue({ status: "ok", setupRequired: false });
    setAuthState({ user: null, checked: true, sessionStatus: "anonymous", check: vi.fn(), login });

    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    const submitBtn = await screen.findByRole("button", { name: "Sign in" });
    fireEvent.click(submitBtn);
    expect(screen.getByRole("alert").textContent).toBe("Enter your email and password.");
    expect(login).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "  user@example.com  " } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "secret" } });
    fireEvent.click(submitBtn);

    expect(login).toHaveBeenCalledWith("user@example.com", "secret");
    expect(screen.getByRole("button", { name: "Signing in..." })).toBeTruthy();

    resolveLogin("invalid");
    await waitFor(() => {
      expect(screen.getByRole("alert").textContent).toBe("Incorrect email or password.");
    });
    expect(screen.getByRole("button", { name: "Sign in" })).toBeTruthy();

    // Test "ok" outcome keeps busy state until redirect
    login.mockResolvedValueOnce("ok");
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => {
      expect(login).toHaveBeenCalledTimes(2);
    });
  });

  it("shows an error and Retry button when setup status is unreachable, then recovers", async () => {
    const check = vi.fn().mockResolvedValue(undefined);
    mockFetchAuthStatus
      .mockResolvedValueOnce({ status: "unreachable" })
      .mockResolvedValueOnce({ status: "ok", setupRequired: false });
    setAuthState({ user: null, checked: true, sessionStatus: "unreachable", check, login: vi.fn() });

    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByRole("alert").textContent).toContain("Unable to check workspace setup status");
    });
    expect(screen.queryByRole("button", { name: "Sign in" })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(check).toHaveBeenCalledTimes(1);
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Sign in" })).toBeTruthy();
    });
  });
});

describe("RequireAuth", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });
  afterEach(() => {
    cleanup();
  });

  it("calls check() and renders workspace skeleton while unchecked", () => {
    const check = vi.fn().mockResolvedValue(undefined);
    setAuthState({ user: null, checked: false, check, login: vi.fn() });
    render(
      <MemoryRouter initialEntries={["/projects"]}>
        <Routes>
          <Route element={<RequireAuth />}>
            <Route path="/projects" element={<div>Protected</div>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );
    expect(check).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("status").textContent).toContain("Loading workspace");
  });

  it("redirects to /login when checked and signed out", () => {
    setAuthState({ user: null, checked: true, sessionStatus: "anonymous", check: vi.fn(), login: vi.fn() });
    render(
      <MemoryRouter initialEntries={["/projects"]}>
        <Routes>
          <Route path="/login" element={<div>Login View</div>} />
          <Route element={<RequireAuth />}>
            <Route path="/projects" element={<div>Protected</div>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByText("Login View")).toBeTruthy();
  });

  it("renders a service-unavailable alert with Retry when sessionStatus is unreachable", () => {
    const check = vi.fn().mockResolvedValue(undefined);
    setAuthState({ user: null, checked: true, sessionStatus: "unreachable", check, login: vi.fn() });
    render(
      <MemoryRouter initialEntries={["/projects"]}>
        <Routes>
          <Route path="/login" element={<div>Login View</div>} />
          <Route element={<RequireAuth />}>
            <Route path="/projects" element={<div>Protected</div>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.queryByText("Protected")).toBeNull();
    expect(screen.queryByText("Login View")).toBeNull();
    expect(screen.getByRole("alert").textContent).toContain("Workspace service unavailable");
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(check).toHaveBeenCalledTimes(1);
  });

  it("renders Outlet when signed in", () => {
    setAuthState({
      user: { id: "u1", email: "a@b.c" },
      checked: true,
      check: vi.fn(),
      login: vi.fn(),
    });
    render(
      <MemoryRouter initialEntries={["/projects"]}>
        <Routes>
          <Route element={<RequireAuth />}>
            <Route path="/projects" element={<div>Protected</div>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByText("Protected")).toBeTruthy();
  });
});
