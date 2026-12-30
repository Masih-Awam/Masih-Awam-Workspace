// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const { mockUseAuthStore, mockEnsureMcpToken, mockRevokeMcpToken } = vi.hoisted(() => ({
  mockUseAuthStore: vi.fn(),
  mockEnsureMcpToken: vi.fn(),
  mockRevokeMcpToken: vi.fn(),
}));

vi.mock("@/store/auth-store", () => ({
  useAuthStore: (selector: (s: unknown) => unknown) => mockUseAuthStore(selector),
}));

vi.mock("@/adapters/mcp-api", () => ({
  ensureMcpToken: () => mockEnsureMcpToken(),
  revokeMcpToken: () => mockRevokeMcpToken(),
}));

import { WorkspaceSettingsDialog } from "@/components/WorkspaceSettingsDialog";
import { WorkspaceSettingsHost } from "@/components/WorkspaceSettingsHost";
import { UserMenu } from "@/components/user-menu";
import { useSettingsStore } from "@/store/settings-store";

describe("WorkspaceSettingsDialog", () => {
  const originalExecCommand = document.execCommand;
  const originalClipboard = navigator.clipboard;
  const originalSecure = window.isSecureContext;

  beforeEach(() => {
    vi.clearAllMocks();
    mockEnsureMcpToken.mockResolvedValue({
      active: true,
      id: "tok-1",
      token: "mawam_mcp_active_24h_token_1234",
      createdAt: "2026-12-25T10:00:00.000Z",
      expiresAt: "2026-12-26T10:00:00.000Z",
      ttlSeconds: 86400,
    });
    mockRevokeMcpToken.mockResolvedValue(undefined);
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

  it("opens Workspace Settings from UserMenu, loads 24h Bearer token into prompt, and copies", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(window, "isSecureContext", { value: true, configurable: true });
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });

    useSettingsStore.setState({ open: false, tab: "agent", itemId: null, requestedProfiles: [], intentVersion: 0, returnFocus: null });
    render(
      <MemoryRouter>
        <UserMenu />
        <WorkspaceSettingsHost />
      </MemoryRouter>,
    );

    const trigger = screen.getByRole("button", { name: "Account menu" });
    fireEvent.keyDown(trigger, { key: "ArrowDown" });
    fireEvent.click(screen.getByRole("menuitem", { name: /Workspace Settings/i }));

    expect(screen.getByRole("heading", { name: /Workspace Settings/i })).toBeTruthy();
    expect(screen.getByText("MCP Endpoint")).toBeTruthy();
    expect(screen.getByText("Streamable HTTP · Bearer (24h)")).toBeTruthy();
    expect(screen.getByText("Agent Setup Prompt")).toBeTruthy();
    expect(screen.queryByRole("tab", { name: /stdio/i })).toBeNull();

    await waitFor(() => {
      expect(mockEnsureMcpToken).toHaveBeenCalledTimes(1);
      expect(screen.getByRole("button", { name: "Revoke" })).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Copy prompt" }));
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledTimes(1);
      expect(writeText.mock.calls[0]?.[0]).toContain("Authorization: Bearer mawam_mcp_active_24h_token_1234");
      expect(screen.getByRole("button", { name: "Copied prompt" })).toBeTruthy();
    });
  });

  it("revokes the Bearer token and regenerates a new 24h token on demand", async () => {
    render(<WorkspaceSettingsDialog open onClose={vi.fn()} />);

    const revokeBtn = await screen.findByRole("button", { name: "Revoke" });
    fireEvent.click(revokeBtn);

    await waitFor(() => {
      expect(mockRevokeMcpToken).toHaveBeenCalledTimes(1);
      expect(screen.getByText(/Bearer token revoked\./i)).toBeTruthy();
    });

    const copyBtn = screen.getByRole("button", { name: "Copy prompt" }) as HTMLButtonElement;
    expect(copyBtn.disabled).toBe(true);

    mockEnsureMcpToken.mockResolvedValueOnce({
      active: true,
      id: "tok-2",
      token: "mawam_mcp_regenerated_token_5678",
      createdAt: "2026-12-25T10:05:00.000Z",
      expiresAt: "2026-12-26T10:05:00.000Z",
      ttlSeconds: 86400,
    });
    fireEvent.click(screen.getByRole("button", { name: /Generate Token \(24h\)/i }));

    await waitFor(() => {
      expect(mockEnsureMcpToken).toHaveBeenCalledTimes(2);
      expect(screen.getByRole("button", { name: "Revoke" })).toBeTruthy();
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
    await screen.findByRole("button", { name: "Revoke" });
    fireEvent.click(screen.getByRole("button", { name: "Copy prompt" }));

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Copied prompt" })).toBeTruthy();
    });
    expect(mountedInsideDialog).toBe(true);
    expect(copiedText).toContain("Authorization: Bearer mawam_mcp_active_24h_token_1234");
    expect(copiedText).toContain("mawam-skills-installer.mjs");
    expect(copiedText).toContain("http://localhost:3000/api/v1/skills");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows fallback alert when clipboard write fails", async () => {
    Object.defineProperty(window, "isSecureContext", { value: true, configurable: true });
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: vi.fn().mockRejectedValue(new Error("denied")) },
      configurable: true,
    });

    render(<WorkspaceSettingsDialog open={true} onClose={vi.fn()} />);
    await screen.findByRole("button", { name: "Revoke" });

    fireEvent.click(screen.getByRole("button", { name: "Copy prompt" }));
    await waitFor(() => {
      expect(screen.getByRole("alert").textContent).toContain("Could not access clipboard");
    });
  });

  it("does not call ensureMcpToken when opened on github tab, and calls it only on agent tab", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ configured: true, connected: false, status: "disconnected" }), { status: 200 }),
      ),
    );

    const { rerender } = render(
      <WorkspaceSettingsDialog open={true} initialTab="github" onClose={vi.fn()} />,
    );

    await waitFor(() => {
      expect(screen.getByText(/Workspace Settings/i)).toBeTruthy();
    });
    expect(mockEnsureMcpToken).not.toHaveBeenCalled();

    rerender(<WorkspaceSettingsDialog open={true} initialTab="agent" onClose={vi.fn()} />);
    await waitFor(() => {
      expect(mockEnsureMcpToken).toHaveBeenCalledTimes(1);
    });
  });

  it("ignores delayed MCP token response when dialog closes or switches tab before resolution", async () => {
    let resolveToken!: (v: unknown) => void;
    mockEnsureMcpToken.mockImplementationOnce(
      () => new Promise((resolve) => { resolveToken = resolve; }),
    );
    const { rerender } = render(
      <WorkspaceSettingsDialog open={true} initialTab="agent" onClose={vi.fn()} />,
    );

    await waitFor(() => {
      expect(mockEnsureMcpToken).toHaveBeenCalledTimes(1);
    });

    // Switch away to GitHub tab before delayed response arrives.
    rerender(<WorkspaceSettingsDialog open={true} initialTab="github" onClose={vi.fn()} />);
    resolveToken({ ok: true, token: "mawam_stale_token_never_apply", mcpUrl: "https://example.test/mcp" });
    await new Promise((r) => setTimeout(r, 30));

    expect(screen.queryByDisplayValue("mawam_stale_token_never_apply")).toBeNull();
  });
});
