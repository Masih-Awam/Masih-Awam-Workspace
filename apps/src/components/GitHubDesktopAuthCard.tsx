import { useCallback, useEffect, useRef, useState } from "react";
import { ExternalLink, GitBranch, Loader2 } from "lucide-react";
import {
  cancelDesktopGitHubAuth,
  openExternalUrl,
  pollDesktopGitHubAuth,
  startDesktopGitHubAuth,
} from "@/adapters/desktop-api";
import { InlineStatusSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";

interface Props {
  returnTo: string;
  onConnected: () => void | Promise<void>;
  onCancel?: () => void;
}

type FlowState =
  | { phase: "starting" }
  | { phase: "waiting"; handoffId: string; browserUrl: string }
  | { phase: "error"; message: string };

function githubAuthError(code?: string): string {
  if (code === "access_denied") return "GitHub authorization was cancelled.";
  if (code === "invalid_state" || code === "expired") return "GitHub authorization expired. Try again.";
  return "GitHub authorization could not be completed. Try again.";
}

export function GitHubDesktopAuthCard({ returnTo, onConnected, onCancel }: Props) {
  const [state, setState] = useState<FlowState>({ phase: "starting" });
  const seqRef = useRef(0);
  const startRef = useRef<AbortController | null>(null);

  const begin = useCallback(async () => {
    const seq = ++seqRef.current;
    startRef.current?.abort();
    const ac = new AbortController();
    startRef.current = ac;
    setState({ phase: "starting" });
    try {
      const started = await startDesktopGitHubAuth(returnTo, ac.signal);
      if (seq !== seqRef.current) return;
      setState({ phase: "waiting", handoffId: started.handoffId, browserUrl: started.browserUrl });
    } catch {
      if (seq !== seqRef.current) return;
      setState({ phase: "error", message: "Could not open GitHub authorization in your browser." });
    }
  }, [returnTo]);

  useEffect(() => {
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void begin();
    });
    return () => {
      cancelled = true;
      seqRef.current += 1;
      startRef.current?.abort();
    };
  }, [begin]);

  useEffect(() => {
    if (state.phase !== "waiting") return;
    const { handoffId } = state;
    const controller = new AbortController();
    let active = true;
    let timer: number | undefined;
    const tick = async () => {
      if (!active || (typeof document !== "undefined" && document.hidden)) return;
      try {
        const status = await pollDesktopGitHubAuth(handoffId, controller.signal);
        if (!active) return;
        if (status.status === "complete") {
          await onConnected();
          return;
        }
        if (status.status === "error" || status.status === "expired" || status.status === "cancelled") {
          setState({ phase: "error", message: githubAuthError(status.error ?? status.status) });
          return;
        }
        timer = window.setTimeout(() => void tick(), 1000);
      } catch {
        if (!active) return;
        timer = window.setTimeout(() => void tick(), 2000);
      }
    };
    const onVisibility = () => {
      if (typeof document === "undefined") return;
      if (document.hidden) {
        if (timer !== undefined) window.clearTimeout(timer);
        timer = undefined;
      } else if (active) {
        void tick();
      }
    };
    document.addEventListener("visibilitychange", onVisibility);
    void tick();
    return () => {
      active = false;
      controller.abort();
      if (timer !== undefined) window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [state, onConnected]);

  const handleCancel = () => {
    if (state.phase === "waiting") {
      void cancelDesktopGitHubAuth(state.handoffId).catch(() => {});
    }
    seqRef.current += 1;
    startRef.current?.abort();
    onCancel?.();
  };

  if (state.phase === "starting") {
    return (
      <div className="rounded-lg border border-border bg-muted/20 p-4">
        <InlineStatusSkeleton label="Opening GitHub authorization in your browser..." />
      </div>
    );
  }

  if (state.phase === "error") {
    return (
      <div className="space-y-3 rounded-lg border border-destructive/30 bg-destructive/10 p-4 text-xs">
        <p role="alert" className="text-destructive">{state.message}</p>
        <div className="flex items-center gap-2">
          <Button type="button" size="xs" onClick={() => void begin()}>
            Try Again
          </Button>
          {onCancel && (
            <Button type="button" size="xs" variant="ghost" onClick={handleCancel}>
              Cancel
            </Button>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-3 rounded-lg border border-border bg-card p-4">
      <div className="flex items-start gap-2">
        <GitBranch className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
        <div className="space-y-1">
          <p role="status" className="text-xs font-semibold text-foreground">
            Finish authorizing GitHub in your browser
          </p>
          <p className="text-[11px] text-muted-foreground">
            This window will update automatically after GitHub authorization completes.
          </p>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          size="xs"
          variant="outline"
          onClick={() => openExternalUrl(state.browserUrl)}
        >
          <ExternalLink className="size-3.5" />
          Open browser again
        </Button>
        {onCancel && (
          <Button type="button" size="xs" variant="ghost" onClick={handleCancel}>
            Cancel
          </Button>
        )}
      </div>
      <div className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
        <Loader2 className="size-3 animate-spin" aria-hidden="true" />
        <span>Waiting for GitHub authorization...</span>
      </div>
    </div>
  );
}
