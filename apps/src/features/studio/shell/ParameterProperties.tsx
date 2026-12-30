import { Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { patchParameter, removeParameter, retypeParameter } from "@/domain/flow";
import type { ParameterGroup, ParameterOwner } from "@/domain/model";
import type { Project } from "@/domain/project";
import { entityChoices } from "@/domain/sharing";
import { structuresFor } from "@/domain/service-imports";
import { isStructureAllowedIn, layerOf } from "@/domain/types";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { TypeSelect } from "../editors/TypeSelect";
import { ReadOnly, Row } from "./PropertyRow";

const KIND: Record<ParameterGroup, string> = { inputs: "Input Parameter", outputs: "Output Parameter", locals: "Local Variable" };

/** The name and type of the parameter or variable picked under an action in the tree. */
export function ParameterProperties({
  project,
  action,
  group,
  parameterId,
}: {
  project: Project;
  action: ParameterOwner;
  group: ParameterGroup;
  parameterId: string;
}) {
  const projects = useProjectsStore((state) => state.projects);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const select = useStudioStore((state) => state.select);
  const parameter = action[group].find((entry) => entry.id === parameterId);
  if (!parameter) return null;
  const layer = layerOf(action) ?? "logic";
  const update = (change: (current: ParameterOwner) => ParameterOwner) => updateElement<ParameterOwner>(project.id, action.id, change);

  return (
    <>
      <Row label="Name">
        <Input
          aria-label="Parameter name"
          className="h-7"
          value={parameter.name}
          onChange={(event) => update((current) => patchParameter(current, group, parameterId, { name: event.target.value }))}
        />
      </Row>
      <Row label="Kind">
        <ReadOnly>{KIND[group]}</ReadOnly>
      </Row>
      <Row label="Of">
        <ReadOnly>{action.name}</ReadOnly>
      </Row>
      <Row label="Data Type">
        <TypeSelect
          label={parameter.name}
          value={parameter}
          layer={layer}
          mode="structured"
          structures={structuresFor(project, projects).filter((entry) => isStructureAllowedIn(entry.layer, layer)).map(({ id, name }) => ({ id, name }))}
          entities={entityChoices(project, projects)}
          onChange={(type) => update((current) => retypeParameter(current, group, parameterId, type))}
        />
      </Row>
      <div className="px-3 py-2">
        <Button
          variant="outline"
          size="sm"
          onClick={() => {
            update((current) => removeParameter(current, group, parameterId));
            select(action.id);
          }}
        >
          <Trash2 className="size-4" /> Delete {KIND[group].toLowerCase()}
        </Button>
      </div>
    </>
  );
}
