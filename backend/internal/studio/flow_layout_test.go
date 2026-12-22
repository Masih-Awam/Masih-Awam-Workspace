package studio

import "testing"

func TestValidateFlowLayoutDetectsOverlapOcclusionAndCrossing(t *testing.T) {
	el := map[string]any{
		"name": "BrokenFlow",
		"nodes": []any{
			map[string]any{"id": "n1", "type": "start", "name": "Start", "x": 240.0, "y": 40.0},
			map[string]any{"id": "if1", "type": "if", "name": "Check1", "x": 240.0, "y": 144.0},
			map[string]any{"id": "a1", "type": "assign", "name": "Left", "x": 72.0, "y": 288.0},
			map[string]any{"id": "a2", "type": "assign", "name": "Right", "x": 240.0, "y": 288.0},
			map[string]any{"id": "overlap", "type": "assign", "name": "Overlap", "x": 240.0, "y": 288.0},
			map[string]any{"id": "end", "type": "end", "name": "End", "x": 240.0, "y": 432.0},
		},
		"edges": []any{
			map[string]any{"id": "e1", "from": "n1", "to": "if1", "port": "out"},
			map[string]any{"id": "e2", "from": "if1", "to": "a2", "port": "true"},
			map[string]any{"id": "e3", "from": "if1", "to": "a1", "port": "false"},
			map[string]any{"id": "e4", "from": "a1", "to": "end", "port": "out"},
			map[string]any{"id": "e5", "from": "a2", "to": "end", "port": "out"},
		},
	}

	diags := validateFlowLayout(el, "/elements/0")
	codes := make(map[string]bool)
	for _, d := range diags {
		codes[d.Code] = true
	}
	if !codes["flow_node_overlap"] {
		t.Fatalf("expected flow_node_overlap warning, got %+v", diags)
	}
	if !codes["flow_edge_crossing"] {
		t.Fatalf("expected flow_edge_crossing warning, got %+v", diags)
	}
}

func TestAutoLayoutFlowNodesProducesZeroLayoutWarnings(t *testing.T) {
	nodes := []FlowNodeInput{
		{ID: "n1", Type: "start", Name: "Start"},
		{ID: "if1", Type: "if", Name: "Step 1?"},
		{ID: "run2", Type: "runClientAction", Name: "Go Level 2"},
		{ID: "end2", Type: "end", Name: "End"},
		{ID: "if2", Type: "if", Name: "Step 2?"},
		{ID: "run3", Type: "runClientAction", Name: "Go Level 3"},
		{ID: "end3", Type: "end", Name: "End"},
		{ID: "toast", Type: "feedbackMessage", Name: "Toast Max"},
		{ID: "endMax", Type: "end", Name: "End"},
	}
	edges := []FlowEdgeInput{
		{ID: "e1", From: "n1", To: "if1", Port: "out"},
		{ID: "e2", From: "if1", To: "run2", Port: "true"},
		{ID: "e3", From: "run2", To: "end2", Port: "out"},
		{ID: "e4", From: "if1", To: "if2", Port: "false"},
		{ID: "e5", From: "if2", To: "run3", Port: "true"},
		{ID: "e6", From: "run3", To: "end3", Port: "out"},
		{ID: "e7", From: "if2", To: "toast", Port: "false"},
		{ID: "e8", From: "toast", To: "endMax", Port: "out"},
	}

	laid := autoLayoutFlowNodes(nodes, edges)
	rawNodes := make([]any, 0, len(laid))
	for _, n := range laid {
		rawNodes = append(rawNodes, map[string]any{
			"id": n.ID, "type": n.Type, "name": n.Name, "x": n.X, "y": n.Y,
		})
	}
	rawEdges := make([]any, 0, len(edges))
	for _, e := range edges {
		rawEdges = append(rawEdges, map[string]any{
			"id": e.ID, "from": e.From, "to": e.To, "port": e.Port,
		})
	}
	diags := validateFlowLayout(map[string]any{
		"name":  "NextLevel",
		"nodes": rawNodes,
		"edges": rawEdges,
	}, "/elements/0")
	if len(diags) != 0 {
		t.Fatalf("expected 0 flow layout warnings after autoLayoutFlowNodes, got %+v", diags)
	}
}
