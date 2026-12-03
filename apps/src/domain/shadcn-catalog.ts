import { createId } from "./ids";
import type { UiComponentElement, WidgetType } from "./model";
import { WIDGET_DEFS } from "./widgets";

/**
 * Specification for a built-in shadcn/ui component in the Design System catalog.
 */
export interface ShadcnComponentSpec {
  slug: string;
  name: string;
  widget: WidgetType;
  classes: string;
  defaults?: Readonly<Record<string, string>>;
}

/**
 * All 65 official shadcn/ui `registry:ui` components from https://ui.shadcn.com/r/index.json,
 * styled with shadcn/ui Tailwind v4 semantic tokens.
 */
export const SHADCN_UI_COMPONENTS: readonly ShadcnComponentSpec[] = [
  { slug: "accordion", name: "Accordion", widget: "container", classes: "divide-y divide-border rounded-md border border-border bg-card text-card-foreground" },
  { slug: "alert", name: "Alert", widget: "container", classes: "relative w-full rounded-lg border border-border bg-card px-4 py-3 text-sm text-card-foreground" },
  { slug: "alert-dialog", name: "AlertDialog", widget: "container", classes: "grid gap-4 rounded-lg border border-border bg-background p-6 text-foreground shadow-lg" },
  { slug: "aspect-ratio", name: "AspectRatio", widget: "container", classes: "relative w-full overflow-hidden rounded-md bg-muted" },
  { slug: "attachment", name: "Attachment", widget: "container", classes: "inline-flex items-center gap-2 rounded-md border border-border bg-muted/50 px-3 py-1.5 text-sm text-foreground" },
  { slug: "avatar", name: "Avatar", widget: "image", classes: "size-10 shrink-0 overflow-hidden rounded-full border border-border bg-muted object-cover" },
  { slug: "badge", name: "Badge", widget: "text", classes: "inline-flex items-center rounded-md border border-transparent bg-primary px-2.5 py-0.5 text-xs font-semibold text-primary-foreground", defaults: { text: "Badge" } },
  { slug: "breadcrumb", name: "Breadcrumb", widget: "container", classes: "flex flex-wrap items-center gap-1.5 text-sm text-muted-foreground", defaults: { layout: "row" } },
  { slug: "bubble", name: "Bubble", widget: "container", classes: "max-w-[80%] rounded-2xl bg-muted px-4 py-2.5 text-sm text-foreground" },
  { slug: "button", name: "Button", widget: "button", classes: "inline-flex h-9 items-center justify-center gap-2 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90", defaults: { label: "Button", variant: "primary" } },
  { slug: "button-group", name: "ButtonGroup", widget: "container", classes: "inline-flex items-center divide-x divide-border overflow-hidden rounded-md border border-border", defaults: { layout: "row" } },
  { slug: "calendar", name: "Calendar", widget: "container", classes: "rounded-md border border-border bg-card p-3 text-card-foreground" },
  { slug: "card", name: "Card", widget: "container", classes: "flex flex-col gap-4 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm" },
  { slug: "carousel", name: "Carousel", widget: "list", classes: "relative flex w-full gap-4 overflow-x-auto rounded-lg" },
  { slug: "chart", name: "Chart", widget: "container", classes: "flex aspect-video flex-col justify-center rounded-lg border border-border bg-card p-4 text-xs text-card-foreground" },
  { slug: "checkbox", name: "Checkbox", widget: "input", classes: "size-4 shrink-0 rounded-sm border border-primary text-primary shadow-xs", defaults: { label: "Checkbox", inputType: "text" } },
  { slug: "code-block", name: "CodeBlock", widget: "text", classes: "block w-full overflow-x-auto rounded-lg border border-border bg-muted p-4 font-mono text-xs text-foreground", defaults: { text: "const value = true;" } },
  { slug: "collapsible", name: "Collapsible", widget: "container", classes: "flex flex-col gap-2" },
  { slug: "combobox", name: "Combobox", widget: "input", classes: "flex h-9 w-full items-center justify-between rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs", defaults: { label: "Combobox", placeholder: "Select option..." } },
  { slug: "command", name: "Command", widget: "container", classes: "flex flex-col overflow-hidden rounded-md border border-border bg-popover text-popover-foreground shadow-md" },
  { slug: "context-menu", name: "ContextMenu", widget: "container", classes: "min-w-40 overflow-hidden rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md" },
  { slug: "dialog", name: "Dialog", widget: "container", classes: "grid w-full max-w-lg gap-4 rounded-lg border border-border bg-background p-6 text-foreground shadow-lg" },
  { slug: "direction", name: "Direction", widget: "container", classes: "flex flex-col gap-2" },
  { slug: "drawer", name: "Drawer", widget: "container", classes: "flex flex-col rounded-t-xl border border-border bg-background p-4 text-foreground shadow-lg" },
  { slug: "dropdown-menu", name: "DropdownMenu", widget: "container", classes: "min-w-40 overflow-hidden rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md" },
  { slug: "empty", name: "Empty", widget: "container", classes: "flex flex-col items-center justify-center gap-2 rounded-lg border border-dashed border-border p-8 text-center text-sm text-muted-foreground" },
  { slug: "field", name: "Field", widget: "container", classes: "grid gap-1.5" },
  { slug: "form", name: "Form", widget: "form", classes: "grid gap-4 rounded-lg border border-border bg-card p-4 text-card-foreground" },
  { slug: "hover-card", name: "HoverCard", widget: "container", classes: "w-64 rounded-md border border-border bg-popover p-4 text-popover-foreground shadow-md" },
  { slug: "input", name: "Input", widget: "input", classes: "h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs placeholder:text-muted-foreground", defaults: { label: "Label", inputType: "text", required: "false" } },
  { slug: "input-group", name: "InputGroup", widget: "container", classes: "flex w-full items-center overflow-hidden rounded-md border border-input bg-background shadow-xs", defaults: { layout: "row" } },
  { slug: "input-otp", name: "InputOTP", widget: "input", classes: "h-9 w-28 rounded-md border border-input bg-background px-3 text-center font-mono text-sm tracking-widest text-foreground", defaults: { label: "Verification code", placeholder: "000000" } },
  { slug: "item", name: "Item", widget: "container", classes: "flex items-center gap-3 rounded-md border border-border bg-card p-3 text-sm text-card-foreground", defaults: { layout: "row" } },
  { slug: "kbd", name: "Kbd", widget: "text", classes: "inline-flex h-5 items-center rounded border border-border bg-muted px-1.5 font-mono text-[11px] font-medium text-muted-foreground", defaults: { text: "⌘K" } },
  { slug: "label", name: "Label", widget: "text", classes: "text-sm font-medium leading-none text-foreground", defaults: { text: "Label" } },
  { slug: "marker", name: "Marker", widget: "text", classes: "inline-flex items-center rounded-full bg-secondary px-2 py-0.5 text-xs font-medium text-secondary-foreground", defaults: { text: "1" } },
  { slug: "menubar", name: "Menubar", widget: "container", classes: "flex h-9 items-center gap-1 rounded-md border border-border bg-background p-1 shadow-xs", defaults: { layout: "row" } },
  { slug: "message", name: "Message", widget: "container", classes: "flex items-start gap-3 rounded-lg border border-border bg-card p-3 text-sm text-card-foreground" },
  { slug: "message-scroller", name: "MessageScroller", widget: "list", classes: "flex max-h-96 flex-col gap-3 overflow-y-auto p-2" },
  { slug: "native-select", name: "NativeSelect", widget: "input", classes: "h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs", defaults: { label: "Select", placeholder: "Choose..." } },
  { slug: "navigation-menu", name: "NavigationMenu", widget: "container", classes: "flex items-center gap-1 text-sm font-medium text-foreground", defaults: { layout: "row" } },
  { slug: "pagination", name: "Pagination", widget: "container", classes: "flex w-full items-center justify-center gap-1", defaults: { layout: "row" } },
  { slug: "popover", name: "Popover", widget: "container", classes: "w-72 rounded-md border border-border bg-popover p-4 text-popover-foreground shadow-md" },
  { slug: "progress", name: "Progress", widget: "container", classes: "relative h-2 w-full overflow-hidden rounded-full bg-primary/20" },
  { slug: "questionnaire", name: "Questionnaire", widget: "form", classes: "grid gap-4 rounded-lg border border-border bg-card p-5 text-card-foreground" },
  { slug: "radio-group", name: "RadioGroup", widget: "container", classes: "grid gap-2 text-sm text-foreground" },
  { slug: "resizable", name: "Resizable", widget: "container", classes: "flex h-full w-full overflow-hidden rounded-lg border border-border", defaults: { layout: "row" } },
  { slug: "scroll-area", name: "ScrollArea", widget: "container", classes: "relative overflow-auto rounded-md border border-border" },
  { slug: "select", name: "Select", widget: "input", classes: "flex h-9 w-full items-center justify-between rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs", defaults: { label: "Select", placeholder: "Select an option" } },
  { slug: "separator", name: "Separator", widget: "container", classes: "h-px w-full shrink-0 bg-border" },
  { slug: "sheet", name: "Sheet", widget: "container", classes: "flex flex-col gap-4 border-l border-border bg-background p-6 text-foreground shadow-lg" },
  { slug: "sidebar", name: "Sidebar", widget: "container", classes: "flex h-full w-64 flex-col gap-2 border-r border-border bg-card p-3 text-card-foreground" },
  { slug: "skeleton", name: "Skeleton", widget: "container", classes: "h-4 w-full animate-pulse rounded-md bg-muted" },
  { slug: "slider", name: "Slider", widget: "input", classes: "w-full accent-primary", defaults: { label: "Slider", inputType: "number" } },
  { slug: "sonner", name: "Sonner", widget: "container", classes: "flex items-center gap-3 rounded-lg border border-border bg-background px-4 py-3 text-sm text-foreground shadow-lg" },
  { slug: "spinner", name: "Spinner", widget: "text", classes: "inline-flex items-center text-sm text-muted-foreground", defaults: { text: "Loading..." } },
  { slug: "switch", name: "Switch", widget: "input", classes: "inline-flex h-5 w-9 shrink-0 items-center rounded-full border border-transparent bg-input shadow-xs", defaults: { label: "Switch", inputType: "text" } },
  { slug: "table", name: "Table", widget: "list", classes: "w-full divide-y divide-border overflow-hidden rounded-md border border-border bg-card text-sm text-card-foreground" },
  { slug: "tabs", name: "Tabs", widget: "container", classes: "flex flex-col gap-2" },
  { slug: "textarea", name: "Textarea", widget: "input", classes: "min-h-20 w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground shadow-xs placeholder:text-muted-foreground", defaults: { label: "Textarea", placeholder: "Type here..." } },
  { slug: "toast", name: "Toast", widget: "container", classes: "flex items-center justify-between gap-4 rounded-md border border-border bg-background p-4 text-sm text-foreground shadow-lg" },
  { slug: "toggle", name: "Toggle", widget: "button", classes: "inline-flex h-9 items-center justify-center rounded-md border border-input bg-transparent px-3 text-sm font-medium text-foreground hover:bg-accent hover:text-accent-foreground", defaults: { label: "Toggle", variant: "outline" } },
  { slug: "toggle-group", name: "ToggleGroup", widget: "container", classes: "inline-flex items-center gap-1 rounded-md border border-border p-1", defaults: { layout: "row" } },
  { slug: "tooltip", name: "Tooltip", widget: "text", classes: "inline-block rounded-md bg-primary px-3 py-1.5 text-xs text-primary-foreground shadow-sm", defaults: { text: "Tooltip" } },
  { slug: "trace", name: "Trace", widget: "container", classes: "grid gap-2 rounded-lg border border-border bg-muted/40 p-3 font-mono text-xs text-foreground" },
];

/** Builds a `UiComponentElement` from a shadcn/ui catalog specification. */
export function buildShadcnUiComponent(spec: ShadcnComponentSpec): UiComponentElement {
  const def = WIDGET_DEFS[spec.widget];
  return {
    id: createId(),
    name: spec.name,
    kind: "uiComponent",
    widget: spec.widget,
    shadcn: spec.slug,
    props: { ...def.defaults, ...spec.defaults },
    classes: spec.classes,
  };
}
