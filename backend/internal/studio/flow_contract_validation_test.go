package studio

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestValidateFlowGraphValid(t *testing.T) {
	nodes := []FlowNodeInput{
		{ID: "start", Type: "start", Name: "Start"},
		{ID: "role", Type: "checkRole", Name: "IsAdmin"},
		{ID: "later", Type: "runLater", Name: "RetryJob"},
		{ID: "end-denied", Type: "end", Name: "Denied"},
		{ID: "end-ok", Type: "end", Name: "OK"},
		{ID: "end-ex", Type: "end", Name: "Exhausted"},
	}
	edges := []FlowEdgeInput{
		{ID: "e1", From: "start", To: "role"},
		{ID: "e2", From: "role", Port: "denied", To: "end-denied"},
		{ID: "e3", From: "role", Port: "granted", To: "later"},
		{ID: "e4", From: "later", Port: "scheduled", To: "end-ok"},
		{ID: "e5", From: "later", Port: "exhausted", To: "end-ex"},
	}
	if err := ValidateFlowGraph("serverAction", nodes, edges); err != nil {
		t.Fatalf("expected valid graph, got %v", err)
	}
}

func TestValidateFlowGraphNegativeCases(t *testing.T) {
	cases := []struct {
		name    string
		kind    string
		nodes   []FlowNodeInput
		edges   []FlowEdgeInput
		wantSub string
	}{
		{
			name:    "invalid flow kind",
			kind:    "unknownKind",
			nodes:   []FlowNodeInput{{ID: "n1", Type: "start"}},
			wantSub: "invalid flow kind",
		},
		{
			name:    "missing node id",
			kind:    "serverAction",
			nodes:   []FlowNodeInput{{ID: "", Type: "start"}},
			wantSub: "missing required field id",
		},
		{
			name: "duplicate node id",
			kind: "serverAction",
			nodes: []FlowNodeInput{
				{ID: "dup", Type: "start"},
				{ID: "dup", Type: "end"},
			},
			wantSub: "duplicate flow nodeId",
		},
		{
			name:    "unknown node type with legacy alias hint",
			kind:    "serverAction",
			nodes:   []FlowNodeInput{{ID: "n1", Type: "httpRequest"}},
			wantSub: "callExternalService",
		},
		{
			name:    "node type disallowed in layer",
			kind:    "clientAction",
			nodes:   []FlowNodeInput{{ID: "n1", Type: "checkRole"}},
			wantSub: "not allowed in clientAction",
		},
		{
			name:    "missing edge from endpoint",
			kind:    "serverAction",
			nodes:   []FlowNodeInput{{ID: "n2", Type: "end"}},
			edges:   []FlowEdgeInput{{ID: "e1", From: "missing", To: "n2"}},
			wantSub: `field "from" references missing nodeId`,
		},
		{
			name:    "missing edge to endpoint",
			kind:    "serverAction",
			nodes:   []FlowNodeInput{{ID: "n1", Type: "start"}},
			edges:   []FlowEdgeInput{{ID: "e1", From: "n1", To: "missing"}},
			wantSub: `field "to" references missing nodeId`,
		},
		{
			name:    "self-loop rejected",
			kind:    "serverAction",
			nodes:   []FlowNodeInput{{ID: "a", Type: "assign"}},
			edges:   []FlowEdgeInput{{ID: "e1", From: "a", Port: "out", To: "a"}},
			wantSub: "self-loop",
		},
		{
			name: "target has no input port (start)",
			kind: "serverAction",
			nodes: []FlowNodeInput{
				{ID: "n1", Type: "assign"},
				{ID: "s", Type: "start"},
			},
			edges:   []FlowEdgeInput{{ID: "e1", From: "n1", Port: "out", To: "s"}},
			wantSub: "has no input port",
		},
		{
			name: "invalid source port for checkRole",
			kind: "serverAction",
			nodes: []FlowNodeInput{
				{ID: "r", Type: "checkRole"},
				{ID: "e", Type: "end"},
			},
			edges:   []FlowEdgeInput{{ID: "e1", From: "r", Port: "true", To: "e"}},
			wantSub: "denied, granted",
		},
		{
			name: "empty source port on branching node rejected",
			kind: "serverAction",
			nodes: []FlowNodeInput{
				{ID: "i", Type: "if"},
				{ID: "e", Type: "end"},
			},
			edges:   []FlowEdgeInput{{ID: "e1", From: "i", Port: "", To: "e"}},
			wantSub: "true, false",
		},
		{
			name: "outgoing edge from terminal node rejected",
			kind: "serverAction",
			nodes: []FlowNodeInput{
				{ID: "e1", Type: "end"},
				{ID: "e2", Type: "end"},
			},
			edges:   []FlowEdgeInput{{ID: "ed", From: "e1", Port: "out", To: "e2"}},
			wantSub: "has no outgoing ports",
		},
		{
			name: "duplicate (from, port) outgoing edges rejected",
			kind: "serverAction",
			nodes: []FlowNodeInput{
				{ID: "s", Type: "start"},
				{ID: "e1", Type: "end"},
				{ID: "e2", Type: "end"},
			},
			edges: []FlowEdgeInput{
				{ID: "ed1", From: "s", Port: "out", To: "e1"},
				{ID: "ed2", From: "s", Port: "out", To: "e2"},
			},
			wantSub: "duplicate outgoing flow edge",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateFlowGraph(tc.kind, tc.nodes, tc.edges)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantSub)
			}
			if !errors.Is(err, domain.ErrInvalidProject) {
				t.Fatalf("expected ErrInvalidProject, got %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("expected error containing %q, got %q", tc.wantSub, err.Error())
			}
		})
	}
}

func TestFlowPortsOfMatchesCanonicalCatalog(t *testing.T) {
	checks := map[string][]string{
		"checkRole":     {"denied", "granted"},
		"runLater":      {"scheduled", "exhausted"},
		"humanApproval": {"approved", "rejected"},
		"forEach":       {"each", "done"},
		"if":            {"true", "false"},
	}
	for nodeType, want := range checks {
		got := flowPortsOf(parsedFlowNode{ntype: nodeType})
		if !slices.Equal(got, want) {
			t.Fatalf("flowPortsOf(%s) = %v, want %v", nodeType, got, want)
		}
		def, ok := LookupFlowNodeDef(nodeType)
		if !ok || !slices.Equal(def.Ports, want) {
			t.Fatalf("catalog ports for %s = %v (ok=%v), want %v", nodeType, def.Ports, ok, want)
		}
	}
}

func TestValidateFlowGraphDynamicPortsAndDuplicateEdgeIDs(t *testing.T) {
	tests := []struct {
		name    string
		kind    string
		nodes   []FlowNodeInput
		edges   []FlowEdgeInput
		wantErr string
	}{
		{
			name: "switch case port comes from properties",
			kind: "serverAction",
			nodes: []FlowNodeInput{
				{ID: "start", Type: "start"},
				{ID: "switch", Type: "switch", Props: map[string]string{"cases": `[{"id":"case-a","condition":"A"}]`}},
				{ID: "end", Type: "end"},
			},
			edges: []FlowEdgeInput{{From: "start", To: "switch"}, {From: "switch", Port: "case:case-a", To: "end"}},
		},
		{
			name: "unknown switch case port rejected",
			kind: "serverAction",
			nodes: []FlowNodeInput{
				{ID: "switch", Type: "switch", Props: map[string]string{"cases": `[{"id":"case-a","condition":"A"}]`}},
				{ID: "end", Type: "end"},
			},
			edges:   []FlowEdgeInput{{ID: "e1", From: "switch", Port: "case:missing", To: "end"}},
			wantErr: "invalid_edge_port at /edges/0/port",
		},
		{
			name: "event wait exposes received and timeout",
			kind: "workflow",
			nodes: []FlowNodeInput{
				{ID: "wait", Type: "wait", Props: map[string]string{"mode": "event"}},
				{ID: "end-a", Type: "end"},
				{ID: "end-b", Type: "end"},
			},
			edges: []FlowEdgeInput{{From: "wait", Port: "received", To: "end-a"}, {From: "wait", Port: "timeout", To: "end-b"}},
		},
		{
			name: "timed approval exposes timeout",
			kind: "workflow",
			nodes: []FlowNodeInput{
				{ID: "approval", Type: "humanApproval", Props: map[string]string{"useTimeout": "true"}},
				{ID: "end", Type: "end"},
			},
			edges: []FlowEdgeInput{{From: "approval", Port: "timeout", To: "end"}},
		},
		{
			name: "duplicate edge IDs rejected",
			kind: "serverAction",
			nodes: []FlowNodeInput{
				{ID: "if", Type: "if"},
				{ID: "end-a", Type: "end"},
				{ID: "end-b", Type: "end"},
			},
			edges:   []FlowEdgeInput{{ID: "dup", From: "if", Port: "true", To: "end-a"}, {ID: "dup", From: "if", Port: "false", To: "end-b"}},
			wantErr: "duplicate_flow_edge_id at /edges/1/id",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateFlowGraph(tc.kind, tc.nodes, tc.edges)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("expected valid flow, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}
