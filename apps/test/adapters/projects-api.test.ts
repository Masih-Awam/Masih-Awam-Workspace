import { afterEach, describe, expect, it, vi } from "vitest";
import {
  createProjectRequest,
  deleteProjectRequest,
  fetchProject,
  fetchProjectHead,
  fetchProjects,
  parseETagVersion,
  saveProjectRequest,
  subscribeProjectEvents,
} from "../../src/adapters/projects-api";
import type { Project } from "../../src/domain/project";

const sample: Project = {
  id: "proj-1",
  name: "Invoice Portal",
  description: "React app",
  kind: "frontend",
  stackId: "react",
  colorId: "amber",
  authoringMode: "lowcode",
  updatedAt: 1000,
  elements: [],
};

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("projects API adapter", () => {
  it("lists projects without caching", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify([sample]), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);

    const res = await fetchProjects();
    expect(res).toEqual({ ok: true, projects: [sample] });
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/projects", { cache: "no-store" });
  });

  it("parses strong and weak ETag versions", () => {
    expect(parseETagVersion('"v3"')).toBe(3);
    expect(parseETagVersion('W/"v12"')).toBe(12);
    expect(parseETagVersion(' "v1" ')).toBe(1);
    expect(parseETagVersion('"v0"')).toBeUndefined();
    expect(parseETagVersion('"abc"')).toBeUndefined();
    expect(parseETagVersion(null)).toBeUndefined();
  });

  it("fetches a single project and applies ETag version when missing from body", async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(
      new Response(JSON.stringify(sample), {
        status: 200,
        headers: { ETag: '"v5"' },
      }),
    );
    vi.stubGlobal("fetch", fetchMock);

    const res = await fetchProject("proj-1");
    expect(res).toEqual({ ok: true, project: { ...sample, version: 5 } });
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/projects/proj-1", { cache: "no-store" });
  });

  it("creates, saves, and deletes projects with JSON headers", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify(sample), { status: 201 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ ...sample, name: "Renamed" }), { status: 200 }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);

    expect(await createProjectRequest(sample)).toEqual({ ok: true, project: sample });
    expect(await saveProjectRequest({ ...sample, name: "Renamed" })).toEqual({
      ok: true,
      project: { ...sample, name: "Renamed" },
    });
    expect(await deleteProjectRequest("proj-1")).toEqual({ ok: true });

    expect(fetchMock).toHaveBeenNthCalledWith(1, "/api/v1/projects", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(sample),
    });
    expect(fetchMock).toHaveBeenNthCalledWith(2, "/api/v1/projects/proj-1", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ ...sample, name: "Renamed" }),
    });
    expect(fetchMock).toHaveBeenNthCalledWith(3, "/api/v1/projects/proj-1", {
      method: "DELETE",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    });
  });

  it("sends If-Match header and parses 409 version_conflict with currentVersion", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ ...sample, version: 2 }), {
          status: 200,
          headers: { ETag: '"v3"' },
        }),
      )
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            code: "version_conflict",
            error: "version_conflict",
            currentVersion: 4,
          }),
          { status: 409 },
        ),
      );
    vi.stubGlobal("fetch", fetchMock);

    const ok = await saveProjectRequest(sample, 2);
    expect(ok).toEqual({ ok: true, project: { ...sample, version: 3 } });
    expect(fetchMock).toHaveBeenNthCalledWith(1, "/api/v1/projects/proj-1", {
      method: "PUT",
      headers: { "Content-Type": "application/json", "If-Match": '"v2"' },
      body: JSON.stringify(sample),
    });

    const conflict = await saveProjectRequest(sample, 2);
    expect(conflict).toEqual({
      ok: false,
      message: "This project was updated elsewhere. Reload the latest version or overwrite to resolve the conflict.",
      status: 409,
      code: "version_conflict",
      conflict: true,
      currentVersion: 4,
    });
  });

  it("fetches and validates the authoritative project sync head", async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          projectId: "proj-1",
          version: 5,
          revision: 9,
          treeDigest: "digest-9",
          cursor: "cursor-9",
          epoch: "epoch-1",
        }),
        { status: 200 },
      ),
    );
    vi.stubGlobal("fetch", fetchMock);

    const ok = await fetchProjectHead("proj 1");
    expect(ok).toEqual({
      ok: true,
      head: {
        projectId: "proj-1",
        version: 5,
        revision: 9,
        treeDigest: "digest-9",
        cursor: "cursor-9",
        epoch: "epoch-1",
      },
    });
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/projects/proj%201/head", {
      cache: "no-store",
      signal: undefined,
    });

    // Missing required numeric fields and malformed JSON fail closed.
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(new Response(JSON.stringify({ projectId: "proj-1" }), { status: 200 }))
        .mockResolvedValueOnce(new Response("not-json", { status: 200 }))
        .mockRejectedValueOnce(new Error("offline")),
    );
    expect((await fetchProjectHead("proj-1")).ok).toBe(false);
    expect((await fetchProjectHead("proj-1")).ok).toBe(false);
    expect((await fetchProjectHead("proj-1")).ok).toBe(false);

    // 401/403 are marked unauthorized so the coordinator can stop auto-retry.
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(new Response(JSON.stringify({ code: "unauthorized" }), { status: 401 }))
        .mockResolvedValueOnce(new Response(JSON.stringify({ error: "forbidden" }), { status: 403 })),
    );
    const unauthorized = await fetchProjectHead("proj-1");
    expect(unauthorized).toMatchObject({ ok: false, status: 401, unauthorized: true });
    const forbidden = await fetchProjectHead("proj-1");
    expect(forbidden).toMatchObject({ ok: false, status: 403, unauthorized: true });
  });

  it("subscribes to project SSE events and cleans up on unsubscribe", () => {
    const listeners = new Map<string, (event: Event) => void>();
    const close = vi.fn();
    let capturedUrl = "";
    class FakeEventSource {
      constructor(url: string) {
        capturedUrl = url;
      }
      addEventListener(type: string, listener: (event: Event) => void) {
        listeners.set(type, listener);
      }
      removeEventListener(type: string) {
        listeners.delete(type);
      }
      close() {
        close();
      }
    }
    vi.stubGlobal("EventSource", FakeEventSource);

    const onUpdated = vi.fn();
    const onSourceUpdated = vi.fn();
    const onDeleted = vi.fn();
    const onError = vi.fn();
    const unsubscribe = subscribeProjectEvents("proj 1", { onUpdated, onSourceUpdated, onDeleted, onError });

    expect(capturedUrl).toBe("/api/v1/projects/proj%201/events");
    listeners.get("project.updated")?.({ data: JSON.stringify({ version: 7 }) } as MessageEvent<string>);
    listeners.get("connected")?.({ data: JSON.stringify({ projectId: "proj-1", version: 8 }) } as MessageEvent<string>);
    listeners.get("project.updated")?.({ data: "not-json" } as MessageEvent<string>);
    listeners.get("source.updated")?.({
      data: JSON.stringify({ revision: 4, treeDigest: "d4", changedPaths: ["a.ts"], source: "http" }),
    } as MessageEvent<string>);
    listeners.get("project.deleted")?.(new Event("project.deleted"));
    listeners.get("error")?.(new Event("error"));

    expect(onUpdated).toHaveBeenCalledTimes(2);
    expect(onUpdated).toHaveBeenNthCalledWith(1, 7);
    expect(onUpdated).toHaveBeenNthCalledWith(2, 8);
    expect(onSourceUpdated).toHaveBeenCalledWith({
      revision: 4,
      source: "http",
      changedPaths: ["a.ts"],
      treeDigest: "d4",
    });
    expect(onDeleted).toHaveBeenCalledTimes(1);
    expect(onError).toHaveBeenCalledTimes(1);

    unsubscribe();
    expect(close).toHaveBeenCalledTimes(1);
    expect(listeners.size).toBe(0);
  });

  it("maps error responses and network failures", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(new Response(JSON.stringify({ error: "unsupported_stack" }), { status: 400 }))
        .mockRejectedValueOnce(new Error("offline")),
    );

    const bad = await createProjectRequest(sample);
    expect(bad.ok).toBe(false);
    if (!bad.ok) expect(bad.message).toContain("not available");

    const net = await fetchProjects();
    expect(net.ok).toBe(false);

    // Invalid JSON error body & network failures on create/save/delete
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(new Response("not-json", { status: 500 }))
        .mockRejectedValueOnce(new Error("offline"))
        .mockRejectedValueOnce(new Error("offline"))
        .mockRejectedValueOnce(new Error("offline")),
    );
    expect((await createProjectRequest(sample)).ok).toBe(false);
    expect((await createProjectRequest(sample)).ok).toBe(false);
    expect((await saveProjectRequest(sample)).ok).toBe(false);
    expect((await deleteProjectRequest("proj-1")).ok).toBe(false);

    // Non-ok responses and unparseable saved project responses
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(new Response(JSON.stringify({}), { status: 500 }))
        .mockResolvedValueOnce(new Response(JSON.stringify(null), { status: 200 }))
        .mockResolvedValueOnce(new Response(JSON.stringify({ error: "conflict" }), { status: 409 }))
        .mockResolvedValueOnce(new Response(JSON.stringify(null), { status: 200 }))
        .mockResolvedValueOnce(new Response(JSON.stringify({ error: "forbidden" }), { status: 403 })),
    );
    expect((await fetchProjects()).ok).toBe(false);
    expect((await createProjectRequest(sample)).ok).toBe(false);
    expect((await saveProjectRequest(sample)).ok).toBe(false);
    expect((await saveProjectRequest(sample)).ok).toBe(false);
    expect((await deleteProjectRequest("proj-1")).ok).toBe(false);
  });

  it("surfaces safe field details for project validation errors", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(new Response(JSON.stringify({
      code: "validation_error",
      errors: [
        { pointer: "/elements/0/name", detail: "Name conflicts with an existing element.", code: "duplicate_name" },
        { pointer: "/elements/1/edges/0/port", detail: "Unknown source port.", code: "invalid_edge_port" },
      ],
    }), { status: 422 })));

    const result = await saveProjectRequest(sample, 3);
    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.status).toBe(422);
    expect(result.code).toBe("validation_error");
    expect(result.message).toContain("/elements/0/name — Name conflicts with an existing element.");
    expect(result.message).toContain("/elements/1/edges/0/port — Unknown source port.");
    expect(result.message).not.toContain("Cannot reach the backend");
  });
});
