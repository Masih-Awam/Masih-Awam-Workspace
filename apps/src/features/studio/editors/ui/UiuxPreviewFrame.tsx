import { useEffect, useRef, useState } from "react";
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

interface UiuxPreviewFrameProps {
  html: string;
  title: string;
  className?: string;
  onNavigateHref?: (href: string) => void;
  annotateMode?: boolean;
  onAnnotatePick?: (target: AnnotationTarget) => void;
}

/**
 * Renders standalone UI/UX HTML inside /api/runtime/_preview-shell so the preview inherits
 * unrestricted runtime CSP (any HTTPS fonts, animations, CDNs, inline scripts/styles)
 * without weakening the Studio SPA's own strict CSP.
 */
export function UiuxPreviewFrame({
  html,
  title,
  className = "h-full w-full border-0 bg-white",
  onNavigateHref,
  annotateMode = false,
  onAnnotatePick,
}: UiuxPreviewFrameProps) {
  const iframeRef = useRef<HTMLIFrameElement | null>(null);
  const [shellReady, setShellReady] = useState(false);
  const navigateRef = useRef(onNavigateHref);
  const annotatePickRef = useRef(onAnnotatePick);

  useEffect(() => {
    navigateRef.current = onNavigateHref;
  }, [onNavigateHref]);

  useEffect(() => {
    annotatePickRef.current = onAnnotatePick;
  }, [onAnnotatePick]);

  useEffect(() => {
    const onMessage = (event: MessageEvent) => {
      if (event.origin !== window.location.origin) return;
      if (event.source !== iframeRef.current?.contentWindow) return;
      const data = event.data as { type?: string; href?: string; target?: AnnotationTarget } | null;
      if (data?.type === "preview-shell-ready") {
        setShellReady(true);
      } else if (data?.type === "preview-navigate" && typeof data.href === "string") {
        navigateRef.current?.(data.href);
      } else if (data?.type === "preview-annotate-pick" && data.target) {
        annotatePickRef.current?.(data.target);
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
}
