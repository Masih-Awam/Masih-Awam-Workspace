import { Label } from "@/components/ui/label";
import { resetIfInvalid } from "@/domain/default-value";
import { ELEMENT_LABELS, type VariableElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { entityChoices } from "@/domain/sharing";
import { useProjectsStore } from "@/store/projects-store";
import { DataTypeSelect } from "./DataTypeSelect";
import { DefaultValueInput } from "./DefaultValueInput";
import { EditableTitle } from "./EditableTitle";

export function VariableEditor({ project, element }: { project: Project; element: VariableElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const update = (patch: Partial<VariableElement>) =>
    updateElement<VariableElement>(project.id, element.id, (current) => ({
      ...current,
      ...patch,
      ...(patch.dataType && patch.dataType !== "identifier" ? { refEntityId: undefined } : {}),
      // A value typed for the old data type is dropped if it no longer fits.
      ...(patch.dataType
        ? { value: resetIfInvalid(patch.dataType, patch.value ?? current.value, 0, "value") }
        : {}),
    }));

  return (
    <div className="h-full max-w-lg overflow-y-auto p-4">
      <div className="mb-4 flex items-center gap-2">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-base" />
        <span className="text-xs text-muted-foreground">{ELEMENT_LABELS[element.kind]}</span>
      </div>
      <div className="grid gap-4">
        <div className="grid gap-2">
          <Label>Data Type</Label>
          <DataTypeSelect
            label={element.name}
            dataType={element.dataType}
            refEntityId={element.refEntityId}
            entities={entityChoices(project, projects)}
            onChange={update}
          />
        </div>
        <div className="grid gap-2">
          <Label>Value</Label>
          <DefaultValueInput
            dataType={element.dataType}
            value={element.value}
            label="Value"
            noun="value"
            onChange={(value) => update({ value })}
          />
        </div>
      </div>
    </div>
  );
}
