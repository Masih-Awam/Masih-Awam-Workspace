package studio

import "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"

// ComponentSummary describes a reusable uiComponent registered in a project's design system.
type ComponentSummary struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Widget  string            `json:"widget"`
	Shadcn  string            `json:"shadcn,omitempty"`
	Props   map[string]string `json:"props,omitempty"`
	Classes string            `json:"classes,omitempty"`
}

// BlockSummary describes a reusable Studio block with its input parameters and events.
type BlockSummary struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	FolderID string           `json:"folderId,omitempty"`
	Inputs   []map[string]any `json:"inputs,omitempty"`
	Events   []map[string]any `json:"events,omitempty"`
}

// ServiceSummary describes an exposed or external API service and its operations.
type ServiceSummary struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	BasePath   string           `json:"basePath,omitempty"`
	Operations []map[string]any `json:"operations,omitempty"`
}

// ActionSummary describes a server, repository, client, or workflow action contract.
type ActionSummary struct {
	ID      string           `json:"id"`
	Kind    string           `json:"kind"`
	Name    string           `json:"name"`
	OwnerID string           `json:"ownerId,omitempty"`
	Inputs  []map[string]any `json:"inputs,omitempty"`
	Outputs []map[string]any `json:"outputs,omitempty"`
}

// ProjectContracts summarizes Data/Logic contracts (structures, services, actions) for MCP discovery.
type ProjectContracts struct {
	Structures       []map[string]any `json:"structures"`
	ExposedServices  []ServiceSummary `json:"exposedServices"`
	ExternalServices []ServiceSummary `json:"externalServices"`
	ClientActions    []ActionSummary  `json:"clientActions"`
	ServerActions    []ActionSummary  `json:"serverActions"`
}

// ListComponents returns all uiComponent definitions in a project.
func ListComponents(p domain.Project) ([]ComponentSummary, error) {
	doc, err := ParseDocument(p.Data)
	if err != nil {
		return nil, err
	}
	out := make([]ComponentSummary, 0)
	for _, el := range sliceOfMaps(doc["elements"]) {
		if strField(el, "kind") != "uiComponent" {
			continue
		}
		out = append(out, ComponentSummary{
			ID:      strField(el, "id"),
			Name:    strField(el, "name"),
			Widget:  strField(el, "widget"),
			Shadcn:  strField(el, "shadcn"),
			Props:   stringMapField(el, "props"),
			Classes: strField(el, "classes"),
		})
	}
	return out, nil
}

// ListBlocks returns all reusable block definitions in a project.
func ListBlocks(p domain.Project) ([]BlockSummary, error) {
	doc, err := ParseDocument(p.Data)
	if err != nil {
		return nil, err
	}
	out := make([]BlockSummary, 0)
	for _, el := range sliceOfMaps(doc["elements"]) {
		if strField(el, "kind") != "block" {
			continue
		}
		out = append(out, BlockSummary{
			ID:       strField(el, "id"),
			Name:     strField(el, "name"),
			FolderID: strField(el, "folderId"),
			Inputs:   sliceOfMaps(el["inputs"]),
			Events:   sliceOfMaps(el["events"]),
		})
	}
	return out, nil
}

// ListContracts returns structures, exposed/external services, and action signatures in a project.
func ListContracts(p domain.Project) (ProjectContracts, error) {
	doc, err := ParseDocument(p.Data)
	if err != nil {
		return ProjectContracts{}, err
	}
	res := ProjectContracts{
		Structures:       make([]map[string]any, 0),
		ExposedServices:  make([]ServiceSummary, 0),
		ExternalServices: make([]ServiceSummary, 0),
		ClientActions:    make([]ActionSummary, 0),
		ServerActions:    make([]ActionSummary, 0),
	}
	for _, el := range sliceOfMaps(doc["elements"]) {
		switch strField(el, "kind") {
		case "structure":
			res.Structures = append(res.Structures, map[string]any{
				"id":         strField(el, "id"),
				"name":       strField(el, "name"),
				"layer":      strField(el, "layer"),
				"attributes": sliceOfMaps(el["attributes"]),
			})
		case "exposedService":
			res.ExposedServices = append(res.ExposedServices, ServiceSummary{
				ID:         strField(el, "id"),
				Name:       strField(el, "name"),
				BasePath:   strField(el, "basePath"),
				Operations: sliceOfMaps(el["operations"]),
			})
		case "externalService":
			res.ExternalServices = append(res.ExternalServices, ServiceSummary{
				ID:         strField(el, "id"),
				Name:       strField(el, "name"),
				BasePath:   strField(el, "baseUrl"),
				Operations: sliceOfMaps(el["operations"]),
			})
		case "clientAction":
			res.ClientActions = append(res.ClientActions, ActionSummary{
				ID:      strField(el, "id"),
				Kind:    "clientAction",
				Name:    strField(el, "name"),
				OwnerID: strField(el, "ownerId"),
				Inputs:  sliceOfMaps(el["inputs"]),
				Outputs: sliceOfMaps(el["outputs"]),
			})
		case "serverAction", "repositoryAction", "workflow":
			res.ServerActions = append(res.ServerActions, ActionSummary{
				ID:      strField(el, "id"),
				Kind:    strField(el, "kind"),
				Name:    strField(el, "name"),
				Inputs:  sliceOfMaps(el["inputs"]),
				Outputs: sliceOfMaps(el["outputs"]),
			})
		}
	}
	return res, nil
}

func stringMapField(m map[string]any, key string) map[string]string {
	raw, ok := m[key].(map[string]any)
	if !ok || len(raw) == 0 {
		return nil
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}
