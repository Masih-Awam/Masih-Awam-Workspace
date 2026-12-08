package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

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
	maxSnapshotSummary = 32_000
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
	Summary string `json:"summary,omitempty"`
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
		Shell:   truncateUTF8(inlineImages.ReplaceAllString(doc.UIUXShell, "data:…"), maxRefScreenHTML),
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
			screen.HTML = truncateUTF8(inlineImages.ReplaceAllString(el.HTML, "data:…"), maxRefScreenHTML)
		}
		out.Screens = append(out.Screens, screen)
	}
	if p.Kind == "frontend" {
		if sum := frontendSummaryFor(p.Data); sum != "" {
			out.Summary = truncateUTF8(sum, maxRefSummary)
		}
	} else if len(out.Screens) == 0 {
		var compact bytes.Buffer
		if json.Compact(&compact, []byte(p.Data)) == nil {
			out.Summary = truncateUTF8(compact.String(), maxRefSummary)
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
		Shell:   truncateUTF8(inlineImages.ReplaceAllString(doc.UIUXShell, "data:…"), maxSnapshotHTML),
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
		htmls = append(htmls, el.HTML)
	}
	for i, n := range fairShares(htmls, maxSnapshotHTML) {
		out.Screens[i].HTML = truncateUTF8(htmls[i], n)
	}
	if len(out.Screens) == 0 || !hasAnyHTML {
		if p.Kind == "frontend" {
			if sum := frontendSummaryFor(p.Data); sum != "" {
				out.Summary = truncateUTF8(sum, maxSnapshotSummary)
				return out, nil
			}
		}
		var compact bytes.Buffer
		if json.Compact(&compact, []byte(p.Data)) == nil {
			out.Summary = truncateUTF8(compact.String(), maxSnapshotSummary)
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
}

func collectKeyScreenWidgets(ws []rawWidget, depth int, out *[]compactWidget) {
	for _, w := range ws {
		if depth == 0 || screenKeyWidgetTypes[w.Type] {
			cw := compactWidget{
				ID:      w.ID,
				Type:    w.Type,
				Name:    truncateUTF8(w.Name, 40),
				Classes: truncateUTF8(w.Classes, 80),
			}
			for k, v := range w.Props {
				if compactPropKeys[k] && v != "" {
					if cw.Props == nil {
						cw.Props = map[string]string{}
					}
					cw.Props[k] = truncateUTF8(v, 60)
				}
			}
			*out = append(*out, cw)
		}
		if len(w.Children) > 0 && len(*out) < 25 {
			collectKeyScreenWidgets(w.Children, depth+1, out)
		}
	}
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

func frontendSummaryFor(rawData string) string {
	var doc struct {
		Elements []struct {
			ID             string            `json:"id"`
			Kind           string            `json:"kind"`
			Name           string            `json:"name"`
			Shadcn         string            `json:"shadcn"`
			Widget         string            `json:"widget"`
			Props          map[string]string `json:"props"`
			Colors         map[string]string `json:"colors"`
			Fonts          map[string]string `json:"fonts"`
			Radius         string            `json:"radius"`
			Route          string            `json:"route"`
			OwnerID        string `json:"ownerId"`
			DataType       string `json:"dataType"`
			RefStructureID string `json:"refStructureId"`
			Attributes     []struct {
				Name           string `json:"name"`
				DataType       string `json:"dataType"`
				RefStructureID string `json:"refStructureId"`
			} `json:"attributes"`
			Inputs []struct {
				Name           string `json:"name"`
				DataType       string `json:"dataType"`
				RefStructureID string `json:"refStructureId"`
			} `json:"inputs"`
			Events []struct {
				Name string `json:"name"`
			} `json:"events"`
			Widgets []rawWidget `json:"widgets"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(rawData), &doc); err != nil {
		return ""
	}
	structNames := map[string]string{}
	for _, el := range doc.Elements {
		if el.Kind == "structure" && el.ID != "" {
			structNames[el.ID] = el.Name
		}
	}
	type namedSummary map[string]any
	var structures, variables, actions, blocks, screens []namedSummary
	var toolboxComponents []string
	var designTokensSummary map[string]any
	seenToolbox := map[string]bool{}
	for _, el := range doc.Elements {
		switch el.Kind {
		case "designTokens":
			designTokensSummary = map[string]any{
				"colors": el.Colors,
				"fonts":  el.Fonts,
				"radius": el.Radius,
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
		case "clientVariable":
			variables = append(variables, namedSummary{"name": el.Name, "type": formatParamType(el.DataType, el.RefStructureID, structNames)})
		case "clientAction":
			m := namedSummary{"id": el.ID, "name": el.Name}
			if el.OwnerID != "" {
				m["ownerId"] = el.OwnerID
			}
			actions = append(actions, m)
		case "block":
			var blockWidgets []compactWidget
			collectKeyScreenWidgets(el.Widgets, 0, &blockWidgets)
			m := namedSummary{"id": el.ID, "name": el.Name, "widgets": blockWidgets}
			if len(el.Inputs) > 0 {
				ins := make([]namedSummary, 0, len(el.Inputs))
				for _, in := range el.Inputs {
					ins = append(ins, namedSummary{"name": in.Name, "type": formatParamType(in.DataType, in.RefStructureID, structNames)})
				}
				m["inputs"] = ins
			}
			if len(el.Events) > 0 {
				evs := make([]namedSummary, 0, len(el.Events))
				for _, ev := range el.Events {
					evs = append(evs, namedSummary{"name": ev.Name})
				}
				m["events"] = evs
			}
			blocks = append(blocks, m)
		case "screen":
			var keyWidgets []compactWidget
			collectKeyScreenWidgets(el.Widgets, 0, &keyWidgets)
			screens = append(screens, namedSummary{
				"id":      el.ID,
				"name":    el.Name,
				"route":   el.Route,
				"widgets": keyWidgets,
			})
		}
	}
	sort.Strings(toolboxComponents)
	layoutPatterns := []string{
		"cols-2", "cols-3", "cols-4", "dashboard-page", "login-screen", "signup-screen",
		"page-header", "stat-cards", "data-table-card", "activity-feed", "settings-card", "empty-state",
		"site-header", "hero-section", "feature-grid", "pricing-section", "cta-banner", "site-footer",
	}
	summaryPayload := map[string]any{
		"toolboxComponents": toolboxComponents,
		"layoutPatterns":    layoutPatterns,
		"structures":        structures,
		"variables":         variables,
		"actions":           actions,
		"blocks":            blocks,
		"screens":           screens,
	}
	if designTokensSummary != nil {
		summaryPayload["designTokens"] = designTokensSummary
	}
	b, err := json.Marshal(summaryPayload)
	if err != nil {
		return ""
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
