import { useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Textarea } from "@/components/ui/textarea";
import {
  BUILT_IN_FUNCTIONS,
  OPERATORS,
  insertAtCursor,
  type CatalogGroup,
  type CatalogItem,
  type ScopeGroup,
} from "@/domain/expression-catalog";

interface Props {
  initial: string;
  scope: ScopeGroup[];
  onApply: (value: string) => void;
  onClose: () => void;
}

function Group({ group, onInsert }: { group: CatalogGroup; onInsert: (item: CatalogItem) => void }) {
  return (
    <div className="mb-3">
      <h4 className="mb-1 text-xs font-semibold text-muted-foreground uppercase">{group.title}</h4>
      <ul>
        {group.items.map((item) => (
          <li key={item.label}>
            <button
              type="button"
              onDoubleClick={() => onInsert(item)}
              onKeyDown={(event) => event.key === "Enter" && onInsert(item)}
              className="w-full rounded px-2 py-0.5 text-left text-xs hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
            >
              {item.label}
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

export function ExpressionEditorDialog({ initial, scope, onApply, onClose }: Props) {
  const [value, setValue] = useState(initial);
  const area = useRef<HTMLTextAreaElement>(null);

  const insert = (item: CatalogItem) => {
    const element = area.current;
    const start = element?.selectionStart ?? value.length;
    const end = element?.selectionEnd ?? value.length;
    const result = insertAtCursor(value, start, end, item.insert);
    setValue(result.text);
    requestAnimationFrame(() => {
      area.current?.focus();
      area.current?.setSelectionRange(result.cursor, result.cursor);
    });
  };

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Expression Editor</DialogTitle>
          <DialogDescription>Double-click an item on the right to insert it.</DialogDescription>
        </DialogHeader>
        <div className="grid h-[28rem] grid-rows-[10rem_minmax(0,1fr)] gap-3 sm:h-80 sm:grid-cols-[1fr_16rem] sm:grid-rows-1">
          <Textarea
            ref={area}
            aria-label="Expression"
            value={value}
            onChange={(e) => setValue(e.target.value)}
            className="h-full resize-none text-sm"
            autoFocus
          />
          <ScrollArea className="h-full rounded-md border p-2">
            {scope.map((group) => (
              <Group key={group.title} group={group} onInsert={insert} />
            ))}
            {BUILT_IN_FUNCTIONS.map((group) => (
              <Group key={group.title} group={group} onInsert={insert} />
            ))}
            <Group group={{ title: "Operators", items: [...OPERATORS] }} onInsert={insert} />
          </ScrollArea>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button disabled={value.trim() === ""} onClick={() => onApply(value.trim())}>
            Apply
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
