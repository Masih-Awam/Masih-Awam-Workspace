// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";

const { mockUseAuthStore, mockGetState, mockFetchAuthStatus, mockStartDevicePairing, mockPollDevicePairing, mockCancelDevicePairing } = vi.hoisted(() => ({
  mockUseAuthStore: vi.fn(),
  mockGetState: vi.fn(),
  mockFetchAuthStatus: vi.fn(),
  mockStartDevicePairing: vi.fn(),
  mockPollDevicePairing: vi.fn(),
  mockCancelDevicePairing: vi.fn(),
}));

vi.mock("@/store/auth-store", () => ({
  SSO_LOGGED_OUT_KEY: "mawam.sso.loggedOut",
  useAuthStore: Object.assign(
    (selector: (s: unknown) => unknown) => mockUseAuthStore(selector),
    { getState: () => mockGetState() },
  ),
}));

vi.mock("@/adapters/auth-api", () => {
  class DeviceAuthError extends Error {
    code: string;
    status: number;
    constructor(code: string, message: string, status = 0) {
      super(message);
      this.code = code;
      this.status = status;
    }
  }
  return {
    DeviceAuthError,
    fetchAuthStatus: () => mockFetchAuthStatus(),
    startDevicePairing: (...args: unknown[]) => mockStartDevicePairing(...args),
    pollDevicePairing: (...args: unknown[]) => mockPollDevicePairing(...args),
    cancelDevicePairing: (...args: unknown[]) => mockCancelDevicePairing(...args),
  };
});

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
}

function setAuthState(state: AuthState) {
  mockUseAuthStore.mockImplementation((selector: (s: AuthState) => unknown) => selector(state));
  mockGetState.mockImplementation(() => state);
}

describe("LoginPage & RequireAuth", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });
  afterEach(() => {
    cleanup();
  });

  it("calls check() and renders login skeleton while unchecked", () => {
    const check = vi.fn().mockResolvedValue(undefined);
    setAuthState({ user: null, checked: false, check });
    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    expect(check).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("status").textContent).toContain("Loading sign in");
    const skeleton = screen.getByRole("status");
    expect(skeleton.querySelector(".bg-card.dark\\:bg-background")).toBeTruthy();
    expect(skeleton.innerHTML).not.toContain("bg-[#020202]");
  });

  it("redirects to /projects when already signed in", () => {
    setAuthState({ user: { id: "u1", email: "a@b.c" }, checked: true, check: vi.fn() });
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

  it("RequireAuth renders child routes when authenticated", () => {
    setAuthState({ user: { id: "u1", email: "a@b.c" }, checked: true, sessionStatus: "authenticated", check: vi.fn() });
    render(
      <MemoryRouter initialEntries={["/projects"]}>
        <Routes>
          <Route element={<RequireAuth />}>
            <Route path="/projects" element={<div>Protected Content</div>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByText("Protected Content")).toBeTruthy();
  });

  it("RequireAuth redirects to /login preserving return_to when anonymous", () => {
    function LoginSpy() {
      const loc = useLocation();
      return <div>Login Route {loc.search}</div>;
    }
    setAuthState({ user: null, checked: true, sessionStatus: "anonymous", check: vi.fn() });
    render(
      <MemoryRouter initialEntries={["/projects/p1?tab=data"]}>
        <Routes>
          <Route element={<RequireAuth />}>
            <Route path="/projects/:id" element={<div>Protected Content</div>} />
          </Route>
          <Route path="/login" element={<LoginSpy />} />
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByText("Login Route ?return_to=%2Fprojects%2Fp1%3Ftab%3Ddata")).toBeTruthy();
  });

  it("RequireAuth shows retry UI when backend is unreachable", () => {
    const check = vi.fn().mockResolvedValue(undefined);
    setAuthState({ user: null, checked: true, sessionStatus: "unreachable", check });
    render(
      <MemoryRouter initialEntries={["/projects"]}>
        <Routes>
          <Route element={<RequireAuth />}>
            <Route path="/projects" element={<div>Protected Content</div>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByRole("alert").textContent).toContain("Workspace service unavailable");
    fireEvent.click(screen.getByRole("button", { name: /Retry/i }));
    expect(check).toHaveBeenCalledTimes(1);
  });
});
