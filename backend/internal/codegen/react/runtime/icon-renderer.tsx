import { Icon as IconifyIcon } from "@iconify/react";
import * as LucideIcons from "lucide-react";
import { createElement, type ComponentType, type CSSProperties } from "react";
import {
  normalizeIconLibrary,
  normalizeIconWeight,
  resolveIconStrokeWidth,
  resolveIconifyName,
  toKebabIconName,
} from "./icon-libraries";

type LucideComp = ComponentType<{
  className?: string;
  style?: CSSProperties;
  strokeWidth?: number;
  "data-icon-library"?: string;
  "data-icon-name"?: string;
  "aria-hidden"?: boolean;
}>;
const LUCIDE_REGISTRY = LucideIcons as unknown as Record<string, LucideComp | undefined>;

function resolveLucideFallback(name: string | undefined): LucideComp {
  const pascal = (name ?? "")
    .trim()
    .split(/[^a-zA-Z0-9]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join("");
  return (pascal && LUCIDE_REGISTRY[pascal]) || LucideIcons.Circle;
}

export function RuntimeIcon({
  name,
  library,
  weight,
  className,
  style,
}: {
  name?: string;
  library?: string;
  weight?: string;
  className?: string;
  style?: CSSProperties;
}) {
  const rawTrimmed = (name ?? "").trim();
  if (!rawTrimmed) return null;

  const effectiveLibrary = normalizeIconLibrary(library);
  const effectiveWeight = normalizeIconWeight(weight);
  const hasExplicitPrefix = rawTrimmed.includes(":");
  const strokeWidth = resolveIconStrokeWidth(effectiveLibrary, effectiveWeight);
  const FallbackLucide = resolveLucideFallback(hasExplicitPrefix ? rawTrimmed.split(":")[1] : rawTrimmed);

  if (!hasExplicitPrefix && effectiveLibrary === "lucide") {
    return createElement(FallbackLucide, {
      className,
      style,
      strokeWidth,
      "data-icon-library": "lucide",
      "data-icon-name": `lucide:${toKebabIconName(rawTrimmed)}`,
      "aria-hidden": true,
    });
  }

  const resolvedId = resolveIconifyName(rawTrimmed, effectiveLibrary, effectiveWeight);
  const mergedStyle: CSSProperties | undefined = strokeWidth !== undefined ? { strokeWidth, ...style } : style;

  return (
    <IconifyIcon
      icon={resolvedId}
      className={className}
      style={mergedStyle}
      fallback={<FallbackLucide className={className} style={mergedStyle} aria-hidden={true} />}
      data-icon-library={effectiveLibrary}
      data-icon-name={resolvedId}
      aria-hidden={true}
    />
  );
}
