import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import App from "@/App";
import { ViewportSection } from "@/components/ViewportSection";
import { DOCS_URL, GITHUB_URL } from "@/data/site";
import { resetReleaseStore } from "@/lib/release";
import {
  ALL_RELEASE_ASSETS,
  AutoIntersectionObserver,
  canonicalRelease,
  installMatchMedia,
  ManualIntersectionObserver,
  mockFetchJson,
  V010_ASSETS,
} from "./helpers";

describe("Workspace cinematic v7 landing App", () => {
  beforeEach(() => {
    resetReleaseStore();
    installMatchMedia(false);
    ManualIntersectionObserver.reset();
    vi.stubGlobal("IntersectionObserver", AutoIntersectionObserver);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    resetReleaseStore();
    installMatchMedia(false);
    ManualIntersectionObserver.reset();
    window.location.hash = "";
  });

  it("renders the approved hero, navbar, workflow, download, FAQ, and footer", async () => {
    mockFetchJson(canonicalRelease(V010_ASSETS, "v0.1.0"));
    render(<App />);

    expect(
      screen.getByRole("heading", {
        level: 1,
        name: "Build software in one workspace.",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Use AI agents, visual editors and source code in a local development environment.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("Windows, Linux, macOS")).toBeInTheDocument();

    const nav = screen.getByRole("navigation", { name: "Main navigation" });
    expect(
      within(nav)
        .getAllByRole("link")
        .map((link) => link.textContent),
    ).toEqual(["Workspace", "Features", "Download", "Docs"]);
    expect(within(nav).getByRole("link", { name: "Docs" })).toHaveAttribute(
      "href",
      DOCS_URL,
    );
    expect(within(nav).getByRole("link", { name: "Docs" })).toHaveAttribute(
      "rel",
      "noopener noreferrer",
    );
    expect(
      screen.getByRole("link", { name: "GitHub" }),
    ).toHaveAttribute("href", GITHUB_URL);
    expect(
      screen.getByRole("link", { name: "Get Workspace" }),
    ).toHaveAttribute("href", "#download");
    expect(
      screen.getByRole("link", { name: "View on GitHub" }),
    ).toHaveAttribute("href", GITHUB_URL);

    await waitFor(() => {
      expect(
        screen.getByRole("link", { name: "Download v0.1.0" }),
      ).toHaveAttribute("href", "#download");
    });

    expect(
      await screen.findByRole(
        "heading",
        { level: 2, name: "How it works" },
        { timeout: 3000 },
      ),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole(
        "heading",
        { level: 2, name: "Download Workspace" },
        { timeout: 3000 },
      ),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole(
        "heading",
        { level: 2, name: "Questions & specs." },
        { timeout: 3000 },
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("Open source under AGPL-3.0")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "GitHub ↗" }),
    ).toHaveAttribute("href", GITHUB_URL);

    for (const id of ["top", "features", "download", "faq"]) {
      expect(document.querySelectorAll(`#${id}`)).toHaveLength(1);
    }
  });

  it("restores accessible FAQ/Technical tabs with keyboard support and accordions", async () => {
    mockFetchJson(canonicalRelease(V010_ASSETS, "v0.1.0"));
    render(<App />);
    await screen.findByRole(
      "heading",
      { level: 2, name: "Questions & specs." },
      { timeout: 3000 },
    );

    const faqTab = screen.getByRole("tab", { name: "FAQ" });
    const technicalTab = screen.getByRole("tab", { name: "Technical" });
    expect(faqTab).toHaveAttribute("aria-selected", "true");
    expect(technicalTab).toHaveAttribute("aria-selected", "false");

    const faqPanel = screen.getByRole("tabpanel");
    expect(
      within(faqPanel).getByText("What is Masih Awam Workspace?"),
    ).toBeInTheDocument();
    expect(
      within(faqPanel)
        .getAllByText(/The current release opens Workspace in your browser\./)
        .length,
    ).toBeGreaterThan(0);
    expect(
      within(faqPanel).getByText(/Windows AMD64 supports native OS-isolated workloads after a one-time/),
    ).toBeInTheDocument();
    expect(
      within(faqPanel).getByText(/ARM64 downloads are not available yet\./),
    ).toBeInTheDocument();
    expect(faqPanel.querySelector("details")).toBeInTheDocument();

    fireEvent.click(technicalTab);
    expect(technicalTab).toHaveAttribute("aria-selected", "true");
    expect(faqTab).toHaveAttribute("aria-selected", "false");
    expect(
      screen.getByText("What stacks and databases are supported right now?"),
    ).toBeInTheDocument();
    expect(screen.getByText(/OpenAPI 3\.1/)).toBeInTheDocument();

    fireEvent.keyDown(technicalTab, { key: "ArrowLeft" });
    expect(faqTab).toHaveAttribute("aria-selected", "true");
    expect(document.activeElement).toBe(faqTab);

    fireEvent.keyDown(faqTab, { key: "End" });
    expect(technicalTab).toHaveAttribute("aria-selected", "true");
    expect(document.activeElement).toBe(technicalTab);
  });

  it("updates platform availability copy when all desktop packages are released", async () => {
    mockFetchJson(canonicalRelease(ALL_RELEASE_ASSETS, "v0.2.0"));
    render(<App />);
    await screen.findByRole(
      "heading",
      { level: 2, name: "Questions & specs." },
      { timeout: 3000 },
    );
    expect(
      await screen.findByText(
        /Native desktop packages are available for all three platforms\./,
      ),
    ).toBeInTheDocument();
  });

  it("defers lazy sections behind skeletons until observed in view", () => {
    vi.stubGlobal("IntersectionObserver", ManualIntersectionObserver);
    render(
      <ViewportSection
        anchorId="download"
        renderFallback={(id) => (
          <div id={id} data-testid="section-skeleton">
            Loading download
          </div>
        )}
      >
        <div id="download" data-testid="lazy-content">
          Loaded download
        </div>
      </ViewportSection>,
    );

    expect(screen.getByTestId("section-skeleton")).toBeInTheDocument();
    expect(screen.queryByTestId("lazy-content")).toBeNull();
    expect(document.querySelectorAll("#download")).toHaveLength(1);

    act(() => {
      ManualIntersectionObserver.triggerAll(true);
    });
    expect(screen.getByTestId("lazy-content")).toBeInTheDocument();
    expect(screen.queryByTestId("section-skeleton")).toBeNull();
    expect(document.querySelectorAll("#download")).toHaveLength(1);
  });

  it("mounts a lazy section immediately when its hash anchor is active", () => {
    vi.stubGlobal("IntersectionObserver", ManualIntersectionObserver);
    window.location.hash = "#download";
    render(
      <ViewportSection
        anchorId="download"
        renderFallback={(id) => <div id={id}>Loading</div>}
      >
        <section id="download">Loaded via hash</section>
      </ViewportSection>,
    );
    expect(screen.getByText("Loaded via hash")).toBeInTheDocument();
    expect(document.querySelectorAll("#download")).toHaveLength(1);
  });
});
