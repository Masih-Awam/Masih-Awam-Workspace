import { Play, Square } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useStudioStore } from "@/store/studio-store";
import { startRun, stopRun } from "../../debug";
import { EditableTitle } from "../EditableTitle";
import { WidgetPreview } from "./WidgetPreview";
import { WidgetTree } from "./WidgetTree";

/**
 * A screen or a block: its widgets as a tree beside a preview of how they look. The toolbox adds widgets, Properties
 * sets the selected one, and with nothing selected Properties holds the screen's or block's own settings.
 * Run opens it and closes it again, running what its lifecycle events run, in the order they happen.
 */
export function UiEditor({ project, element }: { project: Project; element: UiElement }) {
  const running = useStudioStore((state) => state.debugRunning);
  return (
    <div className="flex h-full flex-col">
      <div className="flex items-center gap-2 border-b px-3 py-1.5">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-sm" />
        <span className="text-xs text-muted-foreground">{element.kind === "screen" ? `Screen · ${element.route}` : "Block"}</span>
        <Button variant="outline" size="xs" className="ml-auto" onClick={() => (running ? stopRun() : void startRun(project, element))}>
          {running ? <Square className="size-3.5" /> : <Play className="size-3.5" />} {running ? "Stop" : "Run"}
        </Button>
      </div>
      <div className="grid min-h-0 flex-1 grid-rows-[10rem_minmax(0,1fr)] sm:grid-cols-[15rem_minmax(0,1fr)] sm:grid-rows-1">
        <div className="min-h-0 overflow-y-auto border-b p-2 sm:border-r sm:border-b-0">
          <WidgetTree project={project} owner={element} />
        </div>
        <div className="flex min-h-0 flex-col">
          <WidgetPreview project={project} owner={element} />
        </div>
      </div>
    </div>
  );
}
