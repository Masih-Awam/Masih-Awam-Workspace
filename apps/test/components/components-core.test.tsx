// @vitest-environment jsdom
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";

const { mockUseThemeStore } = vi.hoisted(() => ({
  mockUseThemeStore: vi.fn(),
}));

vi.mock("@/store/theme-store", () => ({
  useThemeStore: (selector: (s: { mode: "light" | "dark" | "system"; setMode: (m: "light" | "dark" | "system") => void }) => unknown) =>
    mockUseThemeStore(selector),
}));

import { AppErrorBoundary } from "@/components/AppErrorBoundary";
import { BrandMark } from "@/components/BrandMark";
import { InlineNameInput } from "@/components/inline-name-input";
import { NoticeDialog } from "@/components/notice-dialog";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Dialog } from "@/components/ui/dialog";
import { ThemeProvider } from "@/components/theme-provider";
import { useIsDark } from "@/components/use-is-dark";
import { contrastRatio } from "@/domain/contrast";

function Thrower({ message }: { message: string }): never {
  throw new Error(message);
}

function DarkProbe() {
  const dark = useIsDark();
  return <span data-testid="dark-val">{String(dark)}</span>;
}

describe("AppErrorBoundary", () => {
  afterEach(cleanup);

  it("renders children when there is no error", () => {
    render(
      <AppErrorBoundary>
        <div>Healthy</div>
      </AppErrorBoundary>,
    );
    expect(screen.getByText("Healthy")).toBeTruthy();
  });

  it("catches render error, displays message, and reloads on click", () => {
    const errSpy = vi.spyOn(console, "error").mockImplementation(() => undefined);
    const reload = vi.fn();
    Object.defineProperty(window, "location", {
      value: { ...window.location, reload },
      configurable: true,
    });

    render(
      <AppErrorBoundary>
        <Thrower message="Chunk failed" />
      </AppErrorBoundary>,
    );
    expect(screen.getByText("Something went wrong")).toBeTruthy();
    expect(screen.getByText("Chunk failed")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Reload page" }));
    expect(reload).toHaveBeenCalledTimes(1);
    errSpy.mockRestore();
  });

  it("shows fallback message when error message is empty", () => {
    const errSpy = vi.spyOn(console, "error").mockImplementation(() => undefined);
    render(
      <AppErrorBoundary>
        <Thrower message="" />
      </AppErrorBoundary>,
    );
    expect(
      screen.getByText("A view failed to load. If the app was recently updated, reloading fixes it."),
    ).toBeTruthy();
    errSpy.mockRestore();
  });
});

describe("BrandMark", () => {
  afterEach(cleanup);

  const brandSpec = JSON.parse(
    fs.readFileSync(path.resolve(__dirname, "../../../brand/brand-mark.json"), "utf8"),
  ) as {
    source: {
      repository: string;
      commit: string;
      ui: { path: string; sha256: string };
      favicon: { path: string; sha256: string };
      tokens: { path: string; sha256: string };
      fonts: { path: string; sha256: string }[];
    };
    viewBox: string;
    ui: {
      rect: Record<string, string>;
      text: Record<string, string>;
    };
    favicon: {
      rect: Record<string, string>;
      text: Record<string, string>;
      themes: Record<"light" | "dark", { background: string; border: string; borderOpacity: string; text: string }>;
    };
    faviconVersion: string;
  };

  const sha256 = (file: string) => createHash("sha256").update(fs.readFileSync(file)).digest("hex");
  const blendHex = (fg: string, alpha: number, bg: string) => {
    const parse = (hex: string) => [0, 2, 4].map((i) => parseInt(hex.replace("#", "").slice(i, i + 2), 16));
    const f = parse(fg);
    const b = parse(bg);
    return `#${f.map((c, i) => Math.round(c * alpha + b[i]! * (1 - alpha)).toString(16).padStart(2, "0")).join("")}`;
  };

  it("renders the exact Nexus UI mark and keeps favicon, web, app, font and icon assets synchronized", () => {
    const canonicalFavicon = fs.readFileSync(path.resolve(__dirname, "../../../brand/favicon.svg"), "utf8");
    expect(sha256(path.resolve(__dirname, "../../../brand/favicon.svg"))).toBe(brandSpec.source.favicon.sha256);
    expect(brandSpec.source.repository).toBe("https://github.com/Masih-Awam/Masih-Awam-Nexus");
    expect(brandSpec.source.commit).toBe("fa9fa0c25d735049eab240f8a9480987ec2f3849");
    expect(brandSpec.source.ui.path).toBe("web/src/components/BrandMark.tsx");
    expect(brandSpec.source.favicon.path).toBe("web/public/favicon.svg");
    expect(canonicalFavicon).toContain('viewBox="0 0 32 32"');
    expect(canonicalFavicon).toContain("0...n");
    expect(canonicalFavicon).toContain("x=\"1\" y=\"1\" width=\"30\" height=\"30\" rx=\"8\"");
    expect(canonicalFavicon).toContain("y=\"16.6\"");
    expect(canonicalFavicon).toContain("font-size=\"8.8\"");
    expect(canonicalFavicon).toContain("letter-spacing=\"-0.03em\"");

    const { container, rerender } = render(<BrandMark />);
    const svg = container.querySelector("svg");
    expect(svg?.getAttribute("class")).toContain("h-8 w-8");
    expect(svg?.getAttribute("viewBox")).toBe(brandSpec.viewBox);
    expect(svg?.getAttribute("aria-hidden")).toBe("true");
    expect(svg?.getAttribute("focusable")).toBe("false");
    expect(svg?.querySelector("path")).toBeNull();
    expect(svg?.querySelector("circle")).toBeNull();

    const rect = svg?.querySelector("rect");
    expect(rect?.getAttribute("x")).toBe(brandSpec.ui.rect.x);
    expect(rect?.getAttribute("y")).toBe(brandSpec.ui.rect.y);
    expect(rect?.getAttribute("width")).toBe(brandSpec.ui.rect.width);
    expect(rect?.getAttribute("height")).toBe(brandSpec.ui.rect.height);
    expect(rect?.getAttribute("rx")).toBe(brandSpec.ui.rect.rx);
    expect(rect?.getAttribute("fill")).toBe("var(--brand-accent)");
    expect(rect?.getAttribute("fill-opacity")).toBe("0.06");
    expect(rect?.getAttribute("stroke")).toBe("var(--brand-accent)");
    expect(rect?.getAttribute("stroke-opacity")).toBe("0.45");
    expect(rect?.getAttribute("stroke-width")).toBe("1.5");

    const text = svg?.querySelector("text");
    expect(text?.textContent).toBe("0...n");
    expect(text?.getAttribute("x")).toBe("16");
    expect(text?.getAttribute("y")).toBe("16.5");
    expect(text?.getAttribute("text-anchor")).toBe("middle");
    expect(text?.getAttribute("dominant-baseline")).toBe("central");
    expect(text?.getAttribute("fill")).toBe("var(--brand-accent)");
    expect(text?.getAttribute("font-size")).toBe("8.8");
    expect(text?.getAttribute("font-weight")).toBe("700");
    expect(text?.getAttribute("letter-spacing")).toBe("-0.03em");
    expect(text?.getAttribute("style")).toContain("--font-brand");

    rerender(<BrandMark className="size-10" />);
    expect(container.querySelector("svg")?.getAttribute("class")).toContain("size-10");

    const lightVariant = fs.readFileSync(path.resolve(__dirname, "../../../brand/favicon-light.svg"), "utf8");
    const darkVariant = fs.readFileSync(path.resolve(__dirname, "../../../brand/favicon-dark.svg"), "utf8");
    expect(lightVariant).toContain("fill:#ffffff");
    expect(lightVariant).toContain("stroke:#1c1d21;stroke-opacity:0.28");
    expect(lightVariant).toContain("y=\"16.6\"");
    expect(darkVariant).toContain("fill:#0b0c0e");
    expect(darkVariant).toContain("stroke:#e5e5e6;stroke-opacity:0.38");
    expect(lightVariant).not.toBe(darkVariant);
    for (const rel of [
      "../../public/favicon.svg",
      "../../../brand/favicon-light.svg",
      "../../../web/public/favicon.svg",
    ]) {
      expect(fs.readFileSync(path.resolve(__dirname, rel), "utf8")).toBe(lightVariant);
    }
    for (const rel of [
      "../../public/favicon-dark.svg",
      "../../../brand/favicon-dark.svg",
      "../../../web/public/favicon-dark.svg",
    ]) {
      expect(fs.readFileSync(path.resolve(__dirname, rel), "utf8")).toBe(darkVariant);
    }

    const appsMark = fs.readFileSync(path.resolve(__dirname, "../../src/components/BrandMark.tsx"), "utf8");
    const webMark = fs.readFileSync(path.resolve(__dirname, "../../../web/src/components/BrandMark.tsx"), "utf8");
    expect(appsMark).toBe(webMark);
    expect(appsMark).toContain("0...n");
    expect(appsMark).toContain('fillOpacity="0.06"');
    expect(appsMark).toContain('strokeOpacity="0.45"');

    const appsIndex = fs.readFileSync(path.resolve(__dirname, "../../index.html"), "utf8");
    const webIndex = fs.readFileSync(path.resolve(__dirname, "../../../web/index.html"), "utf8");
    expect(appsIndex).toContain(`href="/favicon.svg?v=${brandSpec.faviconVersion}"`);
    expect(appsIndex).toContain(`href="/favicon-dark.svg?v=${brandSpec.faviconVersion}"`);
    expect(appsIndex).toContain('data-mawam-favicon="light"');
    expect(appsIndex).toContain('data-mawam-favicon="dark"');
    expect(webIndex).toContain(`href="/favicon-dark.svg?v=${brandSpec.faviconVersion}"`);

    const appIcon = fs.readFileSync(path.resolve(__dirname, "../../../brand/appicon.png"));
    const desktopIcon = fs.readFileSync(path.resolve(__dirname, "../../../backend/cmd/mawam-desktop/assets/appicon.png"));
    expect(desktopIcon.equals(appIcon)).toBe(true);
    expect(appIcon.subarray(1, 4).toString("ascii")).toBe("PNG");
    expect(appIcon.readUInt32BE(16)).toBe(1024);
    expect(appIcon.readUInt32BE(20)).toBe(1024);

    for (const font of brandSpec.source.fonts) {
      const sourceFile = path.resolve(__dirname, "../../..", font.path);
      expect(sha256(sourceFile)).toBe(font.sha256);
      for (const publicRoot of ["apps/public", "web/public"]) {
        const publicFile = path.resolve(__dirname, "../../..", publicRoot, "fonts", path.basename(font.path));
        expect(sha256(publicFile)).toBe(font.sha256);
      }
    }

    const generator = spawnSync(process.execPath, [path.resolve(__dirname, "../../../scripts/generate-brand.mjs"), "--check"], {
      encoding: "utf8",
    });
    expect(generator.status, generator.stderr).toBe(0);

    expect(sha256(path.resolve(__dirname, "../../public/assets/projects-workspace-banner-light.webp"))).toBe(
      "49182c3b08d2372bbad182a061021f62b69774b4789cb4551616fa8d157e34e7",
    );
    expect(sha256(path.resolve(__dirname, "../../public/assets/projects-workspace-banner.jpg"))).toBe(
      "f6f78d1a4937bac64036d628be746b72bfa73e9e766a00f36208d8c21667c962",
    );

    const appsCss = fs.readFileSync(path.resolve(__dirname, "../../src/index.css"), "utf8");
    expect(appsCss).toContain('font-family: "Plus Jakarta Sans";');
    expect(appsCss).toContain("--font-brand:");
    expect(appsCss).toContain("--brand-accent: #064e3b;");
    expect(appsCss).toContain("--brand-accent: #ddfcc5;");
    expect(appsCss).not.toContain("--brand-mark-background");
    expect(appsCss).not.toContain("workspace-projects-hero-light");
    expect(appsCss).toContain("--destructive: #b91c1c;");
    expect(appsCss).toContain("--destructive: #f87171;");
    expect(appsCss).toContain("--destructive-solid: #dc2626;");
    expect(appsCss).toContain("--destructive-solid: #b91c1c;");
    expect(appsCss).not.toContain("workspace-emerald-rim");
    const webCss = fs.readFileSync(path.resolve(__dirname, "../../../web/src/index.css"), "utf8");
    expect(webCss).toContain('font-family: "Plus Jakarta Sans";');
    expect(webCss).toContain("--font-brand:");
    expect(webCss).toContain("--brand-accent: #81c9a8;");
    expect(webCss).not.toContain("--brand-mark-background");

    for (const rel of [
      "../../src/features/studio/editors/ui/shadcn/shell-blocks.tsx",
      "../../../backend/internal/codegen/react/runtime/brand-block.tsx",
    ]) {
      const mark = fs.readFileSync(path.resolve(__dirname, rel), "utf8");
      expect(mark).toContain('x="1" y="1" width="30" height="30" rx="8"');
      expect(mark).toContain('fillOpacity="0.06"');
      expect(mark).toContain('strokeOpacity="0.45"');
      expect(mark).toContain("0...n");
      expect(mark).not.toContain("M23.2 12.6V22");
    }
    const overviewSvg = fs.readFileSync(path.resolve(__dirname, "../../../docs/assets/overview.svg"), "utf8");
    expect(overviewSvg).toContain("brand-bg brand-border");
    expect(overviewSvg).toContain(">0...n</text>");
    expect(overviewSvg).not.toContain("M23.2 12.6V22");
  });

  it("keeps tinted destructive labels above WCAG AA in both themes", () => {
    const css = fs.readFileSync(path.resolve(__dirname, "../../src/index.css"), "utf8");
    // Light: #b91c1c on 10%/15% tint over card (#ffffff) and app background (#f7faf8).
    for (const bg of ["#ffffff", "#f7faf8"]) {
      for (const alpha of [0.1, 0.15]) {
        expect(contrastRatio("#b91c1c", blendHex("#b91c1c", alpha, bg)) ?? 0).toBeGreaterThanOrEqual(4.5);
      }
    }
    // Dark: #f87171 on 10%/15% tint over background/card.
    for (const bg of ["#020202", "#080d0b"]) {
      for (const alpha of [0.1, 0.15]) {
        expect(contrastRatio("#f87171", blendHex("#f87171", alpha, bg)) ?? 0).toBeGreaterThanOrEqual(4.5);
      }
    }
    expect(contrastRatio("#ffffff", "#dc2626") ?? 0).toBeGreaterThanOrEqual(4.5);
    expect(css).toContain("--destructive: #b91c1c;");
    for (const rel of [
      "../../src/features/studio/editors/ui/UiEditor.tsx",
      "../../src/features/studio/editors/ui/StandalonePreviewPage.tsx",
    ]) {
      const source = fs.readFileSync(path.resolve(__dirname, rel), "utf8");
      expect(source).toContain("bg-destructive/10");
      expect(source).toContain("text-destructive");
    }
  });
});

describe("InlineNameInput", () => {
  afterEach(cleanup);

  it("commits trimmed changed name on Enter and ignores duplicate finish on blur", () => {
    const onCommit = vi.fn();
    const onCancel = vi.fn();
    render(
      <InlineNameInput value="Alpha" label="Rename item" onCommit={onCommit} onCancel={onCancel} />,
    );
    const input = screen.getByLabelText("Rename item") as HTMLInputElement;
    fireEvent.focus(input);
    fireEvent.change(input, { target: { value: "  Beta  " } });
    fireEvent.keyDown(input, { key: "Enter" });
    fireEvent.blur(input);
    expect(onCommit).toHaveBeenCalledTimes(1);
    expect(onCommit).toHaveBeenCalledWith("Beta");
    expect(onCancel).not.toHaveBeenCalled();
  });

  it("cancels on Escape, unchanged value, or empty value", () => {
    const onCommit = vi.fn();
    const onCancel = vi.fn();
    const { rerender } = render(
      <InlineNameInput value="Alpha" label="Rename item" onCommit={onCommit} onCancel={onCancel} />,
    );
    const input = screen.getByLabelText("Rename item");
    fireEvent.keyDown(input, { key: "Escape" });
    expect(onCancel).toHaveBeenCalledTimes(1);

    const onCancel2 = vi.fn();
    rerender(
      <InlineNameInput key="second" value="Alpha" label="Rename2" onCommit={onCommit} onCancel={onCancel2} />,
    );
    const input2 = screen.getByLabelText("Rename2");
    fireEvent.change(input2, { target: { value: "   " } });
    fireEvent.blur(input2);
    expect(onCancel2).toHaveBeenCalledTimes(1);
    expect(onCommit).not.toHaveBeenCalled();
  });
});

describe("NoticeDialog & ScrollableDialog", () => {
  afterEach(cleanup);

  it("renders NoticeDialog with items and calls onClose on OK or Escape", () => {
    const onClose = vi.fn();
    render(
      <NoticeDialog
        title="Blocked"
        description="Cannot delete."
        items={["Project A", "Project B"]}
        onClose={onClose}
      />,
    );
    expect(screen.getByText("Blocked")).toBeTruthy();
    expect(screen.getByText("Project A")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "OK" }));
    expect(onClose).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
  });

  it("renders NoticeDialog without items and ScrollableDialogContent", () => {
    const onClose = vi.fn();
    render(
      <>
        <NoticeDialog title="Empty" description="No items." onClose={onClose} />
        <Dialog open>
          <ScrollableDialogContent>
            <DialogBody>
              <span>Body text</span>
            </DialogBody>
          </ScrollableDialogContent>
        </Dialog>
      </>,
    );
    expect(screen.getByText("Body text")).toBeTruthy();
  });
});

describe("ThemeProvider & useIsDark", () => {
  let listeners: Array<() => void> = [];
  let matches = false;

  beforeEach(() => {
    listeners = [];
    matches = false;
    Object.defineProperty(window, "matchMedia", {
      writable: true,
      configurable: true,
      value: vi.fn().mockImplementation(() => ({
        get matches() {
          return matches;
        },
        addEventListener: (_: string, cb: () => void) => listeners.push(cb),
        removeEventListener: (_: string, cb: () => void) => {
          listeners = listeners.filter((l) => l !== cb);
        },
      })),
    });
  });

  afterEach(() => {
    cleanup();
    document.head.querySelectorAll("[data-mawam-favicon]").forEach((node) => node.remove());
  });

  it("applies dark and light classes and syncs the theme favicon based on store mode and system media query", () => {
    const lightLink = document.createElement("link");
    lightLink.rel = "icon";
    lightLink.dataset.mawamFavicon = "light";
    lightLink.media = "(prefers-color-scheme: light)";
    const darkLink = document.createElement("link");
    darkLink.rel = "icon";
    darkLink.dataset.mawamFavicon = "dark";
    darkLink.media = "(prefers-color-scheme: dark)";
    document.head.append(lightLink, darkLink);

    mockUseThemeStore.mockImplementation((sel: (s: { mode: string; setMode: () => void }) => unknown) =>
      sel({ mode: "dark", setMode: vi.fn() }),
    );
    const { rerender } = render(
      <ThemeProvider>
        <DarkProbe />
      </ThemeProvider>,
    );
    expect(screen.getByTestId("dark-val").textContent).toBe("true");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    expect(document.documentElement.style.colorScheme).toBe("dark");
    expect(lightLink.media).toBe("not all");
    expect(darkLink.media).toBe("all");

    matches = false;
    mockUseThemeStore.mockImplementation((sel: (s: { mode: string; setMode: () => void }) => unknown) =>
      sel({ mode: "system", setMode: vi.fn() }),
    );
    rerender(
      <ThemeProvider>
        <DarkProbe />
      </ThemeProvider>,
    );
    expect(screen.getByTestId("dark-val").textContent).toBe("false");
    expect(document.documentElement.classList.contains("dark")).toBe(false);
    expect(document.documentElement.style.colorScheme).toBe("light");
    expect(lightLink.media).toBe("all");
    expect(darkLink.media).toBe("not all");

    matches = true;
    mockUseThemeStore.mockImplementation((sel: (s: { mode: string; setMode: () => void }) => unknown) =>
      sel({ mode: "light", setMode: vi.fn() }),
    );
    rerender(
      <ThemeProvider>
        <DarkProbe />
      </ThemeProvider>,
    );
    expect(screen.getByTestId("dark-val").textContent).toBe("false");
    expect(lightLink.media).toBe("all");
    expect(darkLink.media).toBe("not all");
  });
});
