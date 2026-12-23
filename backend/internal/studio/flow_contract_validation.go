package studio

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// defaultFlowPort returns the normalized outgoing port for nodeType.
// Empty ports default only when the node type defines exactly one canonical output port.
func defaultFlowPort(nodeType, port string) string {
	p := strings.TrimSpace(port)
	if p != "" {
		return p
	}
	def, ok := LookupFlowNodeDef(nodeType)
	if !ok || len(def.Ports) != 1 {
		return ""
	}
	return def.Ports[0]
}

// ValidateFlowGraph checks that all nodes and edges in a flow conform to the
// canonical Studio flow node catalog (backend/internal/studio/flow_catalog.go).
func ValidateFlowGraph(kind string, nodes []FlowNodeInput, edges []FlowEdgeInput) error {
	flowKind := strings.TrimSpace(kind)
	if !slices.Contains(validFlowKinds, flowKind) {
		return fmt.Errorf("%w: invalid flow kind %q (expected one of: %s)", domain.ErrInvalidProject, flowKind, strings.Join(validFlowKinds, ", "))
	}

	nodeDefs := make(map[string]FlowNodeDef, len(nodes))
	for i, n := range nodes {
		id := strings.TrimSpace(n.ID)
		if id == "" {
			return fmt.Errorf("%w: flow node at index %d is missing required field id", domain.ErrInvalidProject, i)
		}
		if _, dup := nodeDefs[id]; dup {
			return fmt.Errorf("%w: duplicate flow nodeId %q", domain.ErrInvalidProject, id)
		}
		nodeType := strings.TrimSpace(n.Type)
		if nodeType == "" {
			return fmt.Errorf("%w: flow nodeId %q is missing required field type", domain.ErrInvalidProject, id)
		}
		def, ok := LookupFlowNodeDef(nodeType)
		if !ok {
			if replacements, isLegacy := LegacyFlowNodeAliases[nodeType]; isLegacy && len(replacements) > 0 {
				return fmt.Errorf("%w: unknown flow node type %q on nodeId %q (legacy alias removed; use %s)", domain.ErrInvalidProject, nodeType, id, strings.Join(replacements, " or "))
			}
			return fmt.Errorf("%w: unknown flow node type %q on nodeId %q", domain.ErrInvalidProject, nodeType, id)
		}
		if !slices.Contains(def.Layers, flowKind) {
			return fmt.Errorf("%w: flow node type %q on nodeId %q is not allowed in %s flows (allowed: %s)", domain.ErrInvalidProject, nodeType, id, flowKind, strings.Join(def.Layers, ", "))
		}
		nodeDefs[id] = def
	}

	seenOutPorts := make(map[string]string, len(edges))
	for i, e := range edges {
		edgeLabel := strings.TrimSpace(e.ID)
		if edgeLabel == "" {
			edgeLabel = fmt.Sprintf("edges[%d]", i)
		}
		from := strings.TrimSpace(e.From)
		to := strings.TrimSpace(e.To)
		fromDef, fromOK := nodeDefs[from]
		if !fromOK {
			return fmt.Errorf("%w: flow edge %q field \"from\" references missing nodeId %q", domain.ErrInvalidProject, edgeLabel, from)
		}
		toDef, toOK := nodeDefs[to]
		if !toOK {
			return fmt.Errorf("%w: flow edge %q field \"to\" references missing nodeId %q", domain.ErrInvalidProject, edgeLabel, to)
		}
		if from == to {
			return fmt.Errorf("%w: flow edge %q creates a self-loop on nodeId %q", domain.ErrInvalidProject, edgeLabel, from)
		}
		if !toDef.HasInput {
			return fmt.Errorf("%w: flow edge %q field \"to\" cannot target nodeId %q (type %q has no input port)", domain.ErrInvalidProject, edgeLabel, to, toDef.ID)
		}
		port := defaultFlowPort(fromDef.ID, e.Port)
		if !IsValidFlowNodePort(fromDef.ID, port) {
			if len(fromDef.Ports) == 0 {
				return fmt.Errorf("%w: flow edge %q field \"port\" %q is invalid: nodeId %q (type %q) has no outgoing ports", domain.ErrInvalidProject, edgeLabel, e.Port, from, fromDef.ID)
			}
			return fmt.Errorf("%w: flow edge %q field \"port\" %q is invalid for nodeId %q (type %q; expected one of: %s)", domain.ErrInvalidProject, edgeLabel, e.Port, from, fromDef.ID, strings.Join(fromDef.Ports, ", "))
		}
		portKey := from + "\x00" + port
		if prevEdge, exists := seenOutPorts[portKey]; exists {
			return fmt.Errorf("%w: duplicate outgoing flow edge from nodeId %q on port %q (edges %q and %q)", domain.ErrInvalidProject, from, port, prevEdge, edgeLabel)
		}
		seenOutPorts[portKey] = edgeLabel
	}
	return nil
}
