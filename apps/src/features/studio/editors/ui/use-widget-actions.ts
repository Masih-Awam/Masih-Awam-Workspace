import { addWidget, moveWidget, nudgeWidget, removeWidget, WIDGET_DEFS } from "@/domain/widgets";
import type { UiElement, WidgetType } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";

/** Drag-and-drop data types: a new widget from the toolbox, and one already in the tree being moved. */
export const WIDGET_DRAG_TYPE = "application/x-mawam-widget";
export const WIDGET_MOVE_TYPE = "application/x-mawam-widget-move";

/** What can be done to the widgets of a screen or block, each as one change the undo history keeps. */
export function useWidgetActions(project: Project, owner: UiElement) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const selectedId = useStudioStore((state) => state.selectedNodeId);
  const select = useStudioStore((state) => state.selectNode);
  const change = (next: (current: UiElement) => UiElement) => updateElement<UiElement>(project.id, owner.id, next);
  return {
    /** Adds into the container chosen (or after the widget chosen), or at the top level when `into` is null. */
    add: (type: WidgetType, into: string | null = selectedId) => {
      let created = "";
      change((current) => {
        const result = addWidget(current, type, into);
        created = result.widget.id;
        return result.owner;
      });
      select(created);
    },
    remove: (id: string) => {
      change((current) => removeWidget(current, id));
      if (selectedId === id) select(null);
    },
    nudge: (id: string, by: -1 | 1) => change((current) => nudgeWidget(current, id, by)),
    move: (id: string, into: string | null, index: number) => change((current) => moveWidget(current, id, into, index)),
    canHold: (type: WidgetType) => WIDGET_DEFS[type].container,
  };
}
