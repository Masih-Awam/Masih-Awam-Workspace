import { useMemo, useState, type DragEvent } from "react";
import {
  ChevronDown,
  ChevronRight,
  Columns2,
  Columns3,
  Columns4,
  FileCode2,
  FormInput,
  Heading,
  Image,
  LayoutGrid,
  Link2,
  List,
  MousePointerClick,
  Quote,
  RectangleHorizontal,
  Search,
  Sparkles,
  Square,
  Type,
  X,
  type LucideIcon,
} from "lucide-react";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import type { BlockElement, UiComponentElement, UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { LAYOUT_PATTERNS } from "@/domain/shadcn-patterns";
import { blockReaches, blockUses } from "@/domain/widgets";
import { filterOptions } from "@/lib/search";
import { useStudioStore } from "@/features/studio/state/studio-store";
import {
  BLOCK_DRAG_TYPE,
  COMPONENT_DRAG_TYPE,
  PATTERN_DRAG_TYPE,
  WIDGET_PRESET_DRAG_TYPE,
  useWidgetActions,
  type WidgetPresetPayload,
} from "../use-widget-actions";
import { shadcnIcon } from "../shadcn/shadcn-icons";
import { WIDGET_ICONS } from "../widget-style";
import { WireframePreview } from "./WireframeThumbnails";

interface TileItem {
  id: string;
  label: string;
  icon: LucideIcon;
  wireframe?: string;
  drag: { mime: string; value: string };
  onClick: () => void;
}

function TileGrid({
  title,
  items,
  columns = 3,
  defaultOpen = true,
  forceOpen = false,
  onItemActivated,
}: {
  title: string;
  items: readonly TileItem[];
  columns?: 2 | 3;
  defaultOpen?: boolean;
  forceOpen?: boolean;
  onItemActivated?: () => void;
}) {
  const [open, setOpen] = useState(defaultOpen);
  const setTreePanel = useStudioStore((s) => s.setTreePanel);
  if (items.length === 0) return null;

  const effectiveOpen = forceOpen || open;

  const onDragStart = (event: DragEvent, drag: TileItem["drag"]) => {
    event.dataTransfer.setData(drag.mime, drag.value);
    event.dataTransfer.effectAllowed = "copy";
    setTreePanel("widgets");
  };

  return (
    <div className="border-b border-border/70 px-4 py-3">
      <button
        type="button"
        aria-expanded={effectiveOpen}
        onClick={() => setOpen((v) => !v)}
        className="flex w-full items-center justify-between py-1 text-left text-xs font-semibold text-foreground hover:text-ring"
      >
        <span>{title}</span>
        {effectiveOpen ? <ChevronDown className="size-3.5 text-muted-foreground" /> : <ChevronRight className="size-3.5 text-muted-foreground" />}
      </button>
      {effectiveOpen && (
        <div
          className={
            columns === 2
              ? "mt-2.5 grid grid-cols-[repeat(auto-fill,minmax(108px,1fr))] gap-2.5 pb-1"
              : "mt-2.5 grid grid-cols-[repeat(auto-fill,minmax(72px,1fr))] gap-2 pb-1"
          }
        >
          {items.map((item) => {
            const Icon = item.icon;
            return (
              <button
                key={item.id}
                type="button"
                title={item.label}
                draggable
                onDragStart={(e) => onDragStart(e, item.drag)}
                onClick={() => {
                  item.onClick();
                  onItemActivated?.();
                }}
                className="group flex flex-col items-center justify-center gap-2 rounded-lg border border-border bg-secondary/45 px-2 py-2.5 text-center transition-colors hover:border-ring/50 hover:bg-accent focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring cursor-grab active:cursor-grabbing"
              >
                {item.wireframe ? (
                  <WireframePreview kind={item.wireframe} compact={columns === 3} />
                ) : (
                  <Icon className="size-5 text-muted-foreground transition-colors group-hover:text-foreground" aria-hidden="true" />
                )}
                <span className="w-full truncate text-[10px] font-medium text-muted-foreground group-hover:text-foreground">
                  {item.label}
                </span>
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

/**
 * Webflow-style 3-column visual "Add item" drawer (Templates, Layouts, Basic Elements,
 * Typography, Media, UI Components, and Reusable Blocks).
 */
export function AddItemDrawer({
  project,
  owner,
  componentsOnly = false,
  hideHeader = false,
  onClose,
  onInserted,
  onInsertBlock,
  onInsertComponent,
  onInsertPattern,
}: {
  project: Project;
  owner: UiElement;
  componentsOnly?: boolean;
  hideHeader?: boolean;
  onClose?: () => void;
  onInserted?: () => void;
  onInsertBlock?: (blockId: string) => void;
  onInsertComponent?: (componentId: string) => void;
  onInsertPattern?: (patternId: string) => void;
}) {
  const [query, setQuery] = useState("");
  const actions = useWidgetActions(project, owner);

  const presetTile = (id: string, label: string, icon: LucideIcon, preset: WidgetPresetPayload, wireframe?: string): TileItem => ({
    id,
    label,
    icon,
    wireframe,
    drag: { mime: WIDGET_PRESET_DRAG_TYPE, value: JSON.stringify(preset) },
    onClick: () => actions.addPresetAtSelection(preset),
  });

  const patternTile = (patternId: string, label: string, icon: LucideIcon, wireframe?: string): TileItem => ({
    id: `pat-${patternId}`,
    label,
    icon,
    wireframe,
    drag: { mime: PATTERN_DRAG_TYPE, value: patternId },
    onClick: () => (onInsertPattern ?? actions.addPatternAtSelection)(patternId),
  });

  const templates = useMemo<TileItem[]>(
    () =>
      LAYOUT_PATTERNS.filter((p) => p.group === "blocks").map((p) => patternTile(p.id, p.name, Sparkles, p.icon)),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [project.id, owner.id],
  );

  const layouts = useMemo<TileItem[]>(
    () => [
      presetTile("layout-container", "Container", Square, {
        type: "container",
        name: "Container",
        classes: "mx-auto flex w-full max-w-6xl flex-col gap-4 px-4",
      }, "container"),
      presetTile("layout-section", "Section", RectangleHorizontal, {
        type: "container",
        name: "Section",
        classes: "flex w-full flex-col gap-6 py-12 px-6",
      }, "section"),
      presetTile("layout-grid", "Grid", LayoutGrid, {
        type: "container",
        name: "Grid",
        classes: "grid grid-cols-2 gap-4",
      }, "grid"),
      patternTile("cols-2", "Columns", Columns2, "cols2"),
      patternTile("cols-3", "3 Columns", Columns3, "cols3"),
      patternTile("cols-4", "4 Columns", Columns4, "cols4"),
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [project.id, owner.id],
  );

  const basicElements = useMemo<TileItem[]>(
    () => [
      presetTile("basic-div", "Div Block", Square, {
        type: "container",
        name: "DivBlock",
        classes: "flex flex-col gap-2",
      }),
      presetTile("basic-list", "List", List, {
        type: "list",
        name: "List",
      }),
      presetTile("basic-button", "Button", MousePointerClick, {
        type: "button",
        name: "Button",
        props: { label: '"Button"' },
        classes: "inline-flex items-center justify-center rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground",
      }),
      presetTile("basic-link", "Link", Link2, {
        type: "link",
        name: "Link",
        props: { label: '"Learn more"' },
      }),
      presetTile("basic-form", "Form", FormInput, {
        type: "form",
        name: "Form",
      }),
      presetTile("basic-input", "Input", RectangleHorizontal, {
        type: "input",
        name: "Input",
      }),
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [project.id, owner.id],
  );

  const typography = useMemo<TileItem[]>(
    () => [
      presetTile("type-heading", "Heading", Heading, {
        type: "text",
        name: "Heading",
        props: { text: '"Heading"', style: "heading" },
        classes: "text-3xl font-bold tracking-tight",
      }),
      presetTile("type-paragraph", "Paragraph", Type, {
        type: "text",
        name: "Paragraph",
        props: { text: '"Write your paragraph copy here."', style: "body" },
        classes: "text-base leading-relaxed text-muted-foreground",
      }),
      presetTile("type-text-link", "Text Link", Link2, {
        type: "link",
        name: "TextLink",
        props: { label: '"Text Link"' },
        classes: "text-sm font-medium underline underline-offset-4",
      }),
      presetTile("type-text-block", "Text Block", Type, {
        type: "text",
        name: "TextBlock",
        props: { text: '"Text block"', style: "body" },
        classes: "text-sm",
      }),
      presetTile("type-quote", "Block Quote", Quote, {
        type: "text",
        name: "BlockQuote",
        props: { text: '"Notable quote goes here."', style: "body" },
        classes: "border-l-2 border-border pl-4 italic text-muted-foreground",
      }),
      presetTile("type-expr", "Expression", FileCode2, {
        type: "expression",
        name: "Expression",
      }),
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [project.id, owner.id],
  );

  const media = useMemo<TileItem[]>(
    () => [
      presetTile("media-image", "Image", Image, {
        type: "image",
        name: "Image",
        classes: "max-w-full rounded-lg object-cover",
      }),
      presetTile("media-icon", "Icon", Sparkles, {
        type: "icon",
        name: "Icon",
        props: { name: '"sparkles"' },
      }),
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [project.id, owner.id],
  );

  const components = useMemo<TileItem[]>(() => {
    const all = project.elements.filter((el): el is UiComponentElement => el.kind === "uiComponent");
    const unique = all.filter((c, i) => !all.slice(i + 1).some((later) => later.name === c.name && later.widget === c.widget));
    return unique.map((comp) => ({
      id: `comp-${comp.id}`,
      label: comp.name,
      icon: comp.shadcn ? shadcnIcon(comp.shadcn, WIDGET_ICONS[comp.widget]) : WIDGET_ICONS[comp.widget],
      drag: { mime: COMPONENT_DRAG_TYPE, value: comp.id },
      onClick: () => (onInsertComponent ?? actions.addComponentAtSelection)(comp.id),
    }));
  }, [project.elements, actions, onInsertComponent]);

  const blocks = useMemo<TileItem[]>(() => {
    const uses = blockUses(project.elements);
    return project.elements
      .filter((el): el is BlockElement => el.kind === "block" && el.id !== owner.id && !blockReaches(uses, el.id, owner.id))
      .map((b) => ({
        id: `blk-${b.id}`,
        label: b.name,
        icon: WIDGET_ICONS.blockInstance,
        drag: { mime: BLOCK_DRAG_TYPE, value: b.id },
        onClick: () => (onInsertBlock ?? actions.addBlockAtSelection)(b.id),
      }));
  }, [project.elements, owner.id, actions, onInsertBlock]);

  const filterTiles = (items: readonly TileItem[]) => {
    if (!query.trim()) return items;
    const allowed = new Set(
      filterOptions(
        items.map((item) => ({ value: item.id, label: item.label })),
        query,
      ).map((r) => r.value),
    );
    return items.filter((item) => allowed.has(item.id));
  };

  return (
    <aside
      aria-label={componentsOnly ? "Components & Blocks" : "Add item"}
      className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card"
    >
      {!hideHeader && (
        <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-4">
          <span className="text-xs font-semibold text-foreground">{componentsOnly ? "Components" : "Add item"}</span>
          {onClose && (
            <button
              type="button"
              aria-label="Close drawer"
              onClick={onClose}
              className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <X className="size-3.5" />
            </button>
          )}
        </div>
      )}

      <div className="border-b border-border px-4 py-2.5">
        <div className="relative">
          <Search className="pointer-events-none absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" aria-hidden="true" />
          <Input
            aria-label="Search elements"
            placeholder="Search elements..."
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="h-8 bg-secondary/60 pl-8 text-xs"
          />
        </div>
      </div>

      <ScrollArea className="min-h-0 flex-1">
        {(() => {
          const forceOpen = query.trim().length > 0;
          const visibleTemplates = componentsOnly ? [] : filterTiles(templates);
          const visibleLayouts = componentsOnly ? [] : filterTiles(layouts);
          const visibleBasic = componentsOnly ? [] : filterTiles(basicElements);
          const visibleTypography = componentsOnly ? [] : filterTiles(typography);
          const visibleMedia = componentsOnly ? [] : filterTiles(media);
          const visibleComponents = filterTiles(components);
          const visibleBlocks = filterTiles(blocks);
          const total =
            visibleTemplates.length +
            visibleLayouts.length +
            visibleBasic.length +
            visibleTypography.length +
            visibleMedia.length +
            visibleComponents.length +
            visibleBlocks.length;

          if (total === 0) {
            return <p className="px-3 py-6 text-center text-xs text-muted-foreground">No matching elements.</p>;
          }

          return (
            <>
              {!componentsOnly && (
                <>
                  <TileGrid title="Templates" items={visibleTemplates} columns={2} defaultOpen={false} forceOpen={forceOpen} onItemActivated={onInserted} />
                  <TileGrid title="Layouts" items={visibleLayouts} defaultOpen forceOpen={forceOpen} onItemActivated={onInserted} />
                  <TileGrid title="Basic Elements" items={visibleBasic} defaultOpen forceOpen={forceOpen} onItemActivated={onInserted} />
                  <TileGrid title="Typography" items={visibleTypography} defaultOpen forceOpen={forceOpen} onItemActivated={onInserted} />
                  <TileGrid title="Media" items={visibleMedia} defaultOpen forceOpen={forceOpen} onItemActivated={onInserted} />
                </>
              )}
              <TileGrid title="UI Components" items={visibleComponents} defaultOpen={componentsOnly} forceOpen={forceOpen} onItemActivated={onInserted} />
              <TileGrid title="Reusable Blocks" items={visibleBlocks} defaultOpen={componentsOnly} forceOpen={forceOpen} onItemActivated={onInserted} />
            </>
          );
        })()}
      </ScrollArea>
    </aside>
  );
}
