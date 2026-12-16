import { afterEach, describe, expect, it, vi } from "vitest";
import {
  CandidateApiError,
  deleteCandidate,
  getCandidate,
  getProjectRevision,
  putCandidate,
} from "@/adapters/assistant-candidates-api";

describe("assistant-candidates-api", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("putCandidate and getProjectRevision succeed and throw CandidateApiError on failure", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: true,
        json: async () => ({ id: "c1", digest: "d1", base_revision: "r1" }),
      }),
    );
    expect(
      await putCandidate("p1", { status: "staged", payload: "{}", diagnostics: [] }),
    ).toEqual({ id: "c1", digest: "d1", base_revision: "r1" });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 409,
        json: async () => ({ code: "stale_revision", detail: "Project changed" }),
      }),
    );
    await expect(
      putCandidate("p1", { status: "staged", payload: "{}", diagnostics: [] }),
    ).rejects.toMatchObject({ name: "CandidateApiError", status: 409, code: "stale_revision" });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: true,
        json: async () => ({ revision: "rev-2" }),
      }),
    );
    expect(await getProjectRevision("p1")).toBe("rev-2");

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 500,
        json: async () => {
          throw new Error("bad json");
        },
      }),
    );
    await expect(getProjectRevision("p1")).rejects.toBeInstanceOf(CandidateApiError);
  });

  it("getCandidate returns null on 404 candidate_not_found, returns candidate on 200, and throws otherwise", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: true,
        json: async () => ({ id: "c1", status: "staged" }),
      }),
    );
    expect(await getCandidate("p1")).toEqual({ id: "c1", status: "staged" });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 404,
        json: async () => ({ code: "candidate_not_found" }),
      }),
    );
    expect(await getCandidate("p1")).toBeNull();

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 500,
        json: async () => ({ detail: "Internal error" }),
      }),
    );
    await expect(getCandidate("p1")).rejects.toBeInstanceOf(CandidateApiError);
  });

  it("deleteCandidate ignores 404, sends If-Match when digest is given, and throws on non-404 errors", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce({ ok: true })
      .mockResolvedValueOnce({ ok: false, status: 404 })
      .mockResolvedValueOnce({
        ok: false,
        status: 409,
        json: async () => ({ code: "digest_mismatch" }),
      });
    vi.stubGlobal("fetch", fetchMock);

    await deleteCandidate("p1", "c1", "d1");
    expect(fetchMock).toHaveBeenNthCalledWith(
      1,
      "/api/v1/projects/p1/assistant-candidate/c1",
      expect.objectContaining({
        method: "DELETE",
        headers: { "Content-Type": "application/json", "If-Match": "d1" },
      }),
    );

    await deleteCandidate("p1", "c1");
    await expect(deleteCandidate("p1", "c1")).rejects.toMatchObject({ status: 409, code: "digest_mismatch" });
  });
});
