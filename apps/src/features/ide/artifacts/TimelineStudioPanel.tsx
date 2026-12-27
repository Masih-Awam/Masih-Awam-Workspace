import { useCallback, useEffect, useState } from "react";
import {
  AlertTriangle, Lock, Play, Plus, Redo2, RefreshCw,
  Save, Scissors, Trash2, Undo2, Unlock, Upload, Download, Merge,
} from "lucide-react";
import {
  getIdeTimelineApi,
  retimeIdeTimelineApi,
  saveIdeTimelineApi,
} from "@/adapters/ide-timeline-api";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  mergeCues,
  parseSubtitlesText,
  serializeSRT,
  serializeWebVTT,
  splitCue,
  type IdeMediaInputAsset,
  type IdeMediaInputCapabilities,
  type IdeMediaTimeline,
  type IdeTimelineConflict,
  type IdeTimelineCue,
} from "@/domain/timeline";
import { VoiceRecorderPanel } from "./VoiceRecorderPanel";

export function TimelineStudioPanel({
  projectId,
  onTriggerRender,
  rendering,
}: {
  projectId: string;
  onTriggerRender: () => void;
  rendering: boolean;
}) {
  const [loading, setLoading] = useState(true);
  const [revision, setRevision] = useState(0);
  const [draft, setDraft] = useState<IdeMediaTimeline | null>(null);
  const [savedSnapshot, setSavedSnapshot] = useState<IdeMediaTimeline | null>(null);
  const [undoStack, setUndoStack] = useState<IdeMediaTimeline[]>([]);
  const [redoStack, setRedoStack] = useState<IdeMediaTimeline[]>([]);
  const [inputs, setInputs] = useState<IdeMediaInputAsset[]>([]);
  const [capabilities, setCapabilities] = useState<IdeMediaInputCapabilities | null>(null);
  const [conflicts, setConflicts] = useState<IdeTimelineConflict[]>([]);
  const [saving, setSaving] = useState(false);
  const [errMsg, setErrMsg] = useState("");
  const [statusMsg, setStatusMsg] = useState("");

  const loadTimeline = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setErrMsg("");
    const res = await getIdeTimelineApi(projectId, signal);
    if (signal?.aborted) return;
    setLoading(false);
    if (!res.ok) {
      setErrMsg(res.message);
      return;
    }
    setRevision(res.data.revision);
    setInputs(res.data.inputs);
    setCapabilities(res.data.capabilities);
    setDraft(res.data.timeline);
    setSavedSnapshot(res.data.timeline);
    setUndoStack([]);
    setRedoStack([]);
  }, [projectId]);

  useEffect(() => {
    const ac = new AbortController();
    void loadTimeline(ac.signal);
    return () => ac.abort();
  }, [loadTimeline]);

  const mutateDraft = (updater: (cur: IdeMediaTimeline) => IdeMediaTimeline) => {
    if (!draft) return;
    const next = updater(draft);
    setUndoStack((prev) => [...prev.slice(-24), draft]);
    setRedoStack([]);
    setDraft(next);
    setStatusMsg("");
  };

  const handleUndo = () => {
    if (undoStack.length === 0 || !draft) return;
    const prev = undoStack[undoStack.length - 1];
    setUndoStack((u) => u.slice(0, -1));
    setRedoStack((r) => [...r, draft]);
    setDraft(prev);
  };

  const handleRedo = () => {
    if (redoStack.length === 0 || !draft) return;
    const next = redoStack[redoStack.length - 1];
    setRedoStack((r) => r.slice(0, -1));
    setUndoStack((u) => [...u, draft]);
    setDraft(next);
  };

  const handleSave = async () => {
    if (!draft) return;
    setSaving(true);
    setErrMsg("");
    setStatusMsg("");
    const res = await saveIdeTimelineApi(projectId, revision, draft);
    setSaving(false);
    if (!res.ok) {
      setErrMsg(res.message);
      return;
    }
    setRevision(res.data.revision);
    setDraft(res.data.timeline);
    setSavedSnapshot(res.data.timeline);
    setStatusMsg(`Saved timeline at revision ${res.data.revision}.`);
  };

  const handleRetime = async () => {
    if (!draft) return;
    setSaving(true);
    setErrMsg("");
    const res = await retimeIdeTimelineApi(projectId, draft, false);
    setSaving(false);
    if (!res.ok) {
      setErrMsg(res.message);
      return;
    }
    setConflicts(res.data.conflicts ?? []);
    mutateDraft(() => res.data.timeline);
    setStatusMsg("Applied audio-driven scene retiming to draft. Save to commit before regenerating.");
  };

  const handleVoiceAccepted = (asset: IdeMediaInputAsset) => {
    setInputs((prev) => [asset, ...prev.filter((x) => x.id !== asset.id)]);
    mutateDraft((cur) => ({
      ...cur,
      timingAuthority: "narration_audio",
      voiceover: {
        inputAssetId: asset.id,
        sha256: asset.sha256,
        filename: asset.filename,
        durationSec: asset.durationSec,
        acceptedAt: new Date().toISOString(),
      },
    }));
    setStatusMsg(`Accepted voice-over ${asset.filename} (${asset.durationSec.toFixed(2)}s). Apply retiming and save.`);
  };

  const downloadText = (filename: string, content: string, mime: string) => {
    const blob = new Blob([content], { type: mime });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  };

  if (loading && !draft) {
    return <PanelListSkeleton rows={5} label="Loading subtitle and timeline workspace..." />;
  }

  if (!draft) {
    return (
      <div className="rounded border border-dashed border-border p-6 text-center text-xs text-muted-foreground">
        No <code className="font-mono">media.timeline.json</code> found in canonical source.
      </div>
    );
  }

  const dirty = JSON.stringify(draft) !== JSON.stringify(savedSnapshot);
  const acceptedAsset =
    inputs.find((i) => i.id === draft.voiceover?.inputAssetId) ?? inputs[0] ?? null;

  return (
    <div className="space-y-3 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded border border-border bg-card/60 p-2.5">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-semibold">{draft.title || "Editable Narration Timeline"}</span>
          <Badge variant="outline">rev {revision}</Badge>
          {dirty && <Badge variant="secondary">Unsaved draft</Badge>}
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <Button type="button" size="xs" variant="ghost" disabled={undoStack.length === 0} onClick={handleUndo} aria-label="Undo timeline edit">
            <Undo2 className="size-3.5" />
          </Button>
          <Button type="button" size="xs" variant="ghost" disabled={redoStack.length === 0} onClick={handleRedo} aria-label="Redo timeline edit">
            <Redo2 className="size-3.5" />
          </Button>
          <Button type="button" size="xs" variant="outline" disabled={saving} onClick={() => void handleRetime()}>
            <RefreshCw className="size-3" /> Apply Audio-Driven Retiming
          </Button>
          <Button type="button" size="xs" variant="secondary" disabled={saving || !dirty} onClick={() => void handleSave()}>
            <Save className="size-3" /> Save Timeline
          </Button>
          <Button type="button" size="xs" disabled={rendering || dirty} onClick={onTriggerRender}>
            <Play className="size-3" /> Regenerate Video
          </Button>
        </div>
      </div>

      {errMsg && (
        <div role="alert" className="rounded border border-destructive/40 bg-destructive/10 px-2.5 py-1.5 text-destructive">
          {errMsg}
        </div>
      )}
      {statusMsg && (
        <div role="status" className="rounded border border-primary/40 bg-primary/10 px-2.5 py-1.5">
          {statusMsg}
        </div>
      )}
      {conflicts.length > 0 && (
        <div role="alert" className="space-y-1 rounded border border-amber-500/40 bg-amber-500/10 px-2.5 py-2 text-amber-800 dark:text-amber-300">
          {conflicts.map((c, idx) => (
            <div key={idx} className="flex items-center gap-1.5">
              <AlertTriangle className="size-3.5 shrink-0" />
              <span>{c.message}</span>
            </div>
          ))}
        </div>
      )}

      {capabilities && (
        <VoiceRecorderPanel
          projectId={projectId}
          capabilities={capabilities}
          acceptedAsset={acceptedAsset}
          onAccepted={handleVoiceAccepted}
        />
      )}

      <div className="space-y-2 rounded border border-border p-3">
        <div className="flex items-center justify-between">
          <h3 className="font-semibold">Scenes ({draft.scenes.length})</h3>
          <span className="font-mono text-[11px] text-muted-foreground">
            Total: {(draft.scenes[draft.scenes.length - 1]?.endSec ?? 0).toFixed(2)}s · {draft.fps} fps
          </span>
        </div>
        <div className="grid gap-2 md:grid-cols-3">
          {draft.scenes.map((sc) => (
            <div key={sc.id} className="flex flex-col gap-1.5 rounded border border-border bg-muted/20 p-2">
              <div className="flex items-center justify-between gap-1">
                <span className="font-medium">{sc.title}</span>
                <Button
                  type="button"
                  size="xs"
                  variant="ghost"
                  aria-label={sc.locked ? `Unlock ${sc.title}` : `Lock ${sc.title}`}
                  onClick={() =>
                    mutateDraft((cur) => ({
                      ...cur,
                      scenes: cur.scenes.map((x) => (x.id === sc.id ? { ...x, locked: !x.locked } : x)),
                    }))
                  }
                >
                  {sc.locked ? <Lock className="size-3 text-amber-600" /> : <Unlock className="size-3" />}
                </Button>
              </div>
              <div className="font-mono text-[11px] text-muted-foreground">
                {sc.startSec.toFixed(2)}s → {sc.endSec.toFixed(2)}s ({(sc.endSec - sc.startSec).toFixed(2)}s)
              </div>
            </div>
          ))}
        </div>
      </div>

      <div className="space-y-2 rounded border border-border p-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="font-semibold">Subtitle &amp; Narration Cues ({draft.cues.length})</h3>
          <div className="flex flex-wrap items-center gap-1.5">
            <Button
              type="button"
              size="xs"
              variant="outline"
              onClick={() => {
                const lastEnd = draft.cues[draft.cues.length - 1]?.endSec ?? 0;
                const newCue: IdeTimelineCue = {
                  id: `cue-${Date.now().toString(36)}`,
                  sceneId: draft.scenes[0]?.id ?? "scene-1",
                  startSec: lastEnd,
                  endSec: Number((lastEnd + 2).toFixed(2)),
                  text: "New subtitle cue",
                };
                mutateDraft((cur) => ({ ...cur, cues: [...cur.cues, newCue] }));
              }}
            >
              <Plus className="size-3" /> Add Cue
            </Button>
            <label className="inline-flex cursor-pointer items-center gap-1 rounded border border-border px-2 py-1 text-[11px] hover:bg-accent">
              <Upload className="size-3" /> Import SRT/VTT
              <input
                type="file"
                accept=".srt,.vtt,text/vtt,text/plain"
                className="sr-only"
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  e.target.value = "";
                  if (!file) return;
                  void file.text().then((txt) => {
                    try {
                      const imported = parseSubtitlesText(txt, draft.scenes[0]?.id ?? "scene-1");
                      mutateDraft((cur) => ({ ...cur, cues: imported }));
                    } catch (err) {
                      setErrMsg(err instanceof Error ? err.message : "Invalid subtitle file");
                    }
                  });
                }}
              />
            </label>
            <Button type="button" size="xs" variant="ghost" onClick={() => downloadText("subtitles.vtt", serializeWebVTT(draft.cues, draft.language), "text/vtt")}>
              <Download className="size-3" /> WebVTT
            </Button>
            <Button type="button" size="xs" variant="ghost" onClick={() => downloadText("subtitles.srt", serializeSRT(draft.cues), "application/x-subrip")}>
              <Download className="size-3" /> SRT
            </Button>
          </div>
        </div>

        <div className="space-y-2">
          {draft.cues.map((cue, idx) => (
            <div key={cue.id} className="grid gap-2 rounded border border-border p-2 md:grid-cols-[90px_90px_110px_1fr_auto]">
              <Input
                type="number"
                step="0.1"
                min="0"
                aria-label={`Cue ${idx + 1} start`}
                className="h-7 font-mono text-xs"
                value={cue.startSec}
                onChange={(e) =>
                  mutateDraft((cur) => ({
                    ...cur,
                    cues: cur.cues.map((c) => (c.id === cue.id ? { ...c, startSec: Number(e.target.value) } : c)),
                  }))
                }
              />
              <Input
                type="number"
                step="0.1"
                min="0.1"
                aria-label={`Cue ${idx + 1} end`}
                className="h-7 font-mono text-xs"
                value={cue.endSec}
                onChange={(e) =>
                  mutateDraft((cur) => ({
                    ...cur,
                    cues: cur.cues.map((c) => (c.id === cue.id ? { ...c, endSec: Number(e.target.value) } : c)),
                  }))
                }
              />
              <select
                aria-label={`Cue ${idx + 1} scene`}
                className="h-7 rounded border border-border bg-background px-1.5 text-xs"
                value={cue.sceneId}
                onChange={(e) =>
                  mutateDraft((cur) => ({
                    ...cur,
                    cues: cur.cues.map((c) => (c.id === cue.id ? { ...c, sceneId: e.target.value } : c)),
                  }))
                }
              >
                {draft.scenes.map((sc) => (
                  <option key={sc.id} value={sc.id}>{sc.title}</option>
                ))}
              </select>
              <Input
                aria-label={`Cue ${idx + 1} text`}
                className="h-7 text-xs"
                value={cue.text}
                onChange={(e) =>
                  mutateDraft((cur) => ({
                    ...cur,
                    cues: cur.cues.map((c) => (c.id === cue.id ? { ...c, text: e.target.value } : c)),
                  }))
                }
              />
              <div className="flex items-center gap-1">
                <Button
                  type="button"
                  size="xs"
                  variant="ghost"
                  aria-label={`Split cue ${idx + 1}`}
                  onClick={() =>
                    mutateDraft((cur) => {
                      const [a, b] = splitCue(cue, `cue-${Date.now().toString(36)}`);
                      const next = [...cur.cues];
                      next.splice(idx, 1, a, b);
                      return { ...cur, cues: next };
                    })
                  }
                >
                  <Scissors className="size-3" />
                </Button>
                {idx < draft.cues.length - 1 && (
                  <Button
                    type="button"
                    size="xs"
                    variant="ghost"
                    aria-label={`Merge cue ${idx + 1}`}
                    onClick={() =>
                      mutateDraft((cur) => {
                        const merged = mergeCues(cur.cues[idx], cur.cues[idx + 1]);
                        const next = [...cur.cues];
                        next.splice(idx, 2, merged);
                        return { ...cur, cues: next };
                      })
                    }
                  >
                    <Merge className="size-3" />
                  </Button>
                )}
                <Button
                  type="button"
                  size="xs"
                  variant="ghost"
                  aria-label={`Delete cue ${idx + 1}`}
                  onClick={() =>
                    mutateDraft((cur) => ({
                      ...cur,
                      cues: cur.cues.filter((c) => c.id !== cue.id),
                    }))
                  }
                >
                  <Trash2 className="size-3 text-destructive" />
                </Button>
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
