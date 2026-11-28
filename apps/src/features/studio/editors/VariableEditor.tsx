import { Label } from "@/components/ui/label";
import { resetIfInvalid } from "@/domain/default-value";
import { entitiesOf, ELEMENT_LABELS, type VariableElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";
import { DataTypeSelect } from "./DataTypeSelect";
import { DefaultValueInput } from "./DefaultValueInput";
import { EditableTitle } from "./EditableTitle";

export function VariableEditor({ project, element }: { project: Project; element: VariableElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const update = (patch: Partial<VariableElement>) =>
    updateElement<VariableElement>(project.id, element.id, (current) => ({
      ...current,
      ...patch,
      ...(patch.dataType && patch.dataType !== "identifier" ? { refEntityId: undefined } : {}),
      // A default typed for the old data type is dropped if it no longer fits.
      ...(patch.dataType
        ? { defaultValue: resetIfInvalid(patch.dataType, patch.defaultValue ?? current.defaultValue) }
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
            entities={entitiesOf(project.elements)}
            onChange={update}
          />
        </div>
        <div className="grid gap-2">
          <Label>Default Value</Label>
          <DefaultValueInput
            dataType={element.dataType}
            value={element.defaultValue}
            label="Default value"
            onChange={(defaultValue) => update({ defaultValue })}
          />
        </div>
      </div>
    </div>
  );
}
