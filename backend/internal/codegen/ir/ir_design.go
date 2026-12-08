package ir

// MergeDesignSystem appends UI Components and Design Tokens from a linked Design System project.
func (p *IRProject) MergeDesignSystem(ds IRProject) {
	if p.DesignTokens == nil && ds.DesignTokens != nil {
		p.DesignTokens = ds.DesignTokens
	}
	if len(ds.UiComponents) > 0 {
		p.UiComponents = append(p.UiComponents, ds.UiComponents...)
	}
}

// ResolveComponentWidgets resolves `componentId` references on all screen and block widgets
// so each widget carries its resolved Classes, merged Props, and Shadcn slug in the generated model.
func (p *IRProject) ResolveComponentWidgets() {
	if len(p.UiComponents) == 0 {
		return
	}
	byID := make(map[string]IRUiComponent, len(p.UiComponents))
	for _, comp := range p.UiComponents {
		if comp.ID != "" {
			byID[comp.ID] = comp
		}
	}
	for i := range p.Screens {
		p.Screens[i].Widgets = resolveWidgetSlice(p.Screens[i].Widgets, byID)
	}
	for i := range p.Blocks {
		p.Blocks[i].Widgets = resolveWidgetSlice(p.Blocks[i].Widgets, byID)
	}
}

func resolveWidgetSlice(widgets []IRWidget, byID map[string]IRUiComponent) []IRWidget {
	if len(widgets) == 0 {
		return widgets
	}
	out := make([]IRWidget, len(widgets))
	for i, w := range widgets {
		if w.ComponentID != "" {
			if comp, ok := byID[w.ComponentID]; ok {
				if w.Classes == "" {
					w.Classes = comp.Classes
				}
				if w.Shadcn == "" {
					w.Shadcn = comp.Shadcn
				}
				if len(comp.Props) > 0 {
					merged := make(map[string]string, len(comp.Props)+len(w.Props))
					for k, v := range comp.Props {
						merged[k] = v
					}
					for k, v := range w.Props {
						merged[k] = v
					}
					w.Props = merged
				}
			}
		}
		if len(w.Children) > 0 {
			w.Children = resolveWidgetSlice(w.Children, byID)
		}
		out[i] = w
	}
	return out
}
