import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { HeroCarousel } from "@/components/HeroCarousel";
import { installMatchMedia } from "./helpers";

function activeTabName(): string | null {
  const group = screen.getByRole("group", { name: "Select feature" });
  const active = within(group)
    .getAllByRole("button")
    .find((button) => button.getAttribute("aria-pressed") === "true");
  return active?.textContent ?? null;
}

function panelElements(): HTMLElement[] {
  return Array.from(document.querySelectorAll<HTMLElement>(".panel"));
}

function activePanelLabel(): string | null {
  const active = panelElements().find((panel) =>
    panel.classList.contains("active"),
  );
  return active?.getAttribute("aria-label") ?? null;
}

function panelByLabel(label: string): HTMLElement {
  const panel = panelElements().find(
    (candidate) => candidate.getAttribute("aria-label") === label,
  );
  if (!panel) throw new Error(`Missing panel ${label}`);
  return panel;
}

describe("HeroCarousel v7 layered feature carousel", () => {
  beforeEach(() => {
    installMatchMedia(false);
  });

  afterEach(() => {
    vi.useRealTimers();
    installMatchMedia(false);
  });

  it("renders six feature tabs, panels, dots, and starts centered on Visual Studio", () => {
    render(<HeroCarousel inView />);

    const tabs = screen.getByRole("group", { name: "Select feature" });
    expect(
      within(tabs)
        .getAllByRole("button")
        .map((button) => button.textContent),
    ).toEqual(["AI & Agents", "Code", "Visual Studio", "Git", "Data", "Media"]);
    expect(activeTabName()).toBe("Visual Studio");
    expect(activePanelLabel()).toBe("Design visually");

    const activePanel = screen.getByRole("button", {
      name: "Design visually",
    });
    expect(activePanel).toHaveClass("active");
    expect(activePanel).toHaveAttribute("aria-pressed", "true");
    expect(activePanel.style.getPropertyValue("--x")).toBe("0%");
    expect(activePanel.style.getPropertyValue("--opacity")).toBe("1");

    expect(
      screen.getByText("Build an invoice approval portal."),
    ).toBeInTheDocument();
    expect(screen.getByText("Invoices (4 rows)")).toBeInTheDocument();
    expect(
      screen.getByAltText("Emerald hills in sample project"),
    ).toBeInTheDocument();
    expect(
      screen.getByAltText("Illustrative video preview"),
    ).toBeInTheDocument();

    const mediaPanel = panelByLabel("Media preview");
    expect(mediaPanel).toHaveAttribute("aria-hidden", "true");
    expect(mediaPanel).toHaveAttribute("tabindex", "-1");
    expect(mediaPanel.style.getPropertyValue("--opacity")).toBe("0");
    expect(
      within(screen.getByRole("group", { name: "Carousel pages" }))
        .getAllByRole("button")
        .map((button) => button.getAttribute("aria-label")),
    ).toEqual(["AI & Agents", "Code", "Visual Studio", "Git", "Data", "Media"]);
  });

  it("fades side panels progressively toward the edges to focus the active card", () => {
    render(<HeroCarousel inView={false} />);
    const active = parseFloat(panelByLabel("Design visually").style.getPropertyValue("--opacity"));
    const adjacentLeft = parseFloat(panelByLabel("Develop in code").style.getPropertyValue("--opacity"));
    const adjacentRight = parseFloat(panelByLabel("Model data & logic").style.getPropertyValue("--opacity"));
    const outerLeft = parseFloat(panelByLabel("Plan with AI").style.getPropertyValue("--opacity"));
    const outerRight = parseFloat(panelByLabel("Media preview").style.getPropertyValue("--opacity"));
    expect(active).toBe(1);
    expect(adjacentLeft).toBeLessThan(0.7);
    expect(adjacentRight).toBeLessThan(0.7);
    expect(outerLeft).toBeLessThan(adjacentLeft);
    expect(outerRight).toBeLessThan(adjacentRight);
    expect(outerLeft).toBeLessThan(0.35);
    expect(outerRight).toBeLessThan(0.35);
    expect(parseFloat(panelByLabel("Develop in code").style.getPropertyValue("--dim"))).toBeLessThan(1);
    expect(parseFloat(panelByLabel("Model data & logic").style.getPropertyValue("--dim"))).toBeLessThan(1);
  });

  it("autoplays after 1.8s on load and then every 5.2s", () => {
    vi.useFakeTimers();
    render(<HeroCarousel inView />);

    expect(activePanelLabel()).toBe("Design visually");
    act(() => {
      vi.advanceTimersByTime(1799);
    });
    expect(activePanelLabel()).toBe("Design visually");

    act(() => {
      vi.advanceTimersByTime(1);
    });
    expect(activePanelLabel()).toBe("Git history");
    expect(activeTabName()).toBe("Git");

    act(() => {
      vi.advanceTimersByTime(850);
    });
    act(() => {
      vi.advanceTimersByTime(5199);
    });
    expect(activePanelLabel()).toBe("Git history");
    act(() => {
      vi.advanceTimersByTime(1);
    });
    expect(activePanelLabel()).toBe("Model data & logic");
  });

  it("pauses automatic rotation with the pause control and resumes on play", () => {
    vi.useFakeTimers();
    render(<HeroCarousel inView />);

    const pauseButton = screen.getByRole("button", {
      name: "Pause automatic carousel",
    });
    fireEvent.click(pauseButton);
    expect(
      screen.getByRole("button", { name: "Play automatic carousel" }),
    ).toBeInTheDocument();
    act(() => {
      vi.advanceTimersByTime(10000);
    });
    expect(activePanelLabel()).toBe("Design visually");

    fireEvent.click(
      screen.getByRole("button", { name: "Play automatic carousel" }),
    );
    act(() => {
      vi.advanceTimersByTime(1800);
    });
    expect(activePanelLabel()).toBe("Git history");
  });

  it("supports manual tabs, panels, dots, and arrow-key navigation", () => {
    vi.useFakeTimers();
    render(<HeroCarousel inView />);

    const tabs = screen.getByRole("group", { name: "Select feature" });
    fireEvent.click(within(tabs).getByRole("button", { name: "Code" }));
    expect(activePanelLabel()).toBe("Develop in code");
    act(() => {
      vi.advanceTimersByTime(850);
    });

    const stage = screen.getByRole("group", {
      name: "Product feature previews",
    }).parentElement as HTMLElement;
    fireEvent.keyDown(stage, { key: "ArrowRight" });
    expect(activeTabName()).toBe("Visual Studio");
    act(() => {
      vi.advanceTimersByTime(850);
    });

    const pages = screen.getByRole("group", { name: "Carousel pages" });
    fireEvent.click(within(pages).getByRole("button", { name: "Data" }));
    act(() => {
      vi.advanceTimersByTime(1700);
    });
    expect(activeTabName()).toBe("Data");
    expect(activePanelLabel()).toBe("Model data & logic");

    fireEvent.click(screen.getByRole("button", { name: "Git history" }));
    expect(activeTabName()).toBe("Git");
    expect(activePanelLabel()).toBe("Git history");
  });

  it("disables autoplay under reduced motion while manual selection still works", () => {
    installMatchMedia(true);
    vi.useFakeTimers();
    render(<HeroCarousel inView />);

    act(() => {
      vi.advanceTimersByTime(12000);
    });
    expect(activePanelLabel()).toBe("Design visually");

    const tabs = screen.getByRole("group", { name: "Select feature" });
    fireEvent.click(within(tabs).getByRole("button", { name: "Git" }));
    expect(activeTabName()).toBe("Git");
    expect(activePanelLabel()).toBe("Git history");
  });

  it("waits until in view before starting autoplay", () => {
    vi.useFakeTimers();
    const { rerender } = render(<HeroCarousel inView={false} />);

    act(() => {
      vi.advanceTimersByTime(6000);
    });
    expect(activePanelLabel()).toBe("Design visually");

    rerender(<HeroCarousel inView />);
    act(() => {
      vi.advanceTimersByTime(1800);
    });
    expect(activePanelLabel()).toBe("Git history");
  });
});
