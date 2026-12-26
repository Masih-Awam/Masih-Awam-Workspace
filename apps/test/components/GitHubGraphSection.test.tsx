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

  it("preserves cached graph rows on refresh failure, discloses omitted/failed branches, and sends pinnedRefs on Load more", async () => {
    let call = 0;
    const requestedUrls: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        requestedUrls.push(url);
        if (url.includes("/github/history")) {
          call++;
          if (call === 1) {
            return new Response(
              JSON.stringify({
                branch: "main",
                scope: "all",
                page: 1,
                perPage: 20,
                hasMore: true,
                omittedBranches: ["extra-1"],
                failedBranches: ["broken-1"],
                pinnedRefs: { main: "sha_1" },
                commits: [
                  {
                    sha: "sha_1",
                    shortSha: "sha_1",
                    message: "feat: cached commit",
                    authorName: "Alice",
                    timestamp: "2026-01-01T00:00:00Z",
                    parents: [],
                    refs: ["HEAD", "origin/main"],
                  },
                ],
              }),
              { status: 200 },
            );
          }
          if (call === 2) {
            return new Response(JSON.stringify({ title: "Refresh failed" }), { status: 503 });
          }
          return new Response(
            JSON.stringify({
              branch: "main",
              scope: "all",
              page: 2,
              perPage: 20,
              hasMore: false,
              pinnedRefs: { main: "sha_1" },
              commits: [
                {
                  sha: "sha_0",
                  shortSha: "sha_0",
                  message: "chore: older commit",
                  authorName: "Alice",
                  timestamp: "2025-12-31T00:00:00Z",
                  parents: [],
                },
              ],
            }),
            { status: 200 },
          );
        }
        return new Response("{}", { status: 404 });
      }),
    );

    render(
      <GitHubGraphSection
        projectId="proj-1"
        currentBranch="main"
        branches={[{ name: "main", commitSha: "sha_1", protected: false }]}
        refreshKey="main:sha_1:0"
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Source Control Graph/i }));
    await waitFor(() => {
      expect(screen.getByText("feat: cached commit")).toBeTruthy();
      expect(screen.getByText(/Omitted 1 extra branch/i)).toBeTruthy();
      expect(screen.getByText(/Failed to load branch\(es\): broken-1/i)).toBeTruthy();
    });

    // Trigger refresh failure -> cached rows MUST remain visible alongside the error banner.
    fireEvent.click(screen.getByTitle("Refresh graph"));
    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeTruthy();
      expect(screen.getByText("feat: cached commit")).toBeTruthy();
    });

    // Load more -> must send pinned refs=main:sha_1.
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));
    await waitFor(() => {
      expect(screen.getByText("chore: older commit")).toBeTruthy();
    });
    expect(requestedUrls.some((u) => u.includes("refs=main%3Asha_1"))).toBe(true);
  });

  it("aborts in-flight commit detail request and ignores stale response on scope switch", async () => {
    let detailSignal: AbortSignal | null | undefined;
    let resolveDetail!: (v: Response) => void;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (url.includes("/github/history")) {
          return new Response(
            JSON.stringify({
              branch: "main",
              scope: url.includes("scope=branch") ? "branch" : "all",
              page: 1,
              perPage: 20,
              hasMore: false,
              commits: [
                {
                  sha: "sha_1",
                  shortSha: "sha_1",
                  message: "feat: active commit",
                  authorName: "Alice",
                  timestamp: "2026-01-01T00:00:00Z",
                  parents: [],
                  refs: ["HEAD", "origin/main"],
                },
              ],
            }),
            { status: 200 },
          );
        }
        if (url.includes("/github/commits/sha_1")) {
          detailSignal = init?.signal;
          return new Promise<Response>((resolve) => {
            resolveDetail = resolve;
          });
        }
        return new Response("{}", { status: 404 });
      }),
    );

    const { rerender } = render(
      <GitHubGraphSection
        projectId="proj-1"
        currentBranch="main"
        branches={[{ name: "main", commitSha: "sha_1", protected: false }]}
        refreshKey="main:sha_1:0"
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Source Control Graph/i }));
    await waitFor(() => {
      expect(screen.getByText("feat: active commit")).toBeTruthy();
    });

    // Click commit to start in-flight detail fetch.
    fireEvent.click(screen.getByText("feat: active commit"));
    await waitFor(() => {
      expect(detailSignal).toBeDefined();
    });
    expect(detailSignal?.aborted).toBe(false);

    // Switch project -> must abort the live detail controller and clear selection.
    rerender(
      <GitHubGraphSection
        projectId="proj-2"
        currentBranch="main"
        branches={[{ name: "main", commitSha: "sha_1", protected: false }]}
        refreshKey="main:sha_1:0"
      />,
    );
    await waitFor(() => {
      expect(detailSignal?.aborted).toBe(true);
    });

    // Resolving the stale delayed promise must not reopen or render the stale detail.
    resolveDetail(
      new Response(
        JSON.stringify({
          sha: "sha_1",
          shortSha: "sha_1",
          message: "feat: active commit",
          authorName: "Alice",
          timestamp: "2026-01-01T00:00:00Z",
          parents: [],
          files: [{ path: "stale-file.ts", status: "modified", additions: 1, deletions: 0 }],
        }),
        { status: 200 },
      ),
    );
    await new Promise((r) => setTimeout(r, 30));
    expect(screen.queryByText("stale-file.ts")).toBeNull();
  });
});
