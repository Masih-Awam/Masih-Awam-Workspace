package react

import (
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestEmitReactModelAndRuntimeParity(t *testing.T) {
	proj := ir.IRProject{
		ID:      "proj-reactive",
		Name:    "ReactiveTest",
		Kind:    "frontend",
		StackID: "react",
		ClientVariables: []ir.IRParam{
			{ID: "cv-1", Name: "Count", DataType: "integer", Value: "0"},
		},
		SessionVariables: []ir.IRParam{
			{ID: "sv-1", Name: "Token", DataType: "text", Value: `"demo"`},
		},
		ServiceImports: []ir.IRServiceImport{
			{ProjectID: "svc-proj-1", ServiceID: "svc-1", Name: "InventoryApi"},
		},
		TestSuites: []ir.IRTestSuite{
			{
				ID:       "ts-1",
				Name:     "CheckSuite",
				Layer:    "logic",
				TargetID: "act-1",
				Cases: []ir.IRTestCase{
					{
						ID:       "tc-1",
						Name:     "OutputsSum",
						TargetID: "act-1",
						Inputs:   map[string]any{"a": 2},
						Assertions: []ir.IRTestAssertion{
							{Kind: "outputField", Target: "Sum", Operator: "eq", Expected: "4"},
						},
					},
				},
			},
		},
	}

	modelTS := emitReactModelTS(proj)
	if !strings.Contains(modelTS, `"kind": "session"`) {
		t.Fatalf("expected session variable kind in model.ts")
	}
	if !strings.Contains(modelTS, `"name": "InventoryApi"`) {
		t.Fatalf("expected service metadata in model.ts")
	}

	testFiles := emitReactVitestTests(proj, nil)
	if len(testFiles) != 1 {
		t.Fatalf("expected 1 test file, got %d", len(testFiles))
	}
	if !strings.Contains(testFiles[0].Content, `result?.["Sum"]`) {
		t.Fatalf("expected outputField assertion in generated frontend.test.ts")
	}
}
