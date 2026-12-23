package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// FlowGraphValidationError identifies the exact graph field that violates a
// flow contract. Pointer is relative to the flow element.
type FlowGraphValidationError struct {
	Code    string
	Pointer string
	Detail  string
}

func (e *FlowGraphValidationError) Error() string {
	return fmt.Sprintf("%s at %s: %s", e.Code, e.Pointer, e.Detail)
}

func (e *FlowGraphValidationError) Unwrap() error {
	return domain.ErrInvalidProject
}

func flowGraphError(code, pointer, detail string) error {
	return &FlowGraphValidationError{Code: code, Pointer: pointer, Detail: detail}
}

// ValidateFlowGraph checks that all nodes and edges in a flow conform to the
// canonical Studio flow node catalog (backend/internal/studio/flow_catalog.go).
func ValidateFlowGraph(kind string, nodes []FlowNodeInput, edges []FlowEdgeInput) error {
	flowKind := strings.TrimSpace(kind)
	if !slices.Contains(validFlowKinds, flowKind) {
		return flowGraphError("invalid_flow_kind", "/kind", fmt.Sprintf("invalid flow kind %q (expected one of: %s)", flowKind, strings.Join(validFlowKinds, ", ")))
	}

	nodeInputs := make(map[string]FlowNodeInput, len(nodes))
	for i, n := range nodes {
		id := strings.TrimSpace(n.ID)
		if id == "" {
			return flowGraphError("missing_flow_node_id", fmt.Sprintf("/nodes/%d/id", i), "flow node is missing required field id")
		}
		if _, dup := nodeInputs[id]; dup {
			return flowGraphError("duplicate_flow_node_id", fmt.Sprintf("/nodes/%d/id", i), fmt.Sprintf("duplicate flow nodeId %q", id))
		}
		nodeType := strings.TrimSpace(n.Type)
		if nodeType == "" {
			return flowGraphError("missing_flow_node_type", fmt.Sprintf("/nodes/%d/type", i), fmt.Sprintf("flow nodeId %q is missing required field type", id))
		}
		def, ok := LookupFlowNodeDef(nodeType)
		if !ok {
			if replacements, isLegacy := LegacyFlowNodeAliases[nodeType]; isLegacy && len(replacements) > 0 {
				return flowGraphError("unknown_flow_node_type", fmt.Sprintf("/nodes/%d/type", i), fmt.Sprintf("unknown flow node type %q on nodeId %q (legacy alias removed; use %s)", nodeType, id, strings.Join(replacements, " or ")))
			}
			return flowGraphError("unknown_flow_node_type", fmt.Sprintf("/nodes/%d/type", i), fmt.Sprintf("unknown flow node type %q on nodeId %q", nodeType, id))
		}
		if !slices.Contains(def.Layers, flowKind) {
			return flowGraphError("invalid_flow_layer", fmt.Sprintf("/nodes/%d/type", i), fmt.Sprintf("flow node type %q on nodeId %q is not allowed in %s flows (allowed: %s)", nodeType, id, flowKind, strings.Join(def.Layers, ", ")))
		}
		nodeInputs[id] = n
	}

	seenEdgeIDs := make(map[string]int, len(edges))
	seenOutPorts := make(map[string]string, len(edges))
	for i, e := range edges {
		edgeLabel := strings.TrimSpace(e.ID)
		if edgeLabel == "" {
			edgeLabel = fmt.Sprintf("edges[%d]", i)
		} else if prev, exists := seenEdgeIDs[edgeLabel]; exists {
			return flowGraphError("duplicate_flow_edge_id", fmt.Sprintf("/edges/%d/id", i), fmt.Sprintf("duplicate flow edge id %q (first used at edges[%d])", edgeLabel, prev))
		} else {
			seenEdgeIDs[edgeLabel] = i
		}
		from := strings.TrimSpace(e.From)
		to := strings.TrimSpace(e.To)
		fromNode, fromOK := nodeInputs[from]
		if !fromOK {
			return flowGraphError("dangling_flow_edge", fmt.Sprintf("/edges/%d/from", i), fmt.Sprintf("flow edge %q field \"from\" references missing nodeId %q", edgeLabel, from))
		}
		toNode, toOK := nodeInputs[to]
		if !toOK {
			return flowGraphError("dangling_flow_edge", fmt.Sprintf("/edges/%d/to", i), fmt.Sprintf("flow edge %q field \"to\" references missing nodeId %q", edgeLabel, to))
		}
		if from == to {
			return flowGraphError("flow_self_loop", fmt.Sprintf("/edges/%d", i), fmt.Sprintf("flow edge %q creates a self-loop on nodeId %q", edgeLabel, from))
		}
		toDef, _ := LookupFlowNodeDef(toNode.Type)
		if !toDef.HasInput {
			return flowGraphError("invalid_flow_edge_target", fmt.Sprintf("/edges/%d/to", i), fmt.Sprintf("flow edge %q field \"to\" cannot target nodeId %q (type %q has no input port)", edgeLabel, to, toDef.ID))
		}
		port := defaultFlowPortForNode(fromNode, e.Port)
		ports := FlowNodePorts(fromNode)
		if !slices.Contains(ports, port) {
			if len(ports) == 0 {
				return flowGraphError("invalid_edge_port", fmt.Sprintf("/edges/%d/port", i), fmt.Sprintf("flow edge %q field \"port\" %q is invalid: nodeId %q (type %q) has no outgoing ports", edgeLabel, e.Port, from, fromNode.Type))
			}
			return flowGraphError("invalid_edge_port", fmt.Sprintf("/edges/%d/port", i), fmt.Sprintf("flow edge %q field \"port\" %q is invalid for nodeId %q (type %q; expected one of: %s)", edgeLabel, e.Port, from, fromNode.Type, strings.Join(ports, ", ")))
		}
		portKey := from + "\x00" + port
		if prevEdge, exists := seenOutPorts[portKey]; exists {
			return flowGraphError("duplicate_flow_out_port", fmt.Sprintf("/edges/%d/port", i), fmt.Sprintf("duplicate outgoing flow edge from nodeId %q on port %q (edges %q and %q)", from, port, prevEdge, edgeLabel))
		}
		seenOutPorts[portKey] = edgeLabel
	}
	return nil
}

// FlowNodePorts returns the outgoing ports Studio exposes for a node, including
// properties that make the available ports dynamic.
func FlowNodePorts(node FlowNodeInput) []string {
	nodeType := strings.TrimSpace(node.Type)
	def, ok := LookupFlowNodeDef(nodeType)
	if !ok {
		return nil
	}
	switch nodeType {
	case "switch":
		ports := make([]string, 0)
		var cases []map[string]any
		if json.Unmarshal([]byte(node.Props["cases"]), &cases) == nil {
			for _, item := range cases {
				id, idOK := item["id"].(string)
				_, conditionOK := item["condition"].(string)
				if idOK && id != "" && conditionOK {
					ports = append(ports, "case:"+id)
				}
			}
		}
		return append(ports, "otherwise")
	case "wait":
		if node.Props["mode"] == "event" {
			return []string{"received", "timeout"}
		}
	case "humanApproval":
		ports := []string{"approved", "rejected"}
		if node.Props["useTimeout"] == "true" {
			ports = append(ports, "timeout")
		}
		return ports
	}
	return slices.Clone(def.Ports)
}

func defaultFlowPortForNode(node FlowNodeInput, port string) string {
	p := strings.TrimSpace(port)
	if p != "" {
		return p
	}
	ports := FlowNodePorts(node)
	if len(ports) == 1 {
		return ports[0]
	}
	return ""
}

// validateFlowGraphDocument converts the graph validator's targeted error into
// a project diagnostic with a pointer rooted at the flow element.
func validateFlowGraphDocument(flow map[string]any, elementPointer string) []Diagnostic {
	nodes, edges := flowMapsToInputs(sliceOfMaps(flow["nodes"]), sliceOfMaps(flow["edges"]))
	if err := ValidateFlowGraph(strField(flow, "kind"), nodes, edges); err != nil {
		var graphErr *FlowGraphValidationError
		if errors.As(err, &graphErr) {
			return []Diagnostic{{
				Severity: "error",
				Pointer:  elementPointer + graphErr.Pointer,
				Code:     graphErr.Code,
				Detail:   graphErr.Detail,
				Hint:     "Correct the flow node or edge field identified by the pointer, then retry the save.",
			}}
		}
		return []Diagnostic{{
			Severity: "error",
			Pointer:  elementPointer,
			Code:     "invalid_flow_graph",
			Detail:   err.Error(),
			Hint:     "Correct the flow graph, then retry the save.",
		}}
	}
	return nil
}
