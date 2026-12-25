import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useIdeStore } from "../../src/store/ide-store";

describe("ide-store concurrency and dirty-buffer preservation", () => {
  beforeEach(() => {
    useIdeStore.getState().disposeProject();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("preserves dirty buffer and attaches conflict when SSE source.updated arrives", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith("/files/tree")) {
        return new Response(
          JSON.stringify({
            projectId: "hc-1",
            revision: 2,
            treeDigest: "d2",
            fileCount: 1,
            totalBytes: 12,
            files: [{ path: "README.md", size: 12 }],
          }),
          { status: 200 },
        );
      }
      if (url.endsWith("/files/history")) {
        return new Response(JSON.stringify({ projectId: "hc-1", revisions: [] }), { status: 200 });
      }
      if (url.includes("/files/content")) {
        return new Response(
          JSON.stringify({
            path: "README.md",
            content: "# Remote v2",
            binary: false,
            truncated: false,
            size: 11,
            sha256: "abc",
            revision: 2,
          }),
          { status: 200 },
        );
      }
      return new Response("{}", { status: 404 });
    });
    vi.stubGlobal("fetch", fetchMock);

    useIdeStore.setState({
      projectId: "hc-1",
      mode: "highcode",
      revision: 1,
      tree: [{ path: "README.md", size: 10 }],
      openTabs: [
        {
          path: "README.md",
          content: "# Local Unsaved Edit",
          savedContent: "# Initial",
          binary: false,
          truncated: false,
          size: 10,
          loading: false,
        },
      ],
      activeTabPath: "README.md",
    });

    await useIdeStore.getState().handleSourceUpdated(2, ["README.md"]);

    const state = useIdeStore.getState();
    const tab = state.openTabs.find((t) => t.path === "README.md");
    expect(state.revision).toBe(2);
    expect(tab?.content).toBe("# Local Unsaved Edit");
    expect(tab?.conflict?.remoteRevision).toBe(2);
    expect(tab?.conflict?.remoteContent).toBe("# Remote v2");
  });

  it("refreshes clean open buffer silently when SSE source.updated arrives", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith("/files/tree")) {
        return new Response(
          JSON.stringify({
            projectId: "hc-1",
            revision: 2,
            treeDigest: "d2",
            fileCount: 1,
            totalBytes: 12,
            files: [{ path: "README.md", size: 12 }],
          }),
          { status: 200 },
        );
      }
      if (url.endsWith("/files/history")) {
        return new Response(JSON.stringify({ projectId: "hc-1", revisions: [] }), { status: 200 });
      }
      if (url.includes("/files/content")) {
        return new Response(
          JSON.stringify({
            path: "README.md",
            content: "# Remote v2",
            binary: false,
            truncated: false,
            size: 11,
            sha256: "abc",
            revision: 2,
          }),
          { status: 200 },
        );
      }
      return new Response("{}", { status: 404 });
    });
    vi.stubGlobal("fetch", fetchMock);

    useIdeStore.setState({
      projectId: "hc-1",
      mode: "highcode",
      revision: 1,
      tree: [{ path: "README.md", size: 10 }],
      openTabs: [
        {
          path: "README.md",
          content: "# Initial",
          savedContent: "# Initial",
          binary: false,
          truncated: false,
          size: 10,
          loading: false,
        },
      ],
      activeTabPath: "README.md",
    });

    await useIdeStore.getState().handleSourceUpdated(2, ["README.md"]);

    const tab = useIdeStore.getState().openTabs.find((t) => t.path === "README.md");
    expect(tab?.content).toBe("# Remote v2");
    expect(tab?.savedContent).toBe("# Remote v2");
    expect(tab?.conflict).toBeNull();
  });
});
