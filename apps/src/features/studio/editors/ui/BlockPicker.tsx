import { useMemo, useState } from "react";
import {
  Activity,
  ChevronDown,
  ChevronRight,
  Columns2,
  Columns3,
  Columns4,
  Compass,
  CreditCard,
  Inbox,
  LayoutDashboard,
  LayoutGrid,
  LayoutPanelLeft,
  LogIn,
  Megaphone,
  PanelBottom,
  PanelTop,
  Search,
  Settings,
  Sparkles,
  Table2,
  UserPlus,
  type LucideIcon,
} from "lucide-react";
import { Input } from "@/components/ui/input";
import { SHADCN_CATEGORIES, shadcnSpecBySlug, type ShadcnCategory } from "@/domain/shadcn-catalog";
import { LAYOUT_PATTERNS, type LayoutPatternIcon } from "@/domain/shadcn-patterns";
import { WIDGET_DEFS, blockReaches, blockUses } from "@/domain/widgets";
import type { BlockElement, UiComponentElement, UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { filterOptions } from "@/lib/search";
import { useStudioStore } from "@/store/studio-store";
import { SHADCN_CATEGORY_TONES, shadcnIcon } from "./shadcn/shadcn-icons";
import { BLOCK_DRAG_TYPE, COMPONENT_DRAG_TYPE, PATTERN_DRAG_TYPE } from "./use-widget-actions";
import { WIDGET_ICONS } from "./widget-style";

const PATTERN_ICONS: Record<LayoutPatternIcon, LucideIcon> = {
  cols2: Columns2,
  cols3: Columns3,
  cols4: Columns4,
  appShell: LayoutPanelLeft,
  loginScreen: LogIn,
  signupScreen: UserPlus,
  pageHeader: PanelTop,
  statCards: LayoutDashboard,
  dataTableCard: Table2,
  activityFeed: Activity,
  settingsCard: Settings,
  emptyState: Inbox,
  siteHeader: Compass,
  heroSection: Sparkles,
  featureGrid: LayoutGrid,
  pricingSection: CreditCard,
  ctaBanner: Megaphone,
  siteFooter: PanelBottom,
};

const ROW =
  "flex w-full items-center gap-2.5 rounded-md px-2 py-1 text-left text-sm hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none";

function Row({
  icon: Icon,
  label,
  title,
  tone,
  onClick,
  drag,
}: {
  icon: LucideIcon;
  label: string;
  title?: string;
  tone: string;
  onClick?: () => void;
  drag?: { mime: string; value: string };
}) {
  const setTreePanel = useStudioStore((state) => state.setTreePanel);
  return (
    <li>
      <button
        type="button"
        title={title}
        draggable={drag !== undefined}
        onDragStart={(event) => {
          if (!drag) return;
          event.dataTransfer.setData(drag.mime, drag.value);
          event.dataTransfer.effectAllowed = "copy";
          setTreePanel("widgets");
        }}
        onClick={onClick}
        className={drag ? `${ROW} cursor-grab active:cursor-grabbing` : ROW}
      >
        <span className={`grid size-7 shrink-0 place-items-center rounded-md ${tone}`}>
          <Icon className="size-4" aria-hidden="true" />
        </span>
        <span className="min-w-0 truncate">{label}</span>
      </button>
    </li>
  );
}

/**
 * What a screen or block can be built from: shadcn/ui components grouped by UI category,
 * non-shadcn Studio primitives, and reusable Blocks.
 */
export function BlockPicker({
  project,
  owner,
  onInsertBlock,
  onInsertComponent,
  onInsertPattern,
  draggable = false,
}: {
  project: Project;
  owner: UiElement;
  onInsertBlock?: (blockId: string) => void;
  onInsertComponent?: (componentId: string) => void;
  onInsertPattern?: (patternId: string) => void;
  draggable?: boolean;
}) {
  const [query, setQuery] = useState("");
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set());
  const uses = useMemo(() => blockUses(project.elements), [project.elements]);
  const all = project.elements.filter((element): element is UiComponentElement => element.kind === "uiComponent");
  const components = all.filter((component, index) => !all.slice(index + 1).some((later) => later.name === component.name && later.widget === component.widget));

  const categoryGroups = useMemo(() => {
    const byCategory = new Map<ShadcnCategory | "Primitives", { value: string; label: string; icon: LucideIcon; description?: string }[]>();
    for (const cat of SHADCN_CATEGORIES) byCategory.set(cat, []);
    byCategory.set("Primitives", []);

    for (const comp of components) {
      const spec = shadcnSpecBySlug(comp.shadcn);
      const entry = {
        value: comp.id,
        label: comp.name,
        icon: comp.shadcn ? shadcnIcon(comp.shadcn, WIDGET_ICONS[comp.widget]) : WIDGET_ICONS[comp.widget],
        description: spec?.description ?? WIDGET_DEFS[comp.widget].label,
      };
      const key: ShadcnCategory | "Primitives" = spec ? spec.category : "Primitives";
      byCategory.get(key)!.push(entry);
    }

    return [...byCategory.entries()]
      .map(([group, items]) => ({ group, components: filterOptions(items, query) }))
      .filter((entry) => entry.components.length > 0);
  }, [components, query]);

  const blocks = project.kind === "uiux"
    ? []
    : project.elements.filter(
        (element): element is BlockElement => element.kind === "block" && element.id !== owner.id && !blockReaches(uses, element.id, owner.id),
      );
  const shownBlocks = filterOptions(
    blocks.map((block) => ({ value: block.id, label: block.name })),
    query,
  );
  const shownPatterns =
    project.kind === "frontend" || project.kind === "fullstack"
      ? filterOptions(
          LAYOUT_PATTERNS.filter((p) => p.group === "patterns").map((p) => ({ value: p.id, label: p.name, icon: PATTERN_ICONS[p.icon], description: p.description })),
          query,
        )
      : [];
  const shownComponentBlocks =
    project.kind === "frontend" || project.kind === "fullstack"
      ? filterOptions(
          LAYOUT_PATTERNS.filter((p) => p.group === "blocks").map((p) => ({ value: p.id, label: p.name, icon: PATTERN_ICONS[p.icon], description: p.description })),
          query,
        )
      : [];

  const toggleGroup = (group: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(group)) next.delete(group);
      else next.add(group);
      return next;
    });
  };

  return (
    <div className="px-2 py-1">
      <div className="relative mb-1">
        <Search className="pointer-events-none absolute top-2 left-2.5 size-4 text-muted-foreground" aria-hidden="true" />
        <Input
          aria-label="Search UI Components and Blocks"
          placeholder="Search 68+ shadcn components..."
          className="h-8 pl-8"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
      </div>
      {categoryGroups.length === 0 && shownBlocks.length === 0 && shownPatterns.length === 0 && shownComponentBlocks.length === 0 && (
        <p className="px-2 py-6 text-center text-sm text-muted-foreground">
          {components.length === 0 && blocks.length === 0 ? "No UI Components. Choose a Design System in the tree to get them." : "No matching UI Components or Blocks."}
        </p>
      )}
      {[
        { title: "Patterns", items: shownPatterns, tone: SHADCN_CATEGORY_TONES.Patterns },
        { title: "Component Blocks", items: shownComponentBlocks, tone: SHADCN_CATEGORY_TONES.Blocks },
      ]
        .filter((sec) => sec.items.length > 0)
        .map((sec) => {
          const isOpen = query.trim().length > 0 || !collapsed.has(sec.title);
          return (
            <div key={sec.title} className="mb-1.5">
              <button
                type="button"
                onClick={() => toggleGroup(sec.title)}
                className="flex w-full items-center gap-1 rounded px-1.5 pt-2 pb-1 text-left text-[11px] font-semibold tracking-wide text-muted-foreground uppercase hover:text-foreground"
              >
                {isOpen ? <ChevronDown className="size-3" /> : <ChevronRight className="size-3" />}
                <span>{sec.title}</span>
                <span className="ml-auto text-[10px] font-normal opacity-70">{sec.items.length}</span>
              </button>
              {isOpen && (
                <ul>
                  {sec.items.map((pattern) => (
                    <Row
                      key={pattern.value}
                      icon={pattern.icon}
                      label={pattern.label}
                      title={pattern.description}
                      tone={sec.tone}
                      drag={draggable ? { mime: PATTERN_DRAG_TYPE, value: pattern.value } : undefined}
                      onClick={onInsertPattern && (() => onInsertPattern(pattern.value))}
                    />
                  ))}
                </ul>
              )}
            </div>
          );
        })}
      {categoryGroups.map(({ group, components: shown }) => {
        const isOpen = query.trim().length > 0 || !collapsed.has(group);
        return (
          <div key={group} className="mb-1.5">
            <button
              type="button"
              onClick={() => toggleGroup(group)}
              className="flex w-full items-center gap-1 rounded px-1.5 pt-2 pb-1 text-left text-[11px] font-semibold tracking-wide text-muted-foreground uppercase hover:text-foreground"
            >
              {isOpen ? <ChevronDown className="size-3" /> : <ChevronRight className="size-3" />}
              <span>{group}</span>
              <span className="ml-auto text-[10px] font-normal opacity-70">{shown.length}</span>
            </button>
            {isOpen && (
              <ul>
                {shown.map((component) => (
                  <Row
                    key={component.value}
                    icon={component.icon}
                    label={component.label}
                    title={component.description}
                    tone={SHADCN_CATEGORY_TONES[group]}
                    drag={draggable ? { mime: COMPONENT_DRAG_TYPE, value: component.value } : undefined}
                    onClick={onInsertComponent && (() => onInsertComponent(component.value))}
                  />
                ))}
              </ul>
            )}
          </div>
        );
      })}
      {shownBlocks.length > 0 && (
        <div className="mb-2">
          <h3 className="px-2 pt-2 pb-1 text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">Reusable Blocks</h3>
          <ul>
            {shownBlocks.map((block) => (
              <Row
                key={block.value}
                icon={WIDGET_ICONS.blockInstance}
                label={block.label}
                tone={SHADCN_CATEGORY_TONES.Blocks}
                drag={draggable ? { mime: BLOCK_DRAG_TYPE, value: block.value } : undefined}
                onClick={onInsertBlock && (() => onInsertBlock(block.value))}
              />
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
