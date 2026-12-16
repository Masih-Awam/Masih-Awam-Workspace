import { act, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { FlowSection } from "@/components/FlowSection";
import { FlowWindow } from "@/components/FlowWindow";

describe("FlowWindow and FlowSection", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("renders all 4 FlowWindow steps in static mode", () => {
    const { rerender } = render(<FlowWindow step={0} play={false} />);
    expect(screen.getByText(/Build an invoice portal\./)).toBeInTheDocument();
    expect(screen.getByText("Planner agent")).toBeInTheDocument();

    rerender(<FlowWindow step={1} play={false} />);
    expect(screen.getByRole("img", { name: /ApproveInvoice server action flow/ })).toBeInTheDocument();
    expect(screen.getByText("CheckRole(Finance)")).toBeInTheDocument();
    expect(screen.getByText("True")).toBeInTheDocument();
    expect(screen.getByText("False")).toBeInTheDocument();

    rerender(<FlowWindow step={2} play={false} />);
    expect(screen.getByText("schema.sql")).toBeInTheDocument();
    expect(screen.getByText(/Generated from the model/)).toBeInTheDocument();

    rerender(<FlowWindow step={3} play={false} />);
    expect(screen.getByText("INV-1043")).toBeInTheDocument();
    expect(screen.getAllByText("Passed")).toHaveLength(5);
  });

  it("animates typing and approval timers when play is true", () => {
    vi.useFakeTimers();

    const { rerender, unmount } = render(<FlowWindow step={0} play />);
    act(() => {
      vi.advanceTimersByTime(500);
    });
    expect(screen.getByText(/Build an invoice/)).toBeInTheDocument();
    act(() => {
      vi.advanceTimersByTime(4000);
    });
    expect(screen.getByText(/finance approves anything over \$5,000\./)).toBeInTheDocument();

    rerender(<FlowWindow step={1} play />);
    expect(screen.getByText("GetInvoice")).toBeInTheDocument();

    rerender(<FlowWindow step={2} play />);
    expect(screen.getByText(/approveInvoice\(id: string\)/)).toBeInTheDocument();

    rerender(<FlowWindow step={3} play />);
    expect(screen.getByText("Needs finance")).toBeInTheDocument();
    act(() => {
      vi.advanceTimersByTime(3600);
    });
    expect(screen.queryByText("Needs finance")).not.toBeInTheDocument();
    expect(screen.getAllByText("Passed")).toHaveLength(5);

    // Trigger interval cleanup before typing finishes
    rerender(<FlowWindow step={0} play />);
    act(() => {
      vi.advanceTimersByTime(90);
    });
    unmount();
  });

  it("updates active step via IntersectionObserver and cleans up on unmount", () => {
    let observerCallback: IntersectionObserverCallback | undefined;
    const observe = vi.fn();
    const disconnect = vi.fn();

    class MockIntersectionObserver {
      constructor(cb: IntersectionObserverCallback) {
        observerCallback = cb;
      }
      observe = observe;
      unobserve = vi.fn();
      disconnect = disconnect;
    }

    vi.stubGlobal("IntersectionObserver", MockIntersectionObserver);

    const { container, unmount } = render(<FlowSection />);
    expect(observe).toHaveBeenCalledTimes(4);

    const stepElements = container.querySelectorAll("li[data-step]");
    act(() => {
      observerCallback?.(
        [
          {
            isIntersecting: false,
            target: stepElements[0],
          } as unknown as IntersectionObserverEntry,
          {
            isIntersecting: true,
            target: stepElements[2],
          } as unknown as IntersectionObserverEntry,
        ],
        {} as IntersectionObserver,
      );
    });

    expect(stepElements[2]).toHaveClass("border-accent");
    expect(stepElements[0]).toHaveClass("border-line");

    unmount();
    expect(disconnect).toHaveBeenCalledTimes(1);
  });
});
