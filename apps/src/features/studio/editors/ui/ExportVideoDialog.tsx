import { useEffect, useRef, useState } from "react";
import { Download, Film, Loader2, PackageCheck, Sparkles, Video, X } from "lucide-react";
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
}

const ASPECT_PRESETS = [
  { id: "16:9", label: "16:9 Landscape", width: 1280, height: 720 },
  { id: "1080p", label: "16:9 Full HD", width: 1920, height: 1080 },
  { id: "9:16", label: "9:16 Vertical", width: 1080, height: 1920 },
  { id: "1:1", label: "1:1 Square", width: 1080, height: 1080 },
] as const;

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

export function ExportVideoDialog({
  open,
  onClose,
  projectId,
  screenId,
  screenName,
  screenHtml,
}: ExportVideoDialogProps) {
  const [presetId, setPresetId] = useState<(typeof ASPECT_PRESETS)[number]["id"]>("16:9");
  const [fps, setFps] = useState<number>(30);
  const [durationS, setDurationS] = useState<number>(5);
  const [videoToolchain, setVideoToolchain] = useState<ToolchainItem | null>(null);
  const [loadingStatus, setLoadingStatus] = useState(true);
  const [installing, setInstalling] = useState(false);
  const [rendering, setRendering] = useState(false);
  const [capturingWebm, setCapturingWebm] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);
  const captureFrameRef = useRef<HTMLIFrameElement | null>(null);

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
    setStatusMsg("Installing Node.js, Remotion, Chromium, and FFmpeg into the sandbox...");
    setInstalling(true);
    const res = await installToolchainApi("video");
    setInstalling(false);
    if (!res.ok) {
      setStatusMsg(null);
      setErrorMsg(res.message);
      return;
    }
    setVideoToolchain(res.item);
    setStatusMsg("Video renderer toolchain installed. Ready to export HD MP4.");
  }

  async function handleStudioRenderMp4() {
    setErrorMsg(null);
    setStatusMsg("Rendering deterministic HD MP4 in sandbox...");
    setRendering(true);
    const res = await renderScreenVideo(projectId, screenId, {
      width: preset.width,
      height: preset.height,
      fps,
      durationS,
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
    setStatusMsg(`Downloaded ${res.filename} (${(res.blob.size / 1024 / 1024).toFixed(2)} MB).`);
  }

  async function handleQuickCaptureWebm() {
    const iframe = captureFrameRef.current;
    if (!iframe) return;
    setErrorMsg(null);
    setStatusMsg(`Recording ${durationS}s live canvas WebM in browser...`);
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
        setStatusMsg(`Downloaded ${safeName}.webm.`);
        cleanup();
        return;
      }
      if (data.type === "preview-record-error") {
        setStatusMsg(null);
        setErrorMsg(
          data.error === "no_canvas_or_mediarecorder"
            ? "Quick WebM capture requires a <canvas> (Three.js / Canvas 2D). Use Studio Render (HD MP4) for HTML/SVG/GSAP screens."
            : data.error || "Browser capture failed.",
        );
        cleanup();
      }
    };

    window.addEventListener("message", onMessage);
    iframe.src = `/api/runtime/_preview-shell?capture=${Date.now()}`;
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs">
      <div className="w-full max-w-lg rounded-xl border border-border bg-card p-5 text-card-foreground shadow-xl">
        <div className="flex items-start justify-between gap-3 border-b border-border pb-3">
          <div className="flex items-center gap-2.5">
            <div className="flex size-8 items-center justify-center rounded-lg bg-primary/10 text-primary">
              <Film className="size-4" />
            </div>
            <div>
              <h2 className="text-sm font-semibold">Export Video</h2>
              <p className="text-xs text-muted-foreground">{screenName || "Animated Screen"}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-md p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
            aria-label="Close"
          >
            <X className="size-4" />
          </button>
        </div>

        <div className="mt-4 space-y-4">
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            <label className="col-span-2 block sm:col-span-1">
              <span className="mb-1 block text-xs font-medium text-muted-foreground">Aspect & Size</span>
              <select
                value={presetId}
                onChange={(e) => setPresetId(e.target.value as typeof presetId)}
                className="h-8 w-full rounded-md border border-border bg-background px-2 text-xs"
              >
                {ASPECT_PRESETS.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.label}
                  </option>
                ))}
              </select>
            </label>
            <label className="block">
              <span className="mb-1 block text-xs font-medium text-muted-foreground">Frame Rate</span>
              <select
                value={fps}
                onChange={(e) => setFps(Number(e.target.value))}
                className="h-8 w-full rounded-md border border-border bg-background px-2 text-xs"
              >
                <option value={24}>24 fps</option>
                <option value={30}>30 fps</option>
                <option value={60}>60 fps</option>
              </select>
            </label>
            <label className="block">
              <span className="mb-1 block text-xs font-medium text-muted-foreground">Duration (sec)</span>
              <input
                type="number"
                min={1}
                max={30}
                value={durationS}
                onChange={(e) => setDurationS(Math.min(30, Math.max(1, Number(e.target.value) || 5)))}
                className="h-8 w-full rounded-md border border-border bg-background px-2 text-xs"
              />
            </label>
          </div>

          <div className="rounded-lg border border-border bg-muted/30 p-3.5">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Sparkles className="size-4 text-primary" />
                <span className="text-xs font-semibold">Studio Render (HD MP4)</span>
              </div>
              {loadingStatus ? (
                <span className="text-[11px] text-muted-foreground">Checking toolchain...</span>
              ) : isInstalled ? (
                <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[11px] font-medium text-emerald-600 dark:text-emerald-400">
                  <PackageCheck className="size-3" />
                  Installed ({videoToolchain?.installed})
                </span>
              ) : (
                <span className="rounded-full bg-amber-500/15 px-2 py-0.5 text-[11px] font-medium text-amber-600 dark:text-amber-400">
                  Not installed
                </span>
              )}
            </div>
            <p className="mt-1.5 text-xs text-muted-foreground">
              Frame-accurate headless Chromium + FFmpeg render of HTML, SVG/GSAP, and 3D WebGL screens.
            </p>
            <div className="mt-3 flex flex-wrap items-center gap-2">
              {!isInstalled ? (
                <button
                  type="button"
                  disabled={installing || loadingStatus}
                  onClick={handleInstallToolchain}
                  className="inline-flex h-8 items-center gap-1.5 rounded-md bg-primary px-3 text-xs font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-50"
                >
                  {installing ? <Loader2 className="size-3.5 animate-spin" /> : <Download className="size-3.5" />}
                  {installing ? "Installing Video Toolchain..." : "Install Video Renderer Toolchain"}
                </button>
              ) : (
                <button
                  type="button"
                  disabled={rendering || capturingWebm}
                  onClick={handleStudioRenderMp4}
                  className="inline-flex h-8 items-center gap-1.5 rounded-md bg-primary px-3 text-xs font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-50"
                >
                  {rendering ? <Loader2 className="size-3.5 animate-spin" /> : <Video className="size-3.5" />}
                  {rendering ? "Rendering MP4..." : `Render ${preset.width}×${preset.height} MP4`}
                </button>
              )}
            </div>
          </div>

          <div className="flex items-center justify-between gap-3 rounded-lg border border-border px-3.5 py-2.5">
            <div>
              <div className="text-xs font-medium">Quick Capture (Browser WebM)</div>
              <div className="text-[11px] text-muted-foreground">
                Instant client-side capture for Three.js / Canvas 2D scenes.
              </div>
            </div>
            <button
              type="button"
              disabled={capturingWebm || rendering}
              onClick={handleQuickCaptureWebm}
              className="inline-flex h-7 shrink-0 items-center gap-1.5 rounded-md border border-border bg-background px-2.5 text-xs font-medium hover:bg-muted disabled:opacity-50"
            >
              {capturingWebm ? <Loader2 className="size-3 animate-spin" /> : <Download className="size-3" />}
              {capturingWebm ? "Recording..." : "Capture WebM"}
            </button>
          </div>

          {statusMsg && (
            <div className="rounded-md border border-border bg-muted/40 px-3 py-2 text-xs text-foreground">
              {statusMsg}
            </div>
          )}
          {errorMsg && (
            <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {errorMsg}
            </div>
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
