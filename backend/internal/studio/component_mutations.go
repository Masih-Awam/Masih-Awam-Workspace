package studio

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// UIComponentInput creates or partially updates a reusable uiComponent definition (LC-35).
type UIComponentInput struct {
	ID       string            `json:"id,omitempty"`
	Name     string            `json:"name,omitempty"`
	FolderID *string           `json:"folderId,omitempty"`
	Widget   string            `json:"widget,omitempty"`
	Shadcn   *string           `json:"shadcn,omitempty"`
	Props    map[string]string `json:"props,omitempty"`
	Classes  *string           `json:"classes,omitempty"`
}

// UpsertUIComponent creates or partially updates a reusable uiComponent definition (LC-35).
// Widget types are validated against the 16 canonical widget primitives and classes reject
// hardcoded color values consistent with widget mutations.
func UpsertUIComponent(doc map[string]any, in UIComponentInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	id := strings.TrimSpace(in.ID)
	existing := findElementByIDAndKind(doc, id, "uiComponent")
	name := strings.TrimSpace(in.Name)
	widget := strings.TrimSpace(in.Widget)

	if existing == nil && name == "" {
		return nil, fmt.Errorf("%w: uiComponent name is required", domain.ErrInvalidProject)
	}
	if existing == nil && widget == "" {
		return nil, fmt.Errorf("%w: uiComponent widget is required (valid primitives: %s)", ErrInvalidWidgetType, strings.Join(KnownWidgetTypes, ", "))
	}
	if widget != "" && !slices.Contains(KnownWidgetTypes, widget) {
		return nil, fmt.Errorf("%w: %q (valid primitives: %s)", ErrInvalidWidgetType, widget, strings.Join(KnownWidgetTypes, ", "))
	}
	if in.Classes != nil && *in.Classes != "" && hardcodedColorClassPattern.MatchString(*in.Classes) {
		label := name
		if label == "" && existing != nil {
			label = strField(existing, "name")
		}
		return nil, fmt.Errorf("%w: uiComponent %q classes %q uses hardcoded color; use semantic token classes (bg-primary, text-primary-foreground, bg-background, bg-card, border-border, text-foreground, text-muted-foreground)", ErrHardcodedColor, label, *in.Classes)
	}
	if id == "" {
		id = uuid.NewString()
	}

	var el map[string]any
	if existing != nil {
		el = cloneMap(existing)
	} else {
		el = map[string]any{
			"id":      id,
			"kind":    "uiComponent",
			"props":   map[string]string{},
			"classes": "",
		}
	}
	if name != "" {
		el["name"] = name
	}
	if widget != "" {
		el["widget"] = widget
	}
	if in.FolderID != nil {
		f := strings.TrimSpace(*in.FolderID)
		if f == "" {
			delete(el, "folderId")
		} else {
			el["folderId"] = f
		}
	}
	if in.Shadcn != nil {
		s := strings.TrimSpace(*in.Shadcn)
		if s == "" {
			delete(el, "shadcn")
		} else {
			el["shadcn"] = s
		}
	}
	if in.Props != nil {
		el["props"] = cloneStringMap(in.Props)
	}
	if in.Classes != nil {
		el["classes"] = *in.Classes
	}

	upsertElement(doc, el)
	return el, nil
}
