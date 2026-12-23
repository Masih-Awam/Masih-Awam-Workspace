import { create } from "zustand";
import { fetchMe, setupAdmin, signIn, signOut, type SetupResult } from "@/adapters/auth-api";
import type { LoginOutcome, User } from "@/domain/auth";
import { useMigrationsStore } from "./migrations-store";
import { useProjectsStore } from "./projects-store";

export type SessionStatus = "unknown" | "authenticated" | "anonymous" | "unreachable";

interface AuthState {
  user: User | null;
  /** False until the first GET /api/v1/me has answered, so a reload does not flash the login page. */
  checked: boolean;
  sessionStatus: SessionStatus;
  /** Asks the backend whether the cookie is a live session. */
  check: () => Promise<void>;
  login: (email: string, password: string) => Promise<LoginOutcome>;
  setup: (email: string, password: string, confirmPassword: string) => Promise<SetupResult>;
  /** Ends the server session; the user is only cleared once the server confirmed it. */
  logout: () => Promise<void>;
}

let checking: Promise<void> | null = null;

// Nothing here is persisted: the only credential is the HttpOnly cookie, which scripts cannot read.
export const useAuthStore = create<AuthState>()((set, get) => ({
  user: null,
  checked: false,
  sessionStatus: "unknown",
  check: () => {
    checking ??= fetchMe()
      .then((result) => {
        if (result.kind === "user") {
          set({ user: result.user, checked: true, sessionStatus: "authenticated" });
        } else if (result.kind === "anonymous") {
          set({ user: null, checked: true, sessionStatus: "anonymous" });
        } else {
          set({ user: null, checked: true, sessionStatus: "unreachable" });
        }
      })
      .finally(() => {
        checking = null;
      });
    return checking;
  },
  login: async (email, password) => {
    const outcome = await signIn(email, password);
    if (outcome !== "ok") return outcome;
    // A check that started before the cookie existed would answer "anonymous": let it finish, then ask again.
    await checking;
    await get().check();
    return get().user ? "ok" : "error";
  },
  setup: async (email, password, confirmPassword) => {
    const result = await setupAdmin(email, password, confirmPassword);
    if (result.outcome !== "ok") return result;
    await checking;
    await get().check();
    return { outcome: get().user ? "ok" : "error" };
  },
  logout: async () => {
    if (await signOut()) {
      useProjectsStore.getState().reset();
      useMigrationsStore.getState().reset();
      set({ user: null, sessionStatus: "anonymous" });
    }
  },
}));
