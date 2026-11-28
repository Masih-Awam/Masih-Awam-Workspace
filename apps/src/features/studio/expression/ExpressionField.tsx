import { useRef } from "react";
import { Input } from "@/components/ui/input";
import { insertAtCursor, type ScopeGroup } from "@/domain/expression-catalog";
import { InsertPicker } from "./InsertPicker";

interface Props {
  label: string;
  value: string;
  scope: ScopeGroup[];
  onChange: (value: string) => void;
}

/**
 * An expression you can type, such as a condition or a message. The button beside it lists what is there to use at
 * this point of the flow, and one click puts the choice in where the cursor was.
 */
export function ExpressionField({ label, value, scope, onChange }: Props) {
  const input = useRef<HTMLInputElement>(null);
  const selection = useRef<[number, number]>([value.length, value.length]);
  return (
    <div className="flex gap-1">
      <Input ref={input} aria-label={label} className="h-7 text-xs" value={value} onChange={(e) => onChange(e.target.value)} />
      <InsertPicker
        label={label}
        scope={scope}
        onOpen={() => {
          selection.current = [input.current?.selectionStart ?? value.length, input.current?.selectionEnd ?? value.length];
        }}
        onPick={(insert) => {
          const result = insertAtCursor(value, selection.current[0], selection.current[1], insert);
          onChange(result.text);
          requestAnimationFrame(() => {
            input.current?.focus();
            input.current?.setSelectionRange(result.cursor, result.cursor);
          });
        }}
      />
    </div>
  );
}
