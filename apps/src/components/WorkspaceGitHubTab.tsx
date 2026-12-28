import { useEffect, useState } from "react";
import { ExternalLink, GitBranch, RefreshCw, Unplug } from "lucide-react";
import { InlineStatusSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useGitHubStore } from "@/store/github-store";
import { GitHubDeviceConnectCard } from "./GitHubDeviceConnectCard";
import { GitHubDesktopAuthCard } from "./GitHubDesktopAuthCard";
import { isDesktopMode } from "@/adapters/desktop-api";

export function WorkspaceGitHubTab() {
  const connection = useGitHubStore((s) => s.connection);
  const loading = useGitHubStore((s) => s.connectionLoading);
  const error = useGitHubStore((s) => s.connectionError);
  const loadConnection = useGitHubStore((s) => s.loadConnection);
  const disconnect = useGitHubStore((s) => s.disconnect);
  const [deviceConnectOpen, setDeviceConnectOpen] = useState(false);
  const [desktopAuthOpen, setDesktopAuthOpen] = useState(false);

  useEffect(() => {
    void loadConnection();
  }, [loadConnection]);

  const handleConnect = () => {
    if (connection?.authMode === "device") {
      setDeviceConnectOpen(true);
      return;
    }
    const returnTo = typeof window !== "undefined" ? window.location.pathname : "/projects";
    if (isDesktopMode()) {
      setDesktopAuthOpen(true);
      return;
    }
    window.location.assign(`/api/v1/github/oauth/start?return_to=${encodeURIComponent(returnTo.startsWith("/") ? returnTo : "/projects")}`);
  };

  if (desktopAuthOpen) {
    const returnTo = typeof window !== "undefined" ? window.location.pathname : "/projects";
    return (
      <div className="space-y-3">
        <GitHubDesktopAuthCard
          returnTo={returnTo}
          onConnected={() => {
            setDesktopAuthOpen(false);
            void loadConnection(true);
          }}
          onCancel={() => setDesktopAuthOpen(false)}
        />
      </div>
    );
  }

  if (loading && !connection) {
    return (
      <div className="rounded-lg border border-border bg-muted/20 p-4">
        <InlineStatusSkeleton label="Checking GitHub connection..." />
      </div>
    );
  }

  if (error && !connection) {
    return (
      <div role="alert" className="flex items-center justify-between gap-2 rounded-lg border border-destructive/30 bg-destructive/10 p-4 text-xs text-destructive">
        <span>{error}</span>
        <Button type="button" size="xs" variant="outline" onClick={() => void loadConnection(true)}>
          Retry
        </Button>
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {error && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
          <span>{error}</span>
          <Button type="button" size="xs" variant="ghost" onClick={() => void loadConnection(true)}>
            Retry
          </Button>
        </div>
      )}

      {!connection?.configured ? (
        <div className="space-y-3 rounded-lg border border-border bg-muted/20 p-4">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <GitBranch className="size-4 text-muted-foreground" aria-hidden="true" />
              <h3 className="text-sm font-semibold text-foreground">
                {connection?.setupUrl ? "Connect GitHub via Nexus" : "GitHub Connector Unavailable"}
              </h3>
            </div>
            <Badge variant="secondary" className="text-[11px]">
              {connection?.setupUrl ? "Setup Required" : "Unavailable"}
            </Badge>
          </div>
          <p className="text-xs leading-relaxed text-muted-foreground">
            {connection?.setupUrl
              ? "Authorize the GitHub connector once on Masih Awam Nexus to enable GitHub sync across Workspace."
              : "The Masih Awam GitHub connector service is currently unavailable. Local editing, preview, and workspace tools continue to work normally."}
          </p>
          {connection?.setupUrl && (
            <Button type="button" size="sm" asChild>
              <a
                href={
                  typeof window !== "undefined"
                    ? `${connection.setupUrl}${connection.setupUrl.includes("?") ? "&" : "?"}return_to=${encodeURIComponent(window.location.href)}`
                    : connection.setupUrl
                }
              >
                <ExternalLink className="size-3.5" />
                Open Nexus Connector
              </a>
            </Button>
          )}
        </div>
      ) : deviceConnectOpen ? (
        <GitHubDeviceConnectCard
          onConnected={() => {
            setDeviceConnectOpen(false);
            void loadConnection(true);
          }}
          onCancel={() => setDeviceConnectOpen(false)}
        />
      ) : connection.connected && connection.user ? (
        <div className="space-y-3 rounded-lg border border-border bg-card p-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex min-w-0 items-center gap-3">
              {connection.user.avatarUrl ? (
                <img
                  src={connection.user.avatarUrl}
                  alt={connection.user.login}
                  className="size-9 rounded-full border border-border object-cover"
                />
              ) : (
                <div className="flex size-9 items-center justify-center rounded-full border border-border bg-muted text-xs font-semibold">
                  {connection.user.login.slice(0, 2).toUpperCase()}
                </div>
              )}
              <div className="min-w-0">
                <p className="truncate text-sm font-semibold text-foreground">
                  {connection.user.name || connection.user.login}
                </p>
                <p className="truncate font-mono text-xs text-muted-foreground">
                  @{connection.user.login}
                </p>
              </div>
            </div>
            <Badge variant="secondary" className="text-[11px]">Connected</Badge>
          </div>

          <p className="text-xs text-muted-foreground">
            Authorized via per-user GitHub App OAuth. Access is scoped to the repositories you granted to the app.
          </p>

          <div className="flex flex-wrap items-center gap-2">
            {connection.installUrl && (
              <Button type="button" size="xs" variant="outline" asChild>
                <a href={connection.installUrl} target="_blank" rel="noopener noreferrer">
                  <ExternalLink className="size-3.5" />
                  Manage Repositories
                </a>
              </Button>
            )}
            <Button type="button" size="xs" variant="outline" onClick={handleConnect}>
              <RefreshCw className="size-3.5" />
              Reconnect
            </Button>
            <Button
              type="button"
              size="xs"
              variant="outline"
              disabled={loading}
              onClick={() => void disconnect()}
              className="text-destructive hover:text-destructive"
            >
              <Unplug className="size-3.5" />
              Disconnect
            </Button>
          </div>
        </div>
      ) : (
        <div className="space-y-3 rounded-lg border border-border bg-card p-4">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <GitBranch className="size-4 text-primary" aria-hidden="true" />
              <h3 className="text-sm font-semibold text-foreground">Connect GitHub Account</h3>
            </div>
            <Badge variant="outline" className="text-[11px]">
              {connection.status === "expired" ? "Expired" : "Disconnected"}
            </Badge>
          </div>
          <p className="text-xs leading-relaxed text-muted-foreground">
            Sign in with GitHub OAuth to import repositories, create repositories, commit &amp; push revisions, pull updates, and open pull requests without configuring PATs or SSH keys.
          </p>
          <Button type="button" size="sm" onClick={handleConnect}>
            <GitBranch className="size-3.5" />
            Connect GitHub
          </Button>
        </div>
      )}
    </div>
  );
}
