import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import type { DataTypeId } from "@/domain/data-types";
import { BOOLEAN_VALUES, defaultKind, validateDefaultValue, type ValueNoun } from "@/domain/default-value";

interface Props {
  dataType: DataTypeId;
  value: string;
  /** Maximum length, used by text columns. */
  length?: number;
  /** A column that numbers itself cannot have a default. */
  disabled?: boolean;
  label: string;
  /** What the field is called: a column has a default value, a variable has a value. */
  noun?: ValueNoun;
  /** Wording for the empty choice of a True/False value. */
  emptyLabel?: string;
  onChange: (value: string) => void;
}

// Radix Select cannot hold an empty value, so "no default" gets a stand-in.
const NO_DEFAULT = "__none__";

/** A default value field that matches the data type: a picker, a number box, a toggle, and so on. */
export function DefaultValueInput({
  dataType,
  value,
  length,
  disabled,
  label,
  noun = "default value",
  emptyLabel = noun === "value" ? "No value" : "No default",
  onChange,
}: Props) {
  const kind = defaultKind(dataType);
  const problem = validateDefaultValue(dataType, value, length, noun);

  if (kind === "none" || disabled) {
    return (
      <p className="text-xs text-muted-foreground">
        {disabled ? "An auto number column fills itself." : `This data type has no ${noun}.`}
      </p>
    );
  }

  let field: React.ReactNode;
  if (kind === "boolean") {
    field = (
      <Select
        value={value === "" ? NO_DEFAULT : value}
        onValueChange={(next) => onChange(next === NO_DEFAULT ? "" : next)}
      >
        <SelectTrigger size="sm" className="w-36" aria-label={label}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value={NO_DEFAULT}>{emptyLabel}</SelectItem>
          {BOOLEAN_VALUES.map((option) => (
            <SelectItem key={option} value={option}>
              {option}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    );
  } else {
    const props = {
      text: { type: "text", maxLength: length },
      email: { type: "email", placeholder: "name@example.com" },
      phone: { type: "tel", placeholder: "+62 812 3456 7890" },
      integer: { type: "number", step: 1, placeholder: "0" },
      decimal: { type: "number", step: "any", placeholder: "0.00" },
      date: { type: "date" },
      time: { type: "time" },
      dateTime: { type: "datetime-local" },
    }[kind];
    field = (
      <Input
        aria-label={label}
        aria-invalid={problem !== null}
        className="h-7 w-full max-w-64"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        {...props}
      />
    );
  }

  return (
    <div className="grid gap-1">
      {field}
      {problem && (
        <p role="alert" className="text-xs text-destructive">
          {problem}
        </p>
      )}
    </div>
  );
}
