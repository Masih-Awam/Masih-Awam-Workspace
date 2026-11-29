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
        className="group flex min-h-7 w-full min-w-0 items-start gap-2 rounded-md border border-input bg-transparent px-2 py-1 text-left shadow-xs transition-[color,box-shadow] outline-none hover:bg-accent/50 focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 dark:bg-input/30"
      >
        <span className={cn("line-clamp-3 min-w-0 flex-1 font-mono text-xs break-words", !value && "font-sans text-muted-foreground")}>{value || "Add an expression"}</span>
        <SquareFunction className="mt-0.5 size-4 shrink-0 text-muted-foreground group-hover:text-foreground" aria-hidden="true" />
      </button>
      {open && <ExpressionEditorDialog label={label} value={value} scope={scope} onApply={onChange} onClose={() => setOpen(false)} />}
    </>
  );
}
