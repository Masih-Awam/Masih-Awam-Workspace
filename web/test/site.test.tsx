import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { BrandMark } from "@/components/BrandMark";
import { Button } from "@/components/ui/button";
import {
  FAQS,
  FEATURES,
  FLOW_STEPS,
  GITHUB_URL,
  INSTALL_ANCHOR,
  INSTALL_COMMAND,
  INSTALL_READY,
  NAV_LINKS,
} from "@/data/site";
import { cn } from "@/lib/utils";

describe("web utilities, data, BrandMark, and Button", () => {
  it("merges Tailwind classes with cn", () => {
    expect(cn("px-2 text-sm", "px-4 font-bold")).toBe("text-sm px-4 font-bold");
  });

  it("exports valid landing site metadata", () => {
    expect(GITHUB_URL).toMatch(/^https:\/\/github\.com\//);
    expect(typeof INSTALL_READY).toBe("boolean");
    expect(INSTALL_COMMAND).toContain("curl ");
    expect(INSTALL_ANCHOR).toBe("#install");
    expect(NAV_LINKS.length).toBeGreaterThanOrEqual(3);
    expect(FLOW_STEPS).toHaveLength(4);
    expect(FEATURES).toHaveLength(4);
    expect(FAQS.length).toBeGreaterThanOrEqual(4);
  });

  it("renders BrandMark with default and custom className", () => {
    const { container, rerender } = render(<BrandMark />);
    const svg = container.querySelector("svg");
    expect(svg).toHaveClass("h-8 w-8");
    expect(svg).toHaveAttribute("aria-hidden", "true");

    rerender(<BrandMark className="size-10 text-accent" />);
    expect(container.querySelector("svg")).toHaveClass("size-10 text-accent");
  });

  it("renders Button variants, sizes, and asChild slot", () => {
    const { rerender } = render(<Button>Primary</Button>);
    expect(screen.getByRole("button", { name: "Primary" })).toBeInTheDocument();

    rerender(
      <Button variant="outline" size="sm">
        Secondary
      </Button>,
    );
    expect(screen.getByRole("button", { name: "Secondary" })).toHaveClass("h-8");

    rerender(
      <Button asChild size="default" variant="default">
        <a href="#install">Slot Link</a>
      </Button>,
    );
    const link = screen.getByRole("link", { name: "Slot Link" });
    expect(link).toHaveAttribute("href", "#install");
  });
});
