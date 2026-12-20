import { cloneElement, isValidElement, type CSSProperties, type DragEvent, type ReactElement, type ReactNode } from "react";

export function withDomPreviewProps(
  base: Record<string, unknown>,
  domId: string | undefined,
  actionId: string | undefined,
  isPreview: boolean,
  widgetId?: string,
): Record<string, unknown> {
  if (!domId && !(isPreview && (actionId || widgetId))) return base;
  return {
    ...base,
    ...(domId ? { id: domId } : {}),
    ...(isPreview && actionId ? { "data-ma-action": actionId } : {}),
    ...(isPreview && widgetId ? { "data-ma-wid": widgetId } : {}),
  };
}

export function attachDomPreviewAttrs(
  node: ReactNode,
  domId: string | undefined,
  actionId: string | undefined,
  isPreview: boolean,
  widgetId?: string,
): ReactNode {
  if ((!domId && !(isPreview && (actionId || widgetId))) || !isValidElement(node)) return node;
  return cloneElement(node as ReactElement<Record<string, unknown>>, {
    ...(domId ? { id: domId } : {}),
    ...(isPreview && actionId ? { "data-ma-action": actionId } : {}),
    ...(isPreview && widgetId ? { "data-ma-wid": widgetId } : {}),
  });
}

export function motionVarsStyle(props: Record<string, string>): CSSProperties | undefined {
  if (!props.motionDelay && !props.motionDuration) return undefined;
  return {
    ...(props.motionDelay ? { "--ma-motion-delay": props.motionDelay } : {}),
    ...(props.motionDuration ? { "--ma-motion-duration": props.motionDuration } : {}),
  } as CSSProperties;
}

export function navigateHref(doc: Document, rawHref?: string): boolean {
  const href = (rawHref ?? "").trim();
  if (!href) return false;
  if (href.startsWith("#")) {
    const id = href.slice(1);
    if (!id) return false;
    const target = doc.getElementById(id);
    if (!target) return false;
    target.scrollIntoView({ behavior: "smooth" });
    return true;
  }
  if (/^https?:\/\//i.test(href) && typeof window !== "undefined") {
    window.open(href, "_blank", "noopener,noreferrer");
    return true;
  }
  return false;
}

/** Only an address that is safe to put in an image: https, a data image, or one on this site. */
export const safeImage = (value: string): boolean => /^(https:\/\/|data:image\/|\/)/i.test(value.trim());

export function toggleDocumentTheme(): void {
  const root = document.documentElement;
  const next = root.getAttribute("data-theme") === "dark" ? "light" : "dark";
  root.setAttribute("data-theme", next);
  try {
    localStorage.setItem("theme", next);
  } catch {
    // Ignore storage errors in preview.
  }
}

export function calculateDropPosition(event: DragEvent, isContainer: boolean): "before" | "after" | "inside" {
  const target = event.currentTarget;
  if (!(target instanceof HTMLElement)) return isContainer ? "inside" : "after";
  const rect = target.getBoundingClientRect();
  if (rect.height <= 0) return isContainer ? "inside" : "after";
  const y = event.clientY - rect.top;
  if (isContainer) {
    if (y < rect.height * 0.25) return "before";
    if (y > rect.height * 0.75) return "after";
    return "inside";
  }
  return y < rect.height * 0.5 ? "before" : "after";
}
