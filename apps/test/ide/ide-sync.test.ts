import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useIdeStore } from "@/features/ide/state/ide-store";
import type { IdeRevisionMeta, IdeTabState } from "@/features/ide/domain/ide";

interface ServerFile {
  content: string;
  sha256?: string;
  binary?: boolean;
  truncated?: boolean;
}

interface HookSet {
  tree?: (revision: number) => void | Promise<void>;
  file?: (path: string, revision: number) => void | Promise<void>;
  history?: (revision: number) => void | Promise<void>;
  failTree?: boolean;
  failFile?: Record<string, number>;
  failHistory?: boolean;
  onChangeset?: (body: { expectedRevision: number; ops: Array<{ op: string; path: string; oldPath?: string; content?: string }> }) => Response | undefined;
  search?: () => Response;
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function createSourceServer(initial: { revision?: number; files?: Record<string, ServerFile>; history?: IdeRevisionMeta[] }) {
  let revision = initial.revision ?? 1;
  const files = new Map(Object.entries(initial.files ?? {}));
  const history = initial.history ?? [];
  const hooks: HookSet = {};
  const requests: Array<{ url: string; method: string; body?: unknown }> = [];
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    const method = init?.method ?? "GET";
    const parsedUrl = new URL(url, "http://localhost");
    const body = init?.body ? JSON.parse(String(init.body)) : undefined;
    requests.push({ url, method, ...(body !== undefined ? { body } : {}) });

    if (parsedUrl.pathname.endsWith("/files/tree")) {
      await hooks.tree?.(revision);
      if (hooks.failTree) return jsonResponse({ detail: "tree failed" }, 500);
      const entries = [...files.entries()].map(([path, file]) => ({
        path,
        size: file.content.length,
        sha256: file.sha256 ?? `sha-${path}`,
        binary: file.binary ?? false,
      }));
      return jsonResponse({
        projectId: "p",
        revision,
        treeDigest: `d${revision}`,
        fileCount: entries.length,
        totalBytes: entries.reduce((sum, entry) => sum + entry.size, 0),
        files: entries,
      });
    }
    if (parsedUrl.pathname.endsWith("/files/history")) {
      await hooks.history?.(revision);
      if (hooks.failHistory) return jsonResponse({ detail: "history failed" }, 500);
      return jsonResponse({ projectId: "p", revisions: history });
    }
    if (parsedUrl.pathname.endsWith("/files/content")) {
      const path = parsedUrl.searchParams.get("path") ?? "";
      const requestedRevision = Number(parsedUrl.searchParams.get("revision") ?? revision);
      await hooks.file?.(path, requestedRevision);
      const failure = hooks.failFile?.[path];
      if (failure) return jsonResponse({ detail: "file failed" }, failure);
      const file = files.get(path);
      if (!file) return jsonResponse({ detail: "not found" }, 404);
      return jsonResponse({
        path,
        content: file.content,
        binary: file.binary ?? false,
        truncated: file.truncated ?? false,
        size: file.content.length,
        sha256: file.sha256 ?? `sha-${path}`,
        revision: requestedRevision,
      });
    }
    if (parsedUrl.pathname.endsWith("/files/changeset")) {
      const response = hooks.onChangeset?.(body);
      if (response) return response;
      return jsonResponse({ detail: "changeset unavailable" }, 404);
    }
    if (parsedUrl.pathname.endsWith("/files/search")) {
      return hooks.search?.() ?? jsonResponse({ projectId: "p", matches: [] });
    }
    return jsonResponse({ detail: "not found" }, 404);
  });
  vi.stubGlobal("fetch", fetchMock);
  return {
    fetchMock,
    requests,
    hooks,
    files,
    history,
    getRevision: () => revision,
    setRevision: (next: number) => {
      revision = next;
    },
    setFile: (path: string, file: ServerFile | null) => {
      if (file) files.set(path, file);
      else files.delete(path);
    },
    contentRequests: () =>
      requests
        .map((request) => new URL(request.url, "http://localhost"))
        .filter((url) => url.pathname.endsWith("/files/content"))
        .map((url) => ({ path: url.searchParams.get("path"), revision: Number(url.searchParams.get("revision")) })),
  };
}

function baseTab(overrides: Partial<IdeTabState> = {}): IdeTabState {
  return {
    path: "README.md",
    content: "# Saved",
    savedContent: "# Saved",
    baseRevision: 1,
    binary: false,
    truncated: false,
    size: 7,
    sha256: "sha-README.md",
    loading: false,
    error: null,
    conflict: null,
    ...overrides,
  };
}

function seed(overrides: Partial<ReturnType<typeof useIdeStore.getState>> = {}) {
  useIdeStore.setState({
    projectId: "p",
    mode: "highcode",
    revision: 1,
    treeDigest: "d1",
    tree: [{ path: "README.md", size: 7, sha256: "sha-README.md" }],
    openTabs: [baseTab()],
    activeTabPath: "README.md",
    loading: false,
    error: null,
    ...overrides,
  });
}

beforeEach(() => {
  useIdeStore.getState().disposeProject();
});

afterEach(() => {
  useIdeStore.getState().disposeProject();
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("High-Code sync engine", () => {
  it("loads initial project tree and first file at an explicit revision", async () => {
    const server = createSourceServer({
      revision: 3,
      files: { "src/main.ts": { content: "export const x = 1;" }, "README.md": { content: "# Readme" } },
    });

    await useIdeStore.getState().enterProject("p", "highcode");
    await vi.waitFor(() => {
      expect(useIdeStore.getState().openTabs).toHaveLength(1);
      expect(useIdeStore.getState().openTabs[0].loading).toBe(false);
    });

    const state = useIdeStore.getState();
    expect(state.loading).toBe(false);
    expect(state.revision).toBe(3);
    expect(state.treeDigest).toBe("d3");
    expect(state.tree.map((entry) => entry.path)).toEqual(["src/main.ts", "README.md"]);
    expect(state.openTabs[0].path).toBe("src/main.ts");
    expect(state.openTabs[0].baseRevision).toBe(3);
    expect(state.openTabs[0].conflict).toBeNull();
    expect(server.contentRequests()).toContainEqual({ path: "src/main.ts", revision: 3 });
  });

  it("preserves open tabs and active tab when enterProject re-runs for the same project", async () => {
    const server = createSourceServer({
      revision: 2,
      files: {
        "README.md": { content: "# Remote", sha256: "sha-remote" },
        "other.ts": { content: "x", sha256: "sha-other.ts" },
      },
    });
    server.hooks.tree = undefined;
    seed({
      revision: 1,
      openTabs: [
        baseTab({ path: "README.md", content: "# Local dirty", savedContent: "# Saved", sha256: "sha-README.md" }),
        baseTab({ path: "other.ts", content: "x", savedContent: "x", sha256: "sha-other.ts" }),
      ],
      activeTabPath: "other.ts",
      tree: [
        { path: "README.md", size: 7, sha256: "sha-README.md" },
        { path: "other.ts", size: 1, sha256: "sha-other.ts" },
      ],
    });

    await useIdeStore.getState().enterProject("p", "highcode");
    const state = useIdeStore.getState();
    expect(state.openTabs.map((tab) => tab.path)).toEqual(["README.md", "other.ts"]);
    expect(state.activeTabPath).toBe("other.ts");
    expect(state.openTabs[0].content).toBe("# Local dirty");
    expect(state.revision).toBe(2);
  });

  it("fetches files at explicit snapshot revision and keeps tree+tabs unchanged when a file fetch fails, then retries", async () => {
    vi.useFakeTimers();
    const server = createSourceServer({
      revision: 2,
      files: { "README.md": { content: "# Remote v2" } },
    });
    seed({ revision: 1, treeDigest: "d1", openTabs: [baseTab()], activeTabPath: "README.md" });

    let fail = true;
    server.hooks.failFile = { "README.md": 500 };
    server.hooks.file = () => {
      if (fail) server.hooks.failFile = { "README.md": 500 };
      else delete server.hooks.failFile?.["README.md"];
    };
    const promise = useIdeStore.getState().applyProjectHead(
      { projectId: "p", version: 2, revision: 2, treeDigest: "d2", cursor: "", epoch: "e1" },
      "visibility",
    );
    const rejection = expect(promise).rejects.toThrow("file failed");
    await vi.waitFor(() => {
      expect(server.requests.some((request) => request.url.includes("/files/content"))).toBe(true);
    });
    await rejection;
    let state = useIdeStore.getState();
    expect(state.revision).toBe(1);
    expect(state.treeDigest).toBe("d1");
    expect(state.openTabs[0].content).toBe("# Saved");
    expect(server.contentRequests()).toContainEqual({ path: "README.md", revision: 2 });

    fail = false;
    await vi.advanceTimersByTimeAsync(1200);
    await vi.waitFor(() => {
      expect(useIdeStore.getState().revision).toBe(2);
    });
    state = useIdeStore.getState();
    expect(state.treeDigest).toBe("d2");
    expect(state.openTabs[0].content).toBe("# Remote v2");
    expect(state.openTabs[0].savedContent).toBe("# Remote v2");
    expect(state.openTabs[0].baseRevision).toBe(2);
  });

  it("keeps last-known tree when tree fetch fails after a head update and recovers on retry", async () => {
    vi.useFakeTimers();
    const server = createSourceServer({ revision: 2, files: { "README.md": { content: "# Remote v2" } } });
    seed({ revision: 1, treeDigest: "d1", openTabs: [baseTab()] });
    server.hooks.failTree = true;

    const rejection = expect(
      useIdeStore
        .getState()
        .applyProjectHead({ projectId: "p", version: 2, revision: 2, treeDigest: "d2", cursor: "", epoch: "e1" }, "reconnected"),
    ).rejects.toThrow("tree failed");
    await rejection;
    expect(useIdeStore.getState().revision).toBe(1);
    expect(useIdeStore.getState().tree).toEqual([{ path: "README.md", size: 7, sha256: "sha-README.md" }]);

    server.hooks.failTree = false;
    await vi.advanceTimersByTimeAsync(1100);
    await vi.waitFor(() => {
      expect(useIdeStore.getState().revision).toBe(2);
    });
    expect(useIdeStore.getState().openTabs[0].content).toBe("# Remote v2");
  });

  it("recovers a same-revision failure through reconcile even without a revision bump", async () => {
    const server = createSourceServer({ revision: 2, files: { "README.md": { content: "# Remote v2" } } });
    seed({ revision: 2, treeDigest: "d2", openTabs: [baseTab({ content: "# Old", savedContent: "# Old", baseRevision: 2 })] });
    server.hooks.failFile = { "README.md": 503 };

    const failed = useIdeStore.getState().applyProjectHead(
      { projectId: "p", version: 2, revision: 2, treeDigest: "d2", cursor: "", epoch: "e1" },
      "visibility",
    );
    await expect(failed).rejects.toThrow("file failed");
    expect(useIdeStore.getState().revision).toBe(2);

    delete server.hooks.failFile?.["README.md"];
    await useIdeStore.getState().applyProjectHead(
      { projectId: "p", version: 2, revision: 2, treeDigest: "d2", cursor: "", epoch: "e1" },
      "safety",
    );
    expect(useIdeStore.getState().openTabs[0].content).toBe("# Remote v2");
    expect(useIdeStore.getState().openTabs[0].baseRevision).toBe(2);
  });

  it("serializes rapid source updates and applies the trailing union without losing paths", async () => {
    const server = createSourceServer({
      revision: 2,
      files: {
        "a.ts": { content: "a2", sha256: "sha-a2" },
        "b.ts": { content: "b1", sha256: "sha-b1" },
        "c.ts": { content: "c1", sha256: "sha-c1" },
      },
    });
    seed({
      revision: 1,
      treeDigest: "d1",
      openTabs: [
        baseTab({ path: "a.ts", content: "a1", savedContent: "a1", sha256: "sha-a1" }),
        baseTab({ path: "b.ts", content: "b1", savedContent: "b1", sha256: "sha-b1" }),
        baseTab({ path: "c.ts", content: "c1", savedContent: "c1", sha256: "sha-c1" }),
      ],
      activeTabPath: "b.ts",
      tree: [
        { path: "a.ts", size: 2, sha256: "sha-a1" },
        { path: "b.ts", size: 2, sha256: "sha-b1" },
        { path: "c.ts", size: 2, sha256: "sha-c1" },
      ],
    });

    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    let firstFile = true;
    server.hooks.file = async () => {
      if (firstFile) {
        firstFile = false;
        await gate;
      }
    };
    const first = useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 2,
      treeDigest: "d2",
      changedPaths: ["a.ts"],
      broad: false,
    });
    await vi.waitFor(() => {
      expect(server.contentRequests().length).toBeGreaterThan(0);
    });
    server.setRevision(3);
    server.setFile("b.ts", { content: "b3", sha256: "sha-b3" });
    const second = useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 3,
      treeDigest: "d3",
      changedPaths: ["b.ts"],
      broad: false,
    });
    server.setRevision(4);
    server.setFile("c.ts", { content: "c4", sha256: "sha-c4" });
    const third = useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 4,
      treeDigest: "d4",
      changedPaths: ["c.ts"],
      broad: false,
    });
    release();
    await Promise.all([first, second, third]);

    const state = useIdeStore.getState();
    expect(state.revision).toBe(4);
    expect(state.treeDigest).toBe("d4");
    expect(state.openTabs.find((tab) => tab.path === "a.ts")?.content).toBe("a2");
    expect(state.openTabs.find((tab) => tab.path === "b.ts")?.content).toBe("b3");
    expect(state.openTabs.find((tab) => tab.path === "c.ts")?.content).toBe("c4");
    expect(state.activeTabPath).toBe("b.ts");
    // First snapshot fetched a.ts at r2; trailing merged sync fetched the union paths at r4.
    expect(server.contentRequests()).toContainEqual({ path: "a.ts", revision: 2 });
    expect(server.contentRequests()).toContainEqual({ path: "b.ts", revision: 4 });
    expect(server.contentRequests()).toContainEqual({ path: "c.ts", revision: 4 });
  });

  it("keeps dirty content without conflict when remote still matches saved base", async () => {
    createSourceServer({ revision: 2, files: { "README.md": { content: "# Saved", sha256: "sha-README.md" } } });
    seed({
      revision: 1,
      treeDigest: "d1",
      openTabs: [baseTab({ content: "# Local dirty", savedContent: "# Saved", sha256: "sha-README.md" })],
      activeTabPath: "README.md",
    });

    const result = await useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 2,
      treeDigest: "d2",
      changedPaths: ["README.md"],
      broad: false,
    });
    const tab = useIdeStore.getState().openTabs[0];
    expect(result).toBe("synced");
    expect(tab.content).toBe("# Local dirty");
    expect(tab.savedContent).toBe("# Saved");
    expect(tab.conflict).toBeNull();
    expect(tab.baseRevision).toBe(2);
  });

  it("preserves dirty content and records conflict when remote changed or deleted", async () => {
    const server = createSourceServer({
      revision: 2,
      files: { "README.md": { content: "# Remote v2", sha256: "sha-remote-v2" } },
    });
    seed({
      revision: 1,
      treeDigest: "d1",
      openTabs: [baseTab({ path: "README.md", content: "# Local dirty", savedContent: "# Saved", sha256: "sha-README.md" })],
      activeTabPath: "README.md",
    });

    const conflictResult = await useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 2,
      treeDigest: "d2",
      changedPaths: ["README.md"],
      broad: false,
    });
    expect(conflictResult).toBe("conflict");
    let tab = useIdeStore.getState().openTabs[0];
    expect(tab.content).toBe("# Local dirty");
    expect(tab.conflict).toMatchObject({
      remoteRevision: 2,
      remoteContent: "# Remote v2",
      remoteSha256: "sha-remote-v2",
    });

    server.setRevision(3);
    server.setFile("README.md", null);
    const deletedResult = await useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 3,
      treeDigest: "d3",
      changedPaths: ["README.md"],
      broad: false,
    });
    expect(deletedResult).toBe("conflict");
    tab = useIdeStore.getState().openTabs[0];
    expect(tab.content).toBe("# Local dirty");
    expect(tab.conflict).toMatchObject({ remoteRevision: 3, remoteDeleted: true });
  });

  it("updates clean tabs, closes clean deleted tabs compactly, and treats renames honestly with the tree", async () => {
    createSourceServer({
      revision: 2,
      files: { "a.ts": { content: "a2" }, "b.ts": { content: "b1" } },
    });
    seed({
      revision: 1,
      treeDigest: "d1",
      openTabs: [
        baseTab({ path: "a.ts", content: "a1", savedContent: "a1", sha256: "sha-a.ts" }),
        baseTab({ path: "renamed.ts", content: "old", savedContent: "old", sha256: "sha-renamed.ts" }),
        baseTab({ path: "b.ts", content: "b1", savedContent: "b1", sha256: "sha-b.ts" }),
      ],
      activeTabPath: "renamed.ts",
      tree: [
        { path: "a.ts", size: 2, sha256: "sha-a.ts" },
        { path: "renamed.ts", size: 3, sha256: "sha-renamed.ts" },
        { path: "b.ts", size: 2, sha256: "sha-b.ts" },
      ],
    });

    const result = await useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 2,
      treeDigest: "d2",
      changedPaths: ["a.ts", "renamed.ts", "new-name.ts"],
      broad: false,
    });
    expect(result).toBe("synced");
    const state = useIdeStore.getState();
    expect(state.openTabs.map((tab) => tab.path)).toEqual(["a.ts", "b.ts"]);
    expect(state.openTabs[0].content).toBe("a2");
    expect(state.openTabs[0].baseRevision).toBe(2);
    expect(state.openTabs[1].content).toBe("b1");
    expect(state.activeTabPath).toBe("b.ts");
    expect(state.tree.map((entry) => entry.path)).toEqual(["a.ts", "b.ts"]);
    expect(state.bannerMessage).toContain("renamed.ts");
    expect(useIdeStore.getState().openTabs.some((tab) => tab.path === "renamed.ts")).toBe(false);
  });

  it("preserves edits typed while file fetches are in flight and keeps unaffected tabs intact", async () => {
    const server = createSourceServer({
      revision: 2,
      files: {
        "README.md": { content: "# Remote v2", sha256: "sha-remote-v2" },
        "other.ts": { content: "other remote" },
      },
    });
    seed({
      revision: 1,
      treeDigest: "d1",
      openTabs: [
        baseTab(),
        baseTab({ path: "other.ts", content: "other local saved", savedContent: "other local saved", sha256: "sha-other.ts" }),
      ],
      activeTabPath: "other.ts",
      tree: [
        { path: "README.md", size: 7, sha256: "sha-README.md" },
        { path: "other.ts", size: 17, sha256: "sha-other.ts" },
      ],
    });
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.hooks.file = async () => {
      await gate;
    };
    const pending = useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 2,
      treeDigest: "d2",
      changedPaths: ["README.md"],
      broad: false,
    });
    await vi.waitFor(() => {
      expect(server.contentRequests().length).toBe(1);
    });
    useIdeStore.getState().updateDraft("README.md", "# Typed during fetch");
    release();
    await pending;

    const state = useIdeStore.getState();
    const readme = state.openTabs.find((tab) => tab.path === "README.md")!;
    expect(readme.content).toBe("# Typed during fetch");
    expect(readme.conflict).toMatchObject({ remoteRevision: 2, remoteContent: "# Remote v2" });
    expect(state.openTabs.find((tab) => tab.path === "other.ts")?.content).toBe("other local saved");
    expect(state.activeTabPath).toBe("other.ts");
    expect(server.contentRequests()).toEqual([{ path: "README.md", revision: 2 }]);
  });

  it("does not false-conflict or loop on own save acknowledgment events", async () => {
    const server = createSourceServer({
      revision: 1,
      files: { "README.md": { content: "# Saved", sha256: "sha-old" } },
    });
    server.hooks.onChangeset = () => {
      server.setRevision(2);
      server.setFile("README.md", { content: "# New local", sha256: "sha-new" });
      return jsonResponse({
        revision: 2,
        treeDigest: "d2",
        message: "Update README.md",
        fileCount: 1,
        totalBytes: 11,
        committedAt: new Date().toISOString(),
      });
    };
    seed({
      revision: 1,
      treeDigest: "d1",
      openTabs: [baseTab({ content: "# New local", savedContent: "# Saved", sha256: "sha-old" })],
      activeTabPath: "README.md",
    });

    expect(await useIdeStore.getState().saveTab("README.md")).toBe(true);
    let tab = useIdeStore.getState().openTabs[0];
    expect(tab.savedContent).toBe("# New local");
    expect(tab.baseRevision).toBe(2);
    expect(tab.conflict).toBeNull();
    const requestsAfterSave = server.requests.length;
    await useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 2,
      treeDigest: "d2",
      changedPaths: ["README.md"],
      broad: false,
    });
    tab = useIdeStore.getState().openTabs[0];
    expect(tab.conflict).toBeNull();
    expect(tab.content).toBe("# New local");
    expect(useIdeStore.getState().revision).toBe(2);
    expect(server.requests.length).toBe(requestsAfterSave);

    // Even if an event lands before the save handler updates state, equal remote/local content
    // adopts the saved baseline rather than creating a false conflict.
    seed({
      revision: 1,
      treeDigest: "d1",
      openTabs: [baseTab({ content: "# Newer local", savedContent: "# Old base", baseRevision: 1, sha256: "sha-old" })],
      activeTabPath: "README.md",
    });
    server.setFile("README.md", { content: "# Newer local", sha256: "sha-newer" });
    await useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 2,
      treeDigest: "d2",
      changedPaths: ["README.md"],
      broad: false,
    });
    tab = useIdeStore.getState().openTabs[0];
    expect(tab.content).toBe("# Newer local");
    expect(tab.savedContent).toBe("# Newer local");
    expect(tab.conflict).toBeNull();
  });

  it("refreshes history only while the history tab is visible and rejects failures", async () => {
    const server = createSourceServer({ revision: 2, files: { "README.md": { content: "# Saved" } } });
    seed({ revision: 1, treeDigest: "d1", openTabs: [baseTab()], sidebarTab: "explorer" });
    await useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 2,
      treeDigest: "d2",
      changedPaths: ["README.md"],
      broad: false,
    });
    expect(server.requests.some((request) => request.url.endsWith("/files/history"))).toBe(false);

    server.setRevision(3);
    server.hooks.failHistory = true;
    seed({
      revision: 2,
      treeDigest: "d2",
      openTabs: [baseTab({ content: "# Saved", savedContent: "# Saved", baseRevision: 2 })],
      sidebarTab: "history",
    });
    await expect(
      useIdeStore.getState().applySourceBatch({
        projectId: "p",
        revision: 3,
        treeDigest: "d3",
        changedPaths: ["README.md"],
        broad: false,
      }),
    ).rejects.toThrow("history failed");
    expect(useIdeStore.getState().revision).toBe(2);

    server.hooks.failHistory = false;
    server.history.push({
      revision: 3,
      treeDigest: "d3",
      message: "r3",
      fileCount: 1,
      totalBytes: 7,
      committedAt: new Date().toISOString(),
    });
    await useIdeStore.getState().reconcileRemote();
    expect(useIdeStore.getState().revision).toBe(3);
    expect(useIdeStore.getState().history).toHaveLength(1);
  });

  it("invalidates search results on snapshot change and refreshes them when search is visible", async () => {
    const server = createSourceServer({ revision: 2, files: { "README.md": { content: "# Saved" } } });
    server.hooks.search = () =>
      jsonResponse({
        projectId: "p",
        matches: [{ path: "README.md", line: 1, column: 1, preview: "# Saved" }],
      });
    seed({
      revision: 1,
      treeDigest: "d1",
      openTabs: [baseTab()],
      sidebarTab: "explorer",
      searchQuery: "saved",
      searchResults: [{ path: "old.ts", line: 1, column: 1, preview: "old" }],
    });
    await useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 2,
      treeDigest: "d2",
      changedPaths: ["README.md"],
      broad: false,
    });
    expect(useIdeStore.getState().searchResults).toEqual([]);
    expect(server.requests.some((request) => request.url.includes("/files/search"))).toBe(false);

    server.setRevision(3);
    useIdeStore.setState({ sidebarTab: "search", searchQuery: "saved", revision: 2, treeDigest: "d2" });
    await useIdeStore.getState().applySourceBatch({
      projectId: "p",
      revision: 3,
      treeDigest: "d3",
      changedPaths: ["README.md"],
      broad: false,
    });
    await vi.waitFor(() => {
      expect(useIdeStore.getState().searchResults).toHaveLength(1);
    });
    expect(useIdeStore.getState().searchResults[0].path).toBe("README.md");
  });

  it("ignores stale responses from a previous project after switching projects", async () => {
    const server = createSourceServer({
      revision: 2,
      files: { "README.md": { content: "# Remote v2" } },
    });
    seed({ revision: 1, treeDigest: "d1", openTabs: [baseTab()], activeTabPath: "README.md" });
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.hooks.tree = async () => {
      await gate;
    };
    const pendingA = useIdeStore.getState().applyProjectHead(
      { projectId: "p", version: 2, revision: 2, treeDigest: "d2", cursor: "", epoch: "e1" },
      "visibility",
    );
    await vi.waitFor(() => {
      expect(server.requests.some((request) => request.url.includes("/files/tree"))).toBe(true);
    });

    // Switch to another project: queue resets and old result must be ignored.
    server.hooks.tree = undefined;
    const pendingB = useIdeStore.getState().enterProject("other", "highcode");
    server.setRevision(5);
    server.setFile("README.md", { content: "# Other v5" });
    release();
    await Promise.all([pendingA, pendingB]);

    await vi.waitFor(() => {
      expect(useIdeStore.getState().openTabs[0]?.loading).toBe(false);
    });
    const state = useIdeStore.getState();
    expect(state.projectId).toBe("other");
    expect(state.revision).toBe(5);
    expect(state.openTabs[0]?.content).toBe("# Other v5");
  });
});
