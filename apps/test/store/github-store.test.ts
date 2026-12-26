// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { useGitHubStore } from "@/store/github-store";

describe("useGitHubStore", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    useGitHubStore.getState().invalidate();
  });

  it("deduplicates concurrent loadConnection calls and invalidates on disconnect", async () => {
    let fetchCount = 0;
    let resolveStatus!: (res: Response) => void;
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url: string) => {
        if (url === "/api/v1/github/status") {
          fetchCount++;
          if (fetchCount === 1) {
            return new Promise<Response>((res) => {
              resolveStatus = res;
            });
          }
          return Promise.resolve(
            new Response(JSON.stringify({ configured: true, connected: false, status: "disconnected" }), { status: 200 }),
          );
        }
        return Promise.resolve(new Response(JSON.stringify({ disconnected: true }), { status: 200 }));
      }),
    );

    const p1 = useGitHubStore.getState().loadConnection();
    const p2 = useGitHubStore.getState().loadConnection();
    expect(fetchCount).toBe(1);

    resolveStatus(
      new Response(JSON.stringify({ configured: true, connected: true, status: "connected" }), { status: 200 }),
    );
    await Promise.all([p1, p2]);
    expect(useGitHubStore.getState().connection?.connected).toBe(true);

    await useGitHubStore.getState().disconnect();
    expect(useGitHubStore.getState().connection?.connected).toBe(false);
    expect(useGitHubStore.getState().projectStatuses).toEqual({});
  });

  it("drops stale project status responses after invalidate", async () => {
    let resolveProj!: (res: Response) => void;
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(
        () =>
          new Promise<Response>((res) => {
            resolveProj = res;
          }),
      ),
    );

    const pending = useGitHubStore.getState().loadProjectStatus("proj-1");
    useGitHubStore.getState().invalidate();
    resolveProj(
      new Response(
        JSON.stringify({
          projectId: "proj-1",
          authoringMode: "highcode",
          connection: { configured: true, connected: true, status: "connected" },
          linked: false,
          syncState: "unlinked",
          localRevision: 1,
          localDigest: "abc",
          hasLocalChanges: false,
          hasRemoteChanges: false,
          publishPolicyNote: "note",
        }),
        { status: 200 },
      ),
    );
    await pending;
    expect(useGitHubStore.getState().projectStatuses["proj-1"]).toBeUndefined();
  });
});
