import { useId, useMemo, useState, type FormEvent, type KeyboardEvent } from "react";
import { AlertCircle, Code2, Eye, EyeOff, Info, KeyRound, Play, RotateCcw, SlidersHorizontal } from "lucide-react";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import {
  isFlowElement,
  isUiElement,
  type ExposedServiceElement,
  type FlowElement,
  type HttpMethod,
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
  clientAction: "CLIENT",
  externalService: "SERVICE",
  screen: "SCREEN",
  block: "BLOCK",
};

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function hasAnyNonEmptyValue(value: unknown): boolean {
  if (typeof value === "string") return value.trim().length > 0;
  if (typeof value === "number") return value !== 0;
  if (typeof value === "boolean") return value;
  if (Array.isArray(value)) return value.length > 0;
  if (isPlainObject(value)) return Object.values(value).some((entry) => hasAnyNonEmptyValue(entry));
  return false;
}

function InfoHint({ text }: { text: string }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          aria-label={text}
          className="inline-flex size-5 shrink-0 items-center justify-center rounded text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Info className="size-3.5" />
        </button>
      </TooltipTrigger>
      <TooltipContent className="max-w-xs">{text}</TooltipContent>
    </Tooltip>
  );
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
  const structureParams = params.filter((param) => param.dataType === "structure" && depth <= 4);
  const scalarParams = params.filter((param) => !(param.dataType === "structure" && depth <= 4));

  return (
    <div className="space-y-3">
      {scalarParams.length > 0 && (
        <div className="grid grid-cols-[minmax(110px,36%)_1fr] items-center gap-x-3 gap-y-2">
          {scalarParams.map((param) => {
            const path = [...pathPrefix, param.name];
            const pathKey = path.join(".");
            const draftKey = `${prefix}:${pathKey}`;
            const inputId = `${baseId}-${prefix}-${pathKey}`;
            const value = getNestedValue(values, path);
            const sensitive = isSensitiveFieldName(param.name);
            const revealed = Boolean(revealedFields[draftKey]);

            if (param.dataType === "boolean") {
              const checked = Boolean(value);
              return (
                <div key={param.id} className="contents">
                  <Label htmlFor={inputId} className="cursor-pointer truncate text-xs font-medium" title={param.name}>
                    <span>{param.name}</span>
                    <span className="ml-1 font-mono text-[10px] font-normal text-muted-foreground/70">bool</span>
                  </Label>
                  <div className="flex h-8 items-center gap-2">
                    <Checkbox
                      id={inputId}
                      checked={checked}
                      onCheckedChange={(next) => onChangeValue(path, next === true)}
                    />
                    <span className="font-mono text-xs text-muted-foreground">
                      {checked ? "true" : "false"}
                    </span>
                  </div>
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
                <div key={param.id} className="contents">
                  <Label htmlFor={inputId} className="self-start pt-2 truncate text-xs font-medium" title={param.name}>
                    <span>{param.name}</span>
                    <span className="ml-1 font-mono text-[10px] font-normal text-muted-foreground/70">{param.dataType}</span>
                  </Label>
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
              <div key={param.id} className="contents">
                <Label htmlFor={inputId} className="truncate text-xs font-medium" title={param.name}>
                  <span className="truncate">{param.name}</span>
                  <span className="ml-1 shrink-0 font-mono text-[10px] font-normal text-muted-foreground/70">
                    {param.dataType === "integer" || param.dataType === "longInteger" ? "int" : param.dataType}
                  </span>
                </Label>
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
                          : param.dataType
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
      )}

      {structureParams.map((param) => {
        const structure = structures.find((entry) => entry.id === param.refStructureId);
        if (!structure || structure.attributes.length === 0) return null;
        const path = [...pathPrefix, param.name];
        const flattenSingleTopWrapper = depth === 0 && params.length === 1;

        if (flattenSingleTopWrapper) {
          return (
            <ParameterFieldGroup
              key={param.id}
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
          );
        }

        return (
          <div key={param.id} className="space-y-2">
            <div className="flex items-center gap-1.5">
              <span className="text-[11px] font-medium text-muted-foreground">{param.name}</span>
              <InfoHint text={`Structure: ${structure.name}`} />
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
      })}
    </div>
  );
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
