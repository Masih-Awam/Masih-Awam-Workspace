package studio

import (
	"errors"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestInspectComponentsBlocksAndContracts(t *testing.T) {
	p := domain.Project{
		ID:   "p1",
		Name: "App",
		Data: `{
			"elements":[
				{"id":"c1","kind":"uiComponent","name":"Card","widget":"container","shadcn":"card","classes":"rounded border"},
				{"id":"b1","kind":"block","name":"NavRail","inputs":[{"id":"in1","name":"active"}],"events":[{"id":"ev1","name":"Changed"}]},
				{"id":"s1","kind":"structure","name":"ItemDTO","layer":"logic","attributes":[]},
				{"id":"svc1","kind":"exposedService","name":"ItemsAPI","basePath":"/api/items","operations":[{"id":"op1","name":"List"}]},
				{"id":"ext1","kind":"externalService","name":"ErpAPI","baseUrl":"https://erp.example.com","operations":[]},
				{"id":"ca1","kind":"clientAction","name":"LoadItems","ownerId":"scr1","inputs":[],"outputs":[]},
				{"id":"sa1","kind":"serverAction","name":"GetItems","inputs":[],"outputs":[]}
			]
		}`,
	}

	comps, err := ListComponents(p)
	if err != nil || len(comps) != 1 || comps[0].Shadcn != "card" {
		t.Fatalf("ListComponents failed: %+v (err=%v)", comps, err)
	}
	blocks, err := ListBlocks(p)
	if err != nil || len(blocks) != 1 || blocks[0].Name != "NavRail" {
		t.Fatalf("ListBlocks failed: %+v (err=%v)", blocks, err)
	}
	contracts, err := ListContracts(p)
	if err != nil || len(contracts.Structures) != 1 || len(contracts.ExposedServices) != 1 || len(contracts.ExternalServices) != 1 || len(contracts.ClientActions) != 1 || len(contracts.ServerActions) != 1 {
		t.Fatalf("ListContracts failed: %+v (err=%v)", contracts, err)
	}

	bad := domain.Project{Data: "{"}
	if _, err := ListComponents(bad); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}
	if _, err := ListBlocks(bad); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}
	if _, err := ListContracts(bad); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}
}

func TestDataAndLogicMutations(t *testing.T) {
	doc := map[string]any{"elements": []any{}}

	ent, err := UpsertEntity(doc, UpsertEntityInput{
		ID:         "ent-oil",
		Name:       "CookingOilBatch",
		DeleteMode: "soft",
		TrackTimes: true,
		Attributes: []map[string]any{{"name": "BatchNo", "dataType": "text"}},
	})
	if err != nil || ent["kind"] != "entity" {
		t.Fatalf("UpsertEntity failed: %+v (err=%v)", ent, err)
	}
	if _, err := UpsertEntity(doc, UpsertEntityInput{Name: "Bad", DeleteMode: "bogus"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for bad deleteMode, got %v", err)
	}

	stData, err := UpsertStructure(doc, UpsertStructureInput{
		ID:         "st-data",
		Name:       "DataModel",
		Layer:      "data",
		Attributes: []map[string]any{{"name": "Id", "dataType": "integer"}, {"name": "Label", "dataType": "text"}},
	})
	if err != nil || stData["layer"] != "data" {
		t.Fatalf("UpsertStructure(data) failed: %+v (err=%v)", stData, err)
	}
	if attrs, ok := stData["attributes"].([]any); !ok || len(attrs) != 2 {
		t.Fatalf("UpsertStructure must preserve Id attribute, got %+v", stData["attributes"])
	}
	st, err := UpsertStructure(doc, UpsertStructureInput{
		ID:         "st-session",
		Name:       "OpnameSession",
		Layer:      "logic",
		Attributes: []map[string]any{{"name": "Code", "dataType": "text"}},
	})
	if err != nil || st["layer"] != "logic" {
		t.Fatalf("UpsertStructure failed: %+v (err=%v)", st, err)
	}
	if _, err := UpsertStructure(doc, UpsertStructureInput{Name: "Bad", Layer: "ui"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for bad layer, got %v", err)
	}

	v, err := UpsertVariable(doc, UpsertVariableInput{
		Kind:     "clientVariable",
		Name:     "ActiveWarehouse",
		DataType: "text",
		Value:    "Gudang Utama",
	})
	if err != nil || v["kind"] != "clientVariable" {
		t.Fatalf("UpsertVariable failed: %+v (err=%v)", v, err)
	}
	if _, err := UpsertVariable(doc, UpsertVariableInput{Kind: "bogus", Name: "X", DataType: "text"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for bad variable kind, got %v", err)
	}

	// Flow with DAG auto-layout
	flow, err := UpsertFlow(doc, UpsertFlowInput{
		ID:   "ca-nav",
		Kind: "clientAction",
		Name: "OpenSessions",
		Nodes: []FlowNodeInput{
			{ID: "n1", Type: "start", Name: "Start"},
			{ID: "n2", Type: "navigate", Name: "GoSessions", Props: map[string]string{"screenId": "scr-2"}},
			{ID: "n3", Type: "end", Name: "End"},
		},
		Edges: []FlowEdgeInput{
			{From: "n1", To: "n2"},
			{From: "n2", To: "n3"},
		},
	})
	if err != nil || flow["kind"] != "clientAction" {
		t.Fatalf("UpsertFlow failed: %+v (err=%v)", flow, err)
	}
	nodes := flow["nodes"].([]any)
	n2 := nodes[1].(map[string]any)
	if n2["y"].(float64) <= 60 {
		t.Fatalf("expected auto-layout y > 60 for second layer, got %v", n2["y"])
	}

	// Dangling flow edge fails
	if _, err := UpsertFlow(doc, UpsertFlowInput{
		Kind:  "serverAction",
		Name:  "Broken",
		Nodes: []FlowNodeInput{{ID: "n1", Type: "start", Name: "Start"}},
		Edges: []FlowEdgeInput{{From: "n1", To: "missing"}},
	}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for dangling edge, got %v", err)
	}

	svc, err := UpsertExposedService(doc, UpsertExposedServiceInput{
		Name:       "OpnameAPI",
		BasePath:   "/api/opname",
		Operations: []map[string]any{{"name": "List", "method": "GET", "path": "/sessions"}},
	})
	if err != nil || svc["kind"] != "exposedService" {
		t.Fatalf("UpsertExposedService failed: %+v (err=%v)", svc, err)
	}
	if _, err := UpsertExposedService(doc, UpsertExposedServiceInput{Name: "Bad", BasePath: "no-slash"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for bad basePath, got %v", err)
	}

	strippedEnt, err := UpsertEntity(doc, UpsertEntityInput{
		ID:   "ent-strip-id",
		Name: "Customer",
		Attributes: []map[string]any{
			{"name": "Id", "dataType": "text", "mandatory": true},
			{"name": "Email", "dataType": "text", "mandatory": true},
		},
	})
	if err != nil {
		t.Fatalf("UpsertEntity failed: %v", err)
	}
	entAttrs := strippedEnt["attributes"].([]any)
	if len(entAttrs) != 1 || entAttrs[0].(map[string]any)["name"] != "Email" {
		t.Fatalf("expected UpsertEntity to strip Id and keep Email, got %#v", entAttrs)
	}
}
