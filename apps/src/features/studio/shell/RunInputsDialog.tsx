import { useMemo, useState, type FormEvent, type KeyboardEvent } from "react";
import { AlertCircle, Code2, KeyRound, Play, RotateCcw, SlidersHorizontal } from "lucide-react";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Button } from "@/components/ui/button";
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import {
  isFlowElement,
  isUiElement,
  type ExposedServiceElement,
  type FlowElement,
  type HttpMethod,
  type ServerActionElement,
  type ServiceOperation,
  type StructureElement,
  type UiElement,
} from "@/domain/model";
import type { Project } from "@/domain/project";
import {
  buildDefaultInputs,
  hasAnyNonEmptyValue,
  isPlainObject,
  mergeJsonDrafts,
  mergeRememberedInputs,
  normalizeInputsForRun,
  resolveAuthMiddlewareAction,
  setNestedValue,
  stripSensitiveValues,
  type JsonDrafts,
} from "@/domain/run-inputs";
import { structuresFor } from "@/domain/service-imports";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore, type PendingRunRequest } from "@/features/studio/state/studio-store";
import { startRun } from "../debug";
import { InfoHint, ParameterFieldGroup } from "./InputFieldsEditor";

const METHOD_BADGE: Record<HttpMethod, string> = {
  GET: "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300",
  POST: "bg-amber-500/15 text-amber-700 dark:text-amber-300",
  PUT: "bg-blue-500/15 text-blue-700 dark:text-blue-300",
  PATCH: "bg-violet-500/15 text-violet-700 dark:text-violet-300",
  DELETE: "bg-destructive/15 text-destructive",
};

const KIND_BADGE: Record<string, string> = {
  repositoryAction: "REPO",
  serverAction: "LOGIC",
  workflow: "WORKFLOW",
  clientAction: "CLIENT",
  externalService: "SERVICE",
  screen: "SCREEN",
  block: "BLOCK",
};

function resolvePendingTarget(
  projects: readonly Project[],
  pendingRun: PendingRunRequest | null,
): {
  project: Project;
  action: FlowElement | UiElement;
  handlerContext?: { service: ExposedServiceElement; operation: ServiceOperation };
  authAction: ServerActionElement | null;
} | null {
  if (!pendingRun) return null;
  const project = projects.find((entry) => entry.id === pendingRun.projectId);
  if (!project) return null;
  const action = project.elements.find(
    (entry): entry is FlowElement | UiElement =>
      entry.id === pendingRun.actionId && (isFlowElement(entry) || isUiElement(entry)),
  );
  if (!action) return null;
  let handlerContext: { service: ExposedServiceElement; operation: ServiceOperation } | undefined;
  if (pendingRun.handlerContext) {
    const service = project.elements.find(
      (entry): entry is ExposedServiceElement =>
        entry.kind === "exposedService" && entry.id === pendingRun.handlerContext?.serviceId,
    );
    const operation = service?.operations.find(
      (entry) => entry.id === pendingRun.handlerContext?.operationId,
    );
    if (service && operation) {
      handlerContext = { service, operation };
    }
  }
  const authAction = resolveAuthMiddlewareAction(project, handlerContext);
  return { project, action, handlerContext, authAction };
}

/**
 * Postman/Swagger-style request & input runner dialog shown when running a flow, screen,
 * or handler operation whose inputs (or protected Auth Middleware inputs) are non-empty.
 */
export function RunInputsDialog() {
  const pendingRun = useStudioStore((state) => state.pendingRun);
  const closeRunDialog = useStudioStore((state) => state.closeRunDialog);
  const debugInputMemory = useStudioStore((state) => state.debugInputMemory);
  const rememberDebugInputs = useStudioStore((state) => state.rememberDebugInputs);
  const projects = useProjectsStore((state) => state.projects);

  const resolved = useMemo(() => resolvePendingTarget(projects, pendingRun), [projects, pendingRun]);
  const structures = useMemo(
    () => (resolved ? structuresFor(resolved.project, projects) : []),
    [resolved, projects],
  );

  if (!pendingRun || !resolved) return null;

  const dialogKey = `${pendingRun.projectId}:${pendingRun.actionId}:${pendingRun.operationId ?? ""}:${pendingRun.handlerContext?.serviceId ?? ""}:${pendingRun.handlerContext?.operationId ?? ""}`;
  return (
    <RunInputsDialogContent
      key={dialogKey}
      pendingRun={pendingRun}
      resolved={resolved}
      structures={structures}
      debugInputMemory={debugInputMemory}
      rememberDebugInputs={rememberDebugInputs}
      closeRunDialog={closeRunDialog}
    />
  );
}

interface ContentProps {
  pendingRun: PendingRunRequest;
  resolved: NonNullable<ReturnType<typeof resolvePendingTarget>>;
  structures: readonly StructureElement[];
  debugInputMemory: Record<string, Record<string, unknown>>;
  rememberDebugInputs: (key: string, values: Record<string, unknown>) => void;
  closeRunDialog: () => void;
}

function RunInputsDialogContent({
  pendingRun,
  resolved,
  structures,
  debugInputMemory,
  rememberDebugInputs,
  closeRunDialog,
}: ContentProps) {
  const { project, action, handlerContext, authAction } = resolved;
  const actionMemoryKey = `${project.id}:${action.id}`;
  const authMemoryKey = authAction ? `${project.id}:${authAction.id}` : "";

  const initialAction = useMemo(
    () => mergeRememberedInputs(buildDefaultInputs(action.inputs, structures), debugInputMemory[actionMemoryKey]),
    [action.inputs, structures, debugInputMemory, actionMemoryKey],
  );
  const initialAuth = useMemo(
    () =>
      authAction && authAction.inputs.length > 0
        ? mergeRememberedInputs(buildDefaultInputs(authAction.inputs, structures), debugInputMemory[authMemoryKey])
        : {},
    [authAction, structures, debugInputMemory, authMemoryKey],
  );

  const hasAuthInputs = Boolean(authAction && authAction.inputs.length > 0);
  const hasActionInputs = action.inputs.length > 0;

  const [activeTab, setActiveTab] = useState<"action" | "auth">(() => (hasActionInputs ? "action" : "auth"));
  const [mode, setMode] = useState<"form" | "json">("form");
  const [actionValues, setActionValues] = useState<Record<string, unknown>>(initialAction);
  const [authValues, setAuthValues] = useState<Record<string, unknown>>(initialAuth);
  const [jsonDrafts, setJsonDrafts] = useState<JsonDrafts>({});
  const [actionJsonText, setActionJsonText] = useState(() => JSON.stringify(initialAction, null, 2));
  const [authJsonText, setAuthJsonText] = useState(() => JSON.stringify(initialAuth, null, 2));
  const [revealedFields, setRevealedFields] = useState<Record<string, boolean>>({});
  const [error, setError] = useState<string | null>(null);

  const routePath = handlerContext
    ? `${handlerContext.service.address}${handlerContext.operation.route}`
    : action.name;

  const authPopulated = hasAnyNonEmptyValue(authValues);

  const handleReset = () => {
    const defaultAction = buildDefaultInputs(action.inputs, structures);
    setActionValues(defaultAction);
    setActionJsonText(JSON.stringify(defaultAction, null, 2));
    if (authAction && authAction.inputs.length > 0) {
      const defaultAuth = buildDefaultInputs(authAction.inputs, structures);
      setAuthValues(defaultAuth);
      setAuthJsonText(JSON.stringify(defaultAuth, null, 2));
    }
    setJsonDrafts({});
    setError(null);
  };

  const switchMode = (nextMode: "form" | "json") => {
    if (nextMode === mode) return;
    setError(null);
    if (nextMode === "json") {
      if (hasActionInputs) {
        const mergedAction = mergeJsonDrafts(actionValues, jsonDrafts, "action");
        if (!mergedAction.ok) {
          setError(mergedAction.message);
          return;
        }
        setActionValues(mergedAction.values);
        setActionJsonText(JSON.stringify(mergedAction.values, null, 2));
      }
      if (hasAuthInputs) {
        const mergedAuth = mergeJsonDrafts(authValues, jsonDrafts, "auth");
        if (!mergedAuth.ok) {
          setError(mergedAuth.message);
          return;
        }
        setAuthValues(mergedAuth.values);
        setAuthJsonText(JSON.stringify(mergedAuth.values, null, 2));
      }
      setJsonDrafts({});
      setMode("json");
      return;
    }

    if (hasActionInputs) {
      try {
        const parsed: unknown = JSON.parse(actionJsonText);
        if (!isPlainObject(parsed)) {
          setError("Body JSON must be an object.");
          return;
        }
        setActionValues(parsed);
      } catch {
        setError("Body JSON is invalid.");
        return;
      }
    }
    if (hasAuthInputs) {
      try {
        const parsed: unknown = JSON.parse(authJsonText);
        if (!isPlainObject(parsed)) {
          setError("Auth JSON must be an object.");
          return;
        }
        setAuthValues(parsed);
      } catch {
        setError("Auth JSON is invalid.");
        return;
      }
    }
    setJsonDrafts({});
    setMode("form");
  };

  const executeSubmit = () => {
    setError(null);
    let rawAction = actionValues;
    let rawAuth = authValues;

    if (mode === "json") {
      if (hasActionInputs) {
        try {
          const parsed: unknown = JSON.parse(actionJsonText);
          if (!isPlainObject(parsed)) {
            setError("Body JSON must be an object.");
            return;
          }
          rawAction = parsed;
        } catch {
          setError("Body JSON is invalid.");
          return;
        }
      }
      if (hasAuthInputs) {
        try {
          const parsed: unknown = JSON.parse(authJsonText);
          if (!isPlainObject(parsed)) {
            setError("Auth JSON must be an object.");
            return;
          }
          rawAuth = parsed;
        } catch {
          setError("Auth JSON is invalid.");
          return;
        }
      }
    } else {
      if (hasActionInputs) {
        const mergedAction = mergeJsonDrafts(actionValues, jsonDrafts, "action");
        if (!mergedAction.ok) {
          setError(mergedAction.message);
          return;
        }
        rawAction = mergedAction.values;
      }
      if (hasAuthInputs) {
        const mergedAuth = mergeJsonDrafts(authValues, jsonDrafts, "auth");
        if (!mergedAuth.ok) {
          setError(mergedAuth.message);
          return;
        }
        rawAuth = mergedAuth.values;
      }
    }

    const normalizedAction = hasActionInputs
      ? normalizeInputsForRun(action.inputs, rawAction, structures)
      : undefined;
    const normalizedAuth =
      hasAuthInputs && authAction
        ? normalizeInputsForRun(authAction.inputs, rawAuth, structures)
        : undefined;

    if (normalizedAction) {
      rememberDebugInputs(actionMemoryKey, stripSensitiveValues(normalizedAction) as Record<string, unknown>);
    }
    if (normalizedAuth && authMemoryKey) {
      rememberDebugInputs(authMemoryKey, stripSensitiveValues(normalizedAuth) as Record<string, unknown>);
    }

    const targetOperationId = pendingRun.operationId;
    closeRunDialog();
    void startRun(project, action, targetOperationId, handlerContext, {
      inputs: normalizedAction,
      authInputs: normalizedAuth,
    });
  };

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    executeSubmit();
  };

  const handleKeyDown = (event: KeyboardEvent<HTMLFormElement>) => {
    if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
      event.preventDefault();
      executeSubmit();
    }
  };

  return (
    <Dialog open onOpenChange={(open) => !open && closeRunDialog()}>
      <ScrollableDialogContent className="sm:max-w-lg">
        <DialogHeader className="px-5 pt-4 pb-3">
          <DialogTitle className="sr-only">
            {handlerContext ? `${handlerContext.operation.httpMethod} ${routePath}` : action.name}
          </DialogTitle>
          <DialogDescription className="sr-only">
            Configure request and test input values before running {routePath}.
          </DialogDescription>
          <div className="mr-6 flex items-center gap-2 rounded-md border bg-muted/20 px-2.5 py-1.5">
            {handlerContext ? (
              <span
                className={cn(
                  "shrink-0 rounded px-1.5 py-0.5 font-mono text-[11px] font-semibold",
                  METHOD_BADGE[handlerContext.operation.httpMethod],
                )}
              >
                {handlerContext.operation.httpMethod}
              </span>
            ) : (
              <span className="shrink-0 rounded bg-muted px-1.5 py-0.5 font-mono text-[10px] font-semibold text-muted-foreground">
                {KIND_BADGE[action.kind] ?? "RUN"}
              </span>
            )}
            <span className="min-w-0 flex-1 truncate font-mono text-xs text-foreground" title={routePath}>
              {routePath}
            </span>
            <InfoHint
              text={
                handlerContext
                  ? `Action: ${action.name}. Sensitive fields are masked and never saved to disk.`
                  : "Sensitive fields are masked and never saved to disk."
              }
            />
          </div>
        </DialogHeader>

        <form noValidate onSubmit={handleSubmit} onKeyDown={handleKeyDown} className="flex min-h-0 flex-1 flex-col">
          <div className="flex items-center justify-between gap-2 border-y bg-muted/15 px-5">
            <div className="flex items-center gap-4" role="tablist" aria-label="Request sections">
              {hasActionInputs && (
                <button
                  type="button"
                  role="tab"
                  aria-selected={activeTab === "action"}
                  onClick={() => setActiveTab("action")}
                  className={cn(
                    "border-b-2 py-2 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    activeTab === "action"
                      ? "border-primary text-foreground"
                      : "border-transparent text-muted-foreground hover:text-foreground",
                  )}
                >
                  {handlerContext ? "Body" : "Inputs"}
                </button>
              )}
              {hasAuthInputs && authAction && (
                <div className="flex items-center gap-1">
                  <button
                    type="button"
                    role="tab"
                    aria-selected={activeTab === "auth"}
                    onClick={() => setActiveTab("auth")}
                    className={cn(
                      "inline-flex items-center gap-1.5 border-b-2 py-2 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                      activeTab === "auth"
                        ? "border-primary text-foreground"
                        : "border-transparent text-muted-foreground hover:text-foreground",
                    )}
                  >
                    <KeyRound className="size-3" />
                    <span>Auth</span>
                    <span
                      className={cn("size-1.5 rounded-full", authPopulated ? "bg-emerald-500" : "bg-amber-500")}
                      aria-hidden="true"
                    />
                  </button>
                  <InfoHint
                    text={`Middleware: ${authAction.name}. Leave empty to test 401 Unauthorized.`}
                  />
                </div>
              )}
            </div>

            <div className="flex items-center gap-1 py-1.5">
              <div className="inline-flex rounded-md border bg-muted/30 p-0.5" role="tablist" aria-label="Input editor mode">
                <button
                  type="button"
                  role="tab"
                  aria-selected={mode === "form"}
                  onClick={() => switchMode("form")}
                  className={cn(
                    "inline-flex items-center gap-1 rounded px-2 py-0.5 text-[11px] font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    mode === "form" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  <SlidersHorizontal className="size-3" />
                  <span>Form</span>
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={mode === "json"}
                  onClick={() => switchMode("json")}
                  className={cn(
                    "inline-flex items-center gap-1 rounded px-2 py-0.5 text-[11px] font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    mode === "json" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  <Code2 className="size-3" />
                  <span>JSON</span>
                </button>
              </div>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button type="button" variant="ghost" size="icon-xs" onClick={handleReset} aria-label="Reset to defaults">
                    <RotateCcw className="size-3.5" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>Reset to defaults</TooltipContent>
              </Tooltip>
            </div>
          </div>

          <DialogBody>
            <div className="space-y-3">
              {activeTab === "auth" && hasAuthInputs && authAction && (
                mode === "form" ? (
                  <ParameterFieldGroup
                    prefix="auth"
                    params={authAction.inputs}
                    structures={structures}
                    values={authValues}
                    jsonDrafts={jsonDrafts}
                    revealedFields={revealedFields}
                    onChangeValue={(path, val) => setAuthValues((prev) => setNestedValue(prev, path, val))}
                    onChangeJsonDraft={(key, raw) => setJsonDrafts((prev) => ({ ...prev, [key]: raw }))}
                    onToggleReveal={(key) => setRevealedFields((prev) => ({ ...prev, [key]: !prev[key] }))}
                  />
                ) : (
                  <Textarea
                    aria-label="Auth inputs JSON"
                    rows={10}
                    value={authJsonText}
                    onChange={(event) => setAuthJsonText(event.target.value)}
                    className="font-mono text-xs"
                    spellCheck={false}
                  />
                )
              )}

              {activeTab === "action" && hasActionInputs && (
                mode === "form" ? (
                  <ParameterFieldGroup
                    prefix="action"
                    params={action.inputs}
                    structures={structures}
                    values={actionValues}
                    jsonDrafts={jsonDrafts}
                    revealedFields={revealedFields}
                    onChangeValue={(path, val) => setActionValues((prev) => setNestedValue(prev, path, val))}
                    onChangeJsonDraft={(key, raw) => setJsonDrafts((prev) => ({ ...prev, [key]: raw }))}
                    onToggleReveal={(key) => setRevealedFields((prev) => ({ ...prev, [key]: !prev[key] }))}
                  />
                ) : (
                  <Textarea
                    aria-label="Body JSON"
                    rows={10}
                    value={actionJsonText}
                    onChange={(event) => setActionJsonText(event.target.value)}
                    className="font-mono text-xs"
                    spellCheck={false}
                  />
                )
              )}

              {error && (
                <div
                  role="alert"
                  className="flex items-start gap-2 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive"
                >
                  <AlertCircle className="mt-0.5 size-3.5 shrink-0" />
                  <span>{error}</span>
                </div>
              )}
            </div>
          </DialogBody>

          <DialogFooter className="items-center border-t px-5 py-3">
            <Button type="button" variant="outline" size="sm" onClick={closeRunDialog}>
              Cancel
            </Button>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button type="submit" size="sm">
                  <Play className="size-3.5" /> {handlerContext ? "Send" : "Run"}
                </Button>
              </TooltipTrigger>
              <TooltipContent>Run (Ctrl+Enter)</TooltipContent>
            </Tooltip>
          </DialogFooter>
        </form>
      </ScrollableDialogContent>
    </Dialog>
  );
}
