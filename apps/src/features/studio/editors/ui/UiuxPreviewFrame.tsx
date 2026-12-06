import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from "react";
import type { AnnotationTarget } from "@/domain/ui-annotations";

const EMPTY_STARTER_HTML = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <style>
      body {
        margin: 0;
        min-height: 100vh;
        display: grid;
        place-items: center;
        font-family: 'Plus Jakarta Sans', system-ui, sans-serif;
        background: #F8F9FA;
        color: #1F1F1F;
      }
      .empty {
        text-align: center;
        padding: 32px;
        border: 1px dashed #E0E2E0;
        border-radius: 12px;
        background: #FFFFFF;
        max-width: 400px;
      }
      .empty h2 { margin: 0 0 8px; font-size: 16px; font-weight: 600; }
      .empty p { margin: 0; font-size: 13px; color: #5F6368; line-height: 1.5; }
    </style>
  </head>
  <body>
    <div class="empty">
      <h2>Blank HTML Screen</h2>
      <p>Edit the HTML, CSS, fonts, animations, or JavaScript in the code pane to preview live.</p>
    </div>
  </body>
</html>`;

export interface PreviewTimelineInfo {
  duration: number;
  fps: number;
  aspect: string | null;
  supportsMultiAspect: boolean;
  time: number;
  paused: boolean;
}

export interface UiuxPreviewFrameHandle {
  seek: (time: number) => void;
  play: () => void;
  pause: () => void;
  setAspect: (aspect: "16:9" | "9:16" | "1:1") => void;
}

interface UiuxPreviewFrameProps {
  html: string;
  title: string;
  className?: string;
  onNavigateHref?: (href: string) => void;
  annotateMode?: boolean;
  onAnnotatePick?: (target: AnnotationTarget) => void;
  onTimelineReady?: (info: PreviewTimelineInfo | null) => void;
  onTimelineTick?: (state: { time: number; paused: boolean }) => void;
}

/**
 * Renders standalone UI/UX HTML inside /api/runtime/_preview-shell so the preview inherits
 * unrestricted runtime CSP (any HTTPS fonts, animations, CDNs, inline scripts/styles)
 * without weakening the Studio SPA's own strict CSP.
 */
export const UiuxPreviewFrame = forwardRef<UiuxPreviewFrameHandle, UiuxPreviewFrameProps>(
  function UiuxPreviewFrame(
    {
      html,
      title,
      className = "h-full w-full border-0 bg-white",
      onNavigateHref,
      annotateMode = false,
      onAnnotatePick,
      onTimelineReady,
      onTimelineTick,
    },
    ref,
  ) {
    const iframeRef = useRef<HTMLIFrameElement | null>(null);
    const [shellReady, setShellReady] = useState(false);
    const navigateRef = useRef(onNavigateHref);
    const annotatePickRef = useRef(onAnnotatePick);
    const timelineReadyRef = useRef(onTimelineReady);
    const timelineTickRef = useRef(onTimelineTick);

    useEffect(() => {
      navigateRef.current = onNavigateHref;
    }, [onNavigateHref]);

    useEffect(() => {
      annotatePickRef.current = onAnnotatePick;
    }, [onAnnotatePick]);

    useEffect(() => {
      timelineReadyRef.current = onTimelineReady;
    }, [onTimelineReady]);

    useEffect(() => {
      timelineTickRef.current = onTimelineTick;
    }, [onTimelineTick]);

    useImperativeHandle(
      ref,
      () => ({
        seek: (time: number) => {
          iframeRef.current?.contentWindow?.postMessage(
            { type: "preview-timeline-seek", time },
            window.location.origin,
          );
        },
        play: () => {
          iframeRef.current?.contentWindow?.postMessage(
            { type: "preview-timeline-play" },
            window.location.origin,
          );
        },
        pause: () => {
          iframeRef.current?.contentWindow?.postMessage(
            { type: "preview-timeline-pause" },
            window.location.origin,
          );
        },
        setAspect: (aspect: "16:9" | "9:16" | "1:1") => {
          iframeRef.current?.contentWindow?.postMessage(
            { type: "preview-timeline-aspect", aspect },
            window.location.origin,
          );
        },
      }),
      [],
    );

    useEffect(() => {
      const onMessage = (event: MessageEvent) => {
        if (event.origin !== window.location.origin) return;
        if (event.source !== iframeRef.current?.contentWindow) return;
        const data = event.data as
          | {
              type?: string;
              href?: string;
              target?: AnnotationTarget;
              duration?: number;
              fps?: number;
              aspect?: string | null;
              supportsMultiAspect?: boolean;
              time?: number;
              paused?: boolean;
            }
          | null;
        if (data?.type === "preview-shell-ready") {
          setShellReady(true);
        } else if (data?.type === "preview-navigate" && typeof data.href === "string") {
          navigateRef.current?.(data.href);
        } else if (data?.type === "preview-annotate-pick" && data.target) {
          annotatePickRef.current?.(data.target);
        } else if (data?.type === "preview-timeline-ready") {
          timelineReadyRef.current?.({
            duration: Number(data.duration) || 5,
            fps: Number(data.fps) || 30,
            aspect: typeof data.aspect === "string" ? data.aspect : null,
            supportsMultiAspect: Boolean(data.supportsMultiAspect),
            time: Number(data.time) || 0,
            paused: Boolean(data.paused),
          });
        } else if (data?.type === "preview-timeline-tick") {
          timelineTickRef.current?.({
            time: Number(data.time) || 0,
            paused: Boolean(data.paused),
          });
        }
      };
      window.addEventListener("message", onMessage);
      return () => window.removeEventListener("message", onMessage);
    }, []);

    useEffect(() => {
      if (!shellReady) return;
      iframeRef.current?.contentWindow?.postMessage(
        { type: "annotate-mode", enabled: annotateMode },
        window.location.origin,
      );
    }, [annotateMode, shellReady]);

    useEffect(() => {
      if (!shellReady) return;
      timelineReadyRef.current?.(null);
      const content = html.trim() ? html : EMPTY_STARTER_HTML;
      const timer = window.setTimeout(() => {
        iframeRef.current?.contentWindow?.postMessage(
          { type: "render", html: content },
          window.location.origin,
        );
      }, 120);
      return () => window.clearTimeout(timer);
    }, [html, shellReady]);

    return (
      <iframe
        ref={iframeRef}
        src="/api/runtime/_preview-shell"
        title={title}
        className={className}
        onLoad={() => {
          iframeRef.current?.contentWindow?.postMessage({ type: "preview-ping" }, window.location.origin);
        }}
      />
    );
  },
);
