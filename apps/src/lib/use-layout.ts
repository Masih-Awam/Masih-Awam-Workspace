import { useSyncExternalStore } from "react";
import { layoutFor, type Layout } from "./viewport";

function subscribe(onChange: () => void) {
  window.addEventListener("resize", onChange);
  return () => window.removeEventListener("resize", onChange);
}

/** The current layout. It only changes when the width crosses a breakpoint, not on every resize. */
export function useLayout(): Layout {
  return useSyncExternalStore(subscribe, () => layoutFor(window.innerWidth), () => "desktop");
}
