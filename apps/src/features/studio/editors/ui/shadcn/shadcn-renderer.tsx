import type { ReactNode } from "react";
import { renderShadcnDisplayWidget } from "./shadcn-display";
import { renderShadcnFormWidget } from "./shadcn-forms";
import type { ShadcnRenderParams } from "./shadcn-utils";

/**
 * Renders any of the 68 official shadcn/ui components using Radix UI primitives and Tailwind v4 tokens.
 * Returns `undefined` when the slug is not recognized so the caller can fall back to the primitive renderer.
 */
export function renderShadcnWidget(params: ShadcnRenderParams): ReactNode | undefined {
  return renderShadcnFormWidget(params) ?? renderShadcnDisplayWidget(params);
}
