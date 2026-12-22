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
	if !strings.Contains(testFiles[0].Content, `readDotPath(result, "Sum")`) {
		t.Fatalf("expected outputField assertion in generated frontend.test.ts")
	}
}

func TestEmitReactPlaywrightE2EForInteractiveSteps(t *testing.T) {
	proj := ir.IRProject{
		ID:      "proj-e2e",
		Name:    "StockApp",
		Kind:    "frontend",
		StackID: "react",
		TestSuites: []ir.IRTestSuite{
			{
				ID:       "ts-ui",
				Name:     "StockOpnameJourney",
				Layer:    "interface",
				TargetID: "scr-1",
				Cases: []ir.IRTestCase{
					{
						ID:       "tc-ui",
						Name:     "SubmitsCount",
						TargetID: "scr-1",
						Steps: []ir.IRPlaywrightStep{
							{Action: "goto", Target: "/stocktake"},
							{Action: "fill", Target: "Counted", Value: "95"},
							{Action: "click", Target: "Submit"},
							{Action: "expectVisible", Target: "Saved"},
						},
					},
				},
			},
		},
	}

	files := emitReactVitestTests(proj, nil)
	if len(files) != 2 {
		t.Fatalf("expected SSR test + Playwright E2E spec, got %d files", len(files))
	}
	if strings.Contains(files[0].Content, "SubmitsCount") || strings.Contains(files[0].Content, "requires browser harness execution") {
		t.Fatalf("expected interactive browser cases to be excluded from Vitest unit file tests/frontend.test.ts")
	}
	if files[1].Path != "tests/frontend.e2e.spec.ts" {
		t.Fatalf("expected tests/frontend.e2e.spec.ts, got %q", files[1].Path)
	}
	for _, want := range []string{`await page.goto("/stocktake")`, `getByLabel("Counted").fill("95")`, `.first().click()`, `toBeVisible()`} {
		if !strings.Contains(files[1].Content, want) {
			t.Fatalf("expected %q in generated Playwright E2E spec", want)
		}
	}

	fullFiles, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	byPath := make(map[string]string, len(fullFiles))
	for _, f := range fullFiles {
		byPath[f.Path] = f.Content
	}
	if !strings.Contains(byPath["package.json"], `"@playwright/test"`) || !strings.Contains(byPath["package.json"], `"test:e2e": "playwright test"`) {
		t.Fatalf("expected @playwright/test and test:e2e script in generated package.json")
	}
	if !strings.Contains(byPath["vitest.config.ts"], `tests/**/*.e2e.spec.{ts,tsx}`) {
		t.Fatalf("expected vitest.config.ts to exclude Playwright e2e specs")
	}
	pwCfg := byPath["playwright.config.ts"]
	if !strings.Contains(pwCfg, `baseURL`) || !strings.Contains(pwCfg, `1440`) || !strings.Contains(pwCfg, `390`) {
		t.Fatalf("expected playwright.config.ts with baseURL and desktop/mobile viewports, got:\n%s", pwCfg)
	}
}

func TestOutputFieldReadsADotPathThroughAStructureOutput(t *testing.T) {
	proj := ir.IRProject{
		ID:   "proj-dot",
		Name: "Dot",
		Kind: "frontend",
		TestSuites: []ir.IRTestSuite{{
			ID: "suite-1", Name: "Pick", Layer: "logic", TargetID: "act-1",
			Cases: []ir.IRTestCase{{
				ID: "case-1", Name: "pick", TargetID: "act-1",
				Assertions: []ir.IRTestAssertion{
					{Kind: "outputField", Target: "Result.Category", Operator: "eq", Expected: "Semua"},
					{Kind: "outputField", Target: "Sum", Operator: "eq", Expected: "4"},
				},
			}},
		}},
	}
	files := emitReactVitestTests(proj, nil)
	var content string
	for _, f := range files {
		content += f.Content
	}
	if !strings.Contains(content, `readDotPath(result, "Result.Category")`) {
		t.Fatalf("a dot path should be walked through the output:\n%s", content)
	}
	if strings.Contains(content, `result?.["Result.Category"]`) {
		t.Fatal("a dot path must not be read as one key")
	}
	if !strings.Contains(content, `readDotPath(result, "Sum")`) {
		t.Fatal("a plain name is still read as a key")
	}
}
