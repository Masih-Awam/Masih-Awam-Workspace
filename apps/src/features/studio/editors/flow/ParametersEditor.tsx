import { Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { addParameter, patchParameter, removeParameter } from "@/domain/flow";
import type { ParameterGroup, ServerActionElement } from "@/domain/model";
import { entityChoices } from "@/domain/sharing";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";
import { DataTypeSelect } from "../DataTypeSelect";

const GROUPS: readonly { group: ParameterGroup; title: string }[] = [
  { group: "inputs", title: "Input Parameters" },
  { group: "outputs", title: "Output Parameters" },
  { group: "locals", title: "Local Variables" },
];

export function ParametersEditor({
  project,
  action,
}: {
  project: Project;
  action: ServerActionElement;
}) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const update = (change: (a: ServerActionElement) => ServerActionElement) =>
    updateElement<ServerActionElement>(project.id, action.id, change);
  const projects = useProjectsStore((state) => state.projects);
  const entities = entityChoices(project, projects);

  return (
    <div className="h-full overflow-y-auto p-4">
      {GROUPS.map(({ group, title }) => (
        <section key={group} className="mb-6" aria-label={title}>
          <div className="mb-2 flex items-center">
            <h3 className="text-sm font-semibold">{title}</h3>
            <Button
              variant="outline"
              size="sm"
              className="ml-auto"
              onClick={() => update((a) => addParameter(a, group))}
            >
              <Plus className="size-4" /> Add
            </Button>
          </div>
          {action[group].length === 0 ? (
            <p className="text-sm text-muted-foreground">None yet.</p>
          ) : (
            <ul className="grid gap-2">
              {action[group].map((parameter) => (
                <li key={parameter.id} className="flex items-center gap-2">
                  <Input
                    aria-label={`${title} name`}
                    className="h-8 max-w-48"
                    value={parameter.name}
                    onChange={(e) =>
                      update((a) => patchParameter(a, group, parameter.id, { name: e.target.value }))
                    }
                  />
                  <DataTypeSelect
                    label={parameter.name}
                    dataType={parameter.dataType}
                    refEntityId={parameter.refEntityId}
                    entities={entities}
                    onChange={(patch) => update((a) => patchParameter(a, group, parameter.id, patch))}
                  />
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`Delete ${parameter.name}`}
                    onClick={() => update((a) => removeParameter(a, group, parameter.id))}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </section>
      ))}
    </div>
  );
}
