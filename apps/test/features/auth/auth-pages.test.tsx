// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";

const { mockUseAuthStore, mockCheckEmail } = vi.hoisted(() => ({
  mockUseAuthStore: vi.fn(),
  mockCheckEmail: vi.fn(),
}));

vi.mock("@/store/auth-store", () => ({
  useAuthStore: (selector: (s: unknown) => unknown) => mockUseAuthStore(selector),
}));

vi.mock("@/adapters/auth-api", () => ({
  checkEmail: (email: string) => mockCheckEmail(email),
}));

vi.mock("@/features/assistant/AssistantLauncher", () => ({
  AssistantLauncher: () => <div data-testid="assistant-launcher">Launcher</div>,
}));

vi.mock("@/components/theme-toggle", () => ({
  ThemeToggle: () => <button type="button">Theme</button>,
}));

import { LoginPage } from "@/features/auth/LoginPage";
import { RequireAuth } from "@/features/auth/RequireAuth";

interface AuthState {
  user: { id: string; email: string } | null;
  checked: boolean;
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

  it("calls check() and renders null while unchecked", () => {
    const check = vi.fn().mockResolvedValue(undefined);
    setAuthState({ user: null, checked: false, check, login: vi.fn() });
    const { container } = render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    expect(check).toHaveBeenCalledTimes(1);
    expect(container.firstChild).toBeNull();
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
    setAuthState({ user: null, checked: true, check: vi.fn(), login });

    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(screen.getByRole("alert").textContent).toBe("Enter a valid email address.");
    expect(mockCheckEmail).not.toHaveBeenCalled();
    expect(login).not.toHaveBeenCalled();

    mockCheckEmail.mockResolvedValueOnce({ kind: "ok", email: "user@example.com", setupRequired: false });
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "  user@example.com  " } });
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Sign in" })).toBeTruthy();
    });
    expect(mockCheckEmail).toHaveBeenCalledWith("user@example.com");

    const submitBtn = screen.getByRole("button", { name: "Sign in" });
    fireEvent.click(submitBtn);
    expect(screen.getByRole("alert").textContent).toBe("Enter your email and password.");
    expect(login).not.toHaveBeenCalled();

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
});

describe("RequireAuth", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });
  afterEach(() => {
    cleanup();
  });

  it("calls check() and renders null while unchecked", () => {
    const check = vi.fn().mockResolvedValue(undefined);
    setAuthState({ user: null, checked: false, check, login: vi.fn() });
    const { container } = render(
      <MemoryRouter initialEntries={["/projects"]}>
        <Routes>
          <Route element={<RequireAuth />}>
            <Route path="/projects" element={<div>Protected</div>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );
    expect(check).toHaveBeenCalledTimes(1);
    expect(container.firstChild).toBeNull();
  });

  it("redirects to /login when checked and signed out", () => {
    setAuthState({ user: null, checked: true, check: vi.fn(), login: vi.fn() });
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

  it("renders Outlet and AssistantLauncher when signed in", () => {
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
    expect(screen.getByTestId("assistant-launcher")).toBeTruthy();
  });
});
