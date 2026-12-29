import { useEffect, type ReactNode } from "react";
import { useIsDark } from "./use-is-dark";

/** Keeps the browser-tab icon in step with the effective app theme, including manual overrides. */
function syncThemeFavicon(dark: boolean): void {
  const links = document.querySelectorAll<HTMLLinkElement>('link[rel="icon"][data-mawam-favicon]');
  for (const link of links) {
    const variant = link.dataset.mawamFavicon;
    link.media = variant === (dark ? "dark" : "light") ? "all" : "not all";
  }
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const dark = useIsDark();

  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    document.documentElement.style.colorScheme = dark ? "dark" : "light";
    syncThemeFavicon(dark);
  }, [dark]);

  return children;
}
