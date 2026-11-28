import { SearchableSelect } from "@/components/searchable-select";
import type { CatalogItem, ScopeGroup } from "@/domain/expression-catalog";
import type { SearchOption } from "@/lib/search";

interface Props {
  label: string;
  value: string;
  scope: ScopeGroup[];
  /** Only these groups are offered, such as the variables or the results of earlier nodes. All when left out. */
  groups?: readonly string[];
  /** Only what holds this kind of value is offered. */
  type?: NonNullable<CatalogItem["type"]>;
  placeholder?: string;
  className?: string;
  onChange: (value: string) => void;
}

/**
 * Picks one piece of data from what is there at this point of the flow, instead of typing an expression: a variable,
 * a field inside it, or what an earlier node made. A value that is no longer on offer is kept and shown, so it is not
 * lost when something upstream changes.
 */
export function DataSelect({ label, value, scope, groups, type, placeholder = "Select data", className, onChange }: Props) {
  const options: SearchOption[] = scope
    .filter((group) => !groups || groups.includes(group.title))
    .flatMap((group) => group.items.filter((item) => !type || item.type === type).map((item) => ({ value: item.insert, label: item.label, group: group.title })));
  const shown = value && !options.some((option) => option.value === value) ? [{ value, label: value, group: "Current" }, ...options] : options;
  return <SearchableSelect label={label} value={value || undefined} options={shown} placeholder={placeholder} className={className} onChange={onChange} />;
}
