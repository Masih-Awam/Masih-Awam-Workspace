import { useMemo, useState } from "react";
import { Search } from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { WIDGET_GROUPS, blockReaches, blockUses, widgetsIn } from "@/domain/widgets";
import type { BlockElement, UiElement, WidgetType } from "@/domain/model";
import type { Project } from "@/domain/project";
import { filterOptions, type SearchOption } from "@/lib/search";
import { WIDGET_ICONS } from "./widget-style";

interface BlockInserterProps {
  open: boolean;
  project: Project;
  owner: UiElement;
  onOpenChange: (open: boolean) => void;
  onInsertWidget: (type: WidgetType) => void;
  onInsertBlock: (blockId: string) => void;
}

/** A searchable catalogue of widgets and the reusable Blocks that can safely be used here. */
export function BlockInserter({ open, project, owner, onOpenChange, onInsertWidget, onInsertBlock }: BlockInserterProps) {
  const [query, setQuery] = useState("");
  const uses = useMemo(() => blockUses(project.elements), [project.elements]);
  const widgets = WIDGET_GROUPS.flatMap((group) =>
    widgetsIn(group).filter((definition) => definition.type !== "blockInstance").map((definition) => ({ value: definition.type, label: definition.label, group, type: definition.type })),
  );
  const blocks = project.elements
    .filter((element): element is BlockElement => element.kind === "block" && element.id !== owner.id && !blockReaches(uses, element.id, owner.id))
    .map((block) => ({ value: block.id, label: block.name, group: "Reusable Blocks" }));
  const shownWidgets = filterOptions(widgets, query);
  const shownBlocks = filterOptions(blocks, query);

  const chooseWidget = (type: WidgetType) => {
    onInsertWidget(type);
    onOpenChange(false);
  };
  const chooseBlock = (id: string) => {
    onInsertBlock(id);
    onOpenChange(false);
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        onOpenChange(next);
        if (!next) setQuery("");
      }}
    >
      <DialogContent className="gap-3 p-4 sm:max-w-lg" aria-describedby="block-inserter-description">
        <DialogHeader className="gap-1 text-left">
          <DialogTitle>Add to {owner.name}</DialogTitle>
          <DialogDescription id="block-inserter-description">Search for a widget or a reusable Block.</DialogDescription>
        </DialogHeader>
        <div className="relative">
          <Search className="pointer-events-none absolute top-2.5 left-2.5 size-4 text-muted-foreground" aria-hidden="true" />
          <Input
            autoFocus
            aria-label="Search widgets and Blocks"
            placeholder="Search widgets and Blocks"
            className="pl-8"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
          />
        </div>
        <div className="max-h-[min(60vh,28rem)] overflow-y-auto pr-1">
          <h3 className="px-1 py-2 text-xs font-medium text-muted-foreground">Widgets</h3>
          {shownWidgets.length === 0 && shownBlocks.length === 0 ? (
            <p className="px-2 py-8 text-center text-sm text-muted-foreground">No matching widgets or Blocks.</p>
          ) : (
            <div className="grid grid-cols-2 gap-1">
              {shownWidgets.map((option) => {
                const Icon = WIDGET_ICONS[option.type];
                return (
                  <button
                    key={option.value}
                    type="button"
                    onClick={() => chooseWidget(option.type)}
                    className="flex min-h-10 items-center gap-2 rounded-md border border-transparent px-2 text-left text-sm hover:border-border hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                  >
                    <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                    <span className="truncate">{option.label}</span>
                    <span className="ml-auto hidden text-[10px] text-muted-foreground sm:block">{option.group}</span>
                  </button>
                );
              })}
            </div>
          )}
          {blocks.length > 0 && (
            <>
              <h3 className="px-1 py-2 text-xs font-medium text-muted-foreground">Reusable Blocks</h3>
              {shownBlocks.length > 0 ? (
                <div className="grid grid-cols-2 gap-1">
                  {shownBlocks.map((block: SearchOption) => (
                    <button
                      key={block.value}
                      type="button"
                      onClick={() => chooseBlock(block.value)}
                      className="flex min-h-10 items-center gap-2 rounded-md border border-transparent px-2 text-left text-sm hover:border-border hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                    >
                      <WIDGET_ICONS.blockInstance className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                      <span className="truncate">{block.label}</span>
                    </button>
                  ))}
                </div>
              ) : query ? (
                <p className="px-2 py-2 text-sm text-muted-foreground">No matching reusable Blocks.</p>
              ) : null}
            </>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
