import { lazy, Suspense, useState } from "react";
import { Braces, Database, FlaskConical, FolderCog, PanelRightClose, Plus, SlidersHorizontal, Trash2, Variable, Zap } from "lucide-react";
import { DialogOverlaySkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { setTrackTimes } from "@/domain/audit";
import { connectionSummary, entitySchema, projectSchemas, supportsSchemas } from "@/domain/database";
import { setDeleteMode } from "@/domain/delete-mode";
import { addParameter, NODE_DEFS, removeParameter } from "@/domain/flow";
import {
  ELEMENT_LABELS,
  hasParameters,
  isFlowElement,
  type EntityElement,
  type FlowElement,
  type ModelElement,
  type ParameterGroup,
  type TableAccess,
} from "@/domain/model";
import { kindLabel, type Project } from "@/domain/project";
import { importedTables, importersOfProject } from "@/domain/sharing";
import { frameworkLabel, stackLabel } from "@/domain/stacks";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { NodeProperties } from "../shell/NodeProperties";

const DatabaseDialog = lazy(() =>
  import("@/shared/components/database/DatabaseDialog").then((module) => ({ default: module.DatabaseDialog })),
);
import { ParameterProperties } from "../shell/ParameterProperties";
import { ReadOnly, Row } from "../shell/PropertyRow";

type InspectorTab = "inspector" | "parameters" | "project";

const PARAM_GROUPS: readonly { id: ParameterGroup; label: string }[] = [
  { id: "inputs", label: "Inputs" },
  { id: "outputs", label: "Outputs" },
  { id: "locals", label: "Local Variables" },
];

function FlowParametersList({ project, action }: { project: Project; action: FlowElement }) {
  const updateElement = useProjectsStore((s) => s.updateElement);
  const selectParameter = useStudioStore((s) => s.selectParameter);

  const handleAdd = (group: ParameterGroup) => {
    let createdId = "";
    updateElement<FlowElement>(project.id, action.id, (current) => {
      const next = addParameter(current, group);
      createdId = next[group][next[group].length - 1]?.id ?? "";
      return next;
    });
    if (createdId) selectParameter(action.id, group, createdId);
  };

  return (
    <div className="divide-y divide-border">
      {PARAM_GROUPS.map(({ id: group, label }) => {
        const list = action[group];
        return (
          <div key={group} className="px-4 py-3">
            <div className="mb-1.5 flex items-center justify-between">
              <span className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">{label}</span>
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label={`Add ${label}`}
                onClick={() => handleAdd(group)}
                className="size-6 text-muted-foreground hover:text-foreground"
              >
                <Plus className="size-3.5" />
              </Button>
            </div>
            {list.length === 0 ? (
              <p className="text-[11px] text-muted-foreground/75">None yet.</p>
            ) : (
              <ul className="grid gap-1">
                {list.map((param) => (
                  <li key={param.id} className="flex items-center gap-1 rounded-md border border-border bg-secondary/45 px-2 py-1">
                    <button
                      type="button"
                      onClick={() => selectParameter(action.id, group, param.id)}
                      className="flex min-w-0 flex-1 items-center gap-1.5 text-left text-xs font-medium text-foreground hover:text-ring"
                    >
                      <Variable className="size-3 shrink-0 text-ring" aria-hidden="true" />
                      <span className="truncate">{param.name}</span>
                    </button>
                    <button
                      type="button"
                      aria-label={`Remove ${param.name}`}
                      onClick={() => updateElement<FlowElement>(project.id, action.id, (current) => removeParameter(current, group, param.id))}
                      className="grid size-5 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-destructive"
                    >
                      <Trash2 className="size-3" />
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        );
      })}
    </div>
  );
}

/**
 * Right-hand contextual inspector for Backend, Fullstack, and Database studios,
 * styled identically to Interface, Logic, and Data inspectors.
 */
export function WorkspaceInspector({
  project,
  activeElement,
  onCollapse,
}: {
  project: Project;
  activeElement: ModelElement | null;
  onCollapse?: () => void;
}) {
  const [tab, setTab] = useState<InspectorTab>("inspector");
  const [editingDatabase, setEditingDatabase] = useState(false);
  const [tableSettingsError, setTableSettingsError] = useState<string | null>(null);

  const selectedNodeId = useStudioStore((s) => s.selectedNodeId);
  const selectedParameter = useStudioStore((s) => s.selectedParameter);
  const projects = useProjectsStore((s) => s.projects);
  const renameElement = useProjectsStore((s) => s.renameElement);
  const renameProject = useProjectsStore((s) => s.renameProject);
  const setDatabase = useProjectsStore((s) => s.setDatabase);
  const setRedis = useProjectsStore((s) => s.setRedis);
  const setEntitySchema = useProjectsStore((s) => s.setEntitySchema);
  const updateElement = useProjectsStore((s) => s.updateElement);

  const flowElement = isFlowElement(activeElement) ? activeElement : null;
  const selectedNode = flowElement && selectedNodeId ? flowElement.nodes.find((n) => n.id === selectedNodeId) : undefined;
  const parameterOwner = selectedParameter ? project.elements.find((e) => e.id === selectedParameter.elementId) : undefined;

  const effectiveTab: InspectorTab = tab === "parameters" && !flowElement ? "inspector" : tab;

  const pillTitle =
    effectiveTab === "project" || !activeElement
      ? project.name
      : selectedParameter && parameterOwner
        ? (isFlowElement(parameterOwner)
            ? [...parameterOwner.inputs, ...parameterOwner.outputs, ...parameterOwner.locals].find((p) => p.id === selectedParameter.parameterId)?.name
            : undefined) ?? "Parameter"
        : selectedNode
          ? selectedNode.name
          : activeElement.name || ELEMENT_LABELS[activeElement.kind];

  const pillSubtitle =
    effectiveTab === "project" || !activeElement
      ? `${kindLabel(project.kind)} Project`
      : selectedParameter
        ? "Action Parameter"
        : selectedNode
          ? NODE_DEFS[selectedNode.type].label
          : ELEMENT_LABELS[activeElement.kind];

  const renderProjectSettings = () => {
    const linkedDbNames = [...new Set(importedTables(project, projects).map((t) => t.source.name))];
    const dbText = project.database
      ? connectionSummary(project.database)
      : linkedDbNames.length > 0
        ? `Shared: ${linkedDbNames.join(", ")}`
        : "Not configured";

    return (
      <div>
        <Row label="Name">
          <Input
            aria-label="Project name"
            className="h-8 bg-secondary/60 px-2.5 text-xs"
            value={project.name}
            onChange={(e) => renameProject(project.id, e.target.value)}
          />
        </Row>
        <Row label="Type">
          <ReadOnly>{kindLabel(project.kind)}</ReadOnly>
        </Row>
        {project.kind !== "database" && project.kind !== "design" && (
          <Row label="Stack">
            <ReadOnly>{stackLabel(project.stackId)}</ReadOnly>
          </Row>
        )}
        {frameworkLabel(project.stackId, project.frameworkId) && (
          <Row label="Framework">
            <ReadOnly>{frameworkLabel(project.stackId, project.frameworkId)}</ReadOnly>
          </Row>
        )}
        {project.kind !== "frontend" && project.kind !== "design" && (
          <Row label="Database">
            <div className="flex items-center gap-2">
              <span className="min-w-0 flex-1 truncate font-mono text-[11px] text-foreground" title={dbText}>
                {dbText}
              </span>
              <Button variant="outline" size="xs" onClick={() => setEditingDatabase(true)}>
                {project.database ? "Edit" : "Set up"}
              </Button>
            </div>
          </Row>
        )}
        {(project.kind === "backend" || project.kind === "fullstack") && (
          <Row label="Redis">
            <div className="flex items-center gap-2">
              <span className="min-w-0 flex-1 truncate text-xs text-muted-foreground">
                {project.redis?.enabled
                  ? `Enabled (${project.redis.host || "redis"}:${project.redis.port ?? 6379})`
                  : "Disabled"}
              </span>
              <Button
                variant="outline"
                size="xs"
                onClick={() =>
                  setRedis(
                    project.id,
                    project.redis?.enabled ? undefined : { enabled: true, host: "redis", port: 6379 },
                  )
                }
              >
                {project.redis?.enabled ? "Disable" : "Enable"}
              </Button>
            </div>
          </Row>
        )}
        {(project.kind === "database" || project.kind === "design") && (
          <Row label="Used by">
            <ReadOnly>
              {importersOfProject(projects, project.id)
                .map((user) => user.name)
                .join(", ") || "No project yet"}
            </ReadOnly>
          </Row>
        )}
      </div>
    );
  };

  return (
    <aside aria-label="Workspace Inspector" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
      <div className="flex h-11 shrink-0 items-center gap-1 border-b border-border px-3">
        <button
          type="button"
          onClick={() => setTab("inspector")}
          className={cn(
            "inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium transition-colors",
            effectiveTab === "inspector" ? "bg-accent text-foreground" : "text-muted-foreground hover:text-foreground",
          )}
        >
          <SlidersHorizontal className="size-3.5" />
          {selectedNode ? "Node" : "Inspector"}
        </button>
        {flowElement && (
          <button
            type="button"
            onClick={() => setTab("parameters")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium transition-colors",
              effectiveTab === "parameters" ? "bg-accent text-foreground" : "text-muted-foreground hover:text-foreground",
            )}
          >
            <Braces className="size-3.5" />
            Params
          </button>
        )}
        <button
          type="button"
          onClick={() => setTab("project")}
          className={cn(
            "inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium transition-colors",
            effectiveTab === "project" ? "bg-accent text-foreground" : "text-muted-foreground hover:text-foreground",
          )}
        >
          <FolderCog className="size-3.5" />
          Project
        </button>
        {onCollapse && (
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            aria-label="Hide Workspace Inspector"
            onClick={onCollapse}
            className="ml-auto text-muted-foreground hover:text-foreground"
          >
            <PanelRightClose className="size-3.5" />
          </Button>
        )}
      </div>

      {/* Selected Element Header */}
      <div className="grid gap-1 border-b border-border px-4 py-3">
        <div className="flex min-w-0 items-center gap-1.5">
          {selectedParameter || activeElement?.kind === "structure" ? (
            <Braces className="size-3.5 shrink-0 text-ring" aria-hidden="true" />
          ) : activeElement?.kind === "entity" ? (
            <Database className="size-3.5 shrink-0 text-ring" aria-hidden="true" />
          ) : activeElement?.kind === "testSuite" ? (
            <FlaskConical className="size-3.5 shrink-0 text-ring" aria-hidden="true" />
          ) : (
            <Zap className="size-3.5 shrink-0 text-ring" aria-hidden="true" />
          )}
          <span className="truncate text-xs font-semibold text-foreground">{pillTitle}</span>
        </div>
        <p className="truncate text-[11px] text-muted-foreground">{pillSubtitle}</p>
      </div>

      <ScrollArea className="min-h-0 flex-1 pb-16">
        {effectiveTab === "project" ? (
          renderProjectSettings()
        ) : effectiveTab === "parameters" && flowElement ? (
          <FlowParametersList project={project} action={flowElement} />
        ) : selectedParameter && hasParameters(parameterOwner) ? (
          <ParameterProperties
            project={project}
            action={parameterOwner}
            group={selectedParameter.group}
            parameterId={selectedParameter.parameterId}
          />
        ) : flowElement && selectedNode ? (
          <NodeProperties project={project} action={flowElement} node={selectedNode} />
        ) : activeElement ? (
          <div>
            {activeElement.kind === "entityDiagram" ? (
              <Row label="Name">
                <ReadOnly>{activeElement.name}</ReadOnly>
              </Row>
            ) : (
              <Row label="Name">
                <Input
                  aria-label="Name"
                  className="h-8 bg-secondary/60 px-2.5 text-xs"
                  value={activeElement.name}
                  onChange={(e) => renameElement(project.id, activeElement.id, e.target.value)}
                />
              </Row>
            )}
            <Row label="Type">
              <ReadOnly>{ELEMENT_LABELS[activeElement.kind]}</ReadOnly>
            </Row>
            {activeElement.kind === "entity" && (
              <>
                <Row label="Is Static">
                  <ReadOnly>{activeElement.isStatic ? "Yes" : "No"}</ReadOnly>
                </Row>
                {supportsSchemas(project) && (
                  <Row label="Schema">
                    <Select
                      value={entitySchema(activeElement, project)}
                      onValueChange={(schema) => setEntitySchema(project.id, activeElement.id, schema)}
                    >
                      <SelectTrigger aria-label="Table schema" size="sm" className="h-8 w-full bg-secondary/60 text-xs">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {projectSchemas(project).map((name) => (
                          <SelectItem key={name} value={name}>
                            {name}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </Row>
                )}
                <Row label="Access">
                  <Select
                    value={activeElement.access ?? (activeElement.isStatic ? "read-only" : "read-write")}
                    onValueChange={(access: TableAccess) =>
                      updateElement<EntityElement>(project.id, activeElement.id, (current) => ({ ...current, access }))
                    }
                  >
                    <SelectTrigger aria-label="Table access" size="sm" className="h-8 w-full bg-secondary/60 text-xs">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="read-only">Read-only</SelectItem>
                      <SelectItem value="read-write">Read and write</SelectItem>
                    </SelectContent>
                  </Select>
                </Row>
                {!activeElement.isStatic && (
                  <div className="grid gap-2 border-b border-border/70 px-4 py-3 text-xs">
                    <label className="flex min-h-7 cursor-pointer items-center justify-between gap-3">
                      <span className="text-muted-foreground">Soft delete</span>
                      <Checkbox
                        aria-label="Soft delete"
                        checked={activeElement.deleteMode === "soft"}
                        onCheckedChange={(checked) => {
                          const result = setDeleteMode(activeElement, checked === true ? "soft" : "hard");
                          setTableSettingsError(result.error);
                          if (!result.error) updateElement(project.id, activeElement.id, () => result.entity);
                        }}
                      />
                    </label>
                    <label className="flex min-h-7 cursor-pointer items-center justify-between gap-3">
                      <span className="text-muted-foreground">Track timestamps</span>
                      <Checkbox
                        aria-label="Track timestamps"
                        checked={activeElement.trackTimes}
                        onCheckedChange={(checked) => {
                          const result = setTrackTimes(activeElement, checked === true);
                          setTableSettingsError(result.error);
                          if (!result.error) updateElement(project.id, activeElement.id, () => result.entity);
                        }}
                      />
                    </label>
                    {tableSettingsError && (
                      <p role="alert" className="pt-1 text-xs text-destructive">
                        {tableSettingsError}
                      </p>
                    )}
                  </div>
                )}
              </>
            )}
            <Row label="Id">
              <ReadOnly mono>{activeElement.id}</ReadOnly>
            </Row>
            {activeElement.kind === "testSuite" && (
              <>
                <Row label="Layer">
                  <ReadOnly>{activeElement.layer}</ReadOnly>
                </Row>
                <Row label="Methodology">
                  <ReadOnly>{activeElement.methodology === "blackbox" ? "Black-box (E2E)" : "White-box"}</ReadOnly>
                </Row>
                <Row label="Cases">
                  <ReadOnly mono>{String(activeElement.cases.length)}</ReadOnly>
                </Row>
              </>
            )}
          </div>
        ) : (
          renderProjectSettings()
        )}
      </ScrollArea>

      {editingDatabase && (
        <Suspense fallback={<DialogOverlaySkeleton />}>
          <DatabaseDialog
            projectId={project.id}
            initial={project.database}
            onClose={() => setEditingDatabase(false)}
            onSave={(database) => {
              setDatabase(project.id, database);
              setEditingDatabase(false);
            }}
          />
        </Suspense>
      )}
    </aside>
  );
}
