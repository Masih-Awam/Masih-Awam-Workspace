import { useCallback, useEffect, useRef, useState } from "react";
import { Check, Copy, ExternalLink, Loader2, X } from "lucide-react";
import { pollGitHubDeviceFlowApi, startGitHubDeviceFlowApi } from "@/adapters/github-api";
import { openExternalUrl } from "@/adapters/desktop-api";
import { InlineStatusSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import type { GitHubConnectionStatus, GitHubDeviceFlowStart } from "@/domain/github";

interface GitHubDeviceConnectCardProps {
  onConnected: (connection?: GitHubConnectionStatus) => void | Promise<void>;
  onCancel?: () => void;
}

export function GitHubDeviceConnectCard({ onConnected, onCancel }: GitHubDeviceConnectCardProps) {
  const [flow, setFlow] = useState<GitHubDeviceFlowStart | null>(null);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [starting, setStarting] = useState(true);

  const mountedRef = useRef(true);

  const begin = useCallback(async () => {
    setStarting(true);
    setError(null);
    try {
      const next = await startGitHubDeviceFlowApi();
      if (!mountedRef.current) return;
      setFlow(next);
    } catch (err) {
      if (!mountedRef.current) return;
      setError(err instanceof Error ? err.message : "Failed to start GitHub authorization.");
    } finally {
      if (mountedRef.current) setStarting(false);
    }
  }, []);

  useEffect(() => {
    mountedRef.current = true;
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void begin();
    });
    return () => {
      cancelled = true;
      mountedRef.current = false;
    };
  }, [begin]);

  useEffect(() => {
    if (!flow) return;
    let active = true;
    let intervalMs = Math.max(flow.interval || 5, 5) * 1000;
    let timer: number | undefined;

    const schedule = () => {
      if (timer !== undefined) window.clearTimeout(timer);
      if (!active || (typeof document !== "undefined" && document.hidden)) return;
      timer = window.setTimeout(async () => {
        if (!active || (typeof document !== "undefined" && document.hidden)) return;
        try {
          const res = await pollGitHubDeviceFlowApi(flow.flowId);
          if (!active) return;
          if (res.status === "connected") {
            await onConnected(res.connection);
            return;
          }
          if (res.status === "expired") {
            setFlow(null);
            setError("Authorization code expired. Try again.");
            return;
          }
          if (res.status === "denied") {
            setFlow(null);
            setError("GitHub authorization was cancelled.");
            return;
          }
          if (res.interval && res.interval > 0) {
            intervalMs = res.interval * 1000;
          }
          schedule();
        } catch (err) {
          if (!active) return;
          setError(err instanceof Error ? err.message : "Failed to verify GitHub authorization.");
        }
      }, intervalMs);
    };

    const onVis = () => {
      if (typeof document === "undefined") return;
      if (document.hidden) {
        if (timer !== undefined) window.clearTimeout(timer);
        timer = undefined;
      } else if (active) {
        schedule();
      }
    };

    if (typeof document !== "undefined") {
      document.addEventListener("visibilitychange", onVis);
    }
    schedule();
    return () => {
      active = false;
      if (timer !== undefined) window.clearTimeout(timer);
      if (typeof document !== "undefined") {
        document.removeEventListener("visibilitychange", onVis);
      }
    };
  }, [flow, onConnected]);

  const handleCopyAndOpen = async () => {
    if (!flow) return;
    try {
      const parsed = new URL(flow.verificationUri);
      if (parsed.protocol !== "https:" || parsed.hostname !== "github.com" || !parsed.pathname.startsWith("/login/device")) {
        setError("GitHub returned an unexpected verification URL.");
        return;
      }
    } catch {
      setError("GitHub returned an invalid verification URL.");
      return;
    }
    try {
      await navigator.clipboard.writeText(flow.userCode);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      // Clipboard may be blocked in non-secure contexts; user can still copy manually.
    }
    openExternalUrl(flow.verificationUri);
  };

  if (starting) {
    return (
      <div className="rounded-lg border border-border bg-muted/20 p-4">
        <InlineStatusSkeleton label="Requesting GitHub authorization code..." />
      </div>
    );
  }

  if (error || !flow) {
    return (
      <div className="space-y-3 rounded-lg border border-destructive/30 bg-destructive/10 p-4 text-xs">
        <p className="text-destructive">{error || "Unable to start GitHub authorization."}</p>
        <div className="flex items-center gap-2">
          <Button type="button" size="xs" onClick={() => void begin()}>
            Try Again
          </Button>
          {onCancel && (
            <Button type="button" size="xs" variant="ghost" onClick={onCancel}>
              Cancel
            </Button>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-3 rounded-lg border border-border bg-card p-4">
      <div className="flex items-start justify-between gap-2">
        <div className="space-y-0.5">
          <p className="text-xs font-semibold text-foreground">Authorize on GitHub</p>
          <p className="text-[11px] text-muted-foreground">
            Copy this one-time code and enter it on GitHub to connect your account.
          </p>
        </div>
        {onCancel && (
          <button
            type="button"
            onClick={onCancel}
            aria-label="Cancel GitHub connection"
            className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
          >
            <X className="size-3.5" />
          </button>
        )}
      </div>

      <div className="rounded-md border border-border bg-muted/40 px-4 py-3 text-center font-mono text-lg font-semibold tracking-[0.22em] text-foreground select-all">
        {flow.userCode}
      </div>

      <Button type="button" size="sm" className="w-full justify-center gap-2" onClick={() => void handleCopyAndOpen()}>
        {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
        {copied ? "Copied — Opening GitHub..." : "Copy Code & Open GitHub"}
        <ExternalLink className="size-3.5" />
      </Button>

      <div className="flex items-center justify-center gap-1.5 text-[11px] text-muted-foreground">
        <Loader2 className="size-3 animate-spin" aria-hidden="true" />
        <span>Waiting for GitHub authorization...</span>
      </div>
    </div>
  );
}
