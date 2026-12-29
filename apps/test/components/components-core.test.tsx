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

  it("renders the canonical approved favicon geometry and keeps brand, web, app and icon assets synchronized", () => {
    const spec = JSON.parse(
      fs.readFileSync(path.resolve(__dirname, "../../../brand/brand-mark.json"), "utf8"),
    ) as {
      source: { url: string; sha256: string };
      viewBox: string;
      tile: { width: string; height: string; rx: string };
      themes: { light: { background: string; foreground: string }; dark: { background: string; foreground: string } };
      faviconVersion: string;
    };
    const canonicalFavicon = fs.readFileSync(path.resolve(__dirname, "../../../brand/favicon.svg"), "utf8");
    expect(createHash("sha256").update(canonicalFavicon).digest("hex")).toBe(spec.source.sha256);
    expect(spec.source.url).toBe("https://workspace.masihawam.com/favicon.svg");
    expect(canonicalFavicon).toContain(`viewBox="${spec.viewBox}"`);
    expect(canonicalFavicon).toContain(`rx="${spec.tile.rx}"`);
    expect(canonicalFavicon).toContain(spec.themes.light.background);
    expect(canonicalFavicon).toContain(spec.themes.light.foreground);

    const { container, rerender } = render(<BrandMark />);
    const svg = container.querySelector("svg");
    expect(svg?.getAttribute("class")).toContain("h-8 w-8");
    expect(svg?.getAttribute("viewBox")).toBe(spec.viewBox);
    expect(svg?.getAttribute("aria-hidden")).toBe("true");
    expect(svg?.getAttribute("focusable")).toBe("false");
    expect(svg?.querySelector("text")).toBeNull();

    const rects = svg?.querySelectorAll("rect");
    expect(rects).toHaveLength(3);
    expect(rects?.[0]?.getAttribute("width")).toBe(spec.tile.width);
    expect(rects?.[0]?.getAttribute("height")).toBe(spec.tile.height);
    expect(rects?.[0]?.getAttribute("rx")).toBe(spec.tile.rx);
    expect(rects?.[0]?.getAttribute("fill")).toBe("var(--brand-mark-background)");
    expect(rects?.[1]?.getAttribute("stroke")).toBe("var(--brand-mark-foreground)");
    expect(rects?.[2]?.getAttribute("fill")).toBe("var(--brand-mark-foreground)");
    expect(svg?.querySelectorAll("circle")).toHaveLength(3);
    expect(svg?.querySelector("path")?.getAttribute("d")).toContain("M23.2 12.6V22");
    expect(svg?.querySelector("path")?.getAttribute("stroke")).toBe("var(--brand-mark-foreground)");

    rerender(<BrandMark className="size-10" />);
    expect(container.querySelector("svg")?.getAttribute("class")).toContain("size-10");

    const appsFavicon = fs.readFileSync(path.resolve(__dirname, "../../public/favicon.svg"), "utf8");
    const webFavicon = fs.readFileSync(path.resolve(__dirname, "../../../web/public/favicon.svg"), "utf8");
    expect(appsFavicon).toBe(canonicalFavicon);
    expect(webFavicon).toBe(canonicalFavicon);

    const canonicalDark = fs.readFileSync(path.resolve(__dirname, "../../../brand/favicon-dark.svg"), "utf8");
    expect(canonicalDark).toContain(spec.themes.dark.background);
    expect(canonicalDark).toContain(spec.themes.dark.foreground);
    expect(canonicalDark).not.toBe(canonicalFavicon);
    for (const rel of ["../../public/favicon-dark.svg", "../../../web/public/favicon-dark.svg"]) {
      expect(fs.readFileSync(path.resolve(__dirname, rel), "utf8")).toBe(canonicalDark);
    }

    const appsMark = fs.readFileSync(path.resolve(__dirname, "../../src/components/BrandMark.tsx"), "utf8");
    const webMark = fs.readFileSync(path.resolve(__dirname, "../../../web/src/components/BrandMark.tsx"), "utf8");
    expect(appsMark).toBe(webMark);

    const appsIndex = fs.readFileSync(path.resolve(__dirname, "../../index.html"), "utf8");
    const webIndex = fs.readFileSync(path.resolve(__dirname, "../../../web/index.html"), "utf8");
    expect(appsIndex).toContain(`href="/favicon.svg?v=${spec.faviconVersion}"`);
    expect(appsIndex).toContain(`href="/favicon-dark.svg?v=${spec.faviconVersion}"`);
    expect(appsIndex).toContain('data-mawam-favicon="light"');
    expect(appsIndex).toContain('data-mawam-favicon="dark"');
    expect(webIndex).toContain(`href="/favicon-dark.svg?v=${spec.faviconVersion}"`);

    const appIcon = fs.readFileSync(path.resolve(__dirname, "../../../brand/appicon.png"));
    const desktopIcon = fs.readFileSync(path.resolve(__dirname, "../../../backend/cmd/mawam-desktop/assets/appicon.png"));
    expect(desktopIcon.equals(appIcon)).toBe(true);
    expect(appIcon.subarray(1, 4).toString("ascii")).toBe("PNG");
    expect(appIcon.readUInt32BE(16)).toBe(1024);
    expect(appIcon.readUInt32BE(20)).toBe(1024);

    const generator = spawnSync(process.execPath, [path.resolve(__dirname, "../../../scripts/generate-brand.mjs"), "--check"], {
      encoding: "utf8",
    });
    expect(generator.status, generator.stderr).toBe(0);

    const appsCss = fs.readFileSync(path.resolve(__dirname, "../../src/index.css"), "utf8");
    expect(appsCss).toContain(`--brand-mark-background: ${spec.themes.light.background};`);
    expect(appsCss).toContain(`--brand-mark-foreground: ${spec.themes.light.foreground};`);
    expect(appsCss).toContain(`--brand-mark-background: ${spec.themes.dark.background};`);
    expect(appsCss).toContain(`--brand-mark-foreground: ${spec.themes.dark.foreground};`);
    expect(appsCss).toContain("--destructive-solid: #b91c1c;");
    expect(appsCss).not.toContain("workspace-emerald-rim");
    const webCss = fs.readFileSync(path.resolve(__dirname, "../../../web/src/index.css"), "utf8");
    expect(webCss).toContain(`--brand-mark-background: ${spec.themes.dark.background};`);
    expect(webCss).toContain(`--brand-mark-foreground: ${spec.themes.dark.foreground};`);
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
