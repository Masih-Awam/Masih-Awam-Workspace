import { useSyncExternalStore } from "react";
import { useThemeStore } from "@/store/theme-store";

const DARK_QUERY = "(prefers-color-scheme: dark)";

function subscribe(onChange: () => void) {
  const media = window.matchMedia(DARK_QUERY);
  media.addEventListener("change", onChange);
  return () => media.removeEventListener("change", onChange);
}

const systemPrefersDark = () => window.matchMedia(DARK_QUERY).matches;

export function useIsDark(): boolean {
  const mode = useThemeStore((state) => state.mode);
  const system = useSyncExternalStore(subscribe, systemPrefersDark);
  return mode === "dark" || (mode === "system" && system);
}
