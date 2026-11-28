import { Lock, Pencil, TableProperties } from "lucide-react";
import type { ModelElement } from "@/domain/model";
import { ELEMENT_ICONS } from "./icons";

/** Table shape indicates its kind; the badge indicates configured access. */
export function ElementIcon({ element, className }: { element: ModelElement; className?: string }) {
  const Icon = ELEMENT_ICONS[element.kind];
  if (element.kind !== "entity") return <Icon className={className} aria-hidden="true" />;
  const TableIcon = element.isStatic ? TableProperties : Icon;
  const readOnly = (element.access ?? (element.isStatic ? "read-only" : "read-write")) === "read-only";
  const AccessIcon = readOnly ? Lock : Pencil;
  return (
    <span className="relative inline-flex shrink-0" title={`${element.isStatic ? "Static table" : "Table"} · ${readOnly ? "Read-only" : "Read and write"}`}>
      <TableIcon className={className} aria-hidden="true" />
      <AccessIcon
        aria-hidden="true"
        className="absolute -right-1 -bottom-1 size-2.5 rounded-[2px] bg-background text-foreground"
        strokeWidth={2.5}
      />
    </span>
  );
}
