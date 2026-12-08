import { Input } from "@/components/ui/input";
import { ELEMENT_LABELS, hasParameters, isFlowElement, isUiElement, type BlockStyle } from "@/domain/model";
import { findWidget } from "@/domain/widgets";
import { kindLabel, type Project } from "@/domain/project";
import { importersOfProject, importedTables } from "@/domain/sharing";
import { frameworkLabel, stackLabel } from "@/domain/stacks";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { useState } from "react";
import { ChevronDown } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import { connectionSummary, entitySchema, projectSchemas, supportsSchemas } from "@/domain/database";
import { DatabaseDialog } from "./DatabaseDialog";
import { NodeProperties } from "./NodeProperties";
import { ParameterProperties } from "./ParameterProperties";
import { UiProperties } from "./UiProperties";
import { WidgetProperties } from "./WidgetProperties";
import { ReadOnly, Row } from "./PropertyRow";
import { Checkbox } from "@/components/ui/checkbox";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { EntityElement, TableAccess } from "@/domain/model";
import { setTrackTimes } from "@/domain/audit";
import { setDeleteMode } from "@/domain/delete-mode";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { PANEL_TAB, PANEL_TABS_LIST } from "./panel-tabs";
import { StyleInspector } from "./StyleInspector";

export function PropertiesPanel({ project, onCollapse }: { project: Project; onCollapse?: () => void }) {
  const selectedId = useStudioStore((state) => state.selectedId);
  const renameElement = useProjectsStore((state) => state.renameElement);
  const renameProject = useProjectsStore((state) => state.renameProject);
  const setDatabase = useProjectsStore((state) => state.setDatabase);
  const setRedis = useProjectsStore((state) => state.setRedis);
  const setEntitySchema = useProjectsStore((state) => state.setEntitySchema);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const [editingDatabase, setEditingDatabase] = useState(false);
  const [tableSettingsError, setTableSettingsError] = useState<string | null>(null);
  const activeId = useStudioStore((state) => state.activeId);
  const selectedNodeId = useStudioStore((state) => state.selectedNodeId);
  const viewport = useStudioStore((state) => state.viewport);
  const element = project.elements.find((entry) => entry.id === selectedId) ?? null;
  const activeElement = project.elements.find((entry) => entry.id === activeId);
  const selectedParameter = useStudioStore((state) => state.selectedParameter);
  const parameterOwner = selectedParameter ? project.elements.find((entry) => entry.id === selectedParameter.elementId) : undefined;
  const node =
    isFlowElement(activeElement) && selectedNodeId
      ? activeElement.nodes.find((entry) => entry.id === selectedNodeId)
      : undefined;

  const widget = isUiElement(activeElement) && selectedNodeId ? findWidget(activeElement.widgets, selectedNodeId) : undefined;

  return (
    <section aria-label="Properties" className="flex h-full min-h-0 flex-col">
      <div className="flex items-center border-b py-1 pr-1 pl-3">
        <h2 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">Properties</h2>
        {onCollapse && (
          <Button variant="ghost" size="icon-xs" className="ml-auto" aria-label="Hide Properties" onClick={onCollapse}>
            <ChevronDown className="size-4" />
          </Button>
        )}
      </div>
      <ScrollArea className="min-h-0 flex-1">
        {selectedParameter && hasParameters(parameterOwner) ? (
          <ParameterProperties project={project} action={parameterOwner} group={selectedParameter.group} parameterId={selectedParameter.parameterId} />
        ) : isFlowElement(activeElement) && node ? (
          <NodeProperties project={project} action={activeElement} node={node} />
        ) : isUiElement(activeElement) && widget ? (
          <WidgetProperties project={project} owner={activeElement} widget={widget} />
        ) : element ? (
          <>
            {element.kind === "entityDiagram" ? (
              <Row label="Name"><ReadOnly>{element.name}</ReadOnly></Row>
            ) : (
              <Row label="Name">
                <Input
                  aria-label="Name"
                  className="h-7"
                  value={element.name}
                  onChange={(e) => renameElement(project.id, element.id, e.target.value)}
                />
              </Row>
            )}
            <Row label="Type">
              <ReadOnly>{ELEMENT_LABELS[element.kind]}</ReadOnly>
            </Row>
            {element.kind === "entity" && (
              <>
                <Row label="Is Static">
                  <ReadOnly>{element.isStatic ? "Yes" : "No"}</ReadOnly>
                </Row>
                {supportsSchemas(project) && (
                  <Row label="Schema">
                    <Select
                      value={entitySchema(element, project)}
                      onValueChange={(schema) => setEntitySchema(project.id, element.id, schema)}
                    >
                      <SelectTrigger aria-label="Table schema" size="sm" className="w-full">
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
              </>
            )}
            <Row label="Id">
              <ReadOnly mono>{element.id}</ReadOnly>
            </Row>
            {element.kind === "testSuite" && (
              <>
                <Row label="Layer">
                  <ReadOnly>{element.layer}</ReadOnly>
                </Row>
                <Row label="Methodology">
                  <ReadOnly>{element.methodology === "blackbox" ? "Black-box (E2E)" : "White-box"}</ReadOnly>
                </Row>
                <Row label="Cases">
                  <ReadOnly mono>{String(element.cases.length)}</ReadOnly>
                </Row>
              </>
            )}
            {isUiElement(element) && (
              <Tabs defaultValue="settings" className="gap-0 pb-2">
                <div className="p-2">
                  <TabsList className={`${PANEL_TABS_LIST} grid grid-cols-2`}>
                    <TabsTrigger value="settings" className={PANEL_TAB}>Settings</TabsTrigger>
                    <TabsTrigger value="styles" className={PANEL_TAB}>
                      {project.kind === "uiux" && element.kind === "screen" ? "HTML" : "Styles"}
                    </TabsTrigger>
                  </TabsList>
                </div>
                <TabsContent value="settings" className="mt-0"><UiProperties project={project} element={element} /></TabsContent>
                <TabsContent value="styles" className="mt-0">
                  {project.kind === "uiux" && element.kind === "screen" ? (
                    <div className="grid gap-2 px-3 py-1">
                      <div className="flex items-center justify-between text-[11px] text-muted-foreground">
                        <span className="font-mono">{(element.html ?? "").split("\n").length} lines</span>
                        {!(element.html ?? "").trim() && (
                          <Button
                            type="button"
                            variant="outline"
                            size="xs"
                            onClick={() =>
                              updateElement<typeof element>(project.id, element.id, (current) => ({
                                ...current,
                                html: `<!doctype html>\n<html lang="en">\n  <head>\n    <meta charset="UTF-8" />\n    <meta name="viewport" content="width=device-width, initial-scale=1.0" />\n    <title>${element.name}</title>\n    <style>\n      body { margin: 0; font-family: system-ui, sans-serif; padding: 32px; background: #F8F9FA; color: #1F1F1F; }\n    </style>\n  </head>\n  <body>\n    <h1>${element.name}</h1>\n  </body>\n</html>\n`,
                              }))
                            }
                          >
                            Insert Starter
                          </Button>
                        )}
                      </div>
                      <textarea
                        aria-label={`HTML source for ${element.name}`}
                        spellCheck={false}
                        value={element.html ?? ""}
                        onChange={(e) => {
                          const next = e.target.value;
                          updateElement<typeof element>(project.id, element.id, (current) => ({
                            ...current,
                            html: next,
                          }));
                        }}
                        onKeyDown={(e) => {
                          if (e.key !== "Tab") return;
                          e.preventDefault();
                          const target = e.currentTarget;
                          const start = target.selectionStart;
                          const end = target.selectionEnd;
                          const currentVal = element.html ?? "";
                          const next = `${currentVal.slice(0, start)}  ${currentVal.slice(end)}`;
                          updateElement<typeof element>(project.id, element.id, (current) => ({
                            ...current,
                            html: next,
                          }));
                          window.requestAnimationFrame(() => {
                            target.selectionStart = target.selectionEnd = start + 2;
                          });
                        }}
                        placeholder="Write or paste HTML5, <style>, fonts, animations, and <script>..."
                        className="min-h-[360px] w-full resize-y rounded-md border border-border bg-muted/40 p-2.5 font-mono text-[11.5px] leading-relaxed text-foreground focus:border-ring focus:outline-none"
                      />
                    </div>
                  ) : (
                    <StyleInspector
                      project={project}
                      style={element.style ?? {}}
                      viewport={viewport}
                      onChange={(style: BlockStyle) => updateElement<typeof element>(project.id, element.id, (current) => ({ ...current, style }))}
                    />
                  )}
                </TabsContent>
              </Tabs>
            )}
            {element.kind === "entity" && (
              <Row label="Access">
                <Select value={element.access ?? (element.isStatic ? "read-only" : "read-write")} onValueChange={(access: TableAccess) => updateElement<EntityElement>(project.id, element.id, (current) => ({ ...current, access }))}>
                  <SelectTrigger aria-label="Table access" size="sm" className="w-full"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="read-only">Read-only</SelectItem>
                    <SelectItem value="read-write">Read and write</SelectItem>
                  </SelectContent>
                </Select>
              </Row>
            )}
            {element.kind === "entity" && !element.isStatic && (
              <div className="grid gap-1 border-b px-3 py-2 text-sm">
                <label className="flex min-h-8 cursor-pointer items-center justify-between gap-3">
                  <span>Soft delete</span>
                  <Checkbox
                    aria-label="Soft delete"
                    checked={element.deleteMode === "soft"}
                    onCheckedChange={(checked) => {
                      const result = setDeleteMode(element, checked === true ? "soft" : "hard");
                      setTableSettingsError(result.error);
                      if (!result.error) updateElement(project.id, element.id, () => result.entity);
                    }}
                  />
                </label>
                <label className="flex min-h-8 cursor-pointer items-center justify-between gap-3">
                  <span>Track timestamps</span>
                  <Checkbox
                    aria-label="Track timestamps"
                    checked={element.trackTimes}
                    onCheckedChange={(checked) => {
                      const result = setTrackTimes(element, checked === true);
                      setTableSettingsError(result.error);
                      if (!result.error) updateElement(project.id, element.id, () => result.entity);
                    }}
                  />
                </label>
                {tableSettingsError && (
                  <p role="alert" className="pt-1 text-xs text-destructive">{tableSettingsError}</p>
                )}
              </div>
            )}
          </>
        ) : (
          <>
            <Row label="Name">
              <Input
                aria-label="Project name"
                className="h-7"
                value={project.name}
                onChange={(e) => renameProject(project.id, e.target.value)}
              />
            </Row>
            <Row label="Type">
              <ReadOnly>{kindLabel(project.kind)}</ReadOnly>
            </Row>
            {project.kind !== "database" && project.kind !== "design" && project.kind !== "uiux" && (
              <Row label="Stack">
                <ReadOnly>{stackLabel(project.stackId)}</ReadOnly>
              </Row>
            )}
            {frameworkLabel(project.stackId, project.frameworkId) && (
              <Row label="Framework">
                <ReadOnly>{frameworkLabel(project.stackId, project.frameworkId)}</ReadOnly>
              </Row>
            )}
            {project.kind !== "frontend" && project.kind !== "design" && project.kind !== "uiux" && (() => {
              const linkedDbNames = [...new Set(importedTables(project, projects).map((t) => t.source.name))];
              const dbText = project.database
                ? connectionSummary(project.database)
                : linkedDbNames.length > 0
                  ? `Shared: ${linkedDbNames.join(", ")}`
                  : "Not configured";
              return (
                <Row label="Database">
                  <div className="flex items-center gap-2">
                    <span className="min-w-0 flex-1 text-sm break-words" title={dbText}>
                      {dbText}
                    </span>
                    <Button variant="outline" size="xs" onClick={() => setEditingDatabase(true)}>
                      {project.database ? "Edit" : "Set up"}
                    </Button>
                  </div>
                </Row>
              );
            })()}
            {(project.kind === "backend" || project.kind === "fullstack") && (
              <Row label="Redis">
                <div className="flex items-center gap-2">
                  <span className="min-w-0 flex-1 text-sm">
                    {project.redis?.enabled
                      ? `Enabled (${project.redis.host || "redis"}:${project.redis.port ?? 6379})`
                      : "Disabled (optional)"}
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
          </>
        )}
      </ScrollArea>
      {editingDatabase && (
        <DatabaseDialog
          projectId={project.id}
          initial={project.database}
          onClose={() => setEditingDatabase(false)}
          onSave={(database) => {
            setDatabase(project.id, database);
            setEditingDatabase(false);
          }}
        />
      )}
    </section>
  );
}
