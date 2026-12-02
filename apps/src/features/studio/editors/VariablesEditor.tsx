import { useEffect } from "react";
import { Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { resetIfInvalid } from "@/domain/default-value";
import { VARIABLE_TITLES, type VariableElement, type VariableKind } from "@/domain/model";
import { entityChoices } from "@/domain/sharing";
import { structuresFor } from "@/domain/service-imports";
import { retype } from "@/domain/types";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { DataTypeSelect } from "./DataTypeSelect";
import { TypeSelect } from "./TypeSelect";
import { DefaultValueInput } from "./DefaultValueInput";

/**
 * The list of one kind of variable: Environments, Server Variables, or Client Variables. They share this
 * editor, so they look and behave the same. A variable is defined once here and used by id, so changing its
 * name or value changes it everywhere it is used.
 */
export function VariablesEditor({ project, kind }: { project: Project; kind: VariableKind }) {
  const addElement = useProjectsStore((state) => state.addElement);
  const renameElement = useProjectsStore((state) => state.renameElement);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const deleteElement = useProjectsStore((state) => state.deleteElement);
  const projects = useProjectsStore((state) => state.projects);
  const focusedId = useStudioStore((state) => state.focusedVariableId);
  const focusVariable = useStudioStore((state) => state.focusVariable);
  const title = VARIABLE_TITLES[kind];
  // Server and Client Variables are structures. Only an Environment holds a basic value.
  const structured = kind !== "siteProperty";
  const structures = structuresFor(project, projects).filter((entry) => entry.layer === "logic").map(({ id, name }) => ({ id, name }));
  const variables = project.elements.filter((entry): entry is VariableElement => entry.kind === kind);
  const update = (variable: VariableElement, patch: Partial<VariableElement>) =>
    updateElement<VariableElement>(project.id, variable.id, (current) => ({
      ...current,
      ...patch,
      ...(patch.dataType && patch.dataType !== "identifier" ? { refEntityId: undefined } : {}),
      ...(patch.dataType
        ? { value: resetIfInvalid(patch.dataType, patch.value ?? current.value, 0, "value") }
        : {}),
    }));

  // A node that leads here names the variable it uses: bring it into view, then let the highlight fade.
  useEffect(() => {
    if (!focusedId) return;
    document.getElementById(`variable-${focusedId}`)?.scrollIntoView({ block: "center", behavior: "smooth" });
    const timer = setTimeout(() => focusVariable(null), 2000);
    return () => clearTimeout(timer);
  }, [focusedId, focusVariable]);

  return (
    <div className="@container h-full overflow-auto p-4">
      <div className="mb-4 flex items-center">
        <h1 className="text-base font-semibold">{title}</h1>
        <Button
          className="ml-auto"
          size="sm"
          onClick={() => {
            const variable = addElement(project.id, kind);
            if (variable) {
              requestAnimationFrame(() => {
                document.getElementById(`variable-name-${variable.id}`)?.focus();
              });
            }
          }}
        >
          <Plus className="size-4" /> Add variable
        </Button>
      </div>
      {variables.length === 0 ? (
        <p className="text-sm text-muted-foreground">No {title.toLowerCase()} yet.</p>
      ) : (
        <div className="grid gap-3">
          {variables.map((variable) => (
            <section
              key={variable.id}
              id={`variable-${variable.id}`}
              className={cn(
                structured
                  ? "@2xl:grid-cols-[minmax(0,1fr)_minmax(0,1.5fr)_auto] @2xl:items-end"
                  : "@3xl:grid-cols-[minmax(0,1fr)_minmax(0,11rem)_minmax(0,1.2fr)_auto] @3xl:items-end",
                "grid gap-3 rounded-md border p-3 transition-shadow",
                focusedId === variable.id && "ring-2 ring-primary",
              )}
            >
              <div className="grid min-w-0 gap-1.5">
                <Label htmlFor={`variable-name-${variable.id}`}>Name</Label>
                <Input
                  id={`variable-name-${variable.id}`}
                  className="h-8 w-full"
                  value={variable.name}
                  onChange={(event) => renameElement(project.id, variable.id, event.target.value)}
                />
              </div>
              <div className="grid min-w-0 gap-1.5">
                <Label>Data Type</Label>
                {structured ? (
                  <TypeSelect
                    label={variable.name}
                    value={variable}
                    layer="logic"
                    mode="structured"
                    structures={structures}
                    entities={[]}
                    onChange={(type) => updateElement<VariableElement>(project.id, variable.id, (current) => retype(current, type))}
                  />
                ) : (
                  <DataTypeSelect
                    label={variable.name}
                    dataType={variable.dataType}
                    refEntityId={variable.refEntityId}
                    entities={entityChoices(project, projects)}
                    onChange={(patch) => update(variable, patch)}
                  />
                )}
              </div>
              {!structured && (
                <div className="grid min-w-0 gap-1.5">
                  <Label>Value</Label>
                  <DefaultValueInput
                    dataType={variable.dataType}
                    value={variable.value}
                    label={`${variable.name} value`}
                    noun="value"
                    onChange={(value) => update(variable, { value })}
                  />
                </div>
              )}
              <Button
                variant="ghost"
                size="icon-sm"
                className="justify-self-end"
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
