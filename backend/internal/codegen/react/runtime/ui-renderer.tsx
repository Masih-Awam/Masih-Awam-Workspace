import type { ReactNode } from "react";
import { renderRuntimeUiDisplay } from "./ui-display";
import { renderRuntimeUiForm } from "./ui-forms";
import type { UiRuntimeParams } from "./ui-utils";

export function renderRuntimeUiWidget(params: UiRuntimeParams): ReactNode | undefined {
  return renderRuntimeUiForm(params) ?? renderRuntimeUiDisplay(params);
}
