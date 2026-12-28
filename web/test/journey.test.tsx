import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { JourneySection } from "@/components/JourneySection";
import {
  AutoIntersectionObserver,
  installMatchMedia,
  ManualIntersectionObserver,
} from "./helpers";

function selectedStageButton(): string {
  return (
    screen
      .getAllByRole("button")
      .find(
        (button) =>
          button.classList.contains("journey-label") &&
          button.getAttribute("aria-pressed") === "true",
      )?.textContent ?? ""
  );
}

describe("JourneySection v7 animated workflow", () => {
  beforeEach(() => {
    installMatchMedia(false);
    ManualIntersectionObserver.reset();
    vi.stubGlobal("IntersectionObserver", AutoIntersectionObserver);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    installMatchMedia(false);
    ManualIntersectionObserver.reset();
  });

  it("renders the three faithful workflow panels and initial Describe step", () => {
    render(<JourneySection />);

    expect(
      screen.getByRole("heading", { level: 2, name: "How it works" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("From a plan to a running app."),
    ).toBeInTheDocument();
    expect(screen.getByText("Assistant")).toBeInTheDocument();
    expect(screen.getByText("MCP and Skills")).toBeInTheDocument();
    expect(screen.getByText("Studio")).toBeInTheDocument();
    expect(screen.getByText("Low-code")).toBeInTheDocument();
    expect(screen.getByText("Project IDE")).toBeInTheDocument();
    expect(screen.getByText("src / App.tsx")).toBeInTheDocument();

    expect(screen.getByText("Build an invoice approval portal.")).toBeInTheDocument();
    expect(screen.getByText("Approve & build")).toBeInTheDocument();
    expect(screen.getByText("Amount > $5,000?")).toBeInTheDocument();
    expect(screen.getByText(/Local preview/)).toBeInTheDocument();

    expect(selectedStageButton()).toMatch(/Describe/);
    expect(document.querySelector(".journey-stage")).toHaveAttribute(
      "data-step",
      "0",
    );
    expect(
      screen.getByRole("button", { name: "Pause workflow animation" }),
    ).toBeInTheDocument();
  });

  it("autoplays Describe to Shape to Build once in view and loops", () => {
    vi.useFakeTimers();
    render(<JourneySection />);

    expect(selectedStageButton()).toMatch(/Describe/);
    act(() => {
      vi.advanceTimersByTime(2199);
    });
    expect(selectedStageButton()).toMatch(/Describe/);

    act(() => {
      vi.advanceTimersByTime(1);
    });
    expect(selectedStageButton()).toMatch(/Shape/);
    expect(document.querySelector(".journey-stage")).toHaveAttribute(
      "data-step",
      "1",
    );

    act(() => {
      vi.advanceTimersByTime(4400);
    });
    expect(selectedStageButton()).toMatch(/Build/);
    expect(document.querySelector(".journey-stage")).toHaveAttribute(
      "data-step",
      "2",
    );

    act(() => {
      vi.advanceTimersByTime(4400);
    });
    expect(selectedStageButton()).toMatch(/Describe/);
  });

  it("supports manual selection and pause/play controls", () => {
    vi.useFakeTimers();
    render(<JourneySection />);

    fireEvent.click(
      screen.getByRole("button", { name: "Pause workflow animation" }),
    );
    expect(
      screen.getByRole("button", { name: "Play workflow animation" }),
    ).toBeInTheDocument();
    act(() => {
      vi.advanceTimersByTime(10000);
    });
    expect(selectedStageButton()).toMatch(/Describe/);

    fireEvent.click(screen.getByRole("button", { name: /Build/ }));
    expect(selectedStageButton()).toMatch(/Build/);
    expect(document.querySelector(".journey-stage")).toHaveClass("stopped");

    fireEvent.click(
      screen.getByRole("button", { name: "Play workflow animation" }),
    );
    act(() => {
      vi.advanceTimersByTime(2200);
    });
    expect(selectedStageButton()).toMatch(/Describe/);
  });

  it("honors reduced motion and still allows manual steps", () => {
    installMatchMedia(true);
    vi.useFakeTimers();
    render(<JourneySection />);

    act(() => {
      vi.advanceTimersByTime(12000);
    });
    expect(selectedStageButton()).toMatch(/Describe/);

    fireEvent.click(screen.getByRole("button", { name: /Shape/ }));
    expect(selectedStageButton()).toMatch(/Shape/);
  });

  it("does not autoplay until the stage is observed in view", () => {
    vi.stubGlobal("IntersectionObserver", ManualIntersectionObserver);
    vi.useFakeTimers();
    render(<JourneySection />);

    act(() => {
      vi.advanceTimersByTime(10000);
    });
    expect(selectedStageButton()).toMatch(/Describe/);
    expect(document.querySelector(".journey-stage")).not.toHaveClass("in-view");

    act(() => {
      ManualIntersectionObserver.triggerAll(true);
    });
    act(() => {
      vi.advanceTimersByTime(2200);
    });
    expect(selectedStageButton()).toMatch(/Shape/);
  });
});
