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

vi.mock("@/shared/state/projects-store", () => ({
  useProjectsStore: { getState: () => ({ reset: mockResetProjects }) },
}));

vi.mock("@/store/migrations-store", () => ({
  useMigrationsStore: { getState: () => ({ reset: mockResetMigrations }) },
}));

import { SSO_LOGGED_OUT_KEY, useAuthStore } from "../../src/store/auth-store";
import { useDependenciesStore } from "../../src/store/dependencies-store";
import { useSettingsStore } from "../../src/store/settings-store";

describe("auth-store", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useAuthStore.setState({ user: null, checked: false, sessionStatus: "unknown" });
    useDependenciesStore.getState().reset();
    useSettingsStore.setState({ open: false, tab: "agent", itemId: null, requestedProfiles: [], intentVersion: 0, returnFocus: null });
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
    useDependenciesStore.setState({
      connectors: [{ engine: "sqlite", name: "SQLite", bundled: "1.0.0" } as never],
      operations: { "op-logout": { id: "op-logout", kind: "connector", targetId: "sqlite", action: "install", os: "linux", arch: "amd64", status: "failed", phase: "checksum", createdAt: "2026-12-28T00:00:00Z", updatedAt: "2026-12-28T00:00:01Z", retryable: true, latestSequence: 4 } },
      operationOrder: ["op-logout"],
      operationEventsCursor: { "op-logout": 4 },
      operationsLoaded: true,
    });
    useSettingsStore.setState({ open: true, tab: "toolchains", itemId: "nodejs" });

    mockSignOut.mockResolvedValueOnce({ ok: true, endSessionUrl: "http://localhost:8790/oidc/session/end" });
    await useAuthStore.getState().logout();

    expect(mockResetProjects).toHaveBeenCalledTimes(1);
    expect(mockResetMigrations).toHaveBeenCalledTimes(1);
    expect(useDependenciesStore.getState().connectors).toEqual([]);
    expect(useDependenciesStore.getState().operations).toEqual({});
    expect(useDependenciesStore.getState().operationEventsCursor).toEqual({});
    expect(useSettingsStore.getState().open).toBe(false);
    expect(useAuthStore.getState().user).toBeNull();
    expect(useAuthStore.getState().sessionStatus).toBe("anonymous");
    expect(window.sessionStorage.getItem(SSO_LOGGED_OUT_KEY)).toBe("1");
    expect(assign).toHaveBeenCalledWith("http://localhost:8790/oidc/session/end");
  });

  it("resets dependency operations, cursors, and Settings on account switch", async () => {
    useAuthStore.setState({
      user: { sub: "u1", email: "a@b.c", name: "A" },
      checked: true,
      sessionStatus: "authenticated",
    });
    useDependenciesStore.setState({
      connectors: [{ engine: "sqlite", name: "SQLite", bundled: "1.0.0" } as never],
      operations: { "op-a": { id: "op-a", kind: "toolchain", targetId: "nodejs", action: "install", os: "linux", arch: "amd64", status: "succeeded", phase: "complete", createdAt: "2026-12-28T00:00:00Z", updatedAt: "2026-12-28T00:00:01Z", retryable: false, latestSequence: 2 } },
      operationOrder: ["op-a"],
      operationEventsCursor: { "op-a": 2 },
      operationsLoaded: true,
    });
    useSettingsStore.setState({ open: true, tab: "databases", itemId: "sqlite" });
    mockFetchMe.mockResolvedValueOnce({ kind: "user", user: { sub: "u2", email: "b@b.c", name: "B" } });

    await useAuthStore.getState().check();

    expect(useAuthStore.getState().user?.sub).toBe("u2");
    expect(useDependenciesStore.getState().connectors).toEqual([]);
    expect(useDependenciesStore.getState().operations).toEqual({});
    expect(useDependenciesStore.getState().operationEventsCursor).toEqual({});
    expect(useDependenciesStore.getState().operationsLoaded).toBe(false);
    expect(useSettingsStore.getState().open).toBe(false);

    useDependenciesStore.setState({
      operations: { "op-x": { id: "op-x", kind: "connector", targetId: "sqlite", action: "install", os: "linux", arch: "amd64", status: "succeeded", phase: "complete", createdAt: "2026-12-28T00:00:00Z", updatedAt: "2026-12-28T00:00:01Z", retryable: false, latestSequence: 1 } },
      operationOrder: ["op-x"],
    });
    mockFetchMe.mockResolvedValueOnce({ kind: "unreachable" });
    await useAuthStore.getState().check();
    expect(useAuthStore.getState().sessionStatus).toBe("unreachable");
    expect(useDependenciesStore.getState().operations).toEqual({});
  });
});
