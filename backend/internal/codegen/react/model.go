package react

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type modelType struct {
	DataType       string     `json:"dataType"`
	RefStructureID string     `json:"refStructureId,omitempty"`
	Item           *modelType `json:"item,omitempty"`
}

type modelParam struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	DataType       string     `json:"dataType"`
	RefStructureID string     `json:"refStructureId,omitempty"`
	Item           *modelType `json:"item,omitempty"`
}

type modelVariable struct {
	modelParam
	Kind  string `json:"kind,omitempty"`
	Value string `json:"value"`
}

type modelNode struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	Props       map[string]string `json:"props"`
	Assignments []modelAssignment `json:"assignments"`
}

type modelAssignment struct {
	VariableID string `json:"variableId"`
	Field      string `json:"field,omitempty"`
	Value      string `json:"value"`
}

type modelEdge struct {
	From string `json:"from"`
	Port string `json:"port"`
	To   string `json:"to"`
}

type modelAction struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	OwnerID string       `json:"ownerId,omitempty"`
	Inputs  []modelParam `json:"inputs"`
	Outputs []modelParam `json:"outputs"`
	Locals  []modelParam `json:"locals"`
	Nodes   []modelNode  `json:"nodes"`
	Edges   []modelEdge  `json:"edges"`
}

type modelWidget struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Name     string            `json:"name"`
	Shadcn   string            `json:"shadcn,omitempty"`
	Classes  string            `json:"classes,omitempty"`
	Props    map[string]string `json:"props"`
	Children []modelWidget     `json:"children"`
}

type modelBlock struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Inputs   []modelParam      `json:"inputs"`
	Locals   []modelParam      `json:"locals"`
	Events   []ir.IREventDef   `json:"events"`
	Handlers map[string]string `json:"handlers"`
	Widgets  []modelWidget     `json:"widgets"`
}

type modelScreen struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Route     string            `json:"route"`
	ColorMode string            `json:"colorMode,omitempty"`
	Inputs    []modelParam      `json:"inputs"`
	Locals    []modelParam      `json:"locals"`
	Handlers  map[string]string `json:"handlers"`
	Widgets   []modelWidget     `json:"widgets"`
}

type modelStructure struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	Attributes []modelParam `json:"attributes"`
}

type modelAsset struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	URL  string `json:"url"`
}

type modelService struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	BasePath  string `json:"basePath,omitempty"`
}

type modelDoc struct {
	ProjectID    string           `json:"projectId"`
	MotionScript string           `json:"motionScript,omitempty"`
	IconLibrary  string           `json:"iconLibrary,omitempty"`
	IconWeight   string           `json:"iconWeight,omitempty"`
	Structures   []modelStructure `json:"structures"`
	Variables    []modelVariable  `json:"variables"`
	Services     []modelService   `json:"services,omitempty"`
	Actions      []modelAction    `json:"actions"`
	Blocks       []modelBlock     `json:"blocks"`
	Screens      []modelScreen    `json:"screens"`
	Assets       []modelAsset     `json:"assets"`
}

func toModelType(t *ir.IRTypeRef) *modelType {
	if t == nil {
		return nil
	}
	return &modelType{DataType: t.DataType, RefStructureID: t.RefStructureID}
}

func toModelParam(p ir.IRParam) modelParam {
	out := modelParam{ID: p.ID, Name: p.Name, DataType: p.DataType, RefStructureID: p.RefStructureID}
	if p.Item != nil {
		out.Item = toModelType(p.Item)
	}
	return out
}

func toModelParams(in []ir.IRParam) []modelParam {
	out := make([]modelParam, 0, len(in))
	for _, p := range in {
		out = append(out, toModelParam(p))
	}
	return out
}

func assetReplacer(proj ir.IRProject) *strings.Replacer {
	var pairs []string
	for _, as := range proj.Assets {
		if as.StorageKey == "" || len(as.Data) == 0 {
			continue
		}
		target := "assets/" + as.FileName
		rawPath := "/api/v1/projects/" + proj.ID + "/assets/" + as.StorageKey
		pairs = append(pairs, rawPath, target)
		if escaped := url.PathEscape(as.StorageKey); escaped != as.StorageKey {
			pairs = append(pairs, "/api/v1/projects/"+proj.ID+"/assets/"+escaped, target)
		}
	}
	if len(pairs) == 0 {
		return nil
	}
	return strings.NewReplacer(pairs...)
}

func rewriteAssetRefs(s string, r *strings.Replacer) string {
	if r == nil || s == "" {
		return s
	}
	return r.Replace(s)
}

func rewritePropsMap(m map[string]string, r *strings.Replacer) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	if r == nil {
		return m
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = r.Replace(v)
	}
	return out
}

func toModelWidgets(in []ir.IRWidget, r *strings.Replacer) []modelWidget {
	out := make([]modelWidget, 0, len(in))
	for _, w := range in {
		out = append(out, modelWidget{
			ID:       w.ID,
			Type:     w.Type,
			Name:     w.Name,
			Shadcn:   w.Shadcn,
			Classes:  w.Classes,
			Props:    rewritePropsMap(w.Props, r),
			Children: toModelWidgets(w.Children, r),
		})
	}
	return out
}

func nonNilMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// emitReactModelTS writes the project's model as data: the one thing the browser runtime reads.
func emitReactModelTS(proj ir.IRProject) string {
	replacer := assetReplacer(proj)
	doc := modelDoc{
		ProjectID:    proj.ID,
		MotionScript: rewriteAssetRefs(proj.MotionScript, replacer),
		Structures:   []modelStructure{},
		Variables:    []modelVariable{},
		Actions:      []modelAction{},
		Blocks:       []modelBlock{},
		Screens:      []modelScreen{},
		Assets:       []modelAsset{},
	}
	if proj.DesignTokens != nil {
		doc.IconLibrary = strings.TrimSpace(proj.DesignTokens.IconLibrary)
		doc.IconWeight = strings.TrimSpace(proj.DesignTokens.IconWeight)
	}
	for _, as := range proj.Assets {
		doc.Assets = append(doc.Assets, modelAsset{ID: as.ID, Name: as.Name, Kind: as.Kind, URL: assetURL(as)})
	}
	for _, st := range proj.Structures {
		if st.Layer == "repository" {
			continue
		}
		doc.Structures = append(doc.Structures, modelStructure{ID: st.ID, Name: st.Name, Attributes: toModelParams(st.Attributes)})
	}
	for _, v := range proj.ClientVariables {
		doc.Variables = append(doc.Variables, modelVariable{modelParam: toModelParam(v), Kind: "client", Value: rewriteAssetRefs(v.Value, replacer)})
	}
	for _, v := range proj.SessionVariables {
		doc.Variables = append(doc.Variables, modelVariable{modelParam: toModelParam(v), Kind: "session", Value: rewriteAssetRefs(v.Value, replacer)})
	}
	for _, svc := range proj.ServiceImports {
		id := svc.ServiceID
		if id == "" {
			id = svc.ProjectID
		}
		doc.Services = append(doc.Services, modelService{
			ID:        id,
			ProjectID: svc.ProjectID,
			Name:      svc.Name,
			BasePath:  "/api",
		})
	}
	for _, a := range proj.ClientActions {
		act := modelAction{
			ID: a.ID, Name: a.Name, OwnerID: a.OwnerID,
			Inputs: toModelParams(a.Inputs), Outputs: toModelParams(a.Outputs), Locals: toModelParams(a.Locals),
			Nodes: []modelNode{}, Edges: []modelEdge{},
		}
		for _, n := range a.Nodes {
			node := modelNode{ID: n.ID, Type: n.Type, Name: n.Name, Props: rewritePropsMap(n.Props, replacer), Assignments: []modelAssignment{}}
			for _, as := range n.Assignments {
				node.Assignments = append(node.Assignments, modelAssignment{VariableID: as.VariableID, Field: as.Field, Value: rewriteAssetRefs(as.Value, replacer)})
			}
			act.Nodes = append(act.Nodes, node)
		}
		for _, e := range a.Edges {
			act.Edges = append(act.Edges, modelEdge{From: e.From, Port: e.Port, To: e.To})
		}
		doc.Actions = append(doc.Actions, act)
	}
	for _, b := range proj.Blocks {
		events := b.Events
		if events == nil {
			events = []ir.IREventDef{}
		}
		doc.Blocks = append(doc.Blocks, modelBlock{
			ID: b.ID, Name: b.Name, Inputs: toModelParams(b.Inputs), Locals: toModelParams(b.Locals),
			Events: events, Handlers: nonNilMap(b.Handlers), Widgets: toModelWidgets(b.Widgets, replacer),
		})
	}
	for _, s := range proj.Screens {
		doc.Screens = append(doc.Screens, modelScreen{
			ID: s.ID, Name: s.Name, Route: s.Route, ColorMode: s.ColorMode, Inputs: toModelParams(s.Inputs), Locals: toModelParams(s.Locals),
			Handlers: nonNilMap(s.Handlers), Widgets: toModelWidgets(s.Widgets, replacer),
		})
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		raw = []byte("{}")
	}
	return ir.GeneratedHeader + "import type { Model } from \"./shared/runtime/types\";\n\nexport const MODEL: Model = " + string(raw) + ";\n"
}

// assetPath is where an uploaded asset is kept in the generated project; Vite copies `public` as it is.
func assetPath(a ir.IRAsset) string { return "public/assets/" + a.FileName }

// assetURL is where the running app finds the asset, relative to the page so the app can live at any address.
func assetURL(a ir.IRAsset) string {
	if len(a.Data) > 0 {
		return "assets/" + a.FileName
	}
	return a.URL
}

// assetFiles are the uploaded assets as files of the generated project.
func assetFiles(proj ir.IRProject) []toolchain.File {
	var files []toolchain.File
	seen := map[string]bool{}
	for _, a := range proj.Assets {
		if len(a.Data) == 0 || seen[a.FileName] {
			continue
		}
		seen[a.FileName] = true
		files = append(files, toolchain.File{Path: assetPath(a), Content: base64.StdEncoding.EncodeToString(a.Data), Encoding: "base64"})
	}
	return files
}
