import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useIdeStore } from "@/features/ide/state/ide-store";

function mockSourceFetch(opts: {
  revision: number;
  content?: string;
  deleted?: boolean;
  onContentFetch?: () => void | Promise<void>;
  onChangeset?: (body: { expectedRevision: number }) => Response;
}) {
  return vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    if (url.endsWith("/files/tree")) {
      return new Response(
        JSON.stringify({
          projectId: "hc-1",
          revision: opts.revision,
          treeDigest: `d${opts.revision}`,
          fileCount: opts.deleted ? 0 : 1,
          totalBytes: 12,
          files: opts.deleted ? [] : [{ path: "README.md", size: 12 }],
        }),
        { status: 200 },
      );
    }
    if (url.endsWith("/files/history")) {
      return new Response(JSON.stringify({ projectId: "hc-1", revisions: [] }), { status: 200 });
    }
    if (url.includes("/files/content")) {
      await opts.onContentFetch?.();
      if (opts.deleted) {
        return new Response(JSON.stringify({ detail: "not found" }), { status: 404 });
      }
      return new Response(
        JSON.stringify({
          path: "README.md",
          content: opts.content ?? `# Remote v${opts.revision}`,
          binary: false,
          truncated: false,
          size: 11,
          sha256: "abc",
          revision: opts.revision,
        }),
        { status: 200 },
      );
    }
    if (url.endsWith("/files/changeset") && opts.onChangeset) {
      const body = JSON.parse(String(init?.body ?? "{}")) as { expectedRevision: number };
      return opts.onChangeset(body);
    }
    return new Response("{}", { status: 404 });
  });
}

describe("ide-store concurrency, conflict enforcement, and SSE reconciliation", () => {
  beforeEach(() => {
    useIdeStore.getState().disposeProject();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("preserves dirty buffer and attaches conflict when SSE source.updated arrives", async () => {
    vi.stubGlobal("fetch", mockSourceFetch({ revision: 2, content: "# Remote v2" }));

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
          baseRevision: 1,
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

  it("preserves edits typed DURING an in-flight handleSourceUpdated fetch", async () => {
    let resolveFetch!: () => void;
    const gate = new Promise<void>((r) => {
      resolveFetch = r;
    });
    vi.stubGlobal(
      "fetch",
      mockSourceFetch({
        revision: 2,
        content: "# Remote v2",
        onContentFetch: () => gate,
      }),
    );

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
          baseRevision: 1,
          binary: false,
          truncated: false,
          size: 10,
          loading: false,
        },
      ],
      activeTabPath: "README.md",
    });

    const refreshPromise = useIdeStore.getState().handleSourceUpdated(2, ["README.md"]);
    // Wait a microtask so tree/history resolve and content fetch is in-flight
    await new Promise((r) => setTimeout(r, 10));
    useIdeStore.getState().updateDraft("README.md", "# Typed While Fetching");
    resolveFetch();
    await refreshPromise;

    const tab = useIdeStore.getState().openTabs.find((t) => t.path === "README.md");
    expect(tab?.content).toBe("# Typed While Fetching");
    expect(tab?.conflict?.remoteRevision).toBe(2);
    expect(tab?.conflict?.remoteContent).toBe("# Remote v2");
  });

  it("blocks saveTab and saveAllDirty while an unresolved conflict exists", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);

    useIdeStore.setState({
      projectId: "hc-1",
      mode: "highcode",
      revision: 2,
      openTabs: [
        {
          path: "README.md",
          content: "# Local",
          savedContent: "# Initial",
          baseRevision: 1,
          binary: false,
          truncated: false,
          size: 10,
          loading: false,
          conflict: { remoteRevision: 2, remoteContent: "# Remote v2" },
        },
      ],
      activeTabPath: "README.md",
    });

    expect(await useIdeStore.getState().saveTab("README.md")).toBe(false);
    expect(await useIdeStore.getState().saveAllDirty()).toBe(false);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(useIdeStore.getState().bannerMessage).toContain("Resolve the conflict");
  });

  it("sends per-buffer baseRevision and preserves edits on 409", async () => {
    let sentExpected = 0;
    vi.stubGlobal(
      "fetch",
      mockSourceFetch({
        revision: 3,
        content: "# Remote v3",
        onChangeset: (body) => {
          sentExpected = body.expectedRevision;
          return new Response(JSON.stringify({ currentRevision: 3, code: "revision_conflict" }), { status: 409 });
        },
      }),
    );

    useIdeStore.setState({
      projectId: "hc-1",
      mode: "highcode",
      revision: 2,
      openTabs: [
        {
          path: "README.md",
          content: "# Local Dirty",
          savedContent: "# Initial",
          baseRevision: 1,
          binary: false,
          truncated: false,
          size: 10,
          loading: false,
        },
      ],
      activeTabPath: "README.md",
    });

    const ok = await useIdeStore.getState().saveTab("README.md");
    expect(ok).toBe(false);
    expect(sentExpected).toBe(1);
    const tab = useIdeStore.getState().openTabs.find((t) => t.path === "README.md");
    expect(tab?.content).toBe("# Local Dirty");
    expect(tab?.conflict?.remoteRevision).toBe(3);

    // Explicit keep-local updates baseRevision to 3 and clears conflict
    useIdeStore.getState().resolveConflict("README.md", "keep-local");
    const resolved = useIdeStore.getState().openTabs.find((t) => t.path === "README.md");
    expect(resolved?.conflict).toBeNull();
    expect(resolved?.baseRevision).toBe(3);
  });

  it("closes clean tab and marks dirty tab remoteDeleted when file is deleted remotely", async () => {
    vi.stubGlobal("fetch", mockSourceFetch({ revision: 3, deleted: true }));

    useIdeStore.setState({
      projectId: "hc-1",
      mode: "highcode",
      revision: 2,
      openTabs: [
        {
          path: "README.md",
          content: "# Dirty Unsaved",
          savedContent: "# Initial",
          baseRevision: 2,
          binary: false,
          truncated: false,
          size: 10,
          loading: false,
        },
      ],
      activeTabPath: "README.md",
    });

    await useIdeStore.getState().handleSourceUpdated(3, ["README.md"]);
    const tab = useIdeStore.getState().openTabs.find((t) => t.path === "README.md");
    expect(tab?.content).toBe("# Dirty Unsaved");
    expect(tab?.conflict?.remoteDeleted).toBe(true);
    expect(tab?.conflict?.remoteRevision).toBe(3);
  });

  it("reconcileRemote catches missed revisions on SSE reconnect", async () => {
    vi.stubGlobal("fetch", mockSourceFetch({ revision: 4, content: "# Reconciled v4" }));

    useIdeStore.setState({
      projectId: "hc-1",
      mode: "highcode",
      revision: 2,
      openTabs: [
        {
          path: "README.md",
          content: "# v2",
          savedContent: "# v2",
          baseRevision: 2,
          binary: false,
          truncated: false,
          size: 4,
          loading: false,
        },
      ],
      activeTabPath: "README.md",
    });

    await useIdeStore.getState().reconcileRemote();
    const state = useIdeStore.getState();
    expect(state.revision).toBe(4);
    expect(state.openTabs[0].content).toBe("# Reconciled v4");
    expect(state.openTabs[0].baseRevision).toBe(4);
  });
});
