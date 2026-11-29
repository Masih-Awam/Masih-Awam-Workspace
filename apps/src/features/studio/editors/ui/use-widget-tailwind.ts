import { useEffect } from "react";
import { buildTailwind } from "@/lib/tailwind-runtime";

const STYLE_ID = "ma-widget-tailwind";

/** Keeps one stylesheet in the page with the CSS for every class the widgets use. */
export function useWidgetTailwind(classes: readonly string[]) {
  const key = classes.join(" ");
  useEffect(() => {
    let current = true;
    void buildTailwind(key.split(" ").filter(Boolean)).then((css) => {
      if (!current) return;
      let style = document.getElementById(STYLE_ID);
      if (!style) {
        style = document.createElement("style");
        style.id = STYLE_ID;
        document.head.appendChild(style);
      }
      style.textContent = css;
    });
    return () => {
      current = false;
    };
  }, [key]);
}
