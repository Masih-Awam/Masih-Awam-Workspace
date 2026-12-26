// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GitHubConflictResolver } from "@/components/GitHubConflictResolver";
import { useGitHubStore } from "@/store/github-store";

describe("GitHubConflictResolver", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    useGitHubStore.setState({ projectStatuses: {}, projectLoading: {}, projectErrors: {} });
  });

  it("pins file-diff to status revision/head, never writes conflict markers, and resolves via Force Pull", async () => {
    useGitHubStore.setState({
      projectStatuses: {
        "proj-1": {
          projectId: "proj-1",
          authoringMode: "highcode",
          connection: { configured: true, connected: true, status: "connected" },
          linked: true,
          syncState: "diverged",
          localRevision: 4,
          localDigest: "d1",
          remoteHeadSha: "deadbeef1234",
          hasLocalChanges: true,
          hasRemoteChanges: true,
          publishPolicyNote: "note",
        },
      },
    });

    const fetchMock = vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      if (url.includes("/github/file-diff")) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              path: "main.go",
              status: "modified",
              binary: false,
              localContent: "package main // local\n",
              remoteContent: "package main // remote\n",
              remoteHeadSha: "deadbeef1234",
              localRevision: 4,
              branch: "main",
              repoId: 77,
            }),
            { status: 200 },
          ),
        );
      }
      if (url.endsWith("/github/pull")) {
        const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        expect(body.expectedLocalRevision).toBe(4);
        expect(body.expectedRemoteHead).toBe("deadbeef1234");
        expect(body.expectedRepoId).toBe(77);
        expect(body.expectedBranch).toBe("main");
        expect(body.resolution).toBe("overwrite_local");
        return Promise.resolve(
          new Response(JSON.stringify({ commitSha: "deadbeef1234", localRevision: 5 }), { status: 200 }),
        );
      }
      return Promise.resolve(new Response("{}", { status: 404 }));
    });
    vi.stubGlobal("fetch", fetchMock);

    const onResolved = vi.fn().mockResolvedValue(undefined);
    const onClose = vi.fn();

    render(
      <GitHubConflictResolver
        open={true}
        projectId="proj-1"
        filePath="main.go"
        revision={4}
        dirtyLocal={false}
        authoringMode="highcode"
        onClose={onClose}
        onResolved={onResolved}
      />,
    );

    await waitFor(() => {
      expect(screen.getByRole("button", { name: /Apply Incoming File/i })).toBeTruthy();
    });
    expect(screen.queryByRole("button", { name: /Accept Both/i })).toBeNull();
    expect(screen.queryByRole("button", { name: /Accept Current/i })).toBeNull();

    // Verify file-diff request was pinned with expectedRemoteHead & expectedLocalRevision
    const diffCallUrl = String(fetchMock.mock.calls[0]?.[0] ?? "");
    expect(diffCallUrl).toContain("expectedRemoteHead=deadbeef1234");
    expect(diffCallUrl).toContain("expectedLocalRevision=4");

    fireEvent.click(screen.getByRole("button", { name: /Force Pull Branch/i }));
    await waitFor(() => {
      expect(onResolved).toHaveBeenCalledWith("main.go");
      expect(onClose).toHaveBeenCalled();
    });
  });

  it("blocks Apply Incoming and Force Pull when dirtyLocal is true", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            path: "local-only.txt",
            status: "added",
            binary: false,
            localContent: "new",
            remoteContent: "",
            remoteHeadSha: "abc1234",
            localRevision: 2,
          }),
          { status: 200 },
        ),
      ),
    );

    render(
      <GitHubConflictResolver
        open={true}
        projectId="proj-1"
        filePath="local-only.txt"
        revision={2}
        dirtyLocal={true}
        authoringMode="highcode"
        onClose={vi.fn()}
        onResolved={vi.fn()}
      />,
    );

    await waitFor(() => {
      expect((screen.getByRole("button", { name: /Delete Local File/i }) as HTMLButtonElement).disabled).toBe(true);
      expect((screen.getByRole("button", { name: /Force Pull Branch/i }) as HTMLButtonElement).disabled).toBe(true);
    });
  });
});
