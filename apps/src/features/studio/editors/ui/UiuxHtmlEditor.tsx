import { useCallback, useRef, useState } from "react";
import {
  ChevronLeft,
  ChevronRight,
  ExternalLink,
  Film,
  Layers,
  Monitor,
  Pause,
  Play,
  Scan,
  SkipBack,
  Smartphone,
  Tablet,
  X,
} from "lucide-react";
import type { ScreenElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { composeUiuxHtml } from "@/domain/uiux-shell";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { EditableTitle } from "../EditableTitle";
import { ExportVideoDialog } from "./ExportVideoDialog";
import {
  UiuxPreviewFrame,
  type PreviewTimelineInfo,
  type UiuxPreviewFrameHandle,
} from "./UiuxPreviewFrame";
import { resolveUiuxScreenByHref } from "./uiux-navigation";

type PreviewViewport = "desktop" | "tablet" | "mobile" | "16:9" | "9:16" | "1:1";

function formatTimecode(seconds: number): string {
  const s = Math.max(0, seconds);
  const mins = Math.floor(s / 60);
  const secs = Math.floor(s % 60);
  const centis = Math.floor((s - Math.floor(s)) * 100);
  return `${String(mins).padStart(2, "0")}:${String(secs).padStart(2, "0")}.${String(centis).padStart(2, "0")}`;
}

/**
 * Full-width live preview canvas for UI/UX Prototype (`kind === "uiux"`) screens.
 * Automatically surfaces Aspect Stage presets & Motion Timeline transport when `window.__mawamTimeline` is present.
 */
export function UiuxHtmlEditor({ project, element }: { project: Project; element: ScreenElement }) {
  const openElement = useStudioStore((state) => state.openElement);
  const setUiuxShell = useProjectsStore((state) => state.setUiuxShell);
  const previewRef = useRef<UiuxPreviewFrameHandle | null>(null);
  const [viewport, setViewport] = useState<PreviewViewport>("desktop");
  const [exportVideoOpen, setExportVideoOpen] = useState(false);
  const [shellEditorOpen, setShellEditorOpen] = useState(false);
  const [shellDraft, setShellDraft] = useState("");
  const [timeline, setTimeline] = useState<PreviewTimelineInfo | null>(null);
  const [currentTime, setCurrentTime] = useState(0);
  const [isPaused, setIsPaused] = useState(false);
  const [showSafeZone, setShowSafeZone] = useState(false);

  const composedHtml = composeUiuxHtml(element, project.uiuxShell);
  const sceneCount = project.elements.filter((e) => e.kind === "screen").length;

  const handleTimelineReady = useCallback((info: PreviewTimelineInfo | null) => {
    setTimeline(info);
    if (!info) {
      setCurrentTime(0);
      setIsPaused(false);
      return;
    }
    setCurrentTime(info.time);
    setIsPaused(info.paused);
    if (info.aspect === "16:9" || info.aspect === "9:16" || info.aspect === "1:1") {
      setViewport(info.aspect);
    }
  }, []);

  const handleTimelineTick = useCallback((state: { time: number; paused: boolean }) => {
    setCurrentTime(state.time);
    setIsPaused(state.paused);
  }, []);

  const seekTo = useCallback(
    (nextTime: number) => {
      if (!timeline) return;
      const clamped = Math.min(timeline.duration, Math.max(0, nextTime));
      setCurrentTime(clamped);
      setIsPaused(true);
      previewRef.current?.seek(clamped);
    },
    [timeline],
  );

  const togglePlay = useCallback(() => {
    if (!timeline) return;
    if (isPaused) {
      if (currentTime >= timeline.duration - 0.02) {
        previewRef.current?.seek(0);
      }
      setIsPaused(false);
      previewRef.current?.play();
    } else {
      setIsPaused(true);
      previewRef.current?.pause();
    }
  }, [currentTime, isPaused, timeline]);

  const previewStageClass =
    viewport === "mobile"
      ? "w-[390px] max-w-full min-h-[640px] h-full rounded-xl border border-[#E0E2E0] bg-white shadow-xs"
      : viewport === "tablet"
        ? "w-[768px] max-w-full min-h-[640px] h-full rounded-xl border border-[#E0E2E0] bg-white shadow-xs"
        : viewport === "16:9"
          ? "aspect-video w-full max-w-[1120px] max-h-full rounded-xl border border-border bg-black shadow-sm"
          : viewport === "9:16"
            ? "aspect-[9/16] h-full max-h-[760px] rounded-xl border border-border bg-black shadow-sm"
            : viewport === "1:1"
              ? "aspect-square h-full max-h-[720px] rounded-xl border border-border bg-black shadow-sm"
              : "w-full h-full bg-white";

  const isStageCentered = viewport !== "desktop";

  return (
    <div className="flex h-full min-h-0 flex-col bg-background">
      {/* Toolbar */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border bg-card px-4 py-2">
        <div className="flex min-w-0 items-center gap-3">
          <EditableTitle projectId={project.id} elementId={element.id} name={element.name} />
          <span className="rounded-md border border-border bg-muted/50 px-2 py-0.5 font-mono text-[11px] text-muted-foreground">
            {element.route || "/"}
          </span>
          {element.shell === "app" && (
            <span className="inline-flex items-center gap-1 rounded-md border border-primary/30 bg-primary/10 px-2 py-0.5 text-[11px] font-medium text-primary">
              <Layers className="size-3" />
              App Shell
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {/* Viewport / Aspect Stage Switcher */}
          <div className="inline-flex items-center rounded-md border border-border bg-muted/40 p-0.5">
            {(
              [
                { id: "desktop", label: "Desktop", Icon: Monitor },
                { id: "tablet", label: "Tablet", Icon: Tablet },
                { id: "mobile", label: "Mobile", Icon: Smartphone },
              ] as const
            ).map(({ id, label, Icon }) => (
              <button
                key={id}
                type="button"
                title={label}
                onClick={() => setViewport(id)}
                className={`inline-flex h-6 items-center justify-center rounded px-2 text-xs transition-colors ${
                  viewport === id
                    ? "bg-background text-foreground shadow-xs"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <Icon className="size-3.5" />
              </button>
            ))}
            {timeline && (
              <>
                <span className="mx-1 h-4 w-px bg-border" />
                {timeline.supportsMultiAspect ? (
                  (["16:9", "9:16", "1:1"] as const).map((aspectId) => (
                    <button
                      key={aspectId}
                      type="button"
                      title={`${aspectId} Adaptive Motion Stage`}
                      onClick={() => {
                        setViewport(aspectId);
                        previewRef.current?.setAspect(aspectId);
                      }}
                      className={`inline-flex h-6 items-center justify-center rounded px-2 font-mono text-[11px] font-medium transition-colors ${
                        viewport === aspectId
                          ? "bg-background text-foreground shadow-xs"
                          : "text-muted-foreground hover:text-foreground"
                      }`}
                    >
                      {aspectId}
                    </button>
                  ))
                ) : (
                  <span
                    title="Single-aspect native composition"
                    className="inline-flex h-6 items-center justify-center rounded bg-background px-2 font-mono text-[11px] font-medium text-foreground shadow-xs"
                  >
                    {timeline.aspect || "16:9"} Native
                  </span>
                )}
              </>
            )}
          </div>

          {timeline && (
            <button
              type="button"
              onClick={() => setShowSafeZone((v) => !v)}
              title="Toggle Safe Area Overlay"
              className={`inline-flex h-7 items-center gap-1.5 rounded-md border px-2.5 text-xs font-medium transition-colors ${
                showSafeZone
                  ? "border-cyan-500/60 bg-cyan-500/15 text-cyan-700 dark:text-cyan-300"
                  : "border-border bg-background text-foreground hover:bg-muted"
              }`}
            >
              <Scan className="size-3.5" />
              Safe Zone
            </button>
          )}
          {project.uiuxShell && (
            <button
              type="button"
              onClick={() => {
                setShellDraft(project.uiuxShell ?? "");
                setShellEditorOpen(true);
              }}
              className="inline-flex h-7 items-center gap-1.5 rounded-md border border-border bg-background px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-muted"
            >
              <Layers className="size-3.5" />
              Edit Shell
            </button>
          )}
          <button
            type="button"
            onClick={() => setExportVideoOpen(true)}
            className="inline-flex h-7 items-center gap-1.5 rounded-md border border-border bg-background px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-muted"
          >
            <Film className="size-3.5" />
            Export Video
          </button>
          <a
            href={`/projects/${project.id}/preview?screen=${encodeURIComponent(element.id)}`}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex h-7 items-center gap-1.5 rounded-md border border-border bg-background px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-muted"
          >
            <ExternalLink className="size-3.5" />
            Full UI
          </a>
        </div>
      </div>

      {/* Live Preview Canvas */}
      <div
        className={`flex min-h-0 flex-1 overflow-auto bg-[#F0F4F9] ${
          viewport === "desktop"
            ? "items-start justify-center p-0"
            : viewport === "16:9" || viewport === "9:16" || viewport === "1:1"
              ? "items-center justify-center p-6"
              : "items-start justify-center p-6"
        }`}
      >
        <div className={`relative overflow-hidden ${previewStageClass} ${isStageCentered ? "shrink-0" : ""}`}>
          <UiuxPreviewFrame
            ref={previewRef}
            html={composedHtml}
            title={`${element.name} preview`}
            className="h-full w-full border-0 bg-transparent"
            onNavigateHref={(href) => {
              const target = resolveUiuxScreenByHref(project, href);
              if (target) openElement(target.id);
            }}
            onTimelineReady={handleTimelineReady}
            onTimelineTick={handleTimelineTick}
          />
          {showSafeZone && (viewport === "16:9" || viewport === "9:16" || viewport === "1:1") && (
            <div className="pointer-events-none absolute inset-0 z-10">
              {viewport === "16:9" && (
                <div
                  className="absolute border-2 border-dashed border-cyan-400/80"
                  style={{ left: "5%", right: "5%", top: "5.9%", bottom: "5.9%" }}
                >
                  <span className="absolute left-1.5 top-1 rounded bg-cyan-950/80 px-1.5 py-0.5 font-mono text-[10px] text-cyan-300">
                    16:9 Safe Area (96×64px)
                  </span>
                </div>
              )}
              {viewport === "9:16" && (
                <>
                  <div
                    className="absolute border-2 border-dashed border-cyan-400/80"
                    style={{ left: "5.9%", right: "14.8%", top: "11.5%", bottom: "34.9%" }}
                  >
                    <span className="absolute left-1.5 top-1 rounded bg-cyan-950/80 px-1.5 py-0.5 font-mono text-[10px] text-cyan-300">
                      9:16 Focus Safe (y 220–1250)
                    </span>
                  </div>
                  <div
                    className="absolute border border-dashed border-amber-400/80 bg-amber-400/10"
                    style={{ left: "5.9%", right: "14.8%", top: "65.1%", height: "10.4%" }}
                  >
                    <span className="absolute left-1.5 top-0.5 rounded bg-amber-950/80 px-1.5 py-0.5 font-mono text-[10px] text-amber-300">
                      Caption Band (y 1250–1450)
                    </span>
                  </div>
                  <div
                    className="absolute inset-x-0 bottom-0 border-t border-rose-400/60 bg-rose-500/10"
                    style={{ height: "25%" }}
                  >
                    <span className="absolute left-2 top-1 rounded bg-rose-950/80 px-1.5 py-0.5 font-mono text-[10px] text-rose-300">
                      Platform UI Zone (480px)
                    </span>
                  </div>
                </>
              )}
              {viewport === "1:1" && (
                <div
                  className="absolute border-2 border-dashed border-cyan-400/80"
                  style={{ inset: "6.7%" }}
                >
                  <span className="absolute left-1.5 top-1 rounded bg-cyan-950/80 px-1.5 py-0.5 font-mono text-[10px] text-cyan-300">
                    1:1 Safe Area (72px)
                  </span>
                </div>
              )}
            </div>
          )}
        </div>
      </div>

      {/* Motion Timeline Transport Bar */}
      {timeline && (
        <div className="flex shrink-0 items-center gap-3 border-t border-border bg-card px-4 py-2 text-xs">
          <div className="flex items-center gap-1">
            <button
              type="button"
              title="Reset to 0s"
              onClick={() => seekTo(0)}
              className="inline-flex size-7 items-center justify-center rounded-md border border-border bg-background text-foreground hover:bg-muted"
            >
              <SkipBack className="size-3.5" />
            </button>
            <button
              type="button"
              title="Previous Frame"
              onClick={() => seekTo(currentTime - 1 / timeline.fps)}
              className="inline-flex size-7 items-center justify-center rounded-md border border-border bg-background text-foreground hover:bg-muted"
            >
              <ChevronLeft className="size-3.5" />
            </button>
            <button
              type="button"
              title={isPaused ? "Play" : "Pause"}
              onClick={togglePlay}
              className="inline-flex size-7 items-center justify-center rounded-md bg-primary text-primary-foreground hover:bg-primary/90"
            >
              {isPaused ? <Play className="size-3.5" /> : <Pause className="size-3.5" />}
            </button>
            <button
              type="button"
              title="Next Frame"
              onClick={() => seekTo(currentTime + 1 / timeline.fps)}
              className="inline-flex size-7 items-center justify-center rounded-md border border-border bg-background text-foreground hover:bg-muted"
            >
              <ChevronRight className="size-3.5" />
            </button>
          </div>

          <input
            type="range"
            aria-label="Timeline scrubber"
            min={0}
            max={timeline.duration}
            step={1 / timeline.fps}
            value={Math.min(timeline.duration, currentTime)}
            onChange={(e) => seekTo(Number(e.target.value))}
            className="h-1.5 flex-1 cursor-pointer accent-primary"
          />

          <div className="shrink-0 font-mono text-[11px] tabular-nums text-muted-foreground">
            {formatTimecode(currentTime)} / {formatTimecode(timeline.duration)} · {timeline.fps} fps · F
            {Math.round(currentTime * timeline.fps)}
          </div>
        </div>
      )}

      {shellEditorOpen && (
        <div role="dialog" aria-modal="true" aria-label="Edit Shared App Shell" className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="flex h-[min(680px,85vh)] w-full max-w-3xl flex-col overflow-hidden rounded-lg border bg-background shadow-xl">
            <div className="flex items-center justify-between border-b px-4 py-2.5">
              <div>
                <h2 className="text-sm font-semibold">Shared App Shell</h2>
                <p className="text-[11px] text-muted-foreground">
                  Applies to every screen with <code className="font-mono">shell="app"</code>. Keep <code className="font-mono">&lt;!-- @slot:content --&gt;</code> where page content injects.
                </p>
              </div>
              <button
                type="button"
                aria-label="Close shell editor"
                onClick={() => setShellEditorOpen(false)}
                className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
              >
                <X className="size-4" />
              </button>
            </div>
            <div className="min-h-0 flex-1 p-3">
              <textarea
                aria-label="Shared App Shell HTML"
                spellCheck={false}
                value={shellDraft}
                onChange={(e) => setShellDraft(e.target.value)}
                className="h-full w-full resize-none rounded-md border border-border bg-muted/30 p-3 font-mono text-xs leading-relaxed focus:border-ring focus:outline-none"
              />
            </div>
            <div className="flex items-center justify-end gap-2 border-t px-4 py-2.5">
              <button
                type="button"
                onClick={() => setShellEditorOpen(false)}
                className="inline-flex h-8 items-center rounded-md border border-border px-3 text-xs font-medium hover:bg-muted"
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={!shellDraft.trim()}
                onClick={() => {
                  setUiuxShell(project.id, shellDraft);
                  setShellEditorOpen(false);
                }}
                className="inline-flex h-8 items-center rounded-md bg-primary px-3 text-xs font-medium text-primary-foreground hover:opacity-90 disabled:opacity-50"
              >
                Save Shell
              </button>
            </div>
          </div>
        </div>
      )}
      {exportVideoOpen && (
        <ExportVideoDialog
          open={exportVideoOpen}
          onClose={() => setExportVideoOpen(false)}
          projectId={project.id}
          screenId={element.id}
          screenName={element.name}
          screenHtml={composedHtml}
          initialDurationS={timeline?.duration}
          initialFps={timeline?.fps}
          initialAspect={timeline?.aspect}
          sceneCount={sceneCount}
        />
      )}
    </div>
  );
}
