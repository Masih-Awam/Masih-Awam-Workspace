// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WorkspaceGitHubTab } from "@/components/WorkspaceGitHubTab";
import { useGitHubStore } from "@/store/github-store";

describe("WorkspaceGitHubTab", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    useGitHubStore.setState({ connection: null, connectionLoading: false, connectionError: null });
  });

  it("shows Nexus connector setup link when setupUrl is returned", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            configured: false,
            connected: false,
            status: "unavailable",
            setupUrl: "http://100.99.88.53:8790/api/connectors/github/admin/bootstrap",
          }),
          { status: 200 },
        ),
      ),
    );

    render(<WorkspaceGitHubTab />);
    await waitFor(() => {
      expect(screen.getByText("Connect GitHub via Nexus")).toBeTruthy();
      const link = screen.getByRole("link", { name: /Open Nexus Connector/i }) as HTMLAnchorElement;
      expect(link.getAttribute("href")).toContain("return_to=");
    });
  });

  it("shows truthful unavailable state when GitHub connector is unavailable", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ configured: false, connected: false, status: "unavailable" }), {
          status: 200,
        }),
      ),
    );

    render(<WorkspaceGitHubTab />);
    await waitFor(() => {
      expect(screen.getByText("GitHub Connector Unavailable")).toBeTruthy();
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

  it("starts inline Device Flow when authMode is device", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = typeof input === "string" ? input : input.toString();
      if (url.endsWith("/api/v1/github/status")) {
        return new Response(
          JSON.stringify({ configured: true, connected: false, status: "disconnected", authMode: "device" }),
          { status: 200 },
        );
      }
      if (url.endsWith("/api/v1/github/device/start")) {
        return new Response(
          JSON.stringify({
            flowId: "flow-1",
            userCode: "WXYZ-9876",
            verificationUri: "https://github.com/login/device",
            expiresIn: 900,
            interval: 60,
          }),
          { status: 200 },
        );
      }
      return new Response(JSON.stringify({ status: "pending", interval: 60 }), { status: 200 });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<WorkspaceGitHubTab />);
    await waitFor(() => {
      expect(screen.getByRole("button", { name: /Connect GitHub/i })).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: /Connect GitHub/i }));
    await waitFor(() => {
      expect(screen.getByText("WXYZ-9876")).toBeTruthy();
      expect(screen.getByRole("button", { name: /Copy Code & Open GitHub/i })).toBeTruthy();
    });
  });
});
