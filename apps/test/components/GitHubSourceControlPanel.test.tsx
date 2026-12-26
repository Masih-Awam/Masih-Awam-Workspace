// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GitHubSourceControlPanel } from "@/components/GitHubSourceControlPanel";
import { useGitHubStore } from "@/store/github-store";

describe("GitHubSourceControlPanel", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    useGitHubStore.setState({ projectStatuses: {}, projectLoading: {}, projectErrors: {} });
  });

  it("renders linked repository status, diff list, and dirty-buffer protection", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url: string) => {
        if (url.endsWith("/branches")) {
          return Promise.resolve(
            new Response(
              JSON.stringify({ branches: [{ name: "main", commitSha: "abc1234", protected: false }] }),
              { status: 200 },
            ),
          );
        }
        return Promise.resolve(
          new Response(
            JSON.stringify({
              projectId: "proj-1",
              authoringMode: "highcode",
              connection: { configured: true, connected: true, status: "connected" },
              linked: true,
              binding: {
                projectId: "proj-1",
                installationId: 1,
                repoId: 2,
                owner: "alice",
                repoName: "demo",
                fullName: "alice/demo",
                private: true,
                defaultBranch: "main",
                branch: "main",
                lastSyncedCommitSha: "abc1234",
                lastSyncedLocalRev: 1,
                status: "outgoing",
              },
              syncState: "outgoing",
              localRevision: 2,
              localDigest: "deadbeef",
              remoteHeadSha: "abc1234",
              hasLocalChanges: true,
              hasRemoteChanges: false,
              diffs: [{ path: "main.go", status: "modified" }],
              unstagedDiffs: [{ path: "main.go", status: "modified" }],
              publishPolicyNote: "GitHub push/PR is development source control and does not replace Publish Verified.",
            }),
            { status: 200 },
          ),
        );
      }),
    );

    render(<GitHubSourceControlPanel projectId="proj-1" dirtyLocal={true} />);
    await waitFor(() => {
      expect(screen.getByText("alice/demo")).toBeTruthy();
      expect(screen.getByText("main.go")).toBeTruthy();
      expect(screen.getByText(/Unsaved editor changes detected/i)).toBeTruthy();
      expect((screen.getByRole("button", { name: /Pull/i }) as HTMLButtonElement).disabled).toBe(true);
    });
  });

  it("surfaces inline error when discard rejects", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url: string) => {
        if (url.endsWith("/branches")) {
          return Promise.resolve(new Response(JSON.stringify({ branches: [] }), { status: 200 }));
        }
        return Promise.resolve(
          new Response(
            JSON.stringify({
              projectId: "proj-1",
              authoringMode: "highcode",
              connection: { configured: true, connected: true, status: "connected" },
              linked: true,
              binding: {
                projectId: "proj-1",
                installationId: 1,
                repoId: 2,
                owner: "alice",
                repoName: "demo",
                fullName: "alice/demo",
                private: true,
                defaultBranch: "main",
                branch: "main",
                lastSyncedCommitSha: "abc1234",
                lastSyncedLocalRev: 1,
                status: "outgoing",
              },
              syncState: "outgoing",
              localRevision: 2,
              localDigest: "deadbeef",
              remoteHeadSha: "abc1234",
              hasLocalChanges: true,
              hasRemoteChanges: false,
              diffs: [{ path: "bin.png", status: "modified", binary: true }],
              unstagedDiffs: [{ path: "bin.png", status: "modified", binary: true }],
              publishPolicyNote: "note",
            }),
            { status: 200 },
          ),
        );
      }),
    );

    const onDiscardFile = vi.fn().mockRejectedValue(new Error("Cannot discard binary file in the browser editor."));
    render(<GitHubSourceControlPanel projectId="proj-1" dirtyLocal={false} onDiscardFile={onDiscardFile} />);
    await waitFor(() => expect(screen.getByLabelText("Discard bin.png")).toBeTruthy());
    screen.getByLabelText("Discard bin.png").click();
    await waitFor(() => {
      expect(screen.getByText(/Cannot discard binary file in the browser editor/i)).toBeTruthy();
    });
  });

  it("preserves cached status on refresh failure and surfaces localized branch & refresh Retry", async () => {
    let statusCalls = 0;
    let branchCalls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url: string) => {
        if (url.endsWith("/branches")) {
          branchCalls++;
          if (branchCalls === 1) {
            return Promise.resolve(new Response(JSON.stringify({ detail: "Branches fetch failed" }), { status: 502 }));
          }
          return Promise.resolve(
            new Response(JSON.stringify({ branches: [{ name: "main", commitSha: "abc1234", protected: false }] }), { status: 200 }),
          );
        }
        statusCalls++;
        if (statusCalls === 2) {
          return Promise.resolve(new Response(JSON.stringify({ detail: "Temporary refresh error" }), { status: 503 }));
        }
        return Promise.resolve(
          new Response(
            JSON.stringify({
              projectId: "proj-1",
              authoringMode: "highcode",
              connection: { configured: true, connected: true, status: "connected" },
              linked: true,
              binding: {
                projectId: "proj-1",
                installationId: 1,
                repoId: 2,
                owner: "alice",
                repoName: "demo",
                fullName: "alice/demo",
                private: true,
                defaultBranch: "main",
                branch: "main",
                lastSyncedCommitSha: "abc1234",
                lastSyncedLocalRev: 1,
                status: "in_sync",
              },
              syncState: "in_sync",
              localRevision: 1,
              localDigest: "deadbeef",
              remoteHeadSha: "abc1234",
              hasLocalChanges: false,
              hasRemoteChanges: false,
              diffs: [],
              publishPolicyNote: "note",
            }),
            { status: 200 },
          ),
        );
      }),
    );

    render(<GitHubSourceControlPanel projectId="proj-1" dirtyLocal={false} />);
    await waitFor(() => {
      expect(screen.getByText("alice/demo")).toBeTruthy();
      expect(screen.getByText(/Branches fetch failed/i)).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => {
      expect(screen.queryByText(/Branches fetch failed/i)).toBeNull();
    });

    fireEvent.click(screen.getByTitle("Refresh"));
    await waitFor(() => {
      expect(screen.getByText(/Temporary refresh error/i)).toBeTruthy();
      // Valid cached status remains visible during refresh error.
      expect(screen.getByText("alice/demo")).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => {
      expect(screen.queryByText(/Temporary refresh error/i)).toBeNull();
    });
  });

  it("does not fall back to status.diffs when unstagedDiffs is explicitly empty", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url: string) => {
        if (url.endsWith("/branches")) {
          return Promise.resolve(new Response(JSON.stringify({ branches: [] }), { status: 200 }));
        }
        return Promise.resolve(
          new Response(
            JSON.stringify({
              projectId: "proj-1",
              authoringMode: "highcode",
              connection: { configured: true, connected: true, status: "connected" },
              linked: true,
              binding: {
                projectId: "proj-1",
                installationId: 1,
                repoId: 2,
                owner: "alice",
                repoName: "demo",
                fullName: "alice/demo",
                private: true,
                defaultBranch: "main",
                branch: "main",
                lastSyncedCommitSha: "abc1234",
                lastSyncedLocalRev: 1,
                status: "outgoing",
              },
              syncState: "outgoing",
              localRevision: 2,
              localDigest: "deadbeef",
              remoteHeadSha: "abc1234",
              hasLocalChanges: true,
              hasRemoteChanges: false,
              diffs: [{ path: "staged-only.ts", status: "modified" }],
              stagedDiffs: [{ path: "staged-only.ts", status: "modified" }],
              unstagedDiffs: [],
              pendingCommits: [],
              outgoingWarnings: [],
              unchangedWarnings: [],
              publishPolicyNote: "note",
            }),
            { status: 200 },
          ),
        );
      }),
    );

    render(<GitHubSourceControlPanel projectId="proj-1" dirtyLocal={false} />);
    await waitFor(() => {
      expect(screen.getByText("Commit (1)")).toBeTruthy();
      expect(screen.getByText("No unstaged changes.")).toBeTruthy();
    });
  });

  it("sends mandatory target, revision, and digest guards on unstage and local commit", async () => {
    const postedBodies: Record<string, unknown> = {};
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        const body = init?.body ? JSON.parse(String(init.body)) : undefined;
        if (url.endsWith("/github/unstage")) {
          postedBodies.unstage = body;
          return new Response(
            JSON.stringify({
              projectId: "proj-1",
              authoringMode: "highcode",
              connection: { configured: true, connected: true, status: "connected", user: { id: 77, login: "alice" } },
              linked: true,
              binding: {
                projectId: "proj-1", githubUserId: 77, installationId: 1, repoId: 2, owner: "alice", repoName: "demo",
                fullName: "alice/demo", private: true, defaultBranch: "main", branch: "main",
                lastSyncedCommitSha: "abc1234", lastSyncedLocalRev: 1, status: "outgoing",
              },
              syncState: "outgoing",
              localRevision: 2,
              localDigest: "deadbeef",
              remoteHeadSha: "abc1234",
              hasLocalChanges: true,
              hasRemoteChanges: false,
              stagedDiffs: [{ path: "staged-only.ts", status: "modified" }],
              unstagedDiffs: [],
              pendingCommits: [],
              stagedContentDigest: "digest-123",
              outgoingWarnings: [],
              unchangedWarnings: [],
              publishPolicyNote: "note",
            }),
            { status: 200 },
          );
        }
        if (url.endsWith("/github/commit")) {
          postedBodies.commit = body;
          return new Response(
            JSON.stringify({ id: "local_1", seq: 1, message: "msg", authorName: "Alice", authorLogin: "alice", fileCount: 1, contentDigest: "digest-123", status: "pending", createdAt: "2026-01-01T00:00:00Z" }),
            { status: 201 },
          );
        }
        if (url.endsWith("/github")) {
          return new Response(
            JSON.stringify({
              projectId: "proj-1",
              authoringMode: "highcode",
              connection: { configured: true, connected: true, status: "connected", user: { id: 77, login: "alice" } },
              linked: true,
              binding: {
                projectId: "proj-1", githubUserId: 77, installationId: 1, repoId: 2, owner: "alice", repoName: "demo",
                fullName: "alice/demo", private: true, defaultBranch: "main", branch: "main",
                lastSyncedCommitSha: "abc1234", lastSyncedLocalRev: 1, status: "outgoing",
              },
              syncState: "outgoing",
              localRevision: 2,
              localDigest: "deadbeef",
              remoteHeadSha: "abc1234",
              hasLocalChanges: true,
              hasRemoteChanges: false,
              stagedDiffs: [{ path: "staged-only.ts", status: "modified" }],
              unstagedDiffs: [],
              pendingCommits: [],
              stagedContentDigest: "digest-123",
              outgoingWarnings: [],
              unchangedWarnings: [],
              publishPolicyNote: "note",
            }),
            { status: 200 },
          );
        }
        return new Response(JSON.stringify({ branches: [{ name: "main", commitSha: "abc1234", protected: false }] }), { status: 200 });
      }),
    );

    render(<GitHubSourceControlPanel projectId="proj-1" dirtyLocal={false} />);
    await waitFor(() => {
      expect(screen.getByText("Commit (1)")).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Unstage staged-only.ts" }));
    await waitFor(() => {
      expect(postedBodies.unstage).toEqual({
        paths: ["staged-only.ts"],
        expectedLocalRevision: 2,
        expectedRepoId: 2,
        expectedBranch: "main",
        expectedStagedDigest: "digest-123",
        expectedGitHubUserId: 77,
        expectedInstallationId: 1,
      });
    });

    fireEvent.change(screen.getByPlaceholderText("Message"), { target: { value: "feat: guarded" } });
    fireEvent.click(screen.getByRole("button", { name: "Commit (1)" }));
    await waitFor(() => {
      expect(postedBodies.commit).toEqual({
        message: "feat: guarded",
        expectedStagedDigest: "digest-123",
        expectedRepoId: 2,
        expectedBranch: "main",
        expectedGitHubUserId: 77,
        expectedInstallationId: 1,
        confirmDeletions: false,
        confirmSensitive: false,
      });
    });
  });
});
