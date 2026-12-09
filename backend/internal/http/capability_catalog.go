package httpapi

import (
	"encoding/json"
	"sort"
	"strings"
)

// CatalogComponent describes an available UI component in the Studio toolbox.
type CatalogComponent struct {
	ID               string   `json:"id"`
	Slug             string   `json:"slug"`
	Name             string   `json:"name"`
	Widget           string   `json:"widget"`
	Props            []string `json:"props"`
	SupportsChildren bool     `json:"supportsChildren"`
}

// CatalogServiceOperation describes a redacted linked backend service operation.
type CatalogServiceOperation struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Method string `json:"method,omitempty"`
	Route  string `json:"route,omitempty"`
}

// CatalogService describes a connected backend service without exposing credentials.
type CatalogService struct {
	ID         string                    `json:"id"`
	Name       string                    `json:"name"`
	Protocol   string                    `json:"protocol"`
	Operations []CatalogServiceOperation `json:"operations,omitempty"`
}

// FrontendCapabilityCatalog is the versioned v2 authoritative capability metadata for a Workspace project.
type FrontendCapabilityCatalog struct {
	SchemaVersion      string             `json:"schemaVersion"`
	ProjectID          string             `json:"projectId,omitempty"`
	Components         []CatalogComponent `json:"components"`
	ActionSteps        []string           `json:"actionSteps"`
	LifecycleEvents    []string           `json:"lifecycleEvents"`
	VariableKinds      []string           `json:"variableKinds"`
	MotionCapabilities []string           `json:"motionCapabilities"`
	Services           []CatalogService   `json:"services,omitempty"`
	SupportedStacks    []string           `json:"supportedStacks"`
	Limitations        []string           `json:"limitations"`
}

var defaultActionSteps = []string{
	"assign",
	"if",
	"switch",
	"forEach",
	"navigate",
	"feedback",
	"run",
	"trigger",
	"callService",
	"raiseException",
	"log",
}

var defaultLifecycleEvents = []string{
	"onInitialize",
	"onAfterFetch",
	"onReady",
	"onRender",
	"onParametersChanged",
	"onDestroy",
}

// BuildFrontendCapabilityCatalog derives a versioned, redacted v2 capability catalog from project JSON data.
func BuildFrontendCapabilityCatalog(rawData string, projectID ...string) *FrontendCapabilityCatalog {
	pid := ""
	if len(projectID) > 0 {
		pid = strings.TrimSpace(projectID[0])
	}
	cat := &FrontendCapabilityCatalog{
		SchemaVersion:      "2.0",
		ProjectID:          pid,
		Components:         []CatalogComponent{},
		ActionSteps:        append([]string(nil), defaultActionSteps...),
		LifecycleEvents:    append([]string(nil), defaultLifecycleEvents...),
		VariableKinds:      []string{"client", "session"},
		MotionCapabilities: []string{"css", "gsap", "scrollTrigger", "threejs", "prefersReducedMotion"},
		SupportedStacks:    []string{"react", "nextjs", "vue", "nuxt", "svelte", "sveltekit"},
		Limitations: []string{
			"Backend services must be explicitly linked; mock-only projects do not perform production auth.",
			"Motion scripts are scoped to explicit widget hosts and respect prefers-reduced-motion.",
		},
	}

	if strings.TrimSpace(rawData) == "" {
		return cat
	}
	var doc struct {
		Elements []struct {
			ID         string `json:"id"`
			Kind       string `json:"kind"`
			Name       string `json:"name"`
			Slug       string `json:"slug"`
			Widget     string `json:"widget"`
			Protocol   string `json:"protocol"`
			Operations []struct {
				ID         string `json:"id"`
				Name       string `json:"name"`
				HTTPMethod string `json:"httpMethod"`
				Route      string `json:"route"`
			} `json:"operations"`
			Props []struct {
				Name string `json:"name"`
			} `json:"props"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(rawData), &doc); err != nil {
		return cat
	}

	holderWidgets := map[string]bool{
		"container": true,
		"form":      true,
		"list":      true,
		"if":        true,
		"dialog":    true,
	}

	for _, el := range doc.Elements {
		switch el.Kind {
		case "uiComponent":
			slug := strings.TrimSpace(el.Slug)
			if slug == "" {
				slug = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(el.Name), " ", "-"))
			}
			propNames := make([]string, 0, len(el.Props))
			for _, p := range el.Props {
				if p.Name != "" {
					propNames = append(propNames, p.Name)
				}
			}
			sort.Strings(propNames)
			cat.Components = append(cat.Components, CatalogComponent{
				ID:               el.ID,
				Slug:             slug,
				Name:             el.Name,
				Widget:           el.Widget,
				Props:            propNames,
				SupportsChildren: holderWidgets[el.Widget],
			})
		case "externalService":
			ops := make([]CatalogServiceOperation, 0, len(el.Operations))
			for _, op := range el.Operations {
				ops = append(ops, CatalogServiceOperation{
					ID:     op.ID,
					Name:   op.Name,
					Method: op.HTTPMethod,
					Route:  op.Route,
				})
			}
			cat.Services = append(cat.Services, CatalogService{
				ID:         el.ID,
				Name:       el.Name,
				Protocol:   el.Protocol,
				Operations: ops,
			})
		}
	}

	sort.Slice(cat.Components, func(i, j int) bool {
		return cat.Components[i].Slug < cat.Components[j].Slug
	})
	return cat
}
