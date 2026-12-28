import { useState } from "react";
import { Icon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import {
  CHECKSUMS_ASSET,
  DOWNLOAD_PLATFORMS,
  GITHUB_RELEASES_URL,
  INSTALL_GUIDE_URL,
  type DownloadPlatform,
} from "@/data/site";
import {
  pinnedAssetUrl,
  releaseNotesUrl,
  useLatestRelease,
} from "@/lib/release";
import { cn } from "@/lib/utils";

function detectPlatform(): DownloadPlatform["id"] {
  if (typeof navigator === "undefined") return "linux";
  const platform = navigator.platform ?? "";
  if (/win/i.test(platform)) return "windows";
  if (/mac/i.test(platform)) return "macos";
  return "linux";
}

export function DownloadChoices() {
  const release = useLatestRelease();
  const [selected, setSelected] = useState<DownloadPlatform["id"]>(detectPlatform);

  const platform =
    DOWNLOAD_PLATFORMS.find((candidate) => candidate.id === selected) ??
    DOWNLOAD_PLATFORMS[1];

  const ready = release.status === "ready";
  const hasDesktop =
    ready && release.release.assets.has(platform.desktopAsset);
  const hasCli = ready && release.release.assets.has(platform.cliAsset);
  const asset = hasDesktop
    ? platform.desktopAsset
    : hasCli
      ? platform.cliAsset
      : null;

  const checksumsHref =
    ready && release.release.assets.has(CHECKSUMS_ASSET)
      ? pinnedAssetUrl(release.release.tag, CHECKSUMS_ASSET)
      : GITHUB_RELEASES_URL;
  const releaseHref = ready
    ? releaseNotesUrl(release.release.tag)
    : GITHUB_RELEASES_URL;

  let assetNote = "Check GitHub Releases for available assets.";
  if (ready && asset) {
    assetNote = hasDesktop
      ? `${platform.fullLabel}. See the installation guide for system requirements. Verify SHA-256 before running.`
      : `${platform.browserNote} This release opens Workspace in your browser. Verify SHA-256 before running.`;
  }

  return (
    <div className="download-choices">
      <div className="download-title">
        <h2 id="download-title">Download Workspace</h2>
        {release.status === "ready" ? (
          <span className="version">{release.release.tag}</span>
        ) : release.status === "loading" ? (
          <>
            <span className="version version-skeleton" aria-hidden="true" />
            <span className="sr-only" role="status">
              Checking the latest GitHub release
            </span>
          </>
        ) : (
          <span className="version">Version unavailable</span>
        )}
      </div>

      <div className="os-tabs" role="group" aria-label="Select operating system">
        {DOWNLOAD_PLATFORMS.map((item) => {
          const active = item.id === selected;
          return (
            <button
              key={item.id}
              type="button"
              className={cn(active && "active")}
              aria-pressed={active}
              aria-label={item.fullLabel}
              onClick={() => setSelected(item.id)}
            >
              <Icon name={item.icon} />
              <span>
                <b>{item.label}</b>
                <small>{item.arch}</small>
              </span>
            </button>
          );
        })}
      </div>

      {release.status === "loading" ? (
        <>
          <div className="download-actions" aria-hidden="true">
            <span className="skeleton skeleton-button" />
          </div>
          <p className="asset-note skeleton skeleton-line" aria-hidden="true" />
        </>
      ) : (
        <>
          <div className="download-actions">
            {asset && ready ? (
              <Button asChild className="download-primary">
                <a
                  href={pinnedAssetUrl(release.release.tag, asset)}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  <Icon name="download" />
                  Download for {platform.label}
                </a>
              </Button>
            ) : (
              <Button type="button" disabled>
                <Icon name="download" />
                Not available
              </Button>
            )}
            <a
              href={releaseHref}
              target="_blank"
              rel="noopener noreferrer"
            >
              {ready ? "View release on GitHub ↗" : "Open GitHub Releases ↗"}
            </a>
            {release.status === "error" && (
              <button
                type="button"
                className="retry-btn"
                onClick={release.retry}
              >
                Retry
              </button>
            )}
          </div>
          {release.status === "error" ? (
            <p className="asset-note download-error" role="alert">
              Could not verify the latest release asset list ({release.error}).
              Check GitHub Releases for available downloads.
            </p>
          ) : (
            <p className="asset-note">{assetNote}</p>
          )}
        </>
      )}

      <div className="release-links">
        <a
          href={checksumsHref}
          target="_blank"
          rel="noopener noreferrer"
        >
          SHA-256 checksums ↗
        </a>
        <a href={INSTALL_GUIDE_URL} target="_blank" rel="noopener noreferrer">
          Installation guide ↗
        </a>
        <a href={GITHUB_RELEASES_URL} target="_blank" rel="noopener noreferrer">
          All releases ↗
        </a>
      </div>
    </div>
  );
}
