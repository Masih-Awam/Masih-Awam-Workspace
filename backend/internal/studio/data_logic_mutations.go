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

// UpsertTimerInput creates or updates a scheduled timer element (LC-20).
type UpsertTimerInput struct {
	ID             string `json:"id,omitempty"`
	Name           string `json:"name"`
	FolderID       string `json:"folderId,omitempty"`
	ActionID       string `json:"actionId,omitempty"`
	Schedule       string `json:"schedule,omitempty"` // "whenPublished" | "daily" | "cron"
	Time           string `json:"time,omitempty"`
	Cron           string `json:"cron,omitempty"`
	TimeoutMinutes *int   `json:"timeoutMinutes,omitempty"`
}

// UpsertExternalServiceInput creates or updates an external service integration element (LC-22).
type UpsertExternalServiceInput struct {
	ID         string           `json:"id,omitempty"`
	Name       string           `json:"name"`
	Protocol   string           `json:"protocol,omitempty"` // rest | grpc | mcp | httpStream | websocket | mqtt | amqp
	Address    string           `json:"address"`
	FolderID   string           `json:"folderId,omitempty"`
	TLS        map[string]any   `json:"tls,omitempty"`
	Auth       map[string]any   `json:"auth,omitempty"`
	Headers    []map[string]any `json:"headers,omitempty"`
	Cookies    []map[string]any `json:"cookies,omitempty"`
	Operations []map[string]any `json:"operations,omitempty"`
}

var (
	validVariableKinds    = []string{"siteProperty", "serverVariable", "clientVariable", "sessionVariable"}
	validFlowKinds        = []string{"serverAction", "repositoryAction", "clientAction", "workflow", "externalService"}
	validTimerSchedules   = []string{"whenPublished", "daily", "cron"}
	validServiceProtocols = []string{"rest", "grpc", "mcp", "httpStream", "websocket", "mqtt", "amqp"}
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
	if !slices.Contains(validFlowKinds, in.Kind) {
		return nil, domain.ErrInvalidProject
	}
	id := strings.TrimSpace(in.ID)
	var existing map[string]any
	if id != "" {
		existing = elementByID(doc, id)
		if existing != nil && strField(existing, "kind") != in.Kind {
			return nil, fmt.Errorf("%w: element id %q belongs to %s, not %s", domain.ErrInvalidProject, id, strField(existing, "kind"), in.Kind)
		}
	}
	nodesOmitted := in.Nodes == nil
	edgesOmitted := in.Edges == nil
	name := strings.TrimSpace(in.Name)
	if name == "" && existing != nil {
		name = strField(existing, "name")
	}
	if name == "" {
		return nil, fmt.Errorf("%w: flow name is required", domain.ErrInvalidProject)
	}
	if in.Nodes == nil && existing != nil {
		in.Nodes, _ = flowMapsToInputs(sliceOfMaps(existing["nodes"]), nil)
	}
	if in.Edges == nil && existing != nil {
		_, in.Edges = flowMapsToInputs(nil, sliceOfMaps(existing["edges"]))
	}
	if in.Inputs == nil && existing != nil {
		in.Inputs = cloneMapSlice(sliceOfMaps(existing["inputs"]))
	}
	if in.Outputs == nil && existing != nil {
		in.Outputs = cloneMapSlice(sliceOfMaps(existing["outputs"]))
	}
	if in.Locals == nil && existing != nil {
		in.Locals = cloneMapSlice(sliceOfMaps(existing["locals"]))
	}
	if err := ValidateFlowGraph(in.Kind, in.Nodes, in.Edges); err != nil {
		return nil, err
	}
	nodesByID := make(map[string]FlowNodeInput, len(in.Nodes))
	for _, n := range in.Nodes {
		nodesByID[strings.TrimSpace(n.ID)] = n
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
		from := strings.TrimSpace(e.From)
		to := strings.TrimSpace(e.To)
		port := defaultFlowPortForNode(nodesByID[from], e.Port)
		edgesOut = append(edgesOut, map[string]any{
			"id":   eid,
			"from": from,
			"port": port,
			"to":   to,
		})
	}

	if id == "" {
		id = uuid.NewString()
	}
	flow := cloneMap(existing)
	if existing == nil {
		flow = map[string]any{}
	}
	flow["id"] = id
	flow["kind"] = in.Kind
	flow["name"] = name
	flow["inputs"] = nonNilMaps(in.Inputs)
	flow["outputs"] = nonNilMaps(in.Outputs)
	flow["locals"] = nonNilMaps(in.Locals)
	flow["nodes"] = nodesOut
	flow["edges"] = edgesOut
	if existing != nil && nodesOmitted {
		flow["nodes"] = cloneAnySliceValue(existing["nodes"])
	}
	if existing != nil && edgesOmitted {
		flow["edges"] = cloneAnySliceValue(existing["edges"])
	}
	if in.Kind == "externalService" {
		if _, ok := flow["protocol"]; !ok {
			flow["protocol"] = "rest"
		}
		if _, ok := flow["tls"]; !ok {
			flow["tls"] = defaultServiceTLS()
		}
		if _, ok := flow["auth"]; !ok {
			flow["auth"] = defaultServiceAuth()
		}
		if _, ok := flow["headers"]; !ok {
			flow["headers"] = []any{}
		}
		if _, ok := flow["cookies"]; !ok {
			flow["cookies"] = []any{}
		}
		if _, ok := flow["address"]; !ok {
			flow["address"] = "https://"
		}
		if _, ok := flow["operations"]; !ok {
			flow["operations"] = []any{}
		}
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

// UpsertTimer creates or replaces a scheduled timer element (LC-20).
func UpsertTimer(doc map[string]any, in UpsertTimerInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: timer name is required", domain.ErrInvalidProject)
	}
	schedule := strings.TrimSpace(in.Schedule)
	if schedule == "" {
		schedule = "daily"
	}
	if !slices.Contains(validTimerSchedules, schedule) {
		return nil, fmt.Errorf("%w: invalid timer schedule %q (expected one of: %s)", domain.ErrInvalidProject, schedule, strings.Join(validTimerSchedules, ", "))
	}
	timeout := 5
	if in.TimeoutMinutes != nil {
		if *in.TimeoutMinutes <= 0 {
			return nil, fmt.Errorf("%w: timer timeoutMinutes must be > 0", domain.ErrInvalidProject)
		}
		timeout = *in.TimeoutMinutes
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	timer := map[string]any{
		"id":             id,
		"kind":           "timer",
		"name":           name,
		"actionId":       strings.TrimSpace(in.ActionID),
		"schedule":       schedule,
		"time":           strings.TrimSpace(in.Time),
		"cron":           strings.TrimSpace(in.Cron),
		"timeoutMinutes": timeout,
	}
	if in.FolderID != "" {
		timer["folderId"] = in.FolderID
	}
	upsertElement(doc, timer)
	return timer, nil
}

// UpsertExternalService creates or replaces an external service element (LC-22).
func UpsertExternalService(doc map[string]any, in UpsertExternalServiceInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	id := strings.TrimSpace(in.ID)
	var existing map[string]any
	if id != "" {
		existing = elementByID(doc, id)
		if existing != nil && strField(existing, "kind") != "externalService" {
			return nil, fmt.Errorf("%w: element id %q belongs to %s, not externalService", domain.ErrInvalidProject, id, strField(existing, "kind"))
		}
	}
	name := strings.TrimSpace(in.Name)
	if name == "" && existing != nil {
		name = strField(existing, "name")
	}
	address := strings.TrimSpace(in.Address)
	if address == "" && existing != nil {
		address = strField(existing, "address")
	}
	if name == "" {
		return nil, fmt.Errorf("%w: externalService name is required", domain.ErrInvalidProject)
	}
	if address == "" {
		return nil, fmt.Errorf("%w: externalService address is required", domain.ErrInvalidProject)
	}
	protocol := strings.TrimSpace(in.Protocol)
	if protocol == "" && existing != nil {
		protocol = strField(existing, "protocol")
	}
	if protocol == "" {
		protocol = "rest"
	}
	if !slices.Contains(validServiceProtocols, protocol) {
		return nil, fmt.Errorf("%w: invalid externalService protocol %q (expected one of: %s)", domain.ErrInvalidProject, protocol, strings.Join(validServiceProtocols, ", "))
	}
	if id == "" {
		id = uuid.NewString()
	}
	var ops []any
	if in.Operations != nil {
		ops = nonNilMaps(in.Operations)
		for _, raw := range ops {
			m, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if strField(m, "id") == "" {
				m["id"] = uuid.NewString()
			}
			if m["params"] == nil {
				m["params"] = []any{}
			}
		}
	} else if existing != nil {
		ops = cloneAnySliceValue(existing["operations"])
	} else {
		ops = []any{}
	}
	tlsCfg := in.TLS
	if tlsCfg == nil && existing != nil {
		tlsCfg, _ = existing["tls"].(map[string]any)
	}
	if tlsCfg == nil {
		tlsCfg = defaultServiceTLS()
	} else {
		tlsCfg = cloneMap(tlsCfg)
		if existing == nil {
			tlsCfg = mergeServiceDefaults(defaultServiceTLS(), tlsCfg)
		}
	}
	authCfg := in.Auth
	if authCfg == nil && existing != nil {
		authCfg, _ = existing["auth"].(map[string]any)
	}
	if authCfg == nil {
		authCfg = defaultServiceAuth()
	} else {
		authCfg = cloneMap(authCfg)
		if existing == nil {
			authCfg = mergeServiceDefaults(defaultServiceAuth(), authCfg)
		}
	}
	svc := cloneMap(existing)
	if existing == nil {
		svc = map[string]any{}
	}
	svc["id"] = id
	svc["kind"] = "externalService"
	svc["name"] = name
	svc["protocol"] = protocol
	svc["address"] = address
	svc["tls"] = tlsCfg
	svc["auth"] = authCfg
	if in.Headers != nil {
		svc["headers"] = nonNilMaps(in.Headers)
	} else if existing == nil {
		svc["headers"] = []any{}
	}
	if in.Cookies != nil {
		svc["cookies"] = nonNilMaps(in.Cookies)
	} else if existing == nil {
		svc["cookies"] = []any{}
	}
	svc["operations"] = ops
	if in.FolderID != "" {
		svc["folderId"] = in.FolderID
	}
	if existing == nil {
		svc["inputs"] = []any{}
		svc["outputs"] = []any{}
		svc["locals"] = []any{}
		svc["nodes"] = []any{}
		svc["edges"] = []any{}
	}
	upsertElement(doc, svc)
	return svc, nil
}

func elementByID(doc map[string]any, id string) map[string]any {
	for _, el := range sliceOfMaps(doc["elements"]) {
		if strField(el, "id") == id {
			return el
		}
	}
	return nil
}

func cloneAnySliceValue(value any) []any {
	if items, ok := value.([]any); ok {
		return cloneAnySlice(items)
	}
	if items, ok := value.([]map[string]any); ok {
		return toAnySlice(cloneMapSlice(items))
	}
	return []any{}
}

func defaultServiceTLS() map[string]any {
	return map[string]any{"mode": "tls", "files": map[string]any{}}
}

func defaultServiceAuth() map[string]any {
	return map[string]any{
		"type":     "none",
		"secrets":  map[string]any{},
		"keyName":  "",
		"keyIn":    "header",
		"tokenUrl": "",
		"scope":    "",
	}
}

func mergeServiceDefaults(defaults, supplied map[string]any) map[string]any {
	merged := cloneMap(defaults)
	for key, value := range supplied {
		merged[key] = deepCloneValue(value)
	}
	return merged
}
