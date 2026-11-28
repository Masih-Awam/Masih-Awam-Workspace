import { useEffect, type ReactNode } from "react";
import { useIsDark } from "./use-is-dark";

export function ThemeProvider({ children }: { children: ReactNode }) {
  const dark = useIsDark();

  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    document.documentElement.style.colorScheme = dark ? "dark" : "light";
  }, [dark]);

  return children;
}
