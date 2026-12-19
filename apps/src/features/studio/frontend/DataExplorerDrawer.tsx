import { Braces, Database, Globe, HardDrive, KeyRound, Plus, Search, Table2, X } from "lucide-react";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import type { StructureElement, VariableElement, VariableKind } from "@/domain/model";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";

const DATA_GROUPS: readonly {
  kind: VariableKind;
  label: string;
  hint: string;
  icon: typeof KeyRound;
}[] = [
  { kind: "siteProperty", label: "Environments", hint: "Config & API URLs", icon: KeyRound },
  { kind: "clientVariable", label: "Client Variables", hint: "localStorage", icon: HardDrive },
  { kind: "sessionVariable", label: "Session Variables", hint: "sessionStorage", icon: Globe },
];

function variableCountTag(v: VariableElement): string {
  if (v.dataType !== "structure" && v.dataType !== "list") {
    return v.dataType;
  }
  const trimmed = v.value.trim();
  if (!trimmed) return "—";
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (Array.isArray(parsed)) return `${parsed.length}r`;
    if (typeof parsed === "object" && parsed !== null) return `${Object.keys(parsed).length}k`;
  } catch {
    return "!";
  }
  return "";
}

/**
 * Supabase Studio-inspired left explorer for Frontend → Data, listing variable categories
 * with live counts, nested variable items for master-detail navigation, and connected backends.
 */
export function DataExplorerDrawer({
  project,
  activeKind,
  selectedVarId,
  selectedStructureId,
  search,
  onSearchChange,
  onSelectKind,
  onSelectVariable,
  onSelectStructure,
  onAddVariable,
  onAddStructure,
  onClose,
}: {
  project: Project;
  activeKind: VariableKind;
  selectedVarId?: string | null;
  selectedStructureId?: string | null;
  search: string;
  onSearchChange: (value: string) => void;
  onSelectKind: (kind: VariableKind) => void;
  onSelectVariable?: (kind: VariableKind, id: string) => void;
  onSelectStructure?: (id: string) => void;
  onAddVariable?: (kind: VariableKind) => void;
  onAddStructure?: () => void;
  onClose: () => void;
}) {
  const normalizedQuery = search.trim().toLowerCase();
  const dataStructures = project.elements
    .filter((e): e is StructureElement => e.kind === "structure" && e.layer === "data")
    .filter((s) => !normalizedQuery || s.name.toLowerCase().includes(normalizedQuery));

  return (
    <aside aria-label="Data Explorer" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
      <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-4">
        <span className="text-xs font-semibold text-foreground">Data Explorer</span>
        <button
          type="button"
          aria-label="Close data explorer"
          onClick={onClose}
          className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          <X className="size-3.5" />
        </button>
      </div>

      <div className="border-b border-border px-4 py-2.5">
        <div className="relative">
          <Search className="pointer-events-none absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" aria-hidden="true" />
          <Input
            aria-label="Filter variables"
            placeholder="Filter variables..."
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Escape") onSearchChange("");
            }}
            className="h-8 bg-secondary/60 pr-7 pl-8 text-xs"
          />
          {search.length > 0 && (
            <button
              type="button"
              aria-label="Clear filter"
              onClick={() => onSearchChange("")}
              className="absolute top-1.5 right-1.5 grid size-5 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <X className="size-3" />
            </button>
          )}
        </div>
      </div>

      <ScrollArea className="min-h-0 flex-1">
        <div className="border-b border-border/70 px-3 py-3">
          <div className="flex items-center justify-between px-2 pb-1.5">
            <p className="text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">
              Structures
            </p>
            {onAddStructure && (
              <button
                type="button"
                aria-label="Add Data Structure"
                title="Add Data Structure"
                onClick={onAddStructure}
                className="grid size-4 place-items-center rounded text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
              >
                <Plus className="size-3" />
              </button>
            )}
          </div>
          {dataStructures.length === 0 ? (
            <p className="px-2 py-1 text-[11px] text-muted-foreground">No data structures yet.</p>
          ) : (
            <ul className="grid gap-0.5">
              {dataStructures.map((st) => {
                const isSelected = selectedStructureId === st.id;
                return (
                  <li key={st.id}>
                    <button
                      type="button"
                      aria-current={isSelected ? "true" : undefined}
                      onClick={() => onSelectStructure?.(st.id)}
                      className={cn(
                        "flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors",
                        isSelected
                          ? "bg-ring/12 font-medium text-foreground ring-1 ring-ring/35"
                          : "text-muted-foreground hover:bg-accent/50 hover:text-foreground",
                      )}
                    >
                      <Braces
                        className={cn("size-3.5 shrink-0", isSelected ? "text-ring" : "text-muted-foreground")}
                        aria-hidden="true"
                      />
                      <span className="min-w-0 flex-1 truncate font-mono text-[11px]">{st.name}</span>
                      <span className="shrink-0 font-mono text-[10px] tabular-nums text-muted-foreground">
                        {st.attributes.length}f
                      </span>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </div>

        <div className="border-b border-border/70 px-3 py-3">
          <p className="px-2 pb-1.5 text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">
            Variables & State
          </p>
          <ul className="grid gap-1">
            {DATA_GROUPS.map((group) => {
              const Icon = group.icon;
              const items = project.elements
                .filter((e): e is VariableElement => e.kind === group.kind)
                .filter(
                  (e) =>
                    !normalizedQuery ||
                    e.name.toLowerCase().includes(normalizedQuery) ||
                    e.value.toLowerCase().includes(normalizedQuery),
                );
              const active = !selectedStructureId && activeKind === group.kind;
              const showNested = group.kind !== "siteProperty" && items.length > 0 && Boolean(onSelectVariable);
              return (
                <li key={group.kind} className="grid gap-0.5">
                  <div className="group/cat relative flex items-center">
                    <button
                      type="button"
                      aria-pressed={active}
                      onClick={() => onSelectKind(group.kind)}
                      className={cn(
                        "flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-left text-xs transition-colors",
                        active ? "bg-accent text-foreground" : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
                      )}
                    >
                      <Icon className={cn("size-3.5 shrink-0", active ? "text-ring" : "text-muted-foreground")} aria-hidden="true" />
                      <div className="min-w-0 flex-1">
                        <p className={cn("truncate", active && "font-medium")}>{group.label}</p>
                        <p className="truncate text-[10px] text-muted-foreground">{group.hint}</p>
                      </div>
                      <span className="rounded bg-secondary px-1.5 py-0.5 font-mono text-[10px] tabular-nums text-muted-foreground group-hover/cat:opacity-0">
                        {items.length}
                      </span>
                    </button>
                    {onAddVariable && (
                      <button
                        type="button"
                        aria-label={`Add ${group.label}`}
                        title={`Add ${group.label}`}
                        onClick={(e) => {
                          e.stopPropagation();
                          onAddVariable(group.kind);
                        }}
                        className="absolute right-2 grid size-5 place-items-center rounded text-muted-foreground opacity-0 transition-opacity hover:bg-background hover:text-foreground focus-visible:opacity-100 group-hover/cat:opacity-100"
                      >
                        <Plus className="size-3.5" />
                      </button>
                    )}
                  </div>
                  {showNested && (
                    <ul className="ml-3.5 grid gap-0.5 border-l border-border/70 pl-2 pt-0.5 pb-1">
                      {items.map((item) => {
                        const isSelected = active && selectedVarId === item.id;
                        const VarIcon = item.dataType === "list" ? Table2 : item.dataType === "structure" ? Database : KeyRound;
                        const tag = variableCountTag(item);
                        return (
                          <li key={item.id}>
                            <button
                              type="button"
                              aria-current={isSelected ? "true" : undefined}
                              onClick={() => onSelectVariable?.(group.kind, item.id)}
                              className={cn(
                                "flex w-full items-center gap-2 rounded-md px-2 py-1 text-left text-xs transition-colors",
                                isSelected
                                  ? "bg-ring/12 font-medium text-foreground ring-1 ring-ring/35"
                                  : "text-muted-foreground hover:bg-accent/50 hover:text-foreground",
                              )}
                            >
                              <VarIcon
                                className={cn("size-3 shrink-0", isSelected ? "text-ring" : "text-muted-foreground")}
                                aria-hidden="true"
                              />
                              <span className="min-w-0 flex-1 truncate font-mono text-[11px]">{item.name}</span>
                              {tag && (
                                <span className="shrink-0 font-mono text-[10px] tabular-nums text-muted-foreground">
                                  {tag}
                                </span>
                              )}
                            </button>
                          </li>
                        );
                      })}
                    </ul>
                  )}
                </li>
              );
            })}
          </ul>
        </div>
      </ScrollArea>
    </aside>
  );
}
