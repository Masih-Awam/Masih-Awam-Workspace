import { useEffect, useState } from "react";
import { CheckCircle2, Download, ExternalLink, ShieldCheck } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DOWNLOAD_PLATFORMS,
  GITHUB_LATEST_RELEASE_API,
  GITHUB_RELEASES_URL,
  GITHUB_URL,
} from "@/data/site";

interface ReleaseInfo {
  tag: string;
  assets: Set<string>;
}

type State =
  | { status: "loading"; release: null; error: null }
  | { status: "ready"; release: ReleaseInfo; error: null }
  | { status: "fallback"; release: null; error: string };

const LATEST_DOWNLOAD_BASE = `${GITHUB_URL}/releases/latest/download`;
const EXACT_DOWNLOAD_BASE = `${GITHUB_URL}/releases/download`;

function assetUrl(tag: string, asset: string, exact = false): string {
  return exact
    ? `${EXACT_DOWNLOAD_BASE}/${encodeURIComponent(tag)}/${asset}`
    : `${LATEST_DOWNLOAD_BASE}/${asset}`;
}

export function DownloadChoices() {
  const [state, setState] = useState<State>({ status: "loading", release: null, error: null });

  useEffect(() => {
    const controller = new AbortController();
    let active = true;
    void (async () => {
      try {
        const res = await fetch(GITHUB_LATEST_RELEASE_API, {
          headers: { Accept: "application/vnd.github+json" },
          signal: controller.signal,
        });
        if (!res.ok) throw new Error(`GitHub release lookup failed (${res.status})`);
        const body = (await res.json()) as { tag_name?: unknown; assets?: Array<{ name?: unknown }> };
        if (typeof body.tag_name !== "string" || !Array.isArray(body.assets)) {
          throw new Error("GitHub release metadata is incomplete");
        }
        if (!active) return;
        setState({
          status: "ready",
          release: {
            tag: body.tag_name,
            assets: new Set(body.assets.map((asset) => (typeof asset.name === "string" ? asset.name : "")).filter(Boolean)),
          },
          error: null,
        });
      } catch (error) {
        if (!active || controller.signal.aborted) return;
        setState({
          status: "fallback",
          release: null,
          error: error instanceof Error ? error.message : "Unable to check the latest release.",
        });
      }
    })();
    return () => {
      active = false;
      controller.abort();
    };
  }, []);

  return (
    <div className="rounded-2xl border border-white/[0.08] bg-[#040807]/80 p-4 text-left sm:p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-xs font-medium tracking-[0.14em] text-mint uppercase">Download</p>
          <p className="mt-1 text-sm text-ink">
            Desktop app and standalone CLI for AMD64 (x64)
          </p>
        </div>
        {state.status === "ready" ? (
          <span className="inline-flex items-center gap-1.5 rounded-full border border-mint/30 bg-mint/10 px-2.5 py-1 text-[11px] font-medium text-mint">
            <CheckCircle2 size={12} aria-hidden="true" />
            Latest: {state.release.tag}
          </span>
        ) : state.status === "loading" ? (
          <span
            role="status"
            className="inline-flex animate-pulse items-center gap-1.5 rounded-full border border-white/10 px-2.5 py-1 text-[11px] text-muted"
          >
            Checking GitHub Releases...
          </span>
        ) : (
          <span className="rounded-full border border-amber-400/30 bg-amber-400/10 px-2.5 py-1 text-[11px] font-medium text-amber-200">
            Release lookup unavailable
          </span>
        )}
      </div>

      {state.status === "fallback" && (
        <p role="alert" className="mt-3 text-xs leading-relaxed text-muted">
          Could not verify the current release asset list ({state.error}).{" "}
          <a
            href={GITHUB_RELEASES_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="text-mint underline underline-offset-2"
          >
            Open GitHub Releases
          </a>{" "}
          to download the current CLI and desktop package honestly.
        </p>
      )}

      {state.status === "loading" && (
        <div className="mt-4 grid gap-2 sm:grid-cols-3" aria-hidden="true">
          {DOWNLOAD_PLATFORMS.map((platform) => (
            <div key={platform.id} className="h-20 animate-pulse rounded-xl border border-white/[0.06] bg-white/[0.03]" />
          ))}
        </div>
      )}

      {(state.status === "ready" || state.status === "fallback") && (
        <div className="mt-4 grid gap-2 sm:grid-cols-3">
          {DOWNLOAD_PLATFORMS.map((platform) => {
            const release = state.status === "ready" ? state.release : null;
            const hasDesktop = Boolean(release?.assets.has(platform.desktopAsset));
            const hasCli = Boolean(release?.assets.has(platform.cliAsset));
            return (
              <div key={platform.id} className="flex flex-col gap-2 rounded-xl border border-white/[0.07] bg-white/[0.02] p-3">
                <p className="text-xs font-medium text-ink">{platform.label}</p>
                {release && hasDesktop ? (
                  <div className="flex flex-col gap-1">
                    <a
                      href={assetUrl(release.tag, platform.desktopAsset)}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex items-center gap-1.5 text-xs font-medium text-mint hover:underline"
                    >
                      <Download size={13} aria-hidden="true" />
                      {platform.desktopLabel}
                    </a>
                    <a
                      href={assetUrl(release.tag, platform.desktopAsset, true)}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="text-[11px] text-muted underline underline-offset-2 hover:text-ink"
                    >
                      Exact {release.tag}
                    </a>
                  </div>
                ) : (
                  <div className="space-y-1 text-[11px] leading-relaxed text-muted">
                    {release ? (
                      <p>Desktop package is not in {release.tag} yet.</p>
                    ) : (
                      <p>Desktop package availability is listed on GitHub Releases.</p>
                    )}
                    <a
                      href={GITHUB_RELEASES_URL}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex items-center gap-1 text-muted underline underline-offset-2 hover:text-ink"
                    >
                      Check GitHub Releases
                      <ExternalLink size={11} aria-hidden="true" />
                    </a>
                  </div>
                )}
                {release && hasCli ? (
                  <div className="flex flex-col gap-1 border-t border-white/[0.06] pt-2">
                    <a
                      href={assetUrl(release.tag, platform.cliAsset)}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex items-center gap-1.5 text-[11px] text-ink hover:underline"
                    >
                      <Download size={12} aria-hidden="true" />
                      {platform.cliLabel}
                    </a>
                    <a
                      href={assetUrl(release.tag, platform.cliAsset, true)}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="text-[10px] text-muted underline underline-offset-2 hover:text-ink"
                    >
                      Exact {release.tag}
                    </a>
                  </div>
                ) : (
                  <a
                    href={GITHUB_RELEASES_URL}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="border-t border-white/[0.06] pt-2 text-[11px] text-muted underline underline-offset-2 hover:text-ink"
                  >
                    Standalone CLI on GitHub Releases
                  </a>
                )}
              </div>
            );
          })}
        </div>
      )}

      <div className="mt-4 space-y-1.5 border-t border-white/[0.07] pt-3 text-[11px] leading-relaxed text-muted">
        <p className="flex items-center gap-1.5 text-ink">
          <ShieldCheck size={13} className="text-mint" aria-hidden="true" />
          Verify SHA-256 before running
        </p>
        <p>
          Download{" "}
          <a
            href={`${LATEST_DOWNLOAD_BASE}/checksums.txt`}
            target="_blank"
            rel="noopener noreferrer"
            className="text-mint underline underline-offset-2"
          >
            checksums.txt
          </a>{" "}
          with the assets. Linux: <code>sha256sum -c checksums.txt</code>. Intel macOS:{" "}
          <code>shasum -a 256 -c checksums.txt</code>. Windows: verify with{" "}
          <code>Get-FileHash -Algorithm SHA256</code>.
        </p>
        <p>
          Desktop and CLI share the same local runtime, projects, credentials, database, daemon,
          and MCP state. The standalone CLI remains headless and works without desktop GUI
          dependencies. Windows x64 desktop requires the WebView2 Evergreen Runtime; Windows
          workload sandboxing still requires WSL2. Unsigned Windows/macOS packages require the
          normal OS warning confirmation.
        </p>
        <p>
          Exact version downloads use{" "}
          <code>{EXACT_DOWNLOAD_BASE}/v&lt;version&gt;/&lt;asset&gt;</code>.{" "}
          <a
            href={GITHUB_RELEASES_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="text-muted underline underline-offset-2 hover:text-ink"
          >
            All releases
          </a>
        </p>
      </div>

      <div className="mt-3 flex flex-wrap items-center gap-2">
        <Button asChild size="sm" variant="outline">
          <a href={GITHUB_RELEASES_URL} target="_blank" rel="noopener noreferrer">
            Browse releases
          </a>
        </Button>
      </div>
    </div>
  );
}
