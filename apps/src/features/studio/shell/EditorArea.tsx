import { X } from "lucide-react";
import type { ModelElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { useStudioStore } from "@/store/studio-store";
import { EditorFor } from "../editors/EditorFor";
import { ElementIcon } from "./ElementIcon";

export function EditorArea({ project }: { project: Project }) {
  const openIds = useStudioStore((state) => state.openIds);
  const activeId = useStudioStore((state) => state.activeId);
  const activate = useStudioStore((state) => state.activate);
  const close = useStudioStore((state) => state.closeElement);

  const open = openIds
    .map((id) => project.elements.find((element) => element.id === id))
    .filter((element): element is ModelElement => element !== undefined);
  const active = open.find((element) => element.id === activeId) ?? null;

  return (
    <section aria-label="Editor" className="flex h-full min-w-0 flex-col">
      <div role="tablist" className="flex h-9 shrink-0 overflow-x-auto overflow-y-hidden border-b bg-muted/40">
        {open.map((element) => {
          const selected = element.id === activeId;
          return (
            <div
              key={element.id}
              className={cn(
                "flex shrink-0 items-center border-r text-sm",
                selected ? "bg-background" : "text-muted-foreground hover:bg-accent/60",
              )}
            >
              <button
                type="button"
                role="tab"
                aria-selected={selected}
                onClick={() => activate(element.id)}
                className="flex items-center gap-1.5 py-2 pr-1 pl-3 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
              >
                <ElementIcon element={element} className="size-3.5" />
                {element.name || "(unnamed)"}
              </button>
              <button
                type="button"
                aria-label={`Close ${element.name || "editor"}`}
                onClick={() => close(element.id)}
                className="mr-1 rounded p-1 hover:bg-accent focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
              >
                <X className="size-3" />
              </button>
            </div>
          );
        })}
      </div>

      <div className="min-h-0 flex-1">
        {active ? (
          <EditorFor project={project} element={active} />
        ) : (
          <div className="flex h-full items-center justify-center p-6 text-center">
            <div>
              <p className="font-medium">{project.name}</p>
              <p className="mt-1 text-sm text-muted-foreground">
                Double-click an element in the tree to open it here.
              </p>
            </div>
          </div>
        )}
      </div>
    </section>
  );
}
