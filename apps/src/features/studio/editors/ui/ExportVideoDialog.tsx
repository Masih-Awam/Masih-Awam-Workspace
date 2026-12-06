import { useEffect, useRef, useState } from "react";
import { Download, Film, Loader2, Music, Video, X } from "lucide-react";
import {
  installToolchainApi,
  listToolchainsApi,
  renderScreenVideo,
  type ToolchainItem,
} from "../../../../adapters/codegen-api";

interface ExportVideoDialogProps {
  open: boolean;
  onClose: () => void;
  projectId: string;
  screenId: string;
  screenName: string;
  screenHtml: string;
  initialDurationS?: number;
  initialFps?: number;
  initialAspect?: string | null;
  sceneCount?: number;
}

const ASPECT_PRESETS = [
  { id: "16:9", label: "16:9 · 1280×720", width: 1280, height: 720 },
  { id: "1080p", label: "16:9 · 1920×1080", width: 1920, height: 1080 },
  { id: "9:16", label: "9:16 · 1080×1920", width: 1080, height: 1920 },
  { id: "1:1", label: "1:1 · 1080×1080", width: 1080, height: 1080 },
] as const;

const MAX_AUDIO_BYTES = 15 * 1024 * 1024;

function triggerDownload(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 5000);
}

function readFileAsBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const result = typeof reader.result === "string" ? reader.result : "";
      const comma = result.indexOf(",");
      resolve(comma >= 0 ? result.slice(comma + 1) : result);
    };
    reader.onerror = () => reject(new Error("Failed to read audio file."));
    reader.readAsDataURL(file);
  });
}

function mapAspectToPreset(aspect?: string | null): (typeof ASPECT_PRESETS)[number]["id"] {
  if (aspect === "9:16") return "9:16";
  if (aspect === "1:1") return "1:1";
  if (aspect === "16:9") return "1080p";
  return "16:9";
}

export function ExportVideoDialog({
  open,
  onClose,
  projectId,
  screenId,
  screenName,
  screenHtml,
  initialDurationS,
  initialFps,
  initialAspect,
  sceneCount = 1,
}: ExportVideoDialogProps) {
  const [presetId, setPresetId] = useState<(typeof ASPECT_PRESETS)[number]["id"]>(() =>
    mapAspectToPreset(initialAspect),
  );
  const [format, setFormat] = useState<"mp4" | "webm-alpha">("mp4");
  const [allScenes, setAllScenes] = useState(false);
  const [fps, setFps] = useState<number>(initialFps || 30);
  const [durationS, setDurationS] = useState<number>(() =>
    initialDurationS ? Math.min(180, Math.max(1, Math.round(initialDurationS * 10) / 10)) : 5,
  );
  const [audioFile, setAudioFile] = useState<File | null>(null);
  const [videoToolchain, setVideoToolchain] = useState<ToolchainItem | null>(null);
  const [loadingStatus, setLoadingStatus] = useState(true);
  const [installing, setInstalling] = useState(false);
  const [rendering, setRendering] = useState(false);
  const [capturingWebm, setCapturingWebm] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);
  const captureFrameRef = useRef<HTMLIFrameElement | null>(null);
  const audioInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (!open) return;
    let active = true;
    listToolchainsApi()
      .then((items) => {
        if (active) setVideoToolchain(items.find((t) => t.stack === "video") ?? null);
      })
      .finally(() => {
        if (active) setLoadingStatus(false);
      });
    return () => {
      active = false;
    };
  }, [open]);

  if (!open) return null;

  const preset = ASPECT_PRESETS.find((p) => p.id === presetId) ?? ASPECT_PRESETS[0];
  const isInstalled = Boolean(videoToolchain?.installed);

  async function handleInstallToolchain() {
    setErrorMsg(null);
    setStatusMsg("Installing video renderer...");
    setInstalling(true);
    const res = await installToolchainApi("video");
    setInstalling(false);
    if (!res.ok) {
      setStatusMsg(null);
      setErrorMsg(res.message);
      return;
    }
    setVideoToolchain(res.item);
    setStatusMsg("Renderer ready.");
  }

  async function handleStudioRender() {
    setErrorMsg(null);
    let audioBase64: string | undefined;
    let audioExt: string | undefined;
    if (audioFile) {
      if (audioFile.size > MAX_AUDIO_BYTES) {
        setErrorMsg("Audio file exceeds 15 MB.");
        return;
      }
      const extMatch = audioFile.name.toLowerCase().match(/\.(mp3|wav|m4a|ogg|aac|webm)$/);
      if (!extMatch) {
        setErrorMsg("Use .mp3, .wav, .m4a, .ogg, .aac, or .webm.");
        return;
      }
      audioExt = `.${extMatch[1]}`;
      audioBase64 = await readFileAsBase64(audioFile);
    }

    setStatusMsg(allScenes ? `Rendering ${sceneCount} scenes...` : "Rendering video...");
    setRendering(true);
    const res = await renderScreenVideo(projectId, screenId, {
      width: preset.width,
      height: preset.height,
      fps,
      durationS,
      format,
      allScenes,
      audioBase64,
      audioExt,
    });
    setRendering(false);
    if (!res.ok) {
      setStatusMsg(null);
      if (res.code === "toolchain_not_installed") {
        setVideoToolchain((prev) => (prev ? { ...prev, installed: "" } : null));
      }
      setErrorMsg(res.message);
      return;
    }
    triggerDownload(res.blob, res.filename);
    setStatusMsg(`Saved ${res.filename} (${(res.blob.size / 1024 / 1024).toFixed(1)} MB)`);
  }

  async function handleQuickCaptureWebm() {
    const iframe = captureFrameRef.current;
    if (!iframe) return;
    setErrorMsg(null);
    setStatusMsg(`Capturing ${durationS}s WebM...`);
    setCapturingWebm(true);

    const cleanup = () => {
      window.removeEventListener("message", onMessage);
      setCapturingWebm(false);
    };

    const onMessage = (event: MessageEvent) => {
      if (event.origin !== window.location.origin) return;
      const data = event.data as
        | { type?: string; mimeType?: string; buffer?: ArrayBuffer; error?: string }
        | undefined;
      if (!data) return;
      if (data.type === "preview-shell-ready") {
        iframe.contentWindow?.postMessage({ type: "render", html: screenHtml }, window.location.origin);
        setTimeout(() => {
          iframe.contentWindow?.postMessage(
            { type: "preview-record-canvas", fps, durationS },
            window.location.origin,
          );
        }, 700);
        return;
      }
      if (data.type === "preview-record-complete" && data.buffer) {
        const blob = new Blob([data.buffer], { type: data.mimeType || "video/webm" });
        const safeName = (screenName || "screen").replace(/[^a-zA-Z0-9_-]+/g, "-").replace(/^-|-$/g, "") || "screen";
        triggerDownload(blob, `${safeName}.webm`);
        setStatusMsg(`Saved ${safeName}.webm`);
        cleanup();
        return;
      }
      if (data.type === "preview-record-error") {
        setStatusMsg(null);
        setErrorMsg(
          data.error === "no_canvas_or_mediarecorder"
            ? "Canvas WebM requires a <canvas> element. Use Export MP4 instead."
            : data.error || "Capture failed.",
        );
        cleanup();
      }
    };

    window.addEventListener("message", onMessage);
    iframe.src = `/api/runtime/_preview-shell?capture=${Date.now()}`;
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs">
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Export video"
        className="w-full max-w-md overflow-hidden rounded-xl border border-border/80 bg-card text-card-foreground shadow-2xl"
      >
        {/* Header */}
        <div className="flex items-center justify-between gap-3 border-b border-border/60 px-4 py-3">
          <div className="flex min-w-0 items-center gap-2">
            <Film className="size-4 shrink-0 text-muted-foreground" />
            <span className="text-[13px] font-medium">Export video</span>
            <span className="truncate text-xs text-muted-foreground">· {screenName || "Screen"}</span>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-md p-1 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
            aria-label="Close"
          >
            <X className="size-3.5" />
          </button>
        </div>

        {/* Property Rows */}
        <div className="space-y-2.5 px-4 py-3.5 text-xs">
          <div className="grid grid-cols-[84px_1fr] items-center gap-3">
            <span className="text-muted-foreground">Size</span>
            <select
              value={presetId}
              onChange={(e) => setPresetId(e.target.value as typeof presetId)}
              className="h-7 w-full rounded-md border border-border bg-background px-2 font-mono text-[11px] focus:border-ring focus:outline-none"
            >
              {ASPECT_PRESETS.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.label}
                </option>
              ))}
            </select>
          </div>

          <div className="grid grid-cols-[84px_1fr] items-center gap-3">
            <span className="text-muted-foreground">Format</span>
            <div className="grid grid-cols-2 rounded-md border border-border bg-muted/40 p-0.5">
              {(
                [
                  { id: "mp4", label: "MP4" },
                  { id: "webm-alpha", label: "WebM Alpha" },
                ] as const
              ).map((opt) => (
                <button
                  key={opt.id}
                  type="button"
                  onClick={() => setFormat(opt.id)}
                  className={`h-6 rounded text-[11px] font-medium transition-colors ${
                    format === opt.id
                      ? "bg-background text-foreground shadow-xs"
                      : "text-muted-foreground hover:text-foreground"
                  }`}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          </div>

          <div className="grid grid-cols-[84px_1fr] items-center gap-3">
            <span className="text-muted-foreground">Timing</span>
            <div className="grid grid-cols-2 gap-2">
              <select
                value={fps}
                onChange={(e) => setFps(Number(e.target.value))}
                className="h-7 w-full rounded-md border border-border bg-background px-2 font-mono text-[11px] focus:border-ring focus:outline-none"
              >
                <option value={24}>24 fps</option>
                <option value={30}>30 fps</option>
                <option value={60}>60 fps</option>
              </select>
              {allScenes ? (
                <div className="flex h-7 items-center rounded-md border border-border bg-muted/30 px-2 font-mono text-[11px] text-muted-foreground">
                  Auto / scene
                </div>
              ) : (
                <div className="relative">
                  <input
                    type="number"
                    min={1}
                    max={180}
                    step="0.5"
                    value={durationS}
                    onChange={(e) => setDurationS(Math.min(180, Math.max(1, Number(e.target.value) || 5)))}
                    className="h-7 w-full rounded-md border border-border bg-background pl-2 pr-5 font-mono text-[11px] focus:border-ring focus:outline-none"
                  />
                  <span className="pointer-events-none absolute right-2 top-1/2 -translate-y-1/2 font-mono text-[10px] text-muted-foreground">
                    s
                  </span>
                </div>
              )}
            </div>
          </div>

          {sceneCount > 1 && (
            <div className="grid grid-cols-[84px_1fr] items-center gap-3">
              <span className="text-muted-foreground">Scope</span>
              <div className="grid grid-cols-2 rounded-md border border-border bg-muted/40 p-0.5">
                <button
                  type="button"
                  onClick={() => setAllScenes(false)}
                  className={`h-6 rounded text-[11px] font-medium transition-colors ${
                    !allScenes
                      ? "bg-background text-foreground shadow-xs"
                      : "text-muted-foreground hover:text-foreground"
                  }`}
                >
                  Current
                </button>
                <button
                  type="button"
                  onClick={() => setAllScenes(true)}
                  className={`h-6 rounded text-[11px] font-medium transition-colors ${
                    allScenes
                      ? "bg-background text-foreground shadow-xs"
                      : "text-muted-foreground hover:text-foreground"
                  }`}
                >
                  All ({sceneCount})
                </button>
              </div>
            </div>
          )}

          <div className="grid grid-cols-[84px_1fr] items-center gap-3">
            <span className="text-muted-foreground">Audio</span>
            <div>
              <input
                ref={audioInputRef}
                type="file"
                accept=".mp3,.wav,.m4a,.ogg,.aac,.webm"
                className="hidden"
                onChange={(e) => {
                  setAudioFile(e.target.files?.[0] ?? null);
                  setErrorMsg(null);
                }}
              />
              {audioFile ? (
                <div className="flex h-7 items-center justify-between gap-2 rounded-md border border-border bg-muted/30 px-2">
                  <span className="flex min-w-0 items-center gap-1.5 truncate text-[11px]">
                    <Music className="size-3 shrink-0 text-muted-foreground" />
                    <span className="truncate">{audioFile.name}</span>
                  </span>
                  <button
                    type="button"
                    onClick={() => {
                      setAudioFile(null);
                      if (audioInputRef.current) audioInputRef.current.value = "";
                    }}
                    className="shrink-0 text-muted-foreground hover:text-foreground"
                    aria-label="Remove audio"
                  >
                    <X className="size-3" />
                  </button>
                </div>
              ) : (
                <button
                  type="button"
                  onClick={() => audioInputRef.current?.click()}
                  className="inline-flex h-7 items-center gap-1.5 rounded-md border border-border bg-background px-2.5 text-[11px] font-medium text-foreground transition-colors hover:bg-muted"
                >
                  <Music className="size-3 text-muted-foreground" />
                  Attach audio
                </button>
              )}
            </div>
          </div>

          {statusMsg && (
            <div className="rounded-md border border-border/70 bg-muted/40 px-2.5 py-1.5 text-[11px] text-foreground">
              {statusMsg}
            </div>
          )}
          {errorMsg && (
            <div className="rounded-md border border-destructive/40 bg-destructive/10 px-2.5 py-1.5 text-[11px] text-destructive">
              {errorMsg}
            </div>
          )}
        </div>

        {/* Footer */}
        <div className="flex items-center justify-between gap-2 border-t border-border/60 bg-muted/20 px-4 py-2.5">
          <div className="flex items-center gap-2.5">
            <span className="inline-flex items-center gap-1.5 text-[11px] text-muted-foreground">
              <span
                className={`size-1.5 rounded-full ${
                  loadingStatus ? "bg-muted-foreground/50" : isInstalled ? "bg-emerald-500" : "bg-amber-500"
                }`}
              />
              {loadingStatus ? "Checking" : isInstalled ? "Ready" : "Not installed"}
            </span>
            <button
              type="button"
              disabled={capturingWebm || rendering}
              onClick={handleQuickCaptureWebm}
              title="Instant browser capture for <canvas> scenes"
              className="text-[11px] text-muted-foreground underline-offset-2 hover:text-foreground hover:underline disabled:opacity-50"
            >
              {capturingWebm ? "Capturing..." : "Canvas WebM"}
            </button>
          </div>

          {!isInstalled ? (
            <button
              type="button"
              disabled={installing || loadingStatus}
              onClick={handleInstallToolchain}
              className="inline-flex h-7 items-center gap-1.5 rounded-md bg-primary px-3 text-xs font-medium text-primary-foreground transition-opacity hover:opacity-90 disabled:opacity-50"
            >
              {installing ? <Loader2 className="size-3.5 animate-spin" /> : <Download className="size-3.5" />}
              {installing ? "Installing..." : "Install renderer"}
            </button>
          ) : (
            <button
              type="button"
              disabled={rendering || capturingWebm}
              onClick={handleStudioRender}
              className="inline-flex h-7 items-center gap-1.5 rounded-md bg-primary px-3 text-xs font-medium text-primary-foreground transition-opacity hover:opacity-90 disabled:opacity-50"
            >
              {rendering ? <Loader2 className="size-3.5 animate-spin" /> : <Video className="size-3.5" />}
              {rendering ? "Rendering..." : `Export ${format === "webm-alpha" ? "WebM" : "MP4"}`}
            </button>
          )}
        </div>

        <iframe
          ref={captureFrameRef}
          title="WebM Capture Frame"
          sandbox="allow-scripts allow-same-origin"
          style={{ width: preset.width, height: preset.height }}
          className="pointer-events-none fixed -left-[9999px] -top-[9999px] opacity-0"
        />
      </div>
    </div>
  );
}
