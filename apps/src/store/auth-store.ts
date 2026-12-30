import { create } from "zustand";
import { fetchMe, signOut } from "@/adapters/auth-api";
import { isDesktopMode } from "@/adapters/desktop-api";
import type { User } from "@/domain/auth";
import { useGitHubStore } from "./github-store";
import { useMigrationsStore } from "./migrations-store";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useDependenciesStore } from "./dependencies-store";
import { useSettingsStore } from "./settings-store";

export type SessionStatus = "unknown" | "authenticated" | "anonymous" | "unreachable";

interface AuthState {
  user: User | null;
  /** False until the first GET /api/v1/me has answered, so a reload does not flash the login page. */
  checked: boolean;
  sessionStatus: SessionStatus;
  /** Asks the backend whether the cookie is a live session. */
  check: () => Promise<void>;
  /** Ends the server session and redirects to Nexus RP-Initiated Logout when configured. */
  logout: () => Promise<void>;
}

let checking: Promise<void> | null = null;

export const SSO_LOGGED_OUT_KEY = "mawam.sso.loggedOut";

function resetAccountCaches() {
  useGitHubStore.getState().invalidate();
  useProjectsStore.getState().reset();
  useMigrationsStore.getState().reset();
  useDependenciesStore.getState().reset();
  useSettingsStore.getState().closeSettings();
}

// Nothing here is persisted: the only credential is the HttpOnly cookie, which scripts cannot read.
export const useAuthStore = create<AuthState>()((set, get) => ({
  user: null,
  checked: false,
  sessionStatus: "unknown",
  check: () => {
    checking ??= fetchMe()
      .then((result) => {
        const prevUser = get().user;
        if (result.kind === "user") {
          if (prevUser && prevUser.sub !== result.user.sub) {
            resetAccountCaches();
          }
          set({ user: result.user, checked: true, sessionStatus: "authenticated" });
        } else if (result.kind === "anonymous") {
          if (prevUser) {
            resetAccountCaches();
          }
          set({ user: null, checked: true, sessionStatus: "anonymous" });
        } else {
          if (prevUser) {
            resetAccountCaches();
          }
          set({ user: null, checked: true, sessionStatus: "unreachable" });
        }
      })
      .finally(() => {
        checking = null;
      });
    return checking;
  },
  logout: async () => {
    const result = await signOut();
    if (result.ok) {
      resetAccountCaches();
      set({ user: null, sessionStatus: "anonymous" });
      if (typeof window !== "undefined") {
        try {
          window.sessionStorage.setItem(SSO_LOGGED_OUT_KEY, "1");
        } catch {
          // Ignore storage restrictions.
        }
        if (result.endSessionUrl && !isDesktopMode()) {
          window.location.assign(result.endSessionUrl);
        }
      }
    }
  },
}));
