import { useRef, useState } from "react";
import { formatTimecodeShort, type IdeTimelineCue } from "@/domain/timeline";

type DragMode = "move" | "trim-start" | "trim-end";

interface DragState {
  cueId: string;
  mode: DragMode;
  startX: number;
  origStart: number;
  origEnd: number;
  minStart: number;
  maxEnd: number;
}

const MIN_CUE_SEC = 0.2;

function roundMs(sec: number): number {
  return Math.round(sec * 1000) / 1000;
}

export function SubtitleTrackBar({
  cues,
  durationSec,
  currentTimeSec,
  selectedCueId,
  activeCueId,
  onSelectCue,
  onSeek,
  onDragStart,
  onPreviewTiming,
  onCommitTiming,
  onCancelTiming,
}: {
  cues: readonly IdeTimelineCue[];
  durationSec: number;
  currentTimeSec: number;
  selectedCueId: string;
  activeCueId: string | null;
  onSelectCue: (cue: IdeTimelineCue) => void;
  onSeek: (sec: number) => void;
  onDragStart?: () => void;
  onPreviewTiming: (cueId: string, startSec: number, endSec: number) => void;
  onCommitTiming: () => void;
  onCancelTiming?: () => void;
}) {
  const trackRef = useRef<HTMLDivElement | null>(null);
  const dragRef = useRef<DragState | null>(null);
  const [draggingId, setDraggingId] = useState<string | null>(null);

  const maxCueEnd = cues.reduce((m, c) => Math.max(m, c.endSec), 0);
  const totalSec = Math.max(durationSec, maxCueEnd, 1);

  const pct = (sec: number) => `${Math.max(0, Math.min(100, (sec / totalSec) * 100))}%`;

  const handleRulerClick = (e: React.MouseEvent<HTMLDivElement>) => {
    const el = trackRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    if (rect.width <= 0) return;
    const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
    onSeek(roundMs(ratio * totalSec));
  };

  const beginDrag = (e: React.PointerEvent, index: number, mode: DragMode) => {
    e.stopPropagation();
    const cue = cues[index];
    if (!cue) return;
    onSelectCue(cue);
    onDragStart?.();
    const prevEnd = index > 0 ? cues[index - 1].endSec : 0;
    const nextStart = index + 1 < cues.length ? cues[index + 1].startSec : totalSec;
    dragRef.current = {
      cueId: cue.id,
      mode,
      startX: e.clientX,
      origStart: cue.startSec,
      origEnd: cue.endSec,
      minStart: prevEnd,
      maxEnd: Math.max(nextStart, cue.endSec),
    };
    setDraggingId(cue.id);
    (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
  };

  const handlePointerMove = (e: React.PointerEvent) => {
    const d = dragRef.current;
    const el = trackRef.current;
    if (!d || !el) return;
    const rect = el.getBoundingClientRect();
    if (rect.width <= 0) return;
    const deltaSec = ((e.clientX - d.startX) / rect.width) * totalSec;

    if (d.mode === "trim-start") {
      const nextStart = roundMs(Math.max(d.minStart, Math.min(d.origEnd - MIN_CUE_SEC, d.origStart + deltaSec)));
      onPreviewTiming(d.cueId, nextStart, d.origEnd);
    } else if (d.mode === "trim-end") {
      const nextEnd = roundMs(Math.min(d.maxEnd, Math.max(d.origStart + MIN_CUE_SEC, d.origEnd + deltaSec)));
      onPreviewTiming(d.cueId, d.origStart, nextEnd);
    } else {
      const span = d.origEnd - d.origStart;
      const clampedStart = roundMs(Math.max(d.minStart, Math.min(d.maxEnd - span, d.origStart + deltaSec)));
      onPreviewTiming(d.cueId, clampedStart, roundMs(clampedStart + span));
    }
  };

  const handlePointerUp = () => {
    if (!dragRef.current) return;
    dragRef.current = null;
    setDraggingId(null);
    onCommitTiming();
  };

  const handlePointerCancel = () => {
    if (!dragRef.current) return;
    dragRef.current = null;
    setDraggingId(null);
    onCancelTiming?.();
  };

  const ticks = [0, 0.25, 0.5, 0.75, 1];

  return (
    <div className="space-y-1 rounded-md border border-border bg-muted/15 p-2 select-none">
      <div className="flex items-center justify-between font-mono text-[10px] text-muted-foreground">
        <span>{formatTimecodeShort(currentTimeSec)} / {formatTimecodeShort(totalSec)}</span>
      </div>

      <div
        ref={trackRef}
        role="slider"
        aria-label="Subtitle track timeline"
        aria-valuemin={0}
        aria-valuemax={totalSec}
        aria-valuenow={currentTimeSec}
        tabIndex={0}
        onClick={handleRulerClick}
        onKeyDown={(e) => {
          if (e.key === "ArrowLeft") {
            e.preventDefault();
            onSeek(Math.max(0, roundMs(currentTimeSec - 0.5)));
          } else if (e.key === "ArrowRight") {
            e.preventDefault();
            onSeek(Math.min(totalSec, roundMs(currentTimeSec + 0.5)));
          }
        }}
        className="relative h-14 w-full cursor-pointer overflow-hidden rounded border border-border bg-background"
      >
        <div className="pointer-events-none absolute inset-x-0 top-0 flex h-3.5 justify-between border-b border-border/60 px-1.5 text-[9px] font-mono text-muted-foreground">
          {ticks.map((f) => (
            <span key={f}>{formatTimecodeShort(totalSec * f)}</span>
          ))}
        </div>

        <div className="absolute inset-x-0 bottom-0 top-4">
          {cues.map((cue, idx) => {
            const left = pct(cue.startSec);
            const width = `${Math.max(1.5, ((cue.endSec - cue.startSec) / totalSec) * 100)}%`;
            const isSelected = cue.id === selectedCueId;
            const isActive = cue.id === activeCueId;
            return (
              <div
                key={cue.id}
                style={{ left, width }}
                title={`${cue.text} (${formatTimecodeShort(cue.startSec)}–${formatTimecodeShort(cue.endSec)})`}
                onClick={(e) => {
                  e.stopPropagation();
                  onSelectCue(cue);
                  onSeek(cue.startSec);
                }}
                onPointerDown={(e) => beginDrag(e, idx, "move")}
                onPointerMove={handlePointerMove}
                onPointerUp={handlePointerUp}
                onPointerCancel={handlePointerCancel}
                className={`group absolute bottom-1 top-1 flex items-center overflow-hidden rounded border px-2 text-[11px] transition-colors ${
                  isSelected
                    ? "z-10 border-primary bg-primary/25 text-foreground"
                    : isActive
                      ? "border-emerald-500 bg-emerald-500/20 text-foreground"
                      : "border-border bg-secondary/70 text-secondary-foreground hover:bg-secondary"
                } ${draggingId === cue.id ? "cursor-grabbing" : "cursor-grab"}`}
              >
                <span
                  aria-label={`Trim start of ${cue.id}`}
                  onPointerDown={(e) => beginDrag(e, idx, "trim-start")}
                  className="absolute inset-y-0 left-0 w-1.5 cursor-ew-resize bg-transparent group-hover:bg-primary/50"
                />
                <span className="truncate font-medium">{cue.text}</span>
                <span
                  aria-label={`Trim end of ${cue.id}`}
                  onPointerDown={(e) => beginDrag(e, idx, "trim-end")}
                  className="absolute inset-y-0 right-0 w-1.5 cursor-ew-resize bg-transparent group-hover:bg-primary/50"
                />
              </div>
            );
          })}
        </div>

        <div
          aria-hidden="true"
          style={{ left: pct(currentTimeSec) }}
          className="pointer-events-none absolute inset-y-0 z-20 w-0.5 bg-rose-500"
        />
      </div>
    </div>
  );
}
