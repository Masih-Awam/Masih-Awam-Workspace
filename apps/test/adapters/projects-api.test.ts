import { afterEach, describe, expect, it, vi } from "vitest";
import {
  createProjectRequest,
  deleteProjectRequest,
  fetchProjects,
  saveProjectRequest,
} from "../../src/adapters/projects-api";
import type { Project } from "../../src/domain/project";

const sample: Project = {
  id: "proj-1",
  name: "Invoice Portal",
  description: "React app",
  kind: "frontend",
  stackId: "react",
  colorId: "amber",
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
});
