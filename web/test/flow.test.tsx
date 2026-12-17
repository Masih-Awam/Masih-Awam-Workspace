import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { FlowWindow } from "@/components/FlowWindow";
import { WalkthroughSection } from "@/components/WalkthroughSection";

describe("FlowWindow, ModernFlowchart, and WalkthroughSection", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("renders all 4 FlowWindow steps in static mode with no Replay button", () => {
    const { rerender } = render(<FlowWindow step={0} play={false} />);
    expect(screen.getByText(/Build an invoice portal\./)).toBeInTheDocument();
    expect(screen.getByText("Blueprint ready · 3 / 3")).toBeInTheDocument();

    rerender(<FlowWindow step={1} play={false} />);
    expect(
      screen.getByRole("img", { name: /ApproveInvoice visual workflow/ }),
    ).toBeInTheDocument();
    expect(screen.getByText("Completed · Saved to Invoice")).toBeInTheDocument();
    expect(screen.getByText("7 / 7")).toBeInTheDocument();

    rerender(<FlowWindow step={2} play={false} />);
    expect(screen.getByText("Pre-launch verification")).toBeInTheDocument();
    expect(screen.getByText("Ready to publish")).toBeInTheDocument();

    rerender(<FlowWindow step={3} play={false} />);
    expect(screen.getByText("4 · 1-Click Publish")).toBeInTheDocument();
    expect(screen.getByText("Frontend app")).toBeInTheDocument();
    expect(screen.getByText("Migration journal")).toBeInTheDocument();
    expect(screen.getByText("Recorded")).toBeInTheDocument();
    expect(
      screen.getByText("Published in local OS sandbox · Instant rollback ready"),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Replay/ })).toBeNull();
  });

  it("animates PromptView, ModernFlowchart, VerifyView, and ServeView step-by-step when play is true", () => {
    vi.useFakeTimers();

    const { rerender, unmount } = render(<FlowWindow step={0} play />);
    expect(screen.getByText("Drafting · 0 / 3")).toBeInTheDocument();

    act(() => {
      vi.advanceTimersByTime(1750);
    });
    expect(screen.getByText("Building...")).toBeInTheDocument();

    act(() => {
      vi.advanceTimersByTime(2600);
    });
    expect(screen.getByText("Blueprint ready · 3 / 3")).toBeInTheDocument();

    // Step 1: ModernFlowchart live execution 0 -> 7
    rerender(<FlowWindow step={1} play />);
    expect(screen.getByText("Running: Start · Submitted")).toBeInTheDocument();
    for (let s = 1; s <= 6; s += 1) {
      act(() => {
        vi.advanceTimersByTime(540);
      });
    }
    expect(screen.getByText("Syncing: Invoice table")).toBeInTheDocument();
    act(() => {
      vi.advanceTimersByTime(540);
    });
    expect(screen.getByText("Completed · Saved to Invoice")).toBeInTheDocument();

    // Step 2: VerifyView live check progression 0/3 -> 3/3
    rerender(<FlowWindow step={2} play />);
    expect(screen.getByText("Running sandbox checks · 0 / 3")).toBeInTheDocument();
    act(() => {
      vi.advanceTimersByTime(2900);
    });
    expect(screen.getByText("Ready to publish")).toBeInTheDocument();

    // Step 3: ServeView live 1-Click Publish progression
    rerender(<FlowWindow step={3} play />);
    expect(screen.getByText("Starting...")).toBeInTheDocument();
    expect(screen.getAllByText("Pending")).toHaveLength(4);
    act(() => {
      vi.advanceTimersByTime(3200);
    });
    expect(screen.getByText("Live")).toBeInTheDocument();
    expect(screen.getAllByText("Running")).toHaveLength(2);
    expect(screen.getByText("Recorded")).toBeInTheDocument();
    expect(screen.getByText("Ready")).toBeInTheDocument();
    expect(
      screen.getByText("Published in local OS sandbox · Instant rollback ready"),
    ).toBeInTheDocument();

    unmount();
  });

  it("auto-plays and loops through all 4 WalkthroughSection steps on load", () => {
    vi.useFakeTimers();
    render(<WalkthroughSection />);

    expect(screen.getByRole("tab", { name: /01 · Describe/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );

    act(() => {
      vi.advanceTimersByTime(5600);
    });
    expect(screen.getByRole("tab", { name: /02 · Shape/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );

    act(() => {
      vi.advanceTimersByTime(5200);
    });
    expect(screen.getByRole("tab", { name: /03 · Verify/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );

    act(() => {
      vi.advanceTimersByTime(4600);
    });
    expect(screen.getByRole("tab", { name: /04 · Publish/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );

    act(() => {
      vi.advanceTimersByTime(5400);
    });
    expect(screen.getByRole("tab", { name: /01 · Describe/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  it("switches walkthrough steps via horizontal tabs and bottom columns with no footer controls", () => {
    render(<WalkthroughSection />);

    expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Next" })).toBeNull();
    expect(screen.queryByText("Technical detail")).toBeNull();

    const shapeTab = screen.getByRole("tab", { name: /02 · Shape/ });
    fireEvent.click(shapeTab);
    expect(shapeTab).toHaveAttribute("aria-selected", "true");

    fireEvent.click(screen.getByRole("button", { name: /04 Ship in one click/ }));
    expect(screen.getByRole("tab", { name: /04 · Publish/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });
});
