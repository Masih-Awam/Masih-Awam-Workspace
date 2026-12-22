package studio

import "github.com/google/uuid"

func defaultFrontendElements() []any {
	tokens := map[string]any{
		"id":           uuid.NewString(),
		"kind":         "designTokens",
		"name":         "Tokens",
		"radius":       "0.5rem",
		"contentWidth": "720px",
		"wideWidth":    "1200px",
		"fonts": map[string]any{
			"sans":  "Inter, ui-sans-serif, system-ui, sans-serif",
			"serif": "ui-serif, Georgia, serif",
			"mono":  "JetBrains Mono, ui-monospace, Menlo, monospace",
		},
		"colors": map[string]any{
			"primary":                "#18181b",
			"primary-foreground":     "#fafafa",
			"secondary":              "#f4f4f5",
			"secondary-foreground":   "#18181b",
			"accent":                 "#f4f4f5",
			"accent-foreground":      "#18181b",
			"background":             "#ffffff",
			"foreground":             "#09090b",
			"card":                   "#ffffff",
			"card-foreground":        "#09090b",
			"popover":                "#ffffff",
			"popover-foreground":     "#09090b",
			"muted":                  "#f4f4f5",
			"muted-foreground":       "#71717a",
			"border":                 "#e4e4e7",
			"input":                  "#e4e4e7",
			"ring":                   "#18181b",
			"success":                "#15803d",
			"warning":                "#b45309",
			"destructive":            "#ef4444",
			"destructive-foreground": "#fafafa",
		},
	}

	comp := func(name, widget, shadcn, classes string, props map[string]string) map[string]any {
		m := map[string]any{
			"id":      uuid.NewString(),
			"kind":    "uiComponent",
			"name":    name,
			"widget":  widget,
			"shadcn":  shadcn,
			"classes": classes,
		}
		if len(props) > 0 {
			m["props"] = props
		} else {
			m["props"] = map[string]string{}
		}
		return m
	}

	out := []any{
		tokens,
		comp("Alert", "container", "alert", "relative w-full rounded-lg border border-border bg-card px-4 py-3 text-sm text-card-foreground", map[string]string{"layout": "column", "title": `"Heads up!"`, "description": `"Alert message."`, "variant": "default"}),
		comp("Avatar", "image", "avatar", "relative flex size-10 shrink-0 overflow-hidden rounded-full border border-border bg-muted", map[string]string{"fallback": `"CN"`, "alt": `"Avatar"`}),
		comp("Badge", "text", "badge", "inline-flex items-center rounded-md border border-transparent bg-primary px-2.5 py-0.5 text-xs font-semibold text-primary-foreground", map[string]string{"style": "body", "text": `"Badge"`, "variant": "default"}),
		comp("Breadcrumb", "container", "breadcrumb", "flex flex-wrap items-center gap-1.5 text-sm text-muted-foreground", map[string]string{"layout": "row", "items": `["Home","Section"]`}),
		comp("Button", "button", "button", "inline-flex h-9 items-center justify-center gap-2 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90", map[string]string{"label": `"Button"`, "size": "default", "variant": "default"}),
		comp("Card", "container", "card", "flex flex-col gap-4 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", map[string]string{"layout": "column"}),
		comp("Checkbox", "input", "checkbox", "inline-flex items-center gap-2 text-sm font-medium text-foreground", map[string]string{"inputType": "text", "label": `"Accept terms and conditions"`, "checked": "true"}),
		comp("DataTable", "list", "data-table", "w-full overflow-hidden rounded-md border border-border bg-card text-sm text-card-foreground shadow-xs", map[string]string{"columns": `["Col1","Col2"]`, "rows": `[]`, "emptyMessage": `"Nothing to show."`, "placeholder": `"Filter..."`}),
		comp("Dialog", "dialog", "dialog", "grid w-full max-w-lg gap-4 rounded-lg border border-border bg-background p-6 text-foreground shadow-lg", map[string]string{"open": "False", "title": `"Edit profile"`, "description": `"Make changes to your profile here."`, "triggerLabel": `"Open Dialog"`}),
		comp("DropdownMenu", "container", "dropdown-menu", "inline-block", map[string]string{"triggerLabel": `"Open Menu"`}),
		comp("Form", "form", "form", "grid gap-4 rounded-lg border border-border bg-card p-5 text-card-foreground shadow-xs", nil),
		comp("Input", "input", "input", "flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs placeholder:text-muted-foreground", map[string]string{"inputType": "text", "label": `"Label"`, "placeholder": `"Enter value"`, "required": "false"}),
		comp("Kbd", "text", "kbd", "pointer-events-none inline-flex h-5 select-none items-center gap-1 rounded border border-border bg-muted px-1.5 font-mono text-[10px] font-medium text-muted-foreground", map[string]string{"style": "body", "text": `"⌘K"`}),
		comp("Progress", "container", "progress", "relative h-2 w-full overflow-hidden rounded-full bg-primary/20", map[string]string{"layout": "column", "value": "66"}),
		comp("Select", "input", "select", "flex h-9 w-full items-center justify-between rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs", map[string]string{"inputType": "text", "label": `"Select"`, "placeholder": `"Select an option"`, "options": `[]`, "required": "false"}),
		comp("Separator", "container", "separator", "h-px w-full shrink-0 bg-border", map[string]string{"layout": "column", "orientation": "horizontal"}),
		comp("Sidebar", "container", "sidebar", "flex h-full w-64 flex-col gap-2 rounded-lg border border-border bg-card p-3 text-card-foreground", map[string]string{"layout": "column"}),
		comp("Sonner", "container", "sonner", "flex items-center justify-between gap-3 rounded-lg border border-border bg-background px-4 py-3 text-sm text-foreground shadow-lg", map[string]string{"title": `"Event has been created"`, "description": `"Saved successfully."`, "triggerLabel": `"Undo"`, "variant": "default"}),
		comp("Spinner", "text", "spinner", "inline-flex items-center gap-2 text-sm text-muted-foreground", map[string]string{"text": `"Loading..."`}),
		comp("Switch", "input", "switch", "inline-flex items-center gap-2 text-sm font-medium text-foreground", map[string]string{"inputType": "text", "label": `"Toggle"`, "checked": "true", "required": "false"}),
		comp("Table", "list", "table", "w-full overflow-hidden rounded-md border border-border bg-card text-sm text-card-foreground", map[string]string{"columns": `["Col1","Col2"]`, "rows": `[]`, "emptyMessage": `"Nothing to show."`}),
		comp("Tabs", "container", "tabs", "flex w-full flex-col gap-2", map[string]string{"layout": "column", "value": `"tab1"`, "items": `[]`}),
		comp("Textarea", "input", "textarea", "flex min-h-20 w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground shadow-xs placeholder:text-muted-foreground", map[string]string{"inputType": "text", "label": `"Message"`, "placeholder": `"Type here..."`, "required": "false"}),
		comp("Tooltip", "text", "tooltip", "inline-flex items-center justify-center rounded-md border border-input bg-background px-3 py-1.5 text-sm font-medium text-foreground shadow-xs", map[string]string{"triggerLabel": `"Hover"`, "text": `"Add to library"`}),
		comp("Typography", "text", "typography", "scroll-m-20 text-2xl font-semibold tracking-tight text-foreground", map[string]string{"level": "h2", "style": "body", "text": `"Heading"`}),
		comp("Accordion", "container", "accordion", "w-full divide-y divide-border rounded-lg border border-border bg-card text-card-foreground", map[string]string{"layout": "column", "type": "single", "collapsible": "true", "items": `[{"value":"item-1","title":"Overview","content":"Summary details."}]`}),
		comp("AlertDialog", "dialog", "alert-dialog", "grid w-full max-w-lg gap-4 rounded-lg border border-border bg-background p-6 text-foreground shadow-lg", map[string]string{"open": "False", "title": `"Confirm action"`, "description": `"This action cannot be undone."`, "triggerLabel": `"Confirm"`}),
		comp("Chart", "container", "chart", "w-full rounded-xl border border-border bg-card p-4 text-card-foreground shadow-xs", map[string]string{"layout": "column", "chartType": "bar", "title": `"Overview"`, "data": `[{"label":"Jan","value":40},{"label":"Feb","value":65},{"label":"Mar","value":82}]`}),
		comp("Command", "container", "command", "flex w-full flex-col overflow-hidden rounded-lg border border-border bg-popover text-popover-foreground shadow-md", map[string]string{"layout": "column", "placeholder": `"Type a command or search..."`}),
		comp("DatePicker", "input", "date-picker", "flex h-9 w-full items-center justify-between rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs", map[string]string{"inputType": "text", "label": `"Date"`, "placeholder": `"Pick a date"`, "required": "false"}),
		comp("Empty", "container", "empty", "flex flex-col items-center justify-center gap-3 rounded-xl border border-dashed border-border bg-card/50 p-8 text-center text-card-foreground", map[string]string{"layout": "column", "title": `"No records yet"`, "description": `"Create your first item to get started."`}),
		comp("Pagination", "container", "pagination", "flex items-center justify-center gap-1", map[string]string{"layout": "row", "page": "1", "totalPages": "5"}),
		comp("Popover", "container", "popover", "rounded-md border border-border bg-popover p-4 text-popover-foreground shadow-md", map[string]string{"layout": "column", "triggerLabel": `"Open"`}),
		comp("ScrollArea", "container", "scroll-area", "relative overflow-auto rounded-md border border-border", map[string]string{"layout": "column"}),
		comp("Sheet", "dialog", "sheet", "fixed inset-y-0 right-0 z-50 flex w-80 flex-col gap-4 border-l border-border bg-background p-6 text-foreground shadow-xl", map[string]string{"open": "False", "title": `"Details"`, "description": `"Inspect details."`, "triggerLabel": `"Open Sheet"`}),
		comp("Skeleton", "container", "skeleton", "animate-pulse rounded-md bg-muted", map[string]string{"layout": "column"}),
		comp("ToggleGroup", "container", "toggle-group", "inline-flex items-center gap-1 rounded-md border border-border bg-muted/40 p-1", map[string]string{"layout": "row", "type": "single"}),
	}
	return out
}
