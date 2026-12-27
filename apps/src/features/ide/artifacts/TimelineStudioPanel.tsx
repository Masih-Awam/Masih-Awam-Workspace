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
import { getIdeTimelineApi, saveIdeTimelineApi } from "@/adapters/ide-timeline-api";
import type { IdeArtifactRecord } from "@/domain/artifacts";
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
}: {
  projectId: string;
  videos: readonly IdeArtifactRecord[];
  latestRevision: number;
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
    void loadTimeline(ac.signal);
    return () => ac.abort();
  }, [loadTimeline]);

  useEffect(() => {
    if (videos.length === 0) {
      setSelectedVideoId("");
      return;
    }
    setSelectedVideoId((prev) => (prev && videos.some((v) => v.id === prev) ? prev : videos[0].id));
  }, [videos]);

  const selectedVideo = useMemo(
    () => videos.find((v) => v.id === selectedVideoId) ?? videos[0] ?? null,
    [videos, selectedVideoId],
  );

  useEffect(() => {
    setCurrentTime(0);
    setVideoDuration(selectedVideo?.metadata.durationSec ?? 0);
  }, [selectedVideo?.id, selectedVideo?.metadata.durationSec]);

  // Synchronize live VTTCue preview on the selected <video> without rerendering.
  useEffect(() => {
    const videoEl = videoRef.current;
    if (!videoEl || typeof videoEl.addTextTrack !== "function") return;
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

  const handlePreviewTiming = (cueId: string, startSec: number, endSec: number) => {
    setDraft((prev) => ({
      ...prev,
      cues: prev.cues.map((c) => (c.id === cueId ? { ...c, startSec, endSec } : c)),
    }));
  };

  const handleCommitTiming = () => {
    setUndoStack((prev) => [...prev.slice(-29), cloneTimeline(draft)]);
    setRedoStack([]);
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
    setStatusMsg("Discarded unsaved subtitle edits.");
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
          `Revision conflict (409): ${timelinePath} changed on the server while you were editing. Your unsaved draft is preserved below.`,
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
    setStatusMsg(`Saved ${timelinePath} at rev ${res.data.revision}.`);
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
      setStatusMsg(`Imported ${imported.length} cues from ${file.name}.`);
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : "Failed to parse subtitle file.");
    }
  };

  if (loading) {
    return <PanelListSkeleton rows={5} label="Loading manual subtitle editor..." />;
  }

  const selectedIdx = draft.cues.findIndex((c) => c.id === selectedCueId);
  const selectedCue = selectedIdx >= 0 ? draft.cues[selectedIdx] : null;
  const videoTotal = Math.max(videoDuration, draft.cues.reduce((m, c) => Math.max(m, c.endSec), 0), 1);

  return (
    <div className="space-y-3">
      {/* Header & Video Binding */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded border border-border bg-muted/20 p-2.5">
        <div className="space-y-0.5">
          <div className="flex flex-wrap items-center gap-1.5">
            <h3 className="text-sm font-semibold">{draft.title || "Manual Subtitle Editor"}</h3>
            <Badge variant="outline" className="font-mono text-[10px]">{timelinePath}</Badge>
            <Badge variant="secondary" className="font-mono text-[10px]">source rev {revision || latestRevision}</Badge>
            {dirty && <Badge variant="secondary" className="text-amber-700 dark:text-amber-300">Unsaved draft</Badge>}
          </div>
          <p className="text-[11px] text-muted-foreground">
            Edit subtitle text &amp; timing manually and preview directly on the selected video without rerendering.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <label className="flex items-center gap-1 text-[11px]">
            <span className="text-muted-foreground">Lang</span>
            <input
              aria-label="Subtitle language"
              value={draft.language}
              onChange={(e) => commitDraft({ ...cloneTimeline(draft), language: e.target.value })}
              className="w-14 rounded border border-border bg-background px-1.5 py-0.5 font-mono text-xs"
            />
          </label>
          {videos.length > 0 && (
            <label className="flex items-center gap-1 text-[11px]">
              <Film className="size-3.5 text-muted-foreground" />
              <select
                aria-label="Preview video"
                value={selectedVideo?.id ?? ""}
                onChange={(e) => setSelectedVideoId(e.target.value)}
                className="rounded border border-border bg-background px-2 py-1 text-xs"
              >
                {videos.map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.label || v.filename} (rendered rev {v.revision})
                  </option>
                ))}
              </select>
            </label>
          )}
        </div>
      </div>

      {/* Alerts */}
      {conflictMsg && (
        <div role="alert" className="flex flex-wrap items-center justify-between gap-2 rounded border border-amber-500/50 bg-amber-500/10 px-3 py-2 text-xs text-amber-800 dark:text-amber-200">
          <span className="flex items-center gap-1.5">
            <AlertTriangle className="size-3.5 shrink-0" />
            {conflictMsg}
          </span>
          <Button type="button" size="xs" variant="outline" onClick={() => void loadTimeline()}>
            <RefreshCw className="size-3" /> Reload Latest
          </Button>
        </div>
      )}

      {errMsg && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
          <span>{errMsg}</span>
          <Button type="button" size="xs" variant="ghost" onClick={() => setErrMsg("")}>Dismiss</Button>
        </div>
      )}

      {validationErrors.length > 0 && (
        <div role="status" className="rounded border border-amber-500/40 bg-amber-500/10 px-3 py-1.5 text-[11px] text-amber-800 dark:text-amber-200">
          Validation: {validationErrors[0]}
        </div>
      )}

      {statusMsg && (
        <div role="status" className="rounded border border-emerald-500/40 bg-emerald-500/10 px-3 py-1.5 text-[11px] text-emerald-700 dark:text-emerald-300">
          {statusMsg}
        </div>
      )}

      {/* Video Player + Live Caption Preview */}
      {selectedVideo?.contentUrl ? (
        <div className="relative overflow-hidden rounded border border-border bg-black">
          <video
            ref={videoRef}
            key={selectedVideo.id}
            src={selectedVideo.contentUrl}
            controls
            playsInline
            preload="metadata"
            aria-label={`Subtitle preview video ${selectedVideo.filename}`}
            className="max-h-64 w-full"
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
              className="pointer-events-none mx-auto mb-2 max-w-[90%] rounded bg-black/80 px-2.5 py-1 text-center text-xs font-medium text-white"
            >
              {activeCue.text}
            </div>
          )}
        </div>
      ) : (
        <div className="rounded border border-dashed border-border p-4 text-center text-xs text-muted-foreground">
          No rendered video artifact selected yet. You can still edit, import, and export subtitle cues below.
        </div>
      )}

      {/* Visual Subtitle Track */}
      <SubtitleTrackBar
        cues={draft.cues}
        durationSec={videoTotal}
        currentTimeSec={currentTime}
        selectedCueId={selectedCueId}
        activeCueId={activeCue?.id ?? null}
        onSelectCue={(c) => setSelectedCueId(c.id)}
        onSeek={seekTo}
        onPreviewTiming={handlePreviewTiming}
        onCommitTiming={handleCommitTiming}
      />

      {/* Premiere Pro-inspired Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-1.5 rounded border border-border bg-muted/10 p-2">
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
          <Button type="button" size="xs" variant="outline" disabled={!selectedCue} onClick={handleDeleteSelected}>
            <Trash2 className="size-3" /> Remove
          </Button>
          <Button type="button" size="xs" variant="ghost" disabled={undoStack.length === 0} onClick={handleUndo} aria-label="Undo">
            <Undo2 className="size-3" /> Undo
          </Button>
          <Button type="button" size="xs" variant="ghost" disabled={redoStack.length === 0} onClick={handleRedo} aria-label="Redo">
            <Redo2 className="size-3" /> Redo
          </Button>
        </div>

        <div className="flex flex-wrap items-center gap-1">
          <input
            ref={fileInputRef}
            type="file"
            accept=".srt,.vtt,text/vtt,application/x-subrip"
            aria-label="Import SRT or WebVTT file"
            className="hidden"
            onChange={(e) => void handleImportFile(e)}
          />
          <Button type="button" size="xs" variant="outline" onClick={() => fileInputRef.current?.click()}>
            <Upload className="size-3" /> Import SRT/VTT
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

      {/* Cue List */}
      {draft.cues.length === 0 ? (
        <div className="rounded border border-dashed border-border p-4 text-center text-xs text-muted-foreground">
          No subtitle cues yet. Click <strong>Add Cue</strong> or <strong>Import SRT/VTT</strong> to start editing.
        </div>
      ) : (
        <div className="max-h-72 space-y-1.5 overflow-y-auto pr-1">
          {draft.cues.map((cue, index) => {
            const isSelected = cue.id === selectedCueId;
            const isActive = cue.id === activeCue?.id;
            return (
              <div
                key={cue.id}
                onClick={() => {
                  setSelectedCueId(cue.id);
                  seekTo(cue.startSec);
                }}
                className={`space-y-1.5 rounded border p-2 transition-colors ${
                  isSelected
                    ? "border-primary bg-accent/40"
                    : isActive
                      ? "border-emerald-500/70 bg-emerald-500/10"
                      : "border-border hover:bg-accent/20"
                }`}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5 font-mono text-[10px]">
                    <span className="font-semibold">#{index + 1}</span>
                    <span className="text-muted-foreground">{cue.id}</span>
                    {isActive && <Badge variant="secondary" className="text-[9px]">Active</Badge>}
                  </div>
                  <div className="flex items-center gap-1.5 font-mono text-[11px]" onClick={(e) => e.stopPropagation()}>
                    <label className="flex items-center gap-1">
                      <span className="text-muted-foreground">In</span>
                      <input
                        type="number"
                        step="0.05"
                        min="0"
                        aria-label={`Start time for ${cue.id}`}
                        value={cue.startSec}
                        onChange={(e) => handleCueChange(cue.id, { startSec: Number(e.target.value) })}
                        className="w-20 rounded border border-border bg-background px-1.5 py-0.5 text-xs"
                      />
                    </label>
                    <label className="flex items-center gap-1">
                      <span className="text-muted-foreground">Out</span>
                      <input
                        type="number"
                        step="0.05"
                        min="0"
                        aria-label={`End time for ${cue.id}`}
                        value={cue.endSec}
                        onChange={(e) => handleCueChange(cue.id, { endSec: Number(e.target.value) })}
                        className="w-20 rounded border border-border bg-background px-1.5 py-0.5 text-xs"
                      />
                    </label>
                    <span className="text-[10px] text-muted-foreground">
                      ({formatTimecodeShort(Math.max(0, cue.endSec - cue.startSec))})
                    </span>
                  </div>
                </div>
                <textarea
                  rows={2}
                  aria-label={`Subtitle text for ${cue.id}`}
                  value={cue.text}
                  onClick={(e) => e.stopPropagation()}
                  onChange={(e) => handleCueChange(cue.id, { text: e.target.value })}
                  className="w-full rounded border border-border bg-background px-2 py-1 text-xs"
                />
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
