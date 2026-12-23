package studio

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

var (
	ErrInvalidWidgetType   = errors.New("invalid widget type")
	ErrNonContainerParent  = errors.New("target parent widget is not a container")
	ErrWidgetNotFound      = errors.New("widget not found")
	ErrInvalidWidgetAction = errors.New("invalid widget tree action")
)

// KnownWidgetTypes lists the 16 canonical Studio widget types from apps/src/domain/widgets.ts.
var KnownWidgetTypes = []string{
	"container",
	"folder",
	"form",
	"text",
	"expression",
	"image",
	"video",
	"svg",
	"icon",
	"dialog",
	"button",
	"link",
	"input",
	"list",
	"if",
	"blockInstance",
}

// ContainerWidgetTypes lists widget types that can hold child widgets.
var ContainerWidgetTypes = []string{
	"container",
	"folder",
	"form",
	"dialog",
	"list",
	"if",
}

// WidgetInput defines a canonical Studio widget node for screen/block upserts and tree mutations.
type WidgetInput struct {
	ID          string            `json:"id,omitempty"`
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	Props       map[string]string `json:"props,omitempty"`
	Classes     string            `json:"classes,omitempty"`
	ComponentID string            `json:"componentId,omitempty"`
	Style       map[string]any    `json:"style,omitempty"`
	Children    []WidgetInput     `json:"children,omitempty"`
}

// UpdateDesignTokensInput merges design token properties onto the project's designTokens element.
type UpdateDesignTokensInput struct {
	Name         string            `json:"name,omitempty"`
	StylePreset  *string           `json:"stylePreset,omitempty"`
	Colors       map[string]string `json:"colors,omitempty"`
	DarkColors   map[string]string `json:"darkColors,omitempty"`
	Fonts        map[string]string `json:"fonts,omitempty"`
	Radius       *string           `json:"radius,omitempty"`
	ContentWidth *string           `json:"contentWidth,omitempty"`
	WideWidth    *string           `json:"wideWidth,omitempty"`
	IconLibrary  *string           `json:"iconLibrary,omitempty"`
	IconWeight   *string           `json:"iconWeight,omitempty"`
}

// UpsertScreenInput creates or partially updates a screen element in the project document.
// Nil optional fields preserve existing values on update; non-nil empty values clear them where allowed.
type UpsertScreenInput struct {
	ID        string             `json:"id,omitempty"`
	Name      *string            `json:"name,omitempty"`
	Route     *string            `json:"route,omitempty"`
	Access    *string            `json:"access,omitempty"`    // "anyone" | "signedIn"
	ColorMode *string            `json:"colorMode,omitempty"` // "light" | "dark"
	FolderID  *string            `json:"folderId,omitempty"`
	Inputs    *[]map[string]any  `json:"inputs,omitempty"`
	Locals    *[]map[string]any  `json:"locals,omitempty"`
	Handlers  *map[string]string `json:"handlers,omitempty"`
	Style     *map[string]any    `json:"style,omitempty"`
	Widgets   []WidgetInput      `json:"widgets,omitempty"`
}

// UpsertBlockInput creates or partially updates a reusable block element in the project document.
// Nil optional fields preserve existing values on update; non-nil empty values clear them where allowed.
type UpsertBlockInput struct {
	ID       string             `json:"id,omitempty"`
	Name     *string            `json:"name,omitempty"`
	FolderID *string            `json:"folderId,omitempty"`
	Inputs   *[]map[string]any  `json:"inputs,omitempty"`
	Locals   *[]map[string]any  `json:"locals,omitempty"`
	Events   *[]map[string]any  `json:"events,omitempty"`
	Handlers *map[string]string `json:"handlers,omitempty"`
	Style    *map[string]any    `json:"style,omitempty"`
	Widgets  []WidgetInput      `json:"widgets,omitempty"`
}

// MutateWidgetTreeInput describes a granular widget tree mutation inside a screen or block.
type MutateWidgetTreeInput struct {
	ContainerID    string         `json:"containerId"` // screen or block ID
	Action         string         `json:"action"`      // "insert" | "insert_pattern" | "update" | "move" | "delete"
	ParentID       string         `json:"parentId,omitempty"`
	TargetParentID string         `json:"targetParentId,omitempty"`
	Index          *int           `json:"index,omitempty"`
	WidgetID       string         `json:"widgetId,omitempty"`
	PatternID      string         `json:"patternId,omitempty"`
	Widget         *WidgetInput   `json:"widget,omitempty"`
	Patch          *WidgetPatchIn `json:"patch,omitempty"`
}

// WidgetPatchIn holds partial updates for an existing widget.
type WidgetPatchIn struct {
	Name        *string           `json:"name,omitempty"`
	Props       map[string]string `json:"props,omitempty"`
	Classes     *string           `json:"classes,omitempty"`
	ComponentID *string           `json:"componentId,omitempty"`
	Style       *map[string]any   `json:"style,omitempty"`
}

// UpdateDesignTokens merges token updates onto the project's designTokens element (creating one if absent).
func UpdateDesignTokens(doc map[string]any, in UpdateDesignTokensInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	elements := sliceOfMaps(doc["elements"])
	var tokens map[string]any
	for _, el := range elements {
		if strField(el, "kind") == "designTokens" {
			tokens = el
			break
		}
	}
	if tokens == nil {
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = "Tokens"
		}
		tokens = map[string]any{
			"id":     uuid.NewString(),
			"kind":   "designTokens",
			"name":   name,
			"colors": map[string]any{},
			"fonts":  map[string]any{},
		}
		elements = append(elements, tokens)
	}
	if in.StylePreset != nil {
		preset, ok := normalizeStylePreset(*in.StylePreset)
		if !ok {
			return nil, fmt.Errorf("invalid stylePreset %q: expected one of shadcn, fluent, material, apple, linear, brutalist, avalonia", *in.StylePreset)
		}
		if preset == "" {
			delete(tokens, "stylePreset")
		} else {
			tokens["stylePreset"] = preset
		}
	}
	if len(in.Colors) > 0 {
		colors, _ := tokens["colors"].(map[string]any)
		if colors == nil {
			colors = map[string]any{}
		}
		for k, v := range in.Colors {
			if !isSafeCSSTokenValue(v) {
				return nil, fmt.Errorf("invalid color token value for %q", k)
			}
			colors[normalizeColorTokenKey(k)] = strings.TrimSpace(v)
		}
		tokens["colors"] = colors
	}
	if len(in.DarkColors) > 0 {
		darkColors, _ := tokens["darkColors"].(map[string]any)
		if darkColors == nil {
			darkColors = map[string]any{}
		}
		for k, v := range in.DarkColors {
			if !isSafeCSSTokenValue(v) {
				return nil, fmt.Errorf("invalid darkColors token value for %q", k)
			}
			darkColors[normalizeColorTokenKey(k)] = strings.TrimSpace(v)
		}
		tokens["darkColors"] = darkColors
	}
	if len(in.Fonts) > 0 {
		fonts, _ := tokens["fonts"].(map[string]any)
		if fonts == nil {
			fonts = map[string]any{}
		}
		for k, v := range in.Fonts {
			if k != "sans" && k != "serif" && k != "mono" {
				return nil, fmt.Errorf("invalid font token key %q: allowed sans, serif, mono", k)
			}
			if !isSafeCSSTokenValue(v) {
				return nil, fmt.Errorf("invalid font token value for %q", k)
			}
			if err := ValidateDesignSystemFontStack(v); err != nil {
				return nil, err
			}
			fonts[k] = strings.TrimSpace(v)
		}
		tokens["fonts"] = fonts
	}
	if in.Radius != nil {
		if !isSafeCSSTokenValue(*in.Radius) {
			return nil, errors.New("invalid radius token value")
		}
		tokens["radius"] = strings.TrimSpace(*in.Radius)
	}
	if in.ContentWidth != nil {
		if !isSafeCSSTokenValue(*in.ContentWidth) {
			return nil, errors.New("invalid contentWidth token value")
		}
		tokens["contentWidth"] = strings.TrimSpace(*in.ContentWidth)
	}
	if in.WideWidth != nil {
		if !isSafeCSSTokenValue(*in.WideWidth) {
			return nil, errors.New("invalid wideWidth token value")
		}
		tokens["wideWidth"] = strings.TrimSpace(*in.WideWidth)
	}
	if in.IconLibrary != nil {
		v := strings.TrimSpace(strings.ToLower(*in.IconLibrary))
		if v == "" {
			delete(tokens, "iconLibrary")
		} else {
			tokens["iconLibrary"] = v
		}
	}
	if in.IconWeight != nil {
		v := strings.TrimSpace(strings.ToLower(*in.IconWeight))
		if v == "" {
			delete(tokens, "iconWeight")
		} else {
			tokens["iconWeight"] = v
		}
	}
	doc["elements"] = toAnySlice(elements)
	return tokens, nil
}

// UpsertScreen creates or partially updates a canonical Studio screen element.
// When updating an existing screen (matched by ID), only non-nil input fields are modified;
// omitted fields and extra/legacy keys are preserved.
func UpsertScreen(doc map[string]any, in UpsertScreenInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	id := strings.TrimSpace(in.ID)
	existing := findElementByIDAndKind(doc, id, "screen")
	if existing == nil {
		if in.Name == nil || in.Route == nil {
			return nil, domain.ErrInvalidProject
		}
		name := strings.TrimSpace(*in.Name)
		route := strings.TrimSpace(*in.Route)
		if name == "" || route == "" || !strings.HasPrefix(route, "/") {
			return nil, domain.ErrInvalidProject
		}
		access := "anyone"
		if in.Access != nil {
			a := strings.TrimSpace(*in.Access)
			if a != "" {
				access = a
			}
		}
		if access != "anyone" && access != "signedIn" {
			return nil, domain.ErrInvalidProject
		}
		colorMode := ""
		if in.ColorMode != nil {
			colorMode = strings.TrimSpace(*in.ColorMode)
			if colorMode != "" && colorMode != "light" && colorMode != "dark" {
				return nil, domain.ErrInvalidProject
			}
		}
		if id == "" {
			id = uuid.NewString()
		}
		widgets, err := normalizeWidgetSlice(in.Widgets, buildShadcnComponentIndex(doc))
		if err != nil {
			return nil, err
		}
		screen := map[string]any{
			"id":       id,
			"kind":     "screen",
			"name":     name,
			"route":    route,
			"access":   access,
			"inputs":   []any{},
			"outputs":  []any{},
			"locals":   []any{},
			"handlers": map[string]string{},
			"widgets":  toAnySlice(widgets),
		}
		if in.Inputs != nil {
			screen["inputs"] = nonNilMaps(*in.Inputs)
		}
		if in.Locals != nil {
			screen["locals"] = nonNilMaps(*in.Locals)
		}
		applyHandlerPatch(screen, in.Handlers)
		if in.FolderID != nil {
			if f := strings.TrimSpace(*in.FolderID); f != "" {
				screen["folderId"] = f
			}
		}
		if colorMode != "" {
			screen["colorMode"] = colorMode
		}
		applyStyleReplace(screen, in.Style)

		upsertElement(doc, screen)
		return screen, nil
	}

	screen := cloneMap(existing)
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, domain.ErrInvalidProject
		}
		screen["name"] = name
	}
	if in.Route != nil {
		route := strings.TrimSpace(*in.Route)
		if route == "" || !strings.HasPrefix(route, "/") {
			return nil, domain.ErrInvalidProject
		}
		screen["route"] = route
	}
	if in.Access != nil {
		access := strings.TrimSpace(*in.Access)
		if access == "" {
			access = "anyone"
		}
		if access != "anyone" && access != "signedIn" {
			return nil, domain.ErrInvalidProject
		}
		screen["access"] = access
	}
	if in.ColorMode != nil {
		colorMode := strings.TrimSpace(*in.ColorMode)
		if colorMode == "" {
			delete(screen, "colorMode")
		} else if colorMode != "light" && colorMode != "dark" {
			return nil, domain.ErrInvalidProject
		} else {
			screen["colorMode"] = colorMode
		}
	}
	if in.FolderID != nil {
		folderID := strings.TrimSpace(*in.FolderID)
		if folderID == "" {
			delete(screen, "folderId")
		} else {
			screen["folderId"] = folderID
		}
	}
	if in.Inputs != nil {
		screen["inputs"] = nonNilMaps(*in.Inputs)
	}
	if in.Locals != nil {
		screen["locals"] = nonNilMaps(*in.Locals)
	}
	applyHandlerPatch(screen, in.Handlers)
	applyStyleReplace(screen, in.Style)
	if in.Widgets != nil {
		widgets, err := normalizeWidgetSlice(in.Widgets, buildShadcnComponentIndex(doc))
		if err != nil {
			return nil, err
		}
		screen["widgets"] = toAnySlice(widgets)
	}

	upsertElement(doc, screen)
	return screen, nil
}

// UpsertBlock creates or partially updates a reusable Studio block element.
// When updating an existing block (matched by ID), only non-nil input fields are modified;
// omitted fields (including events, inputs, locals, handlers, style, folderId, widgets, outputs, extra keys) are preserved.
func UpsertBlock(doc map[string]any, in UpsertBlockInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	id := strings.TrimSpace(in.ID)
	existing := findElementByIDAndKind(doc, id, "block")
	if existing == nil {
		if in.Name == nil {
			return nil, domain.ErrInvalidProject
		}
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, domain.ErrInvalidProject
		}
		if id == "" {
			id = uuid.NewString()
		}
		widgets, err := normalizeWidgetSlice(in.Widgets, buildShadcnComponentIndex(doc))
		if err != nil {
			return nil, err
		}
		block := map[string]any{
			"id":       id,
			"kind":     "block",
			"name":     name,
			"inputs":   []any{},
			"outputs":  []any{},
			"locals":   []any{},
			"events":   []any{},
			"handlers": map[string]string{},
			"widgets":  toAnySlice(widgets),
		}
		if in.Inputs != nil {
			block["inputs"] = nonNilMaps(*in.Inputs)
		}
		if in.Locals != nil {
			block["locals"] = nonNilMaps(*in.Locals)
		}
		if in.Events != nil {
			block["events"] = normalizeBlockEvents(*in.Events)
		}
		applyHandlerPatch(block, in.Handlers)
		if in.FolderID != nil {
			if f := strings.TrimSpace(*in.FolderID); f != "" {
				block["folderId"] = f
			}
		}
		applyStyleReplace(block, in.Style)

		upsertElement(doc, block)
		return block, nil
	}

	block := cloneMap(existing)
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, domain.ErrInvalidProject
		}
		block["name"] = name
	}
	if in.FolderID != nil {
		folderID := strings.TrimSpace(*in.FolderID)
		if folderID == "" {
			delete(block, "folderId")
		} else {
			block["folderId"] = folderID
		}
	}
	if in.Inputs != nil {
		block["inputs"] = nonNilMaps(*in.Inputs)
	}
	if in.Locals != nil {
		block["locals"] = nonNilMaps(*in.Locals)
	}
	if in.Events != nil {
		block["events"] = normalizeBlockEvents(*in.Events)
	}
	applyHandlerPatch(block, in.Handlers)
	applyStyleReplace(block, in.Style)
	if in.Widgets != nil {
		widgets, err := normalizeWidgetSlice(in.Widgets, buildShadcnComponentIndex(doc))
		if err != nil {
			return nil, err
		}
		block["widgets"] = toAnySlice(widgets)
	}

	upsertElement(doc, block)
	return block, nil
}

// MutateWidgetTree performs insert, update, move, or delete on a screen or block widget tree.
func MutateWidgetTree(doc map[string]any, in MutateWidgetTreeInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	elements := sliceOfMaps(doc["elements"])
	var container map[string]any
	for _, el := range elements {
		if strField(el, "id") == in.ContainerID {
			k := strField(el, "kind")
			if k == "screen" || k == "block" {
				container = el
				break
			}
		}
	}
	if container == nil {
		return nil, ErrElementNotFound
	}

	rootWidgets := sliceOfMaps(container["widgets"])

	switch in.Action {
	case "insert":
		if in.Widget == nil {
			return nil, domain.ErrInvalidProject
		}
		node, err := normalizeWidget(*in.Widget, buildShadcnComponentIndex(doc))
		if err != nil {
			return nil, err
		}
		idx := -1
		if in.Index != nil {
			idx = *in.Index
		}
		updated, err := insertWidget(rootWidgets, in.ParentID, idx, node)
		if err != nil {
			return nil, err
		}
		container["widgets"] = toAnySlice(updated)
		doc["elements"] = toAnySlice(elements)
		return node, nil

	case "insert_pattern":
		if strings.TrimSpace(in.PatternID) == "" {
			return nil, domain.ErrInvalidProject
		}
		defaultScreenID := ""
		if strField(container, "kind") == "screen" {
			defaultScreenID = strField(container, "id")
		}
		node, err := BuildPatternWidget(in.PatternID, CollectWidgetNames(rootWidgets), defaultScreenID)
		if err != nil {
			return nil, err
		}
		idx := -1
		if in.Index != nil {
			idx = *in.Index
		}
		updated, err := insertWidget(rootWidgets, in.ParentID, idx, node)
		if err != nil {
			return nil, err
		}
		container["widgets"] = toAnySlice(updated)
		elements = ScaffoldPatternBindings(elements, container, node)
		doc["elements"] = toAnySlice(elements)
		return node, nil

	case "update":
		if in.WidgetID == "" || in.Patch == nil {
			return nil, domain.ErrInvalidProject
		}
		if in.Patch.Classes != nil && hardcodedColorClassPattern.MatchString(*in.Patch.Classes) {
			return nil, fmt.Errorf("%w: classes %q uses hardcoded color; use semantic token classes (bg-primary, text-primary-foreground, bg-background, bg-card, border-border)", ErrHardcodedColor, *in.Patch.Classes)
		}
		if in.Patch.Style != nil && len(*in.Patch.Style) > 0 && hasHardcodedStyleColor(*in.Patch.Style) {
			return nil, fmt.Errorf("%w: widget %q style patch contains hardcoded color; use designTokens and semantic token classes instead", ErrHardcodedColor, in.WidgetID)
		}
		target, found := findAndUpdateWidget(rootWidgets, in.WidgetID, *in.Patch)
		if !found {
			return nil, ErrWidgetNotFound
		}
		container["widgets"] = toAnySlice(rootWidgets)
		doc["elements"] = toAnySlice(elements)
		return target, nil

	case "delete":
		if in.WidgetID == "" {
			return nil, domain.ErrInvalidProject
		}
		updated, removed := removeWidget(rootWidgets, in.WidgetID)
		if removed == nil {
			return nil, ErrWidgetNotFound
		}
		container["widgets"] = toAnySlice(updated)
		doc["elements"] = toAnySlice(elements)
		return removed, nil

	case "move":
		if in.WidgetID == "" {
			return nil, domain.ErrInvalidProject
		}
		without, removed := removeWidget(rootWidgets, in.WidgetID)
		if removed == nil {
			return nil, ErrWidgetNotFound
		}
		idx := -1
		if in.Index != nil {
			idx = *in.Index
		}
		updated, err := insertWidget(without, in.TargetParentID, idx, removed)
		if err != nil {
			return nil, err
		}
		container["widgets"] = toAnySlice(updated)
		doc["elements"] = toAnySlice(elements)
		return removed, nil

	default:
		return nil, ErrInvalidWidgetAction
	}
}
