import { useCallback, useEffect, useMemo, useState, type CSSProperties } from "react";
import { PanelResizeHandle } from "../frontend/PanelResizeHandle";
import { clampPanelWidth } from "../frontend/use-resizable-panels";
import {
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Download,
  ExternalLink,
  FileCode2,
  Folder,
  FolderOpen,
  FolderTree,
  Loader2,
  Play,
  Square,
  Terminal,
  Wrench,
  XCircle,
} from "lucide-react";
import {
  codegenDownloadUrl,
  getLatestCodegenApi,
  installToolchainApi,
  runCodegenApi,
  type CodegenArtifact,
} from "@/adapters/codegen-api";
import { useVisibilityPoll } from "@/lib/use-visibility-poll";
import {
  appAddress,
  getRuntimeStatusApi,
  startRuntimeApi,
  stopRuntimeApi,
  type RuntimeStatus,
} from "@/adapters/runtime-api";
import { Button } from "@/components/ui/button";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";

interface FileTreeNode {
  name: string;
  path: string;
  isDir: boolean;
  children: FileTreeNode[];
}

function buildFileTree(files: readonly { path: string }[]): FileTreeNode[] {
  const root: FileTreeNode[] = [];
  const ensureDir = (list: FileTreeNode[], name: string, path: string): FileTreeNode => {
    let existing = list.find((n) => n.isDir && n.name === name);
    if (!existing) {
      existing = { name, path, isDir: true, children: [] };
      list.push(existing);
    }
    return existing;
  };
  for (const f of files) {
    const parts = f.path.split("/");
    let curList = root;
    let curPath = "";
    for (let i = 0; i < parts.length; i += 1) {
      const part = parts[i];
      curPath = curPath ? `${curPath}/${part}` : part;
      if (i === parts.length - 1) {
        curList.push({ name: part, path: f.path, isDir: false, children: [] });
      } else {
        curList = ensureDir(curList, part, curPath).children;
      }
    }
  }
  const sortNodes = (nodes: FileTreeNode[]): FileTreeNode[] =>
    nodes
      .map((n) => (n.isDir ? { ...n, children: sortNodes(n.children) } : n))
      .sort((a, b) => (a.isDir === b.isDir ? a.name.localeCompare(b.name) : a.isDir ? -1 : 1));
  return sortNodes(root);
}

export interface ExternalPublishState {
  running: boolean;
  artifact?: CodegenArtifact | null;
  runtime?: RuntimeStatus | null;
  error?: string | null;
  needsToolchain?: boolean;
  logs?: readonly string[];
  revision: number;
}

interface Props {
  project: Project;
  publishLog: readonly string[];
  codegenTrigger: number;
  externalPublish?: ExternalPublishState | null;
  onRetryAppPublish?: () => void;
  onMigrateDb?: () => void;
}

const PUBLISH_SIDEBAR_STORAGE_KEY = "mawam.publish.sidebarWidth";
const DEFAULT_SIDEBAR_WIDTH = 260;
const MIN_SIDEBAR_WIDTH = 180;
const MAX_SIDEBAR_WIDTH = 520;

function readInitialSidebarWidth(): number {
  try {
    const raw = window.localStorage.getItem(PUBLISH_SIDEBAR_STORAGE_KEY);
    if (!raw) return DEFAULT_SIDEBAR_WIDTH;
    const parsed = Number(raw);
    return Number.isFinite(parsed) ? clampPanelWidth(parsed, MIN_SIDEBAR_WIDTH, MAX_SIDEBAR_WIDTH) : DEFAULT_SIDEBAR_WIDTH;
  } catch {
    return DEFAULT_SIDEBAR_WIDTH;
  }
}

export function CodegenPublishPanel({
  project,
  publishLog,
  codegenTrigger,
  externalPublish,
  onRetryAppPublish,
  onMigrateDb,
}: Props) {
  const saveProject = useProjectsStore((state) => state.saveProject);
  const [running, setRunning] = useState(false);
  const [installingToolchain, setInstallingToolchain] = useState(false);
  const [needsToolchain, setNeedsToolchain] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [artifact, setArtifact] = useState<CodegenArtifact | null>(null);
  const [selectedPath, setSelectedPath] = useState<string | null>(null);
  const [collapsedDirs, setCollapsedDirs] = useState<ReadonlySet<string>>(new Set());
  const [runtime, setRuntime] = useState<RuntimeStatus | null>(null);
  const [runtimeBusy, setRuntimeBusy] = useState(false);
  const [runtimeError, setRuntimeError] = useState<string | null>(null);
  const [showLogs, setShowLogs] = useState(false);
  const [sidebarWidth, setSidebarWidth] = useState<number>(readInitialSidebarWidth);
  const commitSidebarWidth = useCallback((finalWidth: number) => {
    const clamped = clampPanelWidth(finalWidth, MIN_SIDEBAR_WIDTH, MAX_SIDEBAR_WIDTH);
    setSidebarWidth(clamped);
    try {
      window.localStorage.setItem(PUBLISH_SIDEBAR_STORAGE_KEY, String(clamped));
    } catch {
      // Ignore storage quota / private mode failures.
    }
  }, []);
  const resetSidebarWidth = useCallback(() => {
    commitSidebarWidth(DEFAULT_SIDEBAR_WIDTH);
  }, [commitSidebarWidth]);

  const isRunning = running || Boolean(externalPublish?.running);

  // What the publish run outside this panel reports is taken in when it changes, while rendering (not in an effect).
  const [seenExternal, setSeenExternal] = useState<ExternalPublishState | null | undefined>(null);
  if (seenExternal !== externalPublish) {
    setSeenExternal(externalPublish);
    if (externalPublish) {
      if (externalPublish.artifact) {
        const nextArtifact = externalPublish.artifact;
        setArtifact(nextArtifact);
        setSelectedPath((prev) =>
          prev && nextArtifact.files.some((f) => f.path === prev)
            ? prev
            : nextArtifact.files[0]?.path ?? null,
        );
      }
      if (externalPublish.runtime) {
        setRuntime(externalPublish.runtime);
        if (externalPublish.runtime.error) {
          setRuntimeError(externalPublish.runtime.error);
          setShowLogs(true);
        } else {
          setRuntimeError(null);
        }
      }
      if (externalPublish.error !== undefined) {
        setError(externalPublish.error);
      }
      if (externalPublish.needsToolchain !== undefined) {
        setNeedsToolchain(externalPublish.needsToolchain);
      }
    }
  }

  const fileTree = useMemo(() => buildFileTree(artifact?.files ?? []), [artifact]);
  const syncStatusByPath = useMemo(() => {
    const map = new Map<string, "A" | "M" | "R">();
    const sync = artifact?.sync;
    if (!sync) return map;
    for (const p of sync.added) map.set(p, "A");
    for (const p of sync.modified) map.set(p, "M");
    for (const m of sync.moved) map.set(m.to, "R");
    return map;
  }, [artifact]);
  const toggleDir = (dirPath: string) => {
    setCollapsedDirs((prev) => {
      const next = new Set(prev);
      if (next.has(dirPath)) next.delete(dirPath);
      else next.add(dirPath);
      return next;
    });
  };

  const supportsCodegen =
    (project.kind === "backend" && project.stackId === "nodejs") ||
    (project.kind === "frontend" && project.stackId === "react") ||
    (project.kind === "fullstack" && project.stackId === "nextjs");

  const refreshRuntime = useCallback(async (signal?: AbortSignal) => {
    if (!supportsCodegen) return;
    const st = await getRuntimeStatusApi(project.id, signal);
    if (!signal?.aborted && st) setRuntime(st);
  }, [project.id, supportsCodegen]);

  useEffect(() => {
    if (!supportsCodegen) return;
    const ac = new AbortController();
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void refreshRuntime(ac.signal);
    });
    return () => {
      cancelled = true;
      ac.abort();
    };
  }, [supportsCodegen, refreshRuntime]);

  useVisibilityPoll(refreshRuntime, 5000, supportsCodegen);

  const toggleServer = useCallback(async () => {
    if (!supportsCodegen || runtimeBusy) return;
    setRuntimeBusy(true);
    setRuntimeError(null);
    const res = runtime?.running ? await stopRuntimeApi(project.id) : await startRuntimeApi(project.id);
    if (res.ok) {
      setRuntime(res.status);
      if (res.status.error) {
        setRuntimeError(res.status.error);
        setShowLogs(true);
      }
    } else {
      setRuntimeError(res.message);
    }
    setRuntimeBusy(false);
  }, [supportsCodegen, project.id, runtime?.running, runtimeBusy]);

  useEffect(() => {
    if (!supportsCodegen) return;
    let active = true;
    void getLatestCodegenApi(project.id).then((latest) => {
      if (!active || !latest) return;
      setArtifact(latest);
      setSelectedPath((prev) => prev ?? latest.files[0]?.path ?? null);
    });
    return () => {
      active = false;
    };
  }, [project.id, supportsCodegen]);

  const executeCodegen = useCallback(async () => {
    if (!supportsCodegen) return;
    setRunning(true);
    setError(null);
    setNeedsToolchain(false);
    if (useProjectsStore.getState().pending[project.id]) {
      const saved = await saveProject(project.id);
      if (!saved.ok) {
        setRunning(false);
        setError(saved.message);
        return;
      }
    }
    const res = await runCodegenApi(project.id);
    setRunning(false);
    if (!res.ok) {
      if (res.code === "toolchain_not_installed") {
        setNeedsToolchain(true);
      }
      setError(res.message);
      return;
    }
    setArtifact(res.artifact);
    setSelectedPath((prev) =>
      prev && res.artifact.files.some((f) => f.path === prev)
        ? prev
        : res.artifact.files[0]?.path ?? null,
    );
    if (!res.artifact.ok) {
      setError(res.artifact.message || "Code verification failed. Inspect step logs below.");
      return;
    }
    setRuntimeBusy(true);
    setRuntimeError(null);
    const started = await startRuntimeApi(project.id);
    if (started.ok) {
      setRuntime(started.status);
      if (started.status.error) {
        setRuntimeError(started.status.error);
        setShowLogs(true);
      }
    } else {
      setRuntimeError(started.message);
    }
    setRuntimeBusy(false);
  }, [supportsCodegen, project.id, saveProject]);

  useEffect(() => {
    if (codegenTrigger <= 0 || !supportsCodegen) return;
    const timer = setTimeout(() => {
      void executeCodegen();
    }, 0);
    return () => clearTimeout(timer);
  }, [codegenTrigger, supportsCodegen, executeCodegen]);

  const installAndRetry = async () => {
    setInstallingToolchain(true);
    setError(null);
    const res = await installToolchainApi("nodejs");
    setInstallingToolchain(false);
    if (!res.ok) {
      setError(res.message);
      return;
    }
    setNeedsToolchain(false);
    if (((project.kind === "frontend" && project.stackId === "react") || (project.kind === "fullstack" && project.stackId === "nextjs")) && onRetryAppPublish) {
      onRetryAppPublish();
      return;
    }
    await executeCodegen();
  };

  if (!supportsCodegen) {
    return publishLog.length === 0 ? (
      <p className="p-1 text-muted-foreground">Press 1-Click Publish to validate this project.</p>
    ) : (
      <ol className="grid gap-1 p-1 text-xs">
        {publishLog.map((line) => (
          <li key={line}>{line}</li>
        ))}
      </ol>
    );
  }

  const activeFile = artifact?.files.find((f) => f.path === selectedPath) ?? artifact?.files[0] ?? null;

  const renderTree = (nodes: readonly FileTreeNode[], depth = 0): React.ReactNode =>
    nodes.map((node) => {
      if (node.isDir) {
        const isOpen = !collapsedDirs.has(node.path);
        return (
          <li key={`dir:${node.path}`}>
            <button
              type="button"
              onClick={() => toggleDir(node.path)}
              style={{ paddingLeft: `${depth * 10 + 4}px` }}
              className="flex w-full items-center gap-1 rounded py-0.5 pr-1.5 text-left font-mono text-[11px] font-medium text-foreground/85 hover:bg-muted/60"
            >
              {isOpen ? <ChevronDown className="size-3 shrink-0" /> : <ChevronRight className="size-3 shrink-0" />}
              {isOpen ? <FolderOpen className="size-3 shrink-0 text-amber-500" /> : <Folder className="size-3 shrink-0 text-amber-500" />}
              <span className="truncate">{node.name}</span>
            </button>
            {isOpen && <ul className="grid gap-0.5">{renderTree(node.children, depth + 1)}</ul>}
          </li>
        );
      }
      return (
        <li key={`file:${node.path}`}>
          <button
            type="button"
            onClick={() => setSelectedPath(node.path)}
            style={{ paddingLeft: `${depth * 10 + 18}px` }}
            className={cn(
              "flex w-full items-center gap-1.5 rounded py-0.5 pr-1.5 text-left font-mono text-[11px] transition-colors",
              activeFile?.path === node.path
                ? "bg-accent text-accent-foreground font-medium"
                : "text-muted-foreground hover:bg-muted/60 hover:text-foreground",
            )}
          >
            <FileCode2 className="size-3 shrink-0" />
            <span className="min-w-0 flex-1 truncate">{node.name}</span>
            {syncStatusByPath.get(node.path) && (
              <span
                className={cn(
                  "shrink-0 font-mono text-[10px] font-semibold",
                  syncStatusByPath.get(node.path) === "A" && "text-emerald-500",
                  syncStatusByPath.get(node.path) === "M" && "text-amber-500",
                  syncStatusByPath.get(node.path) === "R" && "text-sky-500",
                )}
                title={
                  syncStatusByPath.get(node.path) === "A"
                    ? "Added"
                    : syncStatusByPath.get(node.path) === "M"
                      ? "Modified"
                      : "Moved"
                }
              >
                {syncStatusByPath.get(node.path)}
              </span>
            )}
          </button>
        </li>
      );
    });

  return (
    <div className="flex h-full min-h-0 flex-1 flex-col gap-2 overflow-hidden">
      <div className="flex shrink-0 flex-wrap items-center gap-2">
        {isRunning && (
          <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
            <Loader2 className="size-3.5 animate-spin" /> Generating &amp; Verifying...
          </span>
        )}

        {artifact?.hasZip && !isRunning && (
          <Button variant="outline" size="xs" asChild>
            <a href={codegenDownloadUrl(project.id)} download={`${project.id}-source.zip`}>
              <Download className="size-3.5" /> Download ZIP
            </a>
          </Button>
        )}

        {supportsCodegen && (
          <div className="flex items-center gap-1.5">
            <span
              data-testid="runtime-status-badge"
              className={cn(
                "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-medium",
                runtime?.running
                  ? "border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-900 dark:bg-emerald-950/50 dark:text-emerald-300"
                  : "border-border bg-muted/50 text-muted-foreground",
              )}
            >
              <span className={cn("size-1.5 rounded-full", runtime?.running ? "bg-emerald-500" : "bg-zinc-400")} />
              {runtime?.running ? `Running · :${runtime.port}` : "Stopped"}
            </span>
            <Button
              type="button"
              variant={runtime?.running ? "outline" : "default"}
              size="xs"
              disabled={runtimeBusy || (!runtime?.running && !artifact)}
              onClick={() => void toggleServer()}
            >
              {runtimeBusy ? (
                <Loader2 className="size-3.5 animate-spin" />
              ) : runtime?.running ? (
                <Square className="size-3.5" />
              ) : (
                <Play className="size-3.5" />
              )}
              {runtimeBusy ? (runtime?.running ? "Stopping..." : "Starting...") : runtime?.running ? "Stop Server" : "Start Server"}
            </Button>
            {(runtime?.logs?.length ?? 0) > 0 && (
              <Button type="button" variant="ghost" size="xs" onClick={() => setShowLogs((prev) => !prev)}>
                <Terminal className="size-3.5" /> {showLogs ? "Hide Logs" : "Logs"}
              </Button>
            )}
            {project.kind === "frontend" && runtime?.running && runtime.proxyUrl && (
              <Button type="button" variant="outline" size="xs" asChild>
                <a href={appAddress(runtime)} target="_blank" rel="noreferrer">
                  <ExternalLink className="size-3.5" /> Open App
                </a>
              </Button>
            )}
          </div>
        )}

        {project.database && onMigrateDb && (
          <Button variant="ghost" size="xs" onClick={onMigrateDb} disabled={isRunning}>
            Sync DB Schema
          </Button>
        )}

        {!artifact && !isRunning && !error && (
          <span className="text-xs text-muted-foreground">
            Click 1-Click Publish above to generate and verify code.
          </span>
        )}

        {artifact && (
          <div className="ml-auto flex flex-wrap items-center gap-2 text-[11px] text-muted-foreground">
            {artifact.sync && (
              <span className="font-mono text-[10px]" data-testid="codegen-sync-summary">
                +{artifact.sync.added.length} added · ~{artifact.sync.modified.length} modified · →{artifact.sync.moved.length} moved · -{artifact.sync.deleted.length} deleted · {artifact.sync.unchanged} unchanged
              </span>
            )}
            <span>
              {artifact.stack} / {artifact.framework} · {artifact.files.length} files
            </span>
          </div>
        )}
      </div>

      {needsToolchain && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs">
          <div className="flex items-center gap-2 text-amber-800 dark:text-amber-300">
            <Wrench className="size-4 shrink-0" />
            <span>Node.js 26 toolchain not installed.</span>
          </div>
          <Button size="xs" onClick={() => void installAndRetry()} disabled={installingToolchain}>
            {installingToolchain && <Loader2 className="size-3.5 animate-spin" />}
            {installingToolchain ? "Installing..." : "Install Node.js"}
          </Button>
        </div>
      )}

      {runtimeError && (
        <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
          {runtimeError}
        </div>
      )}

      {showLogs && runtime && (
        <div className="rounded-md border bg-muted/40 p-2">
          <div className="mb-1 flex items-center justify-between text-[11px] text-muted-foreground">
            <span className="font-mono">{runtime.stack === "react" || runtime.stack === "nextjs" ? appAddress(runtime) : `Proxy: ${runtime.proxyUrl || `/api/v1/runtime/${project.id}`}`}</span>
            {runtime.running && <span className="font-mono">127.0.0.1:{runtime.port}</span>}
          </div>
          <pre className="max-h-28 overflow-auto font-mono text-[11px] leading-relaxed text-foreground/85">
            {(runtime.logs ?? []).slice(-30).join("\n") || "No logs yet."}
          </pre>
        </div>
      )}

      {error && (
        <div role="alert" className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
          <p>{error}</p>
          {!artifact?.steps?.some((s) => !s.ok && s.output) && (externalPublish?.logs?.length ?? 0) > 0 && (
            <pre className="mt-1.5 max-h-28 overflow-auto whitespace-pre-wrap font-mono text-[11px] text-destructive/90">
              {externalPublish?.logs?.join("\n")}
            </pre>
          )}
        </div>
      )}

      {artifact && (
        <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden md:flex-row md:gap-0">
          <div
            style={{ "--publish-sidebar-w": `${sidebarWidth}px` } as CSSProperties}
            className="flex max-h-48 w-full min-h-0 shrink-0 flex-col gap-2 overflow-y-auto rounded-md border border-border p-2 md:h-full md:max-h-none md:w-[var(--publish-sidebar-w)]"
          >
            <div className="grid gap-1">
              {artifact.steps.map((step) => (
                <div key={step.name} className="rounded border border-border/70 bg-muted/30 px-2 py-1 text-[11px]">
                  <div className="flex items-center gap-1.5 font-medium">
                    {!step.ok ? (
                      <XCircle className="size-3.5 shrink-0 text-destructive" />
                    ) : step.warning ? (
                      <AlertTriangle className="size-3.5 shrink-0 text-amber-500" />
                    ) : (
                      <CheckCircle2 className="size-3.5 shrink-0 text-emerald-500" />
                    )}
                    <span className="min-w-0 flex-1 truncate">{step.name}</span>
                    <span className="font-mono text-[10px] text-muted-foreground">{step.durationMs}ms</span>
                  </div>
                  {step.output && (!step.ok || step.warning) && (
                    <pre
                      className={cn(
                        "mt-1 max-h-24 overflow-auto whitespace-pre-wrap font-mono text-[10px]",
                        step.ok ? "text-amber-500" : "text-destructive",
                      )}
                    >
                      {step.output}
                    </pre>
                  )}
                </div>
              ))}
            </div>

            <div className="border-t border-border pt-2">
              <div className="mb-1 flex items-center gap-1.5 text-[11px] font-medium text-muted-foreground">
                <FolderTree className="size-3.5" /> Generated Files ({artifact.files.length})
              </div>
              <ul className="grid gap-0.5">{renderTree(fileTree)}</ul>
            </div>
          </div>

          <div className="hidden md:flex">
            <PanelResizeHandle
              side="left"
              label="Resize Generated Files sidebar"
              width={sidebarWidth}
              min={MIN_SIDEBAR_WIDTH}
              max={MAX_SIDEBAR_WIDTH}
              onResize={setSidebarWidth}
              onCommit={commitSidebarWidth}
              onReset={resetSidebarWidth}
            />
          </div>

          <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-md border border-border bg-muted/20">
            {activeFile ? (
              <>
                <div className="flex shrink-0 items-center justify-between border-b border-border bg-muted/40 px-3 py-1 font-mono text-[11px] text-muted-foreground">
                  <span className="min-w-0 truncate">{activeFile.path}</span>
                  <span className="shrink-0 pl-2">{activeFile.content.split("\n").length} lines</span>
                </div>
                <pre className="min-h-0 flex-1 overflow-auto p-3 font-mono text-[11px] leading-relaxed text-foreground">
                  {activeFile.content}
                </pre>
              </>
            ) : (
              <div className="grid flex-1 place-items-center text-xs text-muted-foreground">
                Select a file to inspect generated code.
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
