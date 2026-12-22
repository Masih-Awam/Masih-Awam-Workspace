import type { WidgetField } from "./widgets";
import { TABLE_STYLE_OPTIONS } from "@/features/studio/editors/ui/shadcn/table-variant";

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
  { id: "icon-sm", label: "Icon Small" },
  { id: "icon-lg", label: "Icon Large" },
] as const;

const TOGGLE_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "outline", label: "Outline" },
] as const;

const TOGGLE_SIZES = [
  { id: "default", label: "Default" },
  { id: "sm", label: "Small" },
  { id: "lg", label: "Large" },
] as const;

const TOGGLE_GROUP_TYPES = [
  { id: "single", label: "Single" },
  { id: "multiple", label: "Multiple" },
] as const;

const BADGE_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "secondary", label: "Secondary" },
  { id: "outline", label: "Outline" },
  { id: "destructive", label: "Destructive" },
  { id: "success", label: "Success" },
  { id: "warning", label: "Warning" },
  { id: "info", label: "Info" },
] as const;

const ALERT_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "destructive", label: "Destructive" },
  { id: "success", label: "Success" },
  { id: "warning", label: "Warning" },
  { id: "info", label: "Info" },
] as const;

const TOAST_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "success", label: "Success" },
  { id: "info", label: "Info" },
  { id: "warning", label: "Warning" },
  { id: "error", label: "Error" },
  { id: "loading", label: "Loading" },
] as const;

const TOAST_POSITIONS = [
  { id: "bottom-right", label: "Bottom Right" },
  { id: "bottom-left", label: "Bottom Left" },
  { id: "top-right", label: "Top Right" },
  { id: "top-left", label: "Top Left" },
  { id: "top-center", label: "Top Center" },
  { id: "bottom-center", label: "Bottom Center" },
] as const;

const PROGRESS_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "success", label: "Success" },
  { id: "warning", label: "Warning" },
  { id: "destructive", label: "Destructive" },
] as const;

const COMPACT_SIZES = [
  { id: "default", label: "Default" },
  { id: "sm", label: "Small" },
] as const;

const THREE_SIZES = [
  { id: "sm", label: "Small" },
  { id: "default", label: "Default" },
  { id: "lg", label: "Large" },
] as const;

const SKELETON_VARIANTS = [
  { id: "card", label: "Card" },
  { id: "text", label: "Text" },
  { id: "avatar", label: "Avatar" },
  { id: "list", label: "List" },
] as const;

const TABS_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "line", label: "Line" },
] as const;

const ACCORDION_TYPES = [
  { id: "single", label: "Single" },
  { id: "multiple", label: "Multiple" },
] as const;

const OVERLAY_SIZES = [
  { id: "sm", label: "Small" },
  { id: "md", label: "Medium" },
  { id: "lg", label: "Large" },
  { id: "xl", label: "Extra Large" },
] as const;

const ALERT_DIALOG_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "destructive", label: "Destructive" },
] as const;

const AVATAR_STATUSES = [
  { id: "none", label: "None" },
  { id: "online", label: "Online" },
  { id: "offline", label: "Offline" },
  { id: "busy", label: "Busy" },
] as const;

const TABLE_DENSITIES = [
  { id: "default", label: "Default" },
  { id: "compact", label: "Compact" },
  { id: "comfortable", label: "Comfortable" },
] as const;

const TOOLTIP_SIDES = [
  { id: "top", label: "Top" },
  { id: "right", label: "Right" },
  { id: "bottom", label: "Bottom" },
  { id: "left", label: "Left" },
] as const;

const CHECKBOX_STATES = [
  { id: "false", label: "Unchecked" },
  { id: "true", label: "Checked" },
  { id: "indeterminate", label: "Indeterminate" },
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
  { id: "pie", label: "Pie" },
  { id: "donut", label: "Donut" },
] as const;

const SIDEBAR_VARIANTS = [
  { id: "sidebar", label: "Sidebar" },
  { id: "floating", label: "Floating" },
  { id: "inset", label: "Inset" },
] as const;

const SIDEBAR_COLLAPSIBLE = [
  { id: "offcanvas", label: "Offcanvas" },
  { id: "icon", label: "Icon" },
  { id: "none", label: "None" },
] as const;

const SIDEBAR_SIDES = [
  { id: "left", label: "Left" },
  { id: "right", label: "Right" },
] as const;

const SURFACE_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "outline", label: "Outline" },
  { id: "muted", label: "Muted" },
] as const;

const ITEM_SIZES = [
  { id: "default", label: "Default" },
  { id: "sm", label: "Small" },
  { id: "xs", label: "Extra Small" },
] as const;

const CALENDAR_MODES = [
  { id: "single", label: "Single" },
  { id: "range", label: "Range" },
  { id: "multiple", label: "Multiple" },
] as const;

const ASPECT_RATIOS = [
  { id: "16/9", label: "16:9" },
  { id: "4/3", label: "4:3" },
  { id: "1/1", label: "1:1" },
  { id: "21/9", label: "21:9" },
  { id: "3/2", label: "3:2" },
] as const;

const POPOVER_ALIGNS = [
  { id: "start", label: "Start" },
  { id: "center", label: "Center" },
  { id: "end", label: "End" },
] as const;

const DIRECTIONS = [
  { id: "ltr", label: "LTR" },
  { id: "rtl", label: "RTL" },
] as const;

const SCROLL_ORIENTATIONS = [
  { id: "both", label: "Both" },
  { id: "vertical", label: "Vertical" },
  { id: "horizontal", label: "Horizontal" },
] as const;

const BREADCRUMB_SEPARATORS = [
  { id: "chevron", label: "Chevron" },
  { id: "slash", label: "Slash" },
  { id: "dot", label: "Dot" },
] as const;

const BUBBLE_VARIANTS = [
  { id: "incoming", label: "Incoming" },
  { id: "outgoing", label: "Outgoing" },
] as const;

const MARKER_VARIANTS = [
  { id: "default", label: "Default" },
  { id: "primary", label: "Primary" },
  { id: "success", label: "Success" },
  { id: "warning", label: "Warning" },
  { id: "destructive", label: "Destructive" },
] as const;

const TRACE_STATUSES = [
  { id: "default", label: "Default" },
  { id: "running", label: "Running" },
  { id: "success", label: "Success" },
  { id: "warning", label: "Warning" },
  { id: "error", label: "Error" },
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
  { id: "false", label: "No" },
  { id: "true", label: "Yes" },
] as const;

const BOOLEAN_TRUE_FIRST = [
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
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "loading", label: "Loading", kind: "choice", options: BOOLEAN_CHOICES },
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
      return [
        { key: "checked", label: "Checked", kind: "choice", options: CHECKBOX_STATES },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "invalid", label: "Invalid", kind: "choice", options: BOOLEAN_CHOICES },
        ON_CHANGE,
      ];
    case "switch":
      return [
        { key: "checked", label: "Checked", kind: "choice", options: BOOLEAN_TRUE_FIRST },
        { key: "size", label: "Size", kind: "choice", options: COMPACT_SIZES },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "invalid", label: "Invalid", kind: "choice", options: BOOLEAN_CHOICES },
        ON_CHANGE,
      ];
    case "toggle":
      return [
        { key: "variant", label: "Variant", kind: "choice", options: TOGGLE_VARIANTS },
        { key: "size", label: "Size", kind: "choice", options: TOGGLE_SIZES },
        { key: "pressed", label: "Pressed", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        ON_CHANGE,
      ];
    case "slider":
      return [
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS },
        { key: "value", label: "Value", kind: "expression" },
        { key: "min", label: "Min", kind: "expression" },
        { key: "max", label: "Max", kind: "expression" },
        { key: "step", label: "Step", kind: "expression" },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        ON_CHANGE,
      ];
    case "input":
      return [
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "readOnly", label: "Read Only", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "invalid", label: "Invalid", kind: "choice", options: BOOLEAN_CHOICES },
        ON_CHANGE,
      ];
    case "textarea":
      return [
        { key: "rows", label: "Rows", kind: "expression" },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "readOnly", label: "Read Only", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "invalid", label: "Invalid", kind: "choice", options: BOOLEAN_CHOICES },
        ON_CHANGE,
      ];
    case "input-otp":
      return [
        { key: "length", label: "Length", kind: "expression" },
        { key: "value", label: "Value", kind: "expression" },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "invalid", label: "Invalid", kind: "choice", options: BOOLEAN_CHOICES },
        ON_CHANGE,
      ];
    case "select":
    case "native-select":
    case "combobox":
      return [
        { key: "size", label: "Size", kind: "choice", options: COMPACT_SIZES },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "invalid", label: "Invalid", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "options", label: "Options", kind: "listEditor", listSchema: "options" },
        ON_CHANGE,
      ];
    case "radio-group":
      return [
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS_VERTICAL_FIRST },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "invalid", label: "Invalid", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "variable", label: "Variable", kind: "variable", placeholder: "Where selection goes" },
        { key: "value", label: "Default", kind: "expression" },
        { key: "options", label: "Options", kind: "listEditor", listSchema: "options" },
        ON_CHANGE,
      ];
    case "calendar":
      return [
        { key: "mode", label: "Mode", kind: "choice", options: CALENDAR_MODES },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "variable", label: "Variable", kind: "variable", placeholder: "Where date goes" },
        { key: "placeholder", label: "Placeholder", kind: "expression" },
        ON_CHANGE,
      ];
    case "date-picker":
      return [
        { key: "variable", label: "Variable", kind: "variable", placeholder: "Where date goes" },
        { key: "placeholder", label: "Placeholder", kind: "expression" },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "invalid", label: "Invalid", kind: "choice", options: BOOLEAN_CHOICES },
        ON_CHANGE,
      ];
    case "tabs":
      return [
        { key: "variant", label: "Variant", kind: "choice", options: TABS_VARIANTS },
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS },
        { key: "value", label: "Active Tab", kind: "expression" },
        { key: "items", label: "Tabs", kind: "listEditor", listSchema: "tabs" },
        ON_CHANGE,
      ];
    case "accordion":
      return [
        { key: "type", label: "Type", kind: "choice", options: ACCORDION_TYPES },
        { key: "collapsible", label: "Collapsible", kind: "choice", options: BOOLEAN_TRUE_FIRST },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "items", label: "Items", kind: "listEditor", listSchema: "accordion" },
      ];
    case "table":
      return [
        { key: "tableStyle", label: "Table Style", kind: "choice", options: [...TABLE_STYLE_OPTIONS] },
        { key: "density", label: "Density", kind: "choice", options: TABLE_DENSITIES },
        { key: "stickyHeader", label: "Sticky Header", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "loading", label: "Loading", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "emptyMessage", label: "Empty Message", kind: "expression" },
        { key: "columns", label: "Columns", kind: "listEditor", listSchema: "strings" },
      ];
    case "data-table":
      return [
        { key: "tableStyle", label: "Table Style", kind: "choice", options: [...TABLE_STYLE_OPTIONS] },
        { key: "density", label: "Density", kind: "choice", options: TABLE_DENSITIES },
        { key: "stickyHeader", label: "Sticky Header", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "loading", label: "Loading", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "emptyMessage", label: "Empty Message", kind: "expression" },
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
      return [
        { key: "variant", label: "Variant", kind: "choice", options: PROGRESS_VARIANTS },
        { key: "indeterminate", label: "Indeterminate", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "value", label: "Value (%)", kind: "expression" },
      ];
    case "spinner":
      return [
        { key: "size", label: "Size", kind: "choice", options: THREE_SIZES },
        { key: "text", label: "Label", kind: "expression" },
      ];
    case "skeleton":
      return [{ key: "variant", label: "Variant", kind: "choice", options: SKELETON_VARIANTS }];
    case "avatar":
      return [
        { key: "size", label: "Size", kind: "choice", options: THREE_SIZES },
        { key: "status", label: "Status", kind: "choice", options: AVATAR_STATUSES },
        { key: "fallback", label: "Fallback", kind: "expression", placeholder: '"CN"' },
      ];
    case "sheet":
      return [
        { key: "side", label: "Side", kind: "choice", options: SHEET_SIDES },
        { key: "size", label: "Size", kind: "choice", options: OVERLAY_SIZES },
        { key: "description", label: "Description", kind: "expression" },
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
      ];
    case "drawer":
      return [
        { key: "side", label: "Side", kind: "choice", options: SHEET_SIDES },
        { key: "size", label: "Size", kind: "choice", options: OVERLAY_SIZES },
        { key: "description", label: "Description", kind: "expression" },
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
      ];
    case "dialog":
      return [
        { key: "size", label: "Size", kind: "choice", options: OVERLAY_SIZES },
        { key: "description", label: "Description", kind: "expression" },
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
      ];
    case "alert-dialog":
      return [
        { key: "variant", label: "Variant", kind: "choice", options: ALERT_DIALOG_VARIANTS },
        { key: "size", label: "Size", kind: "choice", options: OVERLAY_SIZES },
        { key: "description", label: "Description", kind: "expression" },
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
      ];
    case "popover":
    case "hover-card":
      return [
        { key: "side", label: "Side", kind: "choice", options: TOOLTIP_SIDES },
        { key: "align", label: "Align", kind: "choice", options: POPOVER_ALIGNS },
        { key: "title", label: "Title", kind: "expression" },
        { key: "description", label: "Description", kind: "expression" },
        { key: "triggerLabel", label: "Action / Trigger", kind: "expression" },
      ];
    case "toast":
    case "sonner":
      return [
        { key: "variant", label: "Variant", kind: "choice", options: TOAST_VARIANTS },
        { key: "position", label: "Position", kind: "choice", options: TOAST_POSITIONS },
        { key: "dismissible", label: "Dismissible", kind: "choice", options: BOOLEAN_TRUE_FIRST },
        { key: "title", label: "Title", kind: "expression" },
        { key: "description", label: "Description", kind: "expression" },
        { key: "triggerLabel", label: "Action / Trigger", kind: "expression" },
      ];
    case "tooltip":
      return [
        { key: "side", label: "Side", kind: "choice", options: TOOLTIP_SIDES },
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
      ];
    case "dropdown-menu":
      return [
        { key: "side", label: "Side", kind: "choice", options: TOOLTIP_SIDES },
        { key: "align", label: "Align", kind: "choice", options: POPOVER_ALIGNS },
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
        { key: "items", label: "Menu Items", kind: "listEditor", listSchema: "strings" },
        { key: "onClick", label: "On Select", kind: "clientAction" },
      ];
    case "context-menu":
      return [
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
        { key: "items", label: "Menu Items", kind: "listEditor", listSchema: "strings" },
        { key: "onClick", label: "On Select", kind: "clientAction" },
      ];
    case "collapsible":
      return [
        { key: "defaultOpen", label: "Default Open", kind: "choice", options: BOOLEAN_TRUE_FIRST },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "title", label: "Title", kind: "expression" },
        { key: "triggerLabel", label: "Trigger", kind: "expression" },
      ];
    case "breadcrumb":
      return [
        { key: "separator", label: "Separator", kind: "choice", options: BREADCRUMB_SEPARATORS },
        { key: "items", label: "Items", kind: "listEditor", listSchema: "strings" },
      ];
    case "menubar":
      return [{ key: "items", label: "Items", kind: "listEditor", listSchema: "strings" }];
    case "navigation-menu":
      return [
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS },
        { key: "items", label: "Items", kind: "listEditor", listSchema: "strings" },
      ];
    case "toggle-group":
      return [
        { key: "type", label: "Type", kind: "choice", options: TOGGLE_GROUP_TYPES },
        { key: "variant", label: "Variant", kind: "choice", options: TOGGLE_VARIANTS },
        { key: "size", label: "Size", kind: "choice", options: TOGGLE_SIZES },
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "items", label: "Items", kind: "listEditor", listSchema: "strings" },
      ];
    case "button-group":
      return [
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
      ];
    case "resizable":
      return [
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS },
        { key: "withHandle", label: "With Handle", kind: "choice", options: BOOLEAN_TRUE_FIRST },
      ];
    case "field":
      return [
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS_VERTICAL_FIRST },
        { key: "invalid", label: "Invalid", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "helperText", label: "Helper Text", kind: "expression" },
        { key: "errorText", label: "Error Text", kind: "expression" },
      ];
    case "command":
      return [
        { key: "placeholder", label: "Placeholder", kind: "expression" },
        { key: "items", label: "Commands", kind: "listEditor", listSchema: "strings" },
        { key: "onClick", label: "On Select", kind: "clientAction" },
      ];
    case "pagination":
      return [
        { key: "size", label: "Size", kind: "choice", options: COMPACT_SIZES },
        { key: "page", label: "Page", kind: "expression" },
        { key: "totalPages", label: "Total Pages", kind: "expression" },
        { key: "variable", label: "Variable", kind: "variable", placeholder: "Where page goes" },
        ON_CHANGE,
      ];
    case "sidebar":
      return [
        { key: "variant", label: "Variant", kind: "choice", options: SIDEBAR_VARIANTS },
        { key: "collapsible", label: "Collapsible", kind: "choice", options: SIDEBAR_COLLAPSIBLE },
        { key: "side", label: "Side", kind: "choice", options: SIDEBAR_SIDES },
      ];
    case "item":
      return [
        { key: "variant", label: "Variant", kind: "choice", options: SURFACE_VARIANTS },
        { key: "size", label: "Size", kind: "choice", options: ITEM_SIZES },
      ];
    case "empty":
      return [
        { key: "variant", label: "Variant", kind: "choice", options: SURFACE_VARIANTS },
        { key: "title", label: "Title", kind: "expression" },
        { key: "description", label: "Description", kind: "expression" },
      ];
    case "card":
      return [
        { key: "size", label: "Size", kind: "choice", options: COMPACT_SIZES },
        { key: "variant", label: "Variant", kind: "choice", options: SURFACE_VARIANTS },
      ];
    case "aspect-ratio":
      return [{ key: "ratio", label: "Ratio", kind: "choice", options: ASPECT_RATIOS }];
    case "direction":
      return [{ key: "dir", label: "Direction", kind: "choice", options: DIRECTIONS }];
    case "input-group":
      return [
        { key: "size", label: "Size", kind: "choice", options: COMPACT_SIZES },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "invalid", label: "Invalid", kind: "choice", options: BOOLEAN_CHOICES },
      ];
    case "carousel":
      return [
        { key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS },
        { key: "loop", label: "Loop", kind: "choice", options: BOOLEAN_TRUE_FIRST },
        { key: "showDots", label: "Show Dots", kind: "choice", options: BOOLEAN_CHOICES },
      ];
    case "separator":
      return [{ key: "orientation", label: "Orientation", kind: "choice", options: ORIENTATIONS }];
    case "code-block":
      return [
        { key: "language", label: "Language", kind: "expression", placeholder: '"tsx"' },
        { key: "showLineNumbers", label: "Line Numbers", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "copyable", label: "Copyable", kind: "choice", options: BOOLEAN_TRUE_FIRST },
      ];
    case "label":
      return [
        { key: "required", label: "Required", kind: "choice", options: BOOLEAN_CHOICES },
        { key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES },
      ];
    case "scroll-area":
      return [{ key: "orientation", label: "Orientation", kind: "choice", options: SCROLL_ORIENTATIONS }];
    case "kbd":
      return [{ key: "size", label: "Size", kind: "choice", options: THREE_SIZES }];
    case "form":
    case "questionnaire":
      return [{ key: "disabled", label: "Disabled", kind: "choice", options: BOOLEAN_CHOICES }];
    case "bubble":
      return [{ key: "variant", label: "Variant", kind: "choice", options: BUBBLE_VARIANTS }];
    case "marker":
      return [{ key: "variant", label: "Variant", kind: "choice", options: MARKER_VARIANTS }];
    case "trace":
      return [{ key: "status", label: "Status", kind: "choice", options: TRACE_STATUSES }];
    case "attachment":
      return [{ key: "removable", label: "Removable", kind: "choice", options: BOOLEAN_CHOICES }];
    case "message":
    case "message-scroller":
      return [{ key: "density", label: "Density", kind: "choice", options: TABLE_DENSITIES }];
    default:
      return [];
  }
}
