import { quoteWidgetTextProps } from "./expression";
import { createId, uniqueName } from "./ids";
import type { Widget, WidgetType } from "./model";

function makeWidget(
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

/**
 * Generates clean, styled default child widgets when a compound shadcn/ui container component
 * is dropped onto a screen or block so it renders immediately as a finished UI block.
 */
export function buildShadcnChildren(slug: string, takenNames: readonly string[]): Widget[] {
  const taken = [...takenNames];
  const text = (base: string, value: string, classes: string) =>
    makeWidget("text", base, taken, { text: value, style: "body" }, classes);
  const button = (base: string, label: string, classes: string, variant = "primary") =>
    makeWidget("button", base, taken, { label, variant }, classes);
  const input = (base: string, label: string, placeholder: string) =>
    makeWidget(
      "input",
      base,
      taken,
      { label, inputType: "text", placeholder, required: "false" },
      "flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs placeholder:text-muted-foreground",
    );
  const box = (base: string, classes: string, children: Widget[], layout = "column") =>
    makeWidget("container", base, taken, { layout }, classes, children);

  switch (slug) {
    case "card":
      return [
        box("CardHeader", "flex flex-col gap-1.5", [
          text("CardTitle", "Create project", "text-base font-semibold leading-none tracking-tight text-card-foreground"),
          text("CardDescription", "Deploy your new project in one-click.", "text-sm text-muted-foreground"),
        ]),
        text("CardContent", "Configure your workspace defaults and publish when ready.", "text-sm text-card-foreground"),
        box(
          "CardFooter",
          "flex items-center justify-end gap-2 pt-2",
          [
            button(
              "CancelButton",
              "Cancel",
              "inline-flex h-9 items-center justify-center rounded-md border border-input bg-background px-4 py-2 text-sm font-medium text-foreground shadow-xs hover:bg-accent",
              "outline",
            ),
            button(
              "DeployButton",
              "Deploy",
              "inline-flex h-9 items-center justify-center rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90",
            ),
          ],
          "row",
        ),
      ];
    case "form":
    case "questionnaire":
      return [
        text("FormTitle", slug === "questionnaire" ? "Quick Feedback" : "Account Details", "text-base font-semibold text-card-foreground"),
        box("FormField", "grid gap-1.5", [
          text("FieldLabel", "Full Name", "text-sm font-medium leading-none text-foreground"),
          input("NameInput", "Full Name", "Jane Doe"),
        ]),
        button(
          "SubmitButton",
          "Submit",
          "inline-flex h-9 w-fit items-center justify-center rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90",
        ),
      ];
    case "field":
      return [
        text("FieldLabel", "Username", "text-sm font-medium leading-none text-foreground"),
        input("FieldInput", "Username", "shadcn"),
        text("FieldHelp", "This is your public display name.", "text-xs text-muted-foreground"),
      ];
    case "empty":
      return [
        makeWidget("icon", "EmptyIcon", taken, { name: "folder-open" }, "size-8 text-muted-foreground"),
        text("EmptyTitle", "No projects yet", "text-base font-semibold text-foreground"),
        text("EmptyDescription", "Get started by creating your first project.", "text-sm text-muted-foreground"),
        button(
          "EmptyAction",
          "Create Project",
          "inline-flex h-9 items-center justify-center rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90",
        ),
      ];
    case "dialog":
    case "alert-dialog":
    case "sheet":
    case "drawer":
      return [
        box(
          "DialogContent",
          "flex flex-col gap-3 px-5 py-4",
          [text("BodyText", "Review your changes below before confirming.", "text-sm text-muted-foreground")],
        ),
        box(
          "DialogFooter",
          "flex items-center justify-end gap-2 border-t border-border bg-muted/30 px-5 py-3.5",
          [
            button(
              "CancelBtn",
              "Cancel",
              "inline-flex h-9 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-4 text-xs font-medium text-foreground shadow-xs hover:bg-accent",
              "outline",
            ),
            button(
              "ConfirmBtn",
              "Continue",
              "inline-flex h-9 cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-xs font-medium text-primary-foreground shadow-xs hover:bg-primary/90",
            ),
          ],
          "row",
        ),
      ];
    case "sidebar":
      return [
        text("SidebarBrand", "Workspace", "px-2 py-1 text-sm font-semibold text-foreground"),
        text("NavDashboard", "Dashboard", "rounded-md bg-accent px-2.5 py-1.5 text-sm font-medium text-accent-foreground"),
        text("NavProjects", "Projects", "rounded-md px-2.5 py-1.5 text-sm text-muted-foreground"),
        text("NavSettings", "Settings", "rounded-md px-2.5 py-1.5 text-sm text-muted-foreground"),
      ];
    case "item":
      return [
        box("ItemContent", "flex flex-col gap-0.5", [
          text("ItemTitle", "Notifications", "text-sm font-medium text-foreground"),
          text("ItemSubtitle", "Manage your email preferences.", "text-xs text-muted-foreground"),
        ]),
        button(
          "ItemAction",
          "Configure",
          "inline-flex h-8 items-center justify-center rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground shadow-xs hover:bg-accent",
          "outline",
        ),
      ];
    case "button-group":
      return [
        button("LeftBtn", "Left", "inline-flex h-9 items-center justify-center bg-background px-3 text-sm font-medium text-foreground hover:bg-accent", "outline"),
        button("MiddleBtn", "Middle", "inline-flex h-9 items-center justify-center bg-background px-3 text-sm font-medium text-foreground hover:bg-accent", "outline"),
        button("RightBtn", "Right", "inline-flex h-9 items-center justify-center bg-background px-3 text-sm font-medium text-foreground hover:bg-accent", "outline"),
      ];
    case "input-group":
      return [
        input("SearchInput", "Search", "Search..."),
        button(
          "SearchBtn",
          "Search",
          "inline-flex h-9 shrink-0 items-center justify-center rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90",
        ),
      ];
    case "collapsible":
      return [
        text("CollapsibleItem", "@radix-ui/primitives", "rounded-md border border-border px-3 py-2 font-mono text-xs text-foreground"),
      ];
    case "scroll-area":
      return [
        text("ScrollItem1", "v1.2.0-beta.50 — Initial release", "border-b border-border py-2 text-sm text-foreground"),
        text("ScrollItem2", "v1.2.0-beta.49 — Added dark mode tokens", "border-b border-border py-2 text-sm text-foreground"),
        text("ScrollItem3", "v1.2.0-beta.48 — Improved accessibility", "py-2 text-sm text-foreground"),
      ];
    case "resizable":
      return [
        box("PanelOne", "flex flex-1 items-center justify-center border-r border-border p-6", [
          text("PanelOneText", "One", "text-sm font-semibold text-foreground"),
        ]),
        box("PanelTwo", "flex flex-1 items-center justify-center p-6", [
          text("PanelTwoText", "Two", "text-sm font-semibold text-foreground"),
        ]),
      ];
    case "aspect-ratio":
      return [text("AspectCaption", "16:9 Media Frame", "text-xs font-medium text-muted-foreground")];
    case "message":
      return [
        makeWidget("icon", "SenderAvatar", taken, { name: "user" }, "size-5 shrink-0 text-muted-foreground"),
        box("MessageBody", "flex flex-col gap-1", [
          text("SenderName", "Alex", "text-xs font-semibold text-foreground"),
          text("MessageText", "Everything is styled and ready to customize.", "text-sm text-foreground"),
        ]),
      ];
    case "bubble":
      return [text("BubbleText", "Hey! This bubble is styled with shadcn tokens.", "text-sm text-foreground")];
    case "attachment":
      return [
        makeWidget("icon", "FileIcon", taken, { name: "paperclip" }, "size-4 shrink-0 text-muted-foreground"),
        text("FileName", "design-spec.pdf", "text-xs font-medium text-foreground"),
      ];
    case "trace":
      return [
        text("TraceLine1", "[INFO] GET /api/v1/projects 200 OK (12ms)", "font-mono text-xs text-foreground"),
        text("TraceLine2", "[TRACE] traceparent=00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01", "font-mono text-xs text-muted-foreground"),
      ];
    case "direction":
      return [
        text("DirectionSample", "Content flows according to the active reading direction (LTR / RTL).", "rounded-md border border-border bg-card p-3 text-sm text-card-foreground"),
      ];
    case "message-scroller":
      return [
        box("MessageRow1", "flex items-start gap-3 rounded-lg border border-border bg-background p-3 text-sm", [
          text("Sender1", "Alex", "text-xs font-semibold text-foreground"),
          text("Body1", "Welcome! Drag any shadcn component from the Toolbox.", "text-sm text-muted-foreground"),
        ]),
        box("MessageRow2", "flex items-start gap-3 rounded-lg border border-border bg-background p-3 text-sm", [
          text("Sender2", "You", "text-xs font-semibold text-foreground"),
          text("Body2", "Looks clean and styled out of the box.", "text-sm text-muted-foreground"),
        ]),
      ];
    default:
      return [];
  }
}
