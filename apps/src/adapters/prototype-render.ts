import {
  isIsolatedPreviewEvent,
  parsePreviewMessage,
  postToPreviewShell,
  PREVIEW_IFRAME_SANDBOX,
} from "@/domain/preview-bridge";

/**
 * Runs a UI/UX prototype screen inside the isolated preview shell and returns the rendered body HTML
 * over postMessage. Many screens fill their lists and cards with JavaScript, so their HTML alone is
 * empty where the screen is full. Falls back to null when the screen cannot be rendered in time.
 */
export function renderPrototypeBody(html: string, timeoutMs = 10000): Promise<string | null> {
  return new Promise((resolve) => {
    if (typeof document === "undefined") {
      resolve(null);
      return;
    }
    const iframe = document.createElement("iframe");
    iframe.setAttribute("aria-hidden", "true");
    iframe.setAttribute("sandbox", PREVIEW_IFRAME_SANDBOX);
    iframe.style.cssText = "position:fixed;left:-10000px;top:0;width:1280px;height:900px;border:0;visibility:hidden";
    let done = false;
    let timer = 0;
    let snapshotTimer = 0;
    const finish = (value: string | null) => {
      if (done) return;
      done = true;
      window.clearTimeout(timer);
      window.clearTimeout(snapshotTimer);
      window.removeEventListener("message", onMessage);
      iframe.remove();
      resolve(value);
    };
    const onMessage = (event: MessageEvent) => {
      if (!isIsolatedPreviewEvent(event, iframe.contentWindow)) return;
      const msg = parsePreviewMessage(event.data);
      if (!msg) return;
      if (msg.type === "preview-shell-ready") {
        postToPreviewShell(iframe.contentWindow, { type: "render", html });
        // The screen's own scripts and the icon library need a moment to draw.
        snapshotTimer = window.setTimeout(() => {
          postToPreviewShell(iframe.contentWindow, { type: "preview-snapshot-body" });
        }, 2200);
        return;
      }
      if (msg.type === "preview-snapshot-body-result") {
        finish(msg.html);
      }
    };
    window.addEventListener("message", onMessage);
    timer = window.setTimeout(() => finish(null), timeoutMs);
    iframe.src = "/api/v1/runtime/_preview-shell";
    document.body.appendChild(iframe);
  });
}
