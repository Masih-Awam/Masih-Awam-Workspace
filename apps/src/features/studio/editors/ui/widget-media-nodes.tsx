import { createElement, useState, type ComponentType, type CSSProperties } from "react";
import * as LucideIcons from "lucide-react";

type LucideComp = ComponentType<{ className?: string; "aria-hidden"?: boolean }>;
const LUCIDE_REGISTRY = LucideIcons as unknown as Record<string, LucideComp | undefined>;

function resolveLucideIcon(name: string | undefined): LucideComp {
  const pascal = (name ?? "")
    .trim()
    .split(/[^a-zA-Z0-9]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join("");
  return (pascal && LUCIDE_REGISTRY[pascal]) || LucideIcons.Circle;
}
import { quoteLiteral, unquoteLiteral, type Scope } from "@/domain/expression";
import { scopeForWidget } from "@/domain/expression-catalog";
import type { UiElement, Widget } from "@/domain/model";
import { showValue } from "@/domain/preview";
import type { Project } from "@/domain/project";
import { sanitizeInlineSvg } from "@/domain/svg-sanitize";
import { propsOf } from "@/domain/widgets";
import { cn } from "@/lib/utils";
import { ExpressionEditorDialog } from "../../expression/ExpressionEditorDialog";

export function ImagePreviewNode({
  domEditProps,
  domId,
  motion,
  style,
  assetUrl,
  srcText,
  srcFailed,
  safeSrc,
  alt,
  className,
}: {
  domEditProps: Record<string, unknown>;
  domId?: string;
  motion?: string;
  style?: CSSProperties;
  assetUrl: string;
  srcText: string;
  srcFailed: boolean;
  safeSrc: boolean;
  alt: string;
  className: string;
}) {
  const activeSrc = assetUrl && safeSrc ? assetUrl : srcText && !srcFailed && safeSrc ? srcText : "";
  const [loadedSrc, setLoadedSrc] = useState("");
  const loaded = Boolean(activeSrc) && loadedSrc === activeSrc;

  if (activeSrc) {
    const hasObjectFit = /\bobject-(?:contain|cover|fill|none|scale-down)\b/.test(className);
    return (
      <span
        {...domEditProps}
        id={domId || undefined}
        data-motion={motion || undefined}
        style={style}
        className={cn("relative inline-block overflow-hidden", className)}
      >
        {!loaded && (
          <span aria-hidden="true" data-slot="image-skeleton" className="pointer-events-none absolute inset-0 bg-muted/40" />
        )}
        <img
          key={activeSrc}
          ref={(el) => {
            if (el && el.complete && el.naturalWidth > 0 && loadedSrc !== activeSrc) {
              setLoadedSrc(activeSrc);
            }
          }}
          src={activeSrc}
          alt={alt}
          loading="lazy"
          decoding="async"
          onLoad={() => setLoadedSrc(activeSrc)}
          onError={() => setLoadedSrc(activeSrc)}
          className={cn(
            "block h-full w-full transition-opacity duration-300",
            hasObjectFit ? "" : "object-cover",
            loaded ? "opacity-100" : "opacity-0",
          )}
        />
      </span>
    );
  }
  return (
    <div {...domEditProps} className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">
      {srcText && !srcFailed ? "Image (only https and data images are drawn)" : "Image"}
    </div>
  );
}

export function SvgPreviewNode({
  domEditProps,
  domId,
  motion,
  style,
  markup,
  ariaLabel,
  className,
}: {
  domEditProps: Record<string, unknown>;
  domId?: string;
  motion?: string;
  style?: CSSProperties;
  markup?: string;
  ariaLabel?: string;
  className: string;
}) {
  const cleanSvg = sanitizeInlineSvg(markup ?? "");
  if (!cleanSvg) {
    return (
      <div {...domEditProps} className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">
        SVG
      </div>
    );
  }
  const label = ariaLabel?.trim();
  return (
    <span
      {...domEditProps}
      id={domId || undefined}
      data-motion={motion || undefined}
      style={style}
      className={cn("inline-flex shrink-0", className)}
      role={label ? "img" : undefined}
      aria-label={label || undefined}
      aria-hidden={label ? undefined : true}
      dangerouslySetInnerHTML={{ __html: cleanSvg }}
    />
  );
}

const INLINE_TEXT_STYLE: Record<string, string> = {
  body: "text-sm",
  heading: "text-lg font-semibold",
  muted: "text-sm text-muted-foreground",
};

export function InlineTextEditor({
  widget,
  project,
  owner,
  projects,
  changeText,
  finishEditingText,
}: {
  widget: Widget;
  project: Project;
  owner: UiElement;
  projects?: readonly Project[];
  changeText: (id: string, value: string) => void;
  finishEditingText: () => void;
}) {
  const rawText = propsOf(widget, project.elements).text ?? "";
  const unquoted = unquoteLiteral(rawText);
  const [initialRaw] = useState(rawText);
  const [text, setText] = useState(unquoted ?? "");
  const style = INLINE_TEXT_STYLE[propsOf(widget, project.elements).style] ?? INLINE_TEXT_STYLE.body;
  if (unquoted === null) {
    return (
      <ExpressionEditorDialog
        label="Text"
        value={rawText}
        scope={scopeForWidget(project, owner, widget.id, projects)}
        onApply={(next) => changeText(widget.id, next)}
        onClose={finishEditingText}
      />
    );
  }
  return (
    <textarea
      autoFocus
      aria-label={`Edit ${widget.name} text`}
      rows={Math.max(2, text.split("\n").length)}
      value={text}
      onClick={(event) => event.stopPropagation()}
      onChange={(event) => {
        setText(event.target.value);
        changeText(widget.id, quoteLiteral(event.target.value));
      }}
      onBlur={finishEditingText}
      onKeyDown={(event) => {
        if (event.key === "Escape") {
          event.preventDefault();
          event.stopPropagation();
          changeText(widget.id, initialRaw);
          finishEditingText();
        } else if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
          event.preventDefault();
          event.currentTarget.blur();
        }
      }}
      className={cn("w-full resize-y rounded-sm border border-blue-500/60 bg-background px-1.5 py-0.5 outline-none focus-visible:ring-2 focus-visible:ring-blue-500", style)}
    />
  );
}

export function LucideIconView({ name, className, ...rest }: { name?: string; className?: string } & Record<string, unknown>) {
  return createElement(resolveLucideIcon(name), { ...rest, className, "aria-hidden": true });
}

export function Value({ expression, scope, className, style }: { expression: string; scope: Scope; className?: string; style?: CSSProperties }) {
  const shown = showValue(expression, scope);
  return <span className={cn(className, shown.failed && "text-destructive")} style={style}>{shown.text}</span>;
}
