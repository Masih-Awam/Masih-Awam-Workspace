// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const {
  mockUseAuthStore,
  mockGetState,
  mockFetchAuthStatus,
  mockStartDevicePairing,
  mockPollDevicePairing,
  mockCancelDevicePairing,
  mockIsDesktopMode,
  mockOpenExternalUrl,
  mockWaitForDesktopBridge,
} = vi.hoisted(() => ({
  mockUseAuthStore: vi.fn(),
  mockGetState: vi.fn(),
  mockFetchAuthStatus: vi.fn(),
  mockStartDevicePairing: vi.fn(),
  mockPollDevicePairing: vi.fn(),
  mockCancelDevicePairing: vi.fn(),
  mockIsDesktopMode: vi.fn(),
  mockOpenExternalUrl: vi.fn(),
  mockWaitForDesktopBridge: vi.fn(),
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

vi.mock("@/adapters/desktop-api", () => ({
  isDesktopMode: () => mockIsDesktopMode(),
  openExternalUrl: (...args: unknown[]) => mockOpenExternalUrl(...args),
  waitForDesktopBridge: (...args: unknown[]) => mockWaitForDesktopBridge(...args),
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

let authState: AuthState;

function setAuthState(state: AuthState) {
  authState = state;
  mockUseAuthStore.mockImplementation((selector: (s: AuthState) => unknown) => selector(authState));
  mockGetState.mockImplementation(() => authState);
}

const pairingStart = {
  transactionId: "a".repeat(64),
  userCode: "ABCD-EFGH",
  verificationUri: "https://masihawam.com/oidc/device",
  expiresAt: new Date(Date.now() + 10 * 60_000).toISOString(),
  expiresIn: 600,
  interval: 1,
  returnTo: "/projects/p1",
  desktop: false,
};

function mockAvailableStatus() {
  mockFetchAuthStatus.mockResolvedValue({
    status: "ok",
    issuer: "https://masihawam.com/oidc",
    available: true,
    httpsRequired: false,
  });
}

describe("LoginPage Nexus device pairing", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockIsDesktopMode.mockReturnValue(false);
    mockWaitForDesktopBridge.mockResolvedValue(true);
    mockOpenExternalUrl.mockReturnValue(true);
    mockCancelDevicePairing.mockResolvedValue(undefined);
    mockPollDevicePairing.mockResolvedValue({ status: "pending", retryAfter: 5 });
    mockStartDevicePairing.mockResolvedValue(pairingStart);
    mockAvailableStatus();
    setAuthState({ user: null, checked: true, sessionStatus: "anonymous", check: vi.fn().mockResolvedValue(undefined) });
    window.sessionStorage.removeItem(SSO_LOGGED_OUT_KEY);
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("never starts sign-in on page load and starts only on explicit click", async () => {
    render(
      <MemoryRouter initialEntries={["/login?return_to=%2Fprojects%2Fp1"]}>
        <LoginPage />
      </MemoryRouter>,
    );

    const button = await screen.findByRole("button", { name: /Sign in with Nexus/i });
    expect(mockStartDevicePairing).not.toHaveBeenCalled();
    fireEvent.click(button);

    await waitFor(() => expect(mockStartDevicePairing).toHaveBeenCalledTimes(1));
    expect(mockStartDevicePairing).toHaveBeenCalledWith("/projects/p1", false);
    const code = await screen.findByLabelText("Verification code");
    expect(code.textContent).toBe("ABCD-EFGH");
    const link = screen.getByRole("link", { name: /Continue to Masih Awam/i });
    expect(link.getAttribute("href")).toBe("https://masihawam.com/oidc/device");
    expect(link.getAttribute("target")).toBe("_blank");
    expect(link.getAttribute("rel")).toBe("noopener noreferrer");
    expect(screen.getByText(/Workspace instance you trust/i)).toBeTruthy();
    expect(screen.getByText(/match this code/i)).toBeTruthy();
    expect(screen.getByText(/Code expires in/i)).toBeTruthy();
  });

  it("copies the code and keeps the verification link on the official page", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole("button", { name: /Sign in with Nexus/i }));
    const copy = await screen.findByRole("button", { name: /Copy verification code/i });
    fireEvent.click(copy);
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("ABCD-EFGH"));
    expect(await screen.findByText("Copied")).toBeTruthy();
  });

  it("prevents repeated starts while a start request is pending", async () => {
    let resolveStart: (value: typeof pairingStart) => void = () => {};
    mockStartDevicePairing.mockReturnValue(new Promise((resolve) => (resolveStart = resolve)));
    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    const button = await screen.findByRole("button", { name: /Sign in with Nexus/i });
    fireEvent.click(button);
    fireEvent.click(button);
    fireEvent.click(button);
    expect(mockStartDevicePairing).toHaveBeenCalledTimes(1);
    resolveStart(pairingStart);
    expect(await screen.findByLabelText("Verification code")).toBeTruthy();
  });

  it("opens the official link through the desktop system-browser opener and supports cancel", async () => {
    mockIsDesktopMode.mockReturnValue(true);
    render(
      <MemoryRouter initialEntries={["/login?return_to=%2Fprojects%2Fp1"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole("button", { name: /Sign in with Nexus/i }));
    await waitFor(() => expect(mockStartDevicePairing).toHaveBeenCalledWith("/projects/p1", true));
    await waitFor(() => expect(mockOpenExternalUrl).toHaveBeenCalledWith("https://masihawam.com/oidc/device"));
    expect(mockWaitForDesktopBridge).toHaveBeenCalled();

    const link = await screen.findByRole("link", { name: /Continue to Masih Awam/i });
    fireEvent.click(link);
    await waitFor(() => expect(mockOpenExternalUrl).toHaveBeenCalledTimes(2));

    fireEvent.click(screen.getByRole("button", { name: /^Cancel$/i }));
    await waitFor(() => expect(mockCancelDevicePairing).toHaveBeenCalledWith(pairingStart.transactionId));
    expect(await screen.findByText(/Sign-in canceled\./i)).toBeTruthy();
    expect(screen.getByRole("button", { name: /Sign in with Nexus/i })).toBeTruthy();
  });

  it("polls while waiting, handles denial, and allows explicit retry", async () => {
    mockPollDevicePairing.mockResolvedValue({ status: "denied", error: "access_denied" });
    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole("button", { name: /Sign in with Nexus/i }));
    const alert = await screen.findByRole("alert", {}, { timeout: 2500 });
    expect(alert.textContent).toContain("canceled or denied");
    const retry = screen.getByRole("button", { name: /Try again/i });
    fireEvent.click(retry);
    await waitFor(() => expect(mockStartDevicePairing).toHaveBeenCalledTimes(2));
  });

  it("stops polling on expiry and allows retry", async () => {
    mockPollDevicePairing.mockResolvedValue({ status: "expired" });
    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole("button", { name: /Sign in with Nexus/i }));
    const alert = await screen.findByRole("alert", {}, { timeout: 2500 });
    expect(alert.textContent).toContain("expired");
    expect(screen.getByRole("button", { name: /Try again/i })).toBeTruthy();
  });

  it("completes automatically via status polling and checks the new session once", async () => {
    const check = vi.fn().mockImplementation(async () => {
      authState = { ...authState, user: { email: "member@masihawam.com", name: "Member" }, sessionStatus: "authenticated" };
      mockGetState.mockImplementation(() => authState);
    });
    setAuthState({ user: null, checked: true, sessionStatus: "anonymous", check });
    mockPollDevicePairing.mockResolvedValue({ status: "complete", returnTo: "/projects/p2" });
    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole("button", { name: /Sign in with Nexus/i }));
    await waitFor(() => expect(check).toHaveBeenCalledTimes(1), { timeout: 2500 });
    await waitFor(() => expect(screen.queryByLabelText("Verification code")).toBeNull());
  });

  it("does not poll while the document is hidden and resumes when visible", async () => {
    let hidden = true;
    Object.defineProperty(document, "hidden", { value: true, configurable: true });
    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole("button", { name: /Sign in with Nexus/i }));
    await screen.findByLabelText("Verification code");
    await new Promise((resolve) => setTimeout(resolve, 1150));
    expect(mockPollDevicePairing).not.toHaveBeenCalled();
    hidden = false;
    Object.defineProperty(document, "hidden", { value: false, configurable: true });
    document.dispatchEvent(new Event("visibilitychange"));
    await waitFor(() => expect(mockPollDevicePairing).toHaveBeenCalledTimes(1));
    void hidden;
  });

  it("shows actionable HTTPS requirement and does not offer sign-in when unavailable", async () => {
    mockFetchAuthStatus.mockResolvedValue({
      status: "ok",
      issuer: "https://masihawam.com/oidc",
      available: false,
      httpsRequired: true,
      message: "Sign-in requires HTTPS. Configure the Workspace public issuer with https://.",
    });
    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("HTTPS");
    expect(screen.queryByRole("button", { name: /Sign in with Nexus/i })).toBeNull();
    expect(mockStartDevicePairing).not.toHaveBeenCalled();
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
    expect(mockStartDevicePairing).not.toHaveBeenCalled();
  });

  it("shows retired-flow and logged-out messages without auto-starting", async () => {
    window.sessionStorage.setItem(SSO_LOGGED_OUT_KEY, "1");
    render(
      <MemoryRouter initialEntries={["/login?auth_error=retired_flow"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("retired");
    expect(mockStartDevicePairing).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: /Sign in with Nexus/i }));
    await waitFor(() => expect(mockStartDevicePairing).toHaveBeenCalledWith("/projects", false));
  });

  it("sanitizes unsafe return_to before sending start", async () => {
    render(
      <MemoryRouter initialEntries={["/login?return_to=https%3A%2F%2Fevil.example"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole("button", { name: /Sign in with Nexus/i }));
    await waitFor(() => expect(mockStartDevicePairing).toHaveBeenCalledWith("/projects", false));
  });

  it("keeps the login split in two columns without 12-column spans", async () => {
    render(
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>,
    );
    await screen.findByRole("button", { name: /Sign in with Nexus/i });
    const aside = screen.getByRole("complementary", { name: "Workspace highlights" });
    expect(aside.className).not.toContain("col-span-6");
    expect(aside.className).toContain("bg-card");
    expect(aside.className).toContain("dark:bg-background");
    expect(aside.className).not.toContain("bg-[#020202]");
    expect(aside.parentElement?.className).toContain("lg:grid-cols-[minmax(440px,1.05fr)_1fr]");
    expect(screen.getByText(/LOCAL-FIRST WORKSPACE/i).className).toContain("text-primary");
  });
});
