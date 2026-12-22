package studio

import (
	"errors"
	"fmt"
	"slices"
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

// KnownWidgetTypes lists the 15 canonical Studio widget types from apps/src/domain/widgets.ts.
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

// UpsertScreenInput creates or replaces a screen element in the project document.
type UpsertScreenInput struct {
	ID        string            `json:"id,omitempty"`
	Name      string            `json:"name"`
	Route     string            `json:"route"`
	Access    string            `json:"access,omitempty"`    // "anyone" | "signedIn"
	ColorMode string            `json:"colorMode,omitempty"` // "light" | "dark"
	FolderID  string            `json:"folderId,omitempty"`
	Inputs    []map[string]any  `json:"inputs,omitempty"`
	Locals    []map[string]any  `json:"locals,omitempty"`
	Handlers  map[string]string `json:"handlers,omitempty"`
	Style     map[string]any    `json:"style,omitempty"`
	Widgets   []WidgetInput     `json:"widgets"`
}

// UpsertBlockInput creates or replaces a reusable block element in the project document.
type UpsertBlockInput struct {
	ID       string            `json:"id,omitempty"`
	Name     string            `json:"name"`
	FolderID string            `json:"folderId,omitempty"`
	Inputs   []map[string]any  `json:"inputs,omitempty"`
	Locals   []map[string]any  `json:"locals,omitempty"`
	Events   []map[string]any  `json:"events,omitempty"`
	Handlers map[string]string `json:"handlers,omitempty"`
	Style    map[string]any    `json:"style,omitempty"`
	Widgets  []WidgetInput     `json:"widgets"`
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

func isSafeCSSTokenValue(raw string) bool {
	v := strings.TrimSpace(raw)
	if v == "" || len(v) > 256 {
		return false
	}
	if strings.ContainsAny(v, ";{}<>\r\n") {
		return false
	}
	lower := strings.ToLower(v)
	return !strings.Contains(lower, "url(") && !strings.Contains(lower, "expression(")
}

func normalizeStylePreset(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", true
	case "shadcn":
		return "shadcn", true
	case "fluent", "fluent2", "fluent-2":
		return "fluent", true
	case "material", "material3", "material-3":
		return "material", true
	case "apple", "apple-hig", "hig":
		return "apple", true
	case "linear":
		return "linear", true
	case "brutalist":
		return "brutalist", true
	case "avalonia", "avaloniaui", "avalonia-ui":
		return "avalonia", true
	default:
		return "", false
	}
}

func normalizeColorTokenKey(key string) string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	for i, r := range trimmed {
		if r >= 'A' && r <= 'Z' {
			if i > 0 && trimmed[i-1] != '-' {
				b.WriteByte('-')
			}
			b.WriteRune(r + ('a' - 'A'))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// UpsertScreen creates or updates a canonical Studio screen element.
func UpsertScreen(doc map[string]any, in UpsertScreenInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	name := strings.TrimSpace(in.Name)
	route := strings.TrimSpace(in.Route)
	if name == "" || route == "" || !strings.HasPrefix(route, "/") {
		return nil, domain.ErrInvalidProject
	}
	access := strings.TrimSpace(in.Access)
	if access == "" {
		access = "anyone"
	}
	if access != "anyone" && access != "signedIn" {
		return nil, domain.ErrInvalidProject
	}
	colorMode := strings.TrimSpace(in.ColorMode)
	if colorMode != "" && colorMode != "light" && colorMode != "dark" {
		return nil, domain.ErrInvalidProject
	}

	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	widgetSlice, err := resolveUpsertWidgets(doc, id, in.Widgets)
	if err != nil {
		return nil, err
	}

	screen := map[string]any{
		"id":       id,
		"kind":     "screen",
		"name":     name,
		"route":    route,
		"access":   access,
		"inputs":   nonNilMaps(in.Inputs),
		"outputs":  []any{},
		"locals":   nonNilMaps(in.Locals),
		"handlers": nonNilStringMap(in.Handlers),
		"widgets":  widgetSlice,
	}
	if in.FolderID != "" {
		screen["folderId"] = in.FolderID
	}
	if colorMode != "" {
		screen["colorMode"] = colorMode
	}
	if len(in.Style) > 0 {
		screen["style"] = in.Style
	}

	upsertElement(doc, screen)
	return screen, nil
}

// UpsertBlock creates or updates a reusable Studio block element.
func UpsertBlock(doc map[string]any, in UpsertBlockInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, domain.ErrInvalidProject
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	widgetSlice, err := resolveUpsertWidgets(doc, id, in.Widgets)
	if err != nil {
		return nil, err
	}

	block := map[string]any{
		"id":       id,
		"kind":     "block",
		"name":     name,
		"inputs":   nonNilMaps(in.Inputs),
		"outputs":  []any{},
		"locals":   nonNilMaps(in.Locals),
		"events":   normalizeBlockEvents(in.Events),
		"handlers": nonNilStringMap(in.Handlers),
		"widgets":  widgetSlice,
	}
	if in.FolderID != "" {
		block["folderId"] = in.FolderID
	}
	if len(in.Style) > 0 {
		block["style"] = in.Style
	}

	upsertElement(doc, block)
	return block, nil
}

func resolveUpsertWidgets(doc map[string]any, id string, inWidgets []WidgetInput) ([]any, error) {
	if rawEls, _ := doc["elements"].([]any); inWidgets == nil {
		for _, raw := range rawEls {
			if el, ok := raw.(map[string]any); ok && el["id"] == id {
				if prev, ok := el["widgets"].([]any); ok {
					return prev, nil
				}
			}
		}
	}
	widgets, err := normalizeWidgetSlice(inWidgets, buildShadcnComponentIndex(doc))
	if err != nil {
		return nil, err
	}
	return toAnySlice(widgets), nil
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

type shadcnCompRef struct {
	ID     string
	Widget string
}

func buildShadcnComponentIndex(doc map[string]any) map[string]shadcnCompRef {
	idx := map[string]shadcnCompRef{}
	for _, el := range sliceOfMaps(doc["elements"]) {
		if strField(el, "kind") != "uiComponent" {
			continue
		}
		slug := strings.ToLower(strings.TrimSpace(strField(el, "shadcn")))
		id := strings.TrimSpace(strField(el, "id"))
		widget := strings.TrimSpace(strField(el, "widget"))
		if slug == "" || id == "" || !slices.Contains(KnownWidgetTypes, widget) {
			continue
		}
		idx[slug] = shadcnCompRef{ID: id, Widget: widget}
	}
	return idx
}

func normalizeShadcnSlug(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	for i, r := range trimmed {
		if r >= 'A' && r <= 'Z' {
			if i > 0 && trimmed[i-1] != '-' && trimmed[i-1] != '_' {
				b.WriteByte('-')
			}
			b.WriteRune(r + ('a' - 'A'))
		} else if r == '_' {
			b.WriteByte('-')
		} else {
			b.WriteRune(r)
		}
	}
	return strings.ToLower(b.String())
}

func normalizeWidgetSlice(items []WidgetInput, idx map[string]shadcnCompRef) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(items))
	for _, w := range items {
		m, err := normalizeWidget(w, idx)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func normalizeWidget(w WidgetInput, idx map[string]shadcnCompRef) (map[string]any, error) {
	if !slices.Contains(KnownWidgetTypes, w.Type) {
		if ref, ok := idx[strings.ToLower(strings.TrimSpace(w.Type))]; ok {
			w.Type = ref.Widget
			if strings.TrimSpace(w.ComponentID) == "" {
				w.ComponentID = ref.ID
			}
		} else if ref, ok := idx[normalizeShadcnSlug(w.Type)]; ok {
			w.Type = ref.Widget
			if strings.TrimSpace(w.ComponentID) == "" {
				w.ComponentID = ref.ID
			}
		}
	}
	if !slices.Contains(KnownWidgetTypes, w.Type) {
		return nil, fmt.Errorf("%w: %q (valid primitives: %s; shadcn IDs like card, badge, tabs, dropdown-menu auto-resolve when present in project uiComponents)", ErrInvalidWidgetType, w.Type, strings.Join(KnownWidgetTypes, ", "))
	}
	if w.Classes != "" && hardcodedColorClassPattern.MatchString(w.Classes) {
		return nil, fmt.Errorf("%w: widget %q classes %q uses hardcoded color; use semantic token classes (bg-primary, text-primary-foreground, bg-background, bg-card, border-border, text-foreground, text-muted-foreground)", ErrHardcodedColor, w.Name, w.Classes)
	}
	if len(w.Style) > 0 && hasHardcodedStyleColor(w.Style) {
		return nil, fmt.Errorf("%w: widget %q style contains hardcoded color; use designTokens and semantic token classes instead", ErrHardcodedColor, w.Name)
	}
	name := strings.TrimSpace(w.Name)
	if name == "" {
		name = w.Type
	}
	if len(w.Children) > 0 && !slices.Contains(ContainerWidgetTypes, w.Type) {
		return nil, fmt.Errorf("%w: %q cannot have children", ErrNonContainerParent, w.Type)
	}
	children, err := normalizeWidgetSlice(w.Children, idx)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(w.ID)
	if id == "" {
		id = uuid.NewString()
	}
	props := make(map[string]string, len(w.Props))
	for k, v := range w.Props {
		props[k] = v
	}
	m := map[string]any{
		"id":       id,
		"type":     w.Type,
		"name":     name,
		"props":    props,
		"children": toAnySlice(children),
	}
	if w.Classes != "" {
		m["classes"] = w.Classes
	}
	if w.ComponentID != "" {
		m["componentId"] = w.ComponentID
	}
	if len(w.Style) > 0 {
		m["style"] = w.Style
	}
	return m, nil
}

func upsertElement(doc map[string]any, element map[string]any) {
	elements := sliceOfMaps(doc["elements"])
	id := strField(element, "id")
	for i, el := range elements {
		if strField(el, "id") == id {
			elements[i] = element
			doc["elements"] = toAnySlice(elements)
			return
		}
	}
	elements = append(elements, element)
	doc["elements"] = toAnySlice(elements)
}

func insertWidget(list []map[string]any, parentID string, index int, node map[string]any) ([]map[string]any, error) {
	if parentID == "" {
		return insertAt(list, index, node), nil
	}
	for _, w := range list {
		if strField(w, "id") == parentID {
			if !slices.Contains(ContainerWidgetTypes, strField(w, "type")) {
				return nil, ErrNonContainerParent
			}
			children := sliceOfMaps(w["children"])
			w["children"] = toAnySlice(insertAt(children, index, node))
			return list, nil
		}
		children := sliceOfMaps(w["children"])
		if len(children) > 0 {
			updated, err := insertWidget(children, parentID, index, node)
			if err == nil {
				w["children"] = toAnySlice(updated)
				return list, nil
			}
			if !errors.Is(err, ErrWidgetNotFound) {
				return nil, err
			}
		}
	}
	return nil, ErrWidgetNotFound
}

func insertAt(list []map[string]any, index int, node map[string]any) []map[string]any {
	if index < 0 || index >= len(list) {
		return append(list, node)
	}
	out := make([]map[string]any, 0, len(list)+1)
	out = append(out, list[:index]...)
	out = append(out, node)
	out = append(out, list[index:]...)
	return out
}

func findAndUpdateWidget(list []map[string]any, widgetID string, patch WidgetPatchIn) (map[string]any, bool) {
	for _, w := range list {
		if strField(w, "id") == widgetID {
			if patch.Name != nil && strings.TrimSpace(*patch.Name) != "" {
				w["name"] = strings.TrimSpace(*patch.Name)
			}
			if patch.Classes != nil {
				w["classes"] = *patch.Classes
			}
			if patch.ComponentID != nil {
				if *patch.ComponentID == "" {
					delete(w, "componentId")
				} else {
					w["componentId"] = *patch.ComponentID
				}
			}
			if len(patch.Props) > 0 {
				props, _ := w["props"].(map[string]string)
				if props == nil {
					props = map[string]string{}
					if raw, ok := w["props"].(map[string]any); ok {
						for k, v := range raw {
							if s, ok := v.(string); ok {
								props[k] = s
							}
						}
					}
				}
				for k, v := range patch.Props {
					props[k] = v
				}
				w["props"] = props
			}
			return w, true
		}
		children := sliceOfMaps(w["children"])
		if len(children) > 0 {
			if target, ok := findAndUpdateWidget(children, widgetID, patch); ok {
				w["children"] = toAnySlice(children)
				return target, true
			}
		}
	}
	return nil, false
}

func removeWidget(list []map[string]any, widgetID string) ([]map[string]any, map[string]any) {
	kept := make([]map[string]any, 0, len(list))
	var removed map[string]any
	for _, w := range list {
		if strField(w, "id") == widgetID {
			removed = w
			continue
		}
		children := sliceOfMaps(w["children"])
		if len(children) > 0 && removed == nil {
			nextChildren, rem := removeWidget(children, widgetID)
			if rem != nil {
				removed = rem
				w["children"] = toAnySlice(nextChildren)
			}
		}
		kept = append(kept, w)
	}
	return kept, removed
}

func nonNilMaps(items []map[string]any) []any {
	if items == nil {
		return []any{}
	}
	return toAnySlice(items)
}

func normalizeBlockEvents(items []map[string]any) []any {
	out := make([]any, 0, len(items))
	for _, ev := range items {
		cloned := make(map[string]any, len(ev)+1)
		for k, v := range ev {
			cloned[k] = v
		}
		if cloned["params"] == nil {
			if inp, ok := cloned["inputs"].([]any); ok {
				cloned["params"] = inp
			} else if inpMaps, ok := cloned["inputs"].([]map[string]any); ok {
				cloned["params"] = toAnySlice(inpMaps)
			} else {
				cloned["params"] = []any{}
			}
		}
		out = append(out, cloned)
	}
	return out
}

func nonNilStringMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
