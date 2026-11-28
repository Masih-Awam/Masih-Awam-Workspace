import { Lock } from "lucide-react";
import type { ModelElement } from "@/domain/model";
import { ELEMENT_ICONS } from "./icons";

/** The icon of an element. A static table gets a small lock so it reads differently at a glance. */
export function ElementIcon({ element, className }: { element: ModelElement; className?: string }) {
  const Icon = ELEMENT_ICONS[element.kind];
  const isStatic = element.kind === "entity" && element.isStatic;
  if (!isStatic) return <Icon className={className} aria-hidden="true" />;
  return (
    <span className="relative inline-flex shrink-0" title="Static table">
      <Icon className={className} aria-hidden="true" />
      <Lock
        aria-hidden="true"
        className="absolute -right-1 -bottom-1 size-2 rounded-[2px] bg-background text-foreground"
        strokeWidth={3}
      />
    </span>
  );
}
