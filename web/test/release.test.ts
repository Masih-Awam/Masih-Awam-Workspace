import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { GITHUB_LATEST_RELEASE_API, GITHUB_URL } from "@/data/site";
import {
  parseLatestRelease,
  pinnedAssetUrl,
  releaseNotesUrl,
  resetReleaseStore,
  useLatestRelease,
} from "@/lib/release";
import { canonicalRelease, V010_ASSETS } from "./helpers";

describe("release metadata validation and shared cache", () => {
  beforeEach(() => {
    resetReleaseStore();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    resetReleaseStore();
  });

  it("parses canonical stable releases and ignores unknown assets", () => {
    const payload = canonicalRelease(V010_ASSETS);
    const assets = payload.assets as Array<Record<string, string>>;
    assets.push({
      name: "other.bin",
      browser_download_url: `${GITHUB_URL}/releases/download/v0.1.0/other.bin`,
    });
    const release = parseLatestRelease(payload);
    expect(release.tag).toBe("v0.1.0");
    expect([...release.assets].sort()).toEqual([...V010_ASSETS].sort());
    expect(release.assets.has("other.bin")).toBe(false);
    expect(pinnedAssetUrl("v0.1.0", "mawam-cli-linux-amd64")).toBe(
      `${GITHUB_URL}/releases/download/v0.1.0/mawam-cli-linux-amd64`,
    );
    expect(releaseNotesUrl("v0.1.0")).toBe(`${GITHUB_URL}/releases/tag/v0.1.0`);
  });

  it("rejects malformed, non-stable, empty, and untrusted payloads", () => {
    expect(() => parseLatestRelease(null)).toThrow(/malformed/i);
    expect(() =>
      parseLatestRelease({ ...canonicalRelease(V010_ASSETS), tag_name: "latest" }),
    ).toThrow(/stable version/i);
    expect(() =>
      parseLatestRelease({ ...canonicalRelease(V010_ASSETS), draft: true }),
    ).toThrow(/stable release/i);
    expect(() =>
      parseLatestRelease({ ...canonicalRelease(V010_ASSETS), prerelease: true }),
    ).toThrow(/stable release/i);
    expect(() =>
      parseLatestRelease({ ...canonicalRelease(V010_ASSETS), assets: [] }),
    ).toThrow(/no assets/i);

    const untrusted = {
      ...canonicalRelease(V010_ASSETS),
      assets: [
        {
          name: "mawam-cli-linux-amd64",
          browser_download_url: "https://evil.example/mawam-cli-linux-amd64",
        },
      ],
    };
    expect(() => parseLatestRelease(untrusted)).toThrow(
      /no verified Workspace assets/i,
    );
  });

  it("deduplicates concurrent consumers and caches a ready release", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify(canonicalRelease(V010_ASSETS)), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetchMock);

    const { result, unmount } = renderHook(() => ({
      hero: useLatestRelease(),
      download: useLatestRelease(),
    }));
    expect(result.current.hero.status).toBe("loading");
    await waitFor(() =>
      expect(result.current.hero.status).toBe("ready"),
    );
    expect(result.current.download.status).toBe("ready");
    expect(result.current.hero.release?.tag).toBe("v0.1.0");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledWith(
      GITHUB_LATEST_RELEASE_API,
      expect.objectContaining({
        headers: { Accept: "application/vnd.github+json" },
        cache: "no-store",
        signal: expect.any(AbortSignal),
      }),
    );
    unmount();

    const second = renderHook(() => useLatestRelease());
    expect(second.result.current.status).toBe("ready");
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("surfaces fetch errors, offers retry, and recovers", async () => {
    const fetchMock = vi
      .fn()
      .mockRejectedValueOnce(new Error("rate limited"))
      .mockResolvedValueOnce(
        new Response(JSON.stringify(canonicalRelease(V010_ASSETS)), {
          status: 200,
        }),
      );
    vi.stubGlobal("fetch", fetchMock);

    const { result } = renderHook(() => useLatestRelease());
    await waitFor(() => expect(result.current.status).toBe("error"));
    expect(result.current.error).toContain("rate limited");

    act(() => result.current.retry());
    expect(result.current.status).toBe("loading");
    await waitFor(() => expect(result.current.status).toBe("ready"));
    expect(result.current.release?.tag).toBe("v0.1.0");
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("aborts a timed-out lookup instead of leaving a stuck loading state", async () => {
    vi.useFakeTimers();
    const fetchMock = vi.fn(
      (_input: RequestInfo | URL, init?: RequestInit) =>
        new Promise<Response>((_resolve, reject) => {
          init?.signal?.addEventListener("abort", () => {
            reject(new DOMException("Aborted", "AbortError"));
          });
        }),
    );
    vi.stubGlobal("fetch", fetchMock);

    const { result } = renderHook(() => useLatestRelease());
    expect(result.current.status).toBe("loading");
    await act(async () => {
      vi.advanceTimersByTime(4500);
      await Promise.resolve();
    });
    expect(result.current.status).toBe("error");
    expect(result.current.error).toMatch(/timed out/i);
  });
});
