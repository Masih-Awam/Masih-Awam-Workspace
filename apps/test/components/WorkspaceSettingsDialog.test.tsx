// @vitest-environment jsdom
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WorkspaceSettingsDialog } from "@/components/WorkspaceSettingsDialog";

const ensureMcpTokenMock = vi.fn().mockResolvedValue({
  active: true,
  token: "mcp_tok_1234567890abcdef",
  expiresAt: new Date(Date.now() + 86400_000).toISOString(),
});

vi.mock("@/adapters/mcp-api", () => ({
  ensureMcpToken: (...args: unknown[]) => ensureMcpTokenMock(...args),
  revokeMcpToken: vi.fn().mockResolvedValue(undefined),
}));

describe("WorkspaceSettingsDialog", () => {
  afterEach(() => {
    vi.clearAllMocks();
    vi.restoreAllMocks();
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
    expect(ensureMcpTokenMock).not.toHaveBeenCalled();

    rerender(<WorkspaceSettingsDialog open={true} initialTab="agent" onClose={vi.fn()} />);
    await waitFor(() => {
      expect(ensureMcpTokenMock).toHaveBeenCalledTimes(1);
    });
  });
});
