import { lazy, Suspense, useCallback, useEffect, useRef, useState } from "react";
import {
  AlertTriangle, Box, Download, Film, FileText, Image as ImageIcon,
  Music, Play, RefreshCw, Square, Trash2,
} from "lucide-react";
import { cancelIdeJobApi, getIdeJobApi, startIdeJobApi } from "@/features/ide/api/ide-api";
import { deleteIdeArtifactApi, listIdeArtifactsApi } from "@/features/ide/api/ide-artifacts-api";
import type { SyncApplyResult } from "@/domain/sync";
import { subscribeProjectSync } from "@/lib/project-sync";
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
} from "@/features/ide/domain/artifacts";
import { formatBytes, type IdeJobRecord } from "@/features/ide/domain/ide";

type ArtifactsLoadOutcome =
  | { state: "applied" }
  | { state: "skipped" }
  | { state: "error"; message: string };

const MediaPlayerViewer = lazy(() =>
  import("./MediaPlayerViewer").then((m) => ({ default: m.MediaPlayerViewer })),
);
const ImageSvgViewer = lazy(() =>
  import("./ImageSvgViewer").then((m) => ({ default: m.ImageSvgViewer })),
);
const DocumentViewer = lazy(() =>
  import("./DocumentViewer").then((m) => ({ default: m.DocumentViewer })),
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
    case "document":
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
  const [cleaningStale, setCleaningStale] = useState(false);
  const [subView, setSubView] = useState<"artifacts" | "timeline">("artifacts");
  const [timelineDirty, setTimelineDirty] = useState(false);

  const reqSeqRef = useRef(0);
  const abortRef = useRef<AbortController | null>(null);
  const inFlightRef = useRef<{ projectId: string; promise: Promise<ArtifactsLoadOutcome> } | null>(null);

  const loadArtifacts = useCallback(
    (background = false, preserveError = false): Promise<ArtifactsLoadOutcome> => {
      if (inFlightRef.current?.projectId === projectId) return inFlightRef.current.promise;
      const run = async (): Promise<ArtifactsLoadOutcome> => {
        const seq = ++reqSeqRef.current;
        abortRef.current?.abort();
        const ac = new AbortController();
        abortRef.current = ac;

        if (background) setRefreshing(true);
        else setLoading(true);
        if (!preserveError) setErrMsg("");

        const res = await listIdeArtifactsApi(projectId, ac.signal);
        if (ac.signal.aborted || seq !== reqSeqRef.current) return { state: "skipped" };
        setLoading(false);
        setRefreshing(false);
        if (!res.ok) {
          setErrMsg(res.message);
          return { state: "error", message: res.message };
        }
        setData(res.data);
        setSelectedId((prev) => {
          if (prev && res.data.artifacts.some((a) => a.id === prev)) return prev;
          return res.data.artifacts[0]?.id ?? "";
        });
        const running = res.data.recentJobs.find((j) => j.status === "running");
        if (running) setActiveJob(running);
        return { state: "applied" };
      };
      const promise = run();
      inFlightRef.current = { projectId, promise };
      void promise.finally(() => {
        if (inFlightRef.current?.promise === promise) inFlightRef.current = null;
      });
      return promise;
    },
    [projectId],
  );

  useEffect(() => {
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadArtifacts(false);
    });
    return () => {
      cancelled = true;
      abortRef.current?.abort();
    };
  }, [loadArtifacts]);

  const activeJobId = activeJob?.id ?? "";
  const activeJobStatus = activeJob?.status ?? "";
  useEffect(() => {
    if (!activeJobId || activeJobStatus !== "running") return;
    let timer: ReturnType<typeof setInterval> | null = null;
    let inFlight = false;
    const ac = new AbortController();

    const pollOnce = async () => {
      if (inFlight || (typeof document !== "undefined" && document.hidden)) return;
      inFlight = true;
      const res = await getIdeJobApi(projectId, activeJobId, 0, ac.signal);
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

    const stopPolling = () => {
      if (timer) clearInterval(timer);
      timer = null;
    };
    const startPolling = () => {
      stopPolling();
      timer = setInterval(() => void pollOnce(), 900);
    };
    const onVisibility = () => {
      if (typeof document !== "undefined" && document.hidden) {
        stopPolling();
        return;
      }
      startPolling();
      void pollOnce();
    };

    if (typeof document === "undefined" || !document.hidden) {
      startPolling();
      void pollOnce();
    }
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      ac.abort();
      stopPolling();
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [activeJobId, activeJobStatus, projectId, loadArtifacts]);

  useEffect(() => {
    const refresh = async (): Promise<SyncApplyResult> => {
      if (typeof document !== "undefined" && document.hidden) return "skipped";
      const outcome = await loadArtifacts(true, true);
      if (outcome.state === "error") throw new Error(outcome.message);
      return outcome.state === "applied" ? "synced" : "skipped";
    };
    const onVisibilityReconcile = () => {
      if (!document.hidden) void refresh();
    };
    document.addEventListener("visibilitychange", onVisibilityReconcile);
    const unsub = subscribeProjectSync(projectId, {
      ownedResources: ["artifacts"],
      onReconcile: refresh,
      onSourceUpdated: refresh,
      onResourceUpdated: (event) => {
        const resource = (event as { resource?: unknown } | null | undefined)?.resource;
        return resource === "artifacts" ? refresh() : "skipped";
      },
    });
    return () => {
      document.removeEventListener("visibilitychange", onVisibilityReconcile);
      unsub();
    };
  }, [loadArtifacts, projectId]);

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

  if (loading && !data) {
    return <PanelListSkeleton rows={5} label="Loading project artifacts..." />;
  }

  const artifacts = data?.artifacts ?? [];
  const targets = data?.targets ?? [];
  const staleArtifacts = artifacts.filter((a) => isStaleArtifact(a, data?.latestRevision));

  const handleCleanStale = async () => {
    if (staleArtifacts.length === 0) return;
    setCleaningStale(true);
    setErrMsg("");
    let hadErr = false;
    for (const art of staleArtifacts) {
      const res = await deleteIdeArtifactApi(projectId, art.id);
      if (!res.ok) {
        setErrMsg(res.message);
        hadErr = true;
        break;
      }
    }
    setCleaningStale(false);
    await loadArtifacts(true, hadErr);
  };
  const videos = artifacts.filter((a) => !a.quarantined && a.viewerKind === "video");
  const hasTimeline = Boolean(data?.timelinePath) || videos.length > 0;
  const selected: IdeArtifactRecord | null =
    artifacts.find((a) => a.id === selectedId) ?? artifacts[0] ?? null;
  const subtitleTracks = (() => {
    if (!selected) return [];
    const vtts = artifacts.filter(
      (a) => !a.quarantined && a.viewerKind === "subtitle" && a.mediaType.includes("text/vtt"),
    );
    if (selected.jobId) {
      const sameJob = vtts.filter((a) => a.jobId === selected.jobId);
      if (sameJob.length > 0) return sameJob;
      return vtts.filter((a) => !a.jobId && a.revision === selected.revision);
    }
    return vtts.filter((a) => a.revision === selected.revision);
  })();
  const staleSelected = selected ? isStaleArtifact(selected, data?.latestRevision) : false;

  return (
    <div className="flex h-full min-h-0 flex-1 flex-col gap-2 overflow-hidden p-2.5 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          {hasTimeline && (
            <div className="flex items-center rounded border border-border p-0.5">
              <Button
                type="button"
                size="xs"
                variant={subView === "artifacts" ? "secondary" : "ghost"}
                onClick={() => {
                  if (subView === "timeline" && timelineDirty && typeof window !== "undefined") {
                    if (!window.confirm("You have unsaved subtitle edits. Leave without saving?")) {
                      return;
                    }
                  }
                  setTimelineDirty(false);
                  setSubView("artifacts");
                }}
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
          <span className="font-mono text-[11px] text-muted-foreground">
            r{data?.latestRevision ?? 0} · {artifacts.length}
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {subView === "artifacts" &&
            targets.map((t) => (
              <Button
                key={t.name}
                type="button"
                size="xs"
                variant="secondary"
                disabled={startingTarget !== null || activeJob?.status === "running"}
                onClick={() => void handleRunTarget(t.name)}
              >
                <Play className="size-3" /> {t.title || `make ${t.name}`}
              </Button>
            ))}
          {subView === "artifacts" && staleArtifacts.length > 0 && (
            <Button
              type="button"
              size="xs"
              variant="outline"
              disabled={cleaningStale}
              onClick={() => void handleCleanStale()}
            >
              <Trash2 className="size-3" /> Clean Stale ({staleArtifacts.length})
            </Button>
          )}
          {activeJob?.status === "running" && (
            <Button type="button" size="xs" variant="destructive" onClick={() => void handleCancelJob()}>
              <Square className="size-3" /> Cancel Job
            </Button>
          )}
          <Button
            type="button"
            size="icon-xs"
            variant="ghost"
            aria-label="Refresh artifacts"
            title="Refresh artifacts"
            disabled={refreshing}
            onClick={() => void loadArtifacts(true)}
          >
            <RefreshCw className={`size-3.5 ${refreshing ? "animate-spin" : ""}`} />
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
            onDirtyChange={setTimelineDirty}
          />
        </Suspense>
      ) : artifacts.length === 0 ? (
        <div className="rounded border border-dashed border-border p-6 text-center text-muted-foreground">
          {targets.length > 0
            ? "No artifacts collected yet. Run a declared Makefile target above to render and collect outputs."
            : "No declared artifact targets found in mawam.workspace.json."}
        </div>
      ) : (
        <div className="grid min-h-0 flex-1 gap-2.5 lg:grid-cols-[220px_1fr]">
          <div className="min-h-0 space-y-1 overflow-y-auto pr-1" role="listbox" aria-label="Collected artifacts">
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
            <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-md border border-border">
              <div
                title={`${selected.provenance} · ${selected.mediaType} · sha256:${selected.sha256}`}
                className="flex shrink-0 items-center justify-between gap-2 border-b border-border bg-muted/15 px-2.5 py-1.5"
              >
                <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                  <h3 className="truncate text-xs font-semibold">{selected.label || selected.filename}</h3>
                  <span className="truncate font-mono text-[11px] text-muted-foreground">
                    {selected.declaredPath} · {formatBytes(selected.sizeBytes)}
                    {selected.metadata.width && selected.metadata.height ? ` · ${selected.metadata.width}×${selected.metadata.height}` : ""}
                    {selected.metadata.durationSec ? ` · ${formatDurationSec(selected.metadata.durationSec)}` : ""}
                    {selected.metadata.bitRate ? ` · ${formatBitRate(selected.metadata.bitRate)}` : ""}
                  </span>
                  <Badge variant="outline" className="text-[10px]">{selected.provenance}</Badge>
                  {staleSelected && (
                    <Badge variant="secondary" className="gap-1 text-[10px] text-amber-700 dark:text-amber-300">
                      <AlertTriangle className="size-3" /> Stale (rev {selected.revision} vs {data?.latestRevision})
                    </Badge>
                  )}
                  {selected.quarantined && <Badge variant="destructive" className="text-[10px]">UNTRUSTED_QUARANTINED</Badge>}
                </div>

                <Button
                  type="button"
                  size="icon-xs"
                  variant="ghost"
                  aria-label={`Delete ${selected.filename}`}
                  disabled={deletingId === selected.id}
                  onClick={() => void handleDelete(selected.id)}
                >
                  <Trash2 className="size-3.5 text-destructive" />
                </Button>
              </div>

              <div className="flex min-h-0 flex-1 flex-col overflow-auto p-2.5">
                {selected.quarantined ? (
                  <div role="alert" className="rounded border border-destructive/40 bg-destructive/10 p-3 text-destructive">
                    {selected.error || "External artifact is quarantined and cannot be played."}
                  </div>
                ) : (
                  <Suspense fallback={<CodeEditorSkeleton label="Loading artifact viewer..." />}>
                    {(selected.viewerKind === "video" || selected.viewerKind === "audio") && (
                      <MediaPlayerViewer key={selected.id} artifact={selected} subtitleTracks={subtitleTracks} />
                    )}
                    {(selected.viewerKind === "image" || selected.viewerKind === "svg") && (
                      <ImageSvgViewer key={selected.id} artifact={selected} />
                    )}
                    {(selected.viewerKind === "pdf" || selected.viewerKind === "document") && (
                      <DocumentViewer key={selected.id} artifact={selected} />
                    )}
                    {selected.viewerKind === "model3d" && <GlbViewer key={selected.id} artifact={selected} />}
                    {selected.viewerKind === "download" && <BinaryFallbackViewer artifact={selected} />}
                  </Suspense>
                )}
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
