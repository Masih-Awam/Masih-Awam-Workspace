import { Blocks, Box, Compass, FormInput, Image, List, MousePointerClick, SquareCheck, TextCursorInput, Type, Variable, type LucideIcon } from "lucide-react";
import type { WidgetType } from "@/domain/model";

/** One icon per widget, so the toolbox, the tree and the preview show the same picture for the same thing. */
export const WIDGET_ICONS: Record<WidgetType, LucideIcon> = {
  container: Box,
  form: FormInput,
  text: Type,
  expression: Variable,
  image: Image,
  button: MousePointerClick,
  link: Compass,
  input: TextCursorInput,
  list: List,
  if: SquareCheck,
  blockInstance: Blocks,
};
