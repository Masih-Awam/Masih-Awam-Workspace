import { afterEach, describe, expect, it, vi } from "vitest";
import { assetPreviewUrl, deleteProjectAsset, uploadProjectAsset } from "../../src/adapters/assets-api";

afterEach(() => {
  vi.unstubAllGlobals();
});

const answer = (status: number, body: unknown) => vi.fn(async () => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } }));

describe("uploading an asset", () => {
  it("says which limit a file went over, as the server reports it", async () => {
    vi.stubGlobal("fetch", answer(413, { message: "asset file exceeds 64 MiB limit" }));
    expect(await uploadProjectAsset("p-1", new Blob(["x"]), "hero.mp4")).toEqual({ ok: false, message: "Asset file exceeds the 64 MiB upload limit." });
    vi.stubGlobal("fetch", answer(413, { detail: "asset file exceeds 15 MiB limit" }));
    expect(await uploadProjectAsset("p-1", new Blob(["x"]), "big.png")).toEqual({ ok: false, message: "Asset file exceeds the 15 MiB upload limit." });
  });

  it("still gives a clear message when the server names no limit", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response("too big", { status: 413 })));
    expect(await uploadProjectAsset("p-1", new Blob(["x"]), "big.png")).toEqual({ ok: false, message: "Asset file exceeds the upload limit." });
  });

  it("returns the stored asset on success", async () => {
    const meta = { storageKey: "u-hero.mp4", fileName: "hero.mp4", mimeType: "video/mp4", size: 10, url: "/api/v1/projects/p-1/assets/u-hero.mp4" };
    vi.stubGlobal("fetch", answer(201, meta));
    expect(await uploadProjectAsset("p-1", new Blob(["x"]), "hero.mp4")).toEqual({ ok: true, asset: meta });
  });

  it("explains a refused type", async () => {
    vi.stubGlobal("fetch", answer(415, { message: "Unsupported asset file type." }));
    expect(await uploadProjectAsset("p-1", new Blob(["x"]), "a.avi")).toEqual({ ok: false, message: "Unsupported asset file type." });
  });
});

// A file over 2 MB goes in pieces. The fake server below keeps what it was sent, as the real one does.
const MB = 1024 * 1024;
const CHUNK = 2 * MB;

type Hooks = {
  /** Answer a piece with this status instead of taking it (once per entry). */
  failures?: Array<"drop" | 500 | 409 | 415>;
  /** Lose the answer of a piece the server did take. */
  loseAnswerOf?: number;
};

function fakeServer(size: number, hooks: Hooks = {}) {
  const calls: string[] = [];
  let have = 0;
  const failures = [...(hooks.failures ?? [])];
  let lost = false;
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    const method = init?.method ?? "GET";
    calls.push(`${method} ${url.split("/assets")[1] ?? url}`);
    if (method === "POST") {
      return new Response(JSON.stringify({ id: "up-1", offset: 0, size, chunkSize: CHUNK }), { status: 201, headers: { "Content-Type": "application/json" } });
    }
    if (method === "HEAD") return new Response(null, { status: 204, headers: { "Upload-Offset": String(have) } });
    if (method === "DELETE") return new Response(null, { status: 204 });
    // PATCH
    const offset = Number((init?.headers as Record<string, string>)["Upload-Offset"]);
    const failure = failures.shift();
    if (failure === "drop") throw new TypeError("network down");
    if (failure === 500) return new Response("boom", { status: 500 });
    if (failure === 415) return new Response(JSON.stringify({ message: "Unsupported asset file type." }), { status: 415 });
    if (offset !== have) return new Response(null, { status: 409, headers: { "Upload-Offset": String(have) } });
    const length = (init?.body as Blob).size;
    have += length;
    if (hooks.loseAnswerOf === offset && !lost) {
      lost = true;
      throw new TypeError("the answer was lost");
    }
    if (have >= size) {
      return new Response(JSON.stringify({ storageKey: "u-v.mp4", fileName: "v.mp4", mimeType: "video/mp4", size, url: "/api/v1/projects/p-1/assets/u-v.mp4" }), {
        status: 201,
        headers: { "Content-Type": "application/json", "Upload-Offset": String(have) },
      });
    }
    return new Response(null, { status: 204, headers: { "Upload-Offset": String(have) } });
  });
  return { fetchMock, calls, received: () => have };
}

const video = (bytes: number) => new File([new Uint8Array(bytes)], "v.mp4", { type: "video/mp4" });
const fast = { retryDelayMs: () => 0 };

describe("uploading a larger file in pieces", () => {
  it("sends a file over 2 MB in pieces of the size the server names, and reports progress", async () => {
    const server = fakeServer(5 * MB);
    vi.stubGlobal("fetch", server.fetchMock);
    const progress: number[] = [];
    const result = await uploadProjectAsset("p-1", video(5 * MB), "v.mp4", { ...fast, onProgress: (p) => progress.push(p) });
    expect(result).toMatchObject({ ok: true, asset: { storageKey: "u-v.mp4", mimeType: "video/mp4" } });
    expect(server.received()).toBe(5 * MB);
    expect(server.calls.filter((c) => c.startsWith("PATCH"))).toHaveLength(3);
    expect(progress[0]).toBe(0);
    expect(progress.at(-1)).toBe(1);
    expect([...progress]).toEqual([...progress].sort((a, b) => a - b));
  });

  it("keeps a small file in one request", async () => {
    const fetchMock = vi.fn(async (..._args: unknown[]) => new Response(JSON.stringify({ storageKey: "k", fileName: "a.png", mimeType: "image/png", size: 10, url: "/x" }), { status: 201 }));
    vi.stubGlobal("fetch", fetchMock);
    const result = await uploadProjectAsset("p-1", new File([new Uint8Array(1000)], "a.png", { type: "image/png" }), "a.png");
    expect(result.ok).toBe(true);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(String(fetchMock.mock.calls[0]![0])).toMatch(/\/assets$/);
  });

  it("sends a piece again when the connection drops or the server fails, and then goes on", async () => {
    const server = fakeServer(5 * MB, { failures: ["drop", 500] });
    vi.stubGlobal("fetch", server.fetchMock);
    const result = await uploadProjectAsset("p-1", video(5 * MB), "v.mp4", fast);
    expect(result.ok).toBe(true);
    expect(server.received()).toBe(5 * MB);
    // After each failure it asked the server where it was.
    expect(server.calls.filter((c) => c.startsWith("HEAD")).length).toBeGreaterThanOrEqual(2);
  });

  it("does not write a piece twice when only the answer was lost", async () => {
    const server = fakeServer(5 * MB, { loseAnswerOf: CHUNK });
    vi.stubGlobal("fetch", server.fetchMock);
    const result = await uploadProjectAsset("p-1", video(5 * MB), "v.mp4", fast);
    expect(result.ok).toBe(true);
    expect(server.received()).toBe(5 * MB); // exactly the file, no byte twice
  });

  it("continues from the offset the server names when it answers 409", async () => {
    const server = fakeServer(5 * MB, { failures: [409] });
    vi.stubGlobal("fetch", server.fetchMock);
    const result = await uploadProjectAsset("p-1", video(5 * MB), "v.mp4", fast);
    expect(result.ok).toBe(true);
    expect(server.received()).toBe(5 * MB);
  });

  it("gives up with a clear message after a few failed attempts, and says how far it got", async () => {
    const server = fakeServer(5 * MB, { failures: [500, 500, 500, 500, 500, 500] });
    vi.stubGlobal("fetch", server.fetchMock);
    const result = await uploadProjectAsset("p-1", video(5 * MB), "v.mp4", fast);
    expect(result).toEqual({ ok: false, message: "The upload was interrupted at 0%. Check the connection and try again." });
  });

  it("stops at once for a refusal that will not change, and cancels the upload", async () => {
    const server = fakeServer(5 * MB, { failures: [415] });
    vi.stubGlobal("fetch", server.fetchMock);
    const result = await uploadProjectAsset("p-1", video(5 * MB), "v.mp4", fast);
    expect(result).toEqual({ ok: false, message: "Unsupported asset file type." });
    expect(server.calls.some((c) => c.startsWith("DELETE"))).toBe(true);
    expect(server.calls.filter((c) => c.startsWith("PATCH"))).toHaveLength(1);
  });

  it("says which limit a file is over when the upload cannot start", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ detail: "asset file exceeds 50 MiB limit" }), { status: 413 })));
    expect(await uploadProjectAsset("p-1", video(3 * MB), "v.mp4", fast)).toEqual({ ok: false, message: "Asset file exceeds the 50 MiB upload limit." });
  });

  it("handles deleteProjectAsset, assetPreviewUrl, and network catch in uploadProjectAsset", async () => {
    await deleteProjectAsset("p-1", "");
    const fetchMock = vi.fn().mockRejectedValueOnce(new Error("offline"));
    vi.stubGlobal("fetch", fetchMock);
    await expect(deleteProjectAsset("p-1", "logo.png")).resolves.toBeUndefined();

    expect(assetPreviewUrl("p-1", undefined)).toBe("");
    expect(assetPreviewUrl("p-1", { storageKey: "k1" })).toBe("/api/v1/projects/p-1/assets/k1");
    expect(assetPreviewUrl("p-1", { dataUrl: "data:image/png;base64,AA==" })).toBe("data:image/png;base64,AA==");
    expect(assetPreviewUrl("p-1", { url: "https://example.com/a.png" })).toBe("https://example.com/a.png");
    expect(assetPreviewUrl("p-1", {})).toBe("");

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await uploadProjectAsset("p-1", new Blob(["hi"]), "a.txt")).toEqual({
      ok: false,
      message: "Cannot reach the backend to upload the asset.",
    });

    // 401 and 429 problemMessage branches, plus 409 without Upload-Offset header & 204->204->end
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({}), { status: 401 })));
    expect(await uploadProjectAsset("p-1", new Blob(["hi"]), "a.txt")).toEqual({
      ok: false,
      message: "Your session has expired. Sign in again and retry.",
    });
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({}), { status: 429 })));
    expect(await uploadProjectAsset("p-1", new Blob(["hi"]), "a.txt")).toEqual({
      ok: false,
      message: "Too many uploads are open. Wait a moment and try again.",
    });

    // 204 without 201 exits while loop when offset reaches file.size -> "The upload ended without a result. Try again."
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(new Response(JSON.stringify({ id: "u1", chunkSize: 5 * MB }), { status: 201 }))
        .mockResolvedValueOnce(new Response(null, { status: 409 }))
        .mockResolvedValueOnce(new Response(null, { status: 204, headers: { "Upload-Offset": String(5 * MB) } })),
    );
    expect(await uploadProjectAsset("p-1", video(5 * MB), "v.mp4", fast)).toEqual({
      ok: false,
      message: "The upload ended without a result. Try again.",
    });

    // 500 hits fallback in problemMessage
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({}), { status: 500 })));
    expect(await uploadProjectAsset("p-1", new Blob(["hi"]), "a.txt")).toEqual({
      ok: false,
      message: "Upload failed (500).",
    });

    // Large File without fileName or options: hits File.name, defaultRetryDelay, missing Upload-Offset header, and !head.ok
    vi.useFakeTimers();
    const bigFile = new File([video(5 * MB)], "movie.mp4", { type: "video/mp4" });
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(new Response(JSON.stringify({ id: "u2", chunkSize: 5 * MB }), { status: 201 }))
        .mockResolvedValueOnce(new Response(null, { status: 503 }))
        .mockResolvedValueOnce(new Response(null, { status: 404 })) // !head.ok
        .mockResolvedValueOnce(new Response(JSON.stringify({ storageKey: "k2" }), { status: 201 })), // no Upload-Offset header -> ?? end
    );
    const pending = uploadProjectAsset("p-1", bigFile);
    await vi.runAllTimersAsync();
    expect(await pending).toEqual({ ok: true, asset: { storageKey: "k2" } });
    vi.useRealTimers();
  });
});
