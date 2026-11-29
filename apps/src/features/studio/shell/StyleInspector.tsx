import { useState } from "react";
import { RotateCcw, Unlink } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { BlockStyle, StyleSides, StyleValue, Viewport, WidgetType } from "@/domain/model";
import type { Project } from "@/domain/project";
import { designOf, mergeStyles, responsiveSides, responsiveValue, setResponsiveSides, setResponsiveValue, spacingPresets, styleForViewport, VIEWPORTS } from "@/domain/ui-styles";
import { designSystemOf, tokensOf } from "@/domain/design-system";
import { WIDGET_DEFS } from "@/domain/widgets";
import { useProjectsStore } from "@/store/projects-store";

const UNITS = ["px", "%", "em", "rem", "vw", "vh"] as const;
const SIDES = ["top", "right", "bottom", "left"] as const;
const VIEWPORT_CHAIN: Record<Viewport, Viewport[]> = {
  desktop: ["desktop"],
  tablet: ["desktop", "tablet"],
  mobile: ["desktop", "tablet", "mobile"],
};

function viewportName(viewport: Viewport) {
  return VIEWPORTS.find((entry) => entry.id === viewport)?.label ?? viewport;
}

function overrideStatus(style: BlockStyle, defaultStyle: BlockStyle, prop: keyof BlockStyle, viewport: Viewport) {
  const active = prop === "padding" || prop === "margin"
    ? Object.keys(style[prop]?.[viewport] ?? {}).length > 0
    : style[prop]?.[viewport] !== undefined;
  if (active) return `Customized for ${viewportName(viewport)}`;
  const source = [...VIEWPORT_CHAIN[viewport]].reverse().find((candidate) => candidate !== viewport && (
    prop === "padding" || prop === "margin"
      ? Object.keys(style[prop]?.[candidate] ?? {}).length > 0
      : style[prop]?.[candidate] !== undefined
  ));
  if (source) return `Inherited from ${viewportName(source)}`;
  const hasDefault = prop === "padding" || prop === "margin"
    ? Object.keys(responsiveSides(defaultStyle[prop], viewport)).length > 0
    : responsiveValue(defaultStyle[prop] as StyleValue | undefined, viewport) !== undefined;
  return hasDefault ? "Using project default" : "Using browser default";
}

function Dimension({ label, styleKey, style, defaultStyle, viewport, project, onChange }: {
  label: "Padding" | "Margin";
  styleKey: "padding" | "margin";
  style: BlockStyle;
  defaultStyle: BlockStyle;
  viewport: Viewport;
  project: Project;
  onChange: (style: BlockStyle) => void;
}) {
  const [linked, setLinked] = useState(true);
  const [highlightedSide, setHighlightedSide] = useState<keyof StyleSides | null>(null);
  const effective = { ...responsiveSides(defaultStyle[styleKey], viewport), ...responsiveSides(style[styleKey], viewport) };
  const common = effective.top === effective.right && effective.top === effective.bottom && effective.top === effective.left;
  const current = common ? effective.top ?? "0px" : "0px";
  const status = overrideStatus(style, defaultStyle, styleKey, viewport);
  const value = Number.parseFloat(current) || 0;
  const unit = [...UNITS].sort((a,b) => b.length-a.length).find((entry) => current.endsWith(entry)) ?? "px";
  const write = (sides: StyleSides) => onChange({ ...style, [styleKey]: setResponsiveSides(style[styleKey], viewport, sides) });
  const reset = () => {
    const next = { ...style };
    next[styleKey] = setResponsiveSides(style[styleKey], viewport, {top:"",right:"",bottom:"",left:""});
    onChange(next);
  };
  return (
    <section className="grid gap-2 border-b px-3 py-3">
      <div className="flex items-center gap-2">
        <span className="min-w-16 text-sm">{label}</span>
        {linked && common && <>
          <Input aria-label={`${label} value`} type="number" min={label === "Padding" ? 0 : undefined} step="1" value={value} onChange={(event) => {
            const next = event.target.value ? `${event.target.value}${unit}` : "";
            write(Object.fromEntries(SIDES.map((side) => [side, next])));
          }} className="h-8 w-20" />
          <Select value={unit} onValueChange={(next) => write(Object.fromEntries(SIDES.map((side) => [side, `${value}${next}`])))}>
            <SelectTrigger aria-label={`${label} unit`} size="sm" className="w-20"><SelectValue /></SelectTrigger>
            <SelectContent>{UNITS.map((entry) => <SelectItem key={entry} value={entry}>{entry}</SelectItem>)}</SelectContent>
          </Select>
        </>}
        <Button type="button" variant={linked ? "secondary" : "ghost"} size="icon-sm" aria-label={linked ? "Set different values per side" : "Link all sides"} onClick={() => setLinked((current) => !current)}><Unlink className="size-4" /></Button>
        <Button type="button" variant="ghost" size="icon-sm" aria-label={`Reset ${label}`} onClick={reset}><RotateCcw className="size-4" /></Button>
      </div>
      {(!linked || !common) && <div className="grid grid-cols-[5rem_minmax(0,1fr)] items-center gap-2">
        <div aria-hidden="true" className="relative grid aspect-square w-20 grid-cols-3 grid-rows-3 rounded border bg-muted/30 p-1 text-[9px] text-muted-foreground">
          {SIDES.map((side) => <span key={side} className={`grid place-items-center rounded-sm ${side === "top" ? "col-start-2 row-start-1" : side === "right" ? "col-start-3 row-start-2" : side === "bottom" ? "col-start-2 row-start-3" : "col-start-1 row-start-2"} ${highlightedSide === side ? "bg-primary text-primary-foreground" : "bg-primary/10"}`}>{side[0].toUpperCase()}</span>)}
          <span className="col-start-2 row-start-2 rounded-sm border bg-background" />
        </div>
        <div className="grid grid-cols-2 gap-2">{SIDES.map((side) => <label key={side} className="grid gap-1 text-xs capitalize text-muted-foreground">{side}<Input aria-label={`${label} ${side}`} className="h-8" value={effective[side] ?? ""} placeholder="Inherit" onFocus={() => setHighlightedSide(side)} onBlur={() => setHighlightedSide(null)} onChange={(event) => write({ [side]: event.target.value })} /></label>)}</div>
      </div>}
      {linked && common && <input type="range" aria-label={`${label} preset`} min={0} max={Math.max(0, spacingPresets(project).length-1)} value={Math.max(0,spacingPresets(project).indexOf(current))} aria-valuetext={current} onChange={e=>write(Object.fromEntries(SIDES.map(side=>[side,spacingPresets(project)[Number(e.target.value)]])))} className="w-full accent-foreground" />}
      <p className="sr-only">{status}</p>
    </section>
  );
}

const LABELS: Partial<Record<keyof BlockStyle, string>> = {
  gap: "Block spacing", width: "Width", maxWidth: "Max width", maxHeight: "Max height", layout: "Layout", display: "Layout", flexDirection: "Direction", columns: "Columns", wrap: "Wrap", alignItems: "Align items", justifyContent: "Justify content", color: "Text color", background: "Background", fontFamily: "Font family", fontSize: "Font size", fontWeight: "Font weight", lineHeight: "Line height", letterSpacing: "Letter spacing", textAlign: "Text alignment", borderColor: "Border color", borderWidth: "Border width", borderStyle: "Border style", borderRadius: "Border radius", objectFit: "Image fit", aspectRatio: "Aspect ratio",
};
const CHOICES: Partial<Record<keyof BlockStyle, string[]>> = {
  display: ["flex", "grid"], flexDirection: ["column", "row"], wrap: ["nowrap", "wrap"], alignItems: ["start", "center", "end", "stretch"], justifyContent: ["start", "center", "end", "space-between", "space-around"], fontWeight: ["400", "500", "600", "700", "800"], textAlign: ["left", "center", "right", "justify"], borderStyle: ["solid", "dashed", "dotted", "none"], objectFit: ["cover", "contain", "fill", "none"],
};

function LayoutControl({ style, defaultStyle, viewport, fallback, onChange }: { style: BlockStyle; defaultStyle: BlockStyle; viewport: Viewport; fallback?: string; onChange: (style: BlockStyle) => void }) {
  const layout = responsiveValue(style.layout, viewport)
    ?? responsiveValue(defaultStyle.layout, viewport)
    ?? (responsiveValue(style.display, viewport) === "grid" || responsiveValue(defaultStyle.display, viewport) === "grid" ? "grid" : undefined)
    ?? ((responsiveValue(style.flexDirection, viewport) ?? responsiveValue(defaultStyle.flexDirection, viewport) ?? fallback) === "row" ? "row" : "stack");
  return <div className="grid gap-1.5 border-b px-3 py-2">
    <label className="text-xs text-muted-foreground" htmlFor="style-layout">Layout</label>
    <Select value={layout} onValueChange={(value) => onChange({ ...style, layout: setResponsiveValue(style.layout, viewport, value) })}>
      <SelectTrigger id="style-layout" size="sm"><SelectValue /></SelectTrigger>
      <SelectContent><SelectItem value="stack">Stack</SelectItem><SelectItem value="row">Row</SelectItem><SelectItem value="grid">Grid</SelectItem></SelectContent>
    </Select>
    <p className="sr-only">{overrideStatus(style, defaultStyle, "layout", viewport)}</p>
  </div>;
}

function ValueControl({ prop, style, defaultStyle, viewport, project, onChange }: { prop: keyof BlockStyle; style: BlockStyle; defaultStyle: BlockStyle; viewport: Viewport; project: Project; onChange: (style: BlockStyle) => void }) {
  const projects = useProjectsStore((state) => state.projects);
  const value = responsiveValue(style[prop] as StyleValue | undefined, viewport) ?? "";
  const inherited = responsiveValue(defaultStyle[prop] as StyleValue | undefined, viewport) ?? "";
  const change = (next: string) => onChange({ ...style, [prop]: setResponsiveValue(style[prop] as StyleValue | undefined, viewport, next) });
  const options = CHOICES[prop];
  const widthOptions = prop === "width" ? ["content", "wide", "full"] : options;
  const color = prop === "color" || prop === "background" || prop === "borderColor";
  const numeric = prop === "columns";
  const system = project.kind === "design" ? project : designSystemOf(project, projects);
  const tokens = tokensOf(system);
  // The colors to pick from are the Design System's, so what is chosen is what the system decides.
  const presets: string[] = color ? (tokens ? [...new Set(Object.values(tokens.colors))] : designOf(project).palette) : prop === "gap" ? spacingPresets(project) : prop === "fontSize" ? ["12px", "14px", "16px", "18px", "24px", "32px", "48px"] : [];
  return (
    <div className="grid gap-1.5 border-b px-3 py-2">
      <label className="text-xs text-muted-foreground" htmlFor={`style-${String(prop)}`}>{LABELS[prop]}</label>
      {widthOptions ? <Select value={value || inherited} onValueChange={change}><SelectTrigger id={`style-${String(prop)}`} size="sm"><SelectValue placeholder="Inherit" /></SelectTrigger><SelectContent>{widthOptions.map((option) => <SelectItem key={option} value={option}>{option}</SelectItem>)}</SelectContent></Select> : <Input id={`style-${String(prop)}`} aria-label={LABELS[prop]} type={color ? "color" : numeric ? "number" : "text"} min={numeric ? 1 : undefined} max={numeric ? 12 : undefined} step={numeric ? 1 : undefined} value={value || inherited || (color ? "#ffffff" : "")} placeholder={prop === "gap" ? "16px" : "Inherit"} onChange={(event) => change(event.target.value)} className="h-8" />}
      {presets.length > 0 && <div className="flex flex-wrap gap-1">{presets.map((preset) => color ? <button key={preset} type="button" aria-label={`Use ${preset}`} title={preset} onClick={() => change(preset)} className="size-6 rounded border" style={{ backgroundColor: preset }} /> : <Button key={preset} type="button" variant="outline" size="xs" onClick={() => change(preset)}>{preset}</Button>)}</div>}
      <p className="sr-only">{overrideStatus(style, defaultStyle, prop, viewport)}{!style[prop]?.[viewport] && inherited ? `: ${inherited}` : ""}</p>
      {value && <Button type="button" variant="ghost" size="xs" className="justify-self-end" onClick={() => { change(""); }}>Reset</Button>}
    </div>
  );
}

const groups: Record<string, (keyof BlockStyle)[]> = {
  Dimensions: ["padding","margin","gap"], Layout: ["layout","width","maxWidth","columns","wrap","alignItems","justifyContent"],
  Colors: ["color","background"], Typography: ["fontFamily","fontSize","fontWeight","lineHeight","letterSpacing","textAlign"],
  Border: ["borderWidth","borderStyle","borderColor","borderRadius"], Media: ["maxHeight","aspectRatio","objectFit"],
};
export function StyleInspector({ project, type, style, viewport, layoutFallback, group, inheritProjectDefaults = true, onChange }: { group?: string; project: Project; type?: WidgetType; style: BlockStyle; viewport: Viewport; layoutFallback?: string; /** The look of a widget with classes already has the project's defaults in it. */ inheritProjectDefaults?: boolean; onChange: (style: BlockStyle) => void }) {
  const supported: (keyof BlockStyle)[] = type ? [...WIDGET_DEFS[type].styleSupports] : ["padding", "margin", "width", "maxWidth", "background", "borderColor", "borderWidth", "borderStyle", "borderRadius"];
  const defaults = type && inheritProjectDefaults ? designOf(project).defaults[type] ?? {} : {};
  const rendered = styleForViewport(mergeStyles(defaults, style), viewport);
  return (
    <div aria-label="Styles" className="pb-3">
      {Object.entries(groups).filter(([name]) => !group || name===group).map(([name,keys]) => {
        const props = supported.filter(key => keys.includes(key));
        if (!props.length) return null;
        return <details key={name} open={group ? true : undefined} className="border-b">
          <summary className="cursor-pointer px-4 py-3 text-sm font-medium hover:bg-accent">{name}</summary>
          {props.map(prop => {
            const shared = {style, defaultStyle: defaults, viewport, project, onChange};
            if (prop==="padding" || prop==="margin") return <Dimension key={prop} label={prop==="padding"?"Padding":"Margin"} styleKey={prop} {...shared}/>;
            if (prop==="layout") return <LayoutControl key={prop} fallback={layoutFallback} {...shared}/>;
            return <ValueControl key={prop} prop={prop} {...shared}/>;
          })}
        </details>;
      })}
      <p className="sr-only">Current rendered style values: {Object.keys(rendered).join(", ")}</p>
    </div>
  );
}
