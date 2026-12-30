import { useCallback, useEffect, useMemo, useState } from "react";
import { Braces, ChevronRight, Info, Lock, Plus, RefreshCw, Table2, Trash2 } from "lucide-react";
import { listRuntimeStatusesApi, type RuntimeStatus } from "@/adapters/runtime-api";
import { useVisibilityPoll } from "@/lib/use-visibility-poll";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";
import { resetIfInvalid } from "@/domain/default-value";
import { ENV_VISIBILITY_OPTIONS, resolveEnvVisibility, type EnvVisibility } from "@/domain/env-visibility";
import { deriveInfraEnvGroups } from "@/domain/infra-env";
import { VARIABLE_TITLES, type VariableElement, type VariableKind } from "@/domain/model";
import { backendUrlEnvName, importedBackendProjects, runtimeProxyUrl, syncBackendServiceEnvs } from "@/domain/service-env";
import { entityChoices } from "@/domain/sharing";
import { structuresFor } from "@/domain/service-imports";
import { isStructureAllowedIn, retype } from "@/domain/types";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { DataTypeSelect } from "./DataTypeSelect";
import { DefaultValueInput } from "./DefaultValueInput";
import { StructuredVariableValue } from "./StructuredVariableValue";
import { TypeSelect } from "./TypeSelect";

/**
 * The list of one kind of variable: Environments, Server Variables, or Client Variables. They share this
 * editor, so they look and behave the same. A variable is defined once here and used by id, so changing its
 * name or value changes it everywhere it is used.
 */
export function VariablesEditor({
  project,
  kind,
  searchQuery = "",
  selectedId,
  onSelect,
  hideHeader = false,
  masterDetail = false,
}: {
  project: Project;
  kind: VariableKind;
  searchQuery?: string;
  selectedId?: string | null;
  onSelect?: (id: string) => void;
  hideHeader?: boolean;
  masterDetail?: boolean;
}) {
  const addElement = useProjectsStore((state) => state.addElement);
  const renameElement = useProjectsStore((state) => state.renameElement);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const deleteElement = useProjectsStore((state) => state.deleteElement);
  const replaceProject = useProjectsStore((state) => state.replaceProject);
  const saveProject = useProjectsStore((state) => state.saveProject);
  const projects = useProjectsStore((state) => state.projects);
  const focusedId = useStudioStore((state) => state.focusedVariableId);
  const focusVariable = useStudioStore((state) => state.focusVariable);
  const title = VARIABLE_TITLES[kind];
  // Server, Client, and Session Variables are structures. Only an Environment holds a basic value.
  const structured = kind !== "siteProperty";
  const storageHint = kind === "clientVariable" ? "Persisted in localStorage" : kind === "sessionVariable" ? "Persisted in sessionStorage" : undefined;
  const infraEnvGroups = kind === "siteProperty" ? deriveInfraEnvGroups(project, projects) : [];
  const connectedBackends = useMemo(
    () => (kind === "siteProperty" && project.kind === "frontend" ? importedBackendProjects(project, projects) : []),
    [kind, project, projects],
  );
  const [runtimeStatuses, setRuntimeStatuses] = useState<RuntimeStatus[]>([]);
  const [syncingEnvs, setSyncingEnvs] = useState(false);

  const syncServiceEnvs = useCallback(async () => {
    if (connectedBackends.length === 0) return;
    setSyncingEnvs(true);
    try {
      const statuses = await listRuntimeStatusesApi();
      setRuntimeStatuses(statuses);
      const synced = syncBackendServiceEnvs(project, projects, statuses);
      if (synced !== project) {
        replaceProject(synced);
        void saveProject(project.id);
      }
    } finally {
      setSyncingEnvs(false);
    }
  }, [connectedBackends.length, project, projects, replaceProject, saveProject]);

  const refreshRuntimes = useCallback(async (signal?: AbortSignal) => {
    const statuses = await listRuntimeStatusesApi(signal);
    if (!signal?.aborted) setRuntimeStatuses(statuses);
  }, []);

  useEffect(() => {
    if (connectedBackends.length === 0) return;
    const ac = new AbortController();
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void refreshRuntimes(ac.signal);
    });
    return () => {
      cancelled = true;
      ac.abort();
    };
  }, [connectedBackends.length, refreshRuntimes]);

  useVisibilityPoll(refreshRuntimes, 5000, connectedBackends.length > 0);
  const [openGroups, setOpenGroups] = useState<Record<string, boolean>>({});
  const dataStructures = useMemo(
    () => structuresFor(project, projects).filter((entry) => isStructureAllowedIn(entry.layer, "data")),
    [project, projects],
  );
  const structures = useMemo(
    () => dataStructures.map(({ id, name }) => ({ id, name })),
    [dataStructures],
  );
  const structureById = useMemo(
    () => new Map(dataStructures.map((entry) => [entry.id, entry])),
    [dataStructures],
  );
  const allVariables = project.elements.filter((entry): entry is VariableElement => entry.kind === kind);
  const q = searchQuery.trim().toLowerCase();
  const variables = q
    ? allVariables.filter((v) => {
        const structId = v.dataType === "list" ? v.item?.refStructureId : v.refStructureId;
        const structName = structId ? structureById.get(structId)?.name.toLowerCase() ?? "" : "";
        return (
          v.name.toLowerCase().includes(q) ||
          v.value.toLowerCase().includes(q) ||
          structName.includes(q)
        );
      })
    : allVariables;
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

  const [localSelectedId, setLocalSelectedId] = useState<string | null>(null);
  const activeVarId = selectedId ?? localSelectedId;
  const activeVariable = useMemo(
    () => variables.find((v) => v.id === activeVarId) ?? variables[0] ?? null,
    [activeVarId, variables],
  );

  if (structured) {
    const resolvedStructure = activeVariable
      ? structureById.get((activeVariable.dataType === "list" ? activeVariable.item?.refStructureId : activeVariable.refStructureId) ?? "")
      : undefined;

    return (
      <div className="flex h-full min-h-0 flex-col bg-background">
        {!masterDetail && (
          <div className="flex flex-wrap items-center gap-1.5 border-b border-border bg-card/50 px-4 py-2">
            {!hideHeader && (
              <div className="mr-2 flex items-center gap-2">
                <h1 className="text-sm font-semibold">{title}</h1>
                {storageHint && (
                  <Badge variant="outline" className="font-mono text-[10px] font-normal text-muted-foreground">
                    {storageHint}
                  </Badge>
                )}
              </div>
            )}
            <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1">
              {variables.map((v) => {
                const isSelected = activeVariable?.id === v.id;
                const Icon = v.dataType === "list" ? Table2 : Braces;
                return (
                  <button
                    key={v.id}
                    type="button"
                    onClick={() => {
                      setLocalSelectedId(v.id);
                      onSelect?.(v.id);
                    }}
                    className={cn(
                      "inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 font-mono text-xs transition-colors",
                      isSelected
                        ? "border-ring/50 bg-ring/12 font-medium text-foreground"
                        : "border-transparent text-muted-foreground hover:bg-accent/60 hover:text-foreground",
                    )}
                  >
                    <Icon className={cn("size-3", isSelected ? "text-ring" : "text-muted-foreground")} />
                    <span>{v.name}</span>
                  </button>
                );
              })}
            </div>
            <Button
              size="xs"
              variant="outline"
              className="h-7 px-2.5 text-xs"
              onClick={() => {
                const created = addElement(project.id, kind);
                if (created) {
                  setLocalSelectedId(created.id);
                  onSelect?.(created.id);
                }
              }}
            >
              <Plus className="size-3.5" /> Add
            </Button>
          </div>
        )}

        {activeVariable ? (
          (() => {
            const isStructuredVar = activeVariable.dataType === "structure" || activeVariable.dataType === "list";
            const expectsStructure =
              activeVariable.dataType === "structure" ||
              (activeVariable.dataType === "list" && activeVariable.item?.dataType === "structure");
            const missingStructure = expectsStructure && !resolvedStructure;
            return (
              <div className="flex min-h-0 flex-1 flex-col">
                {/* Unified Variable Header: Name + Data Type (picks from Data Structures) + Delete */}
                <div className="flex flex-wrap items-center gap-3 border-b border-border bg-card/50 px-4 py-2.5">
                  <div className="flex min-w-0 items-center gap-2">
                    <Label htmlFor={`variable-name-${activeVariable.id}`} className="shrink-0 text-xs text-muted-foreground">
                      Name
                    </Label>
                    <Input
                      id={`variable-name-${activeVariable.id}`}
                      className="h-8 w-44 font-mono text-xs font-semibold sm:w-52"
                      value={activeVariable.name}
                      onChange={(event) => renameElement(project.id, activeVariable.id, event.target.value)}
                    />
                  </div>
                  <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
                    <Label className="shrink-0 text-xs text-muted-foreground">Type</Label>
                    <div className="min-w-[14rem] max-w-xl flex-1">
                      <TypeSelect
                        label={activeVariable.name}
                        value={activeVariable}
                        layer="data"
                        mode="field"
                        structures={structures}
                        entities={entityChoices(project, projects)}
                        onChange={(type) =>
                          updateElement<VariableElement>(project.id, activeVariable.id, (current) => {
                            const next = retype(current, type);
                            return { ...next, value: resetIfInvalid(next.dataType, next.value, 0, "value") };
                          })
                        }
                      />
                    </div>
                  </div>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    className="ml-auto shrink-0 text-muted-foreground hover:text-destructive"
                    aria-label={`Delete ${activeVariable.name}`}
                    title={`Delete ${activeVariable.name}`}
                    onClick={() => deleteElement(project.id, activeVariable.id)}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </div>

                {/* Variable Value / Data Workspace */}
                <div className="min-h-0 flex-1">
                  {isStructuredVar ? (
                    missingStructure ? (
                      <div className="flex h-full items-center justify-center p-8 text-center">
                        <p className="max-w-sm text-xs text-muted-foreground">
                          Select a Data Structure above (defined under Structures) to inspect and edit data.
                        </p>
                      </div>
                    ) : (
                      <StructuredVariableValue
                        key={activeVariable.id}
                        fullCanvas
                        projectId={project.id}
                        variable={activeVariable}
                        structure={resolvedStructure}
                        onChange={(value) =>
                          updateElement<VariableElement>(project.id, activeVariable.id, (current) => ({ ...current, value }))
                        }
                      />
                    )
                  ) : (
                    <div className="max-w-md p-4">
                      <div className="grid gap-1.5">
                        <Label>Value</Label>
                        <DefaultValueInput
                          dataType={activeVariable.dataType}
                          value={activeVariable.value}
                          label={`${activeVariable.name} value`}
                          noun="value"
                          onChange={(value) => update(activeVariable, { value })}
                        />
                      </div>
                    </div>
                  )}
                </div>
              </div>
            );
          })()
        ) : (
          <div className="flex flex-1 flex-col items-center justify-center gap-3 p-8 text-center">
            <p className="text-sm text-muted-foreground">
              {q ? `No ${title.toLowerCase()} match "${searchQuery}".` : `No ${title.toLowerCase()} yet.`}
            </p>
            {!q && (
              <Button
                size="sm"
                onClick={() => {
                  const created = addElement(project.id, kind);
                  if (created) {
                    setLocalSelectedId(created.id);
                    onSelect?.(created.id);
                  }
                }}
              >
                <Plus className="size-4" /> Add {title.replace(/s$/, "")}
              </Button>
            )}
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="@container h-full overflow-auto p-4">
      {!hideHeader && (
        <div className="mb-4 flex items-center gap-2">
          <h1 className="text-base font-semibold">{title}</h1>
          {storageHint && (
            <Badge variant="outline" className="font-mono text-[10px] font-normal text-muted-foreground">
              {storageHint}
            </Badge>
          )}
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
      )}
      {connectedBackends.length > 0 && (
        <div className="mb-4 divide-y divide-border/60 overflow-hidden rounded-md border border-border/80">
          <div className="flex h-8 items-center justify-between bg-muted/25 px-3">
            <span className="text-[11px] font-medium text-muted-foreground">Backend services</span>
            <Button
              type="button"
              variant="ghost"
              size="xs"
              className="h-6 px-2 text-[11px] text-muted-foreground hover:text-foreground"
              disabled={syncingEnvs}
              onClick={() => void syncServiceEnvs()}
            >
              <RefreshCw className={cn("size-3", syncingEnvs && "animate-spin")} />
              {syncingEnvs ? "Syncing..." : "Sync"}
            </Button>
          </div>
          {connectedBackends.map((be) => {
            const st = runtimeStatuses.find((item) => item.projectId === be.id);
            const urlVar = backendUrlEnvName(be);
            return (
              <div
                key={be.id}
                className="flex h-9 items-center justify-between gap-3 px-3 text-xs transition-colors hover:bg-muted/30"
              >
                <div className="flex min-w-0 items-center gap-2">
                  <span className={cn("size-1.5 shrink-0 rounded-full", st?.running ? "bg-emerald-500" : "bg-zinc-400")} />
                  <span className="truncate font-medium text-foreground">{be.name}</span>
                  <span
                    className={cn(
                      "shrink-0 font-mono text-[11px]",
                      st?.running ? "text-emerald-600 dark:text-emerald-400" : "text-muted-foreground",
                    )}
                  >
                    {st?.running ? `:${st.port}` : "Stopped"}
                  </span>
                </div>
                <span className="truncate font-mono text-[11px] text-muted-foreground">
                  {urlVar} · {st?.proxyUrl || runtimeProxyUrl(be.id)}
                </span>
              </div>
            );
          })}
        </div>
      )}
      {variables.length === 0 ? (
        <p className="text-sm text-muted-foreground">No {title.toLowerCase()} yet.</p>
      ) : (
        <div className="grid gap-3">
          {variables.map((variable) => {
            const visibility = !structured ? resolveEnvVisibility(variable.visibility, variable.name, project.kind) : undefined;
            return (
              <section
                key={variable.id}
                id={`variable-${variable.id}`}
                onClick={() => onSelect?.(variable.id)}
                onFocus={() => onSelect?.(variable.id)}
                className={cn(
                  structured
                    ? "@2xl:grid-cols-[minmax(0,1fr)_minmax(0,1.5fr)_auto] @2xl:items-end"
                    : "@3xl:grid-cols-[minmax(0,1fr)_minmax(0,10rem)_minmax(0,8.5rem)_minmax(0,1.2fr)_auto] @3xl:items-end",
                  "grid gap-3 rounded-lg border border-border bg-card p-3 transition-colors hover:border-ring/40",
                  (focusedId === variable.id || selectedId === variable.id) && "border-ring/70 ring-1 ring-ring/50",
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
                  <DataTypeSelect
                    label={variable.name}
                    dataType={variable.dataType}
                    refEntityId={variable.refEntityId}
                    entities={entityChoices(project, projects)}
                    onChange={(patch) => update(variable, patch)}
                  />
                </div>
                {!structured && visibility && (
                  <div className="grid min-w-0 gap-1.5">
                    <Label htmlFor={`variable-visibility-${variable.id}`}>Visibility</Label>
                    <Select
                      value={visibility}
                      onValueChange={(next) => update(variable, { visibility: next as EnvVisibility })}
                    >
                      <SelectTrigger id={`variable-visibility-${variable.id}`} size="sm" className="w-full" aria-label={`${variable.name} visibility`}>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {ENV_VISIBILITY_OPTIONS.map((option) => (
                          <SelectItem key={option.value} value={option.value}>
                            {option.label}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                )}
                {!structured && (
                  <div className="grid min-w-0 gap-1.5">
                    <div className="flex items-center justify-between gap-1.5">
                      <Label>Value</Label>
                      {visibility === "secret" && (
                        <Badge variant="outline" className="h-4 gap-1 px-1.5 text-[10px] font-normal text-amber-600 dark:text-amber-400">
                          <Lock className="size-2.5" /> Secret
                        </Badge>
                      )}
                    </div>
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
            );
          })}
        </div>
      )}
      {infraEnvGroups.length > 0 && (
        <div className="mt-6 border-t pt-5">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-1.5">
              <h2 className="text-sm font-semibold">Infrastructure Connectors</h2>
              <TooltipProvider>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <button
                      type="button"
                      aria-label="About Infrastructure Connectors"
                      className="inline-flex size-5 items-center justify-center rounded-sm text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <Info className="size-3.5" />
                    </button>
                  </TooltipTrigger>
                  <TooltipContent side="right" className="max-w-xs">
                    Every internal database, external database import, and cache connector is emitted to{" "}
                    <code>.env</code>, <code>.env.example</code>, and <code>src/data/variables/env.ts</code>.
                  </TooltipContent>
                </Tooltip>
              </TooltipProvider>
            </div>
            <Badge variant="outline" className="gap-1 font-normal">
              <Lock className="size-3" /> Read-only
            </Badge>
          </div>
          <div className="grid gap-2">
            {infraEnvGroups.map((group) => {
              const isOpen = Boolean(openGroups[group.id]);
              return (
                <div key={group.id} className="overflow-hidden rounded-md border">
                  <button
                    type="button"
                    aria-expanded={isOpen}
                    onClick={() => setOpenGroups((prev) => ({ ...prev, [group.id]: !prev[group.id] }))}
                    className="flex w-full flex-wrap items-center justify-between gap-2 bg-muted/40 px-3 py-2 text-left transition-colors hover:bg-muted/70 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    <span className="flex items-center gap-1.5 text-xs font-medium">
                      <ChevronRight
                        className={cn("size-3.5 text-muted-foreground transition-transform duration-150", isOpen && "rotate-90")}
                      />
                      {group.label}
                      <span className="font-mono text-[11px] font-normal text-muted-foreground">({group.vars.length})</span>
                    </span>
                    <div className="flex items-center gap-1.5">
                      {group.engine && (
                        <Badge variant="outline" className="font-mono text-[10px] font-normal">
                          {group.engine}
                        </Badge>
                      )}
                      <Badge variant="secondary" className="text-[10px] font-normal">
                        {group.kind}
                      </Badge>
                    </div>
                  </button>
                  {isOpen && (
                    <div className="divide-y border-t">
                      {group.vars.map((entry) => (
                        <div key={entry.key} className="grid gap-2 px-3 py-1.5 text-xs sm:grid-cols-[15rem_minmax(0,1fr)] sm:items-center">
                          <span className="font-mono font-medium">{entry.key}</span>
                          <span className="truncate font-mono text-muted-foreground" title={entry.value}>
                            {entry.value}
                          </span>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        </div>
      )}
    </div>
  );
}
