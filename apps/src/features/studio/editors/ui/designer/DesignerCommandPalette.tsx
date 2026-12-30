import { useMemo, useState, type KeyboardEvent } from "react";
import {
  Box,
  Database,
  Eye,
  FileText,
  Heading,
  Image,
  Layers,
  LayoutGrid,
  Link2,
  MousePointerClick,
  Search,
  Sparkles,
  Square,
  Terminal,
  Type,
  Zap,
  ZoomOut,
  type LucideIcon,
} from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import type { BlockElement, UiComponentElement, UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { LAYOUT_PATTERNS } from "@/domain/shadcn-patterns";
import type { StudioTab } from "@/domain/tree";
import { blockReaches, blockUses } from "@/domain/widgets";
import { cn } from "@/lib/utils";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { useWidgetActions } from "../use-widget-actions";
import { shadcnIcon } from "../shadcn/shadcn-icons";
import { WIDGET_ICONS } from "../widget-style";
import type { DesignerDrawer } from "./DesignerIconRail";

interface PaletteItem {
  id: string;
  group: "Insert" | "Pages" | "Actions";
  label: string;
  detail?: string;
  icon: LucideIcon;
  run: () => void;
}

/**
 * Quick Insert & Command Palette (Ctrl/Cmd+K or `/`) for keyboard-first widget insertion,
 * page switching, and workspace actions.
 */
export function DesignerCommandPalette({
  open,
  onOpenChange,
  project,
  owner,
  onToggleMacroMode,
  onTogglePreview,
  onOpenDrawer,
  onSwitchLayer,
  onToggleBottom,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  project: Project;
  owner: UiElement;
  onToggleMacroMode: () => void;
  onTogglePreview: () => void;
  onOpenDrawer: (drawer: Exclude<DesignerDrawer, null>) => void;
  onSwitchLayer: (tab: StudioTab) => void;
  onToggleBottom: () => void;
}) {
  const [query, setQuery] = useState("");
  const [selectedIndex, setSelectedIndex] = useState(0);
  const openElement = useStudioStore((s) => s.openElement);
  const actions = useWidgetActions(project, owner);

  const items = useMemo<PaletteItem[]>(() => {
    const insertItems: PaletteItem[] = [
      {
        id: "preset-container",
        group: "Insert",
        label: "Container",
        detail: "Layout container",
        icon: Square,
        run: () => actions.addPresetAtSelection({ type: "container", name: "Container", classes: "mx-auto flex w-full max-w-6xl flex-col gap-4 px-4" }),
      },
      {
        id: "preset-section",
        group: "Insert",
        label: "Section",
        detail: "Full-width section",
        icon: LayoutGrid,
        run: () => actions.addPresetAtSelection({ type: "container", name: "Section", classes: "flex w-full flex-col gap-6 py-12 px-6" }),
      },
      {
        id: "preset-heading",
        group: "Insert",
        label: "Heading",
        detail: "Display text",
        icon: Heading,
        run: () => actions.addPresetAtSelection({ type: "text", name: "Heading", props: { text: '"Heading"', style: "heading" }, classes: "text-3xl font-bold tracking-tight" }),
      },
      {
        id: "preset-paragraph",
        group: "Insert",
        label: "Paragraph",
        detail: "Body text",
        icon: Type,
        run: () => actions.addPresetAtSelection({ type: "text", name: "Paragraph", props: { text: '"Write your paragraph copy here."', style: "body" }, classes: "text-base leading-relaxed text-muted-foreground" }),
      },
      {
        id: "preset-button",
        group: "Insert",
        label: "Button",
        detail: "Primary action button",
        icon: MousePointerClick,
        run: () => actions.addPresetAtSelection({ type: "button", name: "Button", props: { label: '"Button"' }, classes: "inline-flex items-center justify-center rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground" }),
      },
      {
        id: "preset-link",
        group: "Insert",
        label: "Link",
        detail: "Navigation link",
        icon: Link2,
        run: () => actions.addPresetAtSelection({ type: "link", name: "Link", props: { label: '"Learn more"' } }),
      },
      {
        id: "preset-image",
        group: "Insert",
        label: "Image",
        detail: "Media image",
        icon: Image,
        run: () => actions.addPresetAtSelection({ type: "image", name: "Image", classes: "max-w-full rounded-lg object-cover" }),
      },
      ...LAYOUT_PATTERNS.map((p) => ({
        id: `pattern-${p.id}`,
        group: "Insert" as const,
        label: p.name,
        detail: p.group === "blocks" ? "Template" : "Layout",
        icon: Sparkles,
        run: () => actions.addPatternAtSelection(p.id),
      })),
    ];

    const seen = new Set<string>();
    for (const el of project.elements) {
      if (el.kind !== "uiComponent") continue;
      const comp = el as UiComponentElement;
      const dedupeKey = `${comp.name}:${comp.widget}`;
      if (seen.has(dedupeKey)) continue;
      seen.add(dedupeKey);
      insertItems.push({
        id: `comp-${comp.id}`,
        group: "Insert",
        label: comp.name,
        detail: "UI Component",
        icon: comp.shadcn ? shadcnIcon(comp.shadcn, WIDGET_ICONS[comp.widget]) : WIDGET_ICONS[comp.widget],
        run: () => actions.addComponentAtSelection(comp.id),
      });
    }

    const uses = blockUses(project.elements);
    for (const el of project.elements) {
      if (el.kind !== "block" || el.id === owner.id || blockReaches(uses, el.id, owner.id)) continue;
      const blk = el as BlockElement;
      insertItems.push({
        id: `blk-${blk.id}`,
        group: "Insert",
        label: blk.name,
        detail: "Reusable Block",
        icon: WIDGET_ICONS.blockInstance,
        run: () => actions.addBlockAtSelection(blk.id),
      });
    }

    const pageItems: PaletteItem[] = project.elements
      .filter((el): el is UiElement => el.kind === "screen" || el.kind === "block")
      .map((ui) => ({
        id: `page-${ui.id}`,
        group: "Pages",
        label: ui.name,
        detail: ui.kind === "screen" ? ui.route : "Block",
        icon: FileText,
        run: () => openElement(ui.id),
      }));

    const actionItems: PaletteItem[] = [
      { id: "act-macro", group: "Actions", label: "Toggle Macro Zoom Out", detail: "Section overview", icon: ZoomOut, run: onToggleMacroMode },
      { id: "act-preview", group: "Actions", label: "Toggle Clean Preview", detail: "Hide edit chrome", icon: Eye, run: onTogglePreview },
      { id: "act-nav", group: "Actions", label: "Open Navigator", detail: "Widget tree", icon: Layers, run: () => onOpenDrawer("navigator") },
      { id: "act-pages", group: "Actions", label: "Open Pages & Assets", detail: "Screens & tokens", icon: Box, run: () => onOpenDrawer("pages") },
      { id: "act-logic", group: "Actions", label: "Switch to Logic", detail: "Client Actions", icon: Zap, run: () => onSwitchLayer("logic") },
      { id: "act-data", group: "Actions", label: "Switch to Data", detail: "Variables & envs", icon: Database, run: () => onSwitchLayer("data") },
      { id: "act-output", group: "Actions", label: "Toggle Output & TrueChange", detail: "Diagnostics", icon: Terminal, run: onToggleBottom },
    ];

    return [...insertItems, ...pageItems, ...actionItems];
  }, [actions, onOpenDrawer, onSwitchLayer, onToggleBottom, onToggleMacroMode, onTogglePreview, openElement, owner.id, project.elements]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return items.slice(0, 24);
    return items.filter(
      (item) => item.label.toLowerCase().includes(q) || (item.detail?.toLowerCase().includes(q) ?? false) || item.group.toLowerCase().includes(q),
    );
  }, [items, query]);

  const clampedIndex = filtered.length === 0 ? 0 : Math.min(selectedIndex, filtered.length - 1);

  const execute = (item: PaletteItem | undefined) => {
    if (!item) return;
    item.run();
    setQuery("");
    setSelectedIndex(0);
    onOpenChange(false);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      if (filtered.length > 0) setSelectedIndex((i) => (i + 1) % filtered.length);
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      if (filtered.length > 0) setSelectedIndex((i) => (i - 1 + filtered.length) % filtered.length);
    } else if (event.key === "Enter") {
      event.preventDefault();
      execute(filtered[clampedIndex]);
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          setQuery("");
          setSelectedIndex(0);
        }
        onOpenChange(next);
      }}
    >
      <DialogContent className="max-w-lg gap-0 overflow-hidden border-border bg-popover p-0 shadow-2xl">
        <DialogTitle className="sr-only">Quick Insert and Command Palette</DialogTitle>
        <DialogDescription className="sr-only">Search elements, pages, and designer actions.</DialogDescription>

        <div className="flex items-center gap-2 border-b border-border px-3 py-2.5">
          <Search className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <Input
            autoFocus
            aria-label="Quick insert command"
            placeholder="Insert element, jump to page, or run action..."
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setSelectedIndex(0);
            }}
            onKeyDown={onKeyDown}
            className="h-7 border-0 bg-transparent px-0 text-sm shadow-none focus-visible:ring-0"
          />
          <kbd className="rounded border border-border bg-secondary px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">Esc</kbd>
        </div>

        <div role="listbox" aria-label="Command results" className="max-h-80 overflow-y-auto p-1.5">
          {filtered.length === 0 ? (
            <p className="py-8 text-center text-xs text-muted-foreground">No matching elements or actions.</p>
          ) : (
            filtered.map((item, idx) => {
              const Icon = item.icon;
              const active = idx === clampedIndex;
              return (
                <button
                  key={item.id}
                  type="button"
                  role="option"
                  aria-selected={active}
                  onMouseEnter={() => setSelectedIndex(idx)}
                  onClick={() => execute(item)}
                  className={cn(
                    "flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-xs transition-colors",
                    active ? "bg-accent text-foreground" : "text-muted-foreground hover:bg-accent/50 hover:text-foreground",
                  )}
                >
                  <Icon className={cn("size-4 shrink-0", active ? "text-ring" : "text-muted-foreground")} aria-hidden="true" />
                  <span className="min-w-0 flex-1 truncate font-medium text-foreground">{item.label}</span>
                  {item.detail && <span className="truncate text-[11px] text-muted-foreground">{item.detail}</span>}
                  <span className="rounded bg-secondary px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">{item.group}</span>
                </button>
              );
            })
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
