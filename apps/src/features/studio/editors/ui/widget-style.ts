import { Blocks, Box, Compass, Folder, FormInput, Image, List, MousePointerClick, PanelTop, PenTool, Shapes, SquareCheck, TextCursorInput, Type, Variable, Video, type LucideIcon } from "lucide-react";
import type { WidgetType } from "@/domain/model";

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
