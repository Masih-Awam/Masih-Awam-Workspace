package studio

// ResponsiveViewportSchema describes the discoverable responsive viewport variants and style keys
// supported by Studio widgets (mirrored from apps/src/domain/tailwind-style.ts and BlockStyle).
type ResponsiveViewportSchema struct {
	Viewports []string          `json:"viewports"`
	Variants  map[string]string `json:"variants"`
	StyleKeys []string          `json:"styleKeys"`
}

// DefaultResponsiveSchema returns the canonical responsive viewport schema for Studio widgets (LC-29).
func DefaultResponsiveSchema() *ResponsiveViewportSchema {
	return &ResponsiveViewportSchema{
		Viewports: []string{"desktop", "tablet", "mobile"},
		Variants: map[string]string{
			"desktop": "",
			"tablet":  "tablet:",
			"mobile":  "mobile:",
		},
		StyleKeys: []string{
			"padding", "margin", "gap",
			"width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow",
			"layout", "display", "flexDirection", "columns", "wrap", "alignItems", "justifyContent",
			"color", "background", "fontFamily", "fontSize", "fontWeight", "lineHeight", "letterSpacing", "textAlign",
			"borderColor", "borderWidth", "borderStyle", "borderRadius", "objectFit", "aspectRatio",
		},
	}
}

// CatalogEntry describes a canonical widget, flow node, or stack entry exposed to MCP clients.
type CatalogEntry struct {
	ID               string                    `json:"id"`
	Label            string                    `json:"label"`
	Category         string                    `json:"category"`
	Description      string                    `json:"description"`
	Kind             string                    `json:"kind,omitempty"`            // "primitive" | "component_alias" | "flow_node"
	IsContainer      *bool                     `json:"isContainer,omitempty"`     // true/false for widget primitives
	AllowedChildren  string                    `json:"allowedChildren,omitempty"` // "any" | "none" for widget primitives
	PrimitiveType    string                    `json:"primitiveType,omitempty"`   // backing primitive widget type for component_alias
	ChildrenOK       bool                      `json:"childrenOk,omitempty"`
	Tags             []string                  `json:"tags,omitempty"`
	Variants         []string                  `json:"variants,omitempty"`
	Sizes            []string                  `json:"sizes,omitempty"`
	States           []string                  `json:"states,omitempty"`
	Layers           []string                  `json:"layers,omitempty"`
	HasInput         *bool                     `json:"hasInput,omitempty"`
	Ports            []string                  `json:"ports,omitempty"`
	InPalette        *bool                     `json:"inPalette,omitempty"`
	BlockOnly        bool                      `json:"blockOnly,omitempty"`
	NeedsServer      bool                      `json:"needsServerLogic,omitempty"`
	Protocol         string                    `json:"protocol,omitempty"`
	PropertySchema   map[string]string         `json:"propertySchema,omitempty"`
	ResponsiveSchema *ResponsiveViewportSchema `json:"responsiveSchema,omitempty"`
}

// StackCatalogEntry describes a supported project kind/stack/framework combination.
type StackCatalogEntry struct {
	Kind       string   `json:"kind"`
	StackID    string   `json:"stackId"`
	Frameworks []string `json:"frameworks,omitempty"`
	Label      string   `json:"label"`
}

func boolPtr(v bool) *bool { return &v }

// WidgetCatalog returns the 16 canonical Studio widget primitives followed by shadcn/ui component aliases.
func WidgetCatalog() []CatalogEntry {
	entries := []CatalogEntry{
		// --- 16 canonical widget primitives (aligned with apps/src/domain/widgets.ts) ---
		{
			ID: "container", Label: "Container", Category: "layout", Kind: "primitive",
			Description: "Flex or grid layout container.",
			IsContainer: boolPtr(true), AllowedChildren: "any", ChildrenOK: true,
			PropertySchema: map[string]string{"layout": "column | row", "visible": "boolean expression"},
		},
		{
			ID: "folder", Label: "Folder", Category: "structure", Kind: "primitive",
			Description: "Non-rendered grouping container for organizing widgets in the tree.",
			IsContainer: boolPtr(true), AllowedChildren: "any", ChildrenOK: true,
		},
		{
			ID: "form", Label: "Form", Category: "form", Kind: "primitive",
			Description: "Form container with submit handler binding.",
			IsContainer: boolPtr(true), AllowedChildren: "any", ChildrenOK: true,
			PropertySchema: map[string]string{"onSubmit": "clientAction ID", "visible": "boolean expression"},
		},
		{
			ID: "dialog", Label: "Dialog", Category: "overlay", Kind: "primitive",
			Description: "Modal dialog container.",
			IsContainer: boolPtr(true), AllowedChildren: "any", ChildrenOK: true,
			Sizes:          []string{"sm", "md", "lg", "xl"},
			PropertySchema: map[string]string{"open": "boolean expression", "title": "expression", "domId": "expression", "onClose": "clientAction ID", "visible": "boolean expression"},
		},
		{
			ID: "list", Label: "List", Category: "logic", Kind: "primitive",
			Description: "Repeats child widgets for each item in a source list (exposes Current and Index).",
			IsContainer: boolPtr(true), AllowedChildren: "any", ChildrenOK: true,
			PropertySchema: map[string]string{"source": "list expression", "emptyText": "expression", "visible": "boolean expression"},
		},
		{
			ID: "if", Label: "If", Category: "logic", Kind: "primitive",
			Description: "Conditionally renders child widgets when condition evaluates truthy.",
			IsContainer: boolPtr(true), AllowedChildren: "any", ChildrenOK: true,
			PropertySchema: map[string]string{"condition": "boolean expression"},
		},
		{
			ID: "text", Label: "Text", Category: "typography", Kind: "primitive",
			Description: "Body copy or muted caption text (supports level h1-h4 via Typography).",
			IsContainer: boolPtr(false), AllowedChildren: "none",
			PropertySchema: map[string]string{"text": "expression", "style": "body | heading | muted", "visible": "boolean expression"},
		},
		{
			ID: "expression", Label: "Expression", Category: "typography", Kind: "primitive",
			Description: "Renders the evaluated value of a Studio expression.",
			IsContainer: boolPtr(false), AllowedChildren: "none",
			PropertySchema: map[string]string{"value": "expression", "style": "body | heading | muted", "visible": "boolean expression"},
		},
		{
			ID: "image", Label: "Image", Category: "media", Kind: "primitive",
			Description: "Responsive image bound to an asset or URL.",
			IsContainer: boolPtr(false), AllowedChildren: "none",
			PropertySchema: map[string]string{"asset": "asset element ID", "src": "expression or URL", "alt": "expression", "visible": "boolean expression"},
		},
		{
			ID: "video", Label: "Video", Category: "media", Kind: "primitive",
			Description: "HTML5 video player or looping hero background video.",
			IsContainer: boolPtr(false), AllowedChildren: "none",
			PropertySchema: map[string]string{"asset": "asset element ID", "src": "expression or URL", "poster": "expression or URL", "autoPlay": "true | false", "muted": "true | false", "loop": "true | false", "controls": "true | false", "ariaLabel": "expression", "visible": "boolean expression"},
		},
		{
			ID: "svg", Label: "Custom SVG", Category: "media", Kind: "primitive",
			Description: "Sanitized inline SVG vector graphic supporting currentColor and stroke animations.",
			IsContainer: boolPtr(false), AllowedChildren: "none",
			PropertySchema: map[string]string{"markup": "SVG markup expression", "ariaLabel": "expression", "visible": "boolean expression"},
		},
		{
			ID: "icon", Label: "Icon", Category: "media", Kind: "primitive",
			Description: "Vector icon from the project's configured icon library.",
			IsContainer: boolPtr(false), AllowedChildren: "none",
			PropertySchema: map[string]string{"name": "expression (icon name)", "visible": "boolean expression"},
		},
		{
			ID: "button", Label: "Button", Category: "action", Kind: "primitive",
			Description: "Interactive shadcn/ui button supporting click actions.",
			IsContainer: boolPtr(false), AllowedChildren: "none",
			Variants:       []string{"default", "secondary", "outline", "ghost", "destructive", "link"},
			Sizes:          []string{"default", "sm", "lg", "icon", "icon-sm", "icon-lg"},
			States:         []string{"disabled", "loading"},
			PropertySchema: map[string]string{"label": "expression", "icon": "expression", "screenId": "screen ID", "href": "expression", "openDialogId": "expression", "variant": "primary | outline | ...", "onClick": "clientAction ID", "enabled": "boolean expression", "pressed": "boolean expression", "visible": "boolean expression"},
		},
		{
			ID: "link", Label: "Link", Category: "navigation", Kind: "primitive",
			Description: "Navigation link to another screen, URL, or modal ID.",
			IsContainer: boolPtr(false), AllowedChildren: "none",
			PropertySchema: map[string]string{"label": "expression", "screenId": "screen ID", "href": "expression", "openDialogId": "expression", "visible": "boolean expression"},
		},
		{
			ID: "input", Label: "Input", Category: "form", Kind: "primitive",
			Description: "Text, email, password, or number input field.",
			IsContainer: boolPtr(false), AllowedChildren: "none",
			States:         []string{"disabled", "readOnly", "invalid"},
			PropertySchema: map[string]string{"label": "expression", "variable": "variable reference", "inputType": "text | number | email | password", "placeholder": "expression", "required": "true | false", "visible": "boolean expression"},
		},
		{
			ID: "blockInstance", Label: "Block", Category: "reuse", Kind: "primitive",
			Description: "Mounts a reusable block element with input ('in:<id>') and event handler ('on:<id>') bindings.",
			IsContainer: boolPtr(false), AllowedChildren: "none",
			PropertySchema: map[string]string{"blockId": "block element ID", "in:<paramId>": "expression", "on:<eventId>": "clientAction ID", "visible": "boolean expression"},
		},

		// --- shadcn/ui component aliases (backed by project uiComponents) ---
		{
			ID: "card", Label: "Card", Category: "layout", Kind: "component_alias", PrimitiveType: "container",
			Description: "Surface container with optional header, body, and footer.",
			ChildrenOK:  true,
			Variants:    []string{"default", "outline", "muted"},
			Sizes:       []string{"default", "sm"},
		},
		{
			ID: "sidebar", Label: "Sidebar", Category: "navigation", Kind: "component_alias", PrimitiveType: "container",
			Description: "Vertical application navigation sidebar.",
			ChildrenOK:  true,
			Variants:    []string{"sidebar", "floating", "inset"},
			States:      []string{"collapsible:offcanvas|icon|none", "side:left|right"},
		},
		{
			ID: "item", Label: "Item", Category: "layout", Kind: "component_alias", PrimitiveType: "container",
			Description: "Row item card for lists and settings.",
			ChildrenOK:  true,
			Variants:    []string{"default", "outline", "muted"},
			Sizes:       []string{"default", "sm", "xs"},
		},
		{
			ID: "empty", Label: "Empty", Category: "feedback", Kind: "component_alias", PrimitiveType: "container",
			Description: "Empty state placeholder with icon, copy, and action.",
			ChildrenOK:  true,
			Variants:    []string{"default", "outline", "muted"},
		},
		{
			ID: "aspect-ratio", Label: "Aspect Ratio", Category: "layout", Kind: "component_alias", PrimitiveType: "container",
			Description: "Container enforcing a fixed aspect ratio.",
			ChildrenOK:  true,
			Variants:    []string{"16/9", "4/3", "1/1", "21/9", "3/2"},
		},
		{
			ID: "toggle", Label: "Toggle", Category: "action", Kind: "component_alias", PrimitiveType: "button",
			Description: "Two-state pressable toggle button.",
			Variants:    []string{"default", "outline"},
			Sizes:       []string{"default", "sm", "lg"},
			States:      []string{"pressed", "disabled"},
		},
		{
			ID: "textarea", Label: "Textarea", Category: "form", Kind: "component_alias", PrimitiveType: "input",
			Description: "Multi-line text input.",
			States:      []string{"disabled", "readOnly", "invalid"},
		},
		{
			ID: "select", Label: "Select", Category: "form", Kind: "component_alias", PrimitiveType: "input",
			Description: "Dropdown selection control.",
			Sizes:       []string{"default", "sm"},
			States:      []string{"disabled", "invalid"},
		},
		{
			ID: "checkbox", Label: "Checkbox", Category: "form", Kind: "component_alias", PrimitiveType: "input",
			Description: "Boolean or indeterminate toggle checkbox.",
			States:      []string{"checked", "indeterminate", "disabled", "invalid"},
		},
		{
			ID: "switch", Label: "Switch", Category: "form", Kind: "component_alias", PrimitiveType: "input",
			Description: "Boolean toggle switch.",
			Sizes:       []string{"default", "sm"},
			States:      []string{"checked", "disabled", "invalid"},
		},
		{
			ID: "radio-group", Label: "Radio Group", Category: "form", Kind: "component_alias", PrimitiveType: "input",
			Description: "Mutually exclusive radio options.",
			States:      []string{"disabled", "invalid"},
		},
		{
			ID: "slider", Label: "Slider", Category: "form", Kind: "component_alias", PrimitiveType: "input",
			Description: "Range slider control.",
			States:      []string{"disabled"},
		},
		{
			ID: "date-picker", Label: "Date Picker", Category: "form", Kind: "component_alias", PrimitiveType: "input",
			Description: "Date input paired with a calendar popover.",
			States:      []string{"disabled", "invalid"},
		},
		{
			ID: "calendar", Label: "Calendar", Category: "form", Kind: "component_alias", PrimitiveType: "container",
			Description: "Interactive month calendar supporting single, range, and multiple selection.",
			Variants:    []string{"single", "range", "multiple"},
			States:      []string{"disabled"},
		},
		{
			ID: "chart", Label: "Chart", Category: "data", Kind: "component_alias", PrimitiveType: "container",
			Description: "Data visualization using theme colors.",
			Variants:    []string{"bar", "line", "area", "pie", "donut"},
		},
		{
			ID: "pagination", Label: "Pagination", Category: "navigation", Kind: "component_alias", PrimitiveType: "container",
			Description: "Page navigation with automatic ellipsis for long page ranges.",
			Sizes:       []string{"default", "sm"},
		},
		{
			ID: "popover", Label: "Popover", Category: "overlay", Kind: "component_alias", PrimitiveType: "container",
			Description: "Floating content panel anchored to a trigger.",
			States:      []string{"side:top|right|bottom|left", "align:start|center|end"},
		},
		{
			ID: "dropdown-menu", Label: "Dropdown Menu", Category: "navigation", Kind: "component_alias", PrimitiveType: "container",
			Description: "Button-triggered dropdown menu of actions.",
			States:      []string{"side:top|right|bottom|left", "align:start|center|end"},
		},
		{
			ID: "field", Label: "Field", Category: "form", Kind: "component_alias", PrimitiveType: "container",
			Description: "Form field wrapper with label, helper text, and error state.",
			ChildrenOK:  true,
			States:      []string{"invalid", "disabled"},
		},
		{
			ID: "table", Label: "Data Table", Category: "data", Kind: "component_alias", PrimitiveType: "list",
			Description: "Structured data table bound to a list source.",
			Variants:    []string{"default", "compact"},
			States:      []string{"loading", "emptyMessage"},
		},
		{
			ID: "badge", Label: "Badge", Category: "display", Kind: "component_alias", PrimitiveType: "text",
			Description: "Compact status indicator pill.",
			Variants:    []string{"default", "secondary", "outline", "destructive", "success", "warning", "info"},
		},
		{
			ID: "avatar", Label: "Avatar", Category: "display", Kind: "component_alias", PrimitiveType: "image",
			Description: "User avatar image with fallback and status dot.",
			Sizes:       []string{"sm", "default", "lg"},
			States:      []string{"status:none|online|offline|busy"},
		},
		{
			ID: "alert", Label: "Alert", Category: "feedback", Kind: "component_alias", PrimitiveType: "container",
			Description: "Callout banner for default, success, warning, info, or destructive messages.",
			Variants:    []string{"default", "destructive", "success", "warning", "info"},
		},
		{
			ID: "toast", Label: "Toast / Sonner", Category: "feedback", Kind: "component_alias", PrimitiveType: "container",
			Description: "Transient notification banner with semantic variants and dismiss action.",
			Variants:    []string{"default", "success", "info", "warning", "error", "loading"},
			States:      []string{"dismissible", "position"},
		},
		{
			ID: "progress", Label: "Progress", Category: "feedback", Kind: "component_alias", PrimitiveType: "container",
			Description: "Horizontal completion bar.",
			Variants:    []string{"default", "success", "warning", "destructive"},
			States:      []string{"indeterminate"},
		},
		{
			ID: "spinner", Label: "Spinner", Category: "feedback", Kind: "component_alias", PrimitiveType: "icon",
			Description: "Animated loading indicator.",
			Sizes:       []string{"sm", "default", "lg"},
		},
		{
			ID: "tabs", Label: "Tabs", Category: "navigation", Kind: "component_alias", PrimitiveType: "container",
			Description: "Tabbed content container.",
			ChildrenOK:  true,
			Variants:    []string{"default", "line"},
		},
		{
			ID: "accordion", Label: "Accordion", Category: "navigation", Kind: "component_alias", PrimitiveType: "container",
			Description: "Expandable/collapsible section list.",
			Variants:    []string{"single", "multiple"},
			States:      []string{"collapsible", "disabled"},
		},
	}
	schema := DefaultResponsiveSchema()
	for i := range entries {
		entries[i].ResponsiveSchema = schema
	}
	return entries
}

// FlowNodeCatalog returns all canonical Studio flow node types (31 core + 7 service protocol nodes).
func FlowNodeCatalog() []CatalogEntry {
	defs := FlowNodeDefs()
	out := make([]CatalogEntry, 0, len(defs))
	for _, def := range defs {
		hasInput := def.HasInput
		inPalette := def.InPalette
		out = append(out, CatalogEntry{
			ID:             def.ID,
			Label:          def.Name,
			Category:       def.Category,
			Description:    def.Description,
			Kind:           "flow_node",
			Layers:         def.Layers,
			HasInput:       &hasInput,
			Ports:          def.Ports,
			InPalette:      &inPalette,
			BlockOnly:      def.BlockOnly,
			NeedsServer:    def.NeedsServer,
			Protocol:       def.Protocol,
			PropertySchema: def.PropertySchema,
		})
	}
	return out
}

// StackCatalog returns the active project kinds, stacks, and frameworks accepted by CreateProjectDocument.
func StackCatalog() []StackCatalogEntry {
	return []StackCatalogEntry{
		{Kind: "frontend", StackID: "react", Label: "React + Vite + Tailwind + shadcn/ui"},
		{Kind: "backend", StackID: "nodejs", Frameworks: []string{"express", "fastify", "nestjs", "hapi"}, Label: "Node.js + OpenAPI 3.1.0"},
		{Kind: "fullstack", StackID: "nextjs", Label: "Next.js (App Router + TypeScript + Tailwind + Native SQL)"},
		{Kind: "database", StackID: "postgres", Label: "PostgreSQL"},
		{Kind: "database", StackID: "mysql", Label: "MySQL"},
		{Kind: "database", StackID: "mariadb", Label: "MariaDB"},
		{Kind: "database", StackID: "sqlite", Label: "SQLite"},
	}
}
