// @vitest-environment jsdom
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WorkspaceGitHubTab } from "@/components/WorkspaceGitHubTab";
import { useGitHubStore } from "@/store/github-store";

describe("WorkspaceGitHubTab", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    useGitHubStore.setState({ connection: null, connectionLoading: false, connectionError: null });
  });

  it("shows truthful unavailable state when GitHub App is not configured", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ configured: false, connected: false, status: "unconfigured" }), {
          status: 200,
        }),
      ),
    );

    render(<WorkspaceGitHubTab />);
    await waitFor(() => {
      expect(screen.getByText("GitHub App Not Configured")).toBeTruthy();
    });
  });

  it("shows connected GitHub user profile without exposing tokens", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            configured: true,
            connected: true,
            status: "connected",
            installUrl: "https://github.com/apps/mawam/installations/new",
            user: { id: 101, login: "octo-dev", name: "Octo Dev" },
          }),
          { status: 200 },
        ),
      ),
    );

    render(<WorkspaceGitHubTab />);
    await waitFor(() => {
      expect(screen.getByText("Octo Dev")).toBeTruthy();
      expect(screen.getByText("@octo-dev")).toBeTruthy();
      expect(screen.getByRole("button", { name: /Disconnect/i })).toBeTruthy();
    });
  });
});
