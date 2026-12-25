// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { MeResult, SignOutResult } from "../../src/adapters/auth-api";

const { mockFetchMe, mockSignOut, mockResetProjects, mockResetMigrations } = vi.hoisted(() => ({
  mockFetchMe: vi.fn<() => Promise<MeResult>>(),
  mockSignOut: vi.fn<() => Promise<SignOutResult>>(),
  mockResetProjects: vi.fn(),
  mockResetMigrations: vi.fn(),
}));

vi.mock("@/adapters/auth-api", () => ({
  fetchMe: () => mockFetchMe(),
  signOut: () => mockSignOut(),
}));

vi.mock("@/store/projects-store", () => ({
  useProjectsStore: { getState: () => ({ reset: mockResetProjects }) },
}));

vi.mock("@/store/migrations-store", () => ({
  useMigrationsStore: { getState: () => ({ reset: mockResetMigrations }) },
}));

import { SSO_LOGGED_OUT_KEY, useAuthStore } from "../../src/store/auth-store";

describe("auth-store", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useAuthStore.setState({ user: null, checked: false, sessionStatus: "unknown" });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("sets authenticated, anonymous, and unreachable states via check()", async () => {
    mockFetchMe.mockResolvedValueOnce({ kind: "user", user: { sub: "u1", email: "a@b.c", name: "A" } });
    await useAuthStore.getState().check();
    expect(useAuthStore.getState().sessionStatus).toBe("authenticated");
    expect(useAuthStore.getState().user).toEqual({ sub: "u1", email: "a@b.c", name: "A" });

    mockFetchMe.mockResolvedValueOnce({ kind: "anonymous" });
    await useAuthStore.getState().check();
    expect(useAuthStore.getState().sessionStatus).toBe("anonymous");
    expect(useAuthStore.getState().user).toBeNull();

    mockFetchMe.mockResolvedValueOnce({ kind: "unreachable" });
    await useAuthStore.getState().check();
    expect(useAuthStore.getState().sessionStatus).toBe("unreachable");
  });

  it("resets stores, marks loggedOut flag, and redirects to Nexus endSessionUrl on logout()", async () => {
    const assign = vi.fn();
    Object.defineProperty(window, "location", { value: { assign }, configurable: true });
    window.sessionStorage.removeItem(SSO_LOGGED_OUT_KEY);
    useAuthStore.setState({ user: { email: "a@b.c", name: "A" }, checked: true, sessionStatus: "authenticated" });

    mockSignOut.mockResolvedValueOnce({ ok: true, endSessionUrl: "http://localhost:8790/oidc/session/end" });
    await useAuthStore.getState().logout();

    expect(mockResetProjects).toHaveBeenCalledTimes(1);
    expect(mockResetMigrations).toHaveBeenCalledTimes(1);
    expect(useAuthStore.getState().user).toBeNull();
    expect(useAuthStore.getState().sessionStatus).toBe("anonymous");
    expect(window.sessionStorage.getItem(SSO_LOGGED_OUT_KEY)).toBe("1");
    expect(assign).toHaveBeenCalledWith("http://localhost:8790/oidc/session/end");
  });
});
