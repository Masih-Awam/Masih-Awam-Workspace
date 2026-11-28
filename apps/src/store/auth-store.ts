import { create } from "zustand";
import { persist } from "zustand/middleware";
import { validateCredentials } from "@/domain/auth";

interface AuthState {
  email: string | null;
  /** Returns an error message, or null when the login succeeded. */
  login: (email: string, password: string) => string | null;
  logout: () => void;
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set) => ({
      email: null,
      login: (email, password) => {
        const error = validateCredentials(email, password);
        if (error) return error;
        set({ email: email.trim() });
        return null;
      },
      logout: () => set({ email: null }),
    }),
    { name: "mawam.auth", partialize: (state) => ({ email: state.email }) },
  ),
);
