import { useEffect, useRef } from "react";

/**
 * Polls an async callback on a fixed interval while `enabled` is true and the browser tab is visible.
 * Prevents overlapping ticks, aborts in-flight reads on unmount/disable/hide, and resumes cleanly when visible.
 */
export function useVisibilityPoll(
  callback: (signal: AbortSignal) => Promise<void> | void,
  intervalMs: number,
  enabled: boolean,
): void {
  const cbRef = useRef(callback);

  useEffect(() => {
    cbRef.current = callback;
  });

  useEffect(() => {
    if (!enabled || intervalMs <= 0) return;

    let disposed = false;
    let inFlight = false;
    let timer: number | undefined;
    let controller: AbortController | null = null;

    const clearTimer = () => {
      if (timer !== undefined) {
        window.clearTimeout(timer);
        timer = undefined;
      }
    };

    const scheduleNext = () => {
      clearTimer();
      if (disposed || typeof document === "undefined" || document.hidden) return;
      timer = window.setTimeout(() => {
        void tick();
      }, intervalMs);
    };

    const tick = async () => {
      if (disposed || inFlight || (typeof document !== "undefined" && document.hidden)) {
        return;
      }
      inFlight = true;
      controller?.abort();
      const ac = new AbortController();
      controller = ac;
      try {
        await cbRef.current(ac.signal);
      } catch {
        // Callers handle/display their own errors; aborted ticks are ignored.
      } finally {
        inFlight = false;
        if (controller === ac) controller = null;
        if (!disposed && typeof document !== "undefined" && !document.hidden) {
          scheduleNext();
        }
      }
    };

    const onVisibilityChange = () => {
      if (typeof document === "undefined") return;
      if (document.hidden) {
        clearTimer();
        controller?.abort();
        controller = null;
      } else if (!disposed) {
        void tick();
      }
    };

    if (typeof document !== "undefined") {
      document.addEventListener("visibilitychange", onVisibilityChange);
      if (!document.hidden) {
        scheduleNext();
      }
    }

    return () => {
      disposed = true;
      clearTimer();
      controller?.abort();
      controller = null;
      if (typeof document !== "undefined") {
        document.removeEventListener("visibilitychange", onVisibilityChange);
      }
    };
  }, [enabled, intervalMs]);
}
