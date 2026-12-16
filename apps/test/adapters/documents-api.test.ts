import { afterEach, describe, expect, it, vi } from "vitest";
import { DocumentApiError, deleteDocument, getDocument, listDocuments, saveDocument } from "../../src/adapters/documents-api";

function answer(status: number, body?: unknown) {
  return vi.fn().mockResolvedValue({ ok: status >= 200 && status < 300, status, json: () => (body === undefined ? Promise.reject(new Error("no body")) : Promise.resolve(body)) });
}

afterEach(() => vi.unstubAllGlobals());

describe("the document library API", () => {
  it("lists with the filters in the query, and without a query when there are none", async () => {
    const fetchMock = answer(200, []);
    vi.stubGlobal("fetch", fetchMock);
    await listDocuments();
    await listDocuments({ project: "p 1", conversation: "c1", kind: "research" });
    expect((fetchMock.mock.calls[0] as [string])[0]).toBe("/api/v1/documents");
    expect((fetchMock.mock.calls[1] as [string])[0]).toBe("/api/v1/documents?project=p+1&conversation=c1&kind=research");
  });

  it("reads one by an escaped id", async () => {
    const fetchMock = answer(200, { id: "x", content: "# T" });
    vi.stubGlobal("fetch", fetchMock);
    await getDocument("../x");
    expect((fetchMock.mock.calls[0] as [string])[0]).toBe("/api/v1/documents/..%2Fx");
  });

  it("saves with PUT and the JSON body", async () => {
    const fetchMock = answer(200, { id: "d1" });
    vi.stubGlobal("fetch", fetchMock);
    await saveDocument({ kind: "research", name: "research.md", mime_type: "text/markdown", content: "# T", message_id: "m1" });
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/documents");
    expect(init.method).toBe("PUT");
    expect(init.headers).toEqual({ "Content-Type": "application/json" });
    expect(JSON.parse(init.body as string)).toMatchObject({ kind: "research", message_id: "m1" });
  });

  it("carries the server's problem code so a full library can be told from a failure", async () => {
    vi.stubGlobal("fetch", answer(409, { code: "library_full", detail: "The library is full." }));
    const error = await saveDocument({ kind: "research", name: "research.md", mime_type: "text/markdown", content: "# T" }).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(DocumentApiError);
    expect(error).toMatchObject({ status: 409, code: "library_full", message: "The library is full." });
  });

  it("treats deleting something already gone as done, and anything else as a failure", async () => {
    vi.stubGlobal("fetch", answer(404, { code: "document_not_found" }));
    await expect(deleteDocument("gone")).resolves.toBeUndefined();
    vi.stubGlobal("fetch", answer(500, { detail: "boom" }));
    await expect(deleteDocument("x")).rejects.toBeInstanceOf(DocumentApiError);
  });

  it("handles getDocument and error branches for list/get/non-object JSON", async () => {
    vi.stubGlobal("fetch", answer(200, { id: "d1", name: "Spec", text: "hi" }));
    expect((await getDocument("d1")).id).toBe("d1");

    vi.stubGlobal("fetch", answer(500, "not-an-object"));
    await expect(listDocuments()).rejects.toBeInstanceOf(DocumentApiError);

    vi.stubGlobal("fetch", answer(404, { code: "not_found" }));
    await expect(getDocument("missing")).rejects.toBeInstanceOf(DocumentApiError);

    vi.stubGlobal("fetch", answer(500));
    await expect(getDocument("bad-json")).rejects.toBeInstanceOf(DocumentApiError);
  });
});
