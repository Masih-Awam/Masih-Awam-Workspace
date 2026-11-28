import { Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { ENTITY_ACTIONS, entityActions } from "@/domain/attributes";
import { scopeFor } from "@/domain/expression-catalog";
import {
  addAssignment,
  assignableTargets,
  callsReach,
  serverActionCalls,
  NODE_DEFS,
  patchNode,
  type FieldDef,
  type NodePatch,
} from "@/domain/flow";
import type { FlowNode, FlowElement } from "@/domain/model";
import { entitiesFor, entityChoices } from "@/domain/sharing";
import type { Project } from "@/domain/project";
import { SearchableSelect } from "@/components/searchable-select";
import { useProjectsStore } from "@/store/projects-store";
import { ExpressionField } from "../expression/ExpressionField";

interface Props {
  project: Project;
  action: FlowElement;
  node: FlowNode;
}

function PickOne({
  label,
  value,
  options,
  placeholder,
  onChange,
}: {
  label: string;
  value: string;
  options: readonly { id: string; name: string }[];
  placeholder: string;
  onChange: (id: string) => void;
}) {
  return (
    <SearchableSelect
      label={label}
      value={value || undefined}
      placeholder={placeholder}
      options={options.map((option) => ({ value: option.id, label: option.name }))}
      onChange={onChange}
    />
  );
}

/** The actions a Table Action node may use: those of the table it points at. */
function tableActions(project: Project, projects: readonly Project[], tableId: string | undefined): readonly string[] {
  const table = entitiesFor(project, projects).find((entity) => entity.id === tableId);
  return table ? entityActions(table) : ENTITY_ACTIONS;
}

export function NodeProperties({ project, action, node }: Props) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const patch = (change: NodePatch) =>
    updateElement<FlowElement>(project.id, action.id, (current) =>
      patchNode(current, node.id, change),
    );
  const scope = scopeFor(project, action);
  const ofKind = (kind: string) =>
    project.elements.filter((element) => element.kind === kind);

  const renderField = (field: FieldDef) => {
    const value = node.props[field.key] ?? "";
    const set = (next: string) => patch({ props: { [field.key]: next } });
    switch (field.kind) {
      case "expression":
        return <ExpressionField label={field.label} value={value} scope={scope} onChange={set} />;
      case "text":
        return (
          <Textarea
            aria-label={field.label}
            className="min-h-16 text-xs"
            value={value}
            onChange={(e) => set(e.target.value)}
          />
        );
      case "externalService":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={ofKind("externalService")}
            placeholder="Select service"
            // Another service has other operations, so the chosen one no longer applies.
            onChange={(id) => patch({ props: { serviceId: id, operationId: "" } })}
          />
        );
      case "externalOperation": {
        const service = project.elements.find((element) => element.id === node.props.serviceId);
        return (
          <PickOne
            label={field.label}
            value={value}
            options={service?.kind === "externalService" ? service.operations : []}
            placeholder={service ? "Select operation" : "Pick a service first"}
            onChange={set}
          />
        );
      }
      case "repositoryAction":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={ofKind("repositoryAction")}
            placeholder="Select repository action"
            onChange={set}
          />
        );
      case "serverAction":
        return (
          <PickOne
            label={field.label}
            value={value}
            // An action that already runs this one is left out: choosing it would make a loop.
            options={ofKind("serverAction").filter((a) => a.id !== action.id && !callsReach(serverActionCalls(project.elements), a.id, action.id))}
            placeholder="Select action"
            onChange={set}
          />
        );
      case "entity":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={entityChoices(project, projects)}
            placeholder="Select table"
            onChange={set}
          />
        );
      case "entityAction":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={tableActions(project, projects, node.props.entityId).map((name) => ({ id: name, name }))}
            placeholder="Select action"
            onChange={set}
          />
        );
      case "exception":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={ofKind("exception")}
            placeholder="Select exception"
            onChange={set}
          />
        );
      case "assignments":
        return (
          <div className="grid gap-2">
            {node.assignments.map((assignment) => (
              <div key={assignment.id} className="grid gap-1 rounded border p-2">
                <div className="flex gap-1">
                  <PickOne
                    label="Variable"
                    value={assignment.variableId}
                    options={assignableTargets(action, project.elements)}
                    placeholder="Variable"
                    onChange={(id) =>
                      patch({
                        assignments: node.assignments.map((a) =>
                          a.id === assignment.id ? { ...a, variableId: id } : a,
                        ),
                      })
                    }
                  />
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    className="size-8 shrink-0"
                    aria-label="Remove assignment"
                    onClick={() =>
                      patch({ assignments: node.assignments.filter((a) => a.id !== assignment.id) })
                    }
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </div>
                <ExpressionField
                  label="Value"
                  value={assignment.value}
                  scope={scope}
                  onChange={(next) =>
                    patch({
                      assignments: node.assignments.map((a) =>
                        a.id === assignment.id ? { ...a, value: next } : a,
                      ),
                    })
                  }
                />
              </div>
            ))}
            <Button
              variant="outline"
              size="sm"
              onClick={() => patch({ assignments: addAssignment(node) })}
            >
              <Plus className="size-4" /> Add assignment
            </Button>
          </div>
        );
    }
  };

  const def = NODE_DEFS[node.type];
  const fields = def.fields.filter((field) => {
    if (node.type !== "entityAction" || (field.key !== "filter" && field.key !== "values")) return true;
    const selected = node.props.action ?? "";
    if (field.key === "filter") return ["Get", "GetForUpdate", "Update", "Delete", "Restore", "DeletePermanently"].includes(selected);
    return ["Create", "CreateOrUpdate", "Update"].includes(selected);
  });
  return (
    <>
      <div className="grid grid-cols-[6rem_minmax(0,1fr)] items-center gap-2 border-b px-3 py-1.5 text-sm">
        <span className="text-muted-foreground">Name</span>
        <Input
          aria-label="Node name"
          className="h-7"
          value={node.name}
          onChange={(e) => patch({ name: e.target.value })}
        />
      </div>
      <div className="grid grid-cols-[6rem_minmax(0,1fr)] items-center gap-2 border-b px-3 py-1.5 text-sm">
        <span className="text-muted-foreground">Type</span>
        <span>{def.label}</span>
      </div>
      {fields.map((field) => (
        <div
          key={field.key}
          className="grid grid-cols-[6rem_minmax(0,1fr)] items-start gap-2 border-b px-3 py-1.5 text-sm"
        >
          <span className="pt-1 text-muted-foreground">{field.label}</span>
          {renderField(field)}
        </div>
      ))}
    </>
  );
}
