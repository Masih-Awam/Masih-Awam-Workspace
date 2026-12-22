import {
  AppWindow,
  Blocks,
  Box,
  Columns2,
  Compass,
  Component,
  Folder,
  FormInput,
  Image,
  LayoutGrid,
  LayoutTemplate,
  List,
  MousePointerClick,
  PanelLeft,
  PanelTop,
  PenTool,
  Rows2,
  Shapes,
  SquareCheck,
  TextCursorInput,
  Type,
  UserCircle,
  Variable,
  Video,
  type LucideIcon,
} from "lucide-react";
import type { Widget, WidgetType } from "@/domain/model";
import { WIDGET_DEFS } from "@/domain/widgets";
import { shadcnIcon } from "./shadcn/shadcn-icons";

export type WidgetVisualKind = "template" | "component" | "layout" | "element";

export interface WidgetTreeVisual {
  icon: LucideIcon;
  colorClass: string;
  kind: WidgetVisualKind;
  kindLabel: string;
}

/** One icon per widget, so the toolbox, the tree and the preview show the same picture for the same thing. */
export const WIDGET_ICONS: Record<WidgetType, LucideIcon> = {
  container: Box,
  folder: Folder,
  form: FormInput,
  text: Type,
  expression: Variable,
  image: Image,
  video: Video,
  svg: PenTool,
  icon: Shapes,
  dialog: PanelTop,
  button: MousePointerClick,
  link: Compass,
  input: TextCursorInput,
  list: List,
  if: SquareCheck,
  blockInstance: Blocks,
};

const TEMPLATE_SHELL_ROLES = new Set(["shell", "sidebar", "topbar", "page-header", "auth-screen", "hero", "user-menu"]);

/** Resolves a distinct icon + semantic color tier so Templates, UI Components, Layouts, and Elements read at first glance. */
export function resolveWidgetTreeVisual(widget: Widget): WidgetTreeVisual {
  const props = widget.props ?? {};
  const patternId = props.patternId?.trim();
  const shellRole = props.shellRole?.trim();
  const uiComponent = props.uiComponent?.trim();

  if (patternId || (shellRole && TEMPLATE_SHELL_ROLES.has(shellRole))) {
    const icon =
      patternId === "sidebar" || shellRole === "sidebar"
        ? PanelLeft
        : patternId === "user-profile" || shellRole === "user-menu"
          ? UserCircle
          : LayoutTemplate;
    return {
      icon,
      colorClass: "text-amber-500 dark:text-amber-400",
      kind: "template",
      kindLabel: "Template",
    };
  }

  if (uiComponent) {
    return {
      icon: shadcnIcon(uiComponent, Component),
      colorClass: "text-violet-500 dark:text-violet-400",
      kind: "component",
      kindLabel: "UI Component",
    };
  }
  if (widget.type === "blockInstance" || shellRole === "password-group") {
    return {
      icon: Component,
      colorClass: "text-violet-500 dark:text-violet-400",
      kind: "component",
      kindLabel: "UI Component",
    };
  }
  if (shellRole === "brand") {
    return {
      icon: AppWindow,
      colorClass: "text-violet-500 dark:text-violet-400",
      kind: "component",
      kindLabel: "UI Component",
    };
  }
  if (shellRole === "user-menu") {
    return {
      icon: UserCircle,
      colorClass: "text-violet-500 dark:text-violet-400",
      kind: "component",
      kindLabel: "UI Component",
    };
  }

  if (WIDGET_DEFS[widget.type].container) {
    let icon = WIDGET_ICONS[widget.type];
    if (widget.type === "container") {
      const layout = props.layout?.trim();
      icon = layout === "grid" ? LayoutGrid : layout === "row" ? Columns2 : layout === "column" ? Rows2 : Box;
    }
    return {
      icon,
      colorClass: "text-emerald-500 dark:text-emerald-400",
      kind: "layout",
      kindLabel: "Layout",
    };
  }

  return {
    icon: WIDGET_ICONS[widget.type],
    colorClass: "text-muted-foreground",
    kind: "element",
    kindLabel: WIDGET_DEFS[widget.type].label,
  };
}
