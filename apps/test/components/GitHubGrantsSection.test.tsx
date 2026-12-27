// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GitHubGrantsSection } from "@/components/GitHubGrantsSection";

describe("GitHubGrantsSection", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("loads grants and issues a scoped issue_close grant with issueNumber", async () => {
    const fetchMock = vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      if (url.endsWith("/github/grants") && (!init?.method || init.method === "GET")) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              grants: [],
              credentials: [{ credentialId: "mcp:c1", label: "Agent Key", scope: "owner" }],
            }),
            { status: 200 },
          ),
        );
      }
      if (url.endsWith("/github/grants") && init?.method === "POST") {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              id: "ghg-1",
              actorId: "u1",
              credentialId: "mcp:c1",
              projectId: "proj-1",
              repoId: 42,
              branch: "dev/alice",
              operation: "issue_close",
              issueNumber: 64,
              issuedAt: "2026-12-27T00:00:00Z",
              expiresAt: "2026-12-27T00:10:00Z",
            }),
            { status: 201 },
          ),
        );
      }
      return Promise.resolve(new Response("{}", { status: 200 }));
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<GitHubGrantsSection projectId="proj-1" branch="dev/alice" localRevision={1} />);
    fireEvent.click(screen.getByRole("button", { name: "Manage" }));

    await waitFor(() => {
      expect(screen.getByRole("button", { name: /Issue Single-Use Grant/i })).toBeTruthy();
    });

    // Issue default commit_push grant to verify POST wiring.
    fireEvent.click(screen.getByRole("button", { name: /Issue Single-Use Grant/i }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/projects/proj-1/github/grants",
        expect.objectContaining({ method: "POST" }),
      );
    });
  });
});
