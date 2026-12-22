// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const { mockUseAuthStore } = vi.hoisted(() => ({
  mockUseAuthStore: vi.fn(),
}));

vi.mock("@/store/auth-store", () => ({
  useAuthStore: (selector: (s: unknown) => unknown) => mockUseAuthStore(selector),
}));

import { WorkspaceSettingsDialog } from "@/components/WorkspaceSettingsDialog";
import { UserMenu } from "@/components/user-menu";

describe("WorkspaceSettingsDialog", () => {
  const originalExecCommand = document.execCommand;
  const originalClipboard = navigator.clipboard;
  const originalSecure = window.isSecureContext;

  beforeEach(() => {
    mockUseAuthStore.mockImplementation(
      (sel: (s: { user: { email: string } | null; logout: () => Promise<void> }) => unknown) =>
        sel({ user: { email: "dev@example.com" }, logout: vi.fn() }),
    );
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    Object.defineProperty(document, "execCommand", { value: originalExecCommand, configurable: true, writable: true });
    Object.defineProperty(navigator, "clipboard", { value: originalClipboard, configurable: true });
    Object.defineProperty(window, "isSecureContext", { value: originalSecure, configurable: true });
  });

  it("opens Workspace Settings from UserMenu, shows endpoint bar + prompt header, and copies", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(window, "isSecureContext", { value: true, configurable: true });
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });

    render(
      <MemoryRouter>
        <UserMenu />
      </MemoryRouter>,
    );

    const trigger = screen.getByRole("button", { name: "Account menu" });
    fireEvent.keyDown(trigger, { key: "ArrowDown" });
    fireEvent.click(screen.getByRole("menuitem", { name: /Workspace Settings/i }));

    expect(screen.getByRole("heading", { name: /Workspace Settings/i })).toBeTruthy();
    expect(screen.getByText("MCP Endpoint")).toBeTruthy();
    expect(screen.getByText("Agent Setup Prompt")).toBeTruthy();
    expect(screen.queryByRole("tab", { name: /stdio/i })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Copy prompt" }));
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledTimes(1);
      expect(screen.getByRole("button", { name: "Copied prompt" })).toBeTruthy();
    });
  });

  it("copies via temporary textarea inside dialog on plain-HTTP origins", async () => {
    Object.defineProperty(window, "isSecureContext", { value: false, configurable: true });
    Object.defineProperty(navigator, "clipboard", { value: undefined, configurable: true });

    let mountedInsideDialog = false;
    let copiedText = "";
    Object.defineProperty(document, "execCommand", {
      configurable: true,
      writable: true,
      value: vi.fn((cmd: string) => {
        if (cmd !== "copy") return false;
        const dialog = document.querySelector('[role="dialog"]');
        const ta = dialog?.querySelector("textarea") as HTMLTextAreaElement | null;
        mountedInsideDialog = Boolean(ta);
        copiedText = ta?.value ?? "";
        return mountedInsideDialog && copiedText.length > 0;
      }),
    });

    render(<WorkspaceSettingsDialog open onClose={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "Copy prompt" }));

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Copied prompt" })).toBeTruthy();
    });
    expect(mountedInsideDialog).toBe(true);
    expect(copiedText).toContain("/.well-known/oauth-protected-resource");
    expect(copiedText).toContain("/api/v1/skills/bundle.tar.gz");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("copies via navigator.clipboard in secure contexts", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(window, "isSecureContext", { value: true, configurable: true });
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });

    render(<WorkspaceSettingsDialog open onClose={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "Copy prompt" }));

    await waitFor(() => {
      expect(writeText).toHaveBeenCalledTimes(1);
    });
    expect(writeText.mock.calls[0]?.[0]).toContain("/mcp");
  });

  it("shows fallback alert when clipboard write fails", async () => {
    Object.defineProperty(window, "isSecureContext", { value: true, configurable: true });
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: vi.fn().mockRejectedValue(new Error("denied")) },
      configurable: true,
    });

    render(<WorkspaceSettingsDialog open={true} onClose={vi.fn()} />);

    fireEvent.click(screen.getByRole("button", { name: "Copy prompt" }));
    await waitFor(() => {
      expect(screen.getByRole("alert").textContent).toContain("Could not access clipboard");
    });
  });
});
