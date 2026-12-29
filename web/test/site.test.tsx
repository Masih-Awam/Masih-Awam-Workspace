import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import brandMarkSpec from "../../brand/brand-mark.json";
import canonicalFavicon from "../../brand/favicon.svg?raw";
import brandFaviconLight from "../../brand/favicon-light.svg?raw";
import brandFaviconDark from "../../brand/favicon-dark.svg?raw";
import webFavicon from "../public/favicon.svg?raw";
import webFaviconDark from "../public/favicon-dark.svg?raw";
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
      "mawam-cli-windows-amd64.exe",
      "mawam-cli-linux-amd64",
      "mawam-cli-macos-amd64",
    ]);
    expect(DOWNLOAD_PLATFORMS.map((platform) => platform.desktopAsset)).toEqual(
      [
        "mawam-desktop-windows-amd64-setup.exe",
        "mawam-desktop-linux-amd64.AppImage",
        "mawam-desktop-macos-amd64.dmg",
      ],
    );
    expect(CHECKSUMS_ASSET).toBe("checksums.txt");
    expect(ALL_KNOWN_ASSETS).toContain("mawam-desktop-linux-amd64.AppImage");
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

  it("renders the Nexus UI mark and preserves Nexus favicon light/dark parity", () => {
    const { container, rerender } = render(<BrandMark />);
    const svg = container.querySelector("svg");
    expect(svg).toHaveClass("h-8 w-8");
    expect(svg).toHaveAttribute("aria-hidden", "true");
    expect(svg).toHaveAttribute("focusable", "false");
    expect(svg).toHaveAttribute("viewBox", brandMarkSpec.viewBox);
    expect(svg?.querySelector("path")).toBeNull();
    expect(svg?.querySelector("circle")).toBeNull();
    const tile = svg?.querySelector("rect");
    expect(tile).toHaveAttribute("x", "1");
    expect(tile).toHaveAttribute("y", "1");
    expect(tile).toHaveAttribute("width", "30");
    expect(tile).toHaveAttribute("height", "30");
    expect(tile).toHaveAttribute("rx", "8");
    expect(tile).toHaveAttribute("fill", "var(--brand-accent)");
    expect(tile).toHaveAttribute("fill-opacity", "0.06");
    expect(tile).toHaveAttribute("stroke", "var(--brand-accent)");
    expect(tile).toHaveAttribute("stroke-opacity", "0.45");
    expect(tile).toHaveAttribute("stroke-width", "1.5");
    const text = svg?.querySelector("text");
    expect(text?.textContent).toBe("0...n");
    expect(text).toHaveAttribute("x", "16");
    expect(text).toHaveAttribute("y", "16.5");
    expect(text).toHaveAttribute("text-anchor", "middle");
    expect(text).toHaveAttribute("dominant-baseline", "central");
    expect(text).toHaveAttribute("font-size", "8.8");
    expect(text).toHaveAttribute("font-weight", "700");
    expect(text).toHaveAttribute("letter-spacing", "-0.03em");
    expect(text?.getAttribute("style")).toContain("--font-brand");

    rerender(<BrandMark className="size-10 text-mint" />);
    expect(container.querySelector("svg")).toHaveClass("size-10 text-mint");
    expect(canonicalFavicon).toContain('viewBox="0 0 32 32"');
    expect(canonicalFavicon).toContain("@media (prefers-color-scheme:light)");
    expect(canonicalFavicon).toContain("0...n");
    expect(canonicalFavicon).toContain('y="16.6"');
    expect(brandFaviconLight).toContain("fill:#ffffff");
    expect(brandFaviconLight).toContain("stroke:#1c1d21;stroke-opacity:0.28");
    expect(brandFaviconDark).toContain("fill:#0b0c0e");
    expect(brandFaviconDark).toContain("stroke:#e5e5e6;stroke-opacity:0.38");
    expect(webFavicon).toBe(brandFaviconLight);
    expect(webFaviconDark).toBe(brandFaviconDark);
    expect(brandMarkSpec.source.repository).toBe("https://github.com/Masih-Awam/Masih-Awam-Nexus");
    expect(brandMarkSpec.source.commit).toBe("fa9fa0c25d735049eab240f8a9480987ec2f3849");
    expect(brandMarkSpec.faviconVersion).toBe("5");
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
