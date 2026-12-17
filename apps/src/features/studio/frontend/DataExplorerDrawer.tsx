import { Globe, HardDrive, KeyRound, Search, Server, X } from "lucide-react";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import type { VariableKind } from "@/domain/model";
import type { Project } from "@/domain/project";
import { importedBackendProjects } from "@/domain/service-env";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";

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

/**
 * Supabase Studio-inspired left explorer for Frontend → Data, listing variable categories
 * with live counts and connected backend services.
 */
export function DataExplorerDrawer({
  project,
  activeKind,
  search,
  onSearchChange,
  onSelectKind,
  onClose,
}: {
  project: Project;
  activeKind: VariableKind;
  search: string;
  onSearchChange: (value: string) => void;
  onSelectKind: (kind: VariableKind) => void;
  onClose: () => void;
}) {
  const projects = useProjectsStore((s) => s.projects);
  const connectedBackends = importedBackendProjects(project, projects);
  const normalizedQuery = search.trim().toLowerCase();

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
          <p className="px-2 pb-1.5 text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">
            Variables & State
          </p>
          <ul className="grid gap-1">
            {DATA_GROUPS.map((group) => {
              const Icon = group.icon;
              const count = project.elements.filter(
                (e) =>
                  e.kind === group.kind &&
                  (!normalizedQuery || e.name.toLowerCase().includes(normalizedQuery)),
              ).length;
              const active = activeKind === group.kind;
              return (
                <li key={group.kind}>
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
                    <span className="rounded bg-secondary px-1.5 py-0.5 font-mono text-[10px] tabular-nums text-muted-foreground">
                      {count}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        </div>

        <div className="px-3 py-3">
          <p className="px-2 pb-1.5 text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">
            Connected Backends
          </p>
          {connectedBackends.length === 0 ? (
            <p className="px-2 py-2 text-[11px] text-muted-foreground">No linked backend services.</p>
          ) : (
            <ul className="grid gap-1">
              {connectedBackends.map((be) => (
                <li key={be.id} className="flex items-center gap-2 rounded-md border border-border/70 bg-secondary/40 px-2 py-1.5 text-xs">
                  <Server className="size-3.5 shrink-0 text-ring" aria-hidden="true" />
                  <span className="min-w-0 flex-1 truncate font-medium text-foreground">{be.name}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
      </ScrollArea>
    </aside>
  );
}
