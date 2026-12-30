import { useMemo } from "react";
import type { Project } from "@/domain/project";
import { importableTables, importKey, usesOfTable } from "@/domain/sharing";
import { useProjectsStore } from "@/shared/state/projects-store";
import { ImportPicker, type PickerGroup } from "./ImportPicker";

/** Pick the tables of Database projects this project uses. They stay in that project, so changes there show up here. */
export function ImportTablesDialog({ project, onClose }: { project: Project; onClose: () => void }) {
  const projects = useProjectsStore((state) => state.projects);
  const addImport = useProjectsStore((state) => state.addImport);
  const removeImport = useProjectsStore((state) => state.removeImport);
  const available = useMemo(() => importableTables(project, projects), [project, projects]);
  const groups = useMemo(() => {
    const bySource = new Map<string, PickerGroup>();
    for (const { ref, entity, source } of available) {
      const group = bySource.get(source.id) ?? { id: source.id, name: source.name, items: [] };
      group.items.push({ key: importKey(ref), name: entity.name, note: entity.isStatic ? "Static" : undefined });
      bySource.set(source.id, group);
    }
    return [...bySource.values()].sort((a, b) => a.name.localeCompare(b.name));
  }, [available]);

  return (
    <ImportPicker
      title="Import tables"
      description="Use tables of a Database project here. They stay in that project, so changes there show up here."
      groupsLabel="Databases"
      itemsLabel="Tables"
      emptyMessage="There is no Database project with tables yet. Create a Database project and add tables to it."
      blockedMessage="These tables are still used here. Remove their uses first:"
      groups={groups}
      current={(project.imports ?? []).map(importKey)}
      onSave={({ add, remove }) => {
        const byKey = new Map([...available.map((table) => table.ref), ...(project.imports ?? [])].map((ref) => [importKey(ref), ref]));
        const dropped = remove.flatMap((key) => (byKey.get(key) ? [byKey.get(key)!] : []));
        // A table that is still used here cannot be dropped, so refuse the whole save and say why.
        const uses = dropped.flatMap((ref) => usesOfTable(project, ref.entityId));
        if (uses.length > 0) return uses;
        for (const ref of dropped) removeImport(project.id, ref);
        for (const key of add) if (byKey.get(key)) addImport(project.id, byKey.get(key)!);
        return [];
      }}
      onClose={onClose}
    />
  );
}
