package studio

// CatalogEntry describes a canonical widget, flow node, or stack entry exposed to MCP clients.
type CatalogEntry struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Category    string   `json:"category"`
	Description string   `json:"description"`
	ChildrenOK  bool     `json:"childrenOk,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Variants    []string `json:"variants,omitempty"`
	Sizes       []string `json:"sizes,omitempty"`
	States      []string `json:"states,omitempty"`
}

// StackCatalogEntry describes a supported project kind/stack/framework combination.
type StackCatalogEntry struct {
	Kind       string   `json:"kind"`
	StackID    string   `json:"stackId"`
	Frameworks []string `json:"frameworks,omitempty"`
	Label      string   `json:"label"`
}

// WidgetCatalog returns the canonical shadcn/ui widget catalog supported by Studio screens.
func WidgetCatalog() []CatalogEntry {
	return []CatalogEntry{
		{ID: "container", Label: "Container", Category: "layout", Description: "Flex or grid layout container.", ChildrenOK: true},
		{
			ID: "card", Label: "Card", Category: "layout",
			Description: "Surface container with optional header, body, and footer.",
			ChildrenOK:  true,
			Variants:    []string{"default", "outline", "muted"},
			Sizes:       []string{"default", "sm"},
		},
		{
			ID: "sidebar", Label: "Sidebar", Category: "navigation",
			Description: "Vertical application navigation sidebar.",
			ChildrenOK:  true,
			Variants:    []string{"sidebar", "floating", "inset"},
			States:      []string{"collapsible:offcanvas|icon|none", "side:left|right"},
		},
		{
			ID: "item", Label: "Item", Category: "layout",
			Description: "Row item card for lists and settings.",
			ChildrenOK:  true,
			Variants:    []string{"default", "outline", "muted"},
			Sizes:       []string{"default", "sm", "xs"},
		},
		{
			ID: "empty", Label: "Empty", Category: "feedback",
			Description: "Empty state placeholder with icon, copy, and action.",
			ChildrenOK:  true,
			Variants:    []string{"default", "outline", "muted"},
		},
		{
			ID: "aspect-ratio", Label: "Aspect Ratio", Category: "layout",
			Description: "Container enforcing a fixed aspect ratio.",
			ChildrenOK:  true,
			Variants:    []string{"16/9", "4/3", "1/1", "21/9", "3/2"},
		},
		{ID: "text", Label: "Text", Category: "typography", Description: "Body copy or muted caption text (supports level h1-h4 via Typography)."},
		{
			ID: "button", Label: "Button", Category: "action",
			Description: "Interactive shadcn/ui button supporting click actions.",
			Variants:    []string{"default", "secondary", "outline", "ghost", "destructive", "link"},
			Sizes:       []string{"default", "sm", "lg", "icon", "icon-sm", "icon-lg"},
			States:      []string{"disabled", "loading"},
		},
		{
			ID: "toggle", Label: "Toggle", Category: "action",
			Description: "Two-state pressable toggle button.",
			Variants:    []string{"default", "outline"},
			Sizes:       []string{"default", "sm", "lg"},
			States:      []string{"pressed", "disabled"},
		},
		{
			ID: "input", Label: "Input", Category: "form",
			Description: "Text, email, password, or number input field.",
			States:      []string{"disabled", "readOnly", "invalid"},
		},
		{
			ID: "textarea", Label: "Textarea", Category: "form",
			Description: "Multi-line text input.",
			States:      []string{"disabled", "readOnly", "invalid"},
		},
		{
			ID: "select", Label: "Select", Category: "form",
			Description: "Dropdown selection control.",
			Sizes:       []string{"default", "sm"},
			States:      []string{"disabled", "invalid"},
		},
		{
			ID: "checkbox", Label: "Checkbox", Category: "form",
			Description: "Boolean or indeterminate toggle checkbox.",
			States:      []string{"checked", "indeterminate", "disabled", "invalid"},
		},
		{
			ID: "switch", Label: "Switch", Category: "form",
			Description: "Boolean toggle switch.",
			Sizes:       []string{"default", "sm"},
			States:      []string{"checked", "disabled", "invalid"},
		},
		{
			ID: "radio-group", Label: "Radio Group", Category: "form",
			Description: "Mutually exclusive radio options.",
			States:      []string{"disabled", "invalid"},
		},
		{
			ID: "slider", Label: "Slider", Category: "form",
			Description: "Range slider control.",
			States:      []string{"disabled"},
		},
		{
			ID: "date-picker", Label: "Date Picker", Category: "form",
			Description: "Date input paired with a calendar popover.",
			States:      []string{"disabled", "invalid"},
		},
		{
			ID: "calendar", Label: "Calendar", Category: "form",
			Description: "Interactive month calendar supporting single, range, and multiple selection.",
			Variants:    []string{"single", "range", "multiple"},
			States:      []string{"disabled"},
		},
		{
			ID: "chart", Label: "Chart", Category: "data",
			Description: "Data visualization using theme colors.",
			Variants:    []string{"bar", "line", "area", "pie", "donut"},
		},
		{
			ID: "pagination", Label: "Pagination", Category: "navigation",
			Description: "Page navigation with automatic ellipsis for long page ranges.",
			Sizes:       []string{"default", "sm"},
		},
		{
			ID: "popover", Label: "Popover", Category: "overlay",
			Description: "Floating content panel anchored to a trigger.",
			States:      []string{"side:top|right|bottom|left", "align:start|center|end"},
		},
		{
			ID: "dropdown-menu", Label: "Dropdown Menu", Category: "navigation",
			Description: "Button-triggered dropdown menu of actions.",
			States:      []string{"side:top|right|bottom|left", "align:start|center|end"},
		},
		{
			ID: "field", Label: "Field", Category: "form",
			Description: "Form field wrapper with label, helper text, and error state.",
			ChildrenOK:  true,
			States:      []string{"invalid", "disabled"},
		},
		{
			ID: "table", Label: "Data Table", Category: "data",
			Description: "Structured data table bound to a list source.",
			Variants:    []string{"default", "compact"},
			States:      []string{"loading", "emptyMessage"},
		},
		{
			ID: "badge", Label: "Badge", Category: "display",
			Description: "Compact status indicator pill.",
			Variants:    []string{"default", "secondary", "outline", "destructive", "success", "warning", "info"},
		},
		{
			ID: "avatar", Label: "Avatar", Category: "display",
			Description: "User avatar image with fallback and status dot.",
			Sizes:       []string{"sm", "default", "lg"},
			States:      []string{"status:none|online|offline|busy"},
		},
		{
			ID: "alert", Label: "Alert", Category: "feedback",
			Description: "Callout banner for default, success, warning, info, or destructive messages.",
			Variants:    []string{"default", "destructive", "success", "warning", "info"},
		},
		{
			ID: "toast", Label: "Toast / Sonner", Category: "feedback",
			Description: "Transient notification banner with semantic variants and dismiss action.",
			Variants:    []string{"default", "success", "info", "warning", "error", "loading"},
			States:      []string{"dismissible", "position"},
		},
		{
			ID: "progress", Label: "Progress", Category: "feedback",
			Description: "Horizontal completion bar.",
			Variants:    []string{"default", "success", "warning", "destructive"},
			States:      []string{"indeterminate"},
		},
		{
			ID: "spinner", Label: "Spinner", Category: "feedback",
			Description: "Animated loading indicator.",
			Sizes:       []string{"sm", "default", "lg"},
		},
		{
			ID: "dialog", Label: "Dialog", Category: "overlay",
			Description: "Modal dialog container.",
			ChildrenOK:  true,
			Sizes:       []string{"sm", "md", "lg", "xl"},
		},
		{
			ID: "tabs", Label: "Tabs", Category: "navigation",
			Description: "Tabbed content container.",
			ChildrenOK:  true,
			Variants:    []string{"default", "line"},
		},
		{
			ID: "accordion", Label: "Accordion", Category: "navigation",
			Description: "Expandable/collapsible section list.",
			Variants:    []string{"single", "multiple"},
			States:      []string{"collapsible", "disabled"},
		},
		{ID: "image", Label: "Image", Category: "media", Description: "Responsive image bound to an asset or URL."},
		{ID: "video", Label: "Video", Category: "media", Description: "HTML5 video player or looping hero background video."},
		{ID: "svg", Label: "Custom SVG", Category: "media", Description: "Sanitized inline SVG vector graphic supporting currentColor and stroke animations."},
	}
}

// FlowNodeCatalog returns the canonical Studio flow node types.
func FlowNodeCatalog() []CatalogEntry {
	return []CatalogEntry{
		{ID: "start", Label: "Start", Category: "control", Description: "Entry node of a flow."},
		{ID: "end", Label: "End", Category: "control", Description: "Normal termination node of a flow."},
		{ID: "assign", Label: "Assign", Category: "data", Description: "Assigns values to local or output variables."},
		{ID: "if", Label: "If", Category: "branch", Description: "Conditional branch with true/false outgoing edges."},
		{ID: "switch", Label: "Switch", Category: "branch", Description: "Multi-way conditional branch."},
		{ID: "forEach", Label: "For Each", Category: "loop", Description: "Iterates over a list variable."},
		{ID: "runServerAction", Label: "Run Server Action", Category: "action", Description: "Invokes another server or repository action."},
		{ID: "runClientAction", Label: "Run Client Action", Category: "action", Description: "Invokes a client action."},
		{ID: "navigate", Label: "Navigate", Category: "navigation", Description: "Navigates to another screen in a clientAction. Set props.screenId to the target screen element ID; outgoing edge port is 'out'."},
		{ID: "feedbackMessage", Label: "Feedback Message", Category: "ui", Description: "Shows a toast notification in a clientAction. Set props.message (quoted expression, e.g. '\"Saved!\"') and props.messageType ('success'|'info'|'warning'|'error'); outgoing edge port is 'out'."},
		{ID: "sql", Label: "SQL / Query", Category: "data", Description: "Executes a repository query or CRUD operation."},
		{ID: "httpRequest", Label: "HTTP Request", Category: "integration", Description: "Calls an external REST service."},
		{ID: "raiseException", Label: "Raise Exception", Category: "error", Description: "Raises a typed HTTP/domain exception (mapped to RFC 9457)."},
		{ID: "exceptionHandler", Label: "Exception Handler", Category: "error", Description: "Catches exceptions within the flow."},
	}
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
