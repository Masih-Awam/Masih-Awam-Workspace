// @vitest-environment jsdom
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GitHubSourceControlPanel } from "@/components/GitHubSourceControlPanel";
import { useGitHubStore } from "@/store/github-store";

describe("GitHubSourceControlPanel", () => {
  afterEach(() => {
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
});
