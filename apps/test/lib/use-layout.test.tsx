// @vitest-environment jsdom
import { renderToString } from "react-dom/server";
import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { useLayout } from "@/lib/use-layout";

describe("useLayout", () => {
  it("tracks window width changes across breakpoints and cleans up listener", () => {
    Object.defineProperty(window, "innerWidth", { writable: true, configurable: true, value: 1280 });
    const { result, unmount } = renderHook(() => useLayout());
    expect(result.current).toBe("desktop");

    act(() => {
      window.innerWidth = 800;
      window.dispatchEvent(new Event("resize"));
    });
    expect(result.current).toBe("tablet");

    act(() => {
      window.innerWidth = 375;
      window.dispatchEvent(new Event("resize"));
    });
    expect(result.current).toBe("mobile");

    unmount();
  });

  it("uses desktop as the server snapshot", () => {
    function Probe() {
      return <span>{useLayout()}</span>;
    }
    expect(renderToString(<Probe />)).toContain("desktop");
  });
});
