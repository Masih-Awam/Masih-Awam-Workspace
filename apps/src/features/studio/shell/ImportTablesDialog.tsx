import { useMemo, useState } from "react";
import { Search } from "lucide-react";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import type { Project } from "@/domain/project";
import { diffImports, importableTables, importKey, usesOfTable, type SharedTable } from "@/domain/sharing";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";

/** Tables shown per page of the list, so a source with thousands of tables stays fast. */
const PAGE = 100;

/**
 * Pick the tables of Database projects this project uses. Nothing changes until Save, and Cancel
 * throws the choices away. Search narrows both the databases and their tables.
 */
export function ImportTablesDialog({ project, onClose }: { project: Project; onClose: () => void }) {
  const projects = useProjectsStore((state) => state.projects);
  const addImport = useProjectsStore((state) => state.addImport);
  const removeImport = useProjectsStore((state) => state.removeImport);

  const available = useMemo(() => importableTables(project, projects), [project, projects]);
  const sources = useMemo(() => {
    const bySource = new Map<string, { source: Project; tables: SharedTable[] }>();
    for (const table of available) {
      const group = bySource.get(table.source.id) ?? { source: table.source, tables: [] };
      group.tables.push(table);
      bySource.set(table.source.id, group);
    }
    return [...bySource.values()].sort((a, b) => a.source.name.localeCompare(b.source.name));
  }, [available]);

  const current = project.imports ?? [];
  const [draft, setDraft] = useState(() => new Set(current.map(importKey)));
  const [query, setQuery] = useState("");
  const [activeId, setActiveId] = useState<string | null>(null);
  const [limit, setLimit] = useState(PAGE);
  const [blockedBy, setBlockedBy] = useState<string[]>([]);

  const needle = query.trim().toLowerCase();
  // A database is listed when its name or any of its tables matches.
  const listed = sources
    .map((group) => {
      const nameMatches = group.source.name.toLowerCase().includes(needle);
      const tables = group.tables.filter(
        (table) => nameMatches || table.entity.name.toLowerCase().includes(needle),
      );
      return { ...group, tables };
    })
    .filter((group) => group.tables.length > 0);
  const active = listed.find((group) => group.source.id === activeId) ?? listed[0];
  const shown = active?.tables.slice(0, limit) ?? [];

  const changes = diffImports(current, draft, available.map((table) => table.ref));
  const dirty = changes.add.length + changes.remove.length > 0;

  const toggle = (key: string, on: boolean) => {
    setBlockedBy([]);
    setDraft((previous) => {
      const next = new Set(previous);
      if (on) next.add(key);
      else next.delete(key);
      return next;
    });
  };
  const setAll = (tables: readonly SharedTable[], on: boolean) => {
    setBlockedBy([]);
    setDraft((previous) => {
      const next = new Set(previous);
      for (const table of tables) {
        if (on) next.add(importKey(table.ref));
        else next.delete(importKey(table.ref));
      }
      return next;
    });
  };

  const save = () => {
    // A table that is still used here cannot be dropped, so refuse the whole save and say why.
    const uses = changes.remove.flatMap((ref) => usesOfTable(project, ref.entityId));
    if (uses.length > 0) {
      setBlockedBy(uses);
      return;
    }
    for (const ref of changes.remove) removeImport(project.id, ref);
    for (const ref of changes.add) addImport(project.id, ref);
    onClose();
  };

  const selectedIn = (tables: readonly SharedTable[]) =>
    tables.filter((table) => draft.has(importKey(table.ref))).length;

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <ScrollableDialogContent className="sm:max-w-2xl">
        <DialogHeader className="px-6 pt-6">
          <DialogTitle>Import tables</DialogTitle>
          <DialogDescription>
            Use tables of a Database project here. They stay in that project, so changes there show up here.
          </DialogDescription>
        </DialogHeader>
        <DialogBody>
          <div className="relative">
            <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              aria-label="Search databases and tables"
              placeholder="Search databases and tables"
              className="pl-8"
              value={query}
              onChange={(event) => {
                setQuery(event.target.value);
                setLimit(PAGE);
              }}
            />
          </div>
          {sources.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              There is no Database project with tables yet. Create a Database project and add tables to it.
            </p>
          ) : listed.length === 0 ? (
            <p className="text-sm text-muted-foreground">Nothing matches your search.</p>
          ) : (
            <div className="grid h-[26rem] grid-rows-[8rem_minmax(0,1fr)] gap-3 sm:h-72 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.6fr)] sm:grid-rows-1">
              <ul aria-label="Databases" className="min-h-0 overflow-y-auto rounded-md border p-1">
                {listed.map((group) => (
                  <li key={group.source.id}>
                    <button
                      type="button"
                      aria-current={active?.source.id === group.source.id}
                      onClick={() => {
                        setActiveId(group.source.id);
                        setLimit(PAGE);
                      }}
                      className={cn(
                        "flex w-full items-center justify-between gap-2 rounded px-2 py-1.5 text-left text-sm hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none",
                        active?.source.id === group.source.id && "bg-accent",
                      )}
                    >
                      <span className="min-w-0 break-words">{group.source.name}</span>
                      <span className="shrink-0 text-xs text-muted-foreground">
                        {selectedIn(group.tables)}/{group.tables.length}
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
              <div className="flex min-h-0 flex-col rounded-md border">
                <div className="flex items-center justify-between border-b px-2 py-1">
                  <span className="min-w-0 text-xs break-words text-muted-foreground">
                    {active?.tables.length} table{active?.tables.length === 1 ? "" : "s"}
                  </span>
                  <span className="flex gap-1">
                    <Button variant="ghost" size="xs" onClick={() => active && setAll(active.tables, true)}>
                      Select all
                    </Button>
                    <Button variant="ghost" size="xs" onClick={() => active && setAll(active.tables, false)}>
                      Clear
                    </Button>
                  </span>
                </div>
                <ul aria-label="Tables" className="min-h-0 flex-1 overflow-y-auto p-1">
                  {shown.map(({ ref, entity, source }) => (
                    <li key={entity.id}>
                      <label className="flex cursor-pointer items-center gap-2 rounded px-2 py-1 text-sm hover:bg-accent">
                        <Checkbox
                          aria-label={`${entity.name} from ${source.name}`}
                          checked={draft.has(importKey(ref))}
                          onCheckedChange={(checked) => toggle(importKey(ref), checked === true)}
                        />
                        <span className="min-w-0 break-words">{entity.name}</span>
                        {entity.isStatic && <span className="text-xs text-muted-foreground">Static</span>}
                      </label>
                    </li>
                  ))}
                  {active && active.tables.length > shown.length && (
                    <li className="p-1">
                      <Button variant="outline" size="sm" className="w-full" onClick={() => setLimit(limit + PAGE)}>
                        Show more ({active.tables.length - shown.length} left)
                      </Button>
                    </li>
                  )}
                </ul>
              </div>
            </div>
          )}
          {blockedBy.length > 0 && (
            <div role="alert" className="text-sm text-destructive">
              <p>These tables are still used here. Remove their uses first:</p>
              <ul className="list-disc pl-5">
                {blockedBy.map((use) => (
                  <li key={use}>{use}</li>
                ))}
              </ul>
            </div>
          )}
        </DialogBody>
        <DialogFooter className="items-center border-t px-6 py-4 sm:justify-between">
          <span className="text-xs text-muted-foreground">
            {draft.size} selected
            {dirty && ` · ${changes.add.length} to add, ${changes.remove.length} to remove`}
          </span>
          <span className="flex gap-2">
            <Button variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button onClick={save} disabled={!dirty}>
              Save
            </Button>
          </span>
        </DialogFooter>
      </ScrollableDialogContent>
    </Dialog>
  );
}
