import { useEffect, useRef, useState } from "react";
import { Check, ChevronDown } from "lucide-react";
import { Popover } from "radix-ui";
import { Input } from "@/components/ui/input";
import { filterOptions, type SearchOption } from "@/lib/search";
import { cn } from "@/lib/utils";

/**
 * A select with a search box, for lists that can grow long: tables, actions, structures. Type to narrow the
 * list, use the arrow keys and Enter to pick, or click.
 */
export function SearchableSelect({
  value,
  options,
  onChange,
  label,
  placeholder = "Select",
  className,
  disabled,
}: {
  value: string | undefined;
  options: readonly SearchOption[];
  onChange: (value: string) => void;
  /** Names the control for assistive technology and the search box. */
  label: string;
  placeholder?: string;
  className?: string;
  disabled?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const list = useRef<HTMLDivElement>(null);
  const shown = filterOptions(options, query);
  const selected = options.find((option) => option.value === value);

  useEffect(() => {
    list.current?.querySelector('[data-active="true"]')?.scrollIntoView({ block: "nearest" });
  }, [active, open, query]);

  const choose = (option: SearchOption | undefined) => {
    if (!option) return;
    onChange(option.value);
    setOpen(false);
  };

  return (
    <Popover.Root
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) {
          setQuery("");
          setActive(Math.max(0, options.findIndex((option) => option.value === value)));
        }
      }}
    >
      <Popover.Trigger asChild>
        <button
          type="button"
          role="combobox"
          aria-expanded={open}
          aria-label={label}
          disabled={disabled}
          className={cn(
            "flex h-8 w-full min-w-0 max-w-full items-center justify-between gap-2 overflow-hidden rounded-md border border-input bg-secondary/60 px-2.5 text-left text-xs shadow-xs transition-colors outline-none hover:border-ring/50 focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50",
            className,
          )}
        >
          <span title={selected?.label ?? placeholder} className={cn("block min-w-0 flex-1 truncate", !selected && "text-muted-foreground")}>
            {selected?.label ?? placeholder}
          </span>
          <ChevronDown className="size-3.5 shrink-0 text-muted-foreground" />
        </button>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          align="start"
          sideOffset={4}
          className="z-50 w-[max(var(--radix-popover-trigger-width),14rem)] max-w-[min(24rem,var(--radix-popover-content-available-width))] rounded-md border bg-popover p-1 text-popover-foreground shadow-md"
        >
          <Input
            autoFocus
            aria-label={`Search ${label}`}
            placeholder="Search"
            className="mb-1 h-8 text-xs"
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
                if (!shown[active]?.disabled) choose(shown[active]);
              }
            }}
          />
          <div ref={list} role="listbox" aria-label={label} className="max-h-64 overflow-y-auto">
            {shown.length === 0 && <p className="px-2 py-3 text-center text-xs text-muted-foreground">No matches.</p>}
            {shown.map((option, index) => (
              <div key={option.value}>
                {option.group && option.group !== shown[index - 1]?.group && (
                  <p className="px-2 pt-2 pb-1 text-[11px] font-medium text-muted-foreground">{option.group}</p>
                )}
                <button
                  type="button"
                  role="option"
                  aria-selected={option.value === value}
                  aria-disabled={option.disabled || undefined}
                  title={option.note}
                  data-active={index === active}
                  onClick={() => !option.disabled && choose(option)}
                  onMouseMove={() => setActive(index)}
                  className={cn(
                    "flex w-full items-center justify-between gap-2 rounded-sm px-2 py-1.5 text-left text-xs outline-none",
                    index === active && "bg-accent text-accent-foreground",
                    option.disabled && "cursor-not-allowed opacity-50",
                  )}
                >
                  <span className="min-w-0 break-words">{option.label}</span>
                  {option.value === value && <Check className="size-3.5 shrink-0 text-ring" />}
                </button>
              </div>
            ))}
          </div>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
