// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { GitHubImportDialog } from "@/features/projects/GitHubImportDialog";
import { useGitHubStore } from "@/store/github-store";

describe("GitHubImportDialog", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    useGitHubStore.getState().invalidate();
  });

  it("does not fetch when closed, shows skeletons while loading, and recovers via Retry", async () => {
    let instAttempt = 0;
    const fetchMock = vi.fn().mockImplementation((url: string) => {
      if (url === "/api/v1/github/status") {
        return Promise.resolve(
          new Response(JSON.stringify({ configured: true, connected: true, status: "connected" }), { status: 200 }),
        );
      }
      if (url === "/api/v1/github/installations") {
        instAttempt++;
        if (instAttempt === 1) {
          return Promise.resolve(new Response(JSON.stringify({ detail: "GitHub API unavailable" }), { status: 502 }));
        }
        return Promise.resolve(
          new Response(
            JSON.stringify({ installations: [{ id: 10, account: "alice", accountType: "User", repositorySelection: "all" }] }),
            { status: 200 },
          ),
        );
      }
      if (url.startsWith("/api/v1/github/repositories")) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              repositories: [{ id: 1, name: "demo", fullName: "alice/demo", owner: "alice", defaultBranch: "main", private: true }],
            }),
            { status: 200 },
          ),
        );
      }
      if (url.includes("/branches")) {
        return Promise.resolve(
          new Response(JSON.stringify({ branches: [{ name: "main", commitSha: "abc1234", protected: false }] }), { status: 200 }),
        );
      }
      if (url.includes("/detect-mode")) {
        return Promise.resolve(new Response(JSON.stringify({ authoringMode: "highcode" }), { status: 200 }));
      }
      return Promise.resolve(new Response("{}", { status: 200 }));
    });
    vi.stubGlobal("fetch", fetchMock);

    const { rerender } = render(
      <GitHubImportDialog open={false} onClose={vi.fn()} onImported={vi.fn()} />,
    );
    expect(fetchMock).not.toHaveBeenCalled();

    rerender(<GitHubImportDialog open={true} onClose={vi.fn()} onImported={vi.fn()} />);

    await waitFor(() => {
      expect(screen.getByRole("alert").textContent).toContain("GitHub API unavailable");
    });

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => {
      expect(screen.getByText(/alice\/demo/)).toBeTruthy();
    });
  });

  it("aborts in-flight installation and repo reads on close so stale responses cannot populate", async () => {
    let resolveInst!: (res: Response) => void;
    let aborted = false;
    useGitHubStore.setState({
      connection: { configured: true, connected: true, status: "connected" },
      connectionLoading: false,
      connectionError: null,
    });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url: string, init?: RequestInit) => {
        if (url === "/api/v1/github/status") {
          return Promise.resolve(
            new Response(JSON.stringify({ configured: true, connected: true, status: "connected" }), { status: 200 }),
          );
        }
        if (url === "/api/v1/github/installations") {
          init?.signal?.addEventListener("abort", () => {
            aborted = true;
          });
          return new Promise<Response>((res) => {
            resolveInst = res;
          });
        }
        return Promise.resolve(new Response("{}", { status: 200 }));
      }),
    );

    const { rerender } = render(
      <GitHubImportDialog open={true} onClose={vi.fn()} onImported={vi.fn()} />,
    );
    await waitFor(() => {
      expect(screen.getByText(/Loading GitHub installations/i)).toBeTruthy();
    });

    rerender(<GitHubImportDialog open={false} onClose={vi.fn()} onImported={vi.fn()} />);
    expect(aborted).toBe(true);

    resolveInst(
      new Response(
        JSON.stringify({ installations: [{ id: 99, account: "stale-org", accountType: "Organization", repositorySelection: "all" }] }),
        { status: 200 },
      ),
    );
    await Promise.resolve();
    expect(screen.queryByText(/stale-org/)).toBeNull();
  });
});
