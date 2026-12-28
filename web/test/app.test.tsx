import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "@/App";
import { HeroSection } from "@/components/HeroSection";

describe("Landing App, HeroSection, BentoSection, DeepDiveSection, and entrypoint", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllEnvs();
    vi.doUnmock("agentation");
  });

  it("renders Agentation toolbar only in development mode", async () => {
    vi.resetModules();
    vi.stubEnv("MODE", "development");
    vi.doMock("agentation", () => ({
      Agentation: () => <div data-testid="agentation-toolbar" />,
    }));

    const { default: DevApp } = await import("@/App");
    render(<DevApp />);
    expect(await screen.findByTestId("agentation-toolbar")).toBeInTheDocument();
  });

  it("renders Better Stack-inspired sections, diagrams, generated images, and DeepDiveSection tabs", async () => {
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        private cb: IntersectionObserverCallback;
        constructor(cb: IntersectionObserverCallback) {
          this.cb = cb;
        }
        observe() {
          this.cb([{ isIntersecting: true } as IntersectionObserverEntry], this as unknown as IntersectionObserver);
        }
        disconnect() {}
        unobserve() {}
        takeRecords() {
          return [];
        }
        root = null;
        rootMargin = "";
        thresholds = [];
      },
    );
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline in test")));
    render(<App />);

    expect(
      screen.getByRole("heading", {
        level: 1,
        name: "Turn ideas into real software.",
      }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("heading", { level: 2, name: "One connected workspace." }, { timeout: 5000 }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("heading", { level: 2, name: "Watch one app take shape." }, { timeout: 5000 }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("heading", { level: 2, name: "Questions & specs." }, { timeout: 5000 }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("heading", { level: 2, name: "Build in one workspace." }, { timeout: 5000 }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Desktop app and standalone CLI for AMD64 \(x64\)/i),
    ).toBeInTheDocument();
    expect(
      await screen.findByText(/Could not verify the current release asset list/i),
    ).toBeInTheDocument();
    expect(await screen.findByText(/All rights reserved\./, {}, { timeout: 5000 })).toBeInTheDocument();

    // Verify Hero interactive Earth zoom trigger mounts only LCP layer 0 initially, then mounts deeper layers on click
    const trigger = screen.getByRole("button", { name: "Zoom into archipelago island" });
    expect(trigger).toBeInTheDocument();
    expect(
      screen.getByAltText(/Planet Earth curved horizon from orbit at night/),
    ).toBeInTheDocument();
    expect(
      screen.queryByAltText(/High-altitude nocturnal satellite view/),
    ).toBeNull();
    fireEvent.click(trigger);
    expect(
      screen.getByAltText(/High-altitude nocturnal satellite view/),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /Zoom/i }));
    expect(
      screen.getByAltText(/Night aerial view of a coastal city/),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /Zoom/i }));
    expect(
      screen.getByAltText(/Close-up nocturnal top-down view/),
    ).toBeInTheDocument();

    // Verify Bento generated images are mounted with descriptive alt text
    expect(
      screen.getByAltText(/Macro view of a matte black architectural cutting mat/),
    ).toBeInTheDocument();
    expect(
      screen.getByAltText(/Close-up of a matte black aluminum laptop edge/),
    ).toBeInTheDocument();

    // Verify Bento SVG diagrams
    expect(
      screen.getByRole("img", { name: /Visual rule diagram/ }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("img", { name: /Safe data pipeline diagram/ }),
    ).toBeInTheDocument();

    // DeepDiveSection FAQ <-> Technical tabs
    const techTab = screen.getByRole("tab", { name: "Technical" });
    fireEvent.click(techTab);
    expect(techTab).toHaveAttribute("aria-selected", "true");
    expect(
      screen.getByText("What stacks and databases are supported right now?"),
    ).toBeInTheDocument();

    const faqTab = screen.getByRole("tab", { name: "FAQ" });
    fireEvent.click(faqTab);
    expect(faqTab).toHaveAttribute("aria-selected", "true");
    expect(screen.getByText("What is Masih Awam Workspace?")).toBeInTheDocument();
  });

  it("mounts App into #root in main.tsx", async () => {
    const rootEl = document.createElement("div");
    rootEl.id = "root";
    document.body.appendChild(rootEl);

    const renderMock = vi.fn();
    const createRootMock = vi.fn(() => ({ render: renderMock }));

    vi.resetModules();
    vi.doMock("react-dom/client", () => ({
      createRoot: createRootMock,
    }));

    await import("@/main");

    expect(createRootMock).toHaveBeenCalledWith(rootEl);
    expect(renderMock).toHaveBeenCalledTimes(1);

    vi.doUnmock("react-dom/client");
    rootEl.remove();
  });

  it("updates and resets HeroSection eclipse glint coordinates on pointer move/leave", () => {
    const { container } = render(<HeroSection />);

    const heroSection = container.querySelector("section#top") as HTMLElement;
    vi.spyOn(heroSection, "getBoundingClientRect").mockReturnValue({
      x: 0,
      y: 0,
      left: 0,
      top: 0,
      width: 1000,
      height: 500,
      right: 1000,
      bottom: 500,
      toJSON: () => ({}),
    });

    fireEvent.pointerMove(heroSection, { clientX: 750, clientY: 250 });
    expect(heroSection.style.getPropertyValue("--gx")).toBe("0.750");
    expect(heroSection.style.getPropertyValue("--gy")).toBe("0.500");

    fireEvent.pointerLeave(heroSection);
    expect(heroSection.style.getPropertyValue("--gx")).toBe("0.66");
    expect(heroSection.style.getPropertyValue("--gy")).toBe("0.44");

    // Click Earth globe repeatedly: Earth -> Island -> City -> Street -> Earth
    const globeTrigger = screen.getByTestId("hero-globe-trigger");
    expect(globeTrigger).toHaveAttribute(
      "aria-label",
      "Zoom into archipelago island",
    );
    expect(globeTrigger).toHaveClass("cursor-pointer");

    fireEvent.click(globeTrigger);
    expect(globeTrigger).toHaveAttribute(
      "aria-label",
      "Zoom deeper into island city",
    );
    expect(globeTrigger).toHaveClass("cursor-pointer");

    fireEvent.click(globeTrigger);
    expect(globeTrigger).toHaveAttribute(
      "aria-label",
      "Zoom into street plaza level",
    );
    expect(globeTrigger).toHaveClass("cursor-pointer");

    fireEvent.click(globeTrigger);
    expect(globeTrigger).toHaveAttribute("aria-label", "Zoom back out to Earth");
    expect(globeTrigger).toHaveClass("cursor-pointer");

    fireEvent.click(globeTrigger);
    expect(globeTrigger).toHaveAttribute(
      "aria-label",
      "Zoom into archipelago island",
    );
    expect(globeTrigger).toHaveClass("cursor-pointer");
  });

  it("defers mounting below-fold ViewportSection children until IntersectionObserver fires", async () => {
    const callbacks: IntersectionObserverCallback[] = [];
    const disconnectMock = vi.fn();
    class FakeObserver {
      constructor(cb: IntersectionObserverCallback) {
        callbacks.push(cb);
      }
      observe() {}
      disconnect() {
        disconnectMock();
      }
      unobserve() {}
      takeRecords() {
        return [];
      }
      root = null;
      rootMargin = "";
      thresholds = [];
    }
    vi.stubGlobal("IntersectionObserver", FakeObserver);

    const { ViewportSection } = await import("@/components/ViewportSection");
    render(
      <ViewportSection minHeightClass="min-h-[400px]">
        <div data-testid="deferred-child">Loaded on scroll</div>
      </ViewportSection>,
    );

    expect(screen.queryByTestId("deferred-child")).toBeNull();
    callbacks[0]?.([{ isIntersecting: false } as IntersectionObserverEntry], {} as IntersectionObserver);
    expect(screen.queryByTestId("deferred-child")).toBeNull();

    callbacks[0]?.([{ isIntersecting: true } as IntersectionObserverEntry], {} as IntersectionObserver);
    expect(await screen.findByTestId("deferred-child")).toBeInTheDocument();
    expect(disconnectMock).toHaveBeenCalled();

    vi.unstubAllGlobals();
  });

  it("preserves #install and #walkthrough anchor targets before scroll and mounts without duplicate IDs on hash navigation", async () => {
    window.location.hash = "";
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        observe() {}
        disconnect() {}
        unobserve() {}
        takeRecords() {
          return [];
        }
        root = null;
        rootMargin = "";
        thresholds = [];
      },
    );

    render(<App />);

    // Both "Get started" (#install) and "See it work" (#walkthrough) exist in DOM before any scroll.
    expect(document.querySelectorAll("#install")).toHaveLength(1);
    expect(document.querySelectorAll("#walkthrough")).toHaveLength(1);

    window.location.hash = "#install";
    fireEvent(window, new HashChangeEvent("hashchange"));
    expect(await screen.findByRole("heading", { level: 2, name: "Build in one workspace." })).toBeInTheDocument();
    expect(document.querySelectorAll("#install")).toHaveLength(1);

    window.location.hash = "#walkthrough";
    fireEvent(window, new HashChangeEvent("hashchange"));
    expect(await screen.findByRole("heading", { level: 2, name: "Watch one app take shape." })).toBeInTheDocument();
    expect(document.querySelectorAll("#walkthrough")).toHaveLength(1);

    window.location.hash = "";
    vi.unstubAllGlobals();
  });
});
