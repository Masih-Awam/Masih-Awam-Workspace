import { useId } from "react";
import { Eye, EyeOff, Info } from "lucide-react";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import type { Parameter, StructureElement } from "@/domain/model";
import { isSensitiveFieldName } from "@/domain/run-inputs";
import { cn } from "@/lib/utils";

export type JsonDrafts = Record<string, string>;

export function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function hasAnyNonEmptyValue(value: unknown): boolean {
  if (typeof value === "string") return value.trim().length > 0;
  if (typeof value === "number") return value !== 0;
  if (typeof value === "boolean") return value;
  if (Array.isArray(value)) return value.length > 0;
  if (isPlainObject(value)) return Object.values(value).some((entry) => hasAnyNonEmptyValue(entry));
  return false;
}

export function InfoHint({ text }: { text: string }) {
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

export function setNestedValue(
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

export function getNestedValue(root: Record<string, unknown>, path: readonly string[]): unknown {
  let cursor: unknown = root;
  for (const segment of path) {
    if (!isPlainObject(cursor)) return undefined;
    cursor = cursor[segment];
  }
  return cursor;
}

export function mergeJsonDrafts(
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

export interface ParameterFieldGroupProps {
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

export function ParameterFieldGroup({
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
}: ParameterFieldGroupProps) {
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
