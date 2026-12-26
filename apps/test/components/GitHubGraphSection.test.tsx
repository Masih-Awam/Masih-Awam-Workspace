// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { GitHubGraphSection } from "@/components/GitHubGraphSection";

describe("GitHubGraphSection", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("lazily mounts graph on expand, renders continuous parent-SHA SVG edges, and loads file diff on demand", async () => {
    let historyCalls = 0;
    let fileDiffCalls = 0;
    const fetchMock = vi.fn().mockImplementation((url: string) => {
      if (url.includes("/github/commits/sha_1/file-diff")) {
        fileDiffCalls++;
        return Promise.resolve(
          new Response(
            JSON.stringify({
              sha: "sha_1",
              path: "main.go",
              status: "modified",
              additions: 2,
              deletions: 0,
              patch: "+fmt.Println()",
            }),
            { status: 200 },
          ),
        );
      }
      if (url.includes("/github/commits/sha_1")) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              sha: "sha_1",
              shortSha: "sha_1",
              message: "feat: first commit",
              authorName: "Alice",
              timestamp: "2026-12-26T00:00:00Z",
              parents: ["sha_0"],
              files: [{ path: "main.go", status: "modified", additions: 2, deletions: 0, hasPatch: true }],
            }),
            { status: 200 },
          ),
        );
      }
      if (url.includes("/github/history")) {
        historyCalls++;
        if (historyCalls === 1) {
          return Promise.resolve(new Response(JSON.stringify({ detail: "History temporarily unavailable" }), { status: 502 }));
        }
        return Promise.resolve(
          new Response(
            JSON.stringify({
              branch: "main",
              scope: "all",
              page: 1,
              perPage: 20,
              hasMore: false,
              commits: [
                {
                  sha: "local_abc",
                  shortSha: "local_abc",
                  message: "local pending",
                  authorName: "Alice",
                  timestamp: "2026-12-26T00:05:00Z",
                  parents: ["sha_1"],
                  refs: ["local/pending"],
                  pending: true,
                },
                {
                  sha: "sha_1",
                  shortSha: "sha_1",
                  message: "feat: first commit",
                  authorName: "Alice",
                  timestamp: "2026-12-26T00:00:00Z",
                  parents: [],
                  refs: ["HEAD", "origin/main"],
                },
              ],
            }),
            { status: 200 },
          ),
        );
      }
      return Promise.resolve(new Response("{}", { status: 200 }));
    });
    vi.stubGlobal("fetch", fetchMock);

    render(
      <GitHubGraphSection
        projectId="proj-1"
        currentBranch="main"
        branches={[{ name: "main", commitSha: "sha_1", protected: false }]}
        refreshKey="main:sha_1:1"
      />,
    );

    // Collapsed by default -> zero history requests.
    expect(historyCalls).toBe(0);

    fireEvent.click(screen.getByRole("button", { name: /Source Control Graph/i }));
    await waitFor(() => {
      expect(screen.getByText(/History temporarily unavailable/i)).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => {
      expect(screen.getByText("local pending")).toBeTruthy();
      expect(screen.getByText("feat: first commit")).toBeTruthy();
    });

    // Verify continuous SVG edge connects local_abc -> sha_1 in shared scroll surface.
    const edge = document.querySelector('path[data-from-sha="local_abc"][data-to-sha="sha_1"]');
    expect(edge).toBeTruthy();

    fireEvent.click(screen.getByText("feat: first commit"));
    await waitFor(() => {
      expect(screen.getByText("Changed Files (1)")).toBeTruthy();
      expect(screen.getByText("main.go")).toBeTruthy();
    });
    expect(fileDiffCalls).toBe(0);

    fireEvent.click(screen.getByRole("button", { name: /main\.go/i }));
    await waitFor(() => {
      expect(fileDiffCalls).toBe(1);
      expect(screen.getByText(/\+fmt\.Println\(\)/)).toBeTruthy();
    });
  });
});
