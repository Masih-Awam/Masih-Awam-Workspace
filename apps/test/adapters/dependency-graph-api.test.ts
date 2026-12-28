import { afterEach, describe, expect, it, vi } from "vitest";
import {
  getDependencyDiffApi,
  getDependencyExplainApi,
  getDependencyGraphApi,
  getDependencySummaryApi,
  startDependencyAuditApi,
} from "../../src/adapters/dependencies-graph-api";
import { useDependencyStore } from "../../src/store/dependency-store";

afterEach(() => {
  vi.unstubAllGlobals();
  useDependencyStore.getState().reset();
});

describe("dependency graph API adapter and store lifecycle", () => {
  it("builds bounded graph/explain/diff requests and explicit audit consent POST", async () => {
    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      if (String(url).includes("/audits")) {
        return new Response(JSON.stringify({ id: "aud-1", status: "scanning", revision: 3, findings: [] }), { status: 202 });
      }
      return new Response(JSON.stringify({ ok: true, url: String(url), method: init?.method ?? "GET" }), { status: 200 });
    });
    vi.stubGlobal("fetch", fetchMock);
    await getDependencySummaryApi("p 1", { revision: 3, rootId: "npm:.", filter: "findings", query: "lod ash", cursor: 200 });
    await getDependencyGraphApi("p1", { revision: 3, rootId: "npm:.", nodeId: "n1", depth: 2, cursor: 4 });
    await getDependencyExplainApi("p1", "n/1", 3);
    await getDependencyDiffApi("p1", 2, 3, "npm:.");
    await startDependencyAuditApi("p1", { revision: 3, rootId: "npm:.", confirm: true, coordinates: [{ ecosystem: "npm", name: "lodash", version: "4.17.20" }] });

    const urls = fetchMock.mock.calls.map((c) => String(c[0]));
    expect(urls[0]).toContain("/api/v1/projects/p%201/dependencies?");
    expect(urls[0]).toContain("revision=3");
    expect(urls[0]).toContain("rootId=npm%3A.");
    expect(urls[0]).toContain("filter=findings");
    expect(urls[0]).toContain("q=lod+ash");
    expect(urls[0]).toContain("cursor=200");
    expect(urls[1]).toContain("/dependencies/graph?");
    expect(urls[1]).toContain("nodeId=n1");
    expect(urls[1]).toContain("depth=2");
    expect(urls[2]).toContain("/dependencies/explain?");
    expect(urls[2]).toContain("nodeId=n%2F1");
    expect(urls[3]).toContain("/dependencies/diff?");
    expect(urls[3]).toContain("from=2");
    expect(urls[3]).toContain("to=3");
    const auditCall = fetchMock.mock.calls[4];
    const body = JSON.parse(String((auditCall[1] as RequestInit).body));
    expect(body).toMatchObject({ revision: 3, rootId: "npm:.", confirm: true });
    expect((auditCall[1] as RequestInit).method).toBe("POST");
  });

  it("aborts in-flight reads on cancel and isolates project switches", async () => {
    let capturedSignal: AbortSignal | undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn((_url: string, init?: RequestInit) => {
        capturedSignal = init?.signal ?? undefined;
        return new Promise<Response>(() => {
          // Never resolves; simulates a pending read.
        });
      }),
    );
    const pending = useDependencyStore.getState().loadSummary("project-a", 3, { force: true });
    expect(useDependencyStore.getState().projectId).toBe("project-a");
    expect(useDependencyStore.getState().summaryLoading).toBe(true);
    useDependencyStore.getState().cancelReads();
    expect(capturedSignal?.aborted).toBe(true);
    expect(useDependencyStore.getState().summaryLoading).toBe(false);
    useDependencyStore.getState().selectNode("node-1");
    expect(useDependencyStore.getState().selectedNodeId).toBe("node-1");
    useDependencyStore.getState().reset();
    expect(useDependencyStore.getState().projectId).toBeNull();
    expect(useDependencyStore.getState().selectedNodeId).toBeNull();
    void pending;
  });
});
