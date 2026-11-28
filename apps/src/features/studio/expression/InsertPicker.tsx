import { useState } from "react";
import { Variable } from "lucide-react";
import { Popover } from "radix-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { BUILT_IN_FUNCTIONS, type ScopeGroup } from "@/domain/expression-catalog";
import { filterOptions } from "@/lib/search";
import { cn } from "@/lib/utils";

interface Props {
  label: string;
  scope: ScopeGroup[];
  /** Called as it opens, to note where the cursor was. */
  onOpen: () => void;
  onPick: (insert: string) => void;
}

/** A small list of what can go into an expression at this point, and the built-in functions. One click puts it in. */
export function InsertPicker({ label, scope, onOpen, onPick }: Props) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const items = [
    ...scope.flatMap((group) => group.items.map((item) => ({ value: item.insert, label: item.label, group: group.title }))),
    ...BUILT_IN_FUNCTIONS.flatMap((group) => group.items.map((item) => ({ value: item.insert, label: item.label, group: `${group.title} functions` }))),
  ];
  const shown = filterOptions(items, query);
  const pick = (value: string | undefined) => {
    if (value === undefined) return;
    onPick(value);
    setOpen(false);
  };

  return (
    <Popover.Root
      open={open}
      onOpenChange={(next) => {
        if (next) {
          onOpen();
          setQuery("");
          setActive(0);
        }
        setOpen(next);
      }}
    >
      <Popover.Trigger asChild>
        <Button variant="outline" size="icon-sm" className="size-7 shrink-0" aria-label={`Insert into ${label}`} title="Insert a variable, a result, or a function">
          <Variable className="size-4" />
        </Button>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content align="end" sideOffset={4} className="z-50 w-72 rounded-md border bg-popover p-1 text-popover-foreground shadow-md">
          <Input
            autoFocus
            aria-label={`Search what to insert into ${label}`}
            placeholder="Search"
            className="mb-1 h-8"
            value={query}
            onChange={(event) => {
              setQuery(event.target.value);
              setActive(0);
            }}
            onKeyDown={(event) => {
              if (event.key === "ArrowDown") {
                event.preventDefault();
                setActive((current) => Math.min(current + 1, shown.length - 1));
              } else if (event.key === "ArrowUp") {
                event.preventDefault();
                setActive((current) => Math.max(current - 1, 0));
              } else if (event.key === "Enter") {
                event.preventDefault();
                pick(shown[active]?.value);
              }
            }}
          />
          <div role="listbox" aria-label={label} className="max-h-64 overflow-y-auto">
            {shown.length === 0 && <p className="px-2 py-3 text-center text-sm text-muted-foreground">No matches.</p>}
            {shown.map((option, index) => (
              <div key={`${option.group}:${option.label}`}>
                {option.group !== shown[index - 1]?.group && <p className="px-2 pt-2 pb-1 text-xs text-muted-foreground">{option.group}</p>}
                <button
                  type="button"
                  role="option"
                  aria-selected={index === active}
                  onClick={() => pick(option.value)}
                  onMouseMove={() => setActive(index)}
                  className={cn("flex w-full rounded-sm px-2 py-1 text-left text-sm outline-none", index === active && "bg-accent text-accent-foreground")}
                >
                  <span className="min-w-0 break-words">{option.label}</span>
                </button>
              </div>
            ))}
          </div>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
