/**
 * Runs a UI/UX prototype screen the way its preview does and returns what it drew. Many screens fill their lists
 * and cards with JavaScript, so their HTML alone is empty where the screen is full. Falls back to null when the
 * screen cannot be rendered in time, and the caller then uses the HTML as it is.
 */
export function renderPrototypeBody(html: string, timeoutMs = 10000): Promise<string | null> {
  return new Promise((resolve) => {
    if (typeof document === "undefined") {
      resolve(null);
      return;
    }
    const iframe = document.createElement("iframe");
    iframe.setAttribute("aria-hidden", "true");
    iframe.style.cssText = "position:fixed;left:-10000px;top:0;width:1280px;height:900px;border:0;visibility:hidden";
    let done = false;
    let timer = 0;
    const finish = (value: string | null) => {
      if (done) return;
      done = true;
      window.clearTimeout(timer);
      window.removeEventListener("message", onMessage);
      iframe.remove();
      resolve(value);
    };
    const read = () => {
      try {
        const shell = iframe.contentWindow?.document;
        const inner = shell?.getElementById("frame") as HTMLIFrameElement | null;
        const body = inner?.contentDocument?.body;
        const win = inner?.contentWindow;
        if (!body || !win) return finish(null);
        // What the page hid when it was drawn (a dialog, a sheet, a toast) stays hidden. What only a screen size hides (`lg:hidden`) is left to its classes.
        for (const node of Array.from(body.querySelectorAll("*"))) {
          if (node.closest("svg")) continue;
          const written = node.getAttribute("class") ?? "";
          if (/(^|\s)(?:[\w[\]-]+:)*hidden(\s|$)/.test(written)) continue;
          if (win.getComputedStyle(node).display === "none" && !["SCRIPT", "STYLE", "TEMPLATE", "HEAD"].includes(node.tagName)) node.setAttribute("hidden", "");
        }
        // What `currentColor` means is only known here, in the page that drew it.
        for (const svg of Array.from(body.querySelectorAll("svg"))) {
          svg.setAttribute("data-color", win.getComputedStyle(svg).color);
          const box = svg.getBoundingClientRect();
          if (box.width && !svg.getAttribute("width")) svg.setAttribute("width", String(Math.round(box.width)));
          if (box.height && !svg.getAttribute("height")) svg.setAttribute("height", String(Math.round(box.height)));
          // A picture cannot see the page's CSS variables, so what they stood for is written into its shapes.
          for (const node of Array.from(svg.querySelectorAll("*"))) {
            const computed = win.getComputedStyle(node);
            for (const attr of ["fill", "stroke", "stop-color"]) {
              const written = node.getAttribute(attr);
              if (written && (written.includes("var(") || written.toLowerCase() === "currentcolor")) node.setAttribute(attr, computed.getPropertyValue(attr) || "none");
            }
            const style = node.getAttribute("style");
            if (style?.includes("var(")) {
              node.removeAttribute("style");
              for (const prop of ["fill", "stroke", "stroke-width", "opacity"]) {
                if (new RegExp(`${prop}\\s*:`).test(style)) node.setAttribute(prop, computed.getPropertyValue(prop));
              }
            }
          }
        }
        finish(body.innerHTML);
      } catch {
        finish(null);
      }
    };
    const onMessage = (event: MessageEvent) => {
      if (event.origin !== window.location.origin || event.source !== iframe.contentWindow) return;
      if ((event.data as { type?: string } | null)?.type !== "preview-shell-ready") return;
      iframe.contentWindow?.postMessage({ type: "render", html }, window.location.origin);
      // The screen's own scripts and the icon library need a moment to draw.
      window.setTimeout(read, 2200);
    };
    window.addEventListener("message", onMessage);
    timer = window.setTimeout(() => finish(null), timeoutMs);
    iframe.src = "/api/runtime/_preview-shell";
    document.body.appendChild(iframe);
  });
}
