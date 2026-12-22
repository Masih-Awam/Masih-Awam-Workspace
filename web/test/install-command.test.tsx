import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { InstallCommand } from "@/components/InstallCommand";

describe("InstallCommand", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    vi.doUnmock("@/data/site");
  });

  it("renders disabled coming soon state when installer is not ready", () => {
    const { container } = render(<InstallCommand />);
    const wrapper = container.firstElementChild;
    expect(wrapper).toHaveAttribute("aria-disabled", "true");
    expect(screen.getByText("Coming soon")).toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("copies command, resets copied state after 1800ms, and handles clipboard failures when ready", async () => {
    vi.useFakeTimers();
    vi.resetModules();
    vi.doMock("@/data/site", () => ({
      INSTALL_READY: true,
      INSTALL_COMMAND: "curl -fsSL https://workspace.masihawam.com/install | bash",
    }));

    const { InstallCommand: ReadyInstallCommand } = await import(
      "@/components/InstallCommand"
    );

    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText },
      configurable: true,
    });

    const { container, unmount } = render(<ReadyInstallCommand />);
    expect(container.firstElementChild).toHaveAttribute("aria-disabled", "false");

    const btn = screen.getByRole("button", { name: "Copy install command" });
    await act(async () => {
      fireEvent.click(btn);
    });
    expect(writeText).toHaveBeenCalledWith(
      "curl -fsSL https://workspace.masihawam.com/install | bash",
    );
    expect(screen.getByRole("button", { name: "Copied" })).toBeInTheDocument();

    act(() => {
      vi.advanceTimersByTime(1800);
    });
    expect(screen.getByRole("button", { name: "Copy install command" })).toBeInTheDocument();

    // Also test unmount cleanup while copied=true and rejected clipboard promise
    writeText.mockRejectedValueOnce(new Error("blocked"));
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Copy install command" }));
    });
    expect(screen.getByRole("button", { name: "Copy install command" })).toBeInTheDocument();

    writeText.mockResolvedValueOnce(undefined);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Copy install command" }));
    });
    expect(screen.getByRole("button", { name: "Copied" })).toBeInTheDocument();
    unmount();
  });
});
