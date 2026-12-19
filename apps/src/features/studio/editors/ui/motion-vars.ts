import { cloneElement, isValidElement, type CSSProperties, type ReactElement, type ReactNode } from "react";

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
