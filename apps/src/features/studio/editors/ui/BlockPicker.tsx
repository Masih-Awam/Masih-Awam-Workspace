import { useMemo, useState } from "react";
import { Search, type LucideIcon } from "lucide-react";
import { Input } from "@/components/ui/input";
import { WIDGET_DEFS, WIDGET_GROUPS, blockReaches, blockUses } from "@/domain/widgets";
import type { BlockElement, UiComponentElement, UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { filterOptions } from "@/lib/search";
import { useStudioStore } from "@/store/studio-store";
import { BLOCK_DRAG_TYPE, COMPONENT_DRAG_TYPE } from "./use-widget-actions";
import { WIDGET_ICONS } from "./widget-style";

const ROW =
  "flex w-full items-center gap-2.5 rounded-md px-2 py-1 text-left text-sm hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none";

function Heading({ children }: { children: string }) {
  return <h3 className="px-2 pt-2 pb-1 text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">{children}</h3>;
}

function Row({ icon: Icon, label, onClick, drag }: { icon: LucideIcon; label: string; onClick?: () => void; drag?: { mime: string; value: string } }) {
  const setTreePanel = useStudioStore((state) => state.setTreePanel);
  return (
    <li>
      <button
        type="button"
        draggable={drag !== undefined}
        onDragStart={(event) => {
          if (!drag) return;
          event.dataTransfer.setData(drag.mime, drag.value);
          event.dataTransfer.effectAllowed = "copy";
          // The List View is a place to drop on too, so show it.
          setTreePanel("widgets");
        }}
        onClick={onClick}
        className={drag ? `${ROW} cursor-grab active:cursor-grabbing` : ROW}
      >
        <span className="grid size-7 shrink-0 place-items-center rounded-md bg-sky-500/15 text-sky-700 dark:text-sky-300">
          <Icon className="size-4" aria-hidden="true" />
        </span>
        <span className="min-w-0 truncate">{label}</span>
      </button>
    </li>
  );
}

/**
 * What a screen or block can be built from: the UI Components of the project's Design System, by the kind of widget they are, and the
 * reusable Blocks that can be used here without a Block holding itself. The toolbox and the canvas's add-block dialog
 * both show it; where a choice lands is up to the caller. A component that is not in the project is not offered.
 */
export function BlockPicker({
  project,
  owner,
  onInsertBlock,
  onInsertComponent,
  draggable = false,
}: {
  project: Project;
  owner: UiElement;
  /** What a click does. Without it a click does nothing, and the toolbox on a desktop is for dragging. */
  onInsertBlock?: (blockId: string) => void;
  onInsertComponent?: (componentId: string) => void;
  /** Components and Blocks can be dragged onto the canvas and the List View. */
  draggable?: boolean;
}) {
  const [query, setQuery] = useState("");
  const uses = useMemo(() => blockUses(project.elements), [project.elements]);
  const all = project.elements.filter((element): element is UiComponentElement => element.kind === "uiComponent");
  // The Design System's components come after the project's own, and take the place of one with the same name and kind.
  const components = all.filter((component, index) => !all.slice(index + 1).some((later) => later.name === component.name && later.widget === component.widget));
  const groups = WIDGET_GROUPS.map((group) => ({
    group,
    components: filterOptions(
      components.filter((component) => WIDGET_DEFS[component.widget].group === group).map((component) => ({ value: component.id, label: component.name, type: component.widget })),
      query,
    ),
  })).filter((entry) => entry.components.length > 0);
  const blocks = project.kind === "uiux"
    ? []
    : project.elements.filter(
        (element): element is BlockElement => element.kind === "block" && element.id !== owner.id && !blockReaches(uses, element.id, owner.id),
      );
  const shownBlocks = filterOptions(
    blocks.map((block) => ({ value: block.id, label: block.name })),
    query,
  );

  return (
    <div className="px-2 py-1">
      <div className="relative">
        <Search className="pointer-events-none absolute top-2 left-2.5 size-4 text-muted-foreground" aria-hidden="true" />
        <Input
          aria-label="Search UI Components and Blocks"
          placeholder="Search UI Components and Blocks"
          className="h-8 pl-8"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
      </div>
      {groups.length === 0 && shownBlocks.length === 0 && (
        <p className="px-2 py-6 text-center text-sm text-muted-foreground">
          {components.length === 0 && blocks.length === 0 ? "No UI Components. Choose a Design System in the tree to get them." : "No matching UI Components or Blocks."}
        </p>
      )}
      {groups.map(({ group, components: shown }) => (
        <div key={group} className="mb-2">
          <Heading>{group}</Heading>
          <ul>
            {shown.map((component) => (
              <Row
                key={component.value}
                icon={WIDGET_ICONS[component.type]}
                label={component.label}
                drag={draggable ? { mime: COMPONENT_DRAG_TYPE, value: component.value } : undefined}
                onClick={onInsertComponent && (() => onInsertComponent(component.value))}
              />
            ))}
          </ul>
        </div>
      ))}
      {shownBlocks.length > 0 && (
        <div className="mb-2">
          <Heading>Reusable Blocks</Heading>
          <ul>
            {shownBlocks.map((block) => (
              <Row key={block.value} icon={WIDGET_ICONS.blockInstance} label={block.label} drag={draggable ? { mime: BLOCK_DRAG_TYPE, value: block.value } : undefined} onClick={onInsertBlock && (() => onInsertBlock(block.value))} />
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
