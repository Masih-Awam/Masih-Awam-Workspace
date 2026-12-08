import type { ReactNode } from "react";
import { renderRuntimeShadcnDisplay } from "./shadcn-display";
import { renderRuntimeShadcnForm } from "./shadcn-forms";
import type { ShadcnRuntimeParams } from "./shadcn-utils";

export function renderRuntimeShadcnWidget(params: ShadcnRuntimeParams): ReactNode | undefined {
  return renderRuntimeShadcnForm(params) ?? renderRuntimeShadcnDisplay(params);
}
