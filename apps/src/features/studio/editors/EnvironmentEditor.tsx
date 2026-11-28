import { Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { resetIfInvalid } from "@/domain/default-value";
import type { VariableElement } from "@/domain/model";
import { entityChoices } from "@/domain/sharing";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";
import { DataTypeSelect } from "./DataTypeSelect";
import { DefaultValueInput } from "./DefaultValueInput";

export function EnvironmentEditor({ project }: { project: Project }) {
  const addElement = useProjectsStore((state) => state.addElement);
  const renameElement = useProjectsStore((state) => state.renameElement);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const deleteElement = useProjectsStore((state) => state.deleteElement);
  const projects = useProjectsStore((state) => state.projects);
  const variables = project.elements.filter(
    (entry): entry is VariableElement => entry.kind === "siteProperty",
  );
  const update = (variable: VariableElement, patch: Partial<VariableElement>) =>
    updateElement<VariableElement>(project.id, variable.id, (current) => ({
      ...current,
      ...patch,
      ...(patch.dataType && patch.dataType !== "identifier" ? { refEntityId: undefined } : {}),
      ...(patch.dataType
        ? { value: resetIfInvalid(patch.dataType, patch.value ?? current.value, 0, "value") }
        : {}),
    }));

  return (
    <div className="h-full overflow-auto p-4">
      <div className="mb-4 flex items-center">
        <h1 className="text-base font-semibold">Environment</h1>
        <Button
          className="ml-auto"
          size="sm"
          onClick={() => {
            const variable = addElement(project.id, "siteProperty");
            if (variable) {
              requestAnimationFrame(() => {
                document.getElementById(`env-name-${variable.id}`)?.focus();
              });
            }
          }}
        >
          <Plus className="size-4" /> Add variable
        </Button>
      </div>
      {variables.length === 0 ? (
        <p className="text-sm text-muted-foreground">No environment variables yet.</p>
      ) : (
        <div className="grid gap-3">
          {variables.map((variable) => (
            <section
              key={variable.id}
              className="grid gap-3 rounded-md border p-3 md:grid-cols-[minmax(8rem,1fr)_14rem_minmax(10rem,1fr)_auto] md:items-end"
            >
              <div className="grid gap-1.5">
                <Label htmlFor={`env-name-${variable.id}`}>Name</Label>
                <Input
                  id={`env-name-${variable.id}`}
                  value={variable.name}
                  onChange={(event) => renameElement(project.id, variable.id, event.target.value)}
                />
              </div>
              <div className="grid gap-1.5">
                <Label>Data Type</Label>
                <DataTypeSelect
                  label={variable.name}
                  dataType={variable.dataType}
                  refEntityId={variable.refEntityId}
                  entities={entityChoices(project, projects)}
                  onChange={(patch) => update(variable, patch)}
                />
              </div>
              <div className="grid gap-1.5">
                <Label>Value</Label>
                <DefaultValueInput
                  dataType={variable.dataType}
                  value={variable.value}
                  label={`${variable.name} value`}
                  noun="value"
                  onChange={(value) => update(variable, { value })}
                />
              </div>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={`Delete ${variable.name}`}
                onClick={() => deleteElement(project.id, variable.id)}
              >
                <Trash2 className="size-4" />
              </Button>
            </section>
          ))}
        </div>
      )}
    </div>
  );
}
