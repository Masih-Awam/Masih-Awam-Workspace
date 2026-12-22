import { useState } from "react";
import { SquareFunction } from "lucide-react";
import type { ScopeGroup } from "@/domain/expression-catalog";
import { cn } from "@/lib/utils";
import { ExpressionEditorDialog } from "./ExpressionEditorDialog";

interface Props {
  label: string;
  value: string;
  scope: ScopeGroup[];
  onChange: (value: string) => void;
}

/**
 * An expression, such as a condition or a message, shown as it reads. Opening it brings up the Expression Editor,
 * where it is written with what is there to use at this point of the flow.
 */
export function ExpressionField({ label, value, scope, onChange }: Props) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        aria-label={`Edit ${label}`}
        title={value || undefined}
        onClick={() => setOpen(true)}
        className="group flex h-8 w-full min-w-0 items-center gap-2 rounded-md border border-input bg-secondary/60 px-2.5 text-left shadow-xs transition-[color,box-shadow,border-color] outline-none hover:border-ring/50 hover:bg-accent/50 focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
      >
        <span className={cn("min-w-0 flex-1 truncate font-mono text-[11px] text-foreground", !value && "font-sans text-xs text-muted-foreground/75")}>
          {value || "Add an expression"}
        </span>
        <SquareFunction className="size-3.5 shrink-0 text-muted-foreground transition-colors group-hover:text-ring" aria-hidden="true" />
      </button>
      {open && <ExpressionEditorDialog label={label} value={value} scope={scope} onApply={onChange} onClose={() => setOpen(false)} />}
    </>
  );
}
