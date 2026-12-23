import { beforeEach, describe, expect, it, vi } from "vitest";
import type { MeResult, SetupResult } from "../../src/adapters/auth-api";
import type { LoginOutcome } from "../../src/domain/auth";

const fetchMe = vi.fn<() => Promise<MeResult>>();
const signIn = vi.fn<(email: string, password: string) => Promise<LoginOutcome>>();
const setupAdmin = vi.fn<(email: string, password: string, confirmPassword: string) => Promise<SetupResult>>();
const signOut = vi.fn<() => Promise<boolean>>();
vi.mock("@/adapters/auth-api", () => ({
  fetchMe: () => fetchMe(),
  signIn: (email: string, password: string) => signIn(email, password),
  setupAdmin: (email: string, password: string, confirmPassword: string) => setupAdmin(email, password, confirmPassword),
  signOut: () => signOut(),
}));

// The cookie is the only credential: nothing may be written to web storage.
const setItem = vi.fn();
vi.stubGlobal("localStorage", { setItem, getItem: () => null, removeItem: vi.fn() });
vi.stubGlobal("sessionStorage", { setItem, getItem: () => null, removeItem: vi.fn() });

const { useAuthStore } = await import("../../src/store/auth-store");

const admin = { email: "admin@masihawam.com", name: "Administrator" };

beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.setState({ user: null, checked: false, sessionStatus: "unknown" });
});

describe("auth store", () => {
  it("learns the user from the session cookie", async () => {
    fetchMe.mockResolvedValue({ kind: "user", user: admin });
    await useAuthStore.getState().check();
    expect(useAuthStore.getState()).toMatchObject({ user: admin, checked: true, sessionStatus: "authenticated" });
  });

  it("tracks anonymous and unreachable sessionStatus when there is no user", async () => {
    fetchMe.mockResolvedValue({ kind: "anonymous" });
    await useAuthStore.getState().check();
    expect(useAuthStore.getState()).toMatchObject({ user: null, checked: true, sessionStatus: "anonymous" });

    useAuthStore.setState({ checked: false, sessionStatus: "unknown" });
    fetchMe.mockResolvedValue({ kind: "unreachable" });
    await useAuthStore.getState().check();
    expect(useAuthStore.getState()).toMatchObject({ user: null, checked: true, sessionStatus: "unreachable" });
  });

  it("shares one request between concurrent checks", async () => {
    fetchMe.mockResolvedValue({ kind: "anonymous" });
    await Promise.all([useAuthStore.getState().check(), useAuthStore.getState().check()]);
    expect(fetchMe).toHaveBeenCalledTimes(1);
  });

  it("signs in, then asks the backend who it is", async () => {
    signIn.mockResolvedValue("ok");
    fetchMe.mockResolvedValue({ kind: "user", user: admin });
    expect(await useAuthStore.getState().login("admin@masihawam.com", "pw")).toBe("ok");
    expect(useAuthStore.getState().user).toEqual(admin);
  });

  it("completes initial setup, then asks the backend who it is", async () => {
    setupAdmin.mockResolvedValue({ outcome: "ok" });
    fetchMe.mockResolvedValue({ kind: "user", user: admin });
    expect(await useAuthStore.getState().setup("admin@masihawam.com", "StrongPassw0rd!", "StrongPassw0rd!")).toEqual({
      outcome: "ok",
    });
    expect(useAuthStore.getState().user).toEqual(admin);
  });

  it("does not look for a session after failed setup and surfaces failure", async () => {
    setupAdmin.mockResolvedValue({ outcome: "conflict" });
    expect(await useAuthStore.getState().setup("admin@masihawam.com", "StrongPassw0rd!", "StrongPassw0rd!")).toEqual({
      outcome: "conflict",
    });
    expect(fetchMe).not.toHaveBeenCalled();

    setupAdmin.mockResolvedValue({ outcome: "ok" });
    fetchMe.mockResolvedValue({ kind: "anonymous" });
    expect(await useAuthStore.getState().setup("admin@masihawam.com", "StrongPassw0rd!", "StrongPassw0rd!")).toEqual({
      outcome: "error",
    });
  });

  it("does not look for a session after a refused login, and passes the reason on", async () => {
    signIn.mockResolvedValue("invalid");
    expect(await useAuthStore.getState().login("admin@masihawam.com", "bad")).toBe("invalid");
    expect(fetchMe).not.toHaveBeenCalled();
    expect(useAuthStore.getState().user).toBeNull();
  });

  it("reports an error when the cookie did not turn into a session", async () => {
    signIn.mockResolvedValue("ok");
    fetchMe.mockResolvedValue({ kind: "anonymous" });
    expect(await useAuthStore.getState().login("admin@masihawam.com", "pw")).toBe("error");
  });

  it("logs out only once the server confirmed it", async () => {
    useAuthStore.setState({ user: admin, checked: true });
    signOut.mockResolvedValue(false);
    await useAuthStore.getState().logout();
    expect(useAuthStore.getState().user).toEqual(admin);

    signOut.mockResolvedValue(true);
    await useAuthStore.getState().logout();
    expect(useAuthStore.getState().user).toBeNull();
  });

  it("never writes anything to web storage", async () => {
    signIn.mockResolvedValue("ok");
    setupAdmin.mockResolvedValue({ outcome: "ok" });
    fetchMe.mockResolvedValue({ kind: "user", user: admin });
    signOut.mockResolvedValue(true);
    await useAuthStore.getState().setup("admin@masihawam.com", "StrongPassw0rd!", "StrongPassw0rd!");
    await useAuthStore.getState().login("admin@masihawam.com", "pw");
    await useAuthStore.getState().logout();
    expect(setItem).not.toHaveBeenCalled();
  });
});
