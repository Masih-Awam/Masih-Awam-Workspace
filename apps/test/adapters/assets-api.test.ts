import { afterEach, describe, expect, it, vi } from "vitest";
import { uploadProjectAsset } from "../../src/adapters/assets-api";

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
