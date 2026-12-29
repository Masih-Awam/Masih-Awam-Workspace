import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import brandMarkSpec from "../../brand/brand-mark.json";
import canonicalFavicon from "../../brand/favicon.svg?raw";
import webFavicon from "../public/favicon.svg?raw";
import { BrandMark } from "@/components/BrandMark";
import { Icon, type IconName } from "@/components/icons";
import { Logo } from "@/components/Logo";
import { Button } from "@/components/ui/button";
import {
  ALL_KNOWN_ASSETS,
  CHECKSUMS_ASSET,
  DOCS_URL,
  DOWNLOAD_PLATFORMS,
  FAQS,
  GITHUB_RELEASES_URL,
  GITHUB_URL,
  INSTALL_GUIDE_URL,
  NAV_LINKS,
  TECHNICAL_DETAILS,
  WORKFLOW_STAGES,
} from "@/data/site";
import { CAROUSEL_FEATURES } from "@/data/features";
import { cn } from "@/lib/utils";

describe("landing data, brand mark, icons, logo, and button primitives", () => {
  it("merges Tailwind classes with cn", () => {
    expect(cn("px-2 text-sm", "px-4 font-bold")).toBe("text-sm px-4 font-bold");
  });

  it("exports canonical v7 site metadata and platform contracts", () => {
    expect(GITHUB_URL).toBe(
      "https://github.com/Masih-Awam/Masih-Awam-Workspace",
    );
    expect(DOCS_URL).toBe(`${GITHUB_URL}#readme`);
    expect(INSTALL_GUIDE_URL).toBe(
      `${GITHUB_URL}/blob/main/docs/cli-and-env.md`,
    );
    expect(GITHUB_RELEASES_URL).toBe(`${GITHUB_URL}/releases`);
    expect(NAV_LINKS.map((link) => link.label)).toEqual([
      "Workspace",
      "Features",
      "Download",
      "Docs",
    ]);
    expect(NAV_LINKS.map((link) => link.href)).toEqual([
      "#top",
      "#features",
      "#download",
      DOCS_URL,
    ]);
    expect(DOWNLOAD_PLATFORMS.map((platform) => platform.id)).toEqual([
      "windows",
      "linux",
      "macos",
    ]);
    expect(DOWNLOAD_PLATFORMS.map((platform) => platform.fullLabel)).toEqual([
      "Windows x64",
      "Linux x64",
      "Intel macOS",
    ]);
    expect(DOWNLOAD_PLATFORMS.map((platform) => platform.cliAsset)).toEqual([
      "mawam_windows_amd64.exe",
      "mawam_linux_amd64",
      "mawam_darwin_amd64",
    ]);
    expect(DOWNLOAD_PLATFORMS.map((platform) => platform.desktopAsset)).toEqual(
      [
        "mawam_windows_amd64_setup.exe",
        "mawam_linux_amd64.AppImage",
        "mawam_darwin_amd64.dmg",
      ],
    );
    expect(CHECKSUMS_ASSET).toBe("checksums.txt");
    expect(ALL_KNOWN_ASSETS).toContain("mawam_linux_amd64.AppImage");
    expect(CAROUSEL_FEATURES.map((feature) => feature.label)).toEqual([
      "AI & Agents",
      "Code",
      "Visual Studio",
      "Git",
      "Data",
      "Media",
    ]);
    expect(WORKFLOW_STAGES.map((stage) => stage.title)).toEqual([
      "Describe",
      "Shape",
      "Build",
    ]);
  });

  it("keeps FAQ and technical answers free of Docker and vague guarantees", () => {
    expect(FAQS).toHaveLength(5);
    expect(TECHNICAL_DETAILS).toHaveLength(4);
    const allCopy = [...FAQS, ...TECHNICAL_DETAILS]
      .map((item) => `${item.q} ${item.a ?? ""}${item.aAfter ?? ""}`)
      .join(" ");
    expect(allCopy).not.toMatch(/docker/i);
    expect(allCopy).not.toMatch(/—/);
    expect(allCopy).toContain("ARM64 downloads are not available yet.");
    expect(allCopy).toContain("OpenAPI 3.1");
  });

  it("renders the canonical approved favicon geometry with light/dark asset parity", () => {
    const { container, rerender } = render(<BrandMark />);
    const svg = container.querySelector("svg");
    expect(svg).toHaveClass("h-8 w-8");
    expect(svg).toHaveAttribute("aria-hidden", "true");
    expect(svg).toHaveAttribute("focusable", "false");
    expect(svg).toHaveAttribute("viewBox", brandMarkSpec.viewBox);
    expect(svg?.querySelector("text")).toBeNull();
    const tile = svg?.querySelector("rect");
    expect(tile).toHaveAttribute("rx", brandMarkSpec.tile.rx);
    expect(tile).toHaveAttribute("fill", "var(--brand-mark-background)");
    const glyph = svg?.querySelector("rect:nth-of-type(2)");
    expect(glyph).toHaveAttribute("stroke", "var(--brand-mark-foreground)");
    expect(svg?.querySelector("path")?.getAttribute("d")).toContain("M23.2 12.6V22");

    rerender(<BrandMark className="size-10 text-mint" />);
    expect(container.querySelector("svg")).toHaveClass("size-10 text-mint");
    expect(webFavicon).toBe(canonicalFavicon);
    expect(brandMarkSpec.source.url).toBe("https://workspace.masihawam.com/favicon.svg");
    expect(brandMarkSpec.themes.light.background).toBe("#FFFFFF");
    expect(brandMarkSpec.themes.dark.background).toBe("#0B0C0E");
  });

  it("renders nav and footer Logo variants with one-line and stacked wordmarks", () => {
    const { container, rerender } = render(<Logo />);
    const link = screen.getByRole("link", {
      name: "Masih Awam Workspace home",
    });
    expect(link).toHaveAttribute("href", "#top");
    expect(link).toHaveTextContent("Masih Awam Workspace");
    expect(container.querySelector(".nav-wordmark")).toBeInTheDocument();

    rerender(<Logo variant="footer" />);
    expect(container.querySelector(".footer-brand")).toBeInTheDocument();
    expect(container.querySelector("small")).toHaveTextContent("Workspace");
  });

  it("renders all custom SVG icons without raw text glyphs", () => {
    const names: IconName[] = [
      "download",
      "github",
      "windows",
      "linux",
      "apple",
      "agents",
      "code",
      "visual",
      "git",
      "data",
      "media",
    ];
    for (const name of names) {
      const { container, unmount } = render(<Icon name={name} />);
      const svg = container.querySelector("svg");
      expect(svg).toHaveAttribute("aria-hidden", "true");
      expect(svg).toHaveAttribute("viewBox", "0 0 24 24");
      unmount();
    }
  });

  it("renders Button variants, sizes, disabled state, and asChild slot", () => {
    const { rerender } = render(<Button>Primary</Button>);
    const primary = screen.getByRole("button", { name: "Primary" });
    expect(primary).toHaveClass("btn", "primary");

    rerender(
      <Button variant="outline" size="sm">
        Secondary
      </Button>,
    );
    const secondary = screen.getByRole("button", { name: "Secondary" });
    expect(secondary).toHaveClass("btn", "outline", "btn-sm");

    rerender(
      <Button variant="ghost" size="icon" aria-label="Ghost icon">
        G
      </Button>,
    );
    expect(screen.getByRole("button", { name: "Ghost icon" })).toHaveClass(
      "btn",
      "ghost",
      "btn-icon",
    );

    rerender(
      <Button asChild>
        <a href="#download">Slot Link</a>
      </Button>,
    );
    const link = screen.getByRole("link", { name: "Slot Link" });
    expect(link).toHaveAttribute("href", "#download");
    expect(link).toHaveClass("btn", "primary");

    rerender(<Button disabled>Disabled</Button>);
    expect(screen.getByRole("button", { name: "Disabled" })).toBeDisabled();
  });
});
