import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DownloadChoices } from "@/components/DownloadChoices";
import { GITHUB_RELEASES_URL, GITHUB_URL } from "@/data/site";
import { resetReleaseStore } from "@/lib/release";
import {
  ALL_RELEASE_ASSETS,
  canonicalRelease,
  mockFetchJson,
  V010_ASSETS,
} from "./helpers";

const originalPlatform = navigator.platform;

function setPlatform(value: string) {
  Object.defineProperty(navigator, "platform", {
    configurable: true,
    value,
  });
}

async function waitForVersion(tag: string) {
  await waitFor(() => {
    expect(document.querySelector(".version")?.textContent).toBe(tag);
  });
}

describe("DownloadChoices unified OS download UX", () => {
  beforeEach(() => {
    resetReleaseStore();
    setPlatform("");
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    resetReleaseStore();
    setPlatform(originalPlatform);
  });

  it("shows a stable content-shaped skeleton and no fabricated version while loading", () => {
    vi.stubGlobal("fetch", vi.fn(() => new Promise(() => {})));
    render(<DownloadChoices />);

    expect(screen.getByRole("status")).toHaveTextContent(
      "Checking the latest GitHub release",
    );
    expect(document.querySelector(".version-skeleton")).toBeInTheDocument();
    expect(document.querySelector(".skeleton-button")).toBeInTheDocument();
    expect(screen.queryByText(/v0\.\d+\.\d+/)).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /Download for/i })).toBeNull();
  });

  it("uses the existing CLI asset and honest browser-launch note for v0.1.0-only releases", async () => {
    mockFetchJson(canonicalRelease(V010_ASSETS, "v0.1.0"));
    render(<DownloadChoices />);
    await waitForVersion("v0.1.0");

    const download = screen.getByRole("link", { name: /Download for Linux/i });
    expect(download).toHaveAttribute(
      "href",
      `${GITHUB_URL}/releases/download/v0.1.0/mawam-cli-linux-amd64`,
    );
    expect(download).toHaveAttribute("target", "_blank");
    expect(download).toHaveAttribute("rel", "noopener noreferrer");
    expect(
      screen.getByText(
        /Check system requirements with mawam doctor\. This release opens Workspace in your browser\. Verify SHA-256 before running\./,
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: /SHA-256 checksums/i }),
    ).toHaveAttribute(
      "href",
      `${GITHUB_URL}/releases/download/v0.1.0/checksums.txt`,
    );
    expect(
      screen.getByRole("link", { name: /View release on GitHub/i }),
    ).toHaveAttribute("href", `${GITHUB_URL}/releases/tag/v0.1.0`);
    expect(
      screen.queryByRole("link", { name: /AppImage|installer|\.dmg/i }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: /Desktop|CLI product/i }),
    ).toBeNull();
  });

  it("defaults to the detected OS and switches between Windows, Linux, and Intel macOS", async () => {
    setPlatform("Win32");
    resetReleaseStore();
    mockFetchJson(canonicalRelease(V010_ASSETS, "v0.1.0"));
    render(<DownloadChoices />);
    await waitForVersion("v0.1.0");

    expect(
      screen.getByRole("button", { name: "Windows x64" }),
    ).toHaveAttribute("aria-pressed", "true");
    expect(
      screen.getByRole("link", { name: /Download for Windows/i }),
    ).toHaveAttribute(
      "href",
      `${GITHUB_URL}/releases/download/v0.1.0/mawam-cli-windows-amd64.exe`,
    );
    expect(screen.getByText(/Native AMD64 sandbox \(one-time mawam sandbox-setup\)\./)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Intel macOS" }));
    expect(
      screen.getByRole("link", { name: /Download for macOS/i }),
    ).toHaveAttribute(
      "href",
      `${GITHUB_URL}/releases/download/v0.1.0/mawam-cli-macos-amd64`,
    );
    expect(screen.getByText(/Intel Macs only/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Linux x64" }));
    expect(
      screen.getByRole("link", { name: /Download for Linux/i }),
    ).toHaveAttribute(
      "href",
      `${GITHUB_URL}/releases/download/v0.1.0/mawam-cli-linux-amd64`,
    );
  });

  it("prefers version-pinned native desktop packages when the release contains them", async () => {
    mockFetchJson(canonicalRelease(ALL_RELEASE_ASSETS, "v0.2.0"));
    render(<DownloadChoices />);
    await waitForVersion("v0.2.0");

    expect(
      screen.getByRole("link", { name: /Download for Linux/i }),
    ).toHaveAttribute(
      "href",
      `${GITHUB_URL}/releases/download/v0.2.0/mawam-desktop-linux-amd64.AppImage`,
    );
    expect(
      screen.getByText(
        /Linux x64\. See the installation guide for system requirements\. Verify SHA-256 before running\./,
      ),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Windows x64" }));
    expect(
      screen.getByRole("link", { name: /Download for Windows/i }),
    ).toHaveAttribute(
      "href",
      `${GITHUB_URL}/releases/download/v0.2.0/mawam-desktop-windows-amd64-setup.exe`,
    );

    fireEvent.click(screen.getByRole("button", { name: "Intel macOS" }));
    expect(
      screen.getByRole("link", { name: /Download for macOS/i }),
    ).toHaveAttribute(
      "href",
      `${GITHUB_URL}/releases/download/v0.2.0/mawam-desktop-macos-amd64.dmg`,
    );

    expect(
      screen.getByRole("link", { name: /SHA-256 checksums/i }),
    ).toHaveAttribute(
      "href",
      `${GITHUB_URL}/releases/download/v0.2.0/checksums.txt`,
    );
    expect(
      screen.getByRole("link", { name: /View release on GitHub/i }),
    ).toHaveAttribute("href", `${GITHUB_URL}/releases/tag/v0.2.0`);
    expect(screen.getAllByRole("link", { name: /Download for/i })).toHaveLength(1);
  });

  it("does not show dead download links when an OS has no verified asset", async () => {
    mockFetchJson(
      canonicalRelease(
        ["mawam-desktop-linux-amd64.AppImage", "checksums.txt"],
        "v0.3.0",
      ),
    );
    render(<DownloadChoices />);
    await waitForVersion("v0.3.0");

    expect(
      screen.getByRole("link", { name: /Download for Linux/i }),
    ).toHaveAttribute(
      "href",
      `${GITHUB_URL}/releases/download/v0.3.0/mawam-desktop-linux-amd64.AppImage`,
    );
    expect(
      screen.getByText(
        /Linux x64\. See the installation guide for system requirements\./,
      ),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Windows x64" }));
    expect(screen.getByRole("button", { name: "Not available" })).toBeDisabled();
    expect(screen.queryByRole("link", { name: /Download for Windows/i })).toBeNull();
    expect(
      screen.getByText("Check GitHub Releases for available assets."),
    ).toBeInTheDocument();
  });

  it("shows an explicit GitHub Releases fallback for malformed or untrusted metadata", async () => {
    mockFetchJson({
      tag_name: "v9.9.9",
      draft: false,
      prerelease: false,
      assets: [
        {
          name: "mawam-cli-linux-amd64",
          browser_download_url: "https://evil.example/mawam-cli-linux-amd64",
        },
      ],
    });
    render(<DownloadChoices />);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/no verified Workspace assets/i);
    expect(document.querySelector(".version")?.textContent).toBe(
      "Version unavailable",
    );
    expect(screen.queryByText(/v9\.9\.9/)).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Not available" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("link", { name: /Open GitHub Releases/i }),
    ).toHaveAttribute("href", GITHUB_RELEASES_URL);
    expect(screen.queryByRole("link", { name: /Download for/i })).toBeNull();
    expect(
      document.querySelector('a[href*="evil.example"]'),
    ).not.toBeInTheDocument();
  });

  it("supports a failed lookup fallback and retry recovery", async () => {
    const fetchMock = vi
      .fn()
      .mockRejectedValueOnce(new Error("rate limited"))
      .mockResolvedValueOnce(
        new Response(JSON.stringify(canonicalRelease(V010_ASSETS)), {
          status: 200,
        }),
      );
    vi.stubGlobal("fetch", fetchMock);
    render(<DownloadChoices />);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/rate limited/i);
    expect(document.querySelector(".version")?.textContent).toBe(
      "Version unavailable",
    );
    expect(
      screen.getByRole("link", { name: /Open GitHub Releases/i }),
    ).toHaveAttribute("href", GITHUB_RELEASES_URL);
    expect(
      screen.getByRole("link", { name: /SHA-256 checksums/i }),
    ).toHaveAttribute("href", GITHUB_RELEASES_URL);

    fireEvent.click(screen.getByRole("button", { name: /Retry/i }));
    await waitForVersion("v0.1.0");
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("falls back when the release request times out", async () => {
    vi.useFakeTimers();
    vi.stubGlobal(
      "fetch",
      vi.fn(
        (_input: RequestInfo | URL, init?: RequestInit) =>
          new Promise<Response>((_resolve, reject) => {
            init?.signal?.addEventListener("abort", () => {
              reject(new DOMException("Aborted", "AbortError"));
            });
          }),
      ),
    );
    render(<DownloadChoices />);

    await act(async () => {
      vi.advanceTimersByTime(4500);
      await Promise.resolve();
    });
    expect(screen.getByRole("alert")).toHaveTextContent(/timed out/i);
    expect(document.querySelector(".version")?.textContent).toBe(
      "Version unavailable",
    );
  });
});
