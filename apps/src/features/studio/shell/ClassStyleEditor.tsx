import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import type { BlockStyle, WidgetType } from "@/domain/model";
import type { Project } from "@/domain/project";
import { applyStyleToClasses, styleFromClasses } from "@/domain/tailwind-style";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { StyleInspector } from "./StyleInspector";

/** The Tailwind classes of a widget, displayed read-only so styling stays governed by Design Systems. */
export function ClassCodeEditor({
  classes,
  rows = 6,
}: {
  classes: string;
  defaultClasses?: string;
  rows?: number;
  onChange?: (classes: string) => void;
}) {
  return (
    <div className="grid gap-2">
      <Textarea
        aria-label="Tailwind classes"
        readOnly
        spellCheck={false}
        rows={rows}
        className="cursor-default bg-muted/40 font-mono text-xs text-muted-foreground"
        value={classes}
      />
      <p className="text-[11px] text-muted-foreground">Read-only. Edit styling via Design Systems.</p>
    </div>
  );
}

/** The Tailwind classes of a widget, as the visual controls: a change made with them is written back into the classes. */
export function ClassManualEditor({
  project,
  type,
  classes,
  layoutFallback,
  onChange,
}: {
  project: Project;
  type: WidgetType;
  classes: string;
  layoutFallback?: string;
  onChange: (classes: string) => void;
}) {
  const viewport = useStudioStore((state) => state.viewport);
  return (
    <StyleInspector
      project={project}
      type={type}
      style={styleFromClasses(classes, tailwindTheme)}
      viewport={viewport}
      inheritProjectDefaults={false}
      layoutFallback={layoutFallback}
      onChange={(style: BlockStyle) => onChange(applyStyleToClasses(classes, style, tailwindTheme))}
    />
  );
}

/**
 * The look of a widget as Tailwind classes, seen two ways in a narrow panel: with the visual controls, or as the
 * classes themselves. They are the same style, so a change in one shows in the other.
 */
export function ClassStyleEditor({
  project,
  type,
  classes,
  defaultClasses,
  layoutFallback,
  onChange,
}: {
  project: Project;
  type: WidgetType;
  classes: string;
  defaultClasses: string;
  layoutFallback?: string;
  onChange: (classes: string) => void;
}) {
  const [view, setView] = useState<"manual" | "code">("manual");
  return (
    <>
      <div className="border-b px-3 py-2">
        <div role="group" aria-label="Style view" className="grid grid-cols-2 gap-0.5 rounded-md border p-0.5">
          <Button type="button" size="xs" variant={view === "manual" ? "secondary" : "ghost"} aria-pressed={view === "manual"} onClick={() => setView("manual")}>Manual</Button>
          <Button type="button" size="xs" variant={view === "code" ? "secondary" : "ghost"} aria-pressed={view === "code"} onClick={() => setView("code")}>Code</Button>
        </div>
      </div>
      {view === "code" ? (
        <div className="px-3 py-2">
          <ClassCodeEditor classes={classes} defaultClasses={defaultClasses} onChange={onChange} />
        </div>
      ) : (
        <ClassManualEditor project={project} type={type} classes={classes} layoutFallback={layoutFallback} onChange={onChange} />
      )}
    </>
  );
}
