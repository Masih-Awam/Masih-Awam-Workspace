import { Play, Square } from "lucide-react";
import { Button } from "@/components/ui/button";
import { isFlowElement, isUiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import type { RunLevel } from "@/domain/run";
import { cn } from "@/lib/utils";
import { useStudioStore } from "@/store/studio-store";
import { startRun, stopRun } from "../debug";

const LEVEL_STYLE: Record<RunLevel, string> = {
  step: "text-muted-foreground",
  info: "text-foreground/80",
  log: "font-medium text-sky-700 dark:text-sky-300",
  http: "text-violet-700 dark:text-violet-300",
  error: "font-medium text-destructive",
  response: "font-medium text-emerald-700 dark:text-emerald-300",
};

const LEVEL_TAG: Record<RunLevel, string> = { step: "step", info: "info", log: "log", http: "http", error: "error", response: "response" };

/**
 * What a run writes: each step, the Log Message nodes, the calls it makes and what they answer, and how it ended.
 * The Run button is in the editor, next to the flow, and Clear is in the panel header. A phone shows this pane
 * apart from the editor, so there (`showRun`) it has a Run of its own.
 */
export function DebuggerPanel({ project, showRun = false }: { project: Project; showRun?: boolean }) {
  const lines = useStudioStore((state) => state.debugLines);
  const running = useStudioStore((state) => state.debugRunning);
  const activeId = useStudioStore((state) => state.activeId);
  const active = project.elements.find((element) => element.id === activeId);
  const runnable = isFlowElement(active) || isUiElement(active) ? active : null;

  return (
    <div className="flex h-full min-h-0 flex-col">
      {showRun && (
        <div className="mb-2">
          {running ? (
            <Button size="xs" variant="outline" onClick={stopRun}>
              <Square className="size-3.5" /> Stop
            </Button>
          ) : (
            <Button size="xs" disabled={!runnable} onClick={() => runnable && void startRun(project, runnable)}>
              <Play className="size-3.5" /> {runnable ? `Run ${runnable.name}` : "Run"}
            </Button>
          )}
        </div>
      )}
      {lines.length === 0 ? (
        <p className="p-1 text-muted-foreground">Nothing has run yet. Press Run on a flow, and what a Log Message node writes, and each call, shows here.</p>
      ) : (
        <ol className="min-h-0 flex-1 overflow-y-auto font-mono text-xs" aria-label="Run log">
          {lines.map((line, index) => (
            <li key={index} className={cn("py-0.5", LEVEL_STYLE[line.level])} style={{ paddingLeft: `${line.depth * 16}px` }}>
              <span className="mr-2 inline-block w-10 text-[10px] uppercase opacity-60">{line.severity ?? LEVEL_TAG[line.level]}</span>
              {line.text}
              {line.detail && <pre className="mt-0.5 ml-12 overflow-x-auto rounded border bg-muted/40 p-2 text-[11px] whitespace-pre-wrap text-foreground/80">{line.detail}</pre>}
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}
