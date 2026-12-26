import { useEffect, useMemo, useState } from "react";
import {
  CircleAlert,
  Database,
  History,
  Loader2,
  Lock,
  Play,
  RefreshCw,
  Trash2,
  TriangleAlert,
  Unlock,
} from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@/components/ui/resizable";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { SqlQueryElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { linkedDatabaseProjects } from "@/domain/sharing";
import { buildSqlCatalog, inferQuerySchema } from "@/domain/sql-autocomplete";
import { classifyDuration, formatDurationMs } from "@/domain/profiler";
import { detectDestructiveSql } from "@/domain/sql-query";
import { useProjectsStore } from "@/store/projects-store";
import { useQueryStore } from "@/store/query-store";
import { SqlCodeEditor } from "./SqlCodeEditor";
import { SqlResultGrid } from "./SqlResultGrid";

type BottomTab = "results" | "messages" | "history";

export function SqlQueryEditor({ project, element }: { project: Project; element: SqlQueryElement }) {
  const projects = useProjectsStore((state) => state.projects);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const result = useQueryStore((state) => state.results[element.id]);
  const isRunning = useQueryStore((state) => Boolean(state.running[element.id]));
  const history = useQueryStore((state) => state.history);
  const historyProjectId = useQueryStore((state) => state.historyProjectId);
  const historyLoading = useQueryStore((state) => state.historyLoading);
  const historyError = useQueryStore((state) => state.historyError);
  const runQuery = useQueryStore((state) => state.runQuery);
  const loadHistory = useQueryStore((state) => state.loadHistory);
  const clearHistory = useQueryStore((state) => state.clearHistory);

  const [bottomTab, setBottomTab] = useState<BottomTab>("results");
  const [maxRows, setMaxRows] = useState(500);
  const [hasSelection, setHasSelection] = useState(false);
  const [selectedSql, setSelectedSql] = useState("");
  const [pendingConfirm, setPendingConfirm] = useState<{ sql: string; reasons: string[] } | null>(null);

  const targetProject = useMemo(
    () => (project.database ? project : (linkedDatabaseProjects(project, projects)[0] ?? null)),
    [project, projects],
  );
  const engine = targetProject?.database?.engine ?? "";
  const catalog = useMemo(() => buildSqlCatalog(targetProject ?? project), [targetProject, project]);
  const activeSchema = useMemo(
    () => inferQuerySchema(element.sql, catalog) ?? element.schema ?? "",
    [element.sql, catalog, element.schema],
  );
  const readOnly = element.readOnly !== false;

  const targetProjectId = targetProject?.id ?? "";
  const hasTargetDb = Boolean(targetProject?.database);

  useEffect(() => {
    if (bottomTab === "history" && hasTargetDb && targetProjectId && historyProjectId !== targetProjectId) {
      void loadHistory(targetProjectId);
    }
  }, [bottomTab, hasTargetDb, targetProjectId, historyProjectId, loadHistory]);

  const execute = async (sqlText: string, forceReadOnly?: boolean, confirmDestructive = false) => {
    const trimmed = sqlText.trim();
    if (!trimmed || !targetProject?.database || isRunning) return;
    const effectiveReadOnly = forceReadOnly ?? readOnly;

    if (!effectiveReadOnly && !confirmDestructive) {
      const reasons = detectDestructiveSql(trimmed);
      if (reasons.length > 0) {
        setPendingConfirm({ sql: trimmed, reasons });
        return;
      }
    }

    const runSchema = inferQuerySchema(trimmed, catalog) ?? (activeSchema || undefined);
    const res = await runQuery(element.id, targetProject.id, {
      sql: trimmed,
      schema: runSchema,
      readOnly: effectiveReadOnly,
      maxRows,
      confirmDestructive,
    });

    if (!res.ok && res.confirmationRequired) {
      setPendingConfirm({
        sql: trimmed,
        reasons: res.reasons ?? ["Destructive SQL statement"],
      });
      return;
    }

    if (res.ok && res.result.ok && res.result.columns.length > 0) {
      setBottomTab("results");
    } else {
      setBottomTab("messages");
    }
  };

  const runCurrent = (overrideSql?: string) => {
    const target = overrideSql ?? (hasSelection && selectedSql.trim() ? selectedSql : element.sql);
    void execute(target);
  };

  if (!targetProject?.database) {
    return (
      <div className="flex h-full items-center justify-center p-6 text-center">
        <div className="max-w-sm space-y-2">
          <div className="mx-auto flex size-10 items-center justify-center rounded-lg border bg-muted/40 text-muted-foreground">
            <Database className="size-5" />
          </div>
          <p className="font-medium">No database connection configured</p>
          <p className="text-xs text-muted-foreground">
            Configure a database connection or import tables from a Database project to run SQL queries.
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b bg-muted/20 px-3 py-1.5">
        <Button
          type="button"
          size="sm"
          disabled={isRunning || !element.sql.trim()}
          onClick={() => runCurrent()}
          className="h-7 rounded-sm bg-emerald-600 px-3 text-xs font-semibold text-white hover:bg-emerald-700"
        >
          {isRunning ? <Loader2 className="size-3.5 animate-spin" /> : <Play className="size-3.5" />}
          {hasSelection ? "Run Selection" : "Run"}
        </Button>

        <Button
          type="button"
          variant={readOnly ? "outline" : "secondary"}
          size="sm"
          onClick={() =>
            updateElement<SqlQueryElement>(project.id, element.id, (curr) => ({
              ...curr,
              readOnly: !readOnly,
            }))
          }
          className="h-7 px-2.5 text-xs"
          title={readOnly ? "Read-only transaction enforced (click to allow writes)" : "Read-write enabled (click to lock read-only)"}
        >
          {readOnly ? <Lock className="size-3.5 text-emerald-600 dark:text-emerald-400" /> : <Unlock className="size-3.5 text-amber-600 dark:text-amber-400" />}
          {readOnly ? "Read-Only" : "Read-Write"}
        </Button>

        <Select value={String(maxRows)} onValueChange={(val) => setMaxRows(Number(val))}>
          <SelectTrigger size="sm" className="h-7 w-28 text-xs" aria-label="Row limit">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="100" className="text-xs">Limit 100</SelectItem>
            <SelectItem value="500" className="text-xs">Limit 500</SelectItem>
            <SelectItem value="1000" className="text-xs">Limit 1000</SelectItem>
          </SelectContent>
        </Select>

        {targetProject.id !== project.id && (
          <Badge variant="secondary" className="ml-auto text-[11px]">
            {targetProject.name}
          </Badge>
        )}
        <Badge
          variant="outline"
          className={`${targetProject.id === project.id ? "ml-auto " : ""}font-mono text-[11px] uppercase`}
        >
          {engine}
        </Badge>
      </div>

      <ResizablePanelGroup orientation="vertical" className="min-h-0 flex-1">
        <ResizablePanel defaultSize="48%" minSize="20%">
          <SqlCodeEditor
            value={element.sql}
            project={targetProject}
            defaultSchema={activeSchema || undefined}
            onChange={(nextSql) =>
              updateElement<SqlQueryElement>(project.id, element.id, (curr) => ({
                ...curr,
                sql: nextSql,
              }))
            }
            onRun={(sqlToRun) => runCurrent(sqlToRun)}
            onSelectionChange={(hasSel, text) => {
              setHasSelection(hasSel);
              setSelectedSql(text);
            }}
          />
        </ResizablePanel>

        <ResizableHandle />

        <ResizablePanel defaultSize="52%" minSize="20%">
          <div className="flex h-full min-h-0 flex-col">
            <div className="flex items-center gap-1 border-b bg-muted/30 px-2 py-1" role="tablist">
              <button
                type="button"
                role="tab"
                aria-selected={bottomTab === "results"}
                onClick={() => setBottomTab("results")}
                className={`rounded px-2.5 py-1 text-xs font-medium ${
                  bottomTab === "results" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground"
                }`}
              >
                Results{result?.columns.length ? ` (${result.rows.length})` : ""}
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={bottomTab === "messages"}
                onClick={() => setBottomTab("messages")}
                className={`rounded px-2.5 py-1 text-xs font-medium ${
                  bottomTab === "messages" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground"
                }`}
              >
                Messages
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={bottomTab === "history"}
                onClick={() => setBottomTab("history")}
                className={`flex items-center gap-1 rounded px-2.5 py-1 text-xs font-medium ${
                  bottomTab === "history" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <History className="size-3" /> History ({history.length})
              </button>
              {result && (() => {
                const sev = classifyDuration(result.durationMs);
                const slowLabel = sev === "critical" ? " · Critical slow" : sev === "warn" ? " · Slow query" : "";
                return (
                  <span
                    className={`ml-auto inline-flex items-center gap-1 rounded border px-2 py-0.5 font-mono text-[11px] ${
                      sev === "critical"
                        ? "border-destructive/40 bg-destructive/10 text-destructive"
                        : sev === "warn"
                          ? "border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-300"
                          : "bg-background text-muted-foreground"
                    }`}
                  >
                    {formatDurationMs(result.durationMs)}{slowLabel}
                  </span>
                );
              })()}
            </div>

            <div className="min-h-0 flex-1 overflow-auto">
              {bottomTab === "results" && (
                result ? (
                  result.ok ? (
                    <SqlResultGrid result={result} queryName={element.name} />
                  ) : (
                    <div role="alert" className="flex items-start gap-2 p-4 text-xs text-destructive">
                      <CircleAlert className="mt-0.5 size-4 shrink-0" />
                      <span className="font-mono whitespace-pre-wrap">{result.message}</span>
                    </div>
                  )
                ) : (
                  <div className="flex h-full items-center justify-center p-4 text-xs text-muted-foreground">
                    Run a query (Ctrl+Enter) to view results here.
                  </div>
                )
              )}

              {bottomTab === "messages" && (
                result ? (
                  <div className="space-y-2 p-4 text-xs">
                    <p className={result.ok ? "font-medium text-foreground" : "flex items-start gap-2 font-mono text-destructive"}>
                      {!result.ok && <CircleAlert className="mt-0.5 size-4 shrink-0" />}
                      <span>{result.message}</span>
                    </p>
                    <p className="font-mono text-muted-foreground">
                      Duration: {result.durationMs} ms
                      {result.commandTag ? ` · Tag: ${result.commandTag}` : ""}
                      {result.rowsAffected > 0 ? ` · Rows affected: ${result.rowsAffected}` : ""}
                    </p>
                  </div>
                ) : (
                  <div className="p-4 text-xs text-muted-foreground">No execution messages yet.</div>
                )
              )}

              {bottomTab === "history" && (
                <div className="space-y-2 p-3 text-xs">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-muted-foreground">Recent queries for {targetProject.name}</span>
                    <div className="flex items-center gap-1">
                      <Button
                        type="button"
                        variant="ghost"
                        size="xs"
                        disabled={historyLoading}
                        onClick={() => void loadHistory(targetProject.id)}
                      >
                        {historyLoading ? <Loader2 className="size-3 animate-spin" /> : <RefreshCw className="size-3" />}
                        Refresh
                      </Button>
                      {history.length > 0 && (
                        <Button
                          type="button"
                          variant="ghost"
                          size="xs"
                          onClick={() => void clearHistory(targetProject.id)}
                        >
                          <Trash2 className="size-3" /> Clear
                        </Button>
                      )}
                    </div>
                  </div>
                  {historyError && (
                    <p role="alert" className="text-destructive">{historyError}</p>
                  )}
                  {historyLoading && history.length === 0 ? (
                    <PanelListSkeleton rows={3} label="Loading query history..." />
                  ) : !historyLoading && history.length === 0 ? (
                    <p className="py-4 text-center text-muted-foreground">No query history yet.</p>
                  ) : (
                    <ul className="space-y-1.5">
                      {history.map((item) => (
                        <li key={item.id} className="rounded border p-2">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <Badge variant={item.status === "ok" ? "secondary" : "destructive"}>
                              {item.status}
                            </Badge>
                            {item.readOnly && <Badge variant="outline">RO</Badge>}
                            {item.schema && <span className="font-mono text-muted-foreground">{item.schema}</span>}
                            <span
                              className={`font-mono ${
                                classifyDuration(item.durationMs) === "critical"
                                  ? "font-semibold text-destructive"
                                  : classifyDuration(item.durationMs) === "warn"
                                    ? "font-semibold text-amber-700 dark:text-amber-300"
                                    : "text-muted-foreground"
                              }`}
                            >
                              {formatDurationMs(item.durationMs)} · {item.rowCount} rows
                            </span>
                            {classifyDuration(item.durationMs) !== "fast" && classifyDuration(item.durationMs) !== "moderate" && (
                              <Badge variant={classifyDuration(item.durationMs) === "critical" ? "destructive" : "outline"} className="text-[10px]">
                                Slow
                              </Badge>
                            )}
                            <span className="ml-auto text-muted-foreground">
                              {item.executedBy} · {new Date(item.createdAt).toLocaleString()}
                            </span>
                            <Button
                              type="button"
                              variant="outline"
                              size="xs"
                              onClick={() => {
                                updateElement<SqlQueryElement>(project.id, element.id, (curr) => ({
                                  ...curr,
                                  sql: item.sql,
                                  schema: item.schema ?? curr.schema,
                                }));
                              }}
                            >
                              Load
                            </Button>
                          </div>
                          <pre className="mt-1.5 max-h-20 overflow-auto rounded bg-muted/40 p-1.5 font-mono text-[11px] whitespace-pre-wrap">
                            {item.sql}
                          </pre>
                          {item.errorMessage && (
                            <p className="mt-1 font-mono text-[11px] text-destructive">{item.errorMessage}</p>
                          )}
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              )}
            </div>
          </div>
        </ResizablePanel>
      </ResizablePanelGroup>

      {pendingConfirm && (
        <Dialog open onOpenChange={(open) => !open && setPendingConfirm(null)}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <TriangleAlert className="size-4 text-destructive" />
                Confirm Potentially Destructive SQL
              </DialogTitle>
              <DialogDescription>
                Read-Write mode is active and this SQL statement may modify or delete data or schema objects.
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-2 text-xs">
              <ul className="list-disc space-y-1 pl-4 text-destructive">
                {pendingConfirm.reasons.map((reason) => (
                  <li key={reason}>{reason}</li>
                ))}
              </ul>
              <pre className="max-h-36 overflow-auto rounded border bg-muted p-2 font-mono text-[11px] whitespace-pre-wrap">
                {pendingConfirm.sql}
              </pre>
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setPendingConfirm(null)}>
                Cancel
              </Button>
              <Button
                type="button"
                variant="destructive"
                onClick={() => {
                  const sqlToRun = pendingConfirm.sql;
                  setPendingConfirm(null);
                  void execute(sqlToRun, false, true);
                }}
              >
                Execute Anyway
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </div>
  );
}
