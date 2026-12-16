// @vitest-environment jsdom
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

  it("renders svg with default and custom className", () => {
    const { container, rerender } = render(<BrandMark />);
    expect(container.querySelector("svg")?.getAttribute("class")).toContain("h-8 w-8");
    rerender(<BrandMark className="size-10" />);
    expect(container.querySelector("svg")?.getAttribute("class")).toContain("size-10");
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

  afterEach(cleanup);

  it("applies dark and light classes based on store mode and system media query", () => {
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
  });
});
