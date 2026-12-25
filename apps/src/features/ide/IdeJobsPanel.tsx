import { useState } from "react";
import { AlertCircle, CheckCircle2, Play, Square, Terminal, Trash2, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type {
  IdeCapabilityReport,
  IdeJobDetail,
  IdeJobRecord,
  IdeLSPDiagnostic,
  IdeLSPServerStatus,
} from "@/domain/ide";

interface IdeJobsPanelProps {
  capabilities: IdeCapabilityReport | null;
  lspServers: IdeLSPServerStatus[];
  jobs: IdeJobRecord[];
  activeJob: IdeJobDetail | null;
  diagnostics: IdeLSPDiagnostic[];
  startingJob: boolean;
  onStartTask: (taskId: string) => void;
  onSelectJob: (jobId: string) => void;
  onCancelJob: (jobId: string) => void;
  onEvictCache: () => void;
  onSelectDiagnostic: (path: string, line: number) => void;
  onClose: () => void;
}

export function IdeJobsPanel({
  capabilities,
  lspServers,
  jobs,
  activeJob,
  diagnostics,
  startingJob,
  onStartTask,
  onSelectJob,
  onCancelJob,
  onEvictCache,
  onSelectDiagnostic,
  onClose,
}: IdeJobsPanelProps) {
  const [tab, setTab] = useState<"jobs" | "problems" | "capabilities">("jobs");
  const supportedTasks = (capabilities?.tasks ?? []).filter((t) => t.status === "supported");

  return (
    <section
      aria-label="Execution and diagnostics panel"
      className="flex h-60 shrink-0 flex-col border-t border-border bg-card"
    >
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-3 py-1.5">
        <div className="flex items-center gap-1">
          <Button
            type="button"
            size="xs"
            variant={tab === "jobs" ? "secondary" : "ghost"}
            onClick={() => setTab("jobs")}
          >
            <Terminal className="size-3" /> Sandbox Jobs ({jobs.length})
          </Button>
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
            variant={tab === "capabilities" ? "secondary" : "ghost"}
            onClick={() => setTab("capabilities")}
          >
            Capabilities &amp; LSP
          </Button>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {supportedTasks.slice(0, 4).map((task) => (
            <Button
              key={task.id}
              type="button"
              size="xs"
              variant="outline"
              disabled={startingJob}
              onClick={() => {
                setTab("jobs");
                onStartTask(task.id);
              }}
              title={`Run ${task.tool} ${task.args.join(" ")} inside project sandbox`}
            >
              <Play className="size-3" /> {task.id}
            </Button>
          ))}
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

      {tab === "jobs" && (
        <div className="flex min-h-0 flex-1 overflow-hidden">
          <div className="w-64 shrink-0 overflow-y-auto border-r border-border p-1.5">
            {jobs.length === 0 ? (
              <p className="px-2 py-3 text-xs text-muted-foreground">
                Agent-first mode is default. Run an explicit opt-in sandbox task above when needed.
              </p>
            ) : (
              <div className="space-y-1">
                {jobs.map((job) => {
                  const selected = activeJob?.job.id === job.id;
                  return (
                    <button
                      key={job.id}
                      type="button"
                      onClick={() => onSelectJob(job.id)}
                      className={`w-full rounded px-2 py-1.5 text-left text-xs ${
                        selected ? "bg-accent text-foreground" : "hover:bg-accent/50"
                      }`}
                    >
                      <div className="flex items-center justify-between gap-1 font-mono">
                        <span className="truncate font-medium">{job.taskId}</span>
                        <Badge
                          variant={job.status === "succeeded" ? "secondary" : job.status === "running" ? "outline" : "destructive"}
                          className="text-[10px]"
                        >
                          {job.status}
                        </Badge>
                      </div>
                      <div className="mt-0.5 flex items-center justify-between text-[10px] text-muted-foreground">
                        <span>r{job.revision} · {job.executionLocation}</span>
                        <span>exit {job.exitCode}</span>
                      </div>
                    </button>
                  );
                })}
              </div>
            )}
          </div>

          <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
            {activeJob ? (
              <>
                <div className="flex items-center justify-between gap-2 border-b border-border bg-background/50 px-3 py-1 text-[11px] text-muted-foreground">
                  <span className="truncate font-mono">
                    {activeJob.job.tool} {activeJob.job.args.join(" ")} · {activeJob.job.sandboxDriver} · {activeJob.job.provenance}
                  </span>
                  {activeJob.job.status === "running" && (
                    <Button
                      type="button"
                      size="xs"
                      variant="destructive"
                      onClick={() => onCancelJob(activeJob.job.id)}
                    >
                      <Square className="size-3" /> Cancel
                    </Button>
                  )}
                </div>
                <pre className="flex-1 overflow-auto bg-background p-2.5 font-mono text-[11px] leading-relaxed text-foreground">
                  {activeJob.output || (activeJob.done ? "(no output)" : "Running in strict OS sandbox...")}
                </pre>
              </>
            ) : (
              <div className="flex flex-1 items-center justify-center text-xs text-muted-foreground">
                Select a sandbox job to inspect bounded sanitized output.
              </div>
            )}
          </div>
        </div>
      )}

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

      {tab === "capabilities" && (
        <div className="flex-1 overflow-y-auto p-3 text-xs">
          <div className="grid gap-3 md:grid-cols-2">
            <div>
              <p className="mb-1.5 font-medium text-foreground">Toolchains &amp; Sandbox</p>
              <div className="flex flex-wrap gap-1.5">
                <Badge variant={capabilities?.strictReady ? "secondary" : "destructive"}>
                  sandbox: {capabilities?.sandbox.activeDriver ?? "unknown"}
                </Badge>
                {Object.values(capabilities?.toolchains ?? {}).map((t) => (
                  <Badge key={t.name} variant={t.status === "supported" ? "secondary" : "outline"}>
                    {t.name}: {t.status}
                  </Badge>
                ))}
              </div>
            </div>
            <div>
              <p className="mb-1.5 font-medium text-foreground">Supervised Language Servers</p>
              <div className="flex flex-wrap gap-1.5">
                {lspServers.map((s) => (
                  <Badge key={s.language} variant={s.status === "supported" ? "secondary" : "outline"}>
                    {s.server}: {s.status}
                  </Badge>
                ))}
              </div>
            </div>
          </div>
          <p className="mt-2.5 text-[11px] text-muted-foreground">
            Policy: agent-first default · network deny · dependency mutation &amp; raw shell/PTY denied pending owner grant approval.
          </p>
        </div>
      )}
    </section>
  );
}
