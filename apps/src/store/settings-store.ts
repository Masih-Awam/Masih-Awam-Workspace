import { create } from "zustand";

export type WorkspaceSettingsTab = "agent" | "github" | "databases" | "toolchains" | "security";

export interface OpenSettingsIntent {
  tab?: WorkspaceSettingsTab;
  itemId?: string;
  requestedProfiles?: string[];
}

interface SettingsState {
  open: boolean;
  tab: WorkspaceSettingsTab;
  itemId: string | null;
  requestedProfiles: string[];
  intentVersion: number;
  returnFocus: HTMLElement | null;
  openSettings: (intent?: OpenSettingsIntent) => void;
  setTab: (tab: WorkspaceSettingsTab) => void;
  closeSettings: () => void;
  takeReturnFocus: () => HTMLElement | null;
}

export const useSettingsStore = create<SettingsState>()((set, get) => ({
  open: false,
  tab: "agent",
  itemId: null,
  requestedProfiles: [],
  intentVersion: 0,
  returnFocus: null,
  openSettings: (intent) => {
    const previous = get();
    const active = typeof document !== "undefined" ? (document.activeElement as HTMLElement | null) : null;
    set({
      open: true,
      tab: intent?.tab ?? previous.tab,
      itemId: intent?.itemId ?? null,
      requestedProfiles: intent?.requestedProfiles ? [...intent.requestedProfiles] : [],
      intentVersion: previous.intentVersion + 1,
      returnFocus: previous.open && previous.returnFocus ? previous.returnFocus : active,
    });
  },
  setTab: (tab) => set({ tab, itemId: null }),
  closeSettings: () => set({ open: false, itemId: null, requestedProfiles: [], returnFocus: null }),
  takeReturnFocus: () => {
    const focused = get().returnFocus;
    return focused && focused.isConnected ? focused : null;
  },
}));

/** Imperative helper used by contextual project entry points. */
export function openWorkspaceSettings(intent?: OpenSettingsIntent): void {
  useSettingsStore.getState().openSettings(intent);
}
