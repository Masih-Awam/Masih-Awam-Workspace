import { Icon as IconifyIcon } from "@iconify/react";
import * as LucideIcons from "lucide-react";
import { createContext, createElement, useContext, type ComponentType, type CSSProperties, type ReactNode } from "react";
import {
  DEFAULT_ICON_LIBRARY,
  DEFAULT_ICON_WEIGHT,
  resolveIconStrokeWidth,
  resolveIconifyName,
  toKebabIconName,
  type IconLibraryId,
  type IconWeightId,
} from "@/domain/icon-libraries";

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

interface IconThemeContextValue {
  library: IconLibraryId;
  weight: IconWeightId;
}

const IconThemeContext = createContext<IconThemeContextValue>({
  library: DEFAULT_ICON_LIBRARY,
  weight: DEFAULT_ICON_WEIGHT,
});

export function IconThemeProvider({
  library = DEFAULT_ICON_LIBRARY,
  weight = DEFAULT_ICON_WEIGHT,
  children,
}: {
  library?: IconLibraryId;
  weight?: IconWeightId;
  children: ReactNode;
}) {
  return (
    <IconThemeContext.Provider value={{ library, weight }}>
      {children}
    </IconThemeContext.Provider>
  );
}

export interface DesignSystemIconProps {
  name?: string;
  className?: string;
  library?: IconLibraryId;
  weight?: IconWeightId;
  style?: CSSProperties;
  [key: string]: unknown;
}

/**
 * Renders a design-system-governed icon using the active IconLibrary and IconWeight.
 * Uses local lucide-react directly as a zero-network fast path when `library === "lucide"`,
 * and `@iconify/react` with a lucide-react fallback for all other icon libraries or explicit prefixes.
 */
export function DesignSystemIcon({
  name,
  className,
  library,
  weight,
  style,
  ...rest
}: DesignSystemIconProps) {
  const ctx = useContext(IconThemeContext);
  const effectiveLibrary = library ?? ctx.library;
  const effectiveWeight = weight ?? ctx.weight;
  const rawTrimmed = (name ?? "").trim();
  const hasExplicitPrefix = rawTrimmed.includes(":");
  const strokeWidth = resolveIconStrokeWidth(effectiveLibrary, effectiveWeight);
  const FallbackLucide = resolveLucideFallback(hasExplicitPrefix ? rawTrimmed.split(":")[1] : rawTrimmed);

  if (!hasExplicitPrefix && effectiveLibrary === "lucide") {
    return createElement(FallbackLucide, {
      ...rest,
      className,
      style,
      strokeWidth,
      "data-icon-library": "lucide",
      "data-icon-name": `lucide:${toKebabIconName(rawTrimmed)}`,
      "aria-hidden": true,
    });
  }

  const resolvedId = resolveIconifyName(rawTrimmed, effectiveLibrary, effectiveWeight);
  const mergedStyle: CSSProperties | undefined =
    strokeWidth !== undefined ? { strokeWidth, ...style } : style;

  return (
    <IconifyIcon
      {...(rest as Record<string, unknown>)}
      icon={resolvedId}
      className={className}
      style={mergedStyle}
      fallback={createElement(FallbackLucide, { className, style: mergedStyle, "aria-hidden": true })}
      data-icon-library={effectiveLibrary}
      data-icon-name={resolvedId}
      aria-hidden={true}
    />
  );
}
