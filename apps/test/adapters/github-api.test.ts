import { afterEach, describe, expect, it, vi } from "vitest";
import {
  commitPushGitHubApi,
  disconnectGitHubApi,
  getGitHubStatusApi,
  GitHubApiError,
} from "@/adapters/github-api";

describe("github-api adapter", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("loads GitHub connection status with same-origin credentials", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ configured: true, connected: false, status: "disconnected" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetchMock);

    const status = await getGitHubStatusApi();
    expect(status.configured).toBe(true);
    expect(status.status).toBe("disconnected");
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/github/status", { credentials: "same-origin" });
  });

  it("maps RFC 9457 problem details into GitHubApiError", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          status: 409,
          code: "github_remote_head_conflict",
          detail: "Remote branch head changed concurrently.",
        }),
        { status: 409, headers: { "Content-Type": "application/problem+json" } },
      ),
    );
    vi.stubGlobal("fetch", fetchMock);

    await expect(
      commitPushGitHubApi("p1", {
        message: "sync",
        expectedLocalRevision: 1,
        expectedRemoteHead: "abc",
      }),
    ).rejects.toMatchObject({
      name: "Error",
      status: 409,
      code: "github_remote_head_conflict",
      message: "Remote branch head changed concurrently.",
    });
  });

  it("disconnects via POST with JSON body", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ disconnected: true }), { status: 200 }),
    );
    vi.stubGlobal("fetch", fetchMock);

    await disconnectGitHubApi();
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/github/disconnect", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    });
  });
});
