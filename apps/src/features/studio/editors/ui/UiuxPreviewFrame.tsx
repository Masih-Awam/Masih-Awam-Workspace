import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from "react";
import {
  isIsolatedPreviewEvent,
  parsePreviewMessage,
  postToPreviewShell,
  PREVIEW_IFRAME_SANDBOX,
} from "@/domain/preview-bridge";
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
 * Renders standalone UI/UX HTML inside /api/v1/runtime/_preview-shell so the preview inherits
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
          postToPreviewShell(iframeRef.current?.contentWindow, { type: "preview-timeline-seek", time });
        },
        play: () => {
          postToPreviewShell(iframeRef.current?.contentWindow, { type: "preview-timeline-play" });
        },
        pause: () => {
          postToPreviewShell(iframeRef.current?.contentWindow, { type: "preview-timeline-pause" });
        },
        setAspect: (aspect: "16:9" | "9:16" | "1:1") => {
          postToPreviewShell(iframeRef.current?.contentWindow, { type: "preview-timeline-aspect", aspect });
        },
      }),
      [],
    );

    useEffect(() => {
      const onMessage = (event: MessageEvent) => {
        if (!isIsolatedPreviewEvent(event, iframeRef.current?.contentWindow)) return;
        const msg = parsePreviewMessage(event.data);
        if (!msg) return;
        if (msg.type === "preview-shell-ready") {
          setShellReady(true);
        } else if (msg.type === "preview-navigate") {
          navigateRef.current?.(msg.href);
        } else if (msg.type === "preview-annotate-pick") {
          annotatePickRef.current?.(msg.target);
        } else if (msg.type === "preview-timeline-ready") {
          timelineReadyRef.current?.({
            duration: msg.duration,
            fps: msg.fps,
            aspect: msg.aspect,
            supportsMultiAspect: msg.supportsMultiAspect,
            time: msg.time,
            paused: msg.paused,
          });
        } else if (msg.type === "preview-timeline-tick") {
          timelineTickRef.current?.({
            time: msg.time,
            paused: msg.paused,
          });
        }
      };
      window.addEventListener("message", onMessage);
      return () => window.removeEventListener("message", onMessage);
    }, []);

    useEffect(() => {
      if (!shellReady) return;
      postToPreviewShell(iframeRef.current?.contentWindow, { type: "annotate-mode", enabled: annotateMode });
    }, [annotateMode, shellReady]);

    useEffect(() => {
      if (!shellReady) return;
      timelineReadyRef.current?.(null);
      const content = html.trim() ? html : EMPTY_STARTER_HTML;
      const timer = window.setTimeout(() => {
        postToPreviewShell(iframeRef.current?.contentWindow, { type: "render", html: content });
      }, 120);
      return () => window.clearTimeout(timer);
    }, [html, shellReady]);

    return (
      <iframe
        ref={iframeRef}
        src="/api/v1/runtime/_preview-shell"
        sandbox={PREVIEW_IFRAME_SANDBOX}
        title={title}
        className={className}
        onLoad={() => {
          postToPreviewShell(iframeRef.current?.contentWindow, { type: "preview-ping" });
        }}
      />
    );
  },
);
