import { useCallback, useEffect, useMemo, useState } from "react";
import {
  AlertCircle,
  CheckCircle2,
  Play,
  RefreshCw,
  Rocket,
  RotateCw,
  ScrollText,
  Square,
  Terminal,
  Trash2,
  X,
} from "lucide-react";
import { getIdeMakefileApi } from "@/features/ide/api/ide-api";
import { getIdePreviewLogsApi } from "@/features/ide/api/ide-workloads-api";
import { InlineStatusSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { IdeVerifyTab } from "@/features/ide/IdeVerifyTab";
import { useVisibilityPoll } from "@/lib/use-visibility-poll";
import type {
  IdeJobDetail,
  IdeJobRecord,
  IdeLSPDiagnostic,
  IdeMakefileTarget,
  IdeWorkspaceSnapshot,
} from "@/features/ide/domain/ide";

interface IdeJobsPanelProps {
  projectId?: string;
  revision?: number;
  jobs: IdeJobRecord[];
  activeJob: IdeJobDetail | null;
  diagnostics: IdeLSPDiagnostic[];
  workspace?: IdeWorkspaceSnapshot | null;
  workspaceError?: string;
  selectedComponent?: string;
  onSelectComponent?: (componentId: string) => void;
  startingJob?: boolean;
  taskError?: string;
  onClearTaskError?: () => void;
  onStartTask?: (taskId: string) => void;
  onSelectJob: (jobId: string) => void;
  onCancelJob: (jobId: string) => void;
  onEvictCache: () => void;
  onPublished?: () => void;
  onSelectDiagnostic: (path: string, line: number) => void;
  onClose: () => void;
}

export function IdeJobsPanel({
  projectId = "",
  revision = 0,
  jobs,
  activeJob,
  diagnostics,
  workspace = null,
  workspaceError = "",
  selectedComponent = "",
  onSelectComponent,
  startingJob = false,
  taskError = "",
  onClearTaskError,
  onStartTask,
  onSelectJob,
  onCancelJob,
  onEvictCache,
  onPublished,
  onSelectDiagnostic,
  onClose,
}: IdeJobsPanelProps) {
  const [tab, setTab] = useState<"problems" | "tasks" | "logs" | "verify">("tasks");
  const [makeTargets, setMakeTargets] = useState<IdeMakefileTarget[]>([]);
  const [targetsLoading, setTargetsLoading] = useState(false);
  const [targetsError, setTargetsError] = useState("");
  const [targetsSelectionRequired, setTargetsSelectionRequired] = useState(false);
  const [targetsReason, setTargetsReason] = useState("");
  const [targetFilter, setTargetFilter] = useState("");
  const [clearedJobId, setClearedJobId] = useState<string | null>(null);
  const [previewLogs, setPreviewLogs] = useState("");
  const [logsLoading, setLogsLoading] = useState(false);
  const [logsCleared, setLogsCleared] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    let cancelled = false;
    if (!projectId) {
      void Promise.resolve().then(() => {
        if (cancelled) return;
        setMakeTargets([]);
        setTargetsLoading(false);
        setTargetsError("");
        setTargetsSelectionRequired(false);
        setTargetsReason("");
      });
      return () => {
        cancelled = true;
        controller.abort();
      };
    }
    void Promise.resolve().then(() => {
      if (cancelled) return;
      setMakeTargets([]);
      setTargetsError("");
      setTargetsSelectionRequired(false);
      setTargetsReason("");
      setTargetsLoading(true);
      return getIdeMakefileApi(projectId, controller.signal, {
        component: selectedComponent || undefined,
        revision: revision || undefined,
      })
        .then((res) => {
          if (cancelled || controller.signal.aborted) return;
          if (!res.ok) {
            setMakeTargets([]);
            setTargetsError(res.message || "Failed to discover Makefile targets.");
            return;
          }
          setMakeTargets(res.data.targets ?? []);
          setTargetsSelectionRequired(Boolean(res.data.selectionRequired));
          setTargetsReason(res.data.reason ?? "");
        })
        .finally(() => {
          if (!cancelled && !controller.signal.aborted) setTargetsLoading(false);
        });
    });
    return () => {
      cancelled = true;
      controller.abort();
    };
  }, [projectId, revision, selectedComponent]);

  const loadLogs = useCallback(async (signal?: AbortSignal) => {
    if (!projectId) return;
    setLogsLoading(true);
    const res = await getIdePreviewLogsApi(projectId, 0, signal);
    if (signal?.aborted) return;
    setLogsLoading(false);
    if (res.ok) {
      setPreviewLogs(res.data.logs);
      setLogsCleared(false);
    }
  }, [projectId]);

  useEffect(() => {
    if (tab !== "logs" || !projectId) return;
    const ac = new AbortController();
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadLogs(ac.signal);
    });
    return () => {
      cancelled = true;
      ac.abort();
    };
  }, [tab, projectId, loadLogs]);

  useVisibilityPoll(loadLogs, 5000, tab === "logs" && Boolean(projectId));

  const scopedTargets = useMemo(() => (projectId ? makeTargets : []), [projectId, makeTargets]);

  const filteredTargets = useMemo(() => {
    const q = targetFilter.trim().toLowerCase();
    if (!q) return scopedTargets;
    return scopedTargets.filter(
      (t) =>
        t.name.toLowerCase().includes(q) ||
        t.description?.toLowerCase().includes(q) ||
        t.category?.toLowerCase().includes(q),
    );
  }, [scopedTargets, targetFilter]);

  const workspaceComponents = useMemo(() => workspace?.project.components ?? [], [workspace]);
  const selectedComponentEntry = workspaceComponents.find((c) => c.id === selectedComponent) ?? null;
  const instructionFiles = workspace?.instructions.agents ?? [];
  const repoSkills = workspace?.instructions.repoSkills ?? [];

  const runTarget = (name: string) => {
    setClearedJobId(null);
    onStartTask?.(`make:${name}`);
  };

  const showTaskOutput = activeJob && activeJob.job.id !== clearedJobId;

  return (
    <section
      aria-label="Execution and diagnostics panel"
      className="flex h-64 shrink-0 flex-col border-t border-border bg-card"
    >
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-3 py-1.5">
        <div className="flex items-center gap-1">
          <Button
            type="button"
            size="xs"
            variant={tab === "problems" ? "secondary" : "ghost"}
            onClick={() => setTab("problems")}
          >
            <AlertCircle className="size-3" /> Problems ({diagnostics.length})
          </Button>
          <Button
            type="button"
            size="xs"
            variant={tab === "tasks" ? "secondary" : "ghost"}
            onClick={() => setTab("tasks")}
          >
            <Terminal className="size-3" /> {makeTargets.length > 0 ? `Tasks (${makeTargets.length})` : "Tasks"}
          </Button>
          <Button
            type="button"
            size="xs"
            variant={tab === "logs" ? "secondary" : "ghost"}
            onClick={() => setTab("logs")}
          >
            <ScrollText className="size-3" /> Logs
          </Button>
          {projectId && (
            <Button
              type="button"
              size="xs"
              variant={tab === "verify" ? "secondary" : "ghost"}
              onClick={() => setTab("verify")}
            >
              <Rocket className="size-3" /> Verify &amp; Publish
            </Button>
          )}
        </div>

        <div className="flex items-center gap-1.5">
          <Button
            type="button"
            size="xs"
            variant="ghost"
            onClick={onEvictCache}
            title="Evict disposable per-project caches"
          >
            <Trash2 className="size-3" /> Clear Cache
          </Button>
          <Button type="button" size="icon-xs" variant="ghost" aria-label="Close bottom panel" onClick={onClose}>
            <X className="size-3.5" />
          </Button>
        </div>
      </div>

      {tab === "problems" && (
        <div className="flex-1 overflow-y-auto p-2">
          {diagnostics.length === 0 ? (
            <div className="flex items-center gap-2 px-2 py-3 text-xs text-muted-foreground">
              <CheckCircle2 className="size-4 text-emerald-500" />
              <span>No diagnostics reported for the active file.</span>
            </div>
          ) : (
            <div className="space-y-1">
              {diagnostics.map((d, i) => (
                <button
                  key={`${d.path}:${d.line}:${d.col}:${i}`}
                  type="button"
                  onClick={() => onSelectDiagnostic(d.path, d.line + 1)}
                  className="flex w-full items-start justify-between gap-2 rounded px-2 py-1 text-left text-xs hover:bg-accent/50"
                >
                  <div className="min-w-0">
                    <Badge variant={d.severity === "error" ? "destructive" : "secondary"} className="mr-1.5 text-[10px]">
                      {d.severity}
                    </Badge>
                    <span className="text-foreground">{d.message}</span>
                  </div>
                  <span className="shrink-0 font-mono text-[11px] text-muted-foreground">
                    {d.path}:{d.line + 1}:{d.col + 1}
                  </span>
                </button>
              ))}
            </div>
          )}
        </div>
      )}

      {tab === "tasks" && (
        <div className="flex min-h-0 flex-1 overflow-hidden">
          <div className="flex w-64 shrink-0 flex-col border-r border-border">
            {(workspaceComponents.length > 0 || workspaceError) && (
              <div className="space-y-1 border-b border-border p-1.5 text-[11px]">
                {workspaceError ? (
                  <p role="alert" className="text-destructive">{workspaceError}</p>
                ) : (
                  <>
                    <label className="block text-[10px] font-medium tracking-wider text-muted-foreground uppercase" htmlFor="ide-component-select">
                      Component
                    </label>
                    <select
                      id="ide-component-select"
                      aria-label="Select project component"
                      value={selectedComponent}
                      onChange={(e) => onSelectComponent?.(e.target.value)}
                      className="w-full rounded border border-border bg-background px-2 py-1 font-mono text-[11px] text-foreground outline-none focus:border-ring"
                    >
                      <option value="">Auto{workspaceComponents.length > 1 ? " (select required)" : ""}</option>
                      {workspaceComponents.map((c) => (
                        <option key={c.id} value={c.id}>
                          {c.id} · {c.language}{c.kind !== "unknown" ? ` · ${c.kind}` : ""}
                        </option>
                      ))}
                    </select>
                    {selectedComponentEntry && (
                      <p className="truncate font-mono text-[10px] text-muted-foreground" title={selectedComponentEntry.manifest}>
                        {selectedComponentEntry.manifest}{selectedComponentEntry.lockfile ? ` · lock ${selectedComponentEntry.lockfile}` : ""}
                      </p>
                    )}
                    {workspaceComponents.length > 1 && !selectedComponent && (
                      <p className="text-[10px] text-amber-700 dark:text-amber-300">Multiple components: select one before running tasks or LSP.</p>
                    )}
                    {(instructionFiles.length > 0 || repoSkills.length > 0) && (
                      <p className="truncate text-[10px] text-muted-foreground" title={[...instructionFiles.map((f) => f.path), ...repoSkills.map((s) => s.path)].join("\n")}>
                        Rules: {[...instructionFiles.map((f) => f.path), ...repoSkills.map((s) => s.path)].join(", ")}
                      </p>
                    )}
                    {(workspace?.instructions.conflicts?.length ?? 0) > 0 && (
                      <p className="text-[10px] text-amber-700 dark:text-amber-300">{workspace?.instructions.conflicts?.join("; ")}</p>
                    )}
                  </>
                )}
              </div>
            )}
            {makeTargets.length > 0 && (
              <div className="border-b border-border p-1.5">
                <input
                  type="text"
                  value={targetFilter}
                  onChange={(e) => setTargetFilter(e.target.value)}
                  placeholder="Filter targets..."
                  aria-label="Filter Makefile targets"
                  className="w-full rounded border border-border bg-background px-2 py-1 font-mono text-[11px] text-foreground outline-none focus:border-ring"
                />
              </div>
            )}
            <div className="flex-1 overflow-y-auto p-1.5">
              {targetsLoading && makeTargets.length === 0 ? (
                <div className="px-2 py-2">
                  <InlineStatusSkeleton label="Loading Makefile targets..." />
                </div>
              ) : targetsError ? (
                <p role="alert" className="px-2 py-3 text-xs text-destructive">{targetsError}</p>
              ) : targetsSelectionRequired ? (
                <p role="status" className="px-2 py-3 text-xs text-muted-foreground">
                  {targetsReason || "Multiple components have Makefiles. Select a component above to list its targets."}
                </p>
              ) : makeTargets.length === 0 ? (
                <p className="px-2 py-3 text-xs text-muted-foreground">
                  {targetsReason || "Add a Makefile in project root or the selected component directory to run tasks (e.g. build, lint, test)."}
                </p>
              ) : filteredTargets.length === 0 ? (
                <p className="px-2 py-3 text-xs text-muted-foreground">No matching targets.</p>
              ) : (
                <div className="space-y-1">
                  {filteredTargets.map((t) => {
                    const taskId = `make:${t.name}`;
                    const latest = jobs.find((j) => j.taskId === taskId);
                    const selected = activeJob?.job.taskId === taskId;
                    return (
                      <div
                        key={t.name}
                        className={`flex items-center justify-between gap-1 rounded px-2 py-1.5 text-xs ${
                          selected ? "bg-accent text-foreground" : "hover:bg-accent/50"
                        }`}
                      >
                        <button
                          type="button"
                          onClick={() => {
                            setClearedJobId(null);
                            if (latest) {
                              onSelectJob(latest.id);
                            } else {
                              runTarget(t.name);
                            }
                          }}
                          className="min-w-0 flex-1 text-left"
                        >
                          <div className="flex items-center gap-1.5 font-mono">
                            <span className="truncate font-medium">{t.name}</span>
                            {latest && (
                              <Badge
                                variant={
                                  latest.status === "succeeded"
                                    ? "secondary"
                                    : latest.status === "running"
                                      ? "outline"
                                      : "destructive"
                                }
                                className="text-[10px]"
                              >
                                {latest.status}
                              </Badge>
                            )}
                          </div>
                          {t.description && (
                            <p className="mt-0.5 truncate text-[10px] text-muted-foreground">{t.description}</p>
                          )}
                        </button>
                        <Button
                          type="button"
                          size="icon-xs"
                          variant="ghost"
                          aria-label={`Run make ${t.name}`}
                          title={`Run make ${t.name}`}
                          disabled={startingJob || !onStartTask}
                          onClick={() => runTarget(t.name)}
                        >
                          <Play className="size-3" />
                        </Button>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          </div>

          <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
            {taskError && (
              <div
                role="alert"
                className="flex items-center justify-between gap-2 border-b border-destructive/40 bg-destructive/10 px-3 py-1.5 text-[11px] text-destructive"
              >
                <span className="truncate">{taskError}</span>
                {onClearTaskError && (
                  <Button type="button" size="xs" variant="ghost" onClick={onClearTaskError}>
                    Dismiss
                  </Button>
                )}
              </div>
            )}
            {showTaskOutput && (
              <div className="flex items-center justify-between gap-2 border-b border-border bg-background/50 px-3 py-1 text-[11px] text-muted-foreground">
                <div className="flex min-w-0 items-center gap-2 font-mono">
                  <span className="truncate">
                    $ {activeJob.job.tool} {activeJob.job.args.join(" ")}
                  </span>
                  <Badge
                    variant={
                      activeJob.job.status === "succeeded"
                        ? "secondary"
                        : activeJob.job.status === "running"
                          ? "outline"
                          : "destructive"
                    }
                    className="text-[10px]"
                  >
                    {activeJob.job.status}
                  </Badge>
                  <span>exit {activeJob.job.exitCode}</span>
                </div>
                <div className="flex items-center gap-1">
                  {activeJob.job.status === "running" ? (
                    <Button type="button" size="xs" variant="destructive" onClick={() => onCancelJob(activeJob.job.id)}>
                      <Square className="size-3" /> Cancel
                    </Button>
                  ) : (
                    <Button
                      type="button"
                      size="xs"
                      variant="ghost"
                      disabled={startingJob || !onStartTask}
                      onClick={() => {
                        setClearedJobId(null);
                        onStartTask?.(activeJob.job.taskId);
                      }}
                    >
                      <RotateCw className="size-3" /> Re-run
                    </Button>
                  )}
                  <Button type="button" size="xs" variant="ghost" onClick={() => setClearedJobId(activeJob.job.id)}>
                    Clear
                  </Button>
                </div>
              </div>
            )}
            <pre className="flex-1 overflow-auto bg-background p-2.5 font-mono text-[11px] leading-relaxed text-foreground">
              {showTaskOutput
                ? activeJob.output || (activeJob.done ? "(no output)" : "Running in strict OS sandbox...")
                : "Click a Makefile target on the left (or its Run button) to execute and stream its output here."}
            </pre>
          </div>
        </div>
      )}

      {tab === "logs" && (
        <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
          <div className="flex items-center justify-between gap-2 border-b border-border bg-background/50 px-3 py-1 text-[11px] text-muted-foreground">
            <span>Preview runtime &amp; command logs</span>
            <div className="flex items-center gap-1">
              <Button type="button" size="xs" variant="ghost" onClick={() => void loadLogs()}>
                <RefreshCw className="size-3" /> Refresh
              </Button>
              <Button type="button" size="xs" variant="ghost" onClick={() => setLogsCleared(true)}>
                Clear
              </Button>
            </div>
          </div>
          <pre className="flex-1 overflow-auto bg-background p-2.5 font-mono text-[11px] leading-relaxed text-foreground">
            {logsCleared
              ? "(logs cleared)"
              : logsLoading && !previewLogs && jobs.length === 0
                ? "Loading preview logs..."
                : [
                    previewLogs ? `[preview]\n${previewLogs.trimEnd()}` : "[preview] No preview runtime logs yet.",
                  jobs.length > 0
                    ? `[tasks]\n${jobs.map((j) => `${j.taskId} · ${j.status} (exit ${j.exitCode}) · r${j.revision}`).join("\n")}`
                    : "",
                ]
                  .filter(Boolean)
                  .join("\n\n")}
          </pre>
        </div>
      )}

      {tab === "verify" && projectId && (
        <IdeVerifyTab
          projectId={projectId}
          revision={revision}
          diagnosticIssues={diagnostics.filter((d) => d.severity === "error" || d.severity === "warning").length}
          onPublished={onPublished}
        />
      )}
    </section>
  );
}
