package studio

import (
	"errors"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func seedBranchingFlowDoc(t *testing.T) map[string]any {
	t.Helper()
	doc := map[string]any{"elements": []any{}}
	flow := map[string]any{
		"id":         "sa-branch",
		"kind":       "serverAction",
		"name":       "ProcessOrder",
		"folderId":   "fld-orders",
		"customMeta": "keep-me",
		"inputs":     []any{map[string]any{"id": "in-1", "name": "OrderId", "dataType": "text"}},
		"outputs":    []any{map[string]any{"id": "out-1", "name": "Status", "dataType": "text"}},
		"locals":     []any{map[string]any{"id": "loc-1", "name": "Flag", "dataType": "boolean"}},
		"nodes": []any{
			map[string]any{"id": "n-start", "type": "start", "name": "Start", "x": 100.0, "y": 40.0, "props": map[string]any{}, "extra": "s"},
			map[string]any{"id": "n-if", "type": "if", "name": "IsValid", "x": 100.0, "y": 140.0, "props": map[string]any{"condition": "true"}},
			map[string]any{"id": "n-log", "type": "log", "name": "LogOK", "x": 40.0, "y": 260.0, "props": map[string]any{"message": `"ok"`, "severity": "info"}},
			map[string]any{"id": "n-end-ok", "type": "end", "name": "EndOK", "x": 40.0, "y": 360.0, "props": map[string]any{}},
			map[string]any{"id": "n-end-err", "type": "end", "name": "EndErr", "x": 220.0, "y": 260.0, "props": map[string]any{}},
		},
		"edges": []any{
			map[string]any{"id": "e1", "from": "n-start", "port": "out", "to": "n-if"},
			map[string]any{"id": "e2", "from": "n-if", "port": "true", "to": "n-log"},
			map[string]any{"id": "e3", "from": "n-log", "port": "out", "to": "n-end-ok"},
			map[string]any{"id": "e4", "from": "n-if", "port": "false", "to": "n-end-err"},
		},
	}
	upsertElement(doc, flow)
	return doc
}

func TestMutateFlowGraphPreservesUntouchedState(t *testing.T) {
	doc := seedBranchingFlowDoc(t)

	// 1. Move node preserves untouched coords and metadata
	x, y := 300.0, 280.0
	if _, err := MutateFlowGraph(doc, MutateFlowGraphInput{
		FlowID: "sa-branch",
		Action: "move_node",
		NodeID: "n-end-err",
		X:      &x,
		Y:      &y,
	}); err != nil {
		t.Fatalf("move_node failed: %v", err)
	}
	flow := findFlowElementByID(doc, "sa-branch")
	if flow["customMeta"] != "keep-me" || flow["folderId"] != "fld-orders" {
		t.Fatalf("flow metadata was not preserved: %+v", flow)
	}
	nodes := sliceOfMaps(flow["nodes"])
	if nodes[0]["x"] != 100.0 || nodes[0]["extra"] != "s" {
		t.Fatalf("untouched start node mutated: %+v", nodes[0])
	}
	if nodes[4]["x"] != 300.0 || nodes[4]["y"] != 280.0 {
		t.Fatalf("expected moved coords (300,280), got (%v,%v)", nodes[4]["x"], nodes[4]["y"])
	}

	// 2. Patch node merges props without erasing untouched keys
	newName := "LogApproved"
	if _, err := MutateFlowGraph(doc, MutateFlowGraphInput{
		FlowID: "sa-branch",
		Action: "patch_node",
		NodeID: "n-log",
		Name:   &newName,
		Props:  map[string]string{"message": `"approved"`},
	}); err != nil {
		t.Fatalf("patch_node failed: %v", err)
	}
	logProps := sliceOfMaps(findFlowElementByID(doc, "sa-branch")["nodes"])[2]["props"].(map[string]any)
	if logProps["severity"] != "info" || logProps["message"] != `"approved"` {
		t.Fatalf("expected merged props, got %+v", logProps)
	}

	// 3. Insert node spliced after n-if (true port)
	if _, err := MutateFlowGraph(doc, MutateFlowGraphInput{
		FlowID:    "sa-branch",
		Action:    "insert_node",
		AfterID:   "n-if",
		AfterPort: "true",
		Node: &FlowNodeInput{
			ID:   "n-mid",
			Type: "log",
			Name: "MidLog",
			X:    40,
			Y:    210,
		},
	}); err != nil {
		t.Fatalf("insert_node failed: %v", err)
	}
	// 4. Remove n-mid with reconnect=true stitches n-if:true -> n-log back cleanly
	if _, err := MutateFlowGraph(doc, MutateFlowGraphInput{
		FlowID:    "sa-branch",
		Action:    "remove_node",
		NodeID:    "n-mid",
		Reconnect: true,
	}); err != nil {
		t.Fatalf("remove_node reconnect failed: %v", err)
	}
	edges := sliceOfMaps(findFlowElementByID(doc, "sa-branch")["edges"])
	foundStitched := false
	for _, e := range edges {
		if strField(e, "from") == "n-if" && strField(e, "port") == "true" && strField(e, "to") == "n-log" {
			foundStitched = true
		}
	}
	if !foundStitched {
		t.Fatalf("expected stitched edge n-if:true -> n-log, got %+v", edges)
	}

	// 5. Invalid edge fails validation and does NOT mutate flow
	beforeCount := len(edges)
	_, err := MutateFlowGraph(doc, MutateFlowGraphInput{
		FlowID: "sa-branch",
		Action: "connect_edge",
		From:   "n-if",
		Port:   "bogus",
		To:     "n-end-err",
	})
	if !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for invalid port, got %v", err)
	}
	afterEdges := sliceOfMaps(findFlowElementByID(doc, "sa-branch")["edges"])
	if len(afterEdges) != beforeCount {
		t.Fatalf("expected edges unchanged after rejected mutation, before=%d after=%d", beforeCount, len(afterEdges))
	}

	// 6. Auto-layout preserves all node IDs and props
	if _, err := MutateFlowGraph(doc, MutateFlowGraphInput{
		FlowID: "sa-branch",
		Action: "auto_layout",
	}); err != nil {
		t.Fatalf("auto_layout failed: %v", err)
	}
	if len(sliceOfMaps(findFlowElementByID(doc, "sa-branch")["nodes"])) != 5 {
		t.Fatalf("expected 5 nodes preserved after auto_layout")
	}

	// 7. Disconnect edge by id
	if _, err := MutateFlowGraph(doc, MutateFlowGraphInput{
		FlowID: "sa-branch",
		Action: "disconnect_edge",
		EdgeID: "e4",
	}); err != nil {
		t.Fatalf("disconnect_edge failed: %v", err)
	}
}

func TestUpsertTimerAndExternalService(t *testing.T) {
	doc := map[string]any{"elements": []any{}}
	timeout := 15
	tm, err := UpsertTimer(doc, UpsertTimerInput{
		ID:             "tm-1",
		Name:           "NightlySync",
		ActionID:       "sa-sync",
		Schedule:       "cron",
		Cron:           "0 2 * * *",
		TimeoutMinutes: &timeout,
	})
	if err != nil || tm["kind"] != "timer" || tm["schedule"] != "cron" || tm["timeoutMinutes"] != 15 {
		t.Fatalf("UpsertTimer failed: %+v err=%v", tm, err)
	}
	if _, err := UpsertTimer(doc, UpsertTimerInput{Name: "Bad", Schedule: "hourly"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for invalid schedule, got %v", err)
	}

	ext, err := UpsertExternalService(doc, UpsertExternalServiceInput{
		ID:       "ext-1",
		Name:     "PaymentsAPI",
		Protocol: "rest",
		Address:  "https://pay.example.com",
		Operations: []map[string]any{
			{"name": "Charge", "method": "POST", "path": "/v1/charge"},
		},
	})
	if err != nil || ext["kind"] != "externalService" || ext["protocol"] != "rest" {
		t.Fatalf("UpsertExternalService failed: %+v err=%v", ext, err)
	}
	if _, err := UpsertExternalService(doc, UpsertExternalServiceInput{Name: "Bad", Protocol: "soap", Address: "https://x"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for invalid protocol, got %v", err)
	}
}
