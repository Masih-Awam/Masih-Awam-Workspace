import { useCallback, useEffect, useState } from "react";
import { Globe, Maximize2, Minimize2, Monitor, Play, RefreshCw, Smartphone, Square, Tablet } from "lucide-react";
import {
  getIdePreviewStatusApi,
  startIdePreviewApi,
  stopIdePreviewApi,
} from "@/features/ide/api/ide-workloads-api";
import { InlineStatusSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { subscribeProjectSync } from "@/lib/project-sync";
import { Input } from "@/components/ui/input";
import type { IdePreviewStatus } from "@/features/ide/domain/ide";

interface IdePreviewPanelProps {
  projectId: string;
  revision: number;
  previewSupported: boolean;
  blockedReason?: string;
  autoStartNonce?: number;
}

const VIEWPORT_WIDTHS: Record<"desktop" | "tablet" | "mobile", string> = {
  desktop: "100%",
  tablet: "768px",
  mobile: "375px",
};

export function IdePreviewPanel({ projectId, revision, previewSupported, blockedReason, autoStartNonce = 0 }: IdePreviewPanelProps) {
  const [status, setStatus] = useState<IdePreviewStatus | null>(null);
  const [statusLoading, setStatusLoading] = useState(true);
  const [route, setRoute] = useState("/");
  const [viewport, setViewport] = useState<"desktop" | "tablet" | "mobile">("desktop");
  const [fullscreen, setFullscreen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [errorMsg, setErrorMsg] = useState("");
  const [reloadNonce, setReloadNonce] = useState(0);
  const [iframeLoaded, setIframeLoaded] = useState(false);
  const [statusRefreshNonce, setStatusRefreshNonce] = useState(0);
  const requestStatusRefresh = useCallback(() => {
    if (typeof document !== "undefined" && document.hidden) return "skipped" as const;
    setStatusRefreshNonce((n) => n + 1);
    return "skipped" as const;
  }, []);

  useEffect(() => {
    if (typeof document !== "undefined" && document.hidden) return;
    const ac = new AbortController();
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (cancelled) return;
      setStatusLoading(true);
      void getIdePreviewStatusApi(projectId, ac.signal)
        .then((stRes) => {
          if (!ac.signal.aborted && stRes.ok) setStatus(stRes.data);
        })
        .finally(() => {
          if (!ac.signal.aborted) setStatusLoading(false);
        });
    });
    return () => {
      cancelled = true;
      ac.abort();
    };
  }, [projectId, revision, statusRefreshNonce]);

  useEffect(() => {
    const unsub = subscribeProjectSync(projectId, {
      onReconcile: requestStatusRefresh,
      onProjectUpdated: requestStatusRefresh,
      onSourceUpdated: requestStatusRefresh,
    });
    const onVisibility = () => {
      if (!document.hidden) requestStatusRefresh();
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      unsub();
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [projectId, requestStatusRefresh]);

  useEffect(() => {
    if (autoStartNonce <= 0 || !previewSupported) return;
    let cancelled = false;
    void startIdePreviewApi(projectId).then((res) => {
      if (cancelled) return;
      if (!res.ok) {
        setErrorMsg(res.message);
        return;
      }
      setErrorMsg("");
      setStatus(res.data);
      setReloadNonce((n) => n + 1);
    });
    return () => {
      cancelled = true;
    };
  }, [autoStartNonce, previewSupported, projectId]);

  useEffect(() => {
    if (!fullscreen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setFullscreen(false);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [fullscreen]);

  const handleStart = async () => {
    setBusy(true);
    setErrorMsg("");
    setIframeLoaded(false);
    const res = await startIdePreviewApi(projectId);
    setBusy(false);
    if (!res.ok) {
      setErrorMsg(res.message);
      return;
    }
    setStatus(res.data);
    setReloadNonce((n) => n + 1);
  };

  const handleStop = async () => {
    setBusy(true);
    setErrorMsg("");
    const res = await stopIdePreviewApi(projectId);
    setBusy(false);
    if (!res.ok) {
      setErrorMsg(res.message);
      return;
    }
    setStatus((prev) => (prev ? { ...prev, running: false } : null));
    setIframeLoaded(false);
  };

  const cleanRoute = route.startsWith("/") ? route : "/" + route;
  const iframeSrc = status?.running
    ? `/api/v1/projects/${encodeURIComponent(projectId)}/ide/preview/proxy${cleanRoute}?_r=${reloadNonce}`
    : "";

  return (
    <div className={fullscreen ? "fixed inset-0 z-50 flex flex-col bg-background" : "flex min-h-0 flex-1 flex-col bg-background"}>
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-card px-3 py-1.5 text-xs">
        <div className="flex items-center gap-2">
          {!status?.running ? (
            <Button type="button" size="xs" disabled={busy || !previewSupported} onClick={() => void handleStart()}>
              <Play className="size-3" /> Start Preview
            </Button>
          ) : (
            <Button type="button" size="xs" variant="destructive" disabled={busy} onClick={() => void handleStop()}>
              <Square className="size-3" /> Stop Preview
            </Button>
          )}
          <Button
            type="button"
            size="xs"
            variant="outline"
            disabled={!status?.running || busy}
            onClick={() => {
              if (status?.stale) {
                void handleStart();
              } else {
                setReloadNonce((n) => n + 1);
              }
            }}
          >
            <RefreshCw className="size-3" /> Refresh
          </Button>
          {status?.running && (
            <Badge variant={status.stale ? "destructive" : "secondary"}>
              {status.stale ? `stale (running r${status.revision}, latest r${status.latestRevision})` : `running · r${status.revision}`}
            </Badge>
          )}
        </div>

        <div className="flex items-center gap-1.5">
          <Globe className="size-3.5 text-muted-foreground" />
          <Input aria-label="Preview route" className="h-6 w-36 font-mono text-xs" value={route} onChange={(e) => setRoute(e.target.value)} />
          <Button type="button" size="icon-xs" aria-label="Desktop viewport" variant={viewport === "desktop" ? "secondary" : "ghost"} onClick={() => setViewport("desktop")}>
            <Monitor className="size-3.5" />
          </Button>
          <Button type="button" size="icon-xs" aria-label="Tablet viewport" variant={viewport === "tablet" ? "secondary" : "ghost"} onClick={() => setViewport("tablet")}>
            <Tablet className="size-3.5" />
          </Button>
          <Button type="button" size="icon-xs" aria-label="Mobile viewport" variant={viewport === "mobile" ? "secondary" : "ghost"} onClick={() => setViewport("mobile")}>
            <Smartphone className="size-3.5" />
          </Button>
          <Button
            type="button"
            size="icon-xs"
            aria-label={fullscreen ? "Exit fullscreen" : "Fullscreen preview"}
            title={fullscreen ? "Exit fullscreen (Esc)" : "Fullscreen preview"}
            variant={fullscreen ? "secondary" : "ghost"}
            onClick={() => setFullscreen((f) => !f)}
          >
            {fullscreen ? <Minimize2 className="size-3.5" /> : <Maximize2 className="size-3.5" />}
          </Button>
        </div>
      </div>

      {!previewSupported && (
        <div className="border-b border-border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
          {blockedReason || "Preview is blocked or not applicable for this workload."}
        </div>
      )}
      {errorMsg && (
        <div className="border-b border-destructive/40 bg-destructive/10 px-3 py-1.5 text-xs text-destructive">
          {errorMsg}
        </div>
      )}

      <div className={`flex min-h-0 flex-1 flex-col items-center overflow-auto bg-muted/20 ${fullscreen ? "p-0" : "p-3"}`}>
        {status?.running && iframeSrc ? (
          <iframe
            title="Isolated project preview"
            sandbox="allow-scripts allow-forms"
            data-loaded={iframeLoaded ? "true" : "false"}
            onLoad={() => setIframeLoaded(true)}
            src={iframeSrc}
            style={{ width: VIEWPORT_WIDTHS[viewport], maxWidth: "100%" }}
            className={fullscreen ? "h-full w-full bg-white" : "h-full min-h-[280px] rounded border border-border bg-white shadow-sm"}
          />
        ) : (
          <div className="flex h-full items-center justify-center text-xs text-muted-foreground">
            {statusLoading && !status ? (
              <InlineStatusSkeleton label="Checking preview server status..." />
            ) : (
              "Start isolated preview to render inside an opaque sandboxed origin without Studio credentials."
            )}
          </div>
        )}
      </div>
    </div>
  );
}
