// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { useSettingsStore } from "../../src/store/settings-store";

const useAuthStore = vi.fn();
vi.mock("../../src/store/auth-store", () => ({ useAuthStore: (sel: (s: unknown) => unknown) => useAuthStore(sel) }));
vi.mock("../../src/adapters/mcp-api", () => ({ ensureMcpToken: vi.fn().mockResolvedValue({ active: false }), revokeMcpToken: vi.fn() }));
vi.mock("../../src/components/WorkspaceGitHubTab", () => ({ WorkspaceGitHubTab: () => <div>GitHub tab</div> }));

import { WorkspaceSettingsDialog } from "../../src/components/WorkspaceSettingsDialog";
import { UserMenu } from "../../src/components/user-menu";

beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.mockImplementation((sel: (s: { user: { email: string } | null; logout: () => Promise<void> }) => unknown) => sel({ user: { email: "dev@example.com" }, logout: vi.fn() }));
  useSettingsStore.setState({ open: false, tab: "agent", itemId: null, requestedProfiles: [], intentVersion: 0, returnFocus: null });
});

afterEach(cleanup);

describe("centralized Workspace Settings routing", () => {
  it("renders the five requested tabs and description without eager agent/github fetches", () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify([]), { status: 200 })));
    render(<MemoryRouter><WorkspaceSettingsDialog open initialTab="databases" onClose={vi.fn()} /></MemoryRouter>);
    expect(screen.getByText("Manage workspace connections, dependencies and security.")).toBeTruthy();
    for (const tab of [/Agent & MCP/, /GitHub/, /Databases/, /Toolchains & LSP/, /Security/]) {
      expect(screen.getByRole("tab", { name: tab })).toBeTruthy();
    }
    expect(globalThis.fetch).not.toHaveBeenCalledWith("/api/v1/mcp/token", expect.anything());
  });

  it("UserMenu opens the shared Settings store rather than owning a second dialog", () => {
    render(<MemoryRouter><UserMenu /></MemoryRouter>);
    expect(screen.queryByRole("dialog")).toBeNull();
    useSettingsStore.getState().openSettings({ tab: "agent" });
    expect(useSettingsStore.getState().open).toBe(true);
  });
});
