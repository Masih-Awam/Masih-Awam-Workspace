package studio

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
)

func findElementByIDAndKind(doc map[string]any, id, kind string) map[string]any {
	if doc == nil || id == "" {
		return nil
	}
	for _, el := range sliceOfMaps(doc["elements"]) {
		if strField(el, "id") == id && strField(el, "kind") == kind {
			return el
		}
	}
	return nil
}

func cloneMap(src map[string]any) map[string]any {
	if src == nil {
		return map[string]any{}
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = deepCloneValue(v)
	}
	return dst
}

func cloneStringMap(src map[string]string) map[string]string {
	if src == nil {
		return map[string]string{}
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func cloneAnySlice(src []any) []any {
	if src == nil {
		return []any{}
	}
	dst := make([]any, len(src))
	for i, v := range src {
		dst[i] = deepCloneValue(v)
	}
	return dst
}

func deepCloneValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		return cloneMap(val)
	case map[string]string:
		return cloneStringMap(val)
	case []any:
		return cloneAnySlice(val)
	case []map[string]any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = cloneMap(item)
		}
		return out
	default:
		return v
	}
}

func extractStringMap(raw any) map[string]string {
	out := map[string]string{}
	switch m := raw.(type) {
	case map[string]string:
		for k, v := range m {
			out[k] = v
		}
	case map[string]any:
		for k, v := range m {
			if s, ok := v.(string); ok {
				out[k] = s
			}
		}
	}
	return out
}

// applyHandlerPatch updates a screen/block handlers map:
// - nil patch preserves existing handlers unchanged.
// - non-nil empty map clears all handlers.
// - non-empty map merges keys; an empty string value deletes only that key.
func applyHandlerPatch(el map[string]any, patch *map[string]string) {
	if patch == nil {
		return
	}
	if len(*patch) == 0 {
		el["handlers"] = map[string]string{}
		return
	}
	merged := extractStringMap(el["handlers"])
	for k, v := range *patch {
		if strings.TrimSpace(v) == "" {
			delete(merged, k)
		} else {
			merged[k] = v
		}
	}
	el["handlers"] = merged
}

// applyStyleReplace handles screen/block root style updates:
// - nil preserves existing style unchanged.
// - non-nil empty map deletes style.
// - non-empty map replaces style with a deep clone.
func applyStyleReplace(el map[string]any, style *map[string]any) {
	if style == nil {
		return
	}
	if len(*style) == 0 {
		delete(el, "style")
		return
	}
	el["style"] = cloneMap(*style)
}

// applyStylePatch merges a structured style patch onto a widget node:
// - nil preserves existing style unchanged.
// - non-nil empty map deletes style.
// - non-empty map merges keys onto existing style (nil value deletes that key).
func applyStylePatch(w map[string]any, patch *map[string]any) {
	if patch == nil {
		return
	}
	if len(*patch) == 0 {
		delete(w, "style")
		return
	}
	var merged map[string]any
	if existing, ok := w["style"].(map[string]any); ok {
		merged = cloneMap(existing)
	} else {
		merged = map[string]any{}
	}
	merged = mergeStylePatch(merged, *patch)
	if len(merged) == 0 {
		delete(w, "style")
		return
	}
	w["style"] = merged
}

func mergeStylePatch(existing, patch map[string]any) map[string]any {
	merged := cloneMap(existing)
	for k, v := range patch {
		if v == nil {
			delete(merged, k)
		} else if nestedPatch, ok := v.(map[string]any); ok {
			var nested map[string]any
			if current, ok := merged[k].(map[string]any); ok {
				nested = current
			}
			patched := mergeStylePatch(nested, nestedPatch)
			if len(patched) == 0 {
				delete(merged, k)
			} else {
				merged[k] = patched
			}
		} else {
			merged[k] = deepCloneValue(v)
		}
	}
	return merged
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
		cloned := cloneMap(ev)
		if cloned["params"] == nil {
			if inp, ok := cloned["inputs"].([]any); ok {
				cloned["params"] = cloneAnySlice(inp)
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
		parentLabel := strings.TrimSpace(w.ID)
		if parentLabel == "" {
			parentLabel = name
		}
		return nil, fmt.Errorf("%w: parent %q (primitive type %q) cannot have children; valid container types: %s", ErrNonContainerParent, parentLabel, w.Type, strings.Join(ContainerWidgetTypes, ", "))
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
		m["style"] = cloneMap(w.Style)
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
			parentType := strField(w, "type")
			if !slices.Contains(ContainerWidgetTypes, parentType) {
				return nil, fmt.Errorf("%w: parent %q (primitive type %q) cannot have children; valid container types: %s", ErrNonContainerParent, parentID, parentType, strings.Join(ContainerWidgetTypes, ", "))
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
			applyStylePatch(w, patch.Style)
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
