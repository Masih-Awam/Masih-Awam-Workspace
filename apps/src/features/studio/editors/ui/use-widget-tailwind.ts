import { useEffect } from "react";
import { buildIframeTailwind, buildTailwind } from "@/lib/tailwind-runtime";

const STYLE_ID = "ma-widget-tailwind";
const DEBOUNCE_MS = 120;

/** Keeps one stylesheet in the target document with the CSS for every class the active widgets use. */
export function useWidgetTailwind(classes: readonly string[], targetDoc?: Document | null) {
  const key = classes.join(" ");
  useEffect(() => {
    const doc = targetDoc ?? document;
    const isIframe = Boolean(targetDoc && targetDoc !== document);
    const hasStyle = Boolean(doc.getElementById(STYLE_ID));
    let active = true;
    const run = () => {
      const list = key.split(" ").filter(Boolean);
      const compileFn = isIframe ? buildIframeTailwind : buildTailwind;
      void compileFn(list).then((css) => {
        if (!active || !doc.head) return;
        let style = doc.getElementById(STYLE_ID);
        if (!style) {
          style = doc.createElement("style");
          style.id = STYLE_ID;
          doc.head.appendChild(style);
        }
        style.textContent = css;
      });
    };
    if (!hasStyle) {
      run();
      return () => {
        active = false;
      };
    }
    const timer = window.setTimeout(run, DEBOUNCE_MS);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [key, targetDoc]);

  useEffect(() => {
    const doc = targetDoc ?? document;
    return () => {
      doc.getElementById(STYLE_ID)?.remove();
    };
  }, [targetDoc]);
}
