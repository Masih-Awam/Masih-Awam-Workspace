import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  AlertTriangle,
  Download,
  Film,
  Merge,
  Plus,
  Redo2,
  RefreshCw,
  RotateCcw,
  Save,
  Scissors,
  Trash2,
  Undo2,
  Upload,
} from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { getIdeTimelineApi, saveIdeTimelineApi } from "@/features/ide/api/ide-timeline-api";
import type { IdeArtifactRecord } from "@/features/ide/domain/artifacts";
import {
  formatTimecodeShort,
  mergeCues,
  parseSubtitlesText,
  serializeSRT,
  serializeWebVTT,
  splitCue,
  validateSubtitleCues,
  type IdeMediaTimeline,
  type IdeTimelineCue,
} from "@/domain/timeline";
import { SubtitleTrackBar } from "./SubtitleTrackBar";

const DEFAULT_TIMELINE: IdeMediaTimeline = {
  schemaVersion: 1,
  title: "Project Subtitles",
  language: "en",
  cues: [],
};

function cloneTimeline(tl: IdeMediaTimeline): IdeMediaTimeline {
  return {
    ...tl,
    scenes: tl.scenes ? tl.scenes.map((s) => ({ ...s })) : undefined,
    cues: (tl.cues ?? []).map((c) => ({ ...c })),
  };
}

function downloadTextFile(filename: string, content: string, mime: string) {
  const blob = new Blob([content], { type: mime });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function TimelineStudioPanel({
  projectId,
  videos,
  latestRevision,
  onDirtyChange,
}: {
  projectId: string;
  videos: readonly IdeArtifactRecord[];
  latestRevision: number;
  onDirtyChange?: (dirty: boolean) => void;
}) {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [revision, setRevision] = useState(0);
  const [timelinePath, setTimelinePath] = useState("media.timeline.json");
  const [savedSnapshot, setSavedSnapshot] = useState<IdeMediaTimeline>(DEFAULT_TIMELINE);
  const [draft, setDraft] = useState<IdeMediaTimeline>(DEFAULT_TIMELINE);
  const [undoStack, setUndoStack] = useState<IdeMediaTimeline[]>([]);
  const [redoStack, setRedoStack] = useState<IdeMediaTimeline[]>([]);
  const [selectedCueId, setSelectedCueId] = useState("");
  const [selectedVideoId, setSelectedVideoId] = useState("");
  const [currentTime, setCurrentTime] = useState(0);
  const [videoDuration, setVideoDuration] = useState(0);
  const [errMsg, setErrMsg] = useState("");
  const [conflictMsg, setConflictMsg] = useState("");
  const [statusMsg, setStatusMsg] = useState("");

  const videoRef = useRef<HTMLVideoElement | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const liveTrackRef = useRef<TextTrack | null>(null);
  const liveTrackVideoRef = useRef<HTMLVideoElement | null>(null);
  const preDragSnapshotRef = useRef<IdeMediaTimeline | null>(null);

  const loadTimeline = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      setErrMsg("");
      const res = await getIdeTimelineApi(projectId, signal);
      if (signal?.aborted) return;
      setLoading(false);
      if (!res.ok) {
        setErrMsg(res.message);
        return;
      }
      const loaded = res.data.timeline ? cloneTimeline(res.data.timeline) : cloneTimeline(DEFAULT_TIMELINE);
      setRevision(res.data.revision);
      setTimelinePath(res.data.timelinePath || "media.timeline.json");
      setSavedSnapshot(cloneTimeline(loaded));
      setDraft(cloneTimeline(loaded));
      setUndoStack([]);
      setRedoStack([]);
      setConflictMsg("");
      setSelectedCueId(loaded.cues[0]?.id ?? "");
    },
    [projectId],
  );

  useEffect(() => {
    const ac = new AbortController();
    void Promise.resolve().then(() => {
      if (!ac.signal.aborted) void loadTimeline(ac.signal);
    });
    return () => ac.abort();
  }, [loadTimeline]);

  const selectedVideo = useMemo(
    () => videos.find((v) => v.id === selectedVideoId) ?? videos[0] ?? null,
    [videos, selectedVideoId],
  );

  useEffect(() => {
    const videoEl = videoRef.current;
    if (!videoEl || typeof videoEl.addTextTrack !== "function") return;
    if (liveTrackVideoRef.current !== videoEl) {
      liveTrackRef.current = null;
      liveTrackVideoRef.current = videoEl;
    }
    let track = liveTrackRef.current;
    if (!track) {
      track = videoEl.addTextTrack("subtitles", "Live Subtitle Preview", draft.language || "en") ?? null;
      liveTrackRef.current = track;
    }
    if (!track) return;
    track.mode = "showing";
    while (track.cues && track.cues.length > 0) {
      track.removeCue(track.cues[0]);
    }
    if (typeof VTTCue !== "function") return;
    for (const c of draft.cues) {
      if (Number.isFinite(c.startSec) && Number.isFinite(c.endSec) && c.endSec > c.startSec && c.text.trim()) {
        try {
          track.addCue(new VTTCue(c.startSec, c.endSec, c.text));
        } catch {
          // Ignore transient invalid cue during typing; inline validation surfaces the issue.
        }
      }
    }
  }, [draft.cues, draft.language, selectedVideo?.id]);

  const dirty = useMemo(() => JSON.stringify(draft) !== JSON.stringify(savedSnapshot), [draft, savedSnapshot]);

  useEffect(() => {
    onDirtyChange?.(dirty);
  }, [dirty, onDirtyChange]);

  useEffect(() => {
    if (!dirty || typeof window === "undefined") return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [dirty]);
  const validationErrors = useMemo(() => validateSubtitleCues(draft.cues), [draft.cues]);

  const activeCue = useMemo(
    () => draft.cues.find((c) => currentTime >= c.startSec && currentTime < c.endSec) ?? null,
    [draft.cues, currentTime],
  );

  const commitDraft = useCallback(
    (next: IdeMediaTimeline) => {
      setUndoStack((prev) => [...prev.slice(-29), cloneTimeline(draft)]);
      setRedoStack([]);
      setDraft(next);
      setStatusMsg("");
    },
    [draft],
  );

  const handleUndo = useCallback(() => {
    setUndoStack((prev) => {
      if (prev.length === 0) return prev;
      const target = prev[prev.length - 1];
      setRedoStack((r) => [...r, cloneTimeline(draft)]);
      setDraft(target);
      return prev.slice(0, -1);
    });
  }, [draft]);

  const handleRedo = useCallback(() => {
    setRedoStack((prev) => {
      if (prev.length === 0) return prev;
      const target = prev[prev.length - 1];
      setUndoStack((u) => [...u, cloneTimeline(draft)]);
      setDraft(target);
      return prev.slice(0, -1);
    });
  }, [draft]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey)) return;
      const key = e.key.toLowerCase();
      if (key === "z" && !e.shiftKey) {
        e.preventDefault();
        handleUndo();
      } else if ((key === "z" && e.shiftKey) || key === "y") {
        e.preventDefault();
        handleRedo();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [handleUndo, handleRedo]);

  const seekTo = (sec: number) => {
    const clamped = Math.max(0, sec);
    setCurrentTime(clamped);
    if (videoRef.current) {
      videoRef.current.currentTime = clamped;
    }
  };

  const handleCueChange = (cueId: string, patch: Partial<IdeTimelineCue>) => {
    const next = cloneTimeline(draft);
    next.cues = next.cues.map((c) => (c.id === cueId ? { ...c, ...patch } : c));
    commitDraft(next);
  };

  const handleDragStart = () => {
    if (!preDragSnapshotRef.current) {
      preDragSnapshotRef.current = cloneTimeline(draft);
    }
  };

  const handlePreviewTiming = (cueId: string, startSec: number, endSec: number) => {
    setDraft((prev) => ({
      ...prev,
      cues: prev.cues.map((c) => (c.id === cueId ? { ...c, startSec, endSec } : c)),
    }));
  };

  const handleCommitTiming = () => {
    const before = preDragSnapshotRef.current;
    preDragSnapshotRef.current = null;
    if (before && JSON.stringify(before) !== JSON.stringify(draft)) {
      setUndoStack((prev) => [...prev.slice(-29), before]);
      setRedoStack([]);
      setStatusMsg("");
    }
  };

  const handleCancelTiming = () => {
    const before = preDragSnapshotRef.current;
    preDragSnapshotRef.current = null;
    if (before) {
      setDraft(before);
    }
  };

  const handleAddCue = () => {
    const lastEnd = draft.cues.reduce((m, c) => Math.max(m, c.endSec), 0);
    const startSec = Number(lastEnd.toFixed(3));
    const endSec = Number((startSec + 2).toFixed(3));
    const newId = `cue-${Date.now().toString(36).slice(-4)}`;
    const next = cloneTimeline(draft);
    next.cues.push({ id: newId, startSec, endSec, text: "New subtitle cue" });
    commitDraft(next);
    setSelectedCueId(newId);
  };

  const handleSplitSelected = () => {
    const idx = draft.cues.findIndex((c) => c.id === selectedCueId);
    if (idx < 0) return;
    const newId = `cue-${Date.now().toString(36).slice(-4)}`;
    const [left, right] = splitCue(draft.cues[idx], newId, currentTime);
    const next = cloneTimeline(draft);
    next.cues.splice(idx, 1, left, right);
    commitDraft(next);
    setSelectedCueId(right.id);
  };

  const handleMergeSelected = () => {
    const idx = draft.cues.findIndex((c) => c.id === selectedCueId);
    if (idx < 0 || idx + 1 >= draft.cues.length) return;
    const merged = mergeCues(draft.cues[idx], draft.cues[idx + 1]);
    const next = cloneTimeline(draft);
    next.cues.splice(idx, 2, merged);
    commitDraft(next);
  };

  const handleDeleteSelected = () => {
    const idx = draft.cues.findIndex((c) => c.id === selectedCueId);
    if (idx < 0) return;
    const next = cloneTimeline(draft);
    next.cues.splice(idx, 1);
    commitDraft(next);
    setSelectedCueId(next.cues[Math.min(idx, next.cues.length - 1)]?.id ?? "");
  };

  const handleDiscard = () => {
    setDraft(cloneTimeline(savedSnapshot));
    setUndoStack([]);
    setRedoStack([]);
    setErrMsg("");
    setConflictMsg("");
    setStatusMsg("Discarded unsaved edits.");
  };

  const handleSave = async () => {
    if (validationErrors.length > 0) {
      setErrMsg(validationErrors[0]);
      return;
    }
    setSaving(true);
    setErrMsg("");
    setConflictMsg("");
    setStatusMsg("");
    const res = await saveIdeTimelineApi(projectId, revision, draft, `Update ${timelinePath}`);
    setSaving(false);
    if (!res.ok) {
      if (res.status === 409) {
        setConflictMsg(
          `Revision conflict (409): ${timelinePath} changed on the server. Your unsaved draft is preserved.`,
        );
      } else {
        setErrMsg(res.message);
      }
      return;
    }
    const saved = cloneTimeline(res.data.timeline);
    setRevision(res.data.revision);
    setSavedSnapshot(cloneTimeline(saved));
    setDraft(saved);
    setStatusMsg(`Saved ${timelinePath} at rev ${res.data.revision}`);
  };

  const handleImportFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    try {
      const raw = await file.text();
      const imported = parseSubtitlesText(raw);
      const next = cloneTimeline(draft);
      next.cues = imported;
      commitDraft(next);
      setSelectedCueId(imported[0]?.id ?? "");
      setErrMsg("");
      setStatusMsg(`Imported ${imported.length} cues`);
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : "Failed to parse subtitle file.");
    }
  };

  if (loading) {
    return <PanelListSkeleton rows={5} label="Loading subtitle editor..." />;
  }

  const selectedIdx = draft.cues.findIndex((c) => c.id === selectedCueId);
  const selectedCue = selectedIdx >= 0 ? draft.cues[selectedIdx] : null;
  const effectiveDuration = videoDuration > 0 ? videoDuration : (selectedVideo?.metadata.durationSec ?? 0);
  const videoTotal = Math.max(effectiveDuration, draft.cues.reduce((m, c) => Math.max(m, c.endSec), 0), 1);

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2.5">
      <span className="sr-only">{draft.title || "Manual Subtitle Editor"}</span>

      {/* Compact single-row editor toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-muted/15 px-2.5 py-1.5">
        <div className="flex flex-wrap items-center gap-2">
          {videos.length > 0 && (
            <label className="flex items-center gap-1.5">
              <Film className="size-3.5 text-muted-foreground" />
              <select
                aria-label="Preview video"
                value={selectedVideo?.id ?? ""}
                onChange={(e) => {
                  const nextId = e.target.value;
                  const next = videos.find((v) => v.id === nextId);
                  setSelectedVideoId(nextId);
                  setCurrentTime(0);
                  setVideoDuration(next?.metadata.durationSec ?? 0);
                }}
                className="rounded border border-border bg-background px-2 py-0.5 text-xs"
              >
                {videos.map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.label || v.filename} (r{v.revision})
                  </option>
                ))}
              </select>
            </label>
          )}
          <input
            aria-label="Subtitle language"
            title="Subtitle language"
            value={draft.language}
            onChange={(e) => commitDraft({ ...cloneTimeline(draft), language: e.target.value })}
            className="w-11 rounded border border-border bg-background px-1.5 py-0.5 text-center font-mono text-xs"
          />
          <Badge variant="outline" className="font-mono text-[10px] text-muted-foreground">
            {timelinePath} · r{revision || latestRevision}
          </Badge>
          {dirty && (
            <Badge variant="secondary" className="text-[10px] text-amber-700 dark:text-amber-300">
              Unsaved
            </Badge>
          )}
          {statusMsg && (
            <span role="status" className="text-[11px] text-emerald-600 dark:text-emerald-400">
              {statusMsg}
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-1">
          <Button type="button" size="xs" variant="outline" onClick={handleAddCue}>
            <Plus className="size-3" /> Add Cue
          </Button>
          <Button type="button" size="xs" variant="outline" disabled={!selectedCue} onClick={handleSplitSelected}>
            <Scissors className="size-3" /> Split
          </Button>
          <Button
            type="button"
            size="xs"
            variant="outline"
            disabled={selectedIdx < 0 || selectedIdx + 1 >= draft.cues.length}
            onClick={handleMergeSelected}
          >
            <Merge className="size-3" /> Merge Next
          </Button>
          <Button type="button" size="xs" variant="ghost" disabled={!selectedCue} onClick={handleDeleteSelected} aria-label="Remove cue">
            <Trash2 className="size-3" />
          </Button>
          <Button type="button" size="xs" variant="ghost" disabled={undoStack.length === 0} onClick={handleUndo} aria-label="Undo">
            <Undo2 className="size-3" />
          </Button>
          <Button type="button" size="xs" variant="ghost" disabled={redoStack.length === 0} onClick={handleRedo} aria-label="Redo">
            <Redo2 className="size-3" />
          </Button>

          <span className="mx-0.5 h-4 w-px bg-border" aria-hidden="true" />

          <input
            ref={fileInputRef}
            type="file"
            accept=".srt,.vtt,text/vtt,application/x-subrip"
            aria-label="Import SRT or WebVTT file"
            className="hidden"
            onChange={(e) => void handleImportFile(e)}
          />
          <Button type="button" size="xs" variant="outline" onClick={() => fileInputRef.current?.click()}>
            <Upload className="size-3" /> Import
          </Button>
          <Button
            type="button"
            size="xs"
            variant="outline"
            disabled={draft.cues.length === 0}
            onClick={() => downloadTextFile(`${projectId}-subtitles.vtt`, serializeWebVTT(draft.cues, draft.language), "text/vtt;charset=utf-8")}
          >
            <Download className="size-3" /> Export VTT
          </Button>
          <Button
            type="button"
            size="xs"
            variant="outline"
            disabled={draft.cues.length === 0}
            onClick={() => downloadTextFile(`${projectId}-subtitles.srt`, serializeSRT(draft.cues), "application/x-subrip;charset=utf-8")}
          >
            <Download className="size-3" /> Export SRT
          </Button>
          <Button type="button" size="xs" variant="ghost" disabled={!dirty || saving} onClick={handleDiscard}>
            <RotateCcw className="size-3" /> Discard
          </Button>
          <Button
            type="button"
            size="xs"
            disabled={saving || validationErrors.length > 0 || (!dirty && !conflictMsg)}
            onClick={() => void handleSave()}
          >
            <Save className="size-3" /> {saving ? "Saving..." : "Save Subtitles"}
          </Button>
        </div>
      </div>

      {/* Inline alerts (only shown when present) */}
      {conflictMsg && (
        <div role="alert" className="flex flex-wrap items-center justify-between gap-2 rounded border border-amber-500/50 bg-amber-500/10 px-3 py-1.5 text-xs text-amber-800 dark:text-amber-200">
          <span className="flex items-center gap-1.5">
            <AlertTriangle className="size-3.5 shrink-0" />
            {conflictMsg}
          </span>
          <Button type="button" size="xs" variant="outline" onClick={() => void loadTimeline()}>
            <RefreshCw className="size-3" /> Reload Latest
          </Button>
        </div>
      )}

      {(errMsg || validationErrors.length > 0) && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded border border-destructive/40 bg-destructive/10 px-3 py-1.5 text-xs text-destructive">
          <span>{errMsg || validationErrors[0]}</span>
          {errMsg && (
            <Button type="button" size="xs" variant="ghost" onClick={() => setErrMsg("")}>Dismiss</Button>
          )}
        </div>
      )}

      {/* Split Workspace: Left Video Monitor · Right Cue List */}
      <div className="grid min-h-0 gap-3 lg:grid-cols-[minmax(0,1.15fr)_minmax(340px,0.85fr)]">
        <div className="relative flex min-h-[240px] items-center justify-center overflow-hidden rounded-md border border-border bg-black">
          {selectedVideo?.contentUrl ? (
            <>
              <video
                ref={videoRef}
                key={selectedVideo.id}
                src={selectedVideo.contentUrl}
                controls
                playsInline
                preload="metadata"
                aria-label={`Subtitle preview video ${selectedVideo.filename}`}
                className="max-h-[360px] w-full"
                onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime)}
                onLoadedMetadata={(e) => {
                  if (Number.isFinite(e.currentTarget.duration) && e.currentTarget.duration > 0) {
                    setVideoDuration(e.currentTarget.duration);
                  }
                }}
              />
              {activeCue && (
                <div
                  data-testid="live-subtitle-overlay"
                  className="pointer-events-none absolute bottom-10 left-1/2 max-w-[85%] -translate-x-1/2 rounded bg-black/80 px-3 py-1 text-center text-xs font-medium text-white shadow"
                >
                  {activeCue.text}
                </div>
              )}
            </>
          ) : (
            <p className="p-4 text-center text-xs text-muted-foreground">
              No rendered video artifact yet.
            </p>
          )}
        </div>

        <div className="flex max-h-[360px] min-h-[240px] flex-col gap-1.5 overflow-y-auto rounded-md border border-border bg-muted/10 p-2">
          {draft.cues.length === 0 ? (
            <div className="flex flex-1 items-center justify-center p-4 text-center text-xs text-muted-foreground">
              No cues yet. Click Add Cue or Import.
            </div>
          ) : (
            draft.cues.map((cue, index) => {
              const isSelected = cue.id === selectedCueId;
              const isActive = cue.id === activeCue?.id;
              return (
                <div
                  key={cue.id}
                  onClick={() => {
                    setSelectedCueId(cue.id);
                    seekTo(cue.startSec);
                  }}
                  className={`space-y-1 rounded border border-l-2 p-2 transition-colors ${
                    isSelected
                      ? "border-border border-l-primary bg-accent/40"
                      : isActive
                        ? "border-border border-l-emerald-500 bg-emerald-500/10"
                        : "border-border/70 border-l-transparent bg-background/60 hover:bg-accent/20"
                  }`}
                >
                  <div className="flex items-center justify-between gap-2 font-mono text-[10px]">
                    <span className="font-semibold text-muted-foreground">
                      #{index + 1} · {formatTimecodeShort(Math.max(0, cue.endSec - cue.startSec))}
                    </span>
                    <div className="flex items-center gap-1" onClick={(e) => e.stopPropagation()}>
                      <input
                        type="number"
                        step="0.05"
                        min="0"
                        aria-label={`Start time for ${cue.id}`}
                        value={cue.startSec}
                        onChange={(e) => handleCueChange(cue.id, { startSec: Number(e.target.value) })}
                        className="w-16 rounded border border-border bg-background px-1 py-0.5 text-[11px]"
                      />
                      <span className="text-muted-foreground">–</span>
                      <input
                        type="number"
                        step="0.05"
                        min="0"
                        aria-label={`End time for ${cue.id}`}
                        value={cue.endSec}
                        onChange={(e) => handleCueChange(cue.id, { endSec: Number(e.target.value) })}
                        className="w-16 rounded border border-border bg-background px-1 py-0.5 text-[11px]"
                      />
                    </div>
                  </div>
                  <textarea
                    rows={2}
                    aria-label={`Subtitle text for ${cue.id}`}
                    value={cue.text}
                    onClick={(e) => e.stopPropagation()}
                    onChange={(e) => handleCueChange(cue.id, { text: e.target.value })}
                    className="w-full resize-none rounded border border-border/70 bg-background px-2 py-1 text-xs focus:border-ring focus:outline-none"
                  />
                </div>
              );
            })
          )}
        </div>
      </div>

      {/* Docked Visual Subtitle Track */}
      <SubtitleTrackBar
        cues={draft.cues}
        durationSec={videoTotal}
        currentTimeSec={currentTime}
        selectedCueId={selectedCueId}
        activeCueId={activeCue?.id ?? null}
        onSelectCue={(c) => setSelectedCueId(c.id)}
        onSeek={seekTo}
        onDragStart={handleDragStart}
        onPreviewTiming={handlePreviewTiming}
        onCommitTiming={handleCommitTiming}
        onCancelTiming={handleCancelTiming}
      />
    </div>
  );
}
