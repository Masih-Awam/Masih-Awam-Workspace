import { useState } from "react";
import { Ellipsis } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { ScopeGroup } from "@/domain/expression-catalog";
import { ExpressionEditorDialog } from "./ExpressionEditorDialog";

interface Props {
  label: string;
  value: string;
  scope: ScopeGroup[];
  onChange: (value: string) => void;
}

export function ExpressionField({ label, value, scope, onChange }: Props) {
  const [open, setOpen] = useState(false);
  return (
    <div className="flex gap-1">
      <Input
        aria-label={label}
        className="h-7 font-mono text-xs"
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
      <Button
        variant="outline"
        size="icon-sm"
        className="size-7 shrink-0"
        aria-label={`Open expression editor for ${label}`}
        onClick={() => setOpen(true)}
      >
        <Ellipsis className="size-4" />
      </Button>
      {open && (
        <ExpressionEditorDialog
          initial={value}
          scope={scope}
          onClose={() => setOpen(false)}
          onApply={(next) => {
            onChange(next);
            setOpen(false);
          }}
        />
      )}
    </div>
  );
}
