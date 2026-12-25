package studio

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// MutateFlowGraphInput describes an incremental edit to an existing Studio flow graph.
type MutateFlowGraphInput struct {
	FlowID    string            `json:"flowId"`
	Action    string            `json:"action"` // insert_node | patch_node | move_node | remove_node | connect_edge | disconnect_edge | auto_layout
	Node      *FlowNodeInput    `json:"node,omitempty"`
	NodeID    string            `json:"nodeId,omitempty"`
	Name      *string           `json:"name,omitempty"`
	Props     map[string]string `json:"props,omitempty"`
	X         *float64          `json:"x,omitempty"`
	Y         *float64          `json:"y,omitempty"`
	Reconnect bool              `json:"reconnect,omitempty"`
	Edge      *FlowEdgeInput    `json:"edge,omitempty"`
	EdgeID    string            `json:"edgeId,omitempty"`
	From      string            `json:"from,omitempty"`
	Port      string            `json:"port,omitempty"`
	To        string            `json:"to,omitempty"`
	AfterID   string            `json:"afterId,omitempty"`
	AfterPort string            `json:"afterPort,omitempty"`
}

// MutateFlowGraph applies a single incremental graph mutation to a flow element while
// preserving all untouched node IDs, coordinates, properties, edges, and flow metadata.
// The updated graph is validated via ValidateFlowGraph before committing to doc.
func MutateFlowGraph(doc map[string]any, in MutateFlowGraphInput) (string, error) {
	if doc == nil {
		return "", ErrInvalidDocument
	}
	flowID := strings.TrimSpace(in.FlowID)
	if flowID == "" {
		return "", fmt.Errorf("%w: flowId is required", domain.ErrInvalidProject)
	}
	flowEl := findFlowElementByID(doc, flowID)
	if flowEl == nil {
		return "", fmt.Errorf("%w: flow %q", ErrElementNotFound, flowID)
	}
	flowKind := strField(flowEl, "kind")

	nodes := cloneMapSlice(sliceOfMaps(flowEl["nodes"]))
	edges := cloneMapSlice(sliceOfMaps(flowEl["edges"]))

	var affectedID string
	var err error

	switch strings.TrimSpace(in.Action) {
	case "insert_node":
		nodes, edges, affectedID, err = mutateFlowInsertNode(doc, flowEl, nodes, edges, in)
	case "patch_node":
		nodes, affectedID, err = mutateFlowPatchNode(doc, flowEl, nodes, in)
	case "move_node":
		nodes, affectedID, err = mutateFlowMoveNode(nodes, in)
	case "remove_node":
		nodes, edges, affectedID, err = mutateFlowRemoveNode(nodes, edges, in)
	case "connect_edge":
		edges, affectedID, err = mutateFlowConnectEdge(nodes, edges, in)
	case "disconnect_edge":
		edges, affectedID, err = mutateFlowDisconnectEdge(edges, in)
	case "auto_layout":
		nodes, affectedID = mutateFlowAutoLayout(nodes, edges, flowID)
	default:
		return "", fmt.Errorf("%w: unsupported flow mutation action %q", domain.ErrInvalidProject, in.Action)
	}
	if err != nil {
		return "", err
	}

	nodeInputs, edgeInputs := flowMapsToInputs(nodes, edges)
	if err := ValidateFlowGraph(flowKind, nodeInputs, edgeInputs); err != nil {
		return "", err
	}

	nodesOut := make([]any, len(nodes))
	for i, n := range nodes {
		nodesOut[i] = n
	}
	edgesOut := make([]any, len(edges))
	for i, e := range edges {
		edgesOut[i] = e
	}
	flowEl["nodes"] = nodesOut
	flowEl["edges"] = edgesOut
	return affectedID, nil
}

func findFlowElementByID(doc map[string]any, flowID string) map[string]any {
	raw, ok := doc["elements"].([]any)
	if !ok {
		return nil
	}
	for _, item := range raw {
		el, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if strField(el, "id") == flowID && slices.Contains(validFlowKinds, strField(el, "kind")) {
			return el
		}
	}
	return nil
}

func cloneMapSlice(src []map[string]any) []map[string]any {
	out := make([]map[string]any, len(src))
	for i, m := range src {
		out[i] = deepCloneMap(m)
	}
	return out
}

func deepCloneMap(src map[string]any) map[string]any {
	if src == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = deepCloneValue(v)
	}
	return out
}

func mutateFlowInsertNode(doc, flowEl map[string]any, nodes, edges []map[string]any, in MutateFlowGraphInput) ([]map[string]any, []map[string]any, string, error) {
	if in.Node == nil {
		return nil, nil, "", fmt.Errorf("%w: insert_node requires node", domain.ErrInvalidProject)
	}
	node := *in.Node
	node.ID = strings.TrimSpace(node.ID)
	if node.ID == "" {
		node.ID = uuid.NewString()
	}
	node.Type = strings.TrimSpace(node.Type)
	if node.Type == "assign" && len(node.Assignments) > 0 {
		resolveIn := UpsertFlowInput{
			Inputs:  sliceOfMaps(flowEl["inputs"]),
			Outputs: sliceOfMaps(flowEl["outputs"]),
			Locals:  sliceOfMaps(flowEl["locals"]),
			Nodes:   []FlowNodeInput{node},
		}
		if err := resolveFlowAssignments(doc, resolveIn); err != nil {
			return nil, nil, "", err
		}
	}
	props := make(map[string]any, len(node.Props))
	for k, v := range node.Props {
		props[k] = v
	}
	x, y := node.X, node.Y
	if in.X != nil {
		x = *in.X
	}
	if in.Y != nil {
		y = *in.Y
	}
	nodeMap := map[string]any{
		"id":          node.ID,
		"type":        node.Type,
		"name":        node.Name,
		"x":           x,
		"y":           y,
		"props":       props,
		"assignments": nonNilMaps(node.Assignments),
	}
	nodes = append(nodes, nodeMap)

	// Optional splice helper: insert right after (afterId, afterPort).
	afterID := strings.TrimSpace(in.AfterID)
	if afterID != "" {
		afterIdx := findNodeIndex(nodes, afterID)
		if afterIdx < 0 {
			return nil, nil, "", fmt.Errorf("%w: afterId node %q not found", ErrElementNotFound, afterID)
		}
		afterPort := defaultFlowPortForNode(flowMapToInput(nodes[afterIdx]), in.AfterPort)
		var oldTarget string
		replaced := false
		for _, e := range edges {
			if strField(e, "from") == afterID && strField(e, "port") == afterPort {
				oldTarget = strField(e, "to")
				if ports := FlowNodePorts(node); len(ports) != 1 {
					return nil, nil, "", fmt.Errorf("%w: afterId splice requires an inserted node with exactly one outgoing port; node %q has %d", domain.ErrInvalidProject, node.ID, len(ports))
				}
				e["to"] = node.ID
				replaced = true
				break
			}
		}
		if !replaced {
			edges = append(edges, map[string]any{
				"id":   uuid.NewString(),
				"from": afterID,
				"port": afterPort,
				"to":   node.ID,
			})
		}
		if oldTarget != "" {
			outPort := FlowNodePorts(node)[0]
			edges = append(edges, map[string]any{
				"id":   uuid.NewString(),
				"from": node.ID,
				"port": outPort,
				"to":   oldTarget,
			})
		}
	}

	return nodes, edges, node.ID, nil
}

func mutateFlowPatchNode(doc, flowEl map[string]any, nodes []map[string]any, in MutateFlowGraphInput) ([]map[string]any, string, error) {
	nodeID := strings.TrimSpace(in.NodeID)
	if nodeID == "" && in.Node != nil {
		nodeID = strings.TrimSpace(in.Node.ID)
	}
	idx := findNodeIndex(nodes, nodeID)
	if idx < 0 {
		return nil, "", fmt.Errorf("%w: nodeId %q", ErrElementNotFound, nodeID)
	}
	target := nodes[idx]

	if in.Name != nil {
		target["name"] = *in.Name
	} else if in.Node != nil && in.Node.Name != "" {
		target["name"] = in.Node.Name
	}
	if in.X != nil {
		target["x"] = *in.X
	}
	if in.Y != nil {
		target["y"] = *in.Y
	}
	mergeProps := in.Props
	if mergeProps == nil && in.Node != nil {
		mergeProps = in.Node.Props
	}
	if len(mergeProps) > 0 {
		props, _ := target["props"].(map[string]any)
		if props == nil {
			props = map[string]any{}
		}
		for k, v := range mergeProps {
			props[k] = v
		}
		target["props"] = props
	}
	if in.Node != nil && in.Node.Assignments != nil {
		nodeType := strField(target, "type")
		if nodeType == "assign" && len(in.Node.Assignments) > 0 {
			resolveIn := UpsertFlowInput{
				Inputs:  sliceOfMaps(flowEl["inputs"]),
				Outputs: sliceOfMaps(flowEl["outputs"]),
				Locals:  sliceOfMaps(flowEl["locals"]),
				Nodes: []FlowNodeInput{{
					ID:          nodeID,
					Type:        nodeType,
					Name:        strField(target, "name"),
					Assignments: in.Node.Assignments,
				}},
			}
			if err := resolveFlowAssignments(doc, resolveIn); err != nil {
				return nil, "", err
			}
		}
		target["assignments"] = nonNilMaps(in.Node.Assignments)
	}
	return nodes, nodeID, nil
}

func mutateFlowMoveNode(nodes []map[string]any, in MutateFlowGraphInput) ([]map[string]any, string, error) {
	nodeID := strings.TrimSpace(in.NodeID)
	idx := findNodeIndex(nodes, nodeID)
	if idx < 0 {
		return nil, "", fmt.Errorf("%w: nodeId %q", ErrElementNotFound, nodeID)
	}
	if in.X == nil && in.Y == nil {
		return nil, "", fmt.Errorf("%w: move_node requires x and/or y", domain.ErrInvalidProject)
	}
	if in.X != nil {
		nodes[idx]["x"] = *in.X
	}
	if in.Y != nil {
		nodes[idx]["y"] = *in.Y
	}
	return nodes, nodeID, nil
}

func mutateFlowRemoveNode(nodes, edges []map[string]any, in MutateFlowGraphInput) ([]map[string]any, []map[string]any, string, error) {
	nodeID := strings.TrimSpace(in.NodeID)
	idx := findNodeIndex(nodes, nodeID)
	if idx < 0 {
		return nil, nil, "", fmt.Errorf("%w: nodeId %q", ErrElementNotFound, nodeID)
	}
	nodes = append(nodes[:idx], nodes[idx+1:]...)

	var incoming, outgoing, kept []map[string]any
	for _, e := range edges {
		from := strField(e, "from")
		to := strField(e, "to")
		switch {
		case to == nodeID:
			incoming = append(incoming, e)
		case from == nodeID:
			outgoing = append(outgoing, e)
		default:
			kept = append(kept, e)
		}
	}
	if in.Reconnect && len(incoming) == 1 && len(outgoing) == 1 {
		stitched := deepCloneMap(incoming[0])
		stitched["to"] = strField(outgoing[0], "to")
		kept = append(kept, stitched)
	}
	return nodes, kept, nodeID, nil
}

func mutateFlowConnectEdge(nodes, edges []map[string]any, in MutateFlowGraphInput) ([]map[string]any, string, error) {
	var e FlowEdgeInput
	if in.Edge != nil {
		e = *in.Edge
	} else {
		e = FlowEdgeInput{ID: in.EdgeID, From: in.From, Port: in.Port, To: in.To}
	}
	eid := strings.TrimSpace(e.ID)
	if eid == "" {
		eid = uuid.NewString()
	}
	from := strings.TrimSpace(e.From)
	to := strings.TrimSpace(e.To)
	fromNode := FlowNodeInput{}
	if idx := findNodeIndex(nodes, from); idx >= 0 {
		fromNode = flowMapToInput(nodes[idx])
	}
	port := defaultFlowPortForNode(fromNode, e.Port)
	edges = append(edges, map[string]any{
		"id":   eid,
		"from": from,
		"port": port,
		"to":   to,
	})
	return edges, eid, nil
}

func mutateFlowDisconnectEdge(edges []map[string]any, in MutateFlowGraphInput) ([]map[string]any, string, error) {
	edgeID := strings.TrimSpace(in.EdgeID)
	from := strings.TrimSpace(in.From)
	port := strings.TrimSpace(in.Port)
	to := strings.TrimSpace(in.To)
	if in.Edge != nil {
		if edgeID == "" {
			edgeID = strings.TrimSpace(in.Edge.ID)
		}
		if from == "" {
			from = strings.TrimSpace(in.Edge.From)
		}
		if port == "" {
			port = strings.TrimSpace(in.Edge.Port)
		}
		if to == "" {
			to = strings.TrimSpace(in.Edge.To)
		}
	}
	if edgeID == "" && (from == "" || to == "") {
		return nil, "", fmt.Errorf("%w: disconnect_edge requires edgeId or from+to", domain.ErrInvalidProject)
	}
	var kept []map[string]any
	removedID := ""
	for _, e := range edges {
		id := strField(e, "id")
		match := false
		if edgeID != "" {
			match = id == edgeID
		} else {
			match = strField(e, "from") == from && strField(e, "to") == to && (port == "" || strField(e, "port") == port)
		}
		if match && removedID == "" {
			removedID = id
			continue
		}
		kept = append(kept, e)
	}
	if removedID == "" {
		return nil, "", fmt.Errorf("%w: matching flow edge not found", ErrElementNotFound)
	}
	return kept, removedID, nil
}

func mutateFlowAutoLayout(nodes, edges []map[string]any, flowID string) ([]map[string]any, string) {
	nodeInputs, edgeInputs := flowMapsToInputs(nodes, edges)
	for i := range nodeInputs {
		nodeInputs[i].X = 0
		nodeInputs[i].Y = 0
	}
	laidOut := autoLayoutFlowNodes(nodeInputs, edgeInputs)
	for i, n := range laidOut {
		nodes[i]["x"] = n.X
		nodes[i]["y"] = n.Y
	}
	return nodes, flowID
}

func findNodeIndex(nodes []map[string]any, id string) int {
	for i, n := range nodes {
		if strField(n, "id") == id {
			return i
		}
	}
	return -1
}

func flowMapsToInputs(nodes, edges []map[string]any) ([]FlowNodeInput, []FlowEdgeInput) {
	nodeInputs := make([]FlowNodeInput, len(nodes))
	for i, n := range nodes {
		nodeInputs[i] = flowMapToInput(n)
	}
	edgeInputs := make([]FlowEdgeInput, len(edges))
	for i, e := range edges {
		edgeInputs[i] = FlowEdgeInput{
			ID:   strField(e, "id"),
			From: strField(e, "from"),
			Port: strField(e, "port"),
			To:   strField(e, "to"),
		}
	}
	return nodeInputs, edgeInputs
}

func flowMapToInput(node map[string]any) FlowNodeInput {
	return FlowNodeInput{
		ID:    strField(node, "id"),
		Type:  strField(node, "type"),
		Name:  strField(node, "name"),
		X:     flowFloatField(node, "x"),
		Y:     flowFloatField(node, "y"),
		Props: extractStringMap(node["props"]),
	}
}
