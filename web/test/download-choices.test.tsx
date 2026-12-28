import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DownloadChoices } from "@/components/DownloadChoices";
import { DOWNLOAD_PLATFORMS, GITHUB_LATEST_RELEASE_API, GITHUB_RELEASES_URL } from "@/data/site";

function releaseBody(assets: string[], tag = "v0.1.1") {
  return { tag_name: tag, assets: assets.map((name) => ({ name })) };
}

describe("DownloadChoices", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows honest desktop-unavailable fallback and CLI links when latest release has only CLI assets", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify(releaseBody(["mawam_linux_amd64", "mawam_darwin_amd64", "mawam_windows_amd64.exe", "checksums.txt"], "v0.1.0")), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    render(<DownloadChoices />);
    expect(screen.getByText(/Checking GitHub Releases/i)).toBeInTheDocument();
    await screen.findByText(/Latest: v0.1.0/i);
    expect(screen.getAllByText(/Desktop package is not in v0.1.0 yet/i)).toHaveLength(3);
    expect(screen.getAllByRole("link", { name: /Check GitHub Releases/i })[0]).toHaveAttribute("href", GITHUB_RELEASES_URL);
    expect(screen.queryByRole("link", { name: /Desktop installer/i })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Portable CLI \(\.exe\)/i })).toHaveAttribute(
      "href",
      expect.stringContaining("/releases/latest/download/mawam_windows_amd64.exe"),
    );
    expect(screen.getByText(/sha256sum -c checksums\.txt/)).toBeInTheDocument();
  });

  it("shows Desktop and CLI latest plus exact-version links when desktop assets are published", async () => {
    const assets = [...DOWNLOAD_PLATFORMS.flatMap((p) => [p.desktopAsset, p.cliAsset]), "checksums.txt"];
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify(releaseBody(assets, "v0.1.1")), { status: 200 }),
    );
    render(<DownloadChoices />);
    await screen.findByText(/Latest: v0\.1\.1/i);
    const desktop = screen.getByRole("link", { name: /Desktop AppImage/i });
    expect(desktop).toHaveAttribute("href", expect.stringContaining("/releases/latest/download/mawam_linux_amd64.AppImage"));
    expect(screen.getAllByRole("link", { name: /Exact v0\.1\.1/i }).length).toBeGreaterThanOrEqual(3);
    expect(screen.getByRole("link", { name: /Desktop installer/i })).toHaveAttribute(
      "href",
      expect.stringContaining("/releases/latest/download/mawam_windows_amd64_setup.exe"),
    );
    expect(screen.getByText(/Intel macOS x64 \(AMD64\)/i)).toBeInTheDocument();
  });

  it("falls back to GitHub Releases without dead desktop links when release lookup fails", async () => {
    globalThis.fetch = vi.fn().mockRejectedValue(new Error("rate limited"));
    render(<DownloadChoices />);
    await screen.findByRole("alert");
    expect(screen.getByRole("alert").textContent).toContain("rate limited");
    expect(screen.queryByRole("link", { name: /Desktop AppImage/i })).not.toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: /Open GitHub Releases/i })[0]).toHaveAttribute("href", GITHUB_RELEASES_URL);
    await waitFor(() => expect(globalThis.fetch).toHaveBeenCalledWith(GITHUB_LATEST_RELEASE_API, expect.objectContaining({ signal: expect.any(AbortSignal) })));
  });
});
