// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useVisibilityPoll } from "@/lib/use-visibility-poll";

describe("useVisibilityPoll", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    Object.defineProperty(document, "hidden", { configurable: true, value: false });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("pauses when document is hidden, prevents overlap, and resumes when visible", async () => {
    let calls = 0;
    let aborted = false;
    const cb = vi.fn((signal: AbortSignal) => {
      calls++;
      signal.addEventListener("abort", () => {
        aborted = true;
      });
      return new Promise<void>((resolve) => {
        setTimeout(resolve, 100);
      });
    });

    renderHook(() => useVisibilityPoll(cb, 500, true));

    // Advance 500ms -> first tick starts
    await act(async () => {
      vi.advanceTimersByTime(500);
    });
    expect(calls).toBe(1);

    // Finish first tick (100ms) -> schedules next
    await act(async () => {
      vi.advanceTimersByTime(100);
    });

    // Hide document -> pauses polling
    Object.defineProperty(document, "hidden", { configurable: true, value: true });
    await act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
      vi.advanceTimersByTime(2000);
    });
    expect(calls).toBe(1);

    // Show document -> resumes immediately
    Object.defineProperty(document, "hidden", { configurable: true, value: false });
    await act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
    });
    expect(calls).toBe(2);

    // Hide while in-flight -> aborts signal
    Object.defineProperty(document, "hidden", { configurable: true, value: true });
    await act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
    });
    expect(aborted).toBe(true);
  });
});
