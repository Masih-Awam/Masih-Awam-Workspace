package react

import (
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestReactCodegenBranchesFoldersTypesAndPlaywright(t *testing.T) {
	proj := ir.IRProject{
		ID:          "react-full",
		Slug:        "react-full",
		Name:        "React Full App",
		Kind:        "frontend",
		StackID:     "react",
		FrameworkID: "react",
		DesignTokens: &ir.IRDesignTokens{
			Fonts: map[string]string{"sans": "Inter"},
		},
		MotionScript: "gsap",
		PrototypeCSS: ".custom-btn { color: red; }",
		Folders: []ir.IRFolder{
			{ID: "f-orders", Name: "orders"},
		},
		ClientVariables: []ir.IRParam{
			{ID: "cv1", Name: "Count", DataType: "integer"},
			{ID: "cv2", Name: "Ready", DataType: "boolean"},
			{ID: "cv3", Name: "Items", DataType: "list"},
			{ID: "cv4", Name: "Filter", DataType: "record"},
			{ID: "cv5", Name: " ", DataType: "text"},
		},
		Structures: []ir.IRStructure{
			{
				ID:   "st-item",
				Name: "OrderItem",
				Attributes: []ir.IRParam{
					{ID: "sa1", Name: "Qty", DataType: "integer"},
				},
			},
			{
				ID:   "st-dup",
				Name: "OrderItem",
				Attributes: []ir.IRParam{
					{ID: "sa2", Name: "", DataType: "text"},
				},
			},
		},
		Blocks: []ir.IRBlock{
			{
				ID:   "blk-1",
				Name: "SummaryCard",
				Inputs: []ir.IRParam{
					{ID: "bi1", Name: "LineItem", DataType: "record", RefStructureID: "st-item"},
				},
			},
			{
				ID:       "blk-2",
				Name:     "OrderBadge",
				FolderID: "f-orders",
				Locals: []ir.IRParam{
					{ID: "bl1", Name: "Lines", DataType: "list", Item: &ir.IRTypeRef{DataType: "structure", RefStructureID: "st-dup"}},
				},
			},
		},
		Screens: []ir.IRScreen{
			{
				ID:       "scr-orders",
				Name:     "Orders",
				FolderID: "f-orders",
				Route:    "",
				Handlers: map[string]string{"onReady": "act-1"},
			},
			{
				ID:    "scr-home",
				Name:  "Home",
				Route: "/",
			},
		},
		ClientActions: []ir.IRFlow{
			{
				ID:   "act-1",
				Name: "LoadOrders",
				Nodes: []ir.IRNode{
					{ID: "n1", Type: "runClientAction", Props: map[string]string{"actionId": "act-2"}},
				},
			},
			{
				ID:   "act-2",
				Name: "LoadOrders",
			},
			{
				ID:      "act-blk",
				Name:    "RefreshCard",
				OwnerID: "blk-1",
			},
			{
				ID:      "act-scr",
				Name:    "HomeInit",
				OwnerID: "scr-home",
			},
			{
				ID:   "act-global",
				Name: "",
			},
		},
		ServiceImports: []ir.IRServiceImport{
			{ProjectID: "svc-orders", Name: "OrdersAPI"},
			{ProjectID: "svc-anon", Name: ""},
		},
		TestSuites: []ir.IRTestSuite{
			{
				ID:   "ts-e2e",
				Name: "Orders Interactive",
				Cases: []ir.IRTestCase{
					{
						ID:       "tc-1",
						Name:     "Click submit order",
						TargetID: "scr-orders",
						Steps: []ir.IRPlaywrightStep{
							{ID: "st1", Action: "click", Target: "#submit-btn"},
							{ID: "st2", Action: "fill", Target: "#name", Value: "Alice"},
						},
					},
				},
			},
		},
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	for _, wantPath := range []string{
		"playwright.config.ts",
		"public/prototype.css",
		"public/motion-libs.js",
		"src/shared/services/api.ts",
		"src/shared/types/variables.ts",
	} {
		if _, ok := byPath[wantPath]; !ok {
			t.Fatalf("expected %s to be generated", wantPath)
		}
	}
	if !strings.Contains(byPath["src/shared/services/api.ts"], "CONNECTED_SERVICES") {
		t.Fatalf("expected CONNECTED_SERVICES in api.ts")
	}
	if !strings.Contains(byPath["src/shared/types/variables.ts"], "count?: number;") {
		t.Fatalf("expected integer field in variables.ts, got:\n%s", byPath["src/shared/types/variables.ts"])
	}
	used := map[string]bool{"Widget": true}
	if got := uniqueIdent("", "Fallback", used); got != "Fallback" {
		t.Fatalf("expected Fallback, got %q", got)
	}
	if got := uniqueIdent("Widget", "Fallback", used); got != "Widget2" {
		t.Fatalf("expected Widget2, got %q", got)
	}
	if toModelType(nil) != nil {
		t.Fatalf("expected nil modelType")
	}
	if mt := toModelType(&ir.IRTypeRef{DataType: "unknownType"}); mt == nil || mt.DataType != "unknownType" {
		t.Fatalf("expected unknownType modelType, got %+v", mt)
	}
	if reactTSType(ir.IRParam{DataType: "list"}) != "unknown[]" || reactTSType(ir.IRParam{DataType: "record"}) != "Record<string, unknown>" {
		t.Fatalf("unexpected reactTSType mapping")
	}
}
