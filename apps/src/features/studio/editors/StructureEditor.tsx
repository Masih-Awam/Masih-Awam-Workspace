import { useState } from "react";
import { Braces, Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { StructureElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { entitiesFor, entityChoices } from "@/domain/sharing";
import { structureJson } from "@/domain/structure-json";
import { addField, blockedSources, blockedStructures, isStructureAllowedIn, patchField, removeField, retypeField, structuresIn } from "@/domain/types";
import { useProjectsStore } from "@/shared/state/projects-store";
import { EditableTitle } from "./EditableTitle";
import { StructureJsonDialog } from "./StructureJsonDialog";
import { TypeSelect } from "./TypeSelect";

const LAYER_LABELS = { data: "Data", logic: "Logic", repository: "Repository" } as const;

/**
 * A structure is a shape of data made of named fields, such as an Address with a Street and a City. Logic
 * and Repository each define their own, and a field can be a basic type, another structure of the same layer,
 * a list, or (in the Repository) a record of a table.
 */
export function StructureEditor({ project, element }: { project: Project; element: StructureElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const update = (change: (current: StructureElement) => StructureElement) => updateElement<StructureElement>(project.id, element.id, change);
  const [viewing, setViewing] = useState(false);
  const allStructures = structuresIn(project.elements);
  const environments = project.elements.filter((entry) => entry.kind === "siteProperty").map(({ id, name }) => ({ id, name }));
  const structures = allStructures.filter((s) => isStructureAllowedIn(s.layer, element.layer)).map(({ id, name }) => ({ id, name }));

  return (
    <div className="@container h-full overflow-y-auto p-4">
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-base" />
        <span className="text-xs text-muted-foreground">{LAYER_LABELS[element.layer]} Structure</span>
        <Button variant="outline" size="sm" onClick={() => setViewing(true)}>
          <Braces className="size-4" /> View JSON
        </Button>
        <Button variant="outline" size="sm" className="ml-auto" onClick={() => update(addField)}>
          <Plus className="size-4" /> Add field
        </Button>
      </div>
      {element.attributes.length === 0 ? (
        <p className="text-sm text-muted-foreground">No fields yet.</p>
      ) : (
        <ul className="grid gap-2">
          {element.attributes.map((field) => (
            <li key={field.id} className="grid gap-2 rounded-lg border border-border bg-card p-2.5 transition-colors hover:border-ring/40 @xl:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)_auto] @xl:items-center">
              <Input
                aria-label="Field name"
                className="h-8 w-full min-w-0"
                value={field.name}
                onChange={(event) => update((current) => patchField(current, field.id, { name: event.target.value }))}
              />
              <div className="min-w-0">
                <TypeSelect
                  label={field.name}
                  value={field}
                  layer={element.layer}
                  mode="field"
                  blocked={blockedSources(element.attributes, field.id, allStructures)}
                  blockedStructures={blockedStructures(element.attributes, field.id, allStructures)}
                  structures={structures.filter((structure) => structure.id !== element.id)}
                  entities={entityChoices(project, projects)}
                  environments={project.kind === "frontend" ? undefined : environments}
                  onChange={(type) => update((current) => retypeField(current, field.id, type))}
                />
              </div>
              <Button
                variant="ghost"
                size="icon-sm"
                className="justify-self-end"
                aria-label={`Remove ${field.name}`}
                onClick={() => update((current) => removeField(current, field.id))}
              >
                <Trash2 className="size-4" />
              </Button>
            </li>
          ))}
        </ul>
      )}
      {viewing && (
        <StructureJsonDialog
          name={element.name}
          json={structureJson(element, { structures: allStructures, entities: entitiesFor(project, projects), environments })}
          onClose={() => setViewing(false)}
        />
      )}
    </div>
  );
}
