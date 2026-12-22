package studio

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// UpsertEntityInput creates or updates a database entity (table) element.
type UpsertEntityInput struct {
	ID            string           `json:"id,omitempty"`
	Name          string           `json:"name"`
	Schema        string           `json:"schema,omitempty"`
	FolderID      string           `json:"folderId,omitempty"`
	IsStatic      bool             `json:"isStatic,omitempty"`
	Access        string           `json:"access,omitempty"`     // "read-only" | "read-write"
	DeleteMode    string           `json:"deleteMode,omitempty"` // "hard" | "soft"
	TrackTimes    bool             `json:"trackTimes,omitempty"`
	Attributes    []map[string]any `json:"attributes"`
	Records       []map[string]any `json:"records,omitempty"`
	SampleRecords []map[string]any `json:"sampleRecords,omitempty"`
}

// UpsertStructureInput creates or updates a logic or repository structure (DTO) element.
type UpsertStructureInput struct {
	ID         string           `json:"id,omitempty"`
	Name       string           `json:"name"`
	Layer      string           `json:"layer,omitempty"` // "data" | "logic" | "repository"
	FolderID   string           `json:"folderId,omitempty"`
	Attributes []map[string]any `json:"attributes"`
}

// UpsertVariableInput creates or updates a siteProperty, serverVariable, clientVariable, or sessionVariable.
type UpsertVariableInput struct {
	ID               string         `json:"id,omitempty"`
	Kind             string         `json:"kind"` // "siteProperty" | "serverVariable" | "clientVariable" | "sessionVariable"
	Name             string         `json:"name"`
	FolderID         string         `json:"folderId,omitempty"`
	DataType         string         `json:"dataType"`
	Item             map[string]any `json:"item,omitempty"`
	RefEntityID      string         `json:"refEntityId,omitempty"`
	RefStructureID   string         `json:"refStructureId,omitempty"`
	RefEnvironmentID string         `json:"refEnvironmentId,omitempty"`
	Value            string         `json:"value,omitempty"`
	Visibility       string         `json:"visibility,omitempty"`
}

// FlowNodeInput defines a single node in a Studio flow graph.
type FlowNodeInput struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	X           float64           `json:"x,omitempty"`
	Y           float64           `json:"y,omitempty"`
	Props       map[string]string `json:"props,omitempty"`
	Assignments []map[string]any  `json:"assignments,omitempty"`
}

// FlowEdgeInput defines a directed edge between two flow nodes.
type FlowEdgeInput struct {
	ID   string `json:"id,omitempty"`
	From string `json:"from"`
	Port string `json:"port,omitempty"`
	To   string `json:"to"`
}

// UpsertFlowInput creates or updates a serverAction, repositoryAction, clientAction, or workflow.
type UpsertFlowInput struct {
	ID       string           `json:"id,omitempty"`
	Kind     string           `json:"kind"` // "serverAction" | "repositoryAction" | "clientAction" | "workflow"
	Name     string           `json:"name"`
	OwnerID  string           `json:"ownerId,omitempty"`
	FolderID string           `json:"folderId,omitempty"`
	Inputs   []map[string]any `json:"inputs,omitempty"`
	Outputs  []map[string]any `json:"outputs,omitempty"`
	Locals   []map[string]any `json:"locals,omitempty"`
	Nodes    []FlowNodeInput  `json:"nodes"`
	Edges    []FlowEdgeInput  `json:"edges"`
}

// UpsertExposedServiceInput creates or updates an exposed REST API service element.
type UpsertExposedServiceInput struct {
	ID         string           `json:"id,omitempty"`
	Name       string           `json:"name"`
	BasePath   string           `json:"basePath"`
	FolderID   string           `json:"folderId,omitempty"`
	Operations []map[string]any `json:"operations"`
}

var (
	validVariableKinds = []string{"siteProperty", "serverVariable", "clientVariable", "sessionVariable"}
	validFlowKinds     = []string{"serverAction", "repositoryAction", "clientAction", "workflow"}
)

// UpsertEntity creates or replaces a database entity element.
func UpsertEntity(doc map[string]any, in UpsertEntityInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, domain.ErrInvalidProject
	}
	deleteMode := strings.TrimSpace(in.DeleteMode)
	if deleteMode == "" {
		deleteMode = "hard"
	}
	if deleteMode != "hard" && deleteMode != "soft" {
		return nil, domain.ErrInvalidProject
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	rawAttrs := nonNilMaps(in.Attributes)
	attrs := make([]any, 0, len(rawAttrs))
	for _, raw := range rawAttrs {
		if m, ok := raw.(map[string]any); ok {
			// "Id" primary key is added automatically by Studio & DB connectors.
			if strings.EqualFold(strings.TrimSpace(strField(m, "name")), "id") {
				continue
			}
			if strField(m, "id") == "" {
				m["id"] = uuid.NewString()
			}
			if _, hasDefault := m["defaultValue"]; !hasDefault {
				m["defaultValue"] = ""
			}
			attrs = append(attrs, m)
		}
	}
	entity := map[string]any{
		"id":         id,
		"kind":       "entity",
		"name":       name,
		"isStatic":   in.IsStatic,
		"deleteMode": deleteMode,
		"trackTimes": in.TrackTimes,
		"attributes": attrs,
		"records":    nonNilMaps(in.Records),
	}
	if in.Schema != "" {
		entity["schema"] = in.Schema
	}
	if in.Access != "" {
		entity["access"] = in.Access
	}
	if in.FolderID != "" {
		entity["folderId"] = in.FolderID
	}
	if len(in.SampleRecords) > 0 {
		entity["sampleRecords"] = toAnySlice(in.SampleRecords)
	}
	upsertElement(doc, entity)
	return entity, nil
}

// UpsertStructure creates or replaces a logic or repository DTO structure element.
func UpsertStructure(doc map[string]any, in UpsertStructureInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, domain.ErrInvalidProject
	}
	layer := strings.TrimSpace(in.Layer)
	if layer == "" {
		layer = "logic"
	}
	if layer != "data" && layer != "logic" && layer != "repository" {
		return nil, domain.ErrInvalidProject
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	rawAttrs := nonNilMaps(in.Attributes)
	attrs := make([]any, 0, len(rawAttrs))
	for _, raw := range rawAttrs {
		if m, ok := raw.(map[string]any); ok {
			// "Id" primary key is added automatically by Studio & DB connectors.
			if strings.EqualFold(strings.TrimSpace(strField(m, "name")), "id") {
				continue
			}
			if strField(m, "id") == "" {
				m["id"] = uuid.NewString()
			}
			if _, hasDefault := m["defaultValue"]; !hasDefault {
				m["defaultValue"] = ""
			}
			attrs = append(attrs, m)
		}
	}
	st := map[string]any{
		"id":         id,
		"kind":       "structure",
		"name":       name,
		"layer":      layer,
		"attributes": attrs,
	}
	if in.FolderID != "" {
		st["folderId"] = in.FolderID
	}
	upsertElement(doc, st)
	return st, nil
}

// UpsertVariable creates or replaces a siteProperty, serverVariable, clientVariable, or sessionVariable.
func UpsertVariable(doc map[string]any, in UpsertVariableInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	if !slices.Contains(validVariableKinds, in.Kind) || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.DataType) == "" {
		return nil, domain.ErrInvalidProject
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	v := map[string]any{
		"id":       id,
		"kind":     in.Kind,
		"name":     strings.TrimSpace(in.Name),
		"dataType": strings.TrimSpace(in.DataType),
		"value":    in.Value,
	}
	if in.FolderID != "" {
		v["folderId"] = in.FolderID
	}
	if len(in.Item) > 0 {
		v["item"] = in.Item
	}
	if in.RefEntityID != "" {
		v["refEntityId"] = in.RefEntityID
	}
	if in.RefStructureID != "" {
		v["refStructureId"] = in.RefStructureID
	}
	if in.RefEnvironmentID != "" {
		v["refEnvironmentId"] = in.RefEnvironmentID
	}
	if in.Visibility != "" {
		v["visibility"] = in.Visibility
	}
	upsertElement(doc, v)
	return v, nil
}

// UpsertFlow creates or replaces a Studio flow element with edge validation and deterministic DAG auto-layout.
func UpsertFlow(doc map[string]any, in UpsertFlowInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	if !slices.Contains(validFlowKinds, in.Kind) || strings.TrimSpace(in.Name) == "" {
		return nil, domain.ErrInvalidProject
	}
	nodeIDs := make(map[string]bool, len(in.Nodes))
	for _, n := range in.Nodes {
		if strings.TrimSpace(n.ID) == "" || strings.TrimSpace(n.Type) == "" {
			return nil, domain.ErrInvalidProject
		}
		nodeIDs[n.ID] = true
	}
	for _, e := range in.Edges {
		if !nodeIDs[e.From] || !nodeIDs[e.To] {
			return nil, fmt.Errorf("%w: flow edge %q -> %q references missing node", domain.ErrInvalidProject, e.From, e.To)
		}
	}

	if err := resolveFlowAssignments(doc, in); err != nil {
		return nil, err
	}

	laidOut := autoLayoutFlowNodes(in.Nodes, in.Edges)
	nodesOut := make([]any, 0, len(laidOut))
	for _, n := range laidOut {
		props := n.Props
		if props == nil {
			props = map[string]string{}
		}
		nodesOut = append(nodesOut, map[string]any{
			"id":          n.ID,
			"type":        n.Type,
			"name":        n.Name,
			"x":           n.X,
			"y":           n.Y,
			"props":       props,
			"assignments": nonNilMaps(n.Assignments),
		})
	}
	edgesOut := make([]any, 0, len(in.Edges))
	for _, e := range in.Edges {
		eid := strings.TrimSpace(e.ID)
		if eid == "" {
			eid = uuid.NewString()
		}
		port := strings.TrimSpace(e.Port)
		if port == "" {
			port = "out"
		}
		edgesOut = append(edgesOut, map[string]any{
			"id":   eid,
			"from": e.From,
			"port": port,
			"to":   e.To,
		})
	}

	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	flow := map[string]any{
		"id":      id,
		"kind":    in.Kind,
		"name":    strings.TrimSpace(in.Name),
		"inputs":  nonNilMaps(in.Inputs),
		"outputs": nonNilMaps(in.Outputs),
		"locals":  nonNilMaps(in.Locals),
		"nodes":   nodesOut,
		"edges":   edgesOut,
	}
	if in.OwnerID != "" {
		flow["ownerId"] = in.OwnerID
	}
	if in.FolderID != "" {
		flow["folderId"] = in.FolderID
	}
	upsertElement(doc, flow)
	return flow, nil
}

func resolveFlowAssignments(doc map[string]any, in UpsertFlowInput) error {
	varByName := map[string]string{}
	registerParam := func(raw any) {
		m, ok := raw.(map[string]any)
		if !ok {
			return
		}
		id := strings.TrimSpace(strField(m, "id"))
		name := strings.TrimSpace(strField(m, "name"))
		if id != "" && name != "" {
			varByName[name] = id
			varByName[strings.ToLower(name)] = id
		}
	}
	for _, p := range in.Inputs {
		registerParam(p)
	}
	for _, p := range in.Outputs {
		registerParam(p)
	}
	for _, p := range in.Locals {
		registerParam(p)
	}
	for _, el := range sliceOfMaps(doc["elements"]) {
		switch strField(el, "kind") {
		case "clientVariable", "sessionVariable", "serverVariable", "siteProperty":
			registerParam(el)
		}
	}

	for _, n := range in.Nodes {
		if n.Type != "assign" {
			continue
		}
		for _, a := range n.Assignments {
			if a == nil {
				continue
			}
			if strings.TrimSpace(strField(a, "variableId")) == "" {
				if target := strings.TrimSpace(strField(a, "target")); target != "" {
					varName, fieldPath, hasDot := strings.Cut(target, ".")
					varID := varByName[varName]
					if varID == "" {
						varID = varByName[strings.ToLower(varName)]
					}
					if varID == "" {
						return fmt.Errorf("%w: assign node %q target %q could not be resolved to any variable; use variableId + optional field + value", domain.ErrInvalidProject, n.Name, target)
					}
					a["variableId"] = varID
					if hasDot && strings.TrimSpace(fieldPath) != "" && strings.TrimSpace(strField(a, "field")) == "" {
						a["field"] = strings.TrimSpace(fieldPath)
					}
					delete(a, "target")
				}
			}
			if strings.TrimSpace(strField(a, "variableId")) == "" || strings.TrimSpace(strField(a, "value")) == "" {
				return fmt.Errorf("%w: assign node %q assignment requires variableId and value", domain.ErrInvalidProject, n.Name)
			}
		}
	}
	return nil
}

// UpsertExposedService creates or replaces an exposed REST service element.
func UpsertExposedService(doc map[string]any, in UpsertExposedServiceInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	name := strings.TrimSpace(in.Name)
	basePath := strings.TrimSpace(in.BasePath)
	if name == "" || basePath == "" || !strings.HasPrefix(basePath, "/") {
		return nil, domain.ErrInvalidProject
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	ops := nonNilMaps(in.Operations)
	for _, raw := range ops {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if strField(m, "id") == "" {
			m["id"] = uuid.NewString()
		}
		method := strings.ToUpper(strings.TrimSpace(strField(m, "httpMethod")))
		if method == "" {
			method = strings.ToUpper(strings.TrimSpace(strField(m, "method")))
		}
		if method == "" {
			method = "GET"
		}
		m["httpMethod"] = method
		m["method"] = method
		route := strings.TrimSpace(strField(m, "route"))
		if route == "" {
			route = strings.TrimSpace(strField(m, "path"))
		}
		if route == "" {
			route = "/"
		}
		m["route"] = route
		m["path"] = route
		if _, ok := m["actionId"]; !ok {
			m["actionId"] = ""
		}
		if _, ok := m["name"]; !ok {
			m["name"] = ""
		}
		if m["params"] == nil {
			m["params"] = []any{}
		}
	}
	svc := map[string]any{
		"id":         id,
		"kind":       "exposedService",
		"name":       name,
		"protocol":   "rest",
		"address":    basePath,
		"basePath":   basePath,
		"auth":       map[string]any{"type": "none"},
		"operations": ops,
	}
	if in.FolderID != "" {
		svc["folderId"] = in.FolderID
	}
	upsertElement(doc, svc)
	return svc, nil
}
