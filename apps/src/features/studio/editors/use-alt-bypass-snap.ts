import { useEffect, useState } from "react";

/** Returns true while the Alt key is held down so users can temporarily bypass snap-to-grid. */
export function useAltBypassSnap(): boolean {
  const [bypass, setBypass] = useState(false);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Alt") setBypass(true);
    };
    const onKeyUp = (event: KeyboardEvent) => {
      if (event.key === "Alt") setBypass(false);
    };
    const onBlur = () => setBypass(false);

    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("keyup", onKeyUp);
    window.addEventListener("blur", onBlur);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("keyup", onKeyUp);
      window.removeEventListener("blur", onBlur);
    };
  }, []);

  return bypass;
}

/** Returns true while Ctrl (or Cmd on macOS) is held down so canvas Pan/Select mode flips live. */
export function useCtrlModifier(): boolean {
  const [held, setHeld] = useState(false);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Control" || event.key === "Meta") setHeld(true);
    };
    const onKeyUp = (event: KeyboardEvent) => {
      if (event.key === "Control" || event.key === "Meta") setHeld(false);
    };
    const onBlur = () => setHeld(false);

    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("keyup", onKeyUp);
    window.addEventListener("blur", onBlur);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("keyup", onKeyUp);
      window.removeEventListener("blur", onBlur);
    };
  }, []);

  return held;
}
