// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { MeResult, SetupResult } from "@/adapters/auth-api";
import type { CheckEmailResult, LoginOutcome } from "@/domain/auth";

const fetchMe = vi.fn<() => Promise<MeResult>>();
const fetchAuthStatus = vi.fn<() => Promise<{ setupRequired: boolean }>>();
const checkEmail = vi.fn<(email: string) => Promise<CheckEmailResult>>();
const setupAdmin = vi.fn<(email: string, password: string, confirmPassword: string) => Promise<SetupResult>>();
const signIn = vi.fn<(email: string, password: string) => Promise<LoginOutcome>>();
const signOut = vi.fn<() => Promise<boolean>>();

vi.mock("@/adapters/auth-api", () => ({
  fetchMe: () => fetchMe(),
  fetchAuthStatus: () => fetchAuthStatus(),
  checkEmail: (email: string) => checkEmail(email),
  setupAdmin: (email: string, password: string, confirmPassword: string) => setupAdmin(email, password, confirmPassword),
  signIn: (email: string, password: string) => signIn(email, password),
  signOut: () => signOut(),
}));

const { ThemeProvider } = await import("@/components/theme-provider");
const { useAuthStore } = await import("@/store/auth-store");
const { LoginPage } = await import("@/features/auth/LoginPage");

function renderLoginPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/login"]}>
        <LoginPage />
      </MemoryRouter>
    </ThemeProvider>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  Object.defineProperty(window, "matchMedia", {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  });
  useAuthStore.setState({ user: null, checked: true });
});

afterEach(() => {
  cleanup();
});

describe("LoginPage email-first & password setup flow", () => {
  it("starts with email only, transitions to create password + confirm password with view toggles on fresh install", async () => {
    fetchAuthStatus.mockResolvedValue({ setupRequired: true });
    checkEmail.mockResolvedValue({ kind: "ok", email: "owner@example.com", setupRequired: true });
    setupAdmin.mockResolvedValue({ outcome: "ok" });
    fetchMe.mockResolvedValue({ kind: "user", user: { email: "owner@example.com", name: "Administrator" } });

    renderLoginPage();

    await waitFor(() => expect(screen.getByLabelText("Email")).toBeTruthy());
    expect(screen.queryByLabelText("Password")).toBeNull();
    expect(screen.queryByLabelText("Create password")).toBeNull();

    // Invalid email is blocked client-side
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "invalid" } });
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(screen.getByRole("alert").textContent).toMatch(/valid email/i);
    expect(checkEmail).not.toHaveBeenCalled();

    // Valid email transitions to Create password step
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "Owner@Example.com" } });
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));

    await waitFor(() => expect(screen.getByLabelText("Create password")).toBeTruthy());
    expect(screen.getByLabelText("Confirm password")).toBeTruthy();

    const pwdInput = screen.getByLabelText("Create password") as HTMLInputElement;
    const confirmInput = screen.getByLabelText("Confirm password") as HTMLInputElement;
    expect(pwdInput.type).toBe("password");
    expect(confirmInput.type).toBe("password");

    // View toggles reveal and hide both password fields independently
    fireEvent.click(screen.getByRole("button", { name: "Show password" }));
    expect(pwdInput.type).toBe("text");
    expect(confirmInput.type).toBe("password");
    fireEvent.click(screen.getByRole("button", { name: "Show confirm password" }));
    expect(confirmInput.type).toBe("text");
    fireEvent.click(screen.getByRole("button", { name: "Hide password" }));
    expect(pwdInput.type).toBe("password");

    // Mismatched confirm password shows feedback and blocks submit
    fireEvent.change(pwdInput, { target: { value: "pass12" } });
    fireEvent.change(confirmInput, { target: { value: "other12" } });
    expect(screen.getByText("Passwords do not match")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Create password" }));
    expect(setupAdmin).not.toHaveBeenCalled();

    // Matching confirm password submits setupAdmin (without 12-char restriction)
    fireEvent.change(confirmInput, { target: { value: "pass12" } });
    expect(screen.getByText("Passwords match")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Create password" }));

    await waitFor(() =>
      expect(setupAdmin).toHaveBeenCalledWith("owner@example.com", "pass12", "pass12"),
    );
  });

  it("shows email + password together with view toggle immediately when setup is already complete", async () => {
    fetchAuthStatus.mockResolvedValue({ setupRequired: false });
    signIn.mockResolvedValue("ok");
    fetchMe.mockResolvedValue({ kind: "user", user: { email: "admin@masihawam.com", name: "Administrator" } });

    renderLoginPage();

    await waitFor(() => expect(screen.getByLabelText("Email")).toBeTruthy());
    const pwdInput = screen.getByLabelText("Password") as HTMLInputElement;
    expect(pwdInput.type).toBe("password");

    fireEvent.click(screen.getByRole("button", { name: "Show password" }));
    expect(pwdInput.type).toBe("text");

    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "admin@masihawam.com" } });
    fireEvent.change(pwdInput, { target: { value: "ExistingStrongPass!2026" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

    await waitFor(() => expect(signIn).toHaveBeenCalledWith("admin@masihawam.com", "ExistingStrongPass!2026"));
    expect(checkEmail).not.toHaveBeenCalled();
  });

  it("lets the user return to the email step via Change button during fresh setup", async () => {
    fetchAuthStatus.mockResolvedValue({ setupRequired: true });
    checkEmail.mockResolvedValue({ kind: "ok", email: "owner@example.com", setupRequired: true });

    renderLoginPage();

    await waitFor(() => expect(screen.getByLabelText("Email")).toBeTruthy());
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "owner@example.com" } });
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));

    await waitFor(() => expect(screen.getByRole("button", { name: "Change" })).toBeTruthy());
    fireEvent.click(screen.getByRole("button", { name: "Change" }));

    expect(screen.getByLabelText("Email")).toBeTruthy();
  });
});
