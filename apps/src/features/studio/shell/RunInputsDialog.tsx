import { useId, useMemo, useState, type FormEvent, type KeyboardEvent } from "react";
import { AlertCircle, Code2, Eye, EyeOff, KeyRound, Play, RotateCcw, SlidersHorizontal } from "lucide-react";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import {
  isFlowElement,
  isUiElement,
  type ExposedServiceElement,
  type FlowElement,
  type Parameter,
  type ServerActionElement,
  type ServiceOperation,
  type StructureElement,
  type UiElement,
} from "@/domain/model";
import type { Project } from "@/domain/project";
import {
  buildDefaultInputs,
  isSensitiveFieldName,
  mergeRememberedInputs,
  normalizeInputsForRun,
  resolveAuthMiddlewareAction,
  stripSensitiveValues,
} from "@/domain/run-inputs";
import { structuresFor } from "@/domain/service-imports";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore, type PendingRunRequest } from "@/store/studio-store";
import { startRun } from "../debug";

type JsonDrafts = Record<string, string>;

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function setNestedValue(
  root: Record<string, unknown>,
  path: readonly string[],
  value: unknown,
): Record<string, unknown> {
  if (path.length === 0) return root;
  const [head, ...rest] = path;
  if (rest.length === 0) {
    return { ...root, [head]: value };
  }
  const child = isPlainObject(root[head]) ? (root[head] as Record<string, unknown>) : {};
  return { ...root, [head]: setNestedValue(child, rest, value) };
}

function getNestedValue(root: Record<string, unknown>, path: readonly string[]): unknown {
  let cursor: unknown = root;
  for (const segment of path) {
    if (!isPlainObject(cursor)) return undefined;
    cursor = cursor[segment];
  }
  return cursor;
}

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

function mergeJsonDrafts(
  base: Record<string, unknown>,
  drafts: JsonDrafts,
  prefix: string,
): { ok: true; values: Record<string, unknown> } | { ok: false; message: string } {
  let next = base;
  for (const [key, raw] of Object.entries(drafts)) {
    if (!key.startsWith(`${prefix}:`)) continue;
    const path = key.slice(prefix.length + 1).split(".");
    const trimmed = raw.trim();
    if (trimmed === "") {
      next = setNestedValue(next, path, undefined);
      continue;
    }
    try {
      const parsed: unknown = JSON.parse(trimmed);
      next = setNestedValue(next, path, parsed);
    } catch {
      return { ok: false, message: `Invalid JSON in "${path.join(".")}".` };
    }
  }
  return { ok: true, values: next };
}

interface FieldTreeProps {
  prefix: string;
  params: readonly Parameter[];
  structures: readonly StructureElement[];
  values: Record<string, unknown>;
  jsonDrafts: JsonDrafts;
  revealedFields: Record<string, boolean>;
  pathPrefix?: readonly string[];
  depth?: number;
  onChangeValue: (path: readonly string[], value: unknown) => void;
  onChangeJsonDraft: (draftKey: string, raw: string) => void;
  onToggleReveal: (fieldKey: string) => void;
}

function ParameterFieldGroup({
  prefix,
  params,
  structures,
  values,
  jsonDrafts,
  revealedFields,
  pathPrefix = [],
  depth = 0,
  onChangeValue,
  onChangeJsonDraft,
  onToggleReveal,
}: FieldTreeProps) {
  const baseId = useId();

  return (
    <div className="space-y-3">
      {params.map((param) => {
        const path = [...pathPrefix, param.name];
        const pathKey = path.join(".");
        const draftKey = `${prefix}:${pathKey}`;
        const inputId = `${baseId}-${prefix}-${pathKey}`;
        const value = getNestedValue(values, path);
        const sensitive = isSensitiveFieldName(param.name);
        const revealed = Boolean(revealedFields[draftKey]);

        if (param.dataType === "structure" && depth <= 4) {
          const structure = structures.find((entry) => entry.id === param.refStructureId);
          if (structure && structure.attributes.length > 0) {
            return (
              <div key={param.id} className="space-y-2">
                <div className="flex items-center gap-2">
                  <span className="text-xs font-medium text-foreground">{param.name}</span>
                  <span className="font-mono text-[10px] text-muted-foreground">{structure.name}</span>
                </div>
                <div className="border-l-2 border-border pl-3">
                  <ParameterFieldGroup
                    prefix={prefix}
                    params={structure.attributes}
                    structures={structures}
                    values={values}
                    jsonDrafts={jsonDrafts}
                    revealedFields={revealedFields}
                    pathPrefix={path}
                    depth={depth + 1}
                    onChangeValue={onChangeValue}
                    onChangeJsonDraft={onChangeJsonDraft}
                    onToggleReveal={onToggleReveal}
                  />
                </div>
              </div>
            );
          }
        }

        if (param.dataType === "boolean") {
          const checked = Boolean(value);
          return (
            <div key={param.id} className="flex items-center justify-between gap-3 py-0.5">
              <div className="flex items-center gap-2">
                <Checkbox
                  id={inputId}
                  checked={checked}
                  onCheckedChange={(next) => onChangeValue(path, next === true)}
                />
                <Label htmlFor={inputId} className="cursor-pointer text-xs font-medium">
                  {param.name}
                </Label>
              </div>
              <span className="font-mono text-[10px] text-muted-foreground">
                {checked ? "True" : "False"}
              </span>
            </div>
          );
        }

        if (
          param.dataType === "list" ||
          param.dataType === "record" ||
          (param.dataType === "structure" && depth > 4)
        ) {
          const textValue =
            draftKey in jsonDrafts
              ? jsonDrafts[draftKey]
              : JSON.stringify(value ?? (param.dataType === "list" ? [] : {}), null, 2);
          return (
            <div key={param.id} className="space-y-1.5">
              <div className="flex items-center justify-between gap-2">
                <Label htmlFor={inputId} className="text-xs font-medium">
                  {param.name}
                </Label>
                <span className="font-mono text-[10px] text-muted-foreground">{param.dataType} (JSON)</span>
              </div>
              <Textarea
                id={inputId}
                rows={3}
                value={textValue}
                onChange={(event) => onChangeJsonDraft(draftKey, event.target.value)}
                className="font-mono text-xs"
                spellCheck={false}
              />
            </div>
          );
        }

        const isNumber =
          param.dataType === "integer" ||
          param.dataType === "longInteger" ||
          param.dataType === "decimal" ||
          param.dataType === "currency";
        const isDate = param.dataType === "date";
        const isTime = param.dataType === "time";
        const isDateTime = param.dataType === "dateTime";
        const isEmail = param.dataType === "email";

        const inputType = sensitive && !revealed
          ? "password"
          : isNumber
            ? "number"
            : isDate
              ? "date"
              : isTime
                ? "time"
                : isEmail
                  ? "email"
                  : "text";

        const displayValue = value === undefined || value === null ? "" : String(value);

        return (
          <div key={param.id} className="space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <Label htmlFor={inputId} className="text-xs font-medium">
                {param.name}
              </Label>
              <span className="font-mono text-[10px] text-muted-foreground">{param.dataType}</span>
            </div>
            <div className="relative flex items-center">
              <Input
                id={inputId}
                type={inputType}
                step={
                  param.dataType === "decimal" || param.dataType === "currency"
                    ? "any"
                    : isNumber
                      ? "1"
                      : undefined
                }
                placeholder={
                  isDateTime
                    ? "2026-01-01T00:00:00Z"
                    : isEmail
                      ? "user@example.com"
                      : undefined
                }
                value={displayValue}
                onChange={(event) => onChangeValue(path, event.target.value)}
                className={cn(
                  "h-8 text-xs",
                  (isNumber || isDate || isTime || isDateTime) && "font-mono",
                  sensitive && "pr-8",
                )}
                autoComplete="off"
              />
              {sensitive && (
                <button
                  type="button"
                  onClick={() => onToggleReveal(draftKey)}
                  aria-label={revealed ? `Hide ${param.name}` : `Show ${param.name}`}
                  className="absolute right-1.5 inline-flex size-6 items-center justify-center rounded text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  {revealed ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
                </button>
              )}
            </div>
          </div>
        );
      })}
    </div>
  );
}

/**
 * Prompts the user for typed or JSON test inputs before running a flow, screen, or handler operation
 * whose inputs (or protected Auth Middleware inputs) are non-empty.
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

  const [mode, setMode] = useState<"form" | "json">("form");
  const [actionValues, setActionValues] = useState<Record<string, unknown>>(initialAction);
  const [authValues, setAuthValues] = useState<Record<string, unknown>>(initialAuth);
  const [jsonDrafts, setJsonDrafts] = useState<JsonDrafts>({});
  const [actionJsonText, setActionJsonText] = useState(() => JSON.stringify(initialAction, null, 2));
  const [authJsonText, setAuthJsonText] = useState(() => JSON.stringify(initialAuth, null, 2));
  const [revealedFields, setRevealedFields] = useState<Record<string, boolean>>({});
  const [error, setError] = useState<string | null>(null);

  const hasAuthInputs = Boolean(authAction && authAction.inputs.length > 0);
  const hasActionInputs = action.inputs.length > 0;
  const title = handlerContext
    ? `${handlerContext.operation.httpMethod} ${handlerContext.service.address}${handlerContext.operation.route}`
    : action.name;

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

    // Switching JSON -> Form
    if (hasActionInputs) {
      try {
        const parsed: unknown = JSON.parse(actionJsonText);
        if (!isPlainObject(parsed)) {
          setError("Action inputs JSON must be an object.");
          return;
        }
        setActionValues(parsed);
      } catch {
        setError("Action inputs JSON is invalid.");
        return;
      }
    }
    if (hasAuthInputs) {
      try {
        const parsed: unknown = JSON.parse(authJsonText);
        if (!isPlainObject(parsed)) {
          setError("Auth middleware inputs JSON must be an object.");
          return;
        }
        setAuthValues(parsed);
      } catch {
        setError("Auth middleware inputs JSON is invalid.");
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
            setError("Action inputs JSON must be an object.");
            return;
          }
          rawAction = parsed;
        } catch {
          setError("Action inputs JSON is invalid.");
          return;
        }
      }
      if (hasAuthInputs) {
        try {
          const parsed: unknown = JSON.parse(authJsonText);
          if (!isPlainObject(parsed)) {
            setError("Auth middleware inputs JSON must be an object.");
            return;
          }
          rawAuth = parsed;
        } catch {
          setError("Auth middleware inputs JSON is invalid.");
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
        <DialogHeader className="px-6 pt-6">
          <DialogTitle className="flex items-center gap-2 text-base">
            <span>Test Inputs</span>
            <span className="truncate font-mono text-xs font-normal text-muted-foreground">{title}</span>
          </DialogTitle>
          <DialogDescription>
            Provide input values for this test run. Sensitive fields are masked and never persisted.
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} onKeyDown={handleKeyDown} className="flex min-h-0 flex-1 flex-col">
          <div className="flex items-center justify-between gap-2 border-y bg-muted/20 px-6 py-2">
            <div className="inline-flex rounded-md border bg-muted/30 p-0.5" role="tablist" aria-label="Input editor mode">
              <button
                type="button"
                role="tab"
                aria-selected={mode === "form"}
                onClick={() => switchMode("form")}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded px-2.5 py-1 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                  mode === "form" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
                )}
              >
                <SlidersHorizontal className="size-3.5" />
                <span>Form</span>
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={mode === "json"}
                onClick={() => switchMode("json")}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded px-2.5 py-1 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                  mode === "json" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
                )}
              >
                <Code2 className="size-3.5" />
                <span>JSON</span>
              </button>
            </div>
            <Button type="button" variant="ghost" size="xs" onClick={handleReset}>
              <RotateCcw className="size-3.5" /> Reset defaults
            </Button>
          </div>

          <DialogBody>
            <div className="space-y-5">
            {hasAuthInputs && authAction && (
              <section className="space-y-3">
                <div className="flex items-center justify-between gap-2 border-b pb-1.5">
                  <div className="flex items-center gap-1.5 text-xs font-semibold text-foreground">
                    <KeyRound className="size-3.5 text-amber-600 dark:text-amber-400" />
                    <span>Auth Middleware</span>
                    <span className="font-mono text-[11px] font-normal text-muted-foreground">
                      {authAction.name}
                    </span>
                  </div>
                </div>
                <p className="text-[11px] text-muted-foreground">
                  Leave empty to test 401 Unauthorized, or provide credentials for an authenticated run.
                </p>
                {mode === "form" ? (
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
                    aria-label="Auth middleware inputs JSON"
                    rows={6}
                    value={authJsonText}
                    onChange={(event) => setAuthJsonText(event.target.value)}
                    className="font-mono text-xs"
                    spellCheck={false}
                  />
                )}
              </section>
            )}

            {hasActionInputs && (
              <section className="space-y-3">
                {hasAuthInputs && (
                  <div className="flex items-center justify-between gap-2 border-b pb-1.5">
                    <span className="text-xs font-semibold text-foreground">
                      Action Inputs <span className="font-mono font-normal text-muted-foreground">{action.name}</span>
                    </span>
                  </div>
                )}
                {mode === "form" ? (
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
                    aria-label="Action inputs JSON"
                    rows={8}
                    value={actionJsonText}
                    onChange={(event) => setActionJsonText(event.target.value)}
                    className="font-mono text-xs"
                    spellCheck={false}
                  />
                )}
              </section>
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

          <DialogFooter className="items-center border-t px-6 py-4">
            <span className="mr-auto hidden font-mono text-[10px] text-muted-foreground sm:inline">
              Ctrl+Enter to run
            </span>
            <Button type="button" variant="outline" onClick={closeRunDialog}>
              Cancel
            </Button>
            <Button type="submit">
              <Play className="size-3.5" /> Run
            </Button>
          </DialogFooter>
        </form>
      </ScrollableDialogContent>
    </Dialog>
  );
}
