package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

type updateDesignTokensMCPInput struct {
	ProjectID       string            `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64            `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	Name            string            `json:"name,omitempty" jsonschema:"Optional design tokens element name"`
	StylePreset     *string           `json:"stylePreset,omitempty" jsonschema:"Visual system preset: shadcn, fluent, material, apple, linear, brutalist, or avalonia"`
	Colors          map[string]string `json:"colors,omitempty" jsonschema:"Light-mode semantic color hex values using kebab-case keys (primary, primary-foreground, background, foreground, card, card-foreground, muted, muted-foreground, border, success, warning, destructive)"`
	DarkColors      map[string]string `json:"darkColors,omitempty" jsonschema:"Dark-mode semantic color hex overrides using kebab-case keys (background, card, foreground, muted, muted-foreground, border, primary, primary-foreground)"`
	Fonts           map[string]string `json:"fonts,omitempty" jsonschema:"Font stacks (sans, mono, serif)"`
	Radius          *string           `json:"radius,omitempty" jsonschema:"Base corner radius (e.g. 0.25rem for Fluent 2, 0.5rem for SaaS, 0rem for Brutalist)"`
	ContentWidth    *string           `json:"contentWidth,omitempty" jsonschema:"Standard content container width (e.g. 960px)"`
	WideWidth       *string           `json:"wideWidth,omitempty" jsonschema:"Wide layout container width (e.g. 1360px)"`
	IconLibrary     *string           `json:"iconLibrary,omitempty" jsonschema:"Icon pack: lucide, tabler, phosphor, remix, hugeicons, heroicons, or material-symbols"`
	IconWeight      *string           `json:"iconWeight,omitempty" jsonschema:"Icon weight: thin, light, regular, medium, bold, fill, or duotone"`
}

type upsertScreenMCPInput struct {
	ProjectID       string             `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64             `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID              string             `json:"id,omitempty" jsonschema:"Screen ID (omit to generate; provide existing ID to partially update)"`
	Name            *string            `json:"name,omitempty" jsonschema:"Screen display name (required on create; omit on update to preserve)"`
	Route           *string            `json:"route,omitempty" jsonschema:"URL route starting with / (required on create; omit on update to preserve)"`
	Access          *string            `json:"access,omitempty" jsonschema:"Access policy: anyone or signedIn (omit on update to preserve)"`
	ColorMode       *string            `json:"colorMode,omitempty" jsonschema:"Optional per-screen theme polarity override: light or dark (empty string clears; omit to preserve)"`
	FolderID        *string            `json:"folderId,omitempty" jsonschema:"Optional interface folder ID (empty string clears; omit to preserve)"`
	Inputs          *[]map[string]any  `json:"inputs,omitempty" jsonschema:"Optional screen input parameters (empty array clears; omit to preserve)"`
	Locals          *[]map[string]any  `json:"locals,omitempty" jsonschema:"Optional screen local variables (empty array clears; omit to preserve)"`
	Handlers        *map[string]string `json:"handlers,omitempty" jsonschema:"Lifecycle event to clientAction ID patch map (empty map clears all; empty string value deletes that key; omit to preserve)"`
	Style           *map[string]any    `json:"style,omitempty" jsonschema:"Optional root screen BlockStyle (empty object clears; omit to preserve)"`
	Widgets         []map[string]any   `json:"widgets,omitempty" jsonschema:"Canonical Studio widget tree (omit when updating an existing screen to preserve existing widgets)"`
}

type upsertBlockMCPInput struct {
	ProjectID       string             `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64             `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID              string             `json:"id,omitempty" jsonschema:"Block ID (omit to generate; provide existing ID to partially update)"`
	Name            *string            `json:"name,omitempty" jsonschema:"Reusable block display name (required on create; omit on update to preserve)"`
	FolderID        *string            `json:"folderId,omitempty" jsonschema:"Optional interface folder ID (empty string clears; omit to preserve)"`
	Inputs          *[]map[string]any  `json:"inputs,omitempty" jsonschema:"Optional block input parameters (empty array clears; omit to preserve)"`
	Locals          *[]map[string]any  `json:"locals,omitempty" jsonschema:"Optional block local variables (empty array clears; omit to preserve)"`
	Events          *[]map[string]any  `json:"events,omitempty" jsonschema:"Optional block event definitions (empty array clears; omit to preserve)"`
	Handlers        *map[string]string `json:"handlers,omitempty" jsonschema:"Lifecycle event to clientAction ID patch map (empty map clears all; empty string value deletes that key; omit to preserve)"`
	Style           *map[string]any    `json:"style,omitempty" jsonschema:"Optional root block BlockStyle (empty object clears; omit to preserve)"`
	Widgets         []map[string]any   `json:"widgets,omitempty" jsonschema:"Canonical Studio widget tree (omit when updating an existing block to preserve existing widgets)"`
}

type mutateWidgetTreeMCPInput struct {
	ProjectID       string                `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64                `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ContainerID     string                `json:"containerId" jsonschema:"Target screen or block ID"`
	Action          string                `json:"action" jsonschema:"Mutation action: insert, insert_pattern, update, move, or delete"`
	ParentID        string                `json:"parentId,omitempty" jsonschema:"Parent container widget ID for insert (empty for root)"`
	TargetParentID  string                `json:"targetParentId,omitempty" jsonschema:"Destination container widget ID for move (empty for root)"`
	Index           *int                  `json:"index,omitempty" jsonschema:"Optional insertion index"`
	WidgetID        string                `json:"widgetId,omitempty" jsonschema:"Target widget ID for update, move, or delete"`
	PatternID       string                `json:"patternId,omitempty" jsonschema:"Built-in Studio template ID for action=insert_pattern (e.g. dashboard-page, login-screen, stat-cards, page-header, data-table-card)"`
	Widget          map[string]any        `json:"widget,omitempty" jsonschema:"Widget definition for insert"`
	Patch           *studio.WidgetPatchIn `json:"patch,omitempty" jsonschema:"Partial widget updates for update (supports name, props, classes, componentId, and structured style patch)"`
}

type uiMutationOutput struct {
	ProjectID       string              `json:"projectId"`
	ElementID       string              `json:"elementId"`
	Version         int64               `json:"version"`
	Status          string              `json:"status"`
	NamedWidgets    map[string]string   `json:"namedWidgets,omitempty"`
	PublishGate     string              `json:"publishGate,omitempty"`
	DiagnosticCount int                 `json:"diagnosticCount,omitempty"`
	WarningCount    int                 `json:"warningCount,omitempty"`
	Diagnostics     []studio.Diagnostic `json:"diagnostics,omitempty"`
}

func uiOutputFromMutation(res mutationOutput, elementID string) uiMutationOutput {
	return uiMutationOutput{
		ProjectID:       res.ProjectID,
		ElementID:       elementID,
		Version:         res.Version,
		Status:          res.Status,
		PublishGate:     res.PublishGate,
		DiagnosticCount: res.DiagnosticCount,
		WarningCount:    res.WarningCount,
		Diagnostics:     res.Diagnostics,
	}
}

type upsertComponentMCPInput struct {
	ProjectID       string            `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64            `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID              string            `json:"id,omitempty" jsonschema:"Component ID (omit to generate; provide existing ID to partially update)"`
	Name            string            `json:"name,omitempty" jsonschema:"Reusable component display name (required on create; omit on update to preserve)"`
	FolderID        *string           `json:"folderId,omitempty" jsonschema:"Optional interface folder ID (empty string clears; omit to preserve)"`
	Widget          string            `json:"widget,omitempty" jsonschema:"Backing canonical widget primitive (required on create; omit on update to preserve)"`
	Shadcn          *string           `json:"shadcn,omitempty" jsonschema:"Optional shadcn/ui registry slug (empty string clears; omit to preserve)"`
	Props           map[string]string `json:"props,omitempty" jsonschema:"Default widget props (omit on update to preserve)"`
	Classes         *string           `json:"classes,omitempty" jsonschema:"Default Tailwind utility classes using semantic tokens (omit on update to preserve)"`
}

func registerUITools(s *mcp.Server, deps Dependencies) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ui_update_design_tokens",
		Title:       "Update Design Tokens",
		Description: "Update the project's Design System (stylePreset: shadcn|fluent|material|apple|linear|brutalist|avalonia, domain-tailored colors & darkColors in kebab-case, fonts, radius, container widths, iconLibrary: lucide|tabler|phosphor|remix|hugeicons|heroicons|material-symbols, and iconWeight: thin|light|regular|medium|bold|fill|duotone).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateDesignTokensMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpdateDesignTokens(doc, studio.UpdateDesignTokensInput{
				Name:         in.Name,
				StylePreset:  in.StylePreset,
				Colors:       in.Colors,
				DarkColors:   in.DarkColors,
				Fonts:        in.Fonts,
				Radius:       in.Radius,
				ContentWidth: in.ContentWidth,
				WideWidth:    in.WideWidth,
				IconLibrary:  in.IconLibrary,
				IconWeight:   in.IconWeight,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, uiActionableErr(err)
		}
		return nil, uiOutputFromMutation(res, elementID), nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "ui_upsert_screen",
		Title:       "Upsert Screen",
		Description: "Create or update a Studio screen with validated widgets, classes, props, and route.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertScreenMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		widgets, err := decodeWidgets(in.Widgets)
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertScreen(doc, studio.UpsertScreenInput{
				ID:        in.ID,
				Name:      in.Name,
				Route:     in.Route,
				Access:    in.Access,
				ColorMode: in.ColorMode,
				FolderID:  in.FolderID,
				Inputs:    in.Inputs,
				Locals:    in.Locals,
				Handlers:  in.Handlers,
				Style:     in.Style,
				Widgets:   widgets,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, uiActionableErr(err)
		}
		return nil, uiOutputFromMutation(res, elementID), nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "ui_upsert_block",
		Title:       "Upsert Reusable Block",
		Description: "Create or update a reusable Studio UI block with validated widgets and events.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertBlockMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		widgets, err := decodeWidgets(in.Widgets)
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertBlock(doc, studio.UpsertBlockInput{
				ID:       in.ID,
				Name:     in.Name,
				FolderID: in.FolderID,
				Inputs:   in.Inputs,
				Locals:   in.Locals,
				Events:   in.Events,
				Handlers: in.Handlers,
				Style:    in.Style,
				Widgets:  widgets,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, uiActionableErr(err)
		}
		return nil, uiOutputFromMutation(res, elementID), nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "ui_mutate_widget_tree",
		Title:       "Mutate Widget Tree",
		Description: "Insert, insert_pattern (built-in Studio templates like dashboard-page, login-screen, stat-cards), update, move, or delete a widget inside a screen or block.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in mutateWidgetTreeMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		widget, err := decodeWidget(in.Widget)
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		var widgetID string
		var namedWidgets map[string]string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			w, err := studio.MutateWidgetTree(doc, studio.MutateWidgetTreeInput{
				ContainerID:    in.ContainerID,
				Action:         in.Action,
				ParentID:       in.ParentID,
				TargetParentID: in.TargetParentID,
				Index:          in.Index,
				WidgetID:       in.WidgetID,
				PatternID:      in.PatternID,
				Widget:         widget,
				Patch:          in.Patch,
			})
			if err != nil {
				return err
			}
			widgetID, _ = w["id"].(string)
			if in.Action == "insert_pattern" {
				namedWidgets = studio.CollectNamedWidgets(w)
			}
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, uiActionableErr(err)
		}
		out := uiOutputFromMutation(res, widgetID)
		out.NamedWidgets = namedWidgets
		return nil, out, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "ui_upsert_component",
		Title:       "Upsert Reusable UI Component",
		Description: "Create or partially update a reusable uiComponent definition (widget primitive, shadcn slug, props, and semantic Tailwind classes).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertComponentMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertUIComponent(doc, studio.UIComponentInput{
				ID:       in.ID,
				Name:     in.Name,
				FolderID: in.FolderID,
				Widget:   in.Widget,
				Shadcn:   in.Shadcn,
				Props:    in.Props,
				Classes:  in.Classes,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, uiActionableErr(err)
		}
		return nil, uiOutputFromMutation(res, elementID), nil
	})
}

func decodeWidgets(raw []map[string]any) ([]studio.WidgetInput, error) {
	if raw == nil {
		return nil, nil
	}
	if len(raw) == 0 {
		return []studio.WidgetInput{}, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var out []studio.WidgetInput
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func decodeWidget(raw map[string]any) (*studio.WidgetInput, error) {
	if raw == nil {
		return nil, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var out studio.WidgetInput
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func uiActionableErr(err error) error {
	switch {
	case errors.Is(err, studio.ErrInvalidWidgetType):
		return fmt.Errorf("%v: read workspace://catalogs/widgets for valid Studio widget types", err)
	case errors.Is(err, studio.ErrNonContainerParent):
		return err
	case errors.Is(err, studio.ErrWidgetNotFound):
		return fmt.Errorf("widget not found: inspect the screen/block via project_get_element first")
	case errors.Is(err, studio.ErrInvalidWidgetAction):
		return fmt.Errorf("invalid widget tree action: use insert, insert_pattern, update, move, or delete")
	default:
		return err
	}
}
