package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// Assistant modes a chat can start in; a new mode is one entry here and one at Nexus.
const (
	modeChat    = "chat"
	modeUIUX    = "uiux"
	modePlanner = "planner"
)

// projectKindForMode is the kind of project each mode works on; "" means any kind.
var projectKindForMode = map[string]string{modeChat: "", modeUIUX: "uiux", modePlanner: ""}

const (
	maxSnapshotScreens = 50
	// maxSnapshotHTML caps the screens' HTML sent with one message (Nexus caps again what reaches the model).
	maxSnapshotHTML = 60_000
	// maxSnapshotSummary caps the outline of a project without HTML screens.
	maxSnapshotSummary = 96_000
	maxRefSummary      = 12_000
	// A UI/UX prototype's first screens go along as a reference so the design tokens can be read.
	maxRefDesignScreens = 8
	maxRefScreenHTML    = 60_000
)

// inlineImages are pictures written into a page as text; they say nothing about its design and can be hundreds of KB.
var inlineImages = regexp.MustCompile(`data:[a-zA-Z]+/[a-zA-Z0-9.+-]+;base64,[A-Za-z0-9+/=]{200,}`)

var errWrongProjectKind = errors.New("project is not of the mode's kind")

// screenSnapshot is one screen of the project, as the assistant reads it.
type screenSnapshot struct {
	Name  string `json:"name"`
	Route string `json:"route"`
	HTML  string `json:"html"`
	Shell string `json:"shell,omitempty"`
}

// projectSnapshot is what the assistant sees of the project, built here from the Workspace's own store.
type projectSnapshot struct {
	Name    string           `json:"name"`
	Kind    string           `json:"kind"`
	Stack   string           `json:"stack"`
	Shell   string           `json:"shell,omitempty"`
	Screens []screenSnapshot `json:"screens"`
	// Summary outlines a project that has no screens (its document, compacted and capped).
	Summary  string                     `json:"summary,omitempty"`
	Revision string                     `json:"revision,omitempty"`
	Catalog  *FrontendCapabilityCatalog `json:"catalog,omitempty"`
}

type referenceScreen struct {
	Name  string `json:"name"`
	Route string `json:"route"`
	// HTML is sent for the first screens of a UI/UX prototype only, so Nexus can read its fonts and color tokens.
	HTML  string `json:"html,omitempty"`
	Shell string `json:"shell,omitempty"`
}

// referenceSnapshot is a compact, read-only view of another project (screen names/routes + outline, no heavy HTML).
type referenceSnapshot struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Kind    string            `json:"kind"`
	Stack   string            `json:"stack"`
	Shell   string            `json:"shell,omitempty"`
	Screens []referenceScreen `json:"screens"`
	Summary string            `json:"summary,omitempty"`
}

func referenceSnapshotFor(p *domain.Project) (*referenceSnapshot, error) {
	var doc struct {
		UIUXShell string `json:"uiuxShell"`
		Elements  []struct {
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Route string `json:"route"`
			HTML  string `json:"html"`
			Shell string `json:"shell"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(p.Data), &doc); err != nil {
		return nil, err
	}
	out := &referenceSnapshot{
		ID:      p.ID,
		Name:    p.Name,
		Kind:    p.Kind,
		Stack:   p.StackID,
		Shell:   truncateUTF8(redactSensitiveText(doc.UIUXShell), maxRefScreenHTML),
		Screens: []referenceScreen{},
	}
	for _, el := range doc.Elements {
		if el.Kind != "screen" || len(out.Screens) >= maxSnapshotScreens {
			continue
		}
		screen := referenceScreen{
			Name:  truncateUTF8(el.Name, 200),
			Route: truncateUTF8(el.Route, 300),
			Shell: truncateUTF8(el.Shell, 20),
		}
		if p.Kind == "uiux" && len(out.Screens) < maxRefDesignScreens {
			screen.HTML = truncateUTF8(redactSensitiveText(el.HTML), maxRefScreenHTML)
		}
		out.Screens = append(out.Screens, screen)
	}
	if p.Kind == "frontend" {
		if sum := FrontendSummaryFor(p.Data, p.ID); sum != "" {
			out.Summary = truncateUTF8(sum, maxRefSummary)
		}
	} else if len(out.Screens) == 0 {
		if sum := sanitizedProjectSummary(p.Data, p.Kind); sum != "" {
			out.Summary = truncateUTF8(sum, maxRefSummary)
		}
	}
	return out, nil
}

// truncateUTF8 cuts s to at most n bytes without splitting a character.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// snapshotFor builds the capped screens of a project for a mode (or plain chat when mode is empty), or errWrongProjectKind.
func snapshotFor(p *domain.Project, mode string) (*projectSnapshot, error) {
	if mode != "" {
		if kind, ok := projectKindForMode[mode]; !ok || (kind != "" && p.Kind != kind) {
			return nil, errWrongProjectKind
		}
	}
	var doc struct {
		UIUXShell string `json:"uiuxShell"`
		Elements  []struct {
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Route string `json:"route"`
			HTML  string `json:"html"`
			Shell string `json:"shell"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(p.Data), &doc); err != nil {
		return nil, err
	}
	out := &projectSnapshot{
		Name:    p.Name,
		Kind:    p.Kind,
		Stack:   p.StackID,
		Shell:   truncateUTF8(redactSensitiveText(doc.UIUXShell), maxSnapshotHTML),
		Screens: []screenSnapshot{},
	}
	var htmls []string
	hasAnyHTML := false
	for _, el := range doc.Elements {
		if el.Kind != "screen" || len(out.Screens) >= maxSnapshotScreens {
			continue
		}
		if strings.TrimSpace(el.HTML) != "" {
			hasAnyHTML = true
		}
		out.Screens = append(out.Screens, screenSnapshot{
			Name:  truncateUTF8(el.Name, 200),
			Route: truncateUTF8(el.Route, 300),
			Shell: truncateUTF8(el.Shell, 20),
		})
		htmls = append(htmls, redactSensitiveText(el.HTML))
	}
	for i, n := range fairShares(htmls, maxSnapshotHTML) {
		out.Screens[i].HTML = truncateUTF8(htmls[i], n)
	}
	if p.Kind == "frontend" {
		sum := sha256.Sum256([]byte(p.Data))
		out.Revision = "rev-" + hex.EncodeToString(sum[:8])
		out.Catalog = BuildFrontendCapabilityCatalog(p.Data, p.ID)
	}
	if len(out.Screens) == 0 || !hasAnyHTML {
		if p.Kind == "frontend" {
			if sum := FrontendSummaryFor(p.Data, p.ID); sum != "" {
				out.Summary = truncateUTF8(sum, maxSnapshotSummary)
				return out, nil
			}
		}
		if sum := sanitizedProjectSummary(p.Data, p.Kind); sum != "" {
			out.Summary = truncateUTF8(sum, maxSnapshotSummary)
		}
	}
	return out, nil
}

type compactWidget struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Name     string            `json:"name,omitempty"`
	Classes  string            `json:"classes,omitempty"`
	Props    map[string]string `json:"props,omitempty"`
	Children []compactWidget   `json:"children,omitempty"`
}

var compactPropKeys = map[string]bool{
	"label": true, "text": true, "value": true, "open": true, "title": true, "condition": true,
	"onClick": true, "onSubmit": true, "onClose": true, "blockId": true,
	"source": true, "screenId": true, "inputType": true,
	"domId": true, "src": true, "asset": true, "alt": true, "shellRole": true, "loading": true, "href": true, "visible": true, "icon": true,
}

type rawWidget struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Name     string            `json:"name"`
	Classes  string            `json:"classes"`
	Props    map[string]string `json:"props"`
	Children []rawWidget       `json:"children"`
}

var screenKeyWidgetTypes = map[string]bool{
	"dialog": true, "blockInstance": true, "button": true, "link": true, "list": true, "form": true, "input": true, "if": true,
	"image": true, "text": true, "expression": true, "container": true, "icon": true,
}

func collectKeyScreenWidgets(ws []rawWidget, depth, maxWidgets int, out *[]compactWidget) {
	for _, w := range ws {
		if len(*out) >= maxWidgets {
			return
		}
		include := depth == 0 || screenKeyWidgetTypes[w.Type]
		if w.Type == "container" && depth > 0 {
			include = w.Props["domId"] != "" || w.Props["shellRole"] != "" || w.Classes != "" || w.Name != ""
		}
		if include {
			cw := compactWidget{
				ID:      w.ID,
				Type:    w.Type,
				Name:    truncateUTF8(w.Name, 40),
				Classes: truncateUTF8(w.Classes, 100),
			}
			for k, v := range w.Props {
				if v != "" && (compactPropKeys[k] || strings.HasPrefix(k, "in:") || strings.HasPrefix(k, "on:")) {
					if cw.Props == nil {
						cw.Props = map[string]string{}
					}
					cleanVal := sanitizeWidgetProp(k, v)
					cw.Props[k] = truncateUTF8(cleanVal, 180)
				}
			}
			*out = append(*out, cw)
		}
		if len(w.Children) > 0 && len(*out) < maxWidgets {
			collectKeyScreenWidgets(w.Children, depth+1, maxWidgets, out)
		}
	}
}

type rawFlowAssignment struct {
	VariableID string `json:"variableId"`
	Field      string `json:"field"`
	Value      string `json:"value"`
}

type rawFlowNode struct {
	ID          string              `json:"id"`
	Type        string              `json:"type"`
	Name        string              `json:"name"`
	Props       map[string]string   `json:"props"`
	Assignments []rawFlowAssignment `json:"assignments"`
}

type frontendSummaryDoc struct {
	DesignTokens      map[string]any   `json:"designTokens,omitempty"`
	Structures        []map[string]any `json:"structures,omitempty"`
	Variables         []map[string]any `json:"variables,omitempty"`
	Assets            []map[string]any `json:"assets,omitempty"`
	Actions           []map[string]any `json:"actions,omitempty"`
	TestSuites        []map[string]any `json:"testSuites,omitempty"`
	Blocks            []map[string]any `json:"blocks,omitempty"`
	CSS               string           `json:"css,omitempty"`
	Script            string           `json:"script,omitempty"`
	Screens           []map[string]any `json:"screens,omitempty"`
	ToolboxComponents []string         `json:"toolboxComponents,omitempty"`
	LayoutPatterns    []string         `json:"layoutPatterns,omitempty"`
}

func summarizeActionSteps(nodes []rawFlowNode, varNames map[string]string, secretVarIDs map[string]bool) []map[string]any {
	var steps []map[string]any
	for _, n := range nodes {
		if n.Type == "start" || n.Type == "end" {
			continue
		}
		step := map[string]any{"type": n.Type}
		if n.Name != "" {
			step["name"] = truncateUTF8(n.Name, 50)
		}
		if len(n.Assignments) > 0 {
			assigns := make([]string, 0, len(n.Assignments))
			for _, a := range n.Assignments {
				target := varNames[a.VariableID]
				if target == "" {
					target = a.VariableID
				}
				if a.Field != "" {
					target += "." + a.Field
				}
				val := sanitizeAssignmentValue(target, a.Value, secretVarIDs[a.VariableID])
				assigns = append(assigns, truncateUTF8(target+" = "+val, 160))
			}
			step["assign"] = assigns
		}
		for _, k := range []string{"screenId", "condition", "message", "messageType", "kind", "actionId", "eventId", "serviceId", "operationId", "source", "cases", "severity"} {
			if v := strings.TrimSpace(n.Props[k]); v != "" {
				step[k] = truncateUTF8(redactSensitiveText(v), 100)
			}
		}
		for k, rawVal := range n.Props {
			if strings.HasPrefix(k, "in:") || strings.HasPrefix(k, "out:") || strings.HasPrefix(k, "arg:") {
				if v := strings.TrimSpace(rawVal); v != "" {
					step[k] = truncateUTF8(redactSensitiveText(v), 100)
				}
			}
		}
		steps = append(steps, step)
		if len(steps) >= 20 {
			break
		}
	}
	return steps
}

func formatParamType(dataType, refStructureID string, structNames map[string]string) string {
	if refStructureID != "" {
		if name := structNames[refStructureID]; name != "" {
			if dataType == "list" {
				return "list:" + name
			}
			return name
		}
	}
	return dataType
}

func FrontendSummaryFor(rawData string, projectID ...string) string {
	pid := ""
	if len(projectID) > 0 {
		pid = strings.TrimSpace(projectID[0])
	}
	var doc struct {
		PrototypeCSS string `json:"prototypeCss"`
		MotionScript string `json:"motionScript"`
		Elements     []struct {
			ID             string            `json:"id"`
			Kind           string            `json:"kind"`
			Name           string            `json:"name"`
			AssetKind      string            `json:"assetKind"`
			StorageKey     string            `json:"storageKey"`
			FileName       string            `json:"fileName"`
			URL            string            `json:"url"`
			Visibility     string            `json:"visibility"`
			Value          string            `json:"value"`
			Shadcn         string            `json:"shadcn"`
			Widget         string            `json:"widget"`
			Props          map[string]string `json:"props"`
			Colors         map[string]string `json:"colors"`
			Fonts          map[string]string `json:"fonts"`
			Radius         string            `json:"radius"`
			Route          string            `json:"route"`
			OwnerID        string            `json:"ownerId"`
			Handlers       map[string]string `json:"handlers"`
			DataType       string            `json:"dataType"`
			RefStructureID string            `json:"refStructureId"`
			Attributes     []struct {
				Name           string `json:"name"`
				DataType       string `json:"dataType"`
				RefStructureID string `json:"refStructureId"`
			} `json:"attributes"`
			Inputs []struct {
				ID             string `json:"id"`
				Name           string `json:"name"`
				DataType       string `json:"dataType"`
				RefStructureID string `json:"refStructureId"`
			} `json:"inputs"`
			Outputs []struct {
				ID             string `json:"id"`
				Name           string `json:"name"`
				DataType       string `json:"dataType"`
				RefStructureID string `json:"refStructureId"`
			} `json:"outputs"`
			Locals []struct {
				ID             string `json:"id"`
				Name           string `json:"name"`
				DataType       string `json:"dataType"`
				RefStructureID string `json:"refStructureId"`
			} `json:"locals"`
			Events []struct {
				Name      string `json:"name"`
				Mandatory bool   `json:"mandatory"`
				Params    []struct {
					Name           string `json:"name"`
					DataType       string `json:"dataType"`
					RefStructureID string `json:"refStructureId"`
				} `json:"params"`
			} `json:"events"`
			Nodes    []rawFlowNode `json:"nodes"`
			Widgets  []rawWidget   `json:"widgets"`
			Layer    string        `json:"layer"`
			TargetID string        `json:"targetId"`
			Cases    []struct {
				Name string `json:"name"`
			} `json:"cases"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(rawData), &doc); err != nil {
		return ""
	}
	structNames := map[string]string{}
	varNames := map[string]string{}
	targetNames := map[string]string{}
	secretVarIDs := map[string]bool{}
	for _, el := range doc.Elements {
		if el.ID != "" && el.Name != "" {
			targetNames[el.ID] = el.Name
		}
		if el.Kind == "structure" && el.ID != "" {
			structNames[el.ID] = el.Name
		}
		if (el.Kind == "clientVariable" || el.Kind == "sessionVariable" || el.Kind == "siteProperty") && el.ID != "" {
			varNames[el.ID] = el.Name
			if ir.NormalizeEnvVisibility(el.Visibility, el.Name, "frontend") != ir.EnvVisibilityPublic {
				secretVarIDs[el.ID] = true
			}
		}
		for _, p := range el.Inputs {
			if p.ID != "" {
				varNames[p.ID] = p.Name
			}
		}
		for _, p := range el.Outputs {
			if p.ID != "" {
				varNames[p.ID] = p.Name
			}
		}
		for _, p := range el.Locals {
			if p.ID != "" {
				varNames[p.ID] = p.Name
			}
		}
	}
	type namedSummary = map[string]any
	var structures, variables, actions, testSuites, blocks, assets []namedSummary
	var rawScreens []struct {
		ID       string
		Name     string
		Route    string
		Handlers map[string]string
		Widgets  []rawWidget
		Inputs   []namedSummary
		Locals   []namedSummary
	}
	var toolboxComponents []string
	var designTokensSummary map[string]any
	seenToolbox := map[string]bool{}
	for _, el := range doc.Elements {
		switch el.Kind {
		case "asset":
			m := namedSummary{"id": el.ID, "name": el.Name, "kind": el.AssetKind}
			if fn := strings.TrimSpace(el.FileName); fn != "" {
				m["fileName"] = fn
			}
			if el.StorageKey != "" && pid != "" {
				m["url"] = "/api/v1/projects/" + url.PathEscape(pid) + "/assets/" + url.PathEscape(el.StorageKey)
			} else if u := strings.TrimSpace(el.URL); u != "" {
				m["url"] = sanitizeStructuredURL(u)
			}
			assets = append(assets, m)
		case "designTokens":
			designTokensSummary = map[string]any{
				"colors": sanitizeColorMap(el.Colors),
				"fonts":  sanitizeFontMap(el.Fonts),
				"radius": sanitizeRadius(el.Radius),
			}
		case "uiComponent":
			slug := strings.TrimSpace(el.Shadcn)
			if slug != "" && !seenToolbox[slug] {
				seenToolbox[slug] = true
				if len(el.Props) > 0 {
					keys := make([]string, 0, len(el.Props))
					for k := range el.Props {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					toolboxComponents = append(toolboxComponents, fmt.Sprintf("%s(%s)", slug, strings.Join(keys, ",")))
				} else {
					toolboxComponents = append(toolboxComponents, slug)
				}
			}
		case "structure":
			fields := make([]namedSummary, 0, len(el.Attributes))
			for _, a := range el.Attributes {
				fields = append(fields, namedSummary{"name": a.Name, "type": formatParamType(a.DataType, a.RefStructureID, structNames)})
			}
			structures = append(structures, namedSummary{"name": el.Name, "fields": fields})
		case "siteProperty":
			vis, safeVal := redactSitePropertyValue(el.Name, el.Value, el.Visibility, "frontend")
			m := namedSummary{
				"kind":       el.Kind,
				"name":       el.Name,
				"type":       formatParamType(el.DataType, el.RefStructureID, structNames),
				"visibility": string(vis),
			}
			if safeVal != "" {
				m["value"] = truncateUTF8(safeVal, 3_000)
			}
			variables = append(variables, m)
		case "clientVariable", "sessionVariable":
			m := namedSummary{"kind": el.Kind, "name": el.Name, "type": formatParamType(el.DataType, el.RefStructureID, structNames)}
			if safeVal := redactVariableValue(el.Name, el.Value, el.Visibility, "frontend"); safeVal != "" {
				m["value"] = truncateUTF8(safeVal, 3_000)
			}
			variables = append(variables, m)
		case "clientAction":
			m := namedSummary{"id": el.ID, "name": el.Name}
			if el.OwnerID != "" {
				m["ownerId"] = el.OwnerID
			}
			if len(el.Inputs) > 0 {
				ins := make([]namedSummary, 0, len(el.Inputs))
				for _, in := range el.Inputs {
					ins = append(ins, namedSummary{"name": in.Name, "type": formatParamType(in.DataType, in.RefStructureID, structNames)})
				}
				m["inputs"] = ins
			}
			if len(el.Outputs) > 0 {
				outs := make([]namedSummary, 0, len(el.Outputs))
				for _, out := range el.Outputs {
					outs = append(outs, namedSummary{"name": out.Name, "type": formatParamType(out.DataType, out.RefStructureID, structNames)})
				}
				m["outputs"] = outs
			}
			if len(el.Locals) > 0 {
				locs := make([]namedSummary, 0, len(el.Locals))
				for _, loc := range el.Locals {
					locs = append(locs, namedSummary{"name": loc.Name, "type": formatParamType(loc.DataType, loc.RefStructureID, structNames)})
				}
				m["locals"] = locs
			}
			if steps := summarizeActionSteps(el.Nodes, varNames, secretVarIDs); len(steps) > 0 {
				m["steps"] = steps
			}
			actions = append(actions, m)
		case "testSuite":
			caseNames := make([]string, 0, len(el.Cases))
			for _, c := range el.Cases {
				caseNames = append(caseNames, c.Name)
			}
			m := namedSummary{
				"name":   el.Name,
				"layer":  el.Layer,
				"target": targetNames[el.TargetID],
				"cases":  caseNames,
			}
			testSuites = append(testSuites, m)
		case "block":
			var blockWidgets []compactWidget
			collectKeyScreenWidgets(el.Widgets, 0, 80, &blockWidgets)
			m := namedSummary{"id": el.ID, "name": el.Name, "widgets": blockWidgets}
			if len(el.Handlers) > 0 {
				m["handlers"] = sanitizeHandlersMap(el.Handlers)
			}
			if len(el.Inputs) > 0 {
				ins := make([]namedSummary, 0, len(el.Inputs))
				for _, in := range el.Inputs {
					ins = append(ins, namedSummary{"name": in.Name, "type": formatParamType(in.DataType, in.RefStructureID, structNames)})
				}
				m["inputs"] = ins
			}
			if len(el.Locals) > 0 {
				locs := make([]namedSummary, 0, len(el.Locals))
				for _, loc := range el.Locals {
					locs = append(locs, namedSummary{"name": loc.Name, "type": formatParamType(loc.DataType, loc.RefStructureID, structNames)})
				}
				m["locals"] = locs
			}
			if len(el.Events) > 0 {
				evs := make([]namedSummary, 0, len(el.Events))
				for _, ev := range el.Events {
					evMap := namedSummary{"name": ev.Name}
					if ev.Mandatory {
						evMap["mandatory"] = true
					}
					if len(ev.Params) > 0 {
						ps := make([]namedSummary, 0, len(ev.Params))
						for _, p := range ev.Params {
							ps = append(ps, namedSummary{"name": p.Name, "type": formatParamType(p.DataType, p.RefStructureID, structNames)})
						}
						evMap["params"] = ps
					}
					evs = append(evs, evMap)
				}
				m["events"] = evs
			}
			blocks = append(blocks, m)
		case "screen":
			var ins, locs []namedSummary
			for _, in := range el.Inputs {
				ins = append(ins, namedSummary{"name": in.Name, "type": formatParamType(in.DataType, in.RefStructureID, structNames)})
			}
			for _, loc := range el.Locals {
				locs = append(locs, namedSummary{"name": loc.Name, "type": formatParamType(loc.DataType, loc.RefStructureID, structNames)})
			}
			rawScreens = append(rawScreens, struct {
				ID       string
				Name     string
				Route    string
				Handlers map[string]string
				Widgets  []rawWidget
				Inputs   []namedSummary
				Locals   []namedSummary
			}{
				ID:       el.ID,
				Name:     el.Name,
				Route:    el.Route,
				Handlers: el.Handlers,
				Widgets:  el.Widgets,
				Inputs:   ins,
				Locals:   locs,
			})
		}
	}
	sort.Strings(toolboxComponents)
	layoutPatterns := []string{
		"cols-2", "cols-3", "cols-4", "dashboard-page", "login-screen", "signup-screen",
		"page-header", "stat-cards", "data-table-card", "activity-feed", "settings-card", "empty-state",
		"site-header", "hero-section", "feature-grid", "pricing-section", "cta-banner", "site-footer",
	}
	buildScreens := func(maxWidgets int) []namedSummary {
		out := make([]namedSummary, 0, len(rawScreens))
		for _, sc := range rawScreens {
			var keyWidgets []compactWidget
			collectKeyScreenWidgets(sc.Widgets, 0, maxWidgets, &keyWidgets)
			m := namedSummary{
				"id":      sc.ID,
				"name":    sc.Name,
				"route":   sc.Route,
				"widgets": keyWidgets,
			}
			if len(sc.Handlers) > 0 {
				m["handlers"] = sanitizeHandlersMap(sc.Handlers)
			}
			if len(sc.Inputs) > 0 {
				m["inputs"] = sc.Inputs
			}
			if len(sc.Locals) > 0 {
				m["locals"] = sc.Locals
			}
			out = append(out, m)
		}
		return out
	}
	summaryDoc := frontendSummaryDoc{
		DesignTokens:      designTokensSummary,
		Structures:        structures,
		Variables:         variables,
		Assets:            assets,
		Actions:           actions,
		TestSuites:        testSuites,
		Blocks:            blocks,
		CSS:               truncateUTF8(strings.TrimSpace(redactSensitiveText(doc.PrototypeCSS)), 4_000),
		Script:            truncateUTF8(strings.TrimSpace(redactSensitiveText(doc.MotionScript)), 4_000),
		ToolboxComponents: toolboxComponents,
		LayoutPatterns:    layoutPatterns,
	}
	var b []byte
	for _, capWidgets := range []int{80, 40, 20, 10} {
		summaryDoc.Screens = buildScreens(capWidgets)
		var err error
		b, err = json.Marshal(summaryDoc)
		if err != nil {
			return ""
		}
		if len(b) <= maxSnapshotSummary {
			break
		}
	}
	return string(b)
}

// fairShares splits budget bytes across texts so every one gets some: short ones whole, the rest an equal share of
// what is left (water-filling), instead of the first long ones taking it all.
func fairShares(texts []string, budget int) []int {
	shares := make([]int, len(texts))
	order := make([]int, len(texts))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return len(texts[order[a]]) < len(texts[order[b]]) })
	left := budget
	for k, i := range order {
		fair := left / (len(order) - k)
		shares[i] = min(len(texts[i]), fair)
		left -= shares[i]
	}
	return shares
}
