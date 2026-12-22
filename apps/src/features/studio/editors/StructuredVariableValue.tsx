import { useMemo, useState } from "react";
import {
  AlertCircle,
  Check,
  Copy,
  MoreHorizontal,
  Plus,
  RotateCcw,
  Search,
  Sparkles,
  Trash2,
  X,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import type { DataTypeId } from "@/domain/data-types";
import type { Parameter, StructureElement, VariableElement, VariableKind } from "@/domain/model";
import { cn } from "@/lib/utils";
import {
  buildStructureTemplate,
  formatCellTitle,
  isNumericType,
  isPlainObject,
} from "./structured-value-utils";
import { EditableCell } from "./EditableCell";
import { readProtoVar, writeProtoVar } from "./ui/proto-storage";

const EXPR_PREFIX: Record<VariableKind, string> = {
  siteProperty: "Env",
  serverVariable: "Server",
  clientVariable: "Client",
  sessionVariable: "Session",
};

interface ParsedJsonState {
  parsed: unknown;
  error: string | null;
  isEmpty: boolean;
}

function parseStructuredJson(raw: string): ParsedJsonState {
  const trimmed = raw.trim();
  if (!trimmed) return { parsed: undefined, error: null, isEmpty: true };
  try {
    return { parsed: JSON.parse(trimmed) as unknown, error: null, isEmpty: false };
  } catch (err) {
    return {
      parsed: undefined,
      error: err instanceof Error ? err.message : "Invalid JSON",
      isEmpty: false,
    };
  }
}

/**
 * Full-canvas Supabase/DevTools-style inspector & click-to-edit data workspace
 * for structured variables (`structure` and `list`).
 */
export function StructuredVariableValue({
  projectId,
  variable,
  structure,
  fullCanvas = false,
  onChange,
}: {
  projectId: string;
  variable: VariableElement;
  structure?: StructureElement;
  fullCanvas?: boolean;
  onChange: (nextValue: string) => void;
}) {
  const isList = variable.dataType === "list";
  const canHaveLiveStorage = variable.kind === "clientVariable" || variable.kind === "sessionVariable";

  const [viewMode, setViewMode] = useState<"structured" | "json">("structured");
  const [sourceMode, setSourceMode] = useState<"initial" | "live">("initial");
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [draftJson, setDraftJson] = useState<string | null>(null);
  const [rowFilter, setRowFilter] = useState("");
  const [searchOpen, setSearchOpen] = useState(false);
  const [liveRefreshTick, setLiveRefreshTick] = useState(0);

  const liveValue = useMemo(() => {
    void liveRefreshTick;
    if (!canHaveLiveStorage) return undefined;
    return readProtoVar(projectId, variable.kind as "clientVariable" | "sessionVariable", variable.id, variable.value);
  }, [canHaveLiveStorage, liveRefreshTick, projectId, variable.id, variable.kind, variable.value]);

  const hasLive = liveValue !== undefined;
  const effectiveSource = hasLive && sourceMode === "live" ? "live" : "initial";
  const isReadOnly = effectiveSource === "live";

  const parsedState = useMemo(() => parseStructuredJson(variable.value), [variable.value]);
  const activeValue = effectiveSource === "live" ? liveValue : parsedState.parsed;
  const activeIsEmpty = effectiveSource === "live" ? false : parsedState.isEmpty;
  const activeError = effectiveSource === "live" ? null : parsedState.error;
  const effectiveView = activeError ? "json" : viewMode;

  const copyText = (key: string, text: string) => {
    void navigator.clipboard?.writeText(text);
    setCopiedKey(key);
    setTimeout(() => setCopiedKey((curr) => (curr === key ? null : curr)), 1500);
  };

  const fields = useMemo(() => {
    const attrs: Parameter[] = structure?.attributes ?? [];
    const seen = new Set(attrs.map((a) => a.name));
    const base: { name: string; dataType?: DataTypeId; isExtra?: boolean }[] = attrs.map((a) => ({
      name: a.name,
      dataType: a.dataType,
    }));

    if (!isList && isPlainObject(activeValue)) {
      for (const key of Object.keys(activeValue)) {
        if (!seen.has(key)) {
          seen.add(key);
          base.push({ name: key, dataType: undefined, isExtra: true });
        }
      }
    } else if (isList && Array.isArray(activeValue)) {
      for (const row of activeValue) {
        if (isPlainObject(row)) {
          for (const key of Object.keys(row)) {
            if (!seen.has(key)) {
              seen.add(key);
              base.push({ name: key, dataType: undefined, isExtra: true });
            }
          }
        }
      }
    }
    return base;
  }, [activeValue, isList, structure]);

  const rows = useMemo(() => (isList && Array.isArray(activeValue) ? activeValue : []), [activeValue, isList]);
  const objectRecord = useMemo(() => (!isList && isPlainObject(activeValue) ? activeValue : {}), [activeValue, isList]);

  const filterNeedle = rowFilter.trim().toLowerCase();
  const filteredFields = useMemo(() => {
    if (!filterNeedle || isList) return fields;
    return fields.filter(
      (f) => f.name.toLowerCase().includes(filterNeedle) || formatCellTitle(objectRecord[f.name]).toLowerCase().includes(filterNeedle),
    );
  }, [fields, filterNeedle, isList, objectRecord]);

  const filteredRows = useMemo(() => {
    if (!isList) return [];
    const indexed = rows.map((row, idx) => ({ row, idx }));
    if (!filterNeedle) return indexed;
    return indexed.filter(({ row }) => formatCellTitle(row).toLowerCase().includes(filterNeedle));
  }, [filterNeedle, isList, rows]);

  const commitObjectField = (fieldName: string, nextVal: unknown) => {
    const next = { ...objectRecord };
    if (nextVal === undefined) delete next[fieldName];
    else next[fieldName] = nextVal;
    setDraftJson(null);
    onChange(JSON.stringify(next));
  };

  const commitListRows = (nextRows: unknown[]) => {
    setDraftJson(null);
    onChange(JSON.stringify(nextRows));
  };

  const prettyJsonValue = useMemo(() => {
    if (draftJson !== null && effectiveSource === "initial") return draftJson;
    if (effectiveSource === "live") {
      try {
        return JSON.stringify(liveValue, null, 2) ?? "";
      } catch {
        return String(liveValue);
      }
    }
    if (parsedState.parsed !== undefined && !parsedState.error) {
      try {
        return JSON.stringify(parsedState.parsed, null, 2);
      } catch {
        return variable.value;
      }
    }
    return variable.value;
  }, [draftJson, effectiveSource, liveValue, parsedState.error, parsedState.parsed, variable.value]);

  const jsonDraftState = useMemo(() => parseStructuredJson(prettyJsonValue), [prettyJsonValue]);
  const exprBase = `${EXPR_PREFIX[variable.kind]}.${variable.name}`;

  return (
    <div className={cn("flex min-h-0 flex-col bg-background", fullCanvas ? "h-full" : "rounded-lg border border-border")}>
      {/* Compact Data Sub-Toolbar */}
      <div className="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-border/70 px-4">
        <div className="flex min-w-0 items-center gap-2">
          <span className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">Data</span>
          {activeError && (
            <Badge variant="destructive" className="h-5 px-1.5 font-mono text-[10px] font-normal">
              Invalid JSON
            </Badge>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          {effectiveView === "structured" &&
            (searchOpen || rowFilter ? (
              <div className="relative">
                <Search className="pointer-events-none absolute top-2 left-2 size-3 text-muted-foreground" />
                <Input
                  autoFocus
                  aria-label={isList ? "Filter rows" : "Filter fields"}
                  placeholder={isList ? "Filter rows..." : "Filter fields..."}
                  value={rowFilter}
                  onChange={(e) => setRowFilter(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Escape") {
                      setRowFilter("");
                      setSearchOpen(false);
                    }
                  }}
                  onBlur={() => {
                    if (!rowFilter) setSearchOpen(false);
                  }}
                  className="h-7 w-40 bg-secondary/50 pr-6 pl-7 text-xs"
                />
                <button
                  type="button"
                  aria-label="Clear filter"
                  onClick={() => {
                    setRowFilter("");
                    setSearchOpen(false);
                  }}
                  className="absolute top-1.5 right-1.5 text-muted-foreground hover:text-foreground"
                >
                  <X className="size-3" />
                </button>
              </div>
            ) : (
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label={isList ? "Filter rows" : "Filter fields"}
                title={isList ? "Filter rows" : "Filter fields"}
                onClick={() => setSearchOpen(true)}
                className="size-7 text-muted-foreground hover:text-foreground"
              >
                <Search className="size-3.5" />
              </Button>
            ))}

          {hasLive && (
            <button
              type="button"
              onClick={() => setSourceMode((prev) => (prev === "live" ? "initial" : "live"))}
              title={effectiveSource === "live" ? "Viewing live storage (click for Initial)" : "View live browser storage"}
              className={cn(
                "inline-flex h-7 items-center gap-1.5 rounded-md border px-2 text-[11px] font-medium transition-colors",
                effectiveSource === "live"
                  ? "border-emerald-500/40 bg-emerald-500/12 text-emerald-600 dark:text-emerald-400"
                  : "border-border text-muted-foreground hover:bg-accent/60 hover:text-foreground",
              )}
            >
              <span className={cn("size-1.5 rounded-full", effectiveSource === "live" ? "bg-emerald-500" : "bg-muted-foreground/60")} />
              Live
            </button>
          )}

          <div className="inline-flex items-center rounded-md border border-border bg-secondary/40 p-0.5 text-[11px]">
            <button
              type="button"
              disabled={Boolean(activeError)}
              onClick={() => setViewMode("structured")}
              className={cn(
                "rounded px-2 py-0.5 transition-colors disabled:opacity-40",
                effectiveView === "structured" ? "bg-background font-medium text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {isList ? "Table" : "Fields"}
            </button>
            <button
              type="button"
              onClick={() => setViewMode("json")}
              className={cn(
                "rounded px-2 py-0.5 transition-colors",
                effectiveView === "json" ? "bg-background font-medium text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
              )}
            >
              JSON
            </button>
          </div>

          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label={`${variable.name} actions`}
                className="size-7 text-muted-foreground hover:text-foreground"
              >
                <MoreHorizontal className="size-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-44">
              {effectiveSource === "initial" && activeIsEmpty && structure && (
                <DropdownMenuItem
                  onClick={() => {
                    const next = isList ? [buildStructureTemplate(structure)] : buildStructureTemplate(structure);
                    setDraftJson(null);
                    onChange(JSON.stringify(next));
                  }}
                >
                  <Sparkles className="size-3.5" /> Populate template
                </DropdownMenuItem>
              )}
              <DropdownMenuItem onClick={() => copyText("json", prettyJsonValue || (isList ? "[]" : "{}"))}>
                {copiedKey === "json" ? <Check className="size-3.5 text-ring" /> : <Copy className="size-3.5" />}
                {copiedKey === "json" ? "Copied JSON" : "Copy JSON"}
              </DropdownMenuItem>
              {hasLive && (
                <DropdownMenuItem
                  onClick={() => {
                    writeProtoVar(projectId, variable.kind as "clientVariable" | "sessionVariable", variable.id, undefined, variable.value);
                    setSourceMode("initial");
                    setLiveRefreshTick((t) => t + 1);
                  }}
                >
                  <RotateCcw className="size-3.5" /> Reset live storage
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>

      {/* Main Data Canvas */}
      <div className="min-h-0 flex-1 overflow-auto">
        {effectiveView === "json" ? (
          <div className="flex h-full min-h-[16rem] flex-col gap-2 p-4">
            <textarea
              aria-label={`${variable.name} JSON value`}
              readOnly={isReadOnly}
              value={prettyJsonValue}
              placeholder={isList ? "[\n  {\n    \n  }\n]" : "{\n  \n}"}
              onChange={(e) => {
                const nextText = e.target.value;
                setDraftJson(nextText);
                if (!nextText.trim()) {
                  onChange("");
                  return;
                }
                const check = parseStructuredJson(nextText);
                if (!check.error) onChange(JSON.stringify(check.parsed));
              }}
              className={cn(
                "min-h-[14rem] w-full flex-1 rounded-md border bg-secondary/35 p-3 font-mono text-xs leading-relaxed text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                jsonDraftState.error ? "border-destructive" : "border-border",
              )}
            />
            <div className="flex items-center justify-between gap-2 text-xs">
              {jsonDraftState.error ? (
                <span className="inline-flex items-center gap-1.5 text-destructive">
                  <AlertCircle className="size-3.5" /> {jsonDraftState.error}
                </span>
              ) : (
                <span className="text-muted-foreground">
                  {isReadOnly ? "Live browser storage (read-only)." : "Valid JSON — changes sync automatically."}
                </span>
              )}
              {!isReadOnly && !jsonDraftState.error && prettyJsonValue.trim() && (
                <Button
                  type="button"
                  variant="outline"
                  size="xs"
                  className="h-7 px-2.5 text-xs"
                  onClick={() => {
                    const check = parseStructuredJson(prettyJsonValue);
                    if (!check.error && check.parsed !== undefined) {
                      setDraftJson(JSON.stringify(check.parsed, null, 2));
                    }
                  }}
                >
                  Format JSON
                </Button>
              )}
            </div>
          </div>
        ) : isList ? (
          <>
            {/* Supabase-style Edge-to-Edge Table Grid */}
            {fields.length > 0 || rows.every((r) => isPlainObject(r)) ? (
            <table className="w-full border-collapse text-left text-xs">
              <thead className="sticky top-0 z-10 border-b border-border bg-muted/75 backdrop-blur-xs">
                <tr>
                  <th className="w-11 border-r border-border/50 px-3 py-2 text-center font-mono text-[10px] font-medium text-muted-foreground">
                    #
                  </th>
                  {fields.map((col) => (
                    <th
                      key={col.name}
                      className={cn(
                        "border-r border-border/50 px-3 py-2 font-medium",
                        isNumericType(col.dataType) ? "min-w-[6.5rem]" : "min-w-[10.5rem]",
                      )}
                    >
                      <div className="flex items-center gap-1.5">
                        <span className="font-mono text-[11px] font-semibold text-foreground">{col.name}</span>
                        {col.dataType && (
                          <span className="font-mono text-[10px] font-normal text-muted-foreground">{col.dataType}</span>
                        )}
                      </div>
                    </th>
                  ))}
                  {!isReadOnly && <th className="w-10 px-2 py-2" aria-label="Row actions" />}
                </tr>
              </thead>
              <tbody className="divide-y divide-border/60">
                {filteredRows.length === 0 ? (
                  <tr>
                    <td colSpan={fields.length + (isReadOnly ? 1 : 2)} className="px-4 py-10 text-center text-xs text-muted-foreground">
                      {filterNeedle ? "No rows match your filter." : "No items in this list yet. Click + Add row to create one."}
                    </td>
                  </tr>
                ) : (
                  filteredRows.map(({ row, idx }) => {
                    const record = isPlainObject(row) ? row : {};
                    return (
                      <tr key={idx} className="group/row transition-colors hover:bg-muted/30">
                        <td className="border-r border-border/40 px-3 py-1.5 text-center font-mono text-[11px] tabular-nums text-muted-foreground">
                          {idx + 1}
                        </td>
                        {fields.map((col) => (
                          <td key={col.name} className="max-w-[18rem] border-r border-border/40 px-2 py-1">
                            <EditableCell
                              readOnly={isReadOnly}
                              dataType={col.dataType}
                              value={record[col.name]}
                              label={`${variable.name}[${idx}].${col.name}`}
                              onCommit={(nextVal) => {
                                const nextRows = [...rows];
                                const updated = { ...record };
                                if (nextVal === undefined) delete updated[col.name];
                                else updated[col.name] = nextVal;
                                nextRows[idx] = updated;
                                commitListRows(nextRows);
                              }}
                            />
                          </td>
                        ))}
                        {!isReadOnly && (
                          <td className="px-1.5 py-1 text-center">
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon-xs"
                              className="size-6 text-muted-foreground opacity-0 transition-opacity hover:text-destructive group-hover/row:opacity-100 focus-visible:opacity-100"
                              aria-label={`Remove row ${idx + 1}`}
                              onClick={() => commitListRows(rows.filter((_, i) => i !== idx))}
                            >
                              <Trash2 className="size-3" />
                            </Button>
                          </td>
                        )}
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          ) : (
            <table className="w-full border-collapse text-left text-xs">
              <thead className="sticky top-0 z-10 border-b border-border bg-muted/75">
                <tr>
                  <th className="w-11 border-r border-border/50 px-3 py-2 text-center font-mono text-[10px] font-medium text-muted-foreground">
                    #
                  </th>
                  <th className="px-3 py-2 font-mono text-[11px] font-semibold">Value</th>
                  {!isReadOnly && <th className="w-10 px-2 py-2" />}
                </tr>
              </thead>
              <tbody className="divide-y divide-border/60">
                {filteredRows.map(({ row, idx }) => (
                  <tr key={idx} className="group/row hover:bg-muted/30">
                    <td className="border-r border-border/40 px-3 py-1.5 text-center font-mono text-[11px] tabular-nums text-muted-foreground">
                      {idx + 1}
                    </td>
                    <td className="px-2 py-1">
                      <EditableCell
                        readOnly={isReadOnly}
                        value={row}
                        label={`${variable.name}[${idx}]`}
                        onCommit={(nextVal) => {
                          const nextRows = [...rows];
                          nextRows[idx] = nextVal ?? "";
                          commitListRows(nextRows);
                        }}
                      />
                    </td>
                    {!isReadOnly && (
                      <td className="px-1.5 py-1 text-center">
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-xs"
                          className="size-6 text-muted-foreground opacity-0 transition-opacity hover:text-destructive group-hover/row:opacity-100"
                          aria-label={`Remove item ${idx + 1}`}
                          onClick={() => commitListRows(rows.filter((_, i) => i !== idx))}
                        >
                          <Trash2 className="size-3" />
                        </Button>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          {!isReadOnly && (
            <div className="border-t border-border/60 px-3 py-1.5">
              <button
                type="button"
                onClick={() => {
                  const nextItem = fields.length > 0 ? buildStructureTemplate(structure) : "";
                  commitListRows([...rows, nextItem]);
                }}
                className="inline-flex items-center gap-1.5 rounded px-2 py-1 text-xs font-medium text-muted-foreground transition-colors hover:bg-accent/60 hover:text-foreground"
              >
                <Plus className="size-3.5" /> Add row
              </button>
            </div>
          )}
        </>
        ) : (
          /* DevTools / Notion-style Clean Property Fields Table */
          <div className="divide-y divide-border/60">
            {filteredFields.length === 0 ? (
              <div className="px-4 py-10 text-center text-xs text-muted-foreground">
                {filterNeedle
                  ? "No fields match your filter."
                  : "No fields defined. Click the Type badge above to assign a Structure, or switch to JSON."}
              </div>
            ) : (
              filteredFields.map((field) => {
                const path = `${exprBase}.${field.name}`;
                const copyId = `field:${field.name}`;
                return (
                  <div
                    key={field.name}
                    className="group/field grid gap-2 px-4 py-2 transition-colors hover:bg-muted/25 sm:grid-cols-[minmax(11rem,16rem)_minmax(0,1fr)_auto] sm:items-center"
                  >
                    <div className="flex min-w-0 items-center gap-2">
                      <span className="truncate font-mono text-xs font-medium text-foreground" title={field.name}>
                        {field.name}
                      </span>
                      {field.dataType && (
                        <span className="shrink-0 font-mono text-[10px] text-muted-foreground">{field.dataType}</span>
                      )}
                    </div>
                    <div className="min-w-0">
                      <EditableCell
                        multiline
                        readOnly={isReadOnly}
                        dataType={field.dataType}
                        value={objectRecord[field.name]}
                        label={`${variable.name}.${field.name}`}
                        onCommit={(nextVal) => commitObjectField(field.name, nextVal)}
                      />
                    </div>
                    <button
                      type="button"
                      aria-label={`Copy ${path}`}
                      title={`Copy ${path}`}
                      onClick={() => copyText(copyId, path)}
                      className="hidden size-7 shrink-0 place-items-center rounded text-muted-foreground opacity-0 transition-opacity hover:bg-accent hover:text-foreground group-hover/field:opacity-100 focus-visible:opacity-100 sm:grid"
                    >
                      {copiedKey === copyId ? <Check className="size-3.5 text-ring" /> : <Copy className="size-3" />}
                    </button>
                  </div>
                );
              })
            )}
          </div>
        )}
      </div>
    </div>
  );
}
