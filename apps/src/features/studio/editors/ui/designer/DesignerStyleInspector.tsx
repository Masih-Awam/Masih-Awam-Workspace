import { useMemo, useState, type ReactNode } from "react";
import {
  AlignCenter,
  AlignJustify,
  AlignLeft,
  AlignRight,
  ArrowUpDown,
  Box,
  ChevronDown,
  ChevronRight,
  Code2,
  Eye,
  EyeOff,
  Layers,
  LayoutTemplate,
  MoreHorizontal,
  Paintbrush,
  PanelRightClose,
  Pencil,
  RotateCcw,
  Settings2,
  Type,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { designSystemOf, tokensOf } from "@/domain/design-system";
import type { BlockStyle, UiElement, Viewport, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { applyStyleToClasses, styleFromClasses } from "@/domain/tailwind-style";
import { designOf, responsiveValue, setResponsiveValue } from "@/domain/ui-styles";
import { classesOf, componentOf, patchWidget, widgetPath, WIDGET_DEFS } from "@/domain/widgets";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { ClassCodeEditor } from "../../../shell/ClassStyleEditor";
import { UiProperties } from "../../../shell/UiProperties";
import { WidgetProperties } from "../../../shell/WidgetProperties";
import { ColorPickerPopover } from "./ColorPickerPopover";
import { SpacingBoxModel } from "./SpacingBoxModel";

type InspectorTab = "style" | "settings" | "code";

const FONT_CHOICES = [
  { value: "sans", label: "System Sans" },
  { value: "serif", label: "Editorial Serif" },
  { value: "mono", label: "JetBrains Mono" },
  { value: "Inter", label: "Inter" },
  { value: "Plus Jakarta Sans", label: "Plus Jakarta Sans" },
] as const;

const WEIGHT_CHOICES = [
  { value: "300", label: "300 - Light" },
  { value: "400", label: "400 - Regular" },
  { value: "500", label: "500 - Medium" },
  { value: "600", label: "600 - Semibold" },
  { value: "700", label: "700 - Bold" },
  { value: "800", label: "800 - Extra Bold" },
] as const;

const FIT_CHOICES = [
  { value: "contain", label: "Contain" },
  { value: "cover", label: "Cover" },
  { value: "fill", label: "Fill" },
  { value: "none", label: "None" },
] as const;

const OVERFLOW_OPTIONS = [
  { value: "visible", label: "Visible", icon: Eye },
  { value: "hidden", label: "Hidden", icon: EyeOff },
  { value: "scroll", label: "Scroll", icon: ArrowUpDown },
  { value: "auto", label: "Auto", icon: null },
] as const;

function CollapsibleSection({
  title,
  defaultOpen = true,
  children,
}: {
  title: string;
  defaultOpen?: boolean;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(defaultOpen);
  return (
    <div className="border-b border-border">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className="flex w-full items-center justify-between px-4 py-2.5 text-left text-xs font-semibold text-foreground hover:bg-accent/50 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
      >
        <span>{title}</span>
        {open ? <ChevronDown className="size-3.5 text-muted-foreground" /> : <ChevronRight className="size-3.5 text-muted-foreground" />}
      </button>
      {open && <div className="grid gap-3 px-4 pb-4">{children}</div>}
    </div>
  );
}

const KEYWORD_VALUES = new Set(["auto", "none", "full", "content", "wide"]);

function normalizeMetricInput(raw: string, unit: "px" | "raw"): string {
  const trimmed = raw.trim();
  if (!trimmed) return "";
  const lower = trimmed.toLowerCase();
  if (KEYWORD_VALUES.has(lower)) return lower;
  if (unit === "px" && /^-?\d+(\.\d+)?$/.test(trimmed)) return `${trimmed}px`;
  return trimmed;
}

function stepMetricValue(raw: string, delta: number, unit: "px" | "raw"): string {
  const current = raw.trim() || (unit === "px" ? "0px" : "0");
  const match = /^(-?[\d.]+)([a-z%]*)$/i.exec(current);
  if (!match) return unit === "px" ? `${delta}px` : String(delta);
  const next = Number(match[1]) + delta;
  const suffix = match[2] || (unit === "px" ? "px" : "");
  return `${next}${suffix}`;
}

function MetricInput({
  label,
  value,
  placeholder = "Auto",
  unit = "px",
  stacked = false,
  onChange,
}: {
  label: string;
  value: string;
  placeholder?: string;
  unit?: "px" | "raw";
  stacked?: boolean;
  onChange: (next: string) => void;
}) {
  const [focused, setFocused] = useState(false);
  const [draft, setDraft] = useState(value);

  const commit = (raw: string) => {
    const normalized = normalizeMetricInput(raw, unit);
    if (normalized !== value) onChange(normalized);
  };

  return (
    <label
      className={
        stacked
          ? "grid gap-1 text-[11px] font-medium text-muted-foreground"
          : "grid grid-cols-[56px_minmax(0,1fr)] items-center gap-2.5 text-[11px] text-muted-foreground"
      }
    >
      <span className="truncate">{label}</span>
      <Input
        aria-label={label}
        value={focused ? draft : value}
        placeholder={placeholder}
        onFocus={() => {
          setDraft(value);
          setFocused(true);
        }}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={() => {
          setFocused(false);
          commit(draft);
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            commit(draft);
            setDraft(normalizeMetricInput(draft, unit));
          } else if (e.key === "Escape") {
            e.preventDefault();
            setDraft(value);
            setFocused(false);
            e.currentTarget.blur();
          } else if (e.key === "ArrowUp" || e.key === "ArrowDown") {
            e.preventDefault();
            const step = e.shiftKey ? 10 : 1;
            const delta = e.key === "ArrowUp" ? step : -step;
            const next = stepMetricValue(draft || value, delta, unit);
            setDraft(next);
            onChange(next);
          }
        }}
        className="h-8 bg-secondary/60 px-2.5 font-mono text-[11px] tabular-nums text-foreground placeholder:text-muted-foreground/60"
      />
    </label>
  );
}

/**
 * Webflow-inspired right Style Inspector matching the Obsidian-Emerald design system.
 * Reads & writes Tailwind utility classes on widgets (or BlockStyle on root Screen/Block).
 */
export function DesignerStyleInspector({
  project,
  owner,
  widget,
  onCollapse,
}: {
  project: Project;
  owner: UiElement;
  widget?: Widget;
  onCollapse?: () => void;
}) {
  const [tab, setTab] = useState<InspectorTab>("style");
  const [renaming, setRenaming] = useState(false);
  const [nameDraft, setNameDraft] = useState("");
  const viewport = useStudioStore((s) => s.viewport);
  const selectNode = useStudioStore((s) => s.selectNode);
  const updateElement = useProjectsStore((s) => s.updateElement);
  const renameElement = useProjectsStore((s) => s.renameElement);
  const projects = useProjectsStore((s) => s.projects);

  const classes = widget ? classesOf(widget, project, tailwindTheme) : "";
  const defaultClasses = widget ? (componentOf(widget, project.elements)?.classes ?? WIDGET_DEFS[widget.type].classes) : "";
  const supported = useMemo(
    () =>
      new Set<keyof BlockStyle>(
        widget
          ? WIDGET_DEFS[widget.type].styleSupports
          : ["padding", "margin", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "background", "borderColor", "borderWidth", "borderStyle", "borderRadius"],
      ),
    [widget],
  );
  const hasAny = (...keys: (keyof BlockStyle)[]) => keys.some((k) => supported.has(k));
  const supportsCode = Boolean(widget && supported.size > 0);
  const activeTab: InspectorTab = tab === "code" && !supportsCode ? "style" : tab;

  const ancestors = useMemo(
    () => (widget ? widgetPath(owner.widgets, widget.id).slice(0, -1) : []),
    [owner.widgets, widget],
  );

  const style: BlockStyle = useMemo(() => {
    if (widget) return styleFromClasses(classes, tailwindTheme);
    return owner.style ?? {};
  }, [widget, classes, owner.style]);

  const commitStyle = (next: BlockStyle) => {
    if (widget) {
      const nextClasses = applyStyleToClasses(classes, next, tailwindTheme);
      updateElement<UiElement>(project.id, owner.id, (current) => patchWidget(current, widget.id, { classes: nextClasses }));
    } else {
      updateElement<UiElement>(project.id, owner.id, (current) => ({ ...current, style: next }));
    }
  };

  const setProp = (key: keyof BlockStyle, next: string) => {
    commitStyle({
      ...style,
      [key]: setResponsiveValue(style[key] as Partial<Record<Viewport, string>> | undefined, viewport, next),
    });
  };

  const val = (key: keyof BlockStyle) => responsiveValue(style[key] as Partial<Record<Viewport, string>> | undefined, viewport) ?? "";

  const tokens = tokensOf(designSystemOf(project, projects)) ?? tokensOf(project);
  const palettePresets = useMemo(
    () => (tokens ? [...new Set(Object.values(tokens.colors))] : designOf(project).palette),
    [tokens, project],
  );

  const selectorName = widget ? widget.name : owner.name;
  const LayerIcon = !widget
    ? LayoutTemplate
    : widget.type === "container"
      ? Box
      : widget.type === "text"
        ? Type
        : Layers;
  const trailAncestors = ancestors.length > 2 ? [ancestors[ancestors.length - 1]!] : ancestors;
  const hasCollapsedAncestors = ancestors.length > 2;

  const currentLayout = val("layout") || (widget?.type === "container" ? "stack" : "");

  const startRename = () => {
    setNameDraft(selectorName);
    setRenaming(true);
  };

  const commitRename = () => {
    setRenaming(false);
    const trimmed = nameDraft.trim();
    if (!trimmed || trimmed === selectorName) return;
    if (widget) {
      updateElement<UiElement>(project.id, owner.id, (current) => patchWidget(current, widget.id, { name: trimmed }));
    } else {
      renameElement(project.id, owner.id, trimmed);
    }
  };

  const showSpacing = hasAny("padding", "margin");
  const showLayout = hasAny("layout", "gap", "columns", "alignItems", "justifyContent");
  const showSize = hasAny("width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "objectFit", "aspectRatio");
  const showOverflow = supported.has("overflow");
  const showMediaFit = hasAny("objectFit", "aspectRatio");
  const showTypography = hasAny("fontFamily", "fontSize", "fontWeight", "lineHeight", "letterSpacing", "textAlign", "color");
  const showBackground = supported.has("background");
  const showBorders = hasAny("borderRadius", "borderWidth", "borderStyle", "borderColor");

  return (
    <aside aria-label="Style Inspector" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
      {/* Compact top mode tabs */}
      <div className="flex h-11 shrink-0 items-center gap-1.5 border-b border-border px-3">
        <button
          type="button"
          onClick={() => setTab("style")}
          className={cn(
            "inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors",
            activeTab === "style" ? "bg-accent text-foreground" : "text-muted-foreground hover:text-foreground",
          )}
        >
          <Paintbrush className="size-3.5" />
          Style
        </button>
        <button
          type="button"
          onClick={() => setTab("settings")}
          className={cn(
            "inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors",
            activeTab === "settings" ? "bg-accent text-foreground" : "text-muted-foreground hover:text-foreground",
          )}
        >
          <Settings2 className="size-3.5" />
          Settings
        </button>
        {supportsCode && (
          <button
            type="button"
            onClick={() => setTab("code")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors",
              activeTab === "code" ? "bg-accent text-foreground" : "text-muted-foreground hover:text-foreground",
            )}
          >
            <Code2 className="size-3.5" />
            Code
          </button>
        )}
        {onCollapse && (
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            aria-label="Hide Style Inspector"
            onClick={onCollapse}
            className="ml-auto text-muted-foreground hover:text-foreground"
          >
            <PanelRightClose className="size-3.5" />
          </Button>
        )}
      </div>

      <ScrollArea className="min-h-0 flex-1">
        {activeTab === "settings" ? (
          widget ? (
            <WidgetProperties project={project} owner={owner} widget={widget} settingsOnly />
          ) : (
            <UiProperties project={project} element={owner} />
          )
        ) : activeTab === "code" && widget ? (
          <div className="p-3">
            <ClassCodeEditor
              classes={classes}
              defaultClasses={defaultClasses}
              rows={10}
              onChange={(next) =>
                updateElement<UiElement>(project.id, owner.id, (current) => patchWidget(current, widget.id, { classes: next }))
              }
            />
          </div>
        ) : (
          <div className="pb-16">
            {/* Selected Element Header (Figma / Framer style) */}
            <div className="grid gap-1.5 border-b border-border px-4 py-3">
              <div className="flex items-center justify-between gap-2">
                <div className="flex min-w-0 flex-1 items-center gap-1.5">
                  <LayerIcon className="size-3.5 shrink-0 text-ring" aria-hidden="true" />
                  {renaming ? (
                    <Input
                      autoFocus
                      aria-label="Rename selected element"
                      value={nameDraft}
                      onChange={(e) => setNameDraft(e.target.value)}
                      onBlur={commitRename}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") {
                          e.preventDefault();
                          commitRename();
                        } else if (e.key === "Escape") {
                          e.preventDefault();
                          setRenaming(false);
                        }
                      }}
                      className="h-7 bg-secondary/60 px-2 text-xs font-semibold"
                    />
                  ) : (
                    <button
                      type="button"
                      title="Click to rename"
                      onClick={startRename}
                      className="group/name flex min-w-0 items-center gap-1.5 rounded px-1 py-0.5 text-left transition-colors hover:bg-accent/60 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                    >
                      <span className="truncate text-xs font-semibold text-foreground">{selectorName}</span>
                      <Pencil className="size-2.5 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover/name:opacity-75" aria-hidden="true" />
                    </button>
                  )}
                </div>

                {widget && classes !== defaultClasses && (
                  <button
                    type="button"
                    aria-label="Reset styles"
                    title="Reset styles"
                    onClick={() =>
                      updateElement<UiElement>(project.id, owner.id, (current) =>
                        patchWidget(current, widget.id, { classes: defaultClasses }),
                      )
                    }
                    className="grid size-6 shrink-0 place-items-center rounded text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
                  >
                    <RotateCcw className="size-3" />
                  </button>
                )}
              </div>

              {widget ? (
                <nav aria-label="Element hierarchy" className="flex flex-wrap items-center gap-1 text-[11px] text-muted-foreground">
                  <button
                    type="button"
                    onClick={() => selectNode(null)}
                    className="max-w-[7rem] truncate rounded px-1 py-0.5 transition-colors hover:bg-accent/70 hover:text-foreground"
                  >
                    {owner.name}
                  </button>
                  {hasCollapsedAncestors && (
                    <>
                      <ChevronRight className="size-3 shrink-0 opacity-60" aria-hidden="true" />
                      <span className="px-0.5">…</span>
                    </>
                  )}
                  {trailAncestors.map((ancestor) => (
                    <span key={ancestor.id} className="inline-flex min-w-0 items-center gap-1">
                      <ChevronRight className="size-3 shrink-0 opacity-60" aria-hidden="true" />
                      <button
                        type="button"
                        onClick={() => selectNode(ancestor.id)}
                        className="max-w-[7rem] truncate rounded px-1 py-0.5 transition-colors hover:bg-accent/70 hover:text-foreground"
                      >
                        {ancestor.name}
                      </button>
                    </span>
                  ))}
                  <ChevronRight className="size-3 shrink-0 opacity-60" aria-hidden="true" />
                  <span className="max-w-[8rem] truncate font-medium text-foreground">{widget.name}</span>
                </nav>
              ) : (
                <div className="px-1 text-[11px] text-muted-foreground">
                  <span className="truncate font-mono">
                    {owner.kind === "screen" ? `Screen · ${owner.route || "/"}` : "Reusable Block"}
                  </span>
                </div>
              )}
            </div>

            {/* Spacing Box Model */}
            {showSpacing && (
              <CollapsibleSection title="Spacing" defaultOpen>
                <SpacingBoxModel style={style} defaultStyle={{}} viewport={viewport} onChange={commitStyle} />
              </CollapsibleSection>
            )}

            {/* Layout (promoted directly after Spacing when container/layout is supported) */}
            {showLayout && (
              <CollapsibleSection title="Layout" defaultOpen>
                <div className="grid grid-cols-[60px_minmax(0,1fr)] items-center gap-2.5">
                  <span className="text-[11px] text-muted-foreground">Display</span>
                  <Select value={currentLayout || "stack"} onValueChange={(v) => setProp("layout", v)}>
                    <SelectTrigger size="sm" aria-label="Layout display" className="h-8 bg-secondary/60 text-xs">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="stack">Flex Column</SelectItem>
                      <SelectItem value="row">Flex Row</SelectItem>
                      <SelectItem value="grid">Grid</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <MetricInput label="Gap" value={val("gap")} placeholder="12px" stacked onChange={(v) => setProp("gap", v)} />
                  {currentLayout === "grid" && (
                    <MetricInput label="Cols" value={val("columns")} placeholder="2" unit="raw" stacked onChange={(v) => setProp("columns", v)} />
                  )}
                </div>
                <div className="grid grid-cols-[60px_minmax(0,1fr)] items-center gap-2.5">
                  <span className="text-[11px] text-muted-foreground">Align</span>
                  <Select value={val("alignItems") || "stretch"} onValueChange={(v) => setProp("alignItems", v)}>
                    <SelectTrigger size="sm" aria-label="Align items" className="h-8 bg-secondary/60 text-xs">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="start">Start</SelectItem>
                      <SelectItem value="center">Center</SelectItem>
                      <SelectItem value="end">End</SelectItem>
                      <SelectItem value="stretch">Stretch</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div className="grid grid-cols-[60px_minmax(0,1fr)] items-center gap-2.5">
                  <span className="text-[11px] text-muted-foreground">Justify</span>
                  <Select value={val("justifyContent") || "start"} onValueChange={(v) => setProp("justifyContent", v)}>
                    <SelectTrigger size="sm" aria-label="Justify content" className="h-8 bg-secondary/60 text-xs">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="start">Start</SelectItem>
                      <SelectItem value="center">Center</SelectItem>
                      <SelectItem value="end">End</SelectItem>
                      <SelectItem value="space-between">Space Between</SelectItem>
                      <SelectItem value="space-around">Space Around</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
              </CollapsibleSection>
            )}

            {/* Size + Overflow + Media Fit */}
            {showSize && (
              <CollapsibleSection title="Size" defaultOpen>
                <div className="grid grid-cols-2 gap-x-3 gap-y-2.5">
                  <MetricInput label="Width" value={val("width")} stacked onChange={(v) => setProp("width", v)} />
                  <MetricInput label="Height" value={val("height")} stacked onChange={(v) => setProp("height", v)} />
                  <MetricInput label="Min W" value={val("minWidth")} placeholder="0 px" stacked onChange={(v) => setProp("minWidth", v)} />
                  <MetricInput label="Min H" value={val("minHeight")} placeholder="0 px" stacked onChange={(v) => setProp("minHeight", v)} />
                  <MetricInput label="Max W" value={val("maxWidth")} placeholder="None" stacked onChange={(v) => setProp("maxWidth", v)} />
                  <MetricInput label="Max H" value={val("maxHeight")} placeholder="None" stacked onChange={(v) => setProp("maxHeight", v)} />
                </div>

                {showOverflow && (
                  <div className="grid gap-1.5 pt-1">
                    <span className="text-[11px] text-muted-foreground">Overflow</span>
                    <div role="group" aria-label="Overflow" className="grid grid-cols-4 gap-1 rounded-md border border-border bg-secondary/50 p-0.5">
                      {OVERFLOW_OPTIONS.map((opt) => {
                        const active = (val("overflow") || "visible") === opt.value;
                        const Icon = opt.icon;
                        return (
                          <button
                            key={opt.value}
                            type="button"
                            title={`Overflow: ${opt.label}`}
                            aria-label={`Overflow ${opt.label}`}
                            aria-pressed={active}
                            onClick={() => setProp("overflow", opt.value)}
                            className={cn(
                              "flex h-7 items-center justify-center rounded text-[11px] font-medium transition-colors",
                              active
                                ? "bg-ring text-primary-foreground"
                                : "text-muted-foreground hover:bg-accent hover:text-foreground",
                            )}
                          >
                            {Icon ? <Icon className="size-3.5" /> : "Auto"}
                          </button>
                        );
                      })}
                    </div>
                  </div>
                )}

                {showMediaFit && (
                  <div className="grid grid-cols-[44px_minmax(0,1fr)_auto] items-center gap-1.5 pt-0.5">
                    <span className="text-[11px] text-muted-foreground">Fit</span>
                    <Select value={val("objectFit") || "contain"} onValueChange={(v) => setProp("objectFit", v)}>
                      <SelectTrigger size="sm" aria-label="Object fit" className="h-7 bg-secondary/60 text-xs">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {FIT_CHOICES.map((c) => (
                          <SelectItem key={c.value} value={c.value}>
                            {c.label}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    <Popover>
                      <PopoverTrigger asChild>
                        <Button type="button" variant="secondary" size="icon-xs" aria-label="More size options" className="size-7">
                          <MoreHorizontal className="size-3.5" />
                        </Button>
                      </PopoverTrigger>
                      <PopoverContent align="end" className="w-52 p-2.5">
                        <div className="grid gap-2">
                          <MetricInput label="Ratio" value={val("aspectRatio")} placeholder="16 / 9" unit="raw" onChange={(v) => setProp("aspectRatio", v)} />
                        </div>
                      </PopoverContent>
                    </Popover>
                  </div>
                )}
              </CollapsibleSection>
            )}

            {/* Typography (only shown for text-bearing elements) */}
            {showTypography && (
              <CollapsibleSection title="Typography" defaultOpen>
                <div className="grid grid-cols-[48px_minmax(0,1fr)] items-center gap-2">
                  <span className="text-[11px] text-muted-foreground">Font</span>
                  <Select value={val("fontFamily") || "sans"} onValueChange={(v) => setProp("fontFamily", v)}>
                    <SelectTrigger size="sm" aria-label="Font" className="h-7 bg-secondary/60 text-xs">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {FONT_CHOICES.map((c) => (
                        <SelectItem key={c.value} value={c.value}>
                          {c.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>

                <div className="grid grid-cols-[48px_minmax(0,1fr)] items-center gap-2">
                  <span className="text-[11px] text-muted-foreground">Weight</span>
                  <Select value={val("fontWeight") || "400"} onValueChange={(v) => setProp("fontWeight", v)}>
                    <SelectTrigger size="sm" aria-label="Weight" className="h-7 bg-secondary/60 text-xs">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {WEIGHT_CHOICES.map((c) => (
                        <SelectItem key={c.value} value={c.value}>
                          {c.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>

                <div className="grid grid-cols-2 gap-3">
                  <MetricInput label="Size" value={val("fontSize")} placeholder="16 px" stacked onChange={(v) => setProp("fontSize", v)} />
                  <MetricInput label="Height" value={val("lineHeight")} placeholder="1.5" unit="raw" stacked onChange={(v) => setProp("lineHeight", v)} />
                </div>

                <div className="grid grid-cols-[48px_minmax(0,1fr)] items-center gap-2">
                  <span className="text-[11px] text-muted-foreground">Color</span>
                  <ColorPickerPopover
                    label="Text color"
                    value={val("color")}
                    contrastAgainst={val("background") || "#ffffff"}
                    presets={palettePresets}
                    onChange={(next) => setProp("color", next)}
                    onReset={() => setProp("color", "")}
                  />
                </div>

                <div className="grid grid-cols-[48px_minmax(0,1fr)] items-center gap-2">
                  <span className="text-[11px] text-muted-foreground">Align</span>
                  <div role="group" aria-label="Text alignment" className="grid grid-cols-4 gap-0.5 rounded-md border border-border bg-secondary/50 p-0.5">
                    {(
                      [
                        { id: "left", icon: AlignLeft, label: "Align left" },
                        { id: "center", icon: AlignCenter, label: "Align center" },
                        { id: "right", icon: AlignRight, label: "Align right" },
                        { id: "justify", icon: AlignJustify, label: "Justify" },
                      ] as const
                    ).map((item) => {
                      const active = val("textAlign") === item.id;
                      const Icon = item.icon;
                      return (
                        <button
                          key={item.id}
                          type="button"
                          aria-label={item.label}
                          aria-pressed={active}
                          onClick={() => setProp("textAlign", active ? "" : item.id)}
                          className={cn(
                            "flex h-6 items-center justify-center rounded transition-colors",
                            active ? "bg-ring text-primary-foreground" : "text-muted-foreground hover:bg-accent hover:text-foreground",
                          )}
                        >
                          <Icon className="size-3.5" />
                        </button>
                      );
                    })}
                  </div>
                </div>

                <MetricInput label="Tracking" value={val("letterSpacing")} placeholder="0em" unit="raw" onChange={(v) => setProp("letterSpacing", v)} />
              </CollapsibleSection>
            )}

            {/* Backgrounds */}
            {showBackground && (
              <CollapsibleSection title="Backgrounds" defaultOpen={false}>
                <div className="grid grid-cols-[48px_minmax(0,1fr)] items-center gap-2">
                  <span className="text-[11px] text-muted-foreground">Color</span>
                  <ColorPickerPopover
                    label="Background"
                    value={val("background")}
                    presets={palettePresets}
                    onChange={(next) => setProp("background", next)}
                    onReset={() => setProp("background", "")}
                  />
                </div>
              </CollapsibleSection>
            )}

            {/* Borders */}
            {showBorders && (
              <CollapsibleSection title="Borders" defaultOpen={false}>
                <div className="grid grid-cols-2 gap-3">
                  <MetricInput label="Radius" value={val("borderRadius")} placeholder="0px" stacked onChange={(v) => setProp("borderRadius", v)} />
                  <MetricInput label="Width" value={val("borderWidth")} placeholder="0px" stacked onChange={(v) => setProp("borderWidth", v)} />
                </div>
                <div className="grid grid-cols-[48px_minmax(0,1fr)] items-center gap-2">
                  <span className="text-[11px] text-muted-foreground">Style</span>
                  <Select value={val("borderStyle") || "solid"} onValueChange={(v) => setProp("borderStyle", v)}>
                    <SelectTrigger size="sm" aria-label="Border style" className="h-7 bg-secondary/60 text-xs">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="solid">Solid</SelectItem>
                      <SelectItem value="dashed">Dashed</SelectItem>
                      <SelectItem value="dotted">Dotted</SelectItem>
                      <SelectItem value="none">None</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div className="grid grid-cols-[48px_minmax(0,1fr)] items-center gap-2">
                  <span className="text-[11px] text-muted-foreground">Color</span>
                  <ColorPickerPopover
                    label="Border color"
                    value={val("borderColor")}
                    presets={palettePresets}
                    onChange={(next) => setProp("borderColor", next)}
                    onReset={() => setProp("borderColor", "")}
                  />
                </div>
              </CollapsibleSection>
            )}
          </div>
        )}
      </ScrollArea>
    </aside>
  );
}
