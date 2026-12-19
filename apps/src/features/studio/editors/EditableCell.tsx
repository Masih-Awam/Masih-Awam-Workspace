import { useState } from "react";
import { Pencil } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { DataTypeId } from "@/domain/data-types";
import type { StructureElement } from "@/domain/model";
import { cn } from "@/lib/utils";

export function isNumericType(dataType?: DataTypeId): boolean {
  return dataType === "integer" || dataType === "longInteger" || dataType === "decimal" || dataType === "currency";
}

export function defaultValueForType(dataType: DataTypeId): unknown {
  if (isNumericType(dataType)) return 0;
  if (dataType === "boolean") return false;
  if (dataType === "list") return [];
  if (dataType === "structure" || dataType === "record") return {};
  return "";
}

export function buildStructureTemplate(structure?: StructureElement): Record<string, unknown> {
  const record: Record<string, unknown> = {};
  if (!structure) return record;
  for (const attr of structure.attributes) {
    record[attr.name] = defaultValueForType(attr.dataType);
  }
  return record;
}

export function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function formatCellTitle(value: unknown): string {
  if (value === undefined || value === null) return "";
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") return String(value);
  try {
    return JSON.stringify(value);
  } catch {
    return String(value);
  }
}

/**
 * Click-to-edit cell/field component: renders clean type-formatted typography by default
 * and transforms into a focused input/select/textarea on click.
 */
export function EditableCell({
  value,
  dataType,
  readOnly,
  multiline,
  label,
  onCommit,
}: {
  value: unknown;
  dataType?: DataTypeId;
  readOnly?: boolean;
  multiline?: boolean;
  label: string;
  onCommit: (next: unknown) => void;
}) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");

  const isBool = dataType === "boolean" || typeof value === "boolean";
  const isNum = isNumericType(dataType) || typeof value === "number";
  const isComplex =
    isPlainObject(value) || Array.isArray(value) || dataType === "structure" || dataType === "list" || dataType === "record";

  const startEdit = () => {
    if (readOnly) return;
    if (isComplex) {
      setDraft(value === undefined ? "" : JSON.stringify(value));
    } else if (value === undefined || value === null) {
      setDraft("");
    } else {
      setDraft(String(value));
    }
    setEditing(true);
  };

  const commitDraft = () => {
    setEditing(false);
    if (isNum) {
      if (draft.trim() === "") {
        onCommit(undefined);
        return;
      }
      const num = Number(draft);
      onCommit(Number.isNaN(num) ? draft : num);
      return;
    }
    if (isComplex) {
      if (!draft.trim()) {
        onCommit(undefined);
        return;
      }
      try {
        onCommit(JSON.parse(draft) as unknown);
      } catch {
        onCommit(draft);
      }
      return;
    }
    onCommit(draft);
  };

  if (editing && isBool) {
    const strVal = value === true ? "true" : value === false ? "false" : "__unset__";
    return (
      <Select
        open
        value={strVal}
        onOpenChange={(open) => {
          if (!open) setEditing(false);
        }}
        onValueChange={(next) => {
          setEditing(false);
          onCommit(next === "true" ? true : next === "false" ? false : undefined);
        }}
      >
        <SelectTrigger size="sm" aria-label={label} className="h-7 w-28 font-mono text-xs">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="__unset__">unset</SelectItem>
          <SelectItem value="true">true</SelectItem>
          <SelectItem value="false">false</SelectItem>
        </SelectContent>
      </Select>
    );
  }

  if (editing) {
    const useTextarea = multiline && !isNum && !isComplex && draft.length > 60;
    if (useTextarea) {
      return (
        <textarea
          autoFocus
          rows={3}
          aria-label={label}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onBlur={commitDraft}
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              e.preventDefault();
              setEditing(false);
            } else if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
              e.preventDefault();
              commitDraft();
            }
          }}
          className="w-full rounded-md border border-ring bg-background px-2 py-1 text-xs leading-relaxed text-foreground focus-visible:outline-none"
        />
      );
    }
    return (
      <Input
        autoFocus
        type={isNum ? "number" : "text"}
        step={dataType === "decimal" || dataType === "currency" ? "any" : isNum ? 1 : undefined}
        aria-label={label}
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commitDraft}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            e.preventDefault();
            setEditing(false);
          } else if (e.key === "Enter") {
            e.preventDefault();
            commitDraft();
          }
        }}
        className={cn(
          "h-7 w-full border-ring bg-background px-2 text-xs",
          (isNum || isComplex) && "font-mono tabular-nums",
        )}
      />
    );
  }

  const fullText = formatCellTitle(value);
  const isUnset = value === undefined || value === null || value === "";

  let display: React.ReactNode;
  if (isUnset) {
    display = <span className="text-muted-foreground/60">—</span>;
  } else if (typeof value === "boolean") {
    display = (
      <span
        className={cn(
          "inline-flex items-center rounded px-1.5 py-0.5 font-mono text-[11px] font-medium",
          value
            ? "bg-emerald-500/12 text-emerald-700 dark:text-emerald-400"
            : "bg-zinc-500/12 text-zinc-600 dark:text-zinc-400",
        )}
      >
        {String(value)}
      </span>
    );
  } else if (typeof value === "number") {
    display = <span className="font-mono text-xs tabular-nums text-foreground">{value}</span>;
  } else if (Array.isArray(value)) {
    display = (
      <span className="rounded bg-secondary px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
        [{value.length} items]
      </span>
    );
  } else if (isPlainObject(value)) {
    display = (
      <span className="rounded bg-secondary px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
        {"{"}
        {Object.keys(value).length} keys
        {"}"}
      </span>
    );
  } else {
    display = (
      <span
        className={cn(
          "text-xs text-foreground",
          multiline ? "whitespace-pre-wrap break-words leading-relaxed" : "block truncate",
        )}
      >
        {String(value)}
      </span>
    );
  }

  return (
    <button
      type="button"
      disabled={readOnly}
      title={readOnly ? fullText : fullText ? `${fullText}\n(Click to edit)` : "Click to edit"}
      onClick={startEdit}
      className={cn(
        "group/cell flex min-h-7 w-full items-center justify-between gap-1.5 rounded px-1.5 py-1 text-left transition-colors",
        readOnly ? "cursor-default" : "cursor-text hover:bg-accent/60 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
      )}
    >
      <span className="min-w-0 flex-1">{display}</span>
      {!readOnly && (
        <Pencil className="size-2.5 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover/cell:opacity-70" />
      )}
    </button>
  );
}
