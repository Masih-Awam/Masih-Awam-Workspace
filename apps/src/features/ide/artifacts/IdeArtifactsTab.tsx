import { lazy, Suspense, useCallback, useEffect, useRef, useState } from "react";
import {
  AlertTriangle, Box, Download, Film, FileText, Image as ImageIcon,
  Music, Play, RefreshCw, Square, Trash2, Wrench,
} from "lucide-react";
import { cancelIdeJobApi, getIdeJobApi, startIdeJobApi } from "@/adapters/ide-api";
import { deleteIdeArtifactApi, listIdeArtifactsApi } from "@/adapters/ide-artifacts-api";
import { cancelIdeMediaApi, getIdeMediaApi, renderIdeMediaApi } from "@/adapters/ide-workloads-api";
import { subscribeProjectEvents } from "@/adapters/projects-api";
import { CodeEditorSkeleton, PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  formatBitRate,
  formatDurationSec,
  isStaleArtifact,
  viewerKindLabel,
  type IdeArtifactRecord,
  type IdeArtifactsResponse,
  type IdeArtifactViewerKind,
} from "@/domain/artifacts";
import { formatBytes, type IdeJobRecord, type IdeMediaRenderRecord, type IdeMediaSpec } from "@/domain/ide";

const MediaPlayerViewer = lazy(() =>
  import("./MediaPlayerViewer").then((m) => ({ default: m.MediaPlayerViewer })),
);
const ImageSvgViewer = lazy(() =>
  import("./ImageSvgViewer").then((m) => ({ default: m.ImageSvgViewer })),
);
const PdfViewer = lazy(() =>
  import("./PdfViewer").then((m) => ({ default: m.PdfViewer })),
);
const GlbViewer = lazy(() =>
  import("./GlbViewer").then((m) => ({ default: m.GlbViewer })),
);
const BinaryFallbackViewer = lazy(() =>
  import("./BinaryFallbackViewer").then((m) => ({ default: m.BinaryFallbackViewer })),
);
const TimelineStudioPanel = lazy(() =>
  import("./TimelineStudioPanel").then((m) => ({ default: m.TimelineStudioPanel })),
);

function viewerIcon(kind: IdeArtifactViewerKind) {
  switch (kind) {
    case "video":
      return <Film className="size-3.5 shrink-0" />;
    case "audio":
      return <Music className="size-3.5 shrink-0" />;
    case "image":
    case "svg":
      return <ImageIcon className="size-3.5 shrink-0" />;
    case "model3d":
      return <Box className="size-3.5 shrink-0" />;
    case "pdf":
      return <FileText className="size-3.5 shrink-0" />;
    default:
      return <Download className="size-3.5 shrink-0" />;
  }
}

export function IdeArtifactsTab({ projectId }: { projectId: string }) {
  const [data, setData] = useState<IdeArtifactsResponse | null>(null);
  const [selectedId, setSelectedId] = useState<string>("");
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [errMsg, setErrMsg] = useState("");
  const [activeJob, setActiveJob] = useState<IdeJobRecord | null>(null);
  const [startingTarget, setStartingTarget] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [showDiagnostics, setShowDiagnostics] = useState(false);
  const [subView, setSubView] = useState<"artifacts" | "timeline">("artifacts");
  const [diagSpec, setDiagSpec] = useState<IdeMediaSpec | null>(null);
  const [diagRenders, setDiagRenders] = useState<IdeMediaRenderRecord[]>([]);
  const [diagBusy, setDiagBusy] = useState(false);

  const reqSeqRef = useRef(0);
  const abortRef = useRef<AbortController | null>(null);

  const loadArtifacts = useCallback(
    async (background = false, preserveError = false) => {
      const seq = ++reqSeqRef.current;
      abortRef.current?.abort();
      const ac = new AbortController();
      abortRef.current = ac;

      if (background) setRefreshing(true);
      else setLoading(true);
      if (!preserveError) setErrMsg("");

      const res = await listIdeArtifactsApi(projectId, ac.signal);
      if (ac.signal.aborted || seq !== reqSeqRef.current) return;
      setLoading(false);
      setRefreshing(false);
      if (!res.ok) {
        setErrMsg(res.message);
        return;
      }
      setData(res.data);
      setSelectedId((prev) => {
        if (prev && res.data.artifacts.some((a) => a.id === prev)) return prev;
        return res.data.artifacts[0]?.id ?? "";
      });
      const running = res.data.recentJobs.find((j) => j.status === "running");
      if (running) setActiveJob(running);
    },
    [projectId],
  );

  useEffect(() => {
    void loadArtifacts(false);
    return () => {
      abortRef.current?.abort();
    };
  }, [loadArtifacts]);

  useEffect(() => {
    if (!activeJob || activeJob.status !== "running") return;
    let timer: ReturnType<typeof setInterval> | null = null;
    let inFlight = false;
    const ac = new AbortController();

    const pollOnce = async () => {
      if (inFlight || (typeof document !== "undefined" && document.hidden)) return;
      inFlight = true;
      const res = await getIdeJobApi(projectId, activeJob.id, 0, ac.signal);
      inFlight = false;
      if (ac.signal.aborted) return;
      if (!res.ok) {
        setErrMsg(res.message);
        return;
      }
      setActiveJob(res.data.job);
      if (res.data.done) {
        let hasJobErr = false;
        if (res.data.job.status === "failed") {
          setErrMsg(res.data.job.error || "Artifact job failed.");
          hasJobErr = true;
        } else if (res.data.job.status === "canceled") {
          setErrMsg("Artifact job was canceled.");
          hasJobErr = true;
        } else if (res.data.job.status === "timed_out") {
          setErrMsg("Artifact job timed out.");
          hasJobErr = true;
        }
        void loadArtifacts(true, hasJobErr);
      }
    };

    const startPolling = () => {
      if (timer) clearInterval(timer);
      timer = setInterval(() => void pollOnce(), 900);
    };
    const onVisibility = () => {
      if (!document.hidden) void pollOnce();
    };

    startPolling();
    void pollOnce();
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      ac.abort();
      if (timer) clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [activeJob, projectId, loadArtifacts]);

  useEffect(() => {
    const onVisibilityReconcile = () => {
      if (!document.hidden && (!activeJob || activeJob.status !== "running")) {
        void loadArtifacts(true, true);
      }
    };
    document.addEventListener("visibilitychange", onVisibilityReconcile);
    const unsub = subscribeProjectEvents(projectId, {
      onSourceUpdated: () => {
        if (!document.hidden) void loadArtifacts(true, true);
      },
    });
    const idleTimer = setInterval(() => {
      if (!document.hidden && (!activeJob || activeJob.status !== "running")) {
        void loadArtifacts(true, true);
      }
    }, 5000);
    return () => {
      document.removeEventListener("visibilitychange", onVisibilityReconcile);
      unsub();
      clearInterval(idleTimer);
    };
  }, [activeJob, loadArtifacts, projectId]);

  useEffect(() => {
    if (!showDiagnostics) return;
    const ac = new AbortController();
    void getIdeMediaApi(projectId, ac.signal).then((res) => {
      if (!ac.signal.aborted && res.ok) {
        setDiagSpec(res.data.spec);
        setDiagRenders(res.data.renders);
      }
    });
    return () => ac.abort();
  }, [showDiagnostics, projectId]);

  const handleRunTarget = async (targetName: string) => {
    setStartingTarget(targetName);
    setErrMsg("");
    const res = await startIdeJobApi(projectId, `make:${targetName}`);
    setStartingTarget(null);
    if (!res.ok) {
      setErrMsg(res.message);
      return;
    }
    setActiveJob(res.data);
  };

  const handleCancelJob = async () => {
    if (!activeJob) return;
    const res = await cancelIdeJobApi(projectId, activeJob.id);
    if (res.ok) setActiveJob(res.data);
    else setErrMsg(res.message);
  };

  const handleDelete = async (artifactId: string) => {
    setDeletingId(artifactId);
    setErrMsg("");
    const res = await deleteIdeArtifactApi(projectId, artifactId);
    setDeletingId(null);
    if (!res.ok) {
      setErrMsg(res.message);
      return;
    }
    await loadArtifacts(true);
  };

  const handleDiagRender = async () => {
    setDiagBusy(true);
    setErrMsg("");
    const res = await renderIdeMediaApi(projectId);
    setDiagBusy(false);
    if (!res.ok) {
      setErrMsg(res.message);
      return;
    }
    const refreshed = await getIdeMediaApi(projectId);
    if (refreshed.ok) {
      setDiagSpec(refreshed.data.spec);
      setDiagRenders(refreshed.data.renders);
    }
  };

  if (loading && !data) {
    return <PanelListSkeleton rows={5} label="Loading project artifacts..." />;
  }

  const artifacts = data?.artifacts ?? [];
  const targets = data?.targets ?? [];
  const videos = artifacts.filter((a) => !a.quarantined && a.viewerKind === "video");
  const hasTimeline = Boolean(data?.timelinePath) || videos.length > 0;
  const selected: IdeArtifactRecord | null =
    artifacts.find((a) => a.id === selectedId) ?? artifacts[0] ?? null;
  const subtitleTracks = artifacts.filter((a) => {
    if (a.quarantined || a.viewerKind !== "subtitle" || !a.mediaType.includes("text/vtt")) {
      return false;
    }
    if (!selected) return false;
    if (selected.jobId && a.jobId) return a.jobId === selected.jobId;
    return a.revision === selected.revision;
  });
  const staleSelected = selected ? isStaleArtifact(selected, data?.latestRevision) : false;

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-4 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="flex items-center gap-1.5 text-sm font-semibold">
            <Film className="size-4" /> Project Artifacts &amp; Media
          </h2>
          <p className="text-muted-foreground">
            Rev {data?.latestRevision ?? 0} · {artifacts.length} collected artifact{artifacts.length === 1 ? "" : "s"}
            {data?.policy ? ` · Max ${formatBytes(data.policy.maxArtifactBytes)}/file` : ""}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {hasTimeline && (
            <div className="flex items-center rounded border border-border p-0.5">
              <Button
                type="button"
                size="xs"
                variant={subView === "artifacts" ? "secondary" : "ghost"}
                onClick={() => setSubView("artifacts")}
              >
                Artifacts
              </Button>
              <Button
                type="button"
                size="xs"
                variant={subView === "timeline" ? "secondary" : "ghost"}
                onClick={() => setSubView("timeline")}
              >
                Subtitles &amp; Timeline
              </Button>
            </div>
          )}
          {targets.map((t) => (
            <Button
              key={t.name}
              type="button"
              size="xs"
              disabled={startingTarget !== null || activeJob?.status === "running"}
              onClick={() => void handleRunTarget(t.name)}
            >
              <Play className="size-3" /> {t.title || `make ${t.name}`}
            </Button>
          ))}
          {activeJob?.status === "running" && (
            <Button type="button" size="xs" variant="destructive" onClick={() => void handleCancelJob()}>
              <Square className="size-3" /> Cancel Job
            </Button>
          )}
          <Button
            type="button"
            size="xs"
            variant="outline"
            aria-label="Refresh artifacts"
            disabled={refreshing}
            onClick={() => void loadArtifacts(true)}
          >
            <RefreshCw className={`size-3 ${refreshing ? "animate-spin" : ""}`} /> Refresh
          </Button>
        </div>
      </div>

      {activeJob?.status === "running" && (
        <div role="status" aria-busy="true" className="flex items-center gap-2 rounded border border-border bg-muted/30 px-3 py-2">
          <RefreshCw className="size-3.5 animate-spin text-primary" />
          <span>Running sandboxed target <code className="font-mono">{activeJob.taskId}</code> (rev {activeJob.revision})…</span>
        </div>
      )}

      {errMsg && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded border border-destructive/40 bg-destructive/10 px-3 py-2 text-destructive">
          <span>{errMsg}</span>
          <Button type="button" size="xs" variant="ghost" onClick={() => void loadArtifacts(true)}>
            Retry
          </Button>
        </div>
      )}

      {subView === "timeline" && hasTimeline ? (
        <Suspense fallback={<PanelListSkeleton rows={5} label="Loading manual subtitle editor..." />}>
          <TimelineStudioPanel
            projectId={projectId}
            videos={videos}
            latestRevision={data?.latestRevision ?? 0}
          />
        </Suspense>
      ) : artifacts.length === 0 ? (
        <div className="rounded border border-dashed border-border p-6 text-center text-muted-foreground">
          {targets.length > 0
            ? "No artifacts collected yet. Run a declared Makefile target above to render and collect outputs."
            : "No declared artifact targets found in mawam.workspace.json."}
        </div>
      ) : (
        <div className="grid min-h-0 gap-3 lg:grid-cols-[260px_1fr]">
          <div className="space-y-1.5" role="listbox" aria-label="Collected artifacts">
            {artifacts.map((art) => {
              const isSelected = selected?.id === art.id;
              const stale = isStaleArtifact(art, data?.latestRevision);
              return (
                <button
                  key={art.id}
                  type="button"
                  role="option"
                  aria-selected={isSelected}
                  onClick={() => setSelectedId(art.id)}
                  className={`flex w-full flex-col gap-1 rounded border px-2.5 py-2 text-left transition-colors ${
                    isSelected ? "border-primary bg-accent/60" : "border-border hover:bg-accent/30"
                  }`}
                >
                  <div className="flex items-center justify-between gap-1.5">
                    <span className="flex min-w-0 items-center gap-1.5 font-medium">
                      {viewerIcon(art.viewerKind)}
                      <span className="truncate">{art.label || art.filename}</span>
                    </span>
                    <Badge variant={art.quarantined ? "destructive" : "secondary"} className="shrink-0 text-[10px]">
                      {art.quarantined ? "Quarantined" : viewerKindLabel(art.viewerKind)}
                    </Badge>
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10px] text-muted-foreground">
                    <span>{formatBytes(art.sizeBytes)}</span>
                    <span>rev {art.revision}</span>
                    {stale && <span className="text-amber-600 dark:text-amber-400">stale</span>}
                  </div>
                </button>
              );
            })}
          </div>

          {selected && (
            <div className="space-y-3 rounded border border-border p-3">
              <div className="flex flex-wrap items-start justify-between gap-2 border-b border-border pb-2.5">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <h3 className="text-sm font-semibold">{selected.label || selected.filename}</h3>
                    <Badge variant="outline">{selected.provenance}</Badge>
                    {staleSelected && (
                      <Badge variant="secondary" className="gap-1 text-amber-700 dark:text-amber-300">
                        <AlertTriangle className="size-3" /> Stale (rev {selected.revision} vs {data?.latestRevision})
                      </Badge>
                    )}
                    {selected.quarantined && <Badge variant="destructive">UNTRUSTED_QUARANTINED</Badge>}
                  </div>
                  <div className="flex flex-wrap gap-x-3 gap-y-0.5 font-mono text-[11px] text-muted-foreground">
                    <span>{selected.declaredPath}</span>
                    <span>{selected.mediaType}</span>
                    <span>{formatBytes(selected.sizeBytes)}</span>
                    {selected.metadata.videoCodec && <span>video: {selected.metadata.videoCodec}</span>}
                    {selected.metadata.audioCodec && <span>audio: {selected.metadata.audioCodec}</span>}
                    {selected.metadata.width && selected.metadata.height ? (
                      <span>{selected.metadata.width}×{selected.metadata.height}</span>
                    ) : null}
                    {selected.metadata.durationSec ? <span>{formatDurationSec(selected.metadata.durationSec)}</span> : null}
                    {selected.metadata.bitRate ? <span>{formatBitRate(selected.metadata.bitRate)}</span> : null}
                    <span>sha256: {selected.sha256.slice(0, 12)}…</span>
                  </div>
                </div>

                <Button
                  type="button"
                  size="xs"
                  variant="ghost"
                  aria-label={`Delete ${selected.filename}`}
                  disabled={deletingId === selected.id}
                  onClick={() => void handleDelete(selected.id)}
                >
                  <Trash2 className="size-3.5 text-destructive" />
                </Button>
              </div>

              {selected.quarantined ? (
                <div role="alert" className="rounded border border-destructive/40 bg-destructive/10 p-3 text-destructive">
                  {selected.error || "External artifact is quarantined and cannot be played."}
                </div>
              ) : (
                <Suspense fallback={<CodeEditorSkeleton label="Loading artifact viewer..." />}>
                  {(selected.viewerKind === "video" || selected.viewerKind === "audio") && (
                    <MediaPlayerViewer artifact={selected} subtitleTracks={subtitleTracks} />
                  )}
                  {(selected.viewerKind === "image" || selected.viewerKind === "svg") && (
                    <ImageSvgViewer artifact={selected} />
                  )}
                  {selected.viewerKind === "pdf" && <PdfViewer artifact={selected} />}
                  {selected.viewerKind === "model3d" && <GlbViewer artifact={selected} />}
                  {selected.viewerKind === "download" && <BinaryFallbackViewer artifact={selected} />}
                </Suspense>
              )}
            </div>
          )}
        </div>
      )}

      <div className="border-t border-border pt-2">
        <button
          type="button"
          onClick={() => setShowDiagnostics((v) => !v)}
          className="inline-flex items-center gap-1.5 text-[11px] text-muted-foreground hover:text-foreground"
        >
          <Wrench className="size-3" />
          {showDiagnostics ? "Hide" : "Show"} Diagnostics Only (Synthetic FFmpeg Fixture)
        </button>

        {showDiagnostics && (
          <div className="mt-2 space-y-2 rounded border border-border bg-muted/20 p-2.5">
            <div className="flex items-center justify-between gap-2">
              <span className="text-[11px] text-muted-foreground">
                Diagnostic-only fixture (`media.spec.json`: {diagSpec?.title || "none"}) — not a real project render.
              </span>
              {diagSpec && (
                <div className="flex items-center gap-1.5">
                  <Button type="button" size="xs" variant="secondary" disabled={diagBusy} onClick={() => void handleDiagRender()}>
                    Run Diagnostic Fixture
                  </Button>
                  {diagRenders[0]?.status === "running" && (
                    <Button type="button" size="xs" variant="destructive" onClick={() => void cancelIdeMediaApi(projectId, diagRenders[0].id)}>
                      Cancel
                    </Button>
                  )}
                </div>
              )}
            </div>
            {diagRenders[0]?.status === "succeeded" && diagRenders[0].artifactUrl && (
              <video controls preload="metadata" src={diagRenders[0].artifactUrl} className="max-h-44 w-full rounded bg-black" />
            )}
          </div>
        )}
      </div>
    </div>
  );
}
