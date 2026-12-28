import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import brandMarkSpec from "../../brand/brand-mark.json";
import canonicalFavicon from "../../brand/favicon.svg?raw";
import webFavicon from "../public/favicon.svg?raw";
import { BrandMark } from "@/components/BrandMark";
import { Button } from "@/components/ui/button";
import {
  DOCS_URL,
  FAQS,
  GITHUB_URL,
  HERO_ZOOM_LEVELS,
  INSTALL_ANCHOR,
  GITHUB_RELEASES_URL,
  DOWNLOAD_PLATFORMS,
  NAV_LINKS,
  TECHNICAL_DETAILS,
  WALKTHROUGH_STEPS,
} from "@/data/site";
import { cn } from "@/lib/utils";

describe("web utilities, data, BrandMark, SparkMark, and Button", () => {
  it("merges Tailwind classes with cn", () => {
    expect(cn("px-2 text-sm", "px-4 font-bold")).toBe("text-sm px-4 font-bold");
  });

  it("exports valid landing site metadata", () => {
    expect(GITHUB_URL).toMatch(/^https:\/\/github\.com\//);
    expect(DOCS_URL).toMatch(/^https:\/\/github\.com\//);
    expect(GITHUB_RELEASES_URL).toMatch(/\/releases$/);
    expect(INSTALL_ANCHOR).toBe("#install");
    expect(DOWNLOAD_PLATFORMS.map((p) => p.id)).toEqual(["windows", "linux", "macos"]);
    for (const platform of DOWNLOAD_PLATFORMS) {
      expect(platform.cliAsset).toContain("amd64");
      expect(platform.desktopAsset).toContain("amd64");
    }
    expect(NAV_LINKS.length).toBeGreaterThanOrEqual(3);
    expect(HERO_ZOOM_LEVELS).toHaveLength(4);
    expect(WALKTHROUGH_STEPS).toHaveLength(4);
    expect(TECHNICAL_DETAILS).toHaveLength(4);
    expect(FAQS.length).toBeGreaterThanOrEqual(4);
  });

  it("renders BrandMark with canonical rounded-square 0...n svg and favicon parity", () => {
    const { container, rerender } = render(<BrandMark />);
    const svg = container.querySelector("svg");
    expect(svg).toHaveClass("h-8 w-8");
    expect(svg).toHaveAttribute("aria-hidden", "true");

    expect(svg).toHaveAttribute("viewBox", brandMarkSpec.viewBox);
    const rect = svg?.querySelector("rect");
    expect(rect).toHaveAttribute("rx", brandMarkSpec.rect.rx);
    expect(rect).toHaveAttribute("stroke-width", brandMarkSpec.rect.strokeWidth);
    const text = svg?.querySelector("text");
    expect(text?.textContent).toBe(brandMarkSpec.text.label);

    rerender(<BrandMark className="size-10 text-mint" />);
    expect(container.querySelector("svg")).toHaveClass("size-10 text-mint");

    expect(webFavicon).toBe(canonicalFavicon);
  });

  it("renders Button variants, sizes, and asChild slot", () => {
    const { rerender } = render(<Button>Primary</Button>);
    expect(screen.getByRole("button", { name: "Primary" })).toBeInTheDocument();

    rerender(
      <Button variant="outline" size="sm">
        Secondary
      </Button>,
    );
    expect(screen.getByRole("button", { name: "Secondary" })).toHaveClass("h-9");

    rerender(
      <Button variant="ghost" size="icon" aria-label="Ghost icon">
        G
      </Button>,
    );
    expect(screen.getByRole("button", { name: "Ghost icon" })).toHaveClass("size-10");

    rerender(
      <Button asChild size="default" variant="default">
        <a href="#install">Slot Link</a>
      </Button>,
    );
    const link = screen.getByRole("link", { name: "Slot Link" });
    expect(link).toHaveAttribute("href", "#install");
  });
});
