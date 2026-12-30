import { addComponentAt, addWidget, addWidgetAt, duplicateWidget, findWidget, insertWidgetAt, moveWidget, nudgeWidget, patchWidget, removeWidget, resetToComponent, widgetPath, WIDGET_DEFS } from "@/domain/widgets";
import { addPatternAt } from "@/domain/shadcn-patterns";
import { scaffoldTemplateActions } from "@/domain/template-actions";
import { scaffoldWidgetLogic } from "@/domain/widget-actions-scaffold";
import type { UiComponentElement, UiElement, Widget, WidgetType } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";

/** Drag-and-drop data types: a Block, UI Component, Layout Pattern, preset widget, and a widget being moved. */
export const WIDGET_MOVE_TYPE = "application/x-mawam-widget-move";
export const BLOCK_DRAG_TYPE = "application/x-mawam-block";
export const COMPONENT_DRAG_TYPE = "application/x-mawam-component";
export const PATTERN_DRAG_TYPE = "application/x-mawam-pattern";
export const WIDGET_PRESET_DRAG_TYPE = "application/x-mawam-widget-preset";

export interface WidgetPresetPayload {
  type: WidgetType;
  name?: string;
  classes?: string;
  props?: Record<string, string>;
}

/** Whether a drag carries something that can be dropped among the widgets: a Block, component, pattern, preset, or a widget being moved. */
export const isWidgetDrag = (data: DataTransfer): boolean =>
  [BLOCK_DRAG_TYPE, COMPONENT_DRAG_TYPE, PATTERN_DRAG_TYPE, WIDGET_PRESET_DRAG_TYPE, WIDGET_MOVE_TYPE].some((type) => data.types.includes(type));

/** What can be done to the widgets of a screen or block, each as one change the undo history keeps. */
export function useWidgetActions(project: Project, owner: UiElement) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const editProject = useProjectsStore((state) => state.editProject);
  const selectedId = useStudioStore((state) => state.selectedNodeId);
  const select = useStudioStore((state) => state.selectNode);
  const change = (next: (current: UiElement) => UiElement) => updateElement<UiElement>(project.id, owner.id, next);

  /** Makes one change that adds a widget, and selects the widget it added. */
  const addBuilt = (build: (current: UiElement) => { owner: UiElement; widget: Widget }): string => {
    let created = "";
    change((current) => {
      const result = build(current);
      created = result.widget.id;
      return result.owner;
    });
    select(created);
    return created;
  };
  const addBlockAt = (blockId: string, parentId: string | null, index: number) =>
    addBuilt((current) => {
      const result = addWidgetAt(current, "blockInstance", parentId, index);
      return { owner: patchWidget(result.owner, result.widget.id, { props: { blockId } }), widget: result.widget };
    });
  const commitScaffoldedWidget = (
    build: (current: UiElement) => { owner: UiElement; widget: Widget },
    shadcnSlug?: string,
  ): string => {
    const built = build(owner);
    const scaffolded = scaffoldWidgetLogic(project, built.owner, built.widget, shadcnSlug);
    if (
      scaffolded.actions.length === 0 &&
      scaffolded.structures.length === 0 &&
      !scaffolded.updatedStructure &&
      scaffolded.locals.length === 0 &&
      scaffolded.widget === built.widget
    ) {
      change(() => built.owner);
      select(built.widget.id);
      return built.widget.id;
    }
    const patchedOwner =
      scaffolded.widget === built.widget
        ? built.owner
        : patchWidget(built.owner, built.widget.id, { props: scaffolded.widget.props });
    const nextOwner =
      scaffolded.locals.length > 0
        ? { ...patchedOwner, locals: [...patchedOwner.locals, ...scaffolded.locals] }
        : patchedOwner;
    editProject(project.id, (current) => ({
      ...current,
      elements: [
        ...current.elements.map((element) => {
          if (element.id === owner.id) return nextOwner;
          if (scaffolded.updatedStructure && element.id === scaffolded.updatedStructure.id) {
            return scaffolded.updatedStructure;
          }
          return element;
        }),
        ...scaffolded.structures,
        ...scaffolded.actions,
      ],
    }));
    select(built.widget.id);
    return built.widget.id;
  };
  const addComponentTo = (componentId: string, parentId: string | null, index: number) => {
    const component = project.elements.find((element): element is UiComponentElement => element.kind === "uiComponent" && element.id === componentId);
    if (component) commitScaffoldedWidget((current) => addComponentAt(current, component, parentId, index), component.shadcn);
  };
  const addPatternTo = (patternId: string, parentId: string | null, index: number) => {
    const screens = project.elements
      .filter((element) => element.kind === "screen")
      .map((element) => ({ id: element.id, name: element.name }));
    const res = addPatternAt(owner, patternId, parentId, index, screens);
    if (!res.widget) {
      addBuilt((current) => addWidgetAt(current, "container", parentId, index));
      return;
    }
    const scaffolded = scaffoldTemplateActions(project, owner, patternId, res.widget);
    if (
      scaffolded.actions.length === 0 &&
      scaffolded.structures.length === 0 &&
      scaffolded.locals.length === 0 &&
      scaffolded.widget === res.widget
    ) {
      change(() => res.owner);
      select(res.widget.id);
      return;
    }
    const inserted = insertWidgetAt(owner, scaffolded.widget, parentId, index);
    const nextOwner = scaffolded.locals.length > 0 ? { ...inserted, locals: [...inserted.locals, ...scaffolded.locals] } : inserted;
    editProject(project.id, (current) => ({
      ...current,
      elements: [
        ...current.elements.map((element) => (element.id === owner.id ? nextOwner : element)),
        ...scaffolded.structures,
        ...scaffolded.actions,
      ],
    }));
    select(scaffolded.widget.id);
  };
  const addPresetTo = (preset: WidgetPresetPayload, parentId: string | null, index: number) => {
    commitScaffoldedWidget((current) => {
      const result = addWidgetAt(current, preset.type, parentId, index);
      const patched = patchWidget(result.owner, result.widget.id, {
        ...(preset.name ? { name: preset.name } : {}),
        ...(preset.classes !== undefined ? { classes: preset.classes } : {}),
        ...(preset.props ? { props: preset.props } : {}),
      });
      const finalWidget = findWidget(patched.widgets, result.widget.id) ?? result.widget;
      return { owner: patched, widget: finalWidget };
    });
  };
  /** Where something chosen from the toolbox lands: inside the selected container, or after the selected widget. */
  const selectionPoint = (): { parentId: string | null; index: number } => {
    const path = selectedId ? widgetPath(owner.widgets, selectedId) : [];
    const chosen = path.at(-1);
    if (chosen && !WIDGET_DEFS[chosen.type].container) {
      const parent = path.at(-2);
      const siblings = parent?.children ?? owner.widgets;
      return { parentId: parent?.id ?? null, index: siblings.findIndex((widget) => widget.id === chosen.id) + 1 };
    }
    return { parentId: chosen?.id ?? null, index: (chosen?.children ?? owner.widgets).length };
  };

  return {
    /** Adds into the container chosen (or after the widget chosen), or at the top level when `into` is null. */
    add: (type: WidgetType, into: string | null = selectedId): string =>
      commitScaffoldedWidget((current) => addWidget(current, type, into)),
    /** Adds an instance of an existing Block at an exact sibling position. */
    addBlock: addBlockAt,
    /** Adds a use of a UI Component at an exact sibling position. */
    addComponent: addComponentTo,
    /** Adds an OutSystems-style Layout Pattern at an exact sibling position. */
    addPattern: addPatternTo,
    /** Puts what a drag carries at an exact sibling position: something from the toolbox, or a widget being moved. */
    place: (data: DataTransfer, parentId: string | null, index: number) => {
      const blockId = data.getData(BLOCK_DRAG_TYPE);
      const componentId = data.getData(COMPONENT_DRAG_TYPE);
      const patternId = data.getData(PATTERN_DRAG_TYPE);
      const presetRaw = data.getData(WIDGET_PRESET_DRAG_TYPE);
      const movingId = data.getData(WIDGET_MOVE_TYPE);
      if (blockId) addBlockAt(blockId, parentId, index);
      else if (componentId) addComponentTo(componentId, parentId, index);
      else if (patternId) addPatternTo(patternId, parentId, index);
      else if (presetRaw) {
        try {
          const parsed = JSON.parse(presetRaw) as WidgetPresetPayload;
          if (parsed && parsed.type && parsed.type in WIDGET_DEFS) addPresetTo(parsed, parentId, index);
        } catch {
          // Ignore malformed preset payload.
        }
      } else if (movingId) {
        // Taking it out of its place first moves everything after it up one.
        const siblings = parentId ? findWidget(owner.widgets, parentId)?.children ?? [] : owner.widgets;
        const movingIndex = siblings.findIndex((widget) => widget.id === movingId);
        const at = movingIndex >= 0 && movingIndex < index ? index - 1 : index;
        change((current) => moveWidget(current, movingId, parentId, Math.max(0, at)));
      }
    },
    /** Adds a Block where `add` would put a widget: into the selected container, or after the selected widget. */
    addBlockAtSelection: (blockId: string) => {
      const point = selectionPoint();
      addBlockAt(blockId, point.parentId, point.index);
    },
    /** Adds a use of a UI Component where `add` would put a widget. */
    addComponentAtSelection: (componentId: string) => {
      const point = selectionPoint();
      addComponentTo(componentId, point.parentId, point.index);
    },
    /** Adds an OutSystems-style Layout Pattern where `add` would put a widget. */
    addPatternAtSelection: (patternId: string) => {
      const point = selectionPoint();
      addPatternTo(patternId, point.parentId, point.index);
    },
    /** Adds a preset widget (Heading, Div Block, Section, etc.) at the current selection point. */
    addPresetAtSelection: (preset: WidgetPresetPayload) => {
      const point = selectionPoint();
      addPresetTo(preset, point.parentId, point.index);
    },
    remove: (id: string) => {
      change((current) => removeWidget(current, id));
      if (selectedId === id) select(null);
    },
    duplicate: (id: string) => {
      let created: string | undefined;
      change((current) => {
        const result = duplicateWidget(current, id);
        created = result.widget?.id;
        return result.owner;
      });
      if (created) select(created);
    },
    /** Takes away what a use of a UI Component set itself. */
    resetToComponent: (id: string) => change((current) => resetToComponent(current, id)),
    nudge: (id: string, by: -1 | 1) => change((current) => nudgeWidget(current, id, by)),
    move: (id: string, into: string | null, index: number) => change((current) => moveWidget(current, id, into, index)),
    canHold: (type: WidgetType) => WIDGET_DEFS[type].container,
  };
}
