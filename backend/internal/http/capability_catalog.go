package httpapi

import (
	"encoding/json"
	"sort"
	"strings"
)

// CatalogField describes a typed parameter or event field in the authoritative v2 catalog.
type CatalogField struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// CatalogAction describes an existing client action signature in the project.
type CatalogAction struct {
	Name    string         `json:"name"`
	Scope   string         `json:"scope"`
	OwnerID string         `json:"ownerId,omitempty"`
	Inputs  []CatalogField `json:"inputs,omitempty"`
	Outputs []CatalogField `json:"outputs,omitempty"`
}

// CatalogBlockEvent describes a block event and its typed payload parameters.
type CatalogBlockEvent struct {
	Name      string         `json:"name"`
	Mandatory bool           `json:"mandatory,omitempty"`
	Params    []CatalogField `json:"params,omitempty"`
}

// CatalogBlock describes a reusable block interface in the project.
type CatalogBlock struct {
	Name   string              `json:"name"`
	Inputs []CatalogField      `json:"inputs,omitempty"`
	Events []CatalogBlockEvent `json:"events,omitempty"`
}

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
	SchemaVersion string             `json:"schemaVersion"`
	ProjectID     string             `json:"projectId,omitempty"`
	Components    []CatalogComponent `json:"components"`
	Actions       []CatalogAction    `json:"actions,omitempty"`
	Blocks        []CatalogBlock     `json:"blocks,omitempty"`
	// ExistingVariables are the client/session variables of the SAVED project (an empty list means none, not unknown).
	ExistingVariables []string `json:"existingVariables"`
	// Retained* are the names declared by the candidate Workspace retains but has NOT saved: a scoped fix may rely on
	// them, they are never part of the saved project.
	RetainedVariables []string `json:"retainedVariables,omitempty"`
	RetainedActions   []string `json:"retainedActions,omitempty"`
	RetainedBlocks    []string `json:"retainedBlocks,omitempty"`
	// RetainedElements are the current definitions (compact JSON, bounded) of the retained elements the diagnostics name.
	RetainedElements   []string         `json:"retainedElements,omitempty"`
	ActionSteps        []string         `json:"actionSteps"`
	LifecycleEvents    []string         `json:"lifecycleEvents"`
	VariableKinds      []string         `json:"variableKinds"`
	MotionCapabilities []string         `json:"motionCapabilities"`
	Services           []CatalogService `json:"services,omitempty"`
	SupportedStacks    []string         `json:"supportedStacks"`
	Limitations        []string         `json:"limitations"`
	// RouteGrammar is the address syntax every layer (editor, compiler, simulator, preview, generated app) implements, so a
	// contract that needs more can be refused before it is approved or generated.
	RouteGrammar CatalogRouteGrammar `json:"routeGrammar"`
}

// CatalogRouteGrammar describes the screen address grammar. Keep in step with apps/src/domain/route-path.ts.
type CatalogRouteGrammar struct {
	Version         int      `json:"version"`
	Syntax          string   `json:"syntax"`
	DynamicSegments bool     `json:"dynamicSegments"`
	ParamTypes      []string `json:"paramTypes"`
}

// RouteParamTypes are the data types a path parameter can carry.
var RouteParamTypes = []string{"text", "integer", "longInteger", "decimal", "currency", "boolean", "date", "time", "dateTime", "email", "phoneNumber", "identifier"}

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

type rawCatalogParam struct {
	Name           string `json:"name"`
	DataType       string `json:"dataType"`
	RefStructureID string `json:"refStructureId"`
}

type catalogElement struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"`
	Name     string            `json:"name"`
	Slug     string            `json:"slug"`
	Widget   string            `json:"widget"`
	OwnerID  string            `json:"ownerId"`
	Protocol string            `json:"protocol"`
	Inputs   []rawCatalogParam `json:"inputs"`
	Outputs  []rawCatalogParam `json:"outputs"`
	Events   []struct {
		Name      string            `json:"name"`
		Mandatory bool              `json:"mandatory"`
		Params    []rawCatalogParam `json:"params"`
	} `json:"events"`
	Operations []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		HTTPMethod string `json:"httpMethod"`
		Route      string `json:"route"`
	} `json:"operations"`
	Props catalogProps `json:"props"`
}

// catalogProps accepts a component's props as a list of {name} or as a name-keyed object.
type catalogProps json.RawMessage

func (p *catalogProps) UnmarshalJSON(b []byte) error {
	*p = append((*p)[:0], b...)
	return nil
}

func (p catalogProps) names() []string {
	out := []string{}
	var list []struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(p, &list) == nil {
		for _, it := range list {
			if it.Name != "" {
				out = append(out, it.Name)
			}
		}
		return out
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(p, &obj) == nil {
		for k := range obj {
			if k != "" {
				out = append(out, k)
			}
		}
	}
	return out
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
		ExistingVariables:  []string{},
		ActionSteps:        append([]string(nil), defaultActionSteps...),
		LifecycleEvents:    append([]string(nil), defaultLifecycleEvents...),
		VariableKinds:      []string{"client", "session"},
		MotionCapabilities: []string{"css", "gsap", "scrollTrigger", "threejs", "prefersReducedMotion"},
		SupportedStacks:    []string{"react"},
		RouteGrammar: CatalogRouteGrammar{
			Version:         1,
			Syntax:          "/static/:param — segments of letters, digits, - and _; a :name segment is a required path parameter and must be an input of the screen of that name",
			DynamicSegments: true,
			ParamTypes:      append([]string(nil), RouteParamTypes...),
		},
		Limitations: []string{
			"Only the React stack is currently active for frontend projects.",
			"Backend services must be explicitly linked; mock-only projects do not perform production auth.",
			"Motion scripts are scoped to explicit widget hosts and respect prefers-reduced-motion.",
		},
	}

	if strings.TrimSpace(rawData) == "" {
		return cat
	}
	// Decode element by element: one element with an unexpected shape must not empty the whole catalog
	// (an empty catalog makes the assistant believe the project has no variables or actions).
	var doc struct {
		Elements []json.RawMessage `json:"elements"`
	}
	if err := json.Unmarshal([]byte(rawData), &doc); err != nil {
		return cat
	}
	elements := make([]catalogElement, 0, len(doc.Elements))
	for _, rawEl := range doc.Elements {
		var el catalogElement
		if err := json.Unmarshal(rawEl, &el); err != nil {
			continue
		}
		elements = append(elements, el)
	}

	structNames := map[string]string{}
	for _, el := range elements {
		if el.Kind == "structure" && el.ID != "" {
			structNames[el.ID] = el.Name
		}
	}
	toFields := func(raw []rawCatalogParam) []CatalogField {
		if len(raw) == 0 {
			return nil
		}
		out := make([]CatalogField, 0, len(raw))
		for _, p := range raw {
			out = append(out, CatalogField{
				Name: p.Name,
				Type: formatParamType(p.DataType, p.RefStructureID, structNames),
			})
		}
		return out
	}

	holderWidgets := map[string]bool{
		"container": true,
		"form":      true,
		"list":      true,
		"if":        true,
		"dialog":    true,
	}

	for _, el := range elements {
		switch el.Kind {
		case "uiComponent":
			slug := strings.TrimSpace(el.Slug)
			if slug == "" {
				slug = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(el.Name), " ", "-"))
			}
			propNames := el.Props.names()
			sort.Strings(propNames)
			cat.Components = append(cat.Components, CatalogComponent{
				ID:               el.ID,
				Slug:             slug,
				Name:             el.Name,
				Widget:           el.Widget,
				Props:            propNames,
				SupportsChildren: holderWidgets[el.Widget],
			})
		case "clientVariable", "sessionVariable":
			if n := strings.TrimSpace(el.Name); n != "" {
				cat.ExistingVariables = append(cat.ExistingVariables, n)
			}
		case "clientAction":
			scope := "shared"
			if el.OwnerID != "" {
				scope = "scoped"
			}
			cat.Actions = append(cat.Actions, CatalogAction{
				Name:    el.Name,
				Scope:   scope,
				OwnerID: el.OwnerID,
				Inputs:  toFields(el.Inputs),
				Outputs: toFields(el.Outputs),
			})
		case "block":
			var evs []CatalogBlockEvent
			for _, ev := range el.Events {
				evs = append(evs, CatalogBlockEvent{
					Name:      ev.Name,
					Mandatory: ev.Mandatory,
					Params:    toFields(ev.Params),
				})
			}
			cat.Blocks = append(cat.Blocks, CatalogBlock{
				Name:   el.Name,
				Inputs: toFields(el.Inputs),
				Events: evs,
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
