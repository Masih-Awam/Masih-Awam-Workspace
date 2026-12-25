import { useCallback, useEffect, useRef, useState } from "react";
import { CheckCircle2, Crosshair, Globe, Monitor, Play, RefreshCw, Smartphone, Square, Tablet } from "lucide-react";
import {
  createIdeAnnotationApi,
  getIdePreviewLogsApi,
  getIdePreviewStatusApi,
  listIdeAnnotationsApi,
  startIdePreviewApi,
  stopIdePreviewApi,
  updateIdeAnnotationApi,
} from "@/adapters/ide-workloads-api";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { IdePreviewAnnotation, IdePreviewStatus } from "@/domain/ide";

interface IdePreviewPanelProps {
  projectId: string;
  revision: number;
  previewSupported: boolean;
  blockedReason?: string;
}

const VIEWPORT_WIDTHS: Record<"desktop" | "tablet" | "mobile", string> = {
  desktop: "100%",
  tablet: "768px",
  mobile: "375px",
};

export function IdePreviewPanel({ projectId, revision, previewSupported, blockedReason }: IdePreviewPanelProps) {
  const iframeRef = useRef<HTMLIFrameElement | null>(null);
  const [status, setStatus] = useState<IdePreviewStatus | null>(null);
  const [logs, setLogs] = useState("");
  const [route, setRoute] = useState("/");
  const [viewport, setViewport] = useState<"desktop" | "tablet" | "mobile">("desktop");
  const [busy, setBusy] = useState(false);
  const [errorMsg, setErrorMsg] = useState("");
  const [reloadNonce, setReloadNonce] = useState(0);
  const [annotations, setAnnotations] = useState<IdePreviewAnnotation[]>([]);
  const [iframeLoaded, setIframeLoaded] = useState(false);
  const [picking, setPicking] = useState(false);
  const [selector, setSelector] = useState("#cta");
  const [tagName, setTagName] = useState("");
  const [elementText, setElementText] = useState("");
  const [captureSource, setCaptureSource] = useState<"dom_pick" | "manual">("manual");
  const [comment, setComment] = useState("");

  const refresh = useCallback(async () => {
    const [stRes, annRes] = await Promise.all([
      getIdePreviewStatusApi(projectId),
      listIdeAnnotationsApi(projectId),
    ]);
    if (stRes.ok) {
      setStatus(stRes.data);
      if (stRes.data.running) {
        const logRes = await getIdePreviewLogsApi(projectId, 0);
        if (logRes.ok) setLogs(logRes.data.logs);
      }
    }
    if (annRes.ok) setAnnotations(annRes.data);
  }, [projectId]);

  useEffect(() => {
    void refresh();
  }, [refresh, revision]);

  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      if (e.source !== iframeRef.current?.contentWindow) return;
      const d = e.data as { type?: string; selector?: string; tagName?: string; elementText?: string; route?: string } | null;
      if (d?.type === "mawam:agentation-pick" && d.selector) {
        setSelector(d.selector);
        setTagName(d.tagName ?? "");
        setElementText(d.elementText ?? "");
        if (d.route) setRoute(d.route);
        setCaptureSource("dom_pick");
        setPicking(false);
        iframeRef.current?.contentWindow?.postMessage({ type: "mawam:agentation-toggle", active: false }, "*");
      }
    };
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, []);

  const togglePick = () => {
    const next = !picking;
    setPicking(next);
    iframeRef.current?.contentWindow?.postMessage({ type: "mawam:agentation-toggle", active: next }, "*");
  };

  const handleStart = async () => {
    setBusy(true);
    setErrorMsg("");
    const res = await startIdePreviewApi(projectId);
    setBusy(false);
    if (!res.ok) {
      setErrorMsg(res.message);
      return;
    }
    setStatus(res.data);
    setReloadNonce((n) => n + 1);
    const logRes = await getIdePreviewLogsApi(projectId, 0);
    if (logRes.ok) setLogs(logRes.data.logs);
  };

  const handleStop = async () => {
    setBusy(true);
    await stopIdePreviewApi(projectId);
    setBusy(false);
    await refresh();
  };

  const handleAnnotate = async () => {
    if (!comment.trim()) return;
    const res = await createIdeAnnotationApi(projectId, {
      revision: status?.revision || revision,
      route: route.startsWith("/") ? route : "/" + route,
      viewport,
      selector: selector.trim() || "body",
      tagName: captureSource === "dom_pick" ? tagName : undefined,
      elementText: captureSource === "dom_pick" ? elementText : undefined,
      captureSource,
      comment: comment.trim(),
    });
    if (res.ok) {
      setComment("");
      setAnnotations((prev) => [res.data, ...prev]);
    }
  };

  const handleResolve = async (annId: string) => {
    const res = await updateIdeAnnotationApi(projectId, annId, {
      status: "resolved",
      resolvedRevision: revision,
      resolutionNote: `Verified at r${revision}`,
    });
    if (res.ok) {
      setAnnotations((prev) => prev.map((a) => (a.id === annId ? res.data : a)));
    }
  };

  const cleanRoute = route.startsWith("/") ? route : "/" + route;
  const iframeSrc = status?.running
    ? `/api/v1/projects/${encodeURIComponent(projectId)}/ide/preview/proxy${cleanRoute}?_r=${reloadNonce}`
    : "";

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-background">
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
          <Button type="button" size="xs" variant="outline" disabled={!status?.running} onClick={() => setReloadNonce((n) => n + 1)}>
            <RefreshCw className="size-3" /> Refresh
          </Button>
          {status?.running && (
            <Button type="button" size="xs" variant={picking ? "secondary" : "outline"} onClick={togglePick}>
              <Crosshair className="size-3" /> {picking ? "Click Element..." : "Pick Element"}
            </Button>
          )}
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

      <div className="flex min-h-0 flex-1 overflow-hidden">
        <div className="flex min-w-0 flex-1 flex-col items-center overflow-auto bg-muted/20 p-3">
          {status?.running && iframeSrc ? (
            <iframe
              ref={iframeRef}
              title="Isolated project preview"
              sandbox="allow-scripts allow-forms"
              data-loaded={iframeLoaded ? "true" : "false"}
              onLoad={() => setIframeLoaded(true)}
              src={iframeSrc}
              style={{ width: VIEWPORT_WIDTHS[viewport], maxWidth: "100%" }}
              className="h-full min-h-[280px] rounded border border-border bg-white shadow-sm"
            />
          ) : (
            <div className="flex h-full items-center justify-center text-xs text-muted-foreground">
              Start isolated preview to render inside an opaque sandboxed origin without Studio credentials.
            </div>
          )}
        </div>

        <aside className="flex w-72 shrink-0 flex-col border-l border-border bg-card p-2.5 text-xs">
          <p className="mb-1.5 font-medium text-foreground">Agentation Feedback (Dev Only)</p>
          <div className="space-y-1.5 border-b border-border pb-2.5">
            <Input
              aria-label="Annotation selector"
              className="h-7 font-mono text-xs"
              placeholder="Selector (e.g. #cta)"
              value={selector}
              onChange={(e) => {
                setSelector(e.target.value);
                setCaptureSource("manual");
              }}
            />
            {captureSource === "dom_pick" && elementText && (
              <p className="truncate font-mono text-[10px] text-muted-foreground">
                Picked &lt;{tagName || "el"}&gt;: {elementText}
              </p>
            )}
            <Input
              aria-label="Annotation comment"
              className="h-7 text-xs"
              placeholder="Describe visual/UI issue..."
              value={comment}
              onChange={(e) => setComment(e.target.value)}
            />
            <Button type="button" size="xs" className="w-full" onClick={() => void handleAnnotate()}>
              Add Annotation ({captureSource} · {viewport} · r{status?.revision || revision})
            </Button>
          </div>
          <div className="mt-2 min-h-0 flex-1 space-y-1.5 overflow-y-auto">
            {annotations.map((ann) => (
              <div key={ann.id} className="rounded border border-border p-2">
                <div className="flex items-center justify-between gap-1">
                  <div className="flex items-center gap-1">
                    <Badge variant={ann.status === "open" ? "secondary" : "outline"}>{ann.status}</Badge>
                    <Badge variant="outline">{ann.captureSource || "manual"}</Badge>
                  </div>
                  <span className="font-mono text-[10px] text-muted-foreground">
                    {ann.viewport} · {ann.route} · r{ann.revision}
                  </span>
                </div>
                <p className="mt-1 font-mono text-[11px] text-muted-foreground">{ann.selector}</p>
                <p className="mt-0.5 text-foreground">{ann.comment}</p>
                {ann.status === "open" && (
                  <Button type="button" size="xs" variant="ghost" className="mt-1 h-5 px-1.5 text-[11px]" onClick={() => void handleResolve(ann.id)}>
                    <CheckCircle2 className="size-3" /> Resolve
                  </Button>
                )}
              </div>
            ))}
          </div>
          {logs && (
            <pre className="mt-2 max-h-24 overflow-auto rounded border border-border bg-muted/40 p-1.5 font-mono text-[10px] text-muted-foreground">
              {logs}
            </pre>
          )}
        </aside>
      </div>
    </div>
  );
}
