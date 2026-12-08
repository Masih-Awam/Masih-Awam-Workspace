import type { WidgetField } from "./widgets";

const BUTTON_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "secondary", label: "Secondary" },
  { id: "outline", label: "Outline" },
  { id: "ghost", label: "Ghost" },
  { id: "destructive", label: "Destructive" },
  { id: "link", label: "Link" },
] as const;

const BUTTON_SIZES = [
  { id: "default", label: "Default" },
  { id: "sm", label: "Small" },
  { id: "lg", label: "Large" },
  { id: "icon", label: "Icon" },
] as const;

const BADGE_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "secondary", label: "Secondary" },
  { id: "outline", label: "Outline" },
  { id: "destructive", label: "Destructive" },
] as const;

const ALERT_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "destructive", label: "Destructive" },
] as const;

const TYPOGRAPHY_LEVELS = [
  { id: "h1", label: "Heading 1" },
  { id: "h2", label: "Heading 2" },
  { id: "h3", label: "Heading 3" },
  { id: "h4", label: "Heading 4" },
  { id: "p", label: "Paragraph" },
  { id: "lead", label: "Lead" },
  { id: "muted", label: "Muted" },
  { id: "blockquote", label: "Blockquote" },
] as const;

const CHART_TYPES = [
  { id: "bar", label: "Bar" },
  { id: "line", label: "Line" },
  { id: "area", label: "Area" },
] as const;

const SHEET_SIDES = [
  { id: "right", label: "Right" },
  { id: "left", label: "Left" },
  { id: "top", label: "Top" },
  { id: "bottom", label: "Bottom" },
] as const;

const ORIENTATIONS = [
  { id: "horizontal", label: "Horizontal" },
  { id: "vertical", label: "Vertical" },
] as const;

const ORIENTATIONS_VERTICAL_FIRST = [
  { id: "vertical", label: "Vertical" },
  { id: "horizontal", label: "Horizontal" },
] as const;

const BOOLEAN_CHOICES = [
  { id: "true", label: "Yes" },
  { id: "false", label: "No" },
] as const;

const ON_CHANGE: WidgetField = { key: "onChange", label: "On Change", kind: "clientAction" };

/** Extra Settings fields exposed in PropertiesPanel when a widget uses a shadcn/ui component. */
export function shadcnFieldsFor(slug: string | undefined): readonly WidgetField[] {
  switch (slug) {
    case "button":
      return [
        { key: "variant", label: "Variant", kind: "choice", options: BUTTON_VARIANTS },
        { key: "size", label: "Size", kind: "choice", options: BUTTON_SIZES },
      ];
    case "badge":
      return [{ key: "variant", label: "Variant", kind: "choice", options: BADGE_VARIANTS }];
    case "typography":
      return [{ key: "level", label: "Level", kind: "choice", options: TYPOGRAPHY_LEVELS }];
    case "alert":
      return [
        { key: "title", label: "Title", kind: "expression" },
        { key: "description", label: "Description", kind: "expression" },
        { key: "variant", label: "Variant", kind: "choice", options: ALERT_VARIANTS },
      ];
    case "checkbox":
    case "switch":
      return [{ key: "checked", label: "Checked", kind: "choice", options: BOOLEAN_CHOICES }, ON_CHANGE];
    case "toggle":
      return [{ key: "pressed", label: "Pressed", kind: "choice", options: BOOLEAN_CHOICES }, ON_CHANGE];
    case "slider":
      return [
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS },
        { key: "value", label: "Value", kind: "expression" },
        { key: "min", label: "Min", kind: "expression" },
        { key: "max", label: "Max", kind: "expression" },
        ON_CHANGE,
      ];
    case "input":
    case "textarea":
      return [ON_CHANGE];
    case "input-otp":
      return [
        { key: "length", label: "Length", kind: "expression" },
        { key: "value", label: "Value", kind: "expression" },
        ON_CHANGE,
      ];
    case "select":
    case "native-select":
    case "combobox":
      return [{ key: "options", label: "Options", kind: "listEditor", listSchema: "options" }, ON_CHANGE];
    case "radio-group":
      return [
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS_VERTICAL_FIRST },
        { key: "variable", label: "Variable", kind: "variable", placeholder: "Where selection goes" },
        { key: "value", label: "Default", kind: "expression" },
        { key: "options", label: "Options", kind: "listEditor", listSchema: "options" },
        ON_CHANGE,
      ];
    case "calendar":
    case "date-picker":
      return [
        { key: "variable", label: "Variable", kind: "variable", placeholder: "Where date goes" },
        { key: "placeholder", label: "Placeholder", kind: "expression" },
        ON_CHANGE,
      ];
    case "tabs":
      return [
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS },
        { key: "value", label: "Active Tab", kind: "expression" },
        { key: "items", label: "Tabs", kind: "listEditor", listSchema: "tabs" },
        ON_CHANGE,
      ];
    case "accordion":
      return [{ key: "items", label: "Items", kind: "listEditor", listSchema: "accordion" }];
    case "table":
      return [{ key: "columns", label: "Columns", kind: "listEditor", listSchema: "strings" }];
    case "data-table":
      return [
        { key: "placeholder", label: "Search hint", kind: "expression" },
        { key: "columns", label: "Columns", kind: "listEditor", listSchema: "strings" },
      ];
    case "chart":
      return [
        { key: "title", label: "Title", kind: "expression" },
        { key: "chartType", label: "Chart Type", kind: "choice", options: CHART_TYPES },
        { key: "source", label: "Source", kind: "expression", placeholder: "Optional list variable" },
        { key: "labelField", label: "Label field", kind: "expression", placeholder: 'e.g. "label"' },
        { key: "valueField", label: "Value field", kind: "expression", placeholder: 'e.g. "value"' },
        { key: "data", label: "Sample Data", kind: "listEditor", listSchema: "chart" },
      ];
    case "progress":
      return [{ key: "value", label: "Value (%)", kind: "expression" }];
    case "avatar":
      return [{ key: "fallback", label: "Fallback", kind: "expression", placeholder: '"CN"' }];
    case "sheet":
      return [
        { key: "side", label: "Side", kind: "choice", options: SHEET_SIDES },
        { key: "description", label: "Description", kind: "expression" },
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
      ];
    case "dialog":
    case "alert-dialog":
    case "drawer":
      return [
        { key: "description", label: "Description", kind: "expression" },
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
      ];
    case "popover":
    case "hover-card":
    case "toast":
    case "sonner":
      return [
        { key: "title", label: "Title", kind: "expression" },
        { key: "description", label: "Description", kind: "expression" },
        { key: "triggerLabel", label: "Action / Trigger", kind: "expression" },
      ];
    case "tooltip":
      return [{ key: "triggerLabel", label: "Trigger", kind: "expression" }];
    case "dropdown-menu":
    case "context-menu":
      return [
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
        { key: "items", label: "Menu Items", kind: "listEditor", listSchema: "strings" },
        { key: "onClick", label: "On Select", kind: "clientAction" },
      ];
    case "collapsible":
      return [
        { key: "title", label: "Title", kind: "expression" },
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
      ];
    case "breadcrumb":
    case "menubar":
      return [{ key: "items", label: "Items", kind: "listEditor", listSchema: "strings" }];
    case "navigation-menu":
    case "toggle-group":
      return [
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS },
        { key: "items", label: "Items", kind: "listEditor", listSchema: "strings" },
      ];
    case "button-group":
    case "resizable":
      return [{ key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS }];
    case "field":
      return [{ key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS_VERTICAL_FIRST }];
    case "command":
      return [
        { key: "placeholder", label: "Placeholder", kind: "expression" },
        { key: "items", label: "Commands", kind: "listEditor", listSchema: "strings" },
        { key: "onClick", label: "On Select", kind: "clientAction" },
      ];
    case "pagination":
      return [
        { key: "page", label: "Page", kind: "expression" },
        { key: "totalPages", label: "Total Pages", kind: "expression" },
        { key: "variable", label: "Variable", kind: "variable", placeholder: "Where page goes" },
        ON_CHANGE,
      ];
    case "carousel":
      return [{ key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS }];
    case "separator":
      return [{ key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS }];
    default:
      return [];
  }
}
