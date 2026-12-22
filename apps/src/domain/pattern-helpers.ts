import { quoteWidgetTextProps } from "./expression";
import { createId, uniqueName } from "./ids";
import type { Widget, WidgetType } from "./model";

export type LayoutPatternIcon =
  | "cols2"
  | "cols3"
  | "cols4"
  | "appShell"
  | "sidebar"
  | "topbar"
  | "userProfile"
  | "loginScreen"
  | "signupScreen"
  | "resetPasswordScreen"
  | "pageHeader"
  | "statCards"
  | "dataTableCard"
  | "activityFeed"
  | "notificationCenter"
  | "settingsCard"
  | "emptyState"
  | "siteHeader"
  | "heroSection"
  | "logoCloud"
  | "featureGrid"
  | "pricingSection"
  | "ctaBanner"
  | "siteFooter";

export interface PatternBuildContext {
  defaultScreenId?: string;
  screens?: readonly { id: string; name: string }[];
}

export interface LayoutPatternSpec {
  id: string;
  name: string;
  description: string;
  group: "patterns" | "blocks";
  icon: LayoutPatternIcon;
  build: (takenNames: readonly string[], ctx?: PatternBuildContext) => Widget;
}

export function matchScreenId(
  ctx: PatternBuildContext | undefined,
  keywords: readonly string[],
  fallbackToDefault = true,
): string | undefined {
  const screens = ctx?.screens ?? [];
  for (const kw of keywords) {
    const q = kw.toLowerCase();
    const found = screens.find((s) => s.name.toLowerCase().includes(q));
    if (found) return found.id;
  }
  return fallbackToDefault ? ctx?.defaultScreenId : undefined;
}

export function makeModalDialog(
  baseName: string,
  domId: string,
  title: string,
  taken: string[],
  fields: readonly { baseName: string; label: string; placeholder: string; inputType?: string }[],
  submitLabel: string,
  feedbackMessage: string,
): Widget {
  const fieldNodes = fields.map((f) =>
    makeNode("container", `${f.baseName}Field`, taken, { layout: "column" }, "flex flex-col gap-1.5", [
      makeNode("text", `${f.baseName}Label`, taken, { text: f.label, style: "body" }, "text-xs font-medium text-foreground"),
      makeNode(
        "input",
        `${f.baseName}Input`,
        taken,
        { inputType: f.inputType ?? "text", placeholder: f.placeholder, ariaLabel: f.label, variable: `${baseName}Draft.${f.baseName}` },
        INPUT_CLS,
      ),
    ]),
  );
  const footer = makeNode("container", `${baseName}Footer`, taken, { layout: "row" }, "flex items-center justify-end gap-2 border-t border-border bg-muted/30 px-5 py-3.5", [
    makeNode(
      "button",
      `${baseName}CancelBtn`,
      taken,
      { label: "Cancel", variant: "outline", closeDialogId: domId },
      "inline-flex h-9 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-4 text-xs font-medium text-foreground shadow-xs hover:bg-accent",
    ),
    makeNode(
      "button",
      `${baseName}SubmitBtn`,
      taken,
      { label: submitLabel, variant: "default", closeDialogId: domId, feedbackMessage },
      "inline-flex h-9 cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-xs font-medium text-primary-foreground shadow-xs hover:bg-primary/90",
    ),
  ]);
  return makeNode(
    "dialog",
    baseName,
    taken,
    { open: "False", title, domId, patternId: "modal-dialog" },
    "relative w-full max-w-md overflow-hidden rounded-xl border border-border bg-card text-card-foreground shadow-xl",
    [
      makeNode("container", `${baseName}Content`, taken, { layout: "column" }, "flex flex-col gap-4 px-5 py-4", fieldNodes),
      footer,
    ],
  );
}

export const DEFAULT_BRAND_LOGO_SRC =
  '"data:image/svg+xml,%3Csvg xmlns=%27http://www.w3.org/2000/svg%27 viewBox=%270 0 32 32%27 fill=%27none%27%3E%3Crect width=%2732%27 height=%2732%27 rx=%278%27 fill=%27%2318181b%27/%3E%3Cpath d=%27M10 21V11l6 5 6-5v10%27 stroke=%27%23ffffff%27 stroke-width=%272.2%27 stroke-linecap=%27round%27 stroke-linejoin=%27round%27/%3E%3C/svg%3E"';

export const INPUT_CLS =
  "flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs placeholder:text-muted-foreground outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50";

export function makeNode(
  type: WidgetType,
  baseName: string,
  taken: string[],
  props: Record<string, string>,
  classes: string,
  children: Widget[] = [],
): Widget {
  const name = uniqueName(baseName, taken);
  taken.push(name);
  return { id: createId(), type, name, props: quoteWidgetTextProps(props, type), classes, children };
}
